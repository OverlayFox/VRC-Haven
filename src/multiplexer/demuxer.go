package multiplexer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asticode/go-astits"
	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"
	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/buffer"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	maxTsClock    int64 = 1 << 33
	MpegTsPktSize       = 188

	// maxUnusableSeconds is how many seconds in a row may miss usable video or audio before the demuxer gives up.
	maxUnusableSeconds = 5
)

// Playback always needs both tracks, so missing one of them is as bad as missing both.
var (
	ErrNoUsableVideo = fmt.Errorf("no usable H.264 video for %d seconds", maxUnusableSeconds)
	ErrNoUsableAudio = fmt.Errorf("no usable AAC audio for %d seconds", maxUnusableSeconds)
)

var ErrUnsupportedCodec = errors.New("unsupported codec, set the encoder to H.264 video and AAC audio")

// IsEncoderSettingsError reports whether the publisher has to change its encoder settings before it can stream.
func IsEncoderSettingsError(err error) bool {
	return errors.Is(err, ErrUnsupportedCodec) || errors.Is(err, ErrKeyframeInterval)
}

type Settings struct {
	InputBufferCap  int
	OutputBufferCap int
	AudioDriftLimit time.Duration
	// WaitForData allows any amount of time until the first data, for an escort whose flagship has no publisher yet
	WaitForData bool
	// EnforceEncoderSettings gives up on a codec other than H.264 and AAC, or a keyframe interval above 1s
	EnforceEncoderSettings bool
}

type MpegTsDemuxer struct {
	logger zerolog.Logger
	// sampledLogger is for damaged data, which can repeat on every packet
	sampledLogger zerolog.Logger
	droppedLogger zerolog.Logger
	settings      Settings

	astDemux  *astits.Demuxer
	aacFrames *AACFrameSplitter
	buffer    *syncBuffer
	keyframes keyframeChecker

	droppedPackets uint64

	prevPts int64
	prevDts int64
	ptsSet  bool
	dtsSet  bool

	// set on every usable frame, cleared once a second
	gotVideo atomic.Bool
	gotAudio atomic.Bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewMpegTsDemuxer(upstreamCtx context.Context, logger zerolog.Logger, settings Settings) *MpegTsDemuxer {
	ctx, cancel := context.WithCancel(upstreamCtx)
	demux := &MpegTsDemuxer{
		logger:        logger,
		sampledLogger: types.NewSampledLogger(logger),
		droppedLogger: types.NewDropLogger(logger),
		settings:      settings,

		buffer:    NewSyncBuffer(settings.InputBufferCap),
		aacFrames: NewAACFrameSplitter(logger, settings.AudioDriftLimit),

		ctx:    ctx,
		cancel: cancel,
	}
	// Without a fixed size astits detects it from the first read, and fails on every later packet if that goes wrong
	demux.astDemux = astits.NewDemuxer(ctx, demux, astits.DemuxerOptPacketSize(MpegTsPktSize))
	return demux
}

// Read Implements [io.Reader].
func (d *MpegTsDemuxer) Read(b []byte) (int, error) {
	n, err := d.buffer.read(b)
	if err != nil && !errors.Is(err, io.EOF) && d.ctx.Err() != nil {
		return n, d.ctx.Err()
	}
	return n, err
}

func checkTSPackets(raw []byte) error {
	if len(raw)%MpegTsPktSize != 0 {
		return fmt.Errorf("bad TS packet size: %d", len(raw))
	}
	for i := 0; i < len(raw); i += MpegTsPktSize {
		if raw[i] != 0x47 {
			return fmt.Errorf("ts sync byte error at %d: got 0x%02X", i, raw[i])
		}
	}
	return nil
}

// write drops damaged packets and packets that no longer fit into the buffer. It only returns an error once the buffer is closed.
func (d *MpegTsDemuxer) write(pkt packet.Packet) error {
	defer pkt.Decommission()

	raw := pkt.Data()
	if err := checkTSPackets(raw); err != nil {
		d.sampledLogger.Warn().Err(err).Msg("Dropped damaged SRT packet")
		return nil
	}
	err := d.buffer.write(raw)
	if errors.Is(err, errSyncBufferFull) {
		d.droppedPackets++
		d.droppedLogger.Warn().Uint64("dropped_total", d.droppedPackets).Msg("Demuxer can't keep up, dropping SRT packet")
		return nil
	}
	if err != nil {
		return fmt.Errorf("buffer write failed: %w", err)
	}
	return nil
}

func (d *MpegTsDemuxer) StartDemuxer(pktChan chan packet.Packet) (chan types.Frame, chan error) {
	frameChan := make(chan types.Frame, d.settings.OutputBufferCap)
	errChan := make(chan error, 2) // one for each goroutine, so neither blocks

	buf := d.buffer
	d.wg.Go(func() {
		defer buf.Close()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		counting := !d.settings.WaitForData
		noVideoSeconds, noAudioSeconds := 0, 0
		for {
			select {
			case <-d.ctx.Done():
				return
			case <-ticker.C:
				if !counting {
					continue
				}
				noVideoSeconds++
				noAudioSeconds++
				if err := d.checkTracks(&noVideoSeconds, &noAudioSeconds); err != nil {
					errChan <- err
					return
				}
			case pkt, ok := <-pktChan:
				if !ok {
					return
				}
				counting = true
				if err := d.write(pkt); err != nil {
					return // the buffer is only closed while the demuxer shuts down
				}
			}
		}
	})

	d.wg.Go(func() {
		defer close(frameChan)
		pidTypes := make(map[uint16]astits.StreamType)
		for {
			select {
			case <-d.ctx.Done():
				return
			default:
				err := d.handleNext(frameChan, pidTypes)
				if err == nil {
					continue
				}
				if errors.Is(err, astits.ErrNoMorePackets) || d.ctx.Err() != nil {
					buf.setError(err)
					d.logger.Debug().Err(err).Msg("Demuxer stopped")
					return
				}
				if IsEncoderSettingsError(err) {
					buf.setError(err)
					errChan <- err
					return
				}
				d.sampledLogger.Warn().Err(err).Msg("Skipped damaged MPEG-TS data")
			}
		}
	})

	return frameChan, errChan
}

func (d *MpegTsDemuxer) handleNext(frameChan chan types.Frame, pidTypes map[uint16]astits.StreamType) error {
	data, err := d.astDemux.NextData()
	if err != nil {
		return fmt.Errorf("next data error: %w", err)
	}
	if err := d.updatePidTypes(data, pidTypes); err != nil {
		return err
	}
	return d.processPES(data, frameChan, pidTypes)
}

func (d *MpegTsDemuxer) updatePidTypes(data *astits.DemuxerData, pidTypes map[uint16]astits.StreamType) error {
	if data.PMT == nil {
		return nil
	}
	for _, es := range data.PMT.ElementaryStreams {
		if _, ok := pidTypes[es.ElementaryPID]; !ok {
			pidTypes[es.ElementaryPID] = es.StreamType
			if mapStreamType(es.StreamType) == codec.CODECID_UNRECOGNIZED {
				if d.settings.EnforceEncoderSettings {
					// Opus and AV1 have no stream type of their own and arrive as private data
					return fmt.Errorf("%w: track %d is %s (stream type 0x%02X)", ErrUnsupportedCodec, es.ElementaryPID, es.StreamType, uint8(es.StreamType))
				}
				d.logger.Warn().Uint16("pid", es.ElementaryPID).Stringer("stream_type", es.StreamType).
					Msg("Ignoring track with unsupported codec, only H.264 and AAC are supported")
			}
		}
	}
	return nil
}

func (d *MpegTsDemuxer) processPES(data *astits.DemuxerData, frameChan chan types.Frame, pidTypes map[uint16]astits.StreamType) error {
	if data.PES == nil || len(data.PES.Data) == 0 {
		return nil
	}
	// After a lost packet astits can start in the middle of a PES and take an H.264 start code for a PES header
	if !data.FirstPacket.Header.PayloadUnitStartIndicator {
		return nil
	}
	frames, err := d.buildFrames(data, pidTypes)
	if err != nil {
		return fmt.Errorf("frame creation error: %w", err)
	}
	for _, fr := range frames {
		if d.settings.EnforceEncoderSettings && fr.Header().Cid == codec.CODECID_VIDEO_H264 {
			if err := d.keyframes.check(fr.Header().Dts, fr.IsKeyFrame()); err != nil {
				return err
			}
		}
		d.markUsable(fr.Header())
		select {
		case frameChan <- fr:
		case <-d.ctx.Done():
			fr.Decommission()
		}
	}
	return nil
}

// checkTracks resets the counter of every track that had a usable frame since the last call.
func (d *MpegTsDemuxer) checkTracks(noVideoSeconds, noAudioSeconds *int) error {
	if d.gotVideo.Swap(false) {
		*noVideoSeconds = 0
	}
	if d.gotAudio.Swap(false) {
		*noAudioSeconds = 0
	}
	if *noVideoSeconds >= maxUnusableSeconds {
		return ErrNoUsableVideo
	}
	if *noAudioSeconds >= maxUnusableSeconds {
		return ErrNoUsableAudio
	}
	return nil
}

func (d *MpegTsDemuxer) markUsable(header *types.FrameHeader) {
	// Damaged timestamps can leave the clock negative for good, and HLS rejects such frames
	if header.Pts < 0 || header.Dts < 0 {
		return
	}
	if header.Cid == codec.CODECID_VIDEO_H264 {
		d.gotVideo.Store(true)
	} else {
		d.gotAudio.Store(true)
	}
}

func (d *MpegTsDemuxer) buildFrames(data *astits.DemuxerData, pidTypes map[uint16]astits.StreamType) ([]types.Frame, error) {
	streamType, ok := pidTypes[data.PID]
	if !ok {
		return nil, nil
	}
	codecID := mapStreamType(streamType)
	if codecID == codec.CODECID_UNRECOGNIZED {
		return nil, nil
	}
	pts, dts, err := d.getTimestamps(data.PES)
	if err != nil {
		return nil, fmt.Errorf("timestamp extraction error: %w", err)
	}
	payload := make([]byte, len(data.PES.Data))
	copy(payload, data.PES.Data)
	data.PES.Data = nil // allow GC to reclaim original slice memory

	if codecID == codec.CODECID_AUDIO_AAC {
		return d.aacFrames.SplitFrameWithTiming(payload, pts, dts), nil
	}
	frame, err := buffer.NewFrameFromData(
		types.FrameHeader{
			Cid: codecID,
			Pts: pts,
			Dts: dts,
		},
		payload,
	)
	if err != nil {
		return nil, fmt.Errorf("frame creation error: %w", err)
	}
	return []types.Frame{frame}, nil
}

func (d *MpegTsDemuxer) getTimestamps(pes *astits.PESData) (time.Duration, time.Duration, error) {
	if pes.Header.OptionalHeader == nil {
		return 0, 0, errors.New("missing optional header")
	}
	oh := pes.Header.OptionalHeader
	if oh.PTS == nil {
		return 0, 0, errors.New("missing PTS")
	}
	rawPts := oh.PTS.Base
	unwrappedPts := unwrapTs(rawPts, d.prevPts, d.ptsSet)
	d.prevPts = unwrappedPts
	d.ptsSet = true
	pts := time.Duration(unwrappedPts * 100_000 / 9)
	var rawDts int64
	var dts time.Duration
	if oh.DTS != nil {
		rawDts = oh.DTS.Base
		unwrappedDts := unwrapTs(rawDts, d.prevDts, d.dtsSet)
		d.prevDts = unwrappedDts
		d.dtsSet = true
		dts = time.Duration(unwrappedDts * 100_000 / 9)
	} else {
		dts = pts
		d.prevDts = unwrappedPts
		d.dtsSet = d.ptsSet
	}
	return pts, dts, nil
}

func (d *MpegTsDemuxer) Close() {
	d.cancel()
	if d.buffer != nil {
		d.buffer.Close()
	}
	d.wg.Wait()
	d.astDemux = nil
	d.buffer = nil
}

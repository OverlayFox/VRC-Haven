package multiplexer

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/buffer"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	SamplesPerFrame = 1024

	// noRateIndex can't collide with a real index, which has only 4 bits.
	noRateIndex uint8 = 0xFF
)

type AACFrameSplitter struct {
	logger zerolog.Logger
	// sampledLogger is for problems that can repeat on every PES
	sampledLogger zerolog.Logger

	recentPTS     time.Duration
	recentDTS     time.Duration
	maxAudioDrift time.Duration

	rateIndex uint8
	// pendingRateIndex is a differing index seen once, which is damage unless the next frame has it too
	pendingRateIndex uint8

	isInitialized atomic.Bool
}

func NewAACFrameSplitter(logger zerolog.Logger, maxAudioDrift time.Duration) *AACFrameSplitter {
	return &AACFrameSplitter{
		logger:           logger,
		sampledLogger:    types.NewSampledLogger(logger),
		maxAudioDrift:    maxAudioDrift,
		rateIndex:        noRateIndex,
		pendingRateIndex: noRateIndex,
	}
}

func (s *AACFrameSplitter) calculateFrameDuration(frameData []byte) (time.Duration, error) {
	if len(frameData) < types.ADTSHeaderSize {
		return 0, errors.New("adts frame is too short")
	}
	var adtsHeader codec.ADTS_Frame_Header
	adtsHeader.Decode(frameData)
	if adtsHeader.Fix_Header.Sampling_frequency_index >= uint8(len(codec.AAC_Sampling_Idx)) {
		return 0, fmt.Errorf("invalid sampling frequency index: %d", adtsHeader.Fix_Header.Sampling_frequency_index)
	}
	rate := codec.AAC_Sampling_Idx[adtsHeader.Fix_Header.Sampling_frequency_index]
	if rate == 0 {
		return 0, errors.New("invalid sample rate: 0")
	}
	return time.Duration(SamplesPerFrame) * time.Second / time.Duration(rate), nil
}

// acceptRate returns false for a sample rate that differs from the stream's, until two frames in a row have it.
func (s *AACFrameSplitter) acceptRate(index uint8) bool {
	if s.rateIndex != noRateIndex && index != s.rateIndex && index != s.pendingRateIndex {
		s.pendingRateIndex = index
		return false
	}
	if s.rateIndex != noRateIndex && index != s.rateIndex {
		s.logger.Info().Int("old_rate", codec.AAC_Sampling_Idx[s.rateIndex]).
			Int("new_rate", codec.AAC_Sampling_Idx[index]).
			Msg("AAC sample rate changed")
	}
	s.rateIndex = index
	s.pendingRateIndex = noRateIndex
	return true
}

// splitADTS replaces codec.SplitAACFrame, which panics or loops forever on damaged data.
// It skips damaged data in front of a sync word, but drops the rest once a frame is cut off or has a bad length or an unexpected sample rate.
// It returns false if anything was skipped or dropped.
func (s *AACFrameSplitter) splitADTS(data []byte, onFrame func(aac []byte)) bool {
	intact := true
	var header codec.ADTS_Frame_Header
	for len(data) > 0 {
		start := codec.FindSyncword(data, 0)
		if start < 0 || len(data)-start < types.ADTSHeaderSize {
			return false
		}
		if start > 0 {
			intact = false
			data = data[start:]
		}
		header.Decode(data)
		length := int(header.Variable_Header.Frame_length)
		rateIndex := header.Fix_Header.Sampling_frequency_index
		validRate := int(rateIndex) < len(codec.AAC_Sampling_Idx)
		if length < types.ADTSHeaderSize || length > len(data) || !validRate || !s.acceptRate(rateIndex) {
			return false
		}
		onFrame(data[:length])
		data = data[length:]
	}
	return intact
}

func (s *AACFrameSplitter) SplitFrameWithTiming(pesData []byte, basePTS, baseDTS time.Duration) []types.Frame {
	if s.isInitialized.Load() {
		drift := (basePTS - s.recentPTS).Abs()
		if drift > s.maxAudioDrift {
			s.logger.Warn().Dur("drift_ms", drift).
				Dur("recent_pts_ms", s.recentPTS).
				Dur("new_base_pts_ms", basePTS).
				Msg("PTS drift detected, resynchronizing AAC frame splitter timestamps")
			s.recentPTS = basePTS
			s.recentDTS = baseDTS
		}
	} else {
		s.recentPTS = basePTS
		s.recentDTS = baseDTS
		s.isInitialized.Store(true)
		s.logger.Debug().Dur("pts", basePTS).
			Dur("dts", baseDTS).
			Msg("Initialized AAC frame splitter timestamps")
	}

	var frames []types.Frame
	recentPTS := s.recentPTS
	recentDTS := s.recentDTS

	intact := s.splitADTS(pesData, func(aacFrameData []byte) {
		duration, err := s.calculateFrameDuration(aacFrameData)
		if err != nil {
			s.logger.Error().Err(err).Msg("Failed to calculate AAC frame duration")
			return // invalid header
		}

		frame, err := buffer.NewFrameFromData(types.FrameHeader{
			Cid: codec.CODECID_AUDIO_AAC,
			Pts: recentPTS,
			Dts: recentDTS,
		}, aacFrameData)
		if err != nil {
			s.logger.Error().Err(err).Msg("Failed to create frame from AAC data")
			return // invalid frame
		}

		frames = append(frames, frame)

		recentPTS += duration
		recentDTS += duration
	})

	if len(frames) > 0 {
		s.recentPTS = recentPTS
		s.recentDTS = recentDTS
	}

	if !intact {
		s.sampledLogger.Warn().Int("pes_bytes", len(pesData)).Msg("Dropped damaged AAC data")
		// A lost frame can stay below maxAudioDrift, so take the timestamps of the next PES
		s.isInitialized.Store(false)
	}

	return frames
}

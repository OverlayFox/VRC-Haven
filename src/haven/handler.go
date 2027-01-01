package haven

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/buffer"
	"github.com/OverlayFox/VRC-Haven/src/multiplexer"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

// demuxerInputCap is how many SRT packets may queue for the demuxer.
const demuxerInputCap = 2048

const (
	streamErrorTitle = "Stream disconnected"
	// streamHealthyAfter is how long after its first frame a stream must still run before the last one's error is cleared, longer than any of the demuxer's checks take.
	streamHealthyAfter = 15 * time.Second
)

type Haven struct {
	logger zerolog.Logger

	streamID   string
	passphrase string
	location   types.Location // location of the haven

	publisher types.ConnectionSRT               // publisher provides the main stream
	escorts   []types.ConnectionSRT             // escorts are nodes that relay the publisher's stream to viewers
	viewers   map[net.Addr]types.ConnectionRTSP // viewers are connections that only consume the stream

	rejection publisherRejection
	errors    types.ErrorList

	publisherMtx sync.RWMutex
	escortMtx    sync.RWMutex
	viewersMtx   sync.RWMutex

	buffer  types.Buffer
	demuxer *multiplexer.MpegTsDemuxer

	locator types.Locator

	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
}

func NewHaven(upstreamCtx context.Context, logger zerolog.Logger, config Config, locator types.Locator, passphrase, streamID string) (types.Haven, error) {
	ctx, cancel := context.WithCancel(upstreamCtx)
	h := &Haven{
		logger: logger.With().Str("component", "haven").Logger(),

		streamID:   streamID,
		passphrase: passphrase,

		publisher: nil,
		escorts:   make([]types.ConnectionSRT, 0),
		viewers:   make(map[net.Addr]types.ConnectionRTSP),

		locator: locator,

		ctx:    ctx,
		cancel: cancel,
	}
	if locator != nil {
		lookupCtx, lookupCancel := context.WithTimeout(ctx, 5*time.Second)
		defer lookupCancel()
		location, err := types.LocateHost(lookupCtx, locator, config.PublicAddress)
		if err != nil {
			h.logger.Warn().Err(err).Msg("failed to get the haven's location, viewers will not be redirected to escorts")
		}
		h.location = location
	}

	return h, nil
}

func (h *Haven) GetStreamID() string {
	return h.streamID
}

func (h *Haven) GetPassphrase() string {
	return h.passphrase
}

func (h *Haven) GetPublisher() (types.ConnectionSRT, error) {
	h.publisherMtx.RLock()
	defer h.publisherMtx.RUnlock()

	if h.publisher == nil {
		return nil, types.ErrPublisherNotFound
	}
	return h.publisher, nil
}

func (h *Haven) PublisherRejection(peerSocketID uint32) error {
	return h.rejection.check(peerSocketID)
}

func (h *Haven) GetClosestEscort(location types.Location) types.ConnectionSRT {
	// Without its own location the flagship can't tell whether an escort is closer, so it serves the viewer itself
	if !h.location.IsSet() {
		return nil
	}

	h.publisherMtx.RLock()
	defer h.publisherMtx.RUnlock()
	if h.publisher == nil {
		return nil
	}

	h.escortMtx.RLock()
	defer h.escortMtx.RUnlock()

	var closestEscort types.ConnectionSRT
	clientGeoPoint := location.GetGeoPoint()
	closestDistance := h.location.GetDistanceBetween(clientGeoPoint)

	for _, escort := range h.escorts {
		escortLocation := escort.GetLocation()
		distance := escortLocation.GetDistanceBetween(clientGeoPoint)
		if distance < closestDistance {
			closestDistance = distance
			closestEscort = escort
		}
	}

	return closestEscort
}

func (h *Haven) GetFirstEscort() types.ConnectionSRT {
	h.escortMtx.RLock()
	defer h.escortMtx.RUnlock()

	if len(h.escorts) == 0 {
		return nil
	}
	return h.escorts[0]
}

func (h *Haven) AddConnection(conn types.Connection) error {
	switch conn.GetType() {
	case types.ConnectionTypeEscort:
		conn, ok := conn.(types.ConnectionSRT)
		if !ok {
			return errors.New("invalid connection type for escort")
		}
		return h.addEscort(conn)
	case types.ConnectionTypePublisher, types.ConnectionTypePublishingEscort:
		conn, ok := conn.(types.ConnectionSRT)
		if !ok {
			return errors.New("invalid connection type for publisher")
		}
		return h.addPublisher(conn)
	case types.ConnectionTypeReader:
		conn, ok := conn.(types.ConnectionRTSP)
		if !ok {
			return errors.New("invalid connection type for viewer")
		}
		return h.addViewer(conn)
	default:
		return errors.New("unknown connection type")
	}
}

func (h *Haven) addEscort(conn types.ConnectionSRT) error {
	h.escortMtx.Lock()
	h.escorts = append(h.escorts, conn)
	h.escortMtx.Unlock()

	// Escorts only send reports, reading also notices the peer closing the connection, even while nothing is broadcast to it
	escortEgress := conn.Read()
	h.wg.Go(func() {
		escortLogger := conn.GetLogger()
		unreadableLogger := escortLogger.Sample(&zerolog.BurstSampler{Burst: 1, Period: 10 * time.Second})
		reports := conn.Reports()
		for p := range escortEgress {
			r, err := reports.Receive(p.Data())
			p.Decommission()
			if err != nil {
				unreadableLogger.Debug().Err(err).Msg("Ignoring unreadable report from escort")
				continue
			}
			if r.Kind == types.ReportKindShutdown {
				escortLogger.Info().Str("reason", r.Reason).Msg("Escort is shutting down")
			}
		}
	})

	// Monitor the escort's context and remove it from the map when it is done
	h.wg.Go(func() {
		select {
		case <-h.ctx.Done():
			h.logger.Debug().Str("remote_addr", conn.GetAddr().String()).Msg("Haven context done, closing escort")
			conn.Close()

		case <-conn.GetCtx().Done():
			h.logger.Info().Str("remote_addr", conn.GetAddr().String()).Msg("Escort context done, removing escort from haven")

			h.escortMtx.Lock()
			defer h.escortMtx.Unlock()
			for i, e := range h.escorts {
				if e == conn {
					h.escorts = append(h.escorts[:i], h.escorts[i+1:]...)
					break
				}
			}
		}
	})

	return nil
}

func (h *Haven) addViewer(conn types.ConnectionRTSP) error {
	h.publisherMtx.RLock()
	buf := h.buffer
	h.publisherMtx.RUnlock()
	if buf == nil {
		return types.ErrPublisherNotFound
	}

	h.viewersMtx.Lock()
	h.viewers[conn.GetAddr()] = conn
	h.viewersMtx.Unlock()

	viewerLogger := conn.GetLogger()
	viewerLogger.Debug().Msg("Added viewer to haven")

	bufferOutput, err := buf.Subscribe(conn.GetCtx(), -2*time.Second)
	if err != nil {
		viewerLogger.Error().Err(err).Msg("Failed to subscribe viewer to buffer")
		h.removeViewer(conn)
		return err
	}

	err = conn.Write(bufferOutput)
	if err != nil {
		viewerLogger.Error().Err(err).Msg("Failed to write buffer output to viewer")
		h.removeViewer(conn)
		return err
	}

	// Monitor the viewer's context and remove it from the map when it is done
	h.wg.Go(func() {
		select {
		case <-h.ctx.Done():
			viewerLogger.Debug().Msg("Haven context done, closing viewer")
			conn.Close()

		case <-conn.GetCtx().Done():
			viewerLogger.Debug().Msg("Viewer context done, removing viewer from haven")
			h.removeViewer(conn)
		}
	})

	return nil
}

func (h *Haven) removeViewer(conn types.ConnectionRTSP) {
	h.viewersMtx.Lock()
	defer h.viewersMtx.Unlock()
	for addr, v := range h.viewers {
		if v == conn {
			delete(h.viewers, addr)
			break
		}
	}
}

func (h *Haven) addPublisher(conn types.ConnectionSRT) error {
	h.publisherMtx.Lock()
	defer h.publisherMtx.Unlock()

	if h.ctx.Err() != nil {
		return types.ErrHavenClosed
	}
	if h.publisher != nil {
		return types.ErrPublisherAlreadyExists
	}
	h.publisher = conn
	h.initPublisher()

	// pipeline tracks the goroutines moving this publisher's packets into the buffer, which must stop before the buffer is closed
	pipeline := &sync.WaitGroup{}
	demuxer, buf := h.demuxer, h.buffer
	h.readFromPublisher(pipeline, conn, demuxer, buf)

	// Monitor the flagship's context and remove it from the map when it is done
	// Closes the escorts as well
	h.wg.Go(func() {
		select {
		case <-h.ctx.Done():
			h.logger.Debug().Msg("Haven context done, closing publisher")
			conn.Close()
			pipeline.Wait()

		case <-conn.GetCtx().Done():
			h.logger.Debug().Msg("Publisher context done, removing publisher from haven")
			h.clearPublisher(pipeline, demuxer)
		}
	})

	return nil
}

// initPublisher resets the buffer and demuxer for a new publisher.
func (h *Haven) initPublisher() {
	publisherLogger := h.publisher.GetLogger()

	if h.buffer != nil {
		h.buffer.Close()
		h.buffer = nil
	}
	h.buffer = buffer.NewBuffer(publisherLogger.With().Str("module", "buffer").Logger())

	if h.demuxer != nil {
		h.demuxer.Close()
		h.demuxer = nil
	}
	h.demuxer = multiplexer.NewMpegTsDemuxer(h.publisher.GetCtx(), publisherLogger.With().Str("module", "demuxer").Logger(), multiplexer.Settings{
		InputBufferCap:  50,
		OutputBufferCap: 200,
		AudioDriftLimit: 20 * time.Millisecond,
		WaitForData:     h.publisher.GetType() == types.ConnectionTypePublishingEscort,
		// An escort can't fix the encoder, the flagship already disconnects the publisher
		EnforceEncoderSettings: h.publisher.GetType() == types.ConnectionTypePublisher,
	})
}

func (h *Haven) clearPublisher(pipeline *sync.WaitGroup, demuxer *multiplexer.MpegTsDemuxer) {
	demuxer.Close()
	pipeline.Wait()

	h.publisherMtx.Lock()
	defer h.publisherMtx.Unlock()

	h.escortMtx.Lock()
	for _, escort := range h.escorts {
		h.logger.Info().Str("remote_addr", escort.GetAddr().String()).Msg("Closing escort as publisher has disconnected")
		escort.Close()
	}
	h.escorts = make([]types.ConnectionSRT, 0)
	h.escortMtx.Unlock()

	h.viewersMtx.Lock()
	for addr, viewer := range h.viewers {
		viewerLogger := viewer.GetLogger()
		viewerLogger.Info().Msg("Closing viewer as publisher has disconnected")
		viewer.Close()
		delete(h.viewers, addr)
	}
	h.viewersMtx.Unlock()

	h.publisher = nil

	h.buffer.Close()
	h.buffer = nil

	h.demuxer = nil
}

func (h *Haven) broadcastToEscorts(packet packet.Packet) []error {
	h.escortMtx.RLock()
	defer h.escortMtx.RUnlock()

	var errs []error
	for _, escort := range h.escorts {
		err := escort.WritePacket(packet)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func (h *Haven) demuxerToBufferWrite(pipeline *sync.WaitGroup, publisher types.ConnectionSRT, buf types.Buffer, demuxerEgress <-chan types.Frame, demuxerErrCh <-chan error) {
	pipeline.Go(func() {
		// Nothing reaches the viewers without the demuxer, so the publisher must notice and reconnect
		defer publisher.Close()
		var healthy <-chan time.Time // starts with the first frame, an escort may wait for it
		for {
			select {
			case <-h.ctx.Done():
				h.logger.Debug().Msg("Haven context done, closing demuxer")
				return

			case <-healthy:
				h.errors.Clear(streamErrorTitle)

			case frame, ok := <-demuxerEgress:
				if !ok {
					h.logger.Debug().Msg("Demuxer egress channel closed, stopping write to buffer")
					// The demuxer sends its error before it closes the egress channel
					select {
					case err := <-demuxerErrCh:
						h.logger.Error().Err(err).Msg("Demuxer error, disconnecting publisher")
						h.errors.Set(streamErrorTitle, err)
						if multiplexer.IsEncoderSettingsError(err) {
							h.rejection.set(err)
						}
					default:
					}
					return
				}

				if healthy == nil {
					healthy = time.After(streamHealthyAfter)
				}
				err := buf.Write(frame.Clone())
				if err != nil {
					h.logger.Error().Err(err).Msg("Demuxer egress to buffer write error")
				}
				frame.Decommission()
			}
		}
	})
}

// readFromPublisher takes the publisher, demuxer and buffer as arguments, since the haven's fields are cleared while the pipeline shuts down.
func (h *Haven) readFromPublisher(pipeline *sync.WaitGroup, publisher types.ConnectionSRT, demuxer *multiplexer.MpegTsDemuxer, buf types.Buffer) {
	// Started outside the goroutine, otherwise a publisher that disconnects right away can close the demuxer while it starts
	demuxerPktCh := make(chan packet.Packet, demuxerInputCap)
	frameCh, errCh := demuxer.StartDemuxer(demuxerPktCh)
	h.demuxerToBufferWrite(pipeline, publisher, buf, frameCh, errCh)

	pipeline.Go(func() {
		droppedLogger := types.NewDropLogger(h.logger)
		var droppedPackets uint64

		publisherEgress := publisher.Read()
		for {
			select {
			case <-h.ctx.Done():
				return
			case <-publisher.GetCtx().Done():
				return
			case p, ok := <-publisherEgress:
				if !ok {
					h.logger.Debug().Msg("Packet channel closed")
					return
				}
				demuxerClone := p.Clone()
				select {
				case demuxerPktCh <- demuxerClone:
				default:
					demuxerClone.Decommission()
					droppedPackets++
					droppedLogger.Warn().Uint64("dropped_total", droppedPackets).Msg("Demuxer input full, dropping SRT packet")
				}

				broadcastToEscortsErrs := h.broadcastToEscorts(p)
				for _, err := range broadcastToEscortsErrs {
					h.logger.Error().Err(err).Msg("Error broadcasting packet to escort")
				}
				p.Decommission()
			}
		}
	})
}

func (h *Haven) Close() {
	h.logger.Debug().Msg("Closing Haven")

	// Cancelled under the lock, so a publisher is either rejected or already part of the WaitGroup
	h.publisherMtx.Lock()
	h.cancel()
	h.publisherMtx.Unlock()
	h.wg.Wait()

	h.publisherMtx.Lock()
	defer h.publisherMtx.Unlock()
	if h.publisher != nil {
		h.publisher.Close()
		h.publisher = nil
	}

	h.escortMtx.Lock()
	defer h.escortMtx.Unlock()
	for _, escort := range h.escorts {
		escort.Close()
	}
	h.escorts = make([]types.ConnectionSRT, 0)

	h.viewersMtx.Lock()
	defer h.viewersMtx.Unlock()
	for _, viewer := range h.viewers {
		viewer.Close()
	}
	h.viewers = make(map[net.Addr]types.ConnectionRTSP)

	if h.demuxer != nil {
		h.demuxer.Close()
		h.demuxer = nil
	}

	if h.buffer != nil {
		h.buffer.Close()
		h.buffer = nil
	}
}

func (h *Haven) PublisherStats() *types.PeerStats {
	h.publisherMtx.RLock()
	defer h.publisherMtx.RUnlock()

	if h.publisher == nil {
		return nil
	}
	stats := peerStats(h.publisher)
	return &stats
}

func (h *Haven) Errors() []types.ActiveError {
	return h.errors.Active()
}

func (h *Haven) EscortStats() []types.PeerStats {
	h.escortMtx.RLock()
	defer h.escortMtx.RUnlock()

	stats := make([]types.PeerStats, 0, len(h.escorts))
	for _, escort := range h.escorts {
		stats = append(stats, peerStats(escort))
	}
	return stats
}

//
// Helper functions
//

func peerStats(conn types.ConnectionSRT) types.PeerStats {
	return types.PeerStats{
		Addr:     conn.GetAddr().String(),
		Type:     conn.GetType(),
		Location: conn.GetLocation(),
		HLSAddr:  conn.GetAdvertisedAddr(),
		SRT:      conn.GetStats(),
		Report:   conn.Reports().Latest(),
	}
}

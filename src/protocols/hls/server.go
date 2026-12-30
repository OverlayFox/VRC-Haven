package hls

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

type Server struct {
	logger zerolog.Logger
	config Config

	listener   net.Listener
	httpServer *http.Server

	haven   types.Haven
	locator types.Locator

	// stream outlives connections, so players keep one playlist across publisher reconnects
	stream     *liveStream
	connection *Connection
	connMtx    sync.Mutex

	// redirects counts playlist requests sent to each escort, keyed by the escort's HLS address
	redirects   map[string]uint64
	redirectMtx sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(upstreamCtx context.Context, logger zerolog.Logger, config Config, haven types.Haven, locator types.Locator) (*Server, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}

	addr := net.JoinHostPort(config.Address, strconv.Itoa(config.Port))
	var lc net.ListenConfig
	listener, err := lc.Listen(upstreamCtx, "tcp", addr)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(upstreamCtx)
	logger = logger.With().Str("component", "hls").Logger()
	s := &Server{
		logger: logger,
		config: config,

		listener: listener,

		haven:   haven,
		locator: locator,

		stream: newLiveStream(logger),

		redirects: make(map[string]uint64),

		ctx:    ctx,
		cancel: cancel,
	}
	s.httpServer = &http.Server{
		Addr:        addr,
		Handler:     s,
		ReadTimeout: 10 * time.Second,
		IdleTimeout: 60 * time.Second,
	}

	return s, nil
}

func (s *Server) Start() {
	s.wg.Go(s.monitor)
	s.wg.Go(func() {
		if err := s.httpServer.Serve(s.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Error().Err(err).Msg("HLS server failed")
		}
	})
	s.logger.Info().Str("address", s.config.Address).Int("port", s.config.Port).Msg("HLS server started")
	if s.config.IsFlagship && s.config.RedirectionTesting {
		s.logger.Warn().Msg("redirection-testing mode is enabled, every player is redirected to an escort and the stream fails while none is connected")
	}
}

func (s *Server) Close() {
	s.cancel()

	ctx, cancel := context.WithTimeout(context.Background(), types.ShutdownTimeout)
	defer cancel()
	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.logger.Warn().Err(err).Msg("HLS clients did not finish in time, closing their connections")
		_ = s.httpServer.Close()
	}
	s.wg.Wait()
	_ = s.listener.Close()

	s.connMtx.Lock()
	if s.connection != nil {
		s.connection.Close()
	}
	s.connMtx.Unlock()

	s.logger.Info().Msg("HLS server stopped")
}

var (
	errPathNotAtRoot     = errors.New("stream path is not at the root")
	errPathNotStreamFile = errors.New("stream path is neither the playlist nor a segment")
)

func validate(urlPath string) error {
	file, ok := strings.CutPrefix(urlPath, "/")
	if !ok || strings.Contains(file, "/") {
		return errPathNotAtRoot
	}
	if file != playlistFilename && !strings.HasSuffix(file, ".ts") {
		return errPathNotStreamFile
	}
	return nil
}

// slowSegmentTransfer is the download time above which a segment takes about as long to fetch as it lasts, which drains the player's buffer.
const slowSegmentTransfer = segmentMinDuration

// responseRecorder captures what was sent to a client, so failed transfers can be logged.
type responseRecorder struct {
	http.ResponseWriter

	status   int
	bytes    int
	writeErr error
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	if err != nil && r.writeErr == nil {
		r.writeErr = err
	}
	return n, err
}

func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec := &responseRecorder{ResponseWriter: w}
	start := time.Now()
	defer func() { s.logRequest(rec, r, time.Since(start)) }()

	s.serveHTTP(rec, r)
}

// logRequest logs a successful response the client did not receive in full or in time, other outcomes are logged where they are decided.
func (s *Server) logRequest(rec *responseRecorder, r *http.Request, duration time.Duration) {
	if rec.status != http.StatusOK && rec.status != http.StatusPartialContent {
		return
	}
	file := strings.TrimPrefix(r.URL.Path, "/")

	var msg string
	contentLength, _ := strconv.Atoi(rec.Header().Get("Content-Length"))
	switch {
	case rec.writeErr != nil || (r.Method != http.MethodHead && rec.bytes < contentLength):
		msg = "HLS response cut short, the client disconnected mid-transfer"
	case strings.HasSuffix(file, ".ts") && duration > slowSegmentTransfer:
		msg = "Slow HLS segment transfer, the client may not keep up with live"
	default:
		return
	}

	event := logClient(s.logger.Warn(), r)
	if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
		event = event.Str("range", rangeHeader)
	}
	if rec.writeErr != nil {
		event = event.AnErr("write_error", rec.writeErr)
	}
	event.Str("method", r.Method).
		Str("file", file).
		Int("status", rec.status).
		Int("bytes", rec.bytes).
		Dur("duration", duration).
		Msg(msg)
}

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	// 1. Dynamic Origin Echoing (Fixes the wildcard redirect trap)
	origin := r.Header.Get("Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
	} else {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}

	// 2. Allow Credentials & Expose Headers (Required for strict CORS redirects)
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Type, Date, Server, Transfer-Encoding")

	// 3. Private Network Access
	w.Header().Set("Access-Control-Allow-Private-Network", "true")

	// 4. Handle Preflight
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS, HEAD")

		if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
			w.Header().Set("Access-Control-Allow-Headers", reqHeaders)
		} else {
			w.Header().Set("Access-Control-Allow-Headers", "*")
		}

		w.WriteHeader(http.StatusNoContent)
		return
	}

	if err := validate(r.URL.Path); err != nil {
		logClient(s.logger.Warn(), r).Err(err).Int("status", http.StatusNotFound).Msg("HLS request validation failed")
		http.Error(w, "invalid stream path", http.StatusNotFound)
		return
	}

	if s.config.IsFlagship && s.tryRedirectToEscort(w, r) {
		return
	}

	conn := s.feedStream(r)
	if conn == nil {
		// No publisher, players still get the playlist held for it to reconnect
		s.stream.handleHTTP(w, r, nil)
		return
	}
	conn.HandleHTTP(w, r)
}

// feedStream returns the connection feeding the stream from the publisher, starting one if needed. It returns nil while no publisher is live.
func (s *Server) feedStream(r *http.Request) *Connection {
	s.connMtx.Lock()
	defer s.connMtx.Unlock()

	if s.connection != nil {
		return s.connection
	}

	conn := NewConnection(s.ctx, s.logger, s.stream)
	if err := s.haven.AddConnection(conn); err != nil {
		conn.Close() // releases its context and any goroutines a partial subscription started
		if !errors.Is(err, types.ErrPublisherNotFound) {
			logClient(s.logger.Error(), r).Err(err).Msg("Failed to hook HLS connection to stream haven")
		}
		return nil
	}
	logClient(s.logger.Info(), r).Msg("Started feeding the HLS stream from the publisher")
	s.connection = conn

	s.wg.Go(func() {
		<-conn.GetCtx().Done()
		// No segment of this publisher may follow the next publisher's discontinuity
		conn.wg.Wait()
		s.stream.endFeed()

		s.connMtx.Lock()
		if s.connection == conn {
			s.connection = nil
		}
		s.connMtx.Unlock()
	})
	return conn
}

// monitor ends the playlist once the publisher does not come back and reports what viewers do, also while no publisher is live.
func (s *Server) monitor() {
	ticker := time.NewTicker(monitorInterval)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			s.stream.tick(now)
		}
	}
}

const errMsgNoEscortToTest = "HLS stream failed: redirection-testing mode is enabled (HLS_REDIRECTION_TESTING) but no escort is connected to redirect to"

func (s *Server) tryRedirectToEscort(w http.ResponseWriter, r *http.Request) bool {
	// Segment names carry this server's playlist session, so an escort can never serve them
	if r.URL.Path != "/"+playlistFilename {
		return false
	}
	if s.config.RedirectionTesting {
		escort := s.haven.GetFirstEscort()
		if escort == nil {
			logClient(s.logger.Error(), r).Int("status", http.StatusServiceUnavailable).Msg(errMsgNoEscortToTest)
			respondUnavailable(w, noStreamRetryAfter, errMsgNoEscortToTest)
			return true // handled (with error)
		}
		s.redirectToEscort(w, r, escort)
		return true
	}
	// A media playlist must not turn into a master playlist while a player follows it
	if s.stream.viewers.isWatching(r) {
		return false
	}

	addr, err := net.ResolveTCPAddr("tcp", r.RemoteAddr)
	if err != nil {
		logClient(s.logger.Error(), r).Err(err).Msg("Failed to resolve client address")
		http.Error(w, "Failed to resolve client address", http.StatusInternalServerError)
		return true // handled (with error)
	}

	location, err := s.locator.GetLocation(addr)
	if err != nil {
		return false // no redirect, continue locally
	}

	escort := s.haven.GetClosestEscort(location)
	if escort == nil || escort.GetAdvertisedAddr() == "" {
		return false // no escort, continue locally
	}

	s.redirectToEscort(w, r, escort)
	return true
}

func (s *Server) redirectToEscort(w http.ResponseWriter, r *http.Request, escort types.ConnectionSRT) {
	target := url.URL{
		Scheme:   "http",
		Host:     escort.GetAdvertisedAddr(),
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
	}

	s.serveManifestRedirect(w, r, &target)
}

func (s *Server) serveManifestRedirect(w http.ResponseWriter, r *http.Request, target *url.URL) {
	setPlaylistHeaders(w)
	w.WriteHeader(http.StatusOK)

	targetURL := target.String()
	if !isValidURL(targetURL) {
		logClient(s.logger.Error(), r).Str("escort", target.Host).Msg("Invalid escort redirect URL")
		return
	}

	manifest := fmt.Sprintf("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=5000000\n%s\n", targetURL)
	_, err := w.Write([]byte(manifest)) // #nosec G705 -- URL validated
	if err != nil {
		logClient(s.logger.Error(), r).Err(err).Msg("Failed to write escort redirect manifest")
		return
	}

	s.redirectMtx.Lock()
	s.redirects[target.Host]++
	s.redirectMtx.Unlock()
	logClient(s.logger.Info(), r).Str("escort", target.Host).Msg("Redirected HLS playlist to escort")
}

func isValidURL(urlStr string) bool {
	parsed, err := url.Parse(urlStr)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

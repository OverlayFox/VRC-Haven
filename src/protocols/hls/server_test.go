package hls_test

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/protocols/hls"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

func TestValidatePath(t *testing.T) {
	valid := []string{
		"/vrchaven.m3u8",
		"/segment_abc_0.ts",
	}
	for _, p := range valid {
		if err := hls.Validate(p); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", p, err)
		}
	}

	invalid := map[string]error{
		"":                                    hls.ErrPathNotAtRoot,
		"vrchaven.m3u8":                       hls.ErrPathNotAtRoot,
		"/ingest/passphrase/vrchaven.m3u8":    hls.ErrPathNotAtRoot,
		"/ingest/passphrase/segment_abc_0.ts": hls.ErrPathNotAtRoot,
		"/":                                   hls.ErrPathNotStreamFile,
		"/index.m3u8":                         hls.ErrPathNotStreamFile,
		"/favicon.ico":                        hls.ErrPathNotStreamFile,
	}
	for p, want := range invalid {
		if err := hls.Validate(p); !errors.Is(err, want) {
			t.Errorf("Validate(%q) = %v, want %v", p, err, want)
		}
	}
}

// The path is rejected before the haven or locator are used, so the server needs neither.
func TestOldCredentialPathNotFound(t *testing.T) {
	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = 0
	config.IsFlagship = true
	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}
	t.Cleanup(s.Close)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("old path got past validation and reached the stream: %v", r)
		}
	}()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ingest/passphrase/index.m3u8", nil))

	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

const escortAddr = "escort.example:8080"

// The stubs embed the interfaces, so a call the test does not expect panics.
type stubEscort struct{ types.ConnectionSRT }

func (stubEscort) GetAdvertisedAddr() string { return escortAddr }

type stubHaven struct {
	types.Haven

	// fed is set once the server hooks into the stream, which it only does to serve a request itself
	fed *bool
}

func (stubHaven) GetClosestEscort(types.Location) types.ConnectionSRT { return stubEscort{} }

func (h stubHaven) AddConnection(types.Connection) error {
	*h.fed = true
	return types.ErrPublisherNotFound
}

type stubLocator struct{}

func (stubLocator) GetLocation(net.Addr) (types.Location, error) {
	return types.Location{Latitude: 52.5, Longitude: 13.4}, nil
}

func newFlagship(t *testing.T, haven types.Haven) *hls.Server {
	t.Helper()

	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = 0
	config.IsFlagship = true
	s, err := hls.New(t.Context(), zerolog.Nop(), config, haven, stubLocator{})
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func serve(s *hls.Server, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestFlagshipRedirectsPlaylistToEscort(t *testing.T) {
	fed := new(bool)
	rec := serve(newFlagship(t, stubHaven{fed: fed}), "/vrchaven.m3u8")

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if *fed {
		t.Error("redirected playlist also reached the flagship's stream")
	}
	if got, want := rec.Header().Get("Content-Type"), "application/vnd.apple.mpegurl"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Cache-Control"), "no-cache, no-store, must-revalidate"; got != want {
		t.Errorf("Cache-Control = %q, want %q", got, want)
	}
	want := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=5000000\nhttp://" + escortAddr + "/vrchaven.m3u8\n"
	if got := rec.Body.String(); got != want {
		t.Errorf("manifest =\n%s\nwant\n%s", got, want)
	}
}

// A segment name carries the flagship's playlist session, so only the flagship can serve it.
func TestFlagshipDoesNotRedirectSegment(t *testing.T) {
	fed := new(bool)
	rec := serve(newFlagship(t, stubHaven{fed: fed}), "/segment_abc_0.ts")

	if loc := rec.Header().Get("Location"); loc != "" {
		t.Errorf("segment redirected to %q, want it served by the flagship", loc)
	}
	if !*fed {
		t.Error("segment never reached the flagship's stream")
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404 from the flagship's own stream", rec.Code)
	}
}

type lateEscortHaven struct {
	stubHaven

	connected bool
}

func (h *lateEscortHaven) GetClosestEscort(types.Location) types.ConnectionSRT {
	if !h.connected {
		return nil
	}
	return stubEscort{}
}

func TestFlagshipDoesNotRedirectWatchingViewer(t *testing.T) {
	haven := &lateEscortHaven{fed: new(bool)}
	s := newFlagship(t, haven)
	for range hls.PlaylistMinSegments {
		s.Stream().AddSegment(2 * time.Second)
	}

	request := func(remoteAddr string) string {
		req := httptest.NewRequest(http.MethodGet, "/vrchaven.m3u8", nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		return rec.Body.String()
	}

	if got := request("192.0.2.1:1000"); !strings.Contains(got, "#EXTINF") {
		t.Fatalf("first request got no media playlist:\n%s", got)
	}

	haven.connected = true
	// A short pause must not make the flagship forget the viewer
	s.Stream().Tick(time.Now().Add(10 * time.Second))
	if got := request("192.0.2.1:2000"); !strings.Contains(got, "#EXTINF") || strings.Contains(got, "#EXT-X-STREAM-INF") {
		t.Errorf("watching viewer was redirected:\n%s", got)
	}
	if got := request("192.0.2.2:1000"); !strings.Contains(got, "#EXT-X-STREAM-INF") {
		t.Errorf("new viewer was not redirected:\n%s", got)
	}
}

// testingHaven leaves out GetClosestEscort, so looking at distances panics.
type testingHaven struct {
	types.Haven

	escort types.ConnectionSRT
}

func (h *testingHaven) GetFirstEscort() types.ConnectionSRT { return h.escort }

func TestRedirectionTesting(t *testing.T) {
	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = 0
	config.IsFlagship = true
	config.RedirectionTesting = true
	haven := &testingHaven{}
	s, err := hls.New(t.Context(), zerolog.Nop(), config, haven, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	rec := serve(s, "/vrchaven.m3u8")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d without an escort, want 503", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After without an escort")
	}
	for _, want := range []string{"redirection-testing", "no escort is connected"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("error %q does not mention %q", rec.Body.String(), want)
		}
	}

	haven.escort = stubEscort{}
	rec = serve(s, "/vrchaven.m3u8")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "http://"+escortAddr+"/vrchaven.m3u8") {
		t.Errorf("status %d, player was not redirected to the escort:\n%s", rec.Code, rec.Body.String())
	}
}

func TestCloseDoesNotWaitForStalledClient(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = l.Addr().(*net.TCPAddr).Port
	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Start()

	var client net.Conn
	for range 100 {
		if client, err = net.Dial("tcp", addr); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	// A request that never completes keeps the connection active
	if _, err := client.Write([]byte("GET /vrchaven.m3u8 HTTP/1.1\r\n")); err != nil {
		t.Fatal(err)
	}

	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(types.ShutdownTimeout + 1500*time.Millisecond):
		t.Fatal("Close is blocked by a stalled client")
	}
}

func TestNewFailsWhenPortInUse(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = occupied.Addr().(*net.TCPAddr).Port

	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err == nil {
		s.Close()
		t.Fatalf("New succeeded while port %d was already in use", config.Port)
	}
}

func TestNewBindsPortAndServes(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = port

	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}

	if dup, dupErr := net.Listen("tcp", addr); dupErr == nil {
		_ = dup.Close()
		s.Close()
		t.Fatalf("port %d was not bound by New", port)
	}

	s.Start()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/invalid", nil)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.Close()
		t.Fatalf("request to started HLS server failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		s.Close()
		t.Fatalf("status %d, want 404", resp.StatusCode)
	}

	s.Close()

	rebound, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port %d was still in use after Close: %v", port, err)
	}
	_ = rebound.Close()
}

func TestCloseWithoutStartReleasesPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = port

	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}
	s.Close()

	rebound, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port %d was still in use after Close without Start: %v", port, err)
	}
	_ = rebound.Close()
}

func TestStartAndCloseImmediately(t *testing.T) {
	var config hls.Config
	config.SetDefaults()
	config.Address = "127.0.0.1"
	config.Port = 0

	for range 20 {
		s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
		if err != nil {
			t.Fatalf("create HLS server: %v", err)
		}
		s.Start()
		s.Close()
	}
}

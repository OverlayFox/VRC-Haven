package hls_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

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

	invalid := []string{
		"",
		"/",
		"vrchaven.m3u8",
		"/index.m3u8",
		"/ingest/passphrase/vrchaven.m3u8",
		"/ingest/passphrase/segment_abc_0.ts",
		"/favicon.ico",
	}
	for _, p := range invalid {
		if err := hls.Validate(p); err == nil {
			t.Errorf("Validate(%q) = nil, want error", p)
		}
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
	config.IsFlagship = true
	s, err := hls.New(t.Context(), zerolog.Nop(), config, haven, stubLocator{})
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}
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

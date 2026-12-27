package hls_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/protocols/hls"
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
	config.IsFlagship = true
	s, err := hls.New(t.Context(), zerolog.Nop(), config, nil, nil)
	if err != nil {
		t.Fatalf("create HLS server: %v", err)
	}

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

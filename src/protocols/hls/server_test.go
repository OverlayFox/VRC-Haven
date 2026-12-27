package hls_test

import (
	"testing"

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

package hls

import (
	"errors"
	"net/http"

	"github.com/bluenviron/mediacommon/v2/pkg/codecs/mpeg4audio"
	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

var ErrSPSPPSNotFound = errors.New("SPS/PPS not found in video frame")

// ExtractSPSPPS takes a video frame and extracts the SPS and PPS NAL units from it.
func ExtractSPSPPS(frame types.Frame) (sps, pps []byte, err error) {
	codec.SplitFrame(frame.Data(), func(nalu []byte) bool {
		if len(nalu) == 0 {
			return true
		}
		naluType := nalu[0] & 0x1F

		switch naluType {
		case naluTypeSPS:
			sps = make([]byte, len(nalu))
			copy(sps, nalu)
		case naluTypePPS:
			pps = make([]byte, len(nalu))
			copy(pps, nalu)
		}

		return len(sps) == 0 || len(pps) == 0
	})

	if len(sps) == 0 || len(pps) == 0 {
		return nil, nil, ErrSPSPPSNotFound
	}

	return sps, pps, nil
}

func ExtractASC(frame types.Frame) (asc *mpeg4audio.AudioSpecificConfig, err error) {
	if frame.Header().Cid != codec.CODECID_AUDIO_AAC {
		return nil, errors.New("frame is not AAC audio")
	}

	data := frame.Data()
	if len(data) < types.ADTSHeaderSize {
		return nil, errors.New("audio frame too short to contain valid ADTS header")
	}

	if data[0] != 0xFF || (data[1]&0xF0) != 0xF0 {
		return nil, errors.New("not an ADTS frame")
	}

	profile := ((data[2] >> 6) & 0x3) + 1 // AAC object type
	sampleRateIdx := (data[2] >> 2) & 0xF
	channelConfig := ((data[2] & 0x1) << 2) | ((data[3] >> 6) & 0x3)

	return &mpeg4audio.AudioSpecificConfig{
		Type:          mpeg4audio.ObjectType(profile),
		SampleRate:    codec.AAC_Sampling_Idx[sampleRateIdx],
		ChannelConfig: channelConfig,
	}, nil
}

func toTicks(nanos int64) int64 {
	return (nanos * tsClockRate) / 1000000000
}

// behindLive returns how many segments v is behind the newest one. info is only valid if hasInfo is set.
func (v *viewer) behindLive(info playlistInfo, hasInfo bool) (uint64, bool) {
	if !hasInfo || v.segmentRequests == 0 || info.newestSeq < v.lastSegmentSeq {
		return 0, false
	}
	return info.newestSeq - v.lastSegmentSeq, true
}

func setPlaylistHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
}

func respondUnavailable(w http.ResponseWriter, retryAfter, msg string) {
	w.Header().Set("Retry-After", retryAfter)
	http.Error(w, msg, http.StatusServiceUnavailable)
}

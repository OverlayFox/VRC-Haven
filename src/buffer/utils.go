package buffer

import (
	"encoding/binary"
	"errors"

	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

func isIDR(nalu []byte) bool {
	return codec.H264NaluType(nalu) == codec.H264_NAL_I_SLICE && codec.IsH264IDRFrame(nalu)
}

func decommissionAll(frames []types.Frame) {
	for _, frame := range frames {
		frame.Decommission()
	}
}

func CloseAndDrain(ch chan types.Frame) {
	close(ch)
	for frame := range ch {
		if frame != nil {
			frame.Decommission()
		}
	}
}

func DetectH264Format(data []byte) (types.FrameFormat, error) {
	if len(data) == 0 {
		return types.FrameFormatUnknown, errors.New("empty data")
	}
	start, _ := codec.FindStartCode(data, 0)
	if start != -1 {
		return types.FrameFormatAnnexB, nil
	}
	if len(data) >= 4 {
		nalLen := binary.BigEndian.Uint32(data[:4])
		if nalLen > 0 && nalLen < 10*1024*1024 && int(nalLen)+4 <= len(data) {
			return types.FrameFormatAVCC, nil
		}
	}
	return types.FrameFormatUnknown, errors.New("cannot detect H.264 format")
}

package multiplexer

import (
	"errors"
	"time"
)

const (
	// maxKeyframeInterval leaves room for dropped frames. HLS rounds segments below 1.5s down to a target duration of 1s.
	maxKeyframeInterval = 1500 * time.Millisecond
	// keyframeGracePeriod is how long the interval may be wrong, encoders like OBS need a moment to settle after they start.
	keyframeGracePeriod = 5 * time.Second
	// maxFrameGap is the longest step between two frames that still counts as the same timeline.
	maxFrameGap = time.Second
)

var ErrKeyframeInterval = errors.New("keyframe interval is longer than 1s, set the keyframe interval to 1s in the encoder")

// keyframeChecker uses the stream's own clock, so network jitter does not change the measured interval.
type keyframeChecker struct {
	started      bool
	lastDts      time.Duration
	lastKeyframe time.Duration
	// lastOnTime is the last keyframe that did not come too late
	lastOnTime time.Duration
}

func (k *keyframeChecker) check(dts time.Duration, isKeyframe bool) error {
	gap := dts - k.lastDts
	k.lastDts = dts
	if !k.started || gap < 0 || gap > maxFrameGap {
		k.started = true
		k.lastKeyframe = dts
		k.lastOnTime = dts
		return nil
	}

	late := dts-k.lastKeyframe >= maxKeyframeInterval
	if late && dts-k.lastOnTime >= keyframeGracePeriod {
		return ErrKeyframeInterval
	}
	if isKeyframe {
		k.lastKeyframe = dts
		if !late {
			k.lastOnTime = dts
		}
	}
	return nil
}

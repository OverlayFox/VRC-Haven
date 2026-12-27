package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	Interval   = time.Second
	staleAfter = 3 * Interval

	// version only changes when a report can no longer be read by an older peer, new fields don't need it.
	version byte = 1

	// maxSize keeps a report in one SRT packet, gosrt splits larger writes. 1316 is the smallest payload gosrt uses.
	maxSize = 1316
)

// header starts every report. 'V' is not the MPEG-TS sync byte 0x47, so a report can't be mistaken for stream data.
var header = []byte{'V', 'H', version}

var (
	ErrNotReport          = errors.New("not a report")
	ErrUnsupportedVersion = errors.New("unsupported report version")
	ErrTooLarge           = fmt.Errorf("report is larger than %d bytes", maxSize)
)

func Encode(r types.Report) ([]byte, error) {
	body, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	data := append(bytes.Clone(header), body...)
	if len(data) > maxSize {
		return nil, ErrTooLarge
	}
	return data, nil
}

func Decode(data []byte) (types.Report, error) {
	if len(data) < len(header) || !bytes.Equal(data[:2], header[:2]) {
		return types.Report{}, ErrNotReport
	}
	if data[2] != version {
		return types.Report{}, fmt.Errorf("%w: %d", ErrUnsupportedVersion, data[2])
	}

	var r types.Report
	if err := json.Unmarshal(data[len(header):], &r); err != nil {
		return types.Report{}, fmt.Errorf("decode report: %w", err)
	}
	return r, nil
}

type channel struct {
	// w is not safe for concurrent writes, sendMtx guards it. Nothing else may write to w while reports are sent.
	w       io.Writer
	sendMtx sync.Mutex

	mtx        sync.Mutex
	latest     types.Report
	receivedAt time.Time
}

func NewChannel(w io.Writer) types.ReportChannel {
	return &channel{w: w}
}

func (c *channel) Send(r types.Report) error {
	data, err := Encode(r)
	if err != nil {
		return err
	}

	c.sendMtx.Lock()
	defer c.sendMtx.Unlock()
	_, err = c.w.Write(data)
	return err
}

func (c *channel) Receive(data []byte) (types.Report, error) {
	r, err := Decode(data)
	if err != nil {
		return types.Report{}, err
	}

	c.mtx.Lock()
	c.latest = r
	c.receivedAt = time.Now()
	c.mtx.Unlock()
	return r, nil
}

func (c *channel) Latest() *types.ReportStatus {
	return c.latestAt(time.Now())
}

func (c *channel) latestAt(now time.Time) *types.ReportStatus {
	c.mtx.Lock()
	defer c.mtx.Unlock()

	if c.receivedAt.IsZero() {
		return nil
	}
	age := now.Sub(c.receivedAt)
	return &types.ReportStatus{
		Report: c.latest,
		AgeMs:  age.Milliseconds(),
		Stale:  age > staleAfter,
	}
}

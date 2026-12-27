package types

type ReportKind string

const (
	ReportKindStats    ReportKind = "stats"
	ReportKindShutdown ReportKind = "shutdown"
)

// Report is what an escort tells its flagship over their SRT connection.
type Report struct {
	Kind          ReportKind `json:"kind"`
	Viewers       int        `json:"viewers"`
	MaxUploadMbps float64    `json:"max_upload_mbps"` // 0 when the escort has no limit set
	Reason        string     `json:"reason,omitempty"`
}

// ReportStatus is the latest report received on a connection.
type ReportStatus struct {
	Report

	AgeMs int64 `json:"age_ms"`
	Stale bool  `json:"stale"`
}

// ReportChannel sends and receives reports on one SRT connection.
type ReportChannel interface {
	Send(Report) error
	// Receive decodes a packet's payload and keeps it as the latest report if it is one.
	Receive(data []byte) (Report, error)
	// Latest returns the newest report received, nil if none arrived yet.
	Latest() *ReportStatus
}

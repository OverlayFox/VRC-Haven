package types

type Haven interface {
	GetStreamID() string
	GetPassphrase() string
	GetPublisher() (ConnectionSRT, error)
	// PublisherRejection returns why a connecting publisher must be rejected, or nil. Only one socket is rejected per disconnect, the next one gets through.
	PublisherRejection(peerSocketID uint32) error

	AddConnection(Connection) error

	GetClosestEscort(Location) ConnectionSRT
	// GetFirstEscort returns the longest connected escort, wherever it is. Nil while none is connected.
	GetFirstEscort() ConnectionSRT

	// PublisherStats returns the stream's source, the publisher on a flagship or the upstream flagship on an escort. Nil while none is connected.
	PublisherStats() *PeerStats
	EscortStats() []PeerStats
	// Errors returns the problems that currently keep the stream from working.
	Errors() []ActiveError

	Close()
}

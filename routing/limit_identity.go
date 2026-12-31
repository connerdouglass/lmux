package routing

// LimitIdentity names one limit() expression for shared concurrency state across reloads.
type LimitIdentity struct {
	PublicModel   string
	Path          string
	Upstream      string
	UpstreamModel string
	Max           int32
}

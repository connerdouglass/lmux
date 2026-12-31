package routing

// LimitIdentity names one limit() expression for shared concurrency state across reloads.
// Capacity is not part of identity; it can change on reload without losing in-flight counts.
type LimitIdentity struct {
	PublicModel   string
	Path          string
	Upstream      string
	UpstreamModel string
}

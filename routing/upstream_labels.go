package routing

// UpstreamLabels returns Prometheus upstream labels for a routing candidate.
func UpstreamLabels(m Model) (upstream, upstreamModel string) {
	for m != nil {
		if ul, ok := m.(interface {
			UpstreamMetricLabels() (string, string)
		}); ok {
			return ul.UpstreamMetricLabels()
		}
		inner, ok := m.(interface{ InnerForMetrics() Model })
		if !ok {
			break
		}
		m = inner.InnerForMetrics()
	}
	if m == nil {
		return "unknown", "unknown"
	}
	name := m.Label()
	return name, name
}

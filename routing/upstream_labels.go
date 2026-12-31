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
		next := inner.InnerForMetrics()
		if next == nil {
			break
		}
		m = next
	}
	if m == nil {
		return "unknown", "unknown"
	}
	name := m.Label()
	if routingCombinatorMetricLabel(name) {
		return MetricsNoUpstream, MetricsNoUpstream
	}
	return name, name
}

func routingCombinatorMetricLabel(label string) bool {
	switch label {
	case "priority", "random", "race", "loaded", "healthy",
		"if", "override", "match", "classify", "label", "limit":
		return true
	default:
		return false
	}
}

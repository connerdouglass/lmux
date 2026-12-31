package metrics

import (
	"sort"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// LabelSetKey returns a canonical key for a label set (sorted by name).
func LabelSetKey(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for i, name := range names {
		if i > 0 {
			b.WriteByte('\x00')
		}
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(labels[name])
	}
	return b.String()
}

// MetricLabelMap extracts label values from a collected metric by name.
func MetricLabelMap(m *dto.Metric, names []string) map[string]string {
	if m == nil || len(names) == 0 {
		return nil
	}
	out := make(map[string]string, len(names))
	if m.Label == nil {
		return out
	}
	byName := make(map[string]string, len(m.Label))
	for _, lp := range m.Label {
		byName[lp.GetName()] = lp.GetValue()
	}
	for _, name := range names {
		out[name] = byName[name]
	}
	return out
}

// PruneGaugeVecLabels removes series whose LabelSetKey is not in active.
func PruneGaugeVecLabels(vec *prometheus.GaugeVec, labelNames []string, active map[string]struct{}) {
	pruneVecLabels(vec, labelNames, active)
}

func pruneVecLabels(vec prometheus.Collector, labelNames []string, active map[string]struct{}) {
	if active == nil {
		active = map[string]struct{}{}
	}
	metricChan := make(chan prometheus.Metric, 64)
	go func() {
		vec.Collect(metricChan)
		close(metricChan)
	}()

	for m := range metricChan {
		var dtoMetric dto.Metric
		if err := m.Write(&dtoMetric); err != nil {
			continue
		}
		labelMap := MetricLabelMap(&dtoMetric, labelNames)
		if _, ok := active[LabelSetKey(labelMap)]; ok {
			continue
		}
		switch v := vec.(type) {
		case *prometheus.GaugeVec:
			v.Delete(labelMap)
		case *prometheus.CounterVec:
			v.Delete(labelMap)
		}
	}
}

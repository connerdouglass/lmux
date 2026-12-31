package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// PruneGaugeVec removes label sets not present in active from vec.
func PruneGaugeVec(vec *prometheus.GaugeVec, active map[string]struct{}, key func([]string) string) {
	keep := func(labels []string) bool {
		_, ok := active[key(labels)]
		return ok
	}
	pruneCollector(vec, keep)
}

// PruneCounterVec removes label sets not present in active from vec.
func PruneCounterVec(vec *prometheus.CounterVec, active map[string]struct{}, key func([]string) string) {
	keep := func(labels []string) bool {
		_, ok := active[key(labels)]
		return ok
	}
	pruneCollector(vec, keep)
}

func pruneCollector(vec prometheus.Collector, keep func([]string) bool) {
	metricChan := make(chan prometheus.Metric, 64)
	go func() {
		vec.Collect(metricChan)
		close(metricChan)
	}()

	var toDelete [][]string
	for m := range metricChan {
		var dtoMetric dto.Metric
		if err := m.Write(&dtoMetric); err != nil {
			continue
		}
		labels := metricLabelValues(&dtoMetric)
		if !keep(labels) {
			toDelete = append(toDelete, labels)
		}
	}

	switch v := vec.(type) {
	case *prometheus.GaugeVec:
		for _, labels := range toDelete {
			v.DeleteLabelValues(labels...)
		}
	case *prometheus.CounterVec:
		for _, labels := range toDelete {
			v.DeleteLabelValues(labels...)
		}
	}
}

func metricLabelValues(m *dto.Metric) []string {
	if m == nil || m.Label == nil {
		return nil
	}
	out := make([]string, len(m.Label))
	for i, lp := range m.Label {
		out[i] = lp.GetValue()
	}
	return out
}

package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// PruneGaugeVec removes gauge series whose labels are not listed in active.
// active keys must come from metrics.LabelSetKey.
func PruneGaugeVec(vec *prometheus.GaugeVec, labelNames []string, active map[string]struct{}) {
	pruneVec(vec, labelNames, active)
}

// PruneCounterVec removes counter series whose labels are not listed in active.
func PruneCounterVec(vec *prometheus.CounterVec, labelNames []string, active map[string]struct{}) {
	pruneVec(vec, labelNames, active)
}

func pruneVec(vec prometheus.Collector, labelNames []string, active map[string]struct{}) {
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

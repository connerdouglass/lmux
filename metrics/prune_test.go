package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestPruneGaugeVecLabelsRemovesStaleSeries(t *testing.T) {
	vec := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "lmux_test_prune_gauge",
		Help: "test",
	}, []string{"upstream", "label"})

	Registry.MustRegister(vec)

	vec.WithLabelValues("keep", "a").Set(1)
	vec.WithLabelValues("drop", "b").Set(1)

	active := map[string]struct{}{
		LabelSetKey(map[string]string{"upstream": "keep", "label": "a"}): {},
	}
	PruneGaugeVec(vec, []string{"upstream", "label"}, active)

	if got := CollectorValue(vec.WithLabelValues("keep", "a")); got != 1 {
		t.Fatalf("keep series = %v, want 1", got)
	}
	if got := CollectorValue(vec.WithLabelValues("drop", "b")); got != 0 {
		t.Fatalf("stale series value = %v, want 0", got)
	}
}

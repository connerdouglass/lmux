package metrics

import (
	"fmt"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

// CollectorValue returns the current value of a counter or gauge metric.
// It is intended for tests that assert on the dedicated metrics registry.
func CollectorValue(m prometheus.Metric) float64 {
	pb := &dto.Metric{}
	if err := m.Write(pb); err != nil {
		panic(fmt.Sprintf("metrics: write metric: %v", err))
	}
	if c := pb.GetCounter(); c != nil {
		return c.GetValue()
	}
	if g := pb.GetGauge(); g != nil {
		return g.GetValue()
	}
	panic("metrics: collector is not a counter or gauge")
}

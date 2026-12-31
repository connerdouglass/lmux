package server

import (
	"github.com/connerdouglass/lmux/metrics"
)

func recordRejectedChatRequest(model string, status int) {
	label := model
	if label == "" {
		label = metrics.UnknownPublicModel
	}
	metrics.RequestsTotal.WithLabelValues(label, metrics.RequestStatusLabel(status)).Inc()
}

package metrics

import "context"

type ctxKey int

const publicModelKey ctxKey = iota

// WithPublicModel stores the configured public model name on the context.
func WithPublicModel(ctx context.Context, model string) context.Context {
	if model == "" {
		model = UnknownPublicModel
	}
	return context.WithValue(ctx, publicModelKey, model)
}

// PublicModelFromContext returns the public model label for metrics.
func PublicModelFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(publicModelKey).(string); ok && v != "" {
		return v
	}
	return UnknownPublicModel
}

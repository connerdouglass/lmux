package routing

import (
	"context"
	"net/http"
)

type Model interface {
	Label() string
	Startup(rootCtx context.Context) error
	Invoke(req *http.Request) (*http.Response, error)
	Ping(ctx context.Context) (bool, error)
	Loaded(ctx context.Context) (bool, error)
}

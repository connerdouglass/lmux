package routing

import (
	"context"
	"net/http"
)

type Model interface {
	Startup(rootCtx context.Context) error
	Invoke(req *http.Request) (*http.Response, error)
	Ping(ctx context.Context) (bool, error)
}

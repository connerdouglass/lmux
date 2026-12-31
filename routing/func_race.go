package routing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/connerdouglass/lmux/logging"
)

func Race(models ...Model) Model {
	return &raceModel{
		models: models,
	}
}

type raceModel struct {
	models      []Model
	startupOnce startupOnce
}

func (rm *raceModel) Label() string {
	return "race"
}

func (rm *raceModel) routingChildModels() []Model {
	return rm.models
}

func (rm *raceModel) Startup(ctx context.Context) error {
	return rm.startupOnce.Startup(ctx, rm.models)
}

func (rm *raceModel) Invoke(req *http.Request) (*http.Response, error) {
	logger := logging.FromContext(req.Context())
	logger.Debug("invoking race model", "candidates", len(rm.models))

	if len(rm.models) == 0 {
		return nil, ErrNoModels
	}

	type invokeResult struct {
		index int
		res   *http.Response
		err   error
	}

	results := make(chan invokeResult)
	done := make(chan struct{})
	cancels := make([]context.CancelFunc, len(rm.models))

	winner := -1

	defer func() {
		close(done)

		for i, cancel := range cancels {
			if i != winner {
				cancel()
			}
		}
	}()

	for i, model := range rm.models {
		ctx, cancel := context.WithCancel(req.Context())
		cancels[i] = cancel

		go func() {
			var res *http.Response
			var err error

			func() {
				defer func() {
					if p := recover(); p != nil {
						slog.Error("panic in race candidate",
							"index", i,
							"panic", p,
							"stack", string(debug.Stack()),
						)
						err = fmt.Errorf("race candidate %d panic: %v", i, p)
					}
				}()

				res, err = model.Invoke(req.WithContext(ctx))
				if err == nil {
					res, err = awaitFirstToken(res)
				}
			}()

			select {
			case results <- invokeResult{
				index: i,
				res:   res,
				err:   err,
			}:
				// Ownership transferred to receiver.

			case <-done:
				// The race has already ended.
				if res != nil {
					CloseBody(res.Body)
				}
			}
		}()
	}

	var allErrors []error
	lastFailedIndex := -1

	for remaining := len(rm.models); remaining > 0; remaining-- {
		select {
		case result := <-results:
			if result.err == nil &&
				result.res != nil &&
				result.res.Body != nil {

				winner = result.index
				logger.Debug("race candidate won", "index", winner)

				result.res.Body = &cancelReadCloser{
					ReadCloser: result.res.Body,
					cancel:     cancels[winner],
				}

				return result.res, nil
			}

			if result.res != nil {
				CloseBody(result.res.Body)
			}

			cancels[result.index]()

			err := result.err
			if err == nil {
				err = ErrInvalidResponse
			}

			logger.Warn("race candidate failed",
				"index", result.index,
				"error", err,
			)

			lastFailedIndex = result.index

			if remaining > 1 {
				RecordFailover(req, rm.models[result.index], err)
			}

			allErrors = append(allErrors, fmt.Errorf(
				"race candidate %d: %w",
				result.index,
				err,
			))

		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}

	if len(allErrors) == 0 {
		return nil, ErrInvalidResponse
	}
	if lastFailedIndex < 0 {
		return nil, errors.Join(allErrors...)
	}
	return nil, wrapFailedCandidate(rm.models[lastFailedIndex], errors.Join(allErrors...))
}

func (rm *raceModel) Ping(ctx context.Context) (bool, error) {
	return pingAny(ctx, rm.models)
}

func (rm *raceModel) Loaded(ctx context.Context) (bool, error) {
	return loadedAny(ctx, rm.models)
}

type cancelReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (rc *cancelReadCloser) Close() error {
	defer rc.cancel()
	return rc.ReadCloser.Close()
}

func awaitFirstToken(res *http.Response) (*http.Response, error) {
	if res == nil || res.Body == nil {
		return res, ErrInvalidResponse
	}

	buf := make([]byte, 4096)
	n, err := res.Body.Read(buf)
	if n == 0 {
		_ = res.Body.Close()
		if err == nil || err == io.EOF {
			return nil, ErrInvalidResponse
		}
		return nil, err
	}

	res.Body = &prefixReadCloser{
		prefix: append([]byte(nil), buf[:n]...),
		rest:   res.Body,
	}
	return res, nil
}

type prefixReadCloser struct {
	prefix []byte
	rest   io.ReadCloser
}

func (r *prefixReadCloser) Read(p []byte) (int, error) {
	if len(r.prefix) > 0 {
		n := copy(p, r.prefix)
		r.prefix = r.prefix[n:]
		return n, nil
	}
	return r.rest.Read(p)
}

func (r *prefixReadCloser) Close() error {
	return r.rest.Close()
}

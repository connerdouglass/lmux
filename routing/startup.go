package routing

import (
	"context"
	"fmt"
	"sync"
)

type startupOnce struct {
	once sync.Once
	err  error
}

func (s *startupOnce) Startup(ctx context.Context, models []Model) error {
	s.once.Do(func() {
		for _, model := range models {
			if err := model.Startup(ctx); err != nil {
				s.err = fmt.Errorf("startup model %q: %w", model.Label(), err)
				return
			}
		}
	})
	return s.err
}

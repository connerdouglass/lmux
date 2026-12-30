package routing

import "context"

func pingAny(ctx context.Context, models []Model) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	chanResults := make(chan bool, len(models))

	for _, model := range models {
		go func() {
			healthy, err := model.Ping(ctx)
			chanResults <- healthy && err == nil
		}()
	}

	for range models {
		select {
		case healthy := <-chanResults:
			if healthy {
				return true, nil
			}
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}

	return false, nil
}

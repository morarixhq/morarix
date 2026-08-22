// Package checkers holds the concrete validation.Checker implementations,
// one per dependency type Morarix can provision for real.
package checkers

import (
	"context"
	"fmt"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
)

// pollUntilHealthy is the one poll-loop implementation every Checker in
// this package shares: try probe immediately, then retry every
// pollInterval until it succeeds or ctx is done. This is deliberately not
// a single-shot check — see internal/validation's package doc for why.
func pollUntilHealthy(ctx context.Context, pollInterval time.Duration, probe func(context.Context) error) (graph.Health, error) {
	var lastErr error
	if err := probe(ctx); err == nil {
		return graph.HealthHealthy, nil
	} else {
		lastErr = err
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return graph.HealthFailed, fmt.Errorf("did not become healthy: %w (last probe error: %v)", ctx.Err(), lastErr)
		case <-ticker.C:
			if err := probe(ctx); err == nil {
				return graph.HealthHealthy, nil
			} else {
				lastErr = err
			}
		}
	}
}

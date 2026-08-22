package checkers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// RESTChecker implements a GET check against WireMock's own health
// endpoint — the default container image used for fidelity:real
// rest-api dependencies.
type RESTChecker struct{}

func (c *RESTChecker) Type() graph.DependencyType { return graph.TypeRESTAPI }

func (c *RESTChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	url := fmt.Sprintf("http://%s:%d/__admin/health", b.Host, b.HostPort)

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("GET %s returned %d", url, resp.StatusCode)
		}
		return nil
	})
}

package checkers

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// PostgresChecker implements a TCP connect + SELECT 1 check.
type PostgresChecker struct{}

func (c *PostgresChecker) Type() graph.DependencyType { return graph.TypePostgres }

func (c *PostgresChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		conn, err := pgx.Connect(ctx, dsn)
		if err != nil {
			return err
		}
		defer conn.Close(ctx)
		var one int
		return conn.QueryRow(ctx, "SELECT 1").Scan(&one)
	})
}

package checkers

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// MySQLChecker implements a TCP connect + SELECT 1 check.
type MySQLChecker struct{}

func (c *MySQLChecker) Type() graph.DependencyType { return graph.TypeMySQL }

func (c *MySQLChecker) Check(ctx context.Context, b provisioning.Binding, pollInterval time.Duration) (graph.Health, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s",
		b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return graph.HealthFailed, fmt.Errorf("opening mysql handle: %w", err)
	}
	defer db.Close()

	return pollUntilHealthy(ctx, pollInterval, func(ctx context.Context) error {
		var one int
		return db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
	})
}

package seeders

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// PostgresSeeder applies a seed file's raw SQL via pgx's simple query
// protocol, which — unlike database/sql — supports multiple
// semicolon-separated statements in a single Exec, so a plain
// schema.sql/data.sql with several CREATE TABLE / INSERT statements works
// with no statement-splitting on Morarix's side.
type PostgresSeeder struct{}

func (s *PostgresSeeder) Type() graph.DependencyType { return graph.TypePostgres }

func (s *PostgresSeeder) Seed(ctx context.Context, b provisioning.Binding, sql string) error {
	dsn := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connecting: %w", err)
	}
	defer conn.Close(ctx)

	if _, err := conn.Exec(ctx, sql); err != nil {
		return fmt.Errorf("executing seed sql: %w", err)
	}
	return nil
}

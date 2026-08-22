package seeders

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/go-sql-driver/mysql"
	"github.com/morarixhq/morarix/internal/graph"
	"github.com/morarixhq/morarix/internal/provisioning"
)

// MySQLSeeder applies a seed file's raw SQL. The go-sql-driver/mysql
// driver requires multiStatements=true in the DSN to run more than one
// statement per Exec — set only for this seeding connection, not the
// application's own connection string.
type MySQLSeeder struct{}

func (s *MySQLSeeder) Type() graph.DependencyType { return graph.TypeMySQL }

func (s *MySQLSeeder) Seed(ctx context.Context, b provisioning.Binding, sqlText string) error {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?multiStatements=true",
		b.Credentials["user"], b.Credentials["password"], b.Host, b.HostPort, b.Credentials["database"])

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("opening mysql handle: %w", err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, sqlText); err != nil {
		return fmt.Errorf("executing seed sql: %w", err)
	}
	return nil
}

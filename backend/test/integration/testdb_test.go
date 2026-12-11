//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The integration tests run against a dedicated database, never the dev
// stack's: by default saga_test on hospital a's Postgres (make up), dropped,
// recreated and migrated once per test run. SAGA_TEST_DATABASE_URL points them
// elsewhere; a database named "saga" (the dev stack's) is refused.
const defaultTestDatabaseURL = "postgres://saga:saga@localhost:5441/saga_test?sslmode=disable"

var (
	testDBOnce sync.Once
	testDBURL  string
	testDBErr  error
)

// testDatabaseURL returns the URL of a freshly migrated test database.
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	testDBOnce.Do(func() { testDBURL, testDBErr = prepareTestDatabase(context.Background()) })
	if testDBErr != nil {
		t.Fatal(testDBErr)
	}
	return testDBURL
}

func prepareTestDatabase(ctx context.Context) (string, error) {
	raw := os.Getenv("SAGA_TEST_DATABASE_URL")
	if raw == "" {
		raw = defaultTestDatabaseURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("test database url: %w", err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" || name == "saga" {
		return "", fmt.Errorf("test database %q: refusing to use the dev stack's database; use a dedicated one such as saga_test", name)
	}

	admin := *u
	admin.Path = "/postgres"
	conn, err := pgx.Connect(ctx, admin.String())
	if err != nil {
		return "", fmt.Errorf("test database server %s is not reachable (start it with make up): %w", u.Host, err)
	}
	defer conn.Close(ctx)
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
		return "", fmt.Errorf("drop %s: %w", name, err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		return "", fmt.Errorf("create %s: %w", name, err)
	}
	if err := migrate(ctx, raw); err != nil {
		return "", err
	}
	return raw, nil
}

// migrate applies the Up section of every goose migration in order.
func migrate(ctx context.Context, dbURL string) error {
	files, err := filepath.Glob(filepath.Join("..", "..", "db", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no migrations found: %v", err)
	}
	sort.Strings(files)
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		up, _, _ := strings.Cut(string(b), "-- +goose Down")
		if _, err := conn.Exec(ctx, up, pgx.QueryExecModeSimpleProtocol); err != nil {
			return fmt.Errorf("migration %s: %w", filepath.Base(f), err)
		}
	}
	return nil
}

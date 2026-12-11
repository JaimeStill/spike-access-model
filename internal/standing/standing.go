package standing

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"time"

	"github.com/standards-lab/go-core/process"
	"github.com/standards-lab/go-database"
	"github.com/standards-lab/go-database/postgres"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"
	pgdialect "github.com/standards-lab/sqlate/postgres"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/loader"
	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/internal/schema"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maintenance = "postgres"

//go:embed statements/*.sql
var statementFiles embed.FS

// Run loads the size that args name and returns the process exit code. A
// missing or unknown size is a usage error, reported on stderr before the
// configuration is read. A load prints one line on stdout: the database, its
// documents, and the time taken. A failure is reported on stderr, and leaves
// any database under the final name complete.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	t, err := parse(args)
	if err != nil {
		return process.Usage(stderr, err.Error()+"\n\n"+usage)
	}
	cfg, err := config.Load()
	if err != nil {
		return process.Fail(stderr, "config load failed", err)
	}
	start := time.Now()
	documents, err := replace(ctx, cfg, t)
	if err != nil {
		return process.Fail(stderr, "dataset load failed", err)
	}
	_, _ = fmt.Fprintf(stdout, "loaded %s: %d documents in %s\n", t.name, documents, time.Since(start).Round(time.Millisecond))
	return process.ExitOK
}

func replace(ctx context.Context, cfg *config.Config, t target) (documents int, err error) {
	pool, err := open(ctx, cfg.Database, maintenance)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, pool.Shutdown(ctx)) }()
	db := sqlate.Wrap(pool.Conn(), pgdialect.Dialect{})
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = conn.Close() }()

	locked, err := pgdialect.Dialect{}.TryLock(ctx, conn, "dataset."+t.name)
	if err != nil {
		return 0, fmt.Errorf("lock %s: %w", t.name, err)
	}
	if !locked {
		return 0, fmt.Errorf("another load of %s is running", t.name)
	}
	if err := refuseInUse(ctx, db, t.name); err != nil {
		return 0, err
	}
	if err := execute(ctx, conn, "DROP DATABASE IF EXISTS "+t.working, "CREATE DATABASE "+t.working); err != nil {
		return 0, err
	}
	if documents, err = fill(ctx, cfg, t); err != nil {
		return 0, err
	}
	if err := refuseInUse(ctx, db, t.name); err != nil {
		return 0, err
	}
	return documents, execute(ctx, conn, "DROP DATABASE IF EXISTS "+t.name, "ALTER DATABASE "+t.working+" RENAME TO "+t.name)
}

func open(ctx context.Context, cfg database.Config, name string) (*database.DB, error) {
	cfg.Name = name
	cfg.Options = maps.Clone(cfg.Options)
	if cfg.Options == nil {
		cfg.Options = map[string]string{}
	}
	cfg.Options["client_connection_check_interval"] = "1s"
	pool, err := postgres.New(cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Start(ctx); err != nil {
		return nil, errors.Join(err, pool.Shutdown(ctx))
	}
	return pool, nil
}

func execute(ctx context.Context, conn *sql.Conn, statements ...string) error {
	for _, statement := range statements {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("%s: %w", statement, err)
		}
	}
	return nil
}

func refuseInUse(ctx context.Context, db *sqlate.DB, name string) error {
	stmts := query.MustCatalog(query.Patterns()).MustCompile(statementFiles, "statements", db.Dialect())
	sessions, err := stmts.Statement("count_sessions").Scan(query.Scalar[int64]).One(ctx, db, query.With("name", name))
	if err != nil {
		return fmt.Errorf("count the sessions on %s: %w", name, err)
	}
	if sessions > 0 {
		return fmt.Errorf("%s is in use (open sessions: %d) and was left as it was; stop the service or client using it, then load again", name, sessions)
	}
	return nil
}

func fill(ctx context.Context, cfg *config.Config, t target) (documents int, err error) {
	pool, err := open(ctx, cfg.Database, t.working)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, pool.Shutdown(ctx)) }()
	db := sqlate.Wrap(pool.Conn(), pgdialect.Dialect{})

	sets, err := schema.Migrations()
	if err != nil {
		return 0, err
	}
	migrator, err := migrate.New(db, sets, migrate.Options{})
	if err != nil {
		return 0, err
	}
	if err := migrator.Up(ctx); err != nil {
		return 0, err
	}
	d := dataset.Generate(dataset.Seed, t.size)
	if err := loader.New(db, access.New(db.Dialect(), *cfg.Access.Form)).Load(ctx, d); err != nil {
		return 0, err
	}
	return len(d.Documents), nil
}

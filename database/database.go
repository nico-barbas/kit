package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type (
	DB struct {
		*pgxpool.Pool
		logger *slog.Logger
	}

	OpenInfo struct {
		AppName           string
		Logger            *slog.Logger
		MaxConns          int32
		MaxConnIdleTime   time.Duration
		HealthCheckPeriod time.Duration
	}
)

const lockID = 727_472_001

const migrationTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
       version text PRIMARY KEY,
       checksum text NOT NULL,
       applied_at timestamptz NOT NULL DEFAULT now()
)
`

func Open(ctx context.Context, url string, info *OpenInfo) (*DB, error) {
	if info == nil {
		info = &OpenInfo{}
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("pg url: %w", err)
	}

	if info.MaxConns != 0 {
		cfg.MaxConns = info.MaxConns
	}

	if info.MaxConnIdleTime != 0 {
		cfg.MaxConnIdleTime = info.MaxConnIdleTime
	}

	if info.HealthCheckPeriod != 0 {
		cfg.HealthCheckPeriod = info.HealthCheckPeriod
	}

	appName := info.AppName
	if len(appName) == 0 {
		appName = "kit"
	}

	cfg.ConnConfig.RuntimeParams["application_name"] = appName

	openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(openCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("pg pool: %w", err)
	}

	db := &DB{
		Pool:   pool,
		logger: info.Logger,
	}

	if db.logger == nil {
		db.logger = slog.Default()
	}

	if err := db.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return db, nil
}

func (db *DB) Close() {
	db.Pool.Close()
}

// NOTE(nico): The internals are a bit raw-dogged. It's fine for now. If it ever gets too
// messy, I will refactor it accordingly
func (db *DB) Migrate(ctx context.Context, migrationFS fs.FS, dryRun bool) error {
	type migration struct {
		version  string
		sql      string
		checksum string
	}

	entries, err := fs.ReadDir(migrationFS, ".")
	if err != nil {
		return fmt.Errorf("pg migration: %w", err)
	}

	var migrations []migration
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".sql" {
			continue
		}

		data, err := fs.ReadFile(migrationFS, e.Name())
		if err != nil {
			return fmt.Errorf("pg migration %s: %w", e.Name(), err)
		}
		sum := sha256.Sum256(data)

		migrations = append(migrations, migration{
			version:  e.Name(),
			sql:      string(data),
			checksum: hex.EncodeToString(sum[:]),
		})
	}

	conn, err := db.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migration conn: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", lockID)

	if _, err := conn.Exec(ctx, migrationTable); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	rows, err := conn.Query(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()

	appliedMigrations := map[string]string{}
	var version, checksum string
	_, err = pgx.ForEachRow(rows, []any{&version, &checksum}, func() error {
		appliedMigrations[version] = checksum
		return nil
	})
	if err != nil {
		return fmt.Errorf("collect rows: %w", err)
	}

	migrationLookup := make(map[string]struct{}, len(migrations))

	var pendingMigrations []migration
	for _, m := range migrations {
		migrationLookup[m.version] = struct{}{}

		checksum, exist := appliedMigrations[m.version]
		if !exist {
			pendingMigrations = append(pendingMigrations, m)
		} else if checksum != m.checksum {
			return fmt.Errorf("migration %s was changed after being applied", m.version)
		}
	}

	for version := range appliedMigrations {
		if _, exist := migrationLookup[version]; !exist {
			return fmt.Errorf("migration %s: applied but file missing", version)
		}
	}

	applyMigration := func(ctx context.Context, tx pgx.Tx, m migration) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = 0"); err != nil {
			return fmt.Errorf("set statement_timeout: %w", err)
		}

		if _, err := tx.Exec(ctx, m.sql); err != nil {
			return fmt.Errorf("migration %s: %w", m.version, err)
		}

		_, err := tx.Exec(
			ctx,
			"INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)",
			m.version, m.checksum,
		)

		if err != nil {
			return fmt.Errorf("migration insert %s: %w", m.version, err)
		}

		return nil
	}

	if dryRun {
		err := beginFuncFromConn(ctx, conn, false, func(tx pgx.Tx) error {
			for _, m := range pendingMigrations {
				if err := applyMigration(ctx, tx, m); err != nil {
					return err
				}
			}

			return nil
		})
		if err != nil {
			return fmt.Errorf("dry run migrations tx: %w", err)
		}
	} else {
		for _, m := range pendingMigrations {
			err := beginFuncFromConn(ctx, conn, true, func(tx pgx.Tx) error {
				return applyMigration(ctx, tx, m)
			})
			if err != nil {
				return fmt.Errorf("migration %s tx: %w", m.version, err)
			}

			db.logger.Info("Applied migration", "name", m.version)
		}
	}

	return nil
}

func (db *DB) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if err := db.Pool.Ping(ctx); err != nil {
		return fmt.Errorf("pg pool ping: %w", err)
	}

	return nil
}

func (db *DB) HealthHandler(w http.ResponseWriter, r *http.Request) {
	if err := db.Ping(r.Context()); err != nil {
		db.logger.Error("pg pool ping", "err", err)
		w.WriteHeader(http.StatusServiceUnavailable)
	} else {
		w.WriteHeader(http.StatusOK)
	}
}

// -----------------------------Helpers------------------------------//
func beginFuncFromConn(
	ctx context.Context, conn *pgxpool.Conn, commit bool, txFunc func(tx pgx.Tx) error,
) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())

	if err := txFunc(tx); err != nil {
		return err
	}

	if !commit {
		return nil
	}

	return tx.Commit(ctx)
}

package postgres

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

const rollbackTimeout = 5 * time.Second

type Config struct {
	Host     string `env:"POSTGRES_HOST" envDefault:"localhost"`
	Port     string `env:"POSTGRES_PORT" envDefault:"5432"`
	DB       string `env:"POSTGRES_DB" envDefault:"ecommerce"`
	User     string `env:"POSTGRES_USER" envDefault:"ecommerce_user"`
	Password string `env:"POSTGRES_PASSWORD" envDefault:"12345"`
	SSLMode  string `env:"POSTGRES_SSLMODE" envDefault:"disable"`
}

type DBTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type DB struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, cfg Config, service string, lockID int64, migrations fs.FS) (*DB, error) {
	dsn := &url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(cfg.Host, cfg.Port),
		Path:     "/" + cfg.DB,
		User:     url.UserPassword(cfg.User, cfg.Password),
		RawQuery: url.Values{"sslmode": {cfg.SSLMode}}.Encode(),
	}
	pool, err := pgxpool.New(ctx, dsn.String())
	if err != nil {
		return nil, fmt.Errorf("configure %s database: %w", service, err)
	}

	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err = migrate(ctx, pool, service, lockID, migrations); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate %s database: %w", service, err)
	}
	return &DB{pool: pool}, nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool, service string, lockID int64, migrations fs.FS) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	locker, err := lock.NewPostgresSessionLocker(lock.WithLockID(lockID))
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations,
		goose.WithTableName("public."+service+"_goose_db_version"),
		goose.WithSessionLocker(locker),
	)
	if err != nil {
		return err
	}

	if _, err = provider.GetDBVersion(ctx); err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func (db *DB) Close() {
	db.pool.Close()
}

type transactionKey struct{ db *DB }

func (db *DB) Queries(ctx context.Context) DBTX {
	if tx, ok := ctx.Value(transactionKey{db}).(pgx.Tx); ok {
		return tx
	}
	return db.pool
}

func (db *DB) WithTx(ctx context.Context, fn func(context.Context) error) error {
	key := transactionKey{db}
	if _, ok := ctx.Value(key).(pgx.Tx); ok {
		return fn(ctx)
	}

	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if err = fn(context.WithValue(ctx, key, tx)); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

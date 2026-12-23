package postgres

import (
	"context"
	"embed"
	"io/fs"

	"github.com/igoroutine-courses/microservices.ecommerce.pkg/postgres"
)

const migrationLockID = 1_374_002

//go:embed migrations/*.sql
var migrations embed.FS

type Repository struct {
	*postgres.DB
}

func Open(ctx context.Context, cfg postgres.Config) (*Repository, error) {
	source, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	db, err := postgres.Open(ctx, cfg, "loms", migrationLockID, source)
	if err != nil {
		return nil, err
	}
	return &Repository{DB: db}, nil
}

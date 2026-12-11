package storage

import (
	"context"
	"fmt"

	"github.com/SkrudjReal/gtg-mtproto-template/internal/config"
	"github.com/SkrudjReal/gtg-mtproto-template/internal/domain"
	"github.com/SkrudjReal/gtg-mtproto-template/internal/storage/memory"
	"github.com/SkrudjReal/gtg-mtproto-template/internal/storage/mongo"
	"github.com/SkrudjReal/gtg-mtproto-template/internal/storage/mysql"
	"github.com/SkrudjReal/gtg-mtproto-template/internal/storage/postgres"
)

func Open(ctx context.Context, cfg config.Config) (domain.Repository, error) {
	switch cfg.DBDriver {
	case "memory":
		return memory.New(), nil
	case "postgres":
		return postgres.New(ctx, cfg.PostgresDSN)
	case "mysql":
		return mysql.New(ctx, cfg.MySQLDSN)
	case "mongo":
		return mongo.New(ctx, cfg.MongoURI, cfg.MongoDB)
	default:
		return nil, fmt.Errorf("storage: unsupported driver %q", cfg.DBDriver)
	}
}

package repository

import (
	"context"

	"golink/internal/domain/entity"
)

type URLRepository interface {
	Create(ctx context.Context, url *entity.URL) (*entity.URL, error)
	FindByID(ctx context.Context, id string) (*entity.URL, error)
	FindByShortCode(ctx context.Context, code string) (*entity.URL, error)
	FindAllByUserID(ctx context.Context, userID string) ([]entity.URL, error)
	Delete(ctx context.Context, id string) error
}

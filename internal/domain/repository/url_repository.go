package repository

import (
	"context"

	"golink/internal/domain/entity"
)

type URLFilter struct {
	Page      int
	Limit     int
	Search    string
	Expired   *bool
	SortBy    string
	SortOrder string
}

type URLRepository interface {
	Create(ctx context.Context, url *entity.URL) (*entity.URL, error)
	Update(ctx context.Context, url *entity.URL) (*entity.URL, error)
	FindByID(ctx context.Context, id string) (*entity.URL, error)
	FindByShortCode(ctx context.Context, code string) (*entity.URL, error)
	FindAllByUserID(ctx context.Context, userID string, filter URLFilter) ([]entity.URL, int64, error)
	FindTopByUserID(ctx context.Context, userID string, limit int) ([]entity.URL, error)
	Delete(ctx context.Context, id string) error
}

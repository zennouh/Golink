package repository

import (
	"context"
	"time"

	"golink/internal/domain/entity"
)

type ClickRepository interface {
	RecordClick(ctx context.Context, urlID string, clickedAt time.Time) error
	FindByURLID(ctx context.Context, urlID string, page, limit int) ([]entity.Click, int64, error)
	GetStatsByURLID(ctx context.Context, urlID string) (*entity.URLStats, error)
}

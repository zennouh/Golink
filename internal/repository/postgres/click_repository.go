package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golink/internal/domain"
	"golink/internal/domain/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgForeignKeyViolationCode = "23503"

type ClickRepository struct {
	pool *pgxpool.Pool
}

func NewClickRepository(pool *pgxpool.Pool) *ClickRepository {
	return &ClickRepository{pool: pool}
}

// RecordClick inserts a click event and increments click_count atomically.
func (r *ClickRepository) RecordClick(ctx context.Context, urlID string, clickedAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin click transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertClickQuery = `
		INSERT INTO clicks (url_id, clicked_at)
		VALUES ($1, $2)
	`
	if _, err := tx.Exec(ctx, insertClickQuery, urlID, clickedAt); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolationCode {
			return domain.ErrURLNotFound
		}
		return fmt.Errorf("insert click: %w", err)
	}

	const incrementQuery = `
		UPDATE urls
		SET click_count = click_count + 1
		WHERE id = $1
	`
	tag, err := tx.Exec(ctx, incrementQuery, urlID)
	if err != nil {
		return fmt.Errorf("increment click count: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrURLNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit click transaction: %w", err)
	}

	return nil
}

func (r *ClickRepository) FindByURLID(ctx context.Context, urlID string, page, limit int) ([]entity.Click, int64, error) {
	const countQuery = `SELECT COUNT(*) FROM clicks WHERE url_id = $1`
	var total int64
	if err := r.pool.QueryRow(ctx, countQuery, urlID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count clicks: %w", err)
	}

	offset := (page - 1) * limit
	const listQuery = `
		SELECT id, url_id, clicked_at
		FROM clicks
		WHERE url_id = $1
		ORDER BY clicked_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := r.pool.Query(ctx, listQuery, urlID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list clicks: %w", err)
	}
	defer rows.Close()

	clicks := make([]entity.Click, 0)
	for rows.Next() {
		var c entity.Click
		if err := rows.Scan(&c.ID, &c.URLID, &c.ClickedAt); err != nil {
			return nil, 0, fmt.Errorf("scan click row: %w", err)
		}
		clicks = append(clicks, c)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate click rows: %w", err)
	}

	return clicks, total, nil
}

func (r *ClickRepository) GetStatsByURLID(ctx context.Context, urlID string) (*entity.URLStats, error) {
	const totalQuery = `SELECT click_count FROM urls WHERE id = $1`
	var total int64
	if err := r.pool.QueryRow(ctx, totalQuery, urlID).Scan(&total); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrURLNotFound
		}
		return nil, fmt.Errorf("get total clicks: %w", err)
	}

	daily, err := r.queryBuckets(ctx, urlID, "day", "30 days")
	if err != nil {
		return nil, err
	}

	weekly, err := r.queryBuckets(ctx, urlID, "week", "12 weeks")
	if err != nil {
		return nil, err
	}

	monthly, err := r.queryBuckets(ctx, urlID, "month", "12 months")
	if err != nil {
		return nil, err
	}

	return &entity.URLStats{
		URLID:       urlID,
		TotalClicks: total,
		Daily:       daily,
		Weekly:      weekly,
		Monthly:     monthly,
	}, nil
}

func (r *ClickRepository) queryBuckets(ctx context.Context, urlID, unit, lookback string) ([]entity.TimeBucketStat, error) {
	// unit and lookback are internal constants only, never user input.
	query := fmt.Sprintf(`
		SELECT DATE_TRUNC('%s', clicked_at) AS period, COUNT(*) AS count
		FROM clicks
		WHERE url_id = $1
		  AND clicked_at >= NOW() - INTERVAL '%s'
		GROUP BY period
		ORDER BY period ASC
	`, unit, lookback)

	rows, err := r.pool.Query(ctx, query, urlID)
	if err != nil {
		return nil, fmt.Errorf("query %s stats: %w", unit, err)
	}
	defer rows.Close()

	stats := make([]entity.TimeBucketStat, 0)
	for rows.Next() {
		var s entity.TimeBucketStat
		if err := rows.Scan(&s.Period, &s.Count); err != nil {
			return nil, fmt.Errorf("scan %s stat row: %w", unit, err)
		}
		stats = append(stats, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate %s stat rows: %w", unit, err)
	}

	return stats, nil
}

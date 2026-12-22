package postgres

import (
	"context"
	"errors"
	"fmt"

	"golink/internal/domain"
	"golink/internal/domain/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgUniqueViolationCode = "23505"

type URLRepository struct {
	pool *pgxpool.Pool
}

func NewURLRepository(pool *pgxpool.Pool) *URLRepository {
	return &URLRepository{pool: pool}
}

func (r *URLRepository) Create(ctx context.Context, u *entity.URL) (*entity.URL, error) {
	const query = `
		INSERT INTO urls (user_id, original_url, short_code, expires_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
	`

	created, err := scanURL(r.pool.QueryRow(ctx, query, u.UserID, u.OriginalURL, u.ShortCode, u.ExpiresAt))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
			return nil, domain.ErrShortCodeConflict
		}
		return nil, fmt.Errorf("insert url: %w", err)
	}

	return created, nil
}

func (r *URLRepository) FindByID(ctx context.Context, id string) (*entity.URL, error) {
	const query = `
		SELECT id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
		FROM urls
		WHERE id = $1
	`

	u, err := scanURL(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrURLNotFound
		}
		return nil, fmt.Errorf("find url by id: %w", err)
	}

	return u, nil
}

func (r *URLRepository) FindByShortCode(ctx context.Context, code string) (*entity.URL, error) {
	const query = `
		SELECT id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
		FROM urls
		WHERE short_code = $1
	`

	u, err := scanURL(r.pool.QueryRow(ctx, query, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrURLNotFound
		}
		return nil, fmt.Errorf("find url by short code: %w", err)
	}

	return u, nil
}

func (r *URLRepository) FindAllByUserID(ctx context.Context, userID string) ([]entity.URL, error) {
	const query = `
		SELECT id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
		FROM urls
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list urls: %w", err)
	}
	defer rows.Close()

	urls := make([]entity.URL, 0)
	for rows.Next() {
		u, err := scanURL(rows)
		if err != nil {
			return nil, fmt.Errorf("scan url row: %w", err)
		}
		urls = append(urls, *u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate url rows: %w", err)
	}

	return urls, nil
}

func (r *URLRepository) Delete(ctx context.Context, id string) error {
	const query = `DELETE FROM urls WHERE id = $1`

	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete url: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrURLNotFound
	}

	return nil
}

func scanURL(row pgx.Row) (*entity.URL, error) {
	var u entity.URL
	err := row.Scan(
		&u.ID,
		&u.UserID,
		&u.OriginalURL,
		&u.ShortCode,
		&u.ClickCount,
		&u.CreatedAt,
		&u.UpdatedAt,
		&u.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}

	return &u, nil
}

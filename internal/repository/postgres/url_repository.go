package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"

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

func (r *URLRepository) Update(ctx context.Context, u *entity.URL) (*entity.URL, error) {
	const query = `
		UPDATE urls
		SET original_url = $1,
		    short_code = $2,
		    expires_at = $3,
		    updated_at = NOW()
		WHERE id = $4
		RETURNING id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
	`

	updated, err := scanURL(r.pool.QueryRow(ctx, query, u.OriginalURL, u.ShortCode, u.ExpiresAt, u.ID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrURLNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode {
			return nil, domain.ErrShortCodeConflict
		}
		return nil, fmt.Errorf("update url: %w", err)
	}

	return updated, nil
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

func (r *URLRepository) FindAllByUserID(ctx context.Context, userID string, filter repository.URLFilter) ([]entity.URL, int64, error) {
	conditions := []string{"user_id = $1"}
	args := []any{userID}
	argPos := 2

	if filter.Search != "" {
		conditions = append(conditions, fmt.Sprintf("(original_url ILIKE $%d OR short_code ILIKE $%d)", argPos, argPos))
		args = append(args, "%"+filter.Search+"%")
		argPos++
	}

	if filter.Expired != nil {
		if *filter.Expired {
			conditions = append(conditions, "expires_at IS NOT NULL AND expires_at <= NOW()")
		} else {
			conditions = append(conditions, "(expires_at IS NULL OR expires_at > NOW())")
		}
	}

	whereClause := "WHERE " + strings.Join(conditions, " AND ")

	var total int64
	countQuery := "SELECT COUNT(*) FROM urls " + whereClause
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count urls: %w", err)
	}

	sortColumn := mapSortColumn(filter.SortBy)
	sortDirection := "DESC"
	if filter.SortOrder == "asc" {
		sortDirection = "ASC"
	}

	offset := (filter.Page - 1) * filter.Limit
	listQuery := fmt.Sprintf(`
		SELECT id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
		FROM urls
		%s
		ORDER BY %s %s
		LIMIT $%d OFFSET $%d
	`, whereClause, sortColumn, sortDirection, argPos, argPos+1)

	listArgs := append(args, filter.Limit, offset)
	rows, err := r.pool.Query(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list urls: %w", err)
	}
	defer rows.Close()

	urls := make([]entity.URL, 0)
	for rows.Next() {
		u, err := scanURL(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan url row: %w", err)
		}
		urls = append(urls, *u)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate url rows: %w", err)
	}

	return urls, total, nil
}

func (r *URLRepository) FindTopByUserID(ctx context.Context, userID string, limit int) ([]entity.URL, error) {
	const query = `
		SELECT id, user_id, original_url, short_code, click_count, created_at, updated_at, expires_at
		FROM urls
		WHERE user_id = $1
		ORDER BY click_count DESC, created_at DESC
		LIMIT $2
	`

	rows, err := r.pool.Query(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("find top urls: %w", err)
	}
	defer rows.Close()

	urls := make([]entity.URL, 0)
	for rows.Next() {
		u, err := scanURL(rows)
		if err != nil {
			return nil, fmt.Errorf("scan top url row: %w", err)
		}
		urls = append(urls, *u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate top url rows: %w", err)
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

func mapSortColumn(sortBy string) string {
	switch sortBy {
	case "click_count":
		return "click_count"
	case "expires_at":
		return "expires_at"
	default:
		return "created_at"
	}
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

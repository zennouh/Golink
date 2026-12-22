package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golink/internal/domain"
	"golink/internal/domain/repository"
)

const (
	maxOriginalURLLength = 2048
	minCustomCodeLength  = 3
	maxCustomCodeLength  = 32
	defaultPage          = 1
	defaultLimit         = 10
	maxLimit             = 100
)

var (
	uuidRegex       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	customCodeRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)
	reservedCodes   = map[string]struct{}{
		"api":      {},
		"auth":     {},
		"health":   {},
		"admin":    {},
		"login":    {},
		"register": {},
		"metrics":  {},
		"static":   {},
		"docs":     {},
		"urls":     {},
	}
)

func validateOriginalURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: url cannot be empty", domain.ErrInvalidURL)
	}
	if len(trimmed) > maxOriginalURLLength {
		return "", fmt.Errorf("%w: url exceeds %d characters", domain.ErrInvalidURL, maxOriginalURLLength)
	}

	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: malformed url", domain.ErrInvalidURL)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("%w: scheme must be http or https", domain.ErrInvalidURL)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("%w: host is required", domain.ErrInvalidURL)
	}

	return trimmed, nil
}

func validateCustomShortCode(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < minCustomCodeLength || len(trimmed) > maxCustomCodeLength {
		return "", fmt.Errorf("%w: must be between %d and %d characters", domain.ErrInvalidShortCode, minCustomCodeLength, maxCustomCodeLength)
	}
	if !customCodeRegex.MatchString(trimmed) {
		return "", fmt.Errorf("%w: only letters, numbers, '-' and '_' are allowed", domain.ErrInvalidShortCode)
	}
	if _, reserved := reservedCodes[strings.ToLower(trimmed)]; reserved {
		return "", fmt.Errorf("%w: %q is reserved", domain.ErrInvalidShortCode, trimmed)
	}
	return trimmed, nil
}

func validateExpiration(expiresAt *time.Time, now time.Time) error {
	if expiresAt != nil && !expiresAt.After(now) {
		return fmt.Errorf("%w: expiration date must be in the future", domain.ErrInvalidExpiration)
	}
	return nil
}

func validateUUID(id string) error {
	if !uuidRegex.MatchString(strings.TrimSpace(id)) {
		return domain.ErrInvalidURLID
	}
	return nil
}

func normalizeURLFilter(filter repository.URLFilter) (repository.URLFilter, error) {
	if filter.Page == 0 {
		filter.Page = defaultPage
	}
	if filter.Page < 1 {
		return filter, fmt.Errorf("%w: page must be >= 1", domain.ErrInvalidQueryParams)
	}

	if filter.Limit == 0 {
		filter.Limit = defaultLimit
	}
	if filter.Limit < 1 || filter.Limit > maxLimit {
		return filter, fmt.Errorf("%w: limit must be between 1 and %d", domain.ErrInvalidQueryParams, maxLimit)
	}

	filter.Search = strings.TrimSpace(filter.Search)

	switch strings.ToLower(strings.TrimSpace(filter.SortBy)) {
	case "", "created_at":
		filter.SortBy = "created_at"
	case "click_count":
		filter.SortBy = "click_count"
	case "expires_at":
		filter.SortBy = "expires_at"
	default:
		return filter, fmt.Errorf("%w: unsupported sort_by %q", domain.ErrInvalidQueryParams, filter.SortBy)
	}

	switch strings.ToLower(strings.TrimSpace(filter.SortOrder)) {
	case "", "desc":
		filter.SortOrder = "desc"
	case "asc":
		filter.SortOrder = "asc"
	default:
		return filter, fmt.Errorf("%w: sort_order must be asc or desc", domain.ErrInvalidQueryParams)
	}

	return filter, nil
}

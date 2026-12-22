package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golink/internal/domain"
)

const maxOriginalURLLength = 2048

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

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

func validateUUID(id string) error {
	if !uuidRegex.MatchString(strings.TrimSpace(id)) {
		return domain.ErrInvalidURLID
	}
	return nil
}

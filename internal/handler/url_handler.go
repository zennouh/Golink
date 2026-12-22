package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"
	"golink/internal/dto"
	"golink/internal/middleware"
	"golink/internal/service"
	"golink/internal/worker"

	"github.com/gin-gonic/gin"
)

type ClickPublisher interface {
	Enqueue(event worker.ClickEvent) bool
}

type URLService interface {
	Create(ctx context.Context, userID string, input service.CreateURLInput) (*entity.URL, error)
	List(ctx context.Context, userID string, filter repository.URLFilter) ([]entity.URL, int64, repository.URLFilter, error)
	GetByID(ctx context.Context, userID, id string) (*entity.URL, error)
	Update(ctx context.Context, userID, id string, input service.UpdateURLInput) (*entity.URL, error)
	ResolveShortCode(ctx context.Context, code string) (*entity.URL, error)
	Delete(ctx context.Context, userID, id string) error
}

type URLHandler struct {
	service        URLService
	clickPublisher ClickPublisher
	baseURL        string
	logger         *slog.Logger
}

func NewURLHandler(service URLService, clickPublisher ClickPublisher, baseURL string, logger *slog.Logger) *URLHandler {
	return &URLHandler{
		service:        service,
		clickPublisher: clickPublisher,
		baseURL:        baseURL,
		logger:         logger,
	}
}

func (h *URLHandler) Create(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	var req dto.CreateURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse("invalid request body: original_url is required and expires_at must be RFC3339"))
		return
	}

	created, err := h.service.Create(c.Request.Context(), userID, service.CreateURLInput{
		OriginalURL: req.OriginalURL,
		CustomCode:  req.CustomCode,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.SuccessResponse("url created", dto.NewURLResponse(created, h.baseURL)))
}

func (h *URLHandler) List(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	filter, err := parseURLFilter(c)
	if err != nil {
		h.handleError(c, err)
		return
	}

	urls, total, normalized, err := h.service.List(c.Request.Context(), userID, filter)
	if err != nil {
		h.handleError(c, err)
		return
	}

	resp := dto.NewPaginatedURLsResponse(urls, h.baseURL, normalized.Page, normalized.Limit, total)
	c.JSON(http.StatusOK, dto.SuccessResponse("urls retrieved", resp))
}

func (h *URLHandler) GetByID(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	u, err := h.service.GetByID(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url retrieved", dto.NewURLResponse(u, h.baseURL)))
}

func (h *URLHandler) Update(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	var req dto.UpdateURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse("invalid request body"))
		return
	}

	updated, err := h.service.Update(c.Request.Context(), userID, c.Param("id"), service.UpdateURLInput{
		OriginalURL:     req.OriginalURL,
		CustomCode:      req.CustomCode,
		ExpiresAt:       req.ExpiresAt,
		ClearExpiration: req.ClearExpiration,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url updated", dto.NewURLResponse(updated, h.baseURL)))
}

func (h *URLHandler) Delete(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	if err := h.service.Delete(c.Request.Context(), userID, c.Param("id")); err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url deleted", nil))
}

func (h *URLHandler) Redirect(c *gin.Context) {
	u, err := h.service.ResolveShortCode(c.Request.Context(), c.Param("code"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	if h.clickPublisher != nil {
		h.clickPublisher.Enqueue(worker.ClickEvent{
			URLID:     u.ID,
			ClickedAt: time.Now().UTC(),
		})
	}

	c.Redirect(http.StatusFound, u.OriginalURL)
}

func parseURLFilter(c *gin.Context) (repository.URLFilter, error) {
	filter := repository.URLFilter{
		Search:    c.Query("search"),
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
	}

	if rawPage := c.Query("page"); rawPage != "" {
		page, err := strconv.Atoi(rawPage)
		if err != nil {
			return filter, domain.ErrInvalidQueryParams
		}
		filter.Page = page
	}

	if rawLimit := c.Query("limit"); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			return filter, domain.ErrInvalidQueryParams
		}
		filter.Limit = limit
	}

	if rawExpired := c.Query("expired"); rawExpired != "" {
		expired, err := strconv.ParseBool(rawExpired)
		if err != nil {
			return filter, domain.ErrInvalidQueryParams
		}
		filter.Expired = &expired
	}

	return filter, nil
}

func requireUserID(c *gin.Context) (string, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse("unauthorized"))
		return "", false
	}
	return userID, true
}

func (h *URLHandler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidURL),
		errors.Is(err, domain.ErrInvalidURLID),
		errors.Is(err, domain.ErrInvalidShortCode),
		errors.Is(err, domain.ErrInvalidExpiration),
		errors.Is(err, domain.ErrInvalidQueryParams),
		errors.Is(err, domain.ErrEmptyUpdate):
		c.JSON(http.StatusBadRequest, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrUnauthorized):
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrForbidden):
		c.JSON(http.StatusForbidden, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrURLNotFound):
		c.JSON(http.StatusNotFound, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrShortCodeConflict):
		c.JSON(http.StatusConflict, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrURLExpired):
		c.JSON(http.StatusGone, dto.ErrorResponse(err.Error()))
	default:
		h.logger.Error("unexpected error in url handler", "error", err, "path", c.Request.URL.Path)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse("internal server error"))
	}
}

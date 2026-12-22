package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/dto"

	"github.com/gin-gonic/gin"
)

type AnalyticsService interface {
	GetURLStats(ctx context.Context, userID, urlID string) (*entity.URLStats, error)
	GetURLClicks(ctx context.Context, userID, urlID string, page, limit int) ([]entity.Click, int64, int, int, error)
	GetTopURLs(ctx context.Context, userID string, limit int) ([]entity.URL, error)
}

type AnalyticsHandler struct {
	service AnalyticsService
	baseURL string
	logger  *slog.Logger
}

func NewAnalyticsHandler(service AnalyticsService, baseURL string, logger *slog.Logger) *AnalyticsHandler {
	return &AnalyticsHandler{
		service: service,
		baseURL: baseURL,
		logger:  logger,
	}
}

func (h *AnalyticsHandler) GetStats(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	stats, err := h.service.GetURLStats(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url stats retrieved", dto.NewURLStatsResponse(stats)))
}

func (h *AnalyticsHandler) GetClicks(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	var page, limit int
	if raw := c.Query("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			h.handleError(c, domain.ErrInvalidQueryParams)
			return
		}
		page = v
	}
	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			h.handleError(c, domain.ErrInvalidQueryParams)
			return
		}
		limit = v
	}

	clicks, total, normPage, normLimit, err := h.service.GetURLClicks(c.Request.Context(), userID, c.Param("id"), page, limit)
	if err != nil {
		h.handleError(c, err)
		return
	}

	resp := dto.NewPaginatedClicksResponse(clicks, normPage, normLimit, total)
	c.JSON(http.StatusOK, dto.SuccessResponse("url clicks retrieved", resp))
}

func (h *AnalyticsHandler) GetTopURLs(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	var limit int
	if raw := c.Query("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			h.handleError(c, domain.ErrInvalidQueryParams)
			return
		}
		limit = v
	}

	urls, err := h.service.GetTopURLs(c.Request.Context(), userID, limit)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("top urls retrieved", dto.NewURLListResponse(urls, h.baseURL)))
}

func (h *AnalyticsHandler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidURLID), errors.Is(err, domain.ErrInvalidQueryParams):
		c.JSON(http.StatusBadRequest, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrUnauthorized):
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrForbidden):
		c.JSON(http.StatusForbidden, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrURLNotFound):
		c.JSON(http.StatusNotFound, dto.ErrorResponse(err.Error()))
	default:
		h.logger.Error("unexpected error in analytics handler", "error", err, "path", c.Request.URL.Path)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse("internal server error"))
	}
}

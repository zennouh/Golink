package handler

import (
	"context"
	"net/http"
	"time"

	"golink/internal/dto"

	"github.com/gin-gonic/gin"
)

const healthCheckTimeout = 2 * time.Second

type Pinger interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	env       string
	startedAt time.Time
	db        Pinger
	redis     Pinger
}

type HealthResponse struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Database    string `json:"database"`
	Redis       string `json:"redis"`
	Uptime      string `json:"uptime"`
}

func NewHealthHandler(env string, db Pinger, redis Pinger) *HealthHandler {
	return &HealthHandler{
		env:       env,
		startedAt: time.Now(),
		db:        db,
		redis:     redis,
	}
}

func (h *HealthHandler) Check(c *gin.Context) {
	dbStatus := "up"
	statusCode := http.StatusOK
	serviceStatus := "ok"

	pingCtx, cancel := context.WithTimeout(c.Request.Context(), healthCheckTimeout)
	defer cancel()

	if err := h.db.Ping(pingCtx); err != nil {
		dbStatus = "down"
		statusCode = http.StatusServiceUnavailable
		serviceStatus = "degraded"
	}

	// Redis is optional: the API remains operational using PostgreSQL.
	redisStatus := "disabled"
	if h.redis != nil {
		if err := h.redis.Ping(pingCtx); err != nil {
			redisStatus = "down"
		} else {
			redisStatus = "up"
		}
	}

	data := HealthResponse{
		Status:      serviceStatus,
		Environment: h.env,
		Database:    dbStatus,
		Redis:       redisStatus,
		Uptime:      time.Since(h.startedAt).Round(time.Second).String(),
	}

	if statusCode != http.StatusOK {
		c.JSON(statusCode, dto.APIResponse{
			Success: false,
			Message: "service is degraded",
			Data:    data,
		})
		return
	}

	c.JSON(statusCode, dto.SuccessResponse("service is healthy", data))
}

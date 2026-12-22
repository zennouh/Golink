package middleware

import (
	"log/slog"
	"net/http"

	"golink/internal/dto"

	"github.com/gin-gonic/gin"
)

// ErrorHandler recovers from panics and converts unhandled context errors into JSON responses.
func ErrorHandler(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("panic recovered in http handler",
					"request_id", GetRequestID(c),
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"panic", recovered,
				)
				if !c.Writer.Written() {
					c.AbortWithStatusJSON(http.StatusInternalServerError, dto.ErrorResponse("internal server error"))
					return
				}
				c.Abort()
			}
		}()

		c.Next()

		if len(c.Errors) > 0 && !c.Writer.Written() {
			logger.Error("unhandled error in http handler",
				"request_id", GetRequestID(c),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"error", c.Errors.Last().Err,
			)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse("internal server error"))
		}
	}
}

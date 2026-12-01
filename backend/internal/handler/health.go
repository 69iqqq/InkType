package handler

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"inktype-backend/internal/middleware"
	"inktype-backend/internal/server"

	"github.com/labstack/echo/v4"
)

type HealthHandler struct {
	Handler
}

func NewHealthHandler(s *server.Server) *HealthHandler {
	return &HealthHandler{
		Handler: NewHandler(s),
	}
}

func (h *HealthHandler) CheckHealth(c echo.Context) error {
	start := time.Now()
	logger := middleware.GetLogger(c).With().
		Str("operation", "health_check").
		Logger()

	response := map[string]interface{}{
		"status":      "healthy",
		"timestamp":   time.Now().UTC(),
		"environment": h.server.Config.Primary.Env,
		"checks":      make(map[string]interface{}),
	}

	checks := response["checks"].(map[string]interface{})
	isHealthy := true
	isDegraded := false

	// Check database connectivity (critical)
	ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
	defer cancel()

	dbStart := time.Now()
	if h.server.DB == nil {
		checks["database"] = map[string]interface{}{
			"status":        "unhealthy",
			"response_time": "0s",
			"error":         "database not initialized",
		}
		isHealthy = false
		logger.Error().Msg("database health check failed: uninitialized")
	} else if err := h.server.DB.Pool.Ping(ctx); err != nil {
		checks["database"] = map[string]interface{}{
			"status":        "unhealthy",
			"response_time": time.Since(dbStart).String(),
			"error":         "connection failed",
		}
		isHealthy = false
		logger.Error().Err(err).Dur("response_time", time.Since(dbStart)).Msg("database health check failed")
		if h.server.LoggerService != nil && h.server.LoggerService.GetApplication() != nil {
			h.server.LoggerService.GetApplication().RecordCustomEvent(
				"HealthCheckError", map[string]interface{}{
					"check_type":       "database",
					"operation":        "health_check",
					"error_type":       "database_unhealthy",
					"response_time_ms": time.Since(dbStart).Milliseconds(),
					"error_message":    err.Error(),
				})
		}
	} else {
		checks["database"] = map[string]interface{}{
			"status":        "healthy",
			"response_time": time.Since(dbStart).String(),
		}
	}

	// Check Redis connectivity (optional dependency - marks degraded, not unavailable)
	if h.server.Redis != nil {
		rCtx, rCancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
		defer rCancel()

		redisStart := time.Now()
		if err := h.server.Redis.Ping(rCtx).Err(); err != nil {
			checks["redis"] = map[string]interface{}{
				"status":        "degraded",
				"response_time": time.Since(redisStart).String(),
				"error":         "connection failed",
			}
			isDegraded = true
			logger.Warn().Err(err).Dur("response_time", time.Since(redisStart)).Msg("optional redis health check degraded")
		} else {
			checks["redis"] = map[string]interface{}{
				"status":        "healthy",
				"response_time": time.Since(redisStart).String(),
			}
		}
	} else {
		checks["redis"] = map[string]interface{}{
			"status": "disabled",
		}
	}

	if !isHealthy {
		response["status"] = "unhealthy"
		logger.Warn().
			Dur("total_duration", time.Since(start)).
			Msg("health check failed")
		return c.JSON(http.StatusServiceUnavailable, response)
	}

	if isDegraded {
		response["status"] = "degraded"
	}

	if err := c.JSON(http.StatusOK, response); err != nil {
		logger.Error().Err(err).Msg("failed to write JSON response")
		return fmt.Errorf("failed to write JSON response: %w", err)
	}

	return nil
}

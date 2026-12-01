package router

import (
	"net/http"

	"inktype-backend/internal/handler"
	"inktype-backend/internal/middleware"
	"inktype-backend/internal/server"
	"inktype-backend/internal/service"

	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
	middlewares := middleware.NewMiddlewares(s)

	router := echo.New()

	router.HTTPErrorHandler = middlewares.Global.GlobalErrorHandler

	// global middlewares
	router.Use(
		echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
			Store: echoMiddleware.NewRateLimiterMemoryStore(rate.Limit(20)),
			DenyHandler: func(c echo.Context, identifier string, err error) error {
				if rateLimitMiddleware := middlewares.RateLimit; rateLimitMiddleware != nil {
					rateLimitMiddleware.RecordRateLimitHit(c.Path())
				}

				s.Logger.Warn().
					Str("request_id", middleware.GetRequestID(c)).
					Str("identifier", identifier).
					Str("path", c.Path()).
					Str("method", c.Request().Method).
					Str("ip", c.RealIP()).
					Msg("rate limit exceeded")

				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			},
		}),
		middlewares.Global.CORS(),
		middlewares.Global.Secure(),
		middleware.RequestID(),
		middlewares.Tracing.NewRelicMiddleware(),
		middlewares.Tracing.EnhanceTracing(),
		middlewares.ContextEnhancer.EnhanceContext(),
		middlewares.Global.RequestLogger(),
		middlewares.Global.Recover(),
	)

	// register system routes
	registerSystemRoutes(router, h)

	// register versioned API routes
	v1 := router.Group("/api/v1")

	// HMAC-signed local upload route (only active in local storage mode; rejects in R2 mode)
	v1.PUT("/local-upload", h.Document.LocalUpload)

	// authenticated routes
	authed := v1.Group("")
	authed.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Allow token query param specifically for WebSocket upgrade handshakes
			if c.Request().Header.Get("Authorization") == "" && c.Request().Header.Get("Upgrade") != "" {
				if token := c.QueryParam("token"); token != "" {
					c.Request().Header.Set("Authorization", "Bearer "+token)
				}
			}
			return next(c)
		}
	})
	authed.Use(middlewares.Auth.RequireAuth)
	{
		authed.GET("/me", h.Document.Me)
		authed.POST("/documents", h.Document.Create)
		authed.GET("/documents", h.Document.List)
		authed.GET("/documents/:id", h.Document.Get)
		authed.GET("/documents/:id/download", h.Document.Download)
		authed.GET("/documents/:id/pages/:page/image", h.Document.PageImage)
		authed.PATCH("/documents/:id/pages/:page", h.Document.UpdatePageBlocks)
		authed.POST("/documents/:id/recompile", h.Document.Recompile)
		authed.GET("/documents/:id/ws", h.Document.WS)
		authed.DELETE("/documents/:id", h.Document.Delete)
		authed.POST("/documents/:id/convert", h.Document.Convert)
	}

	return router
}

// Package health serves GET /api/health (contract §3.4).
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// pingTimeout keeps the health check fast even when the catalog hangs.
const pingTimeout = 1 * time.Second

// Pinger checks a dependency; nil means it is up.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Routes registers GET /health. The backend always answers 200 if it can
// answer at all; the catalog's state is reported in the body, so the TUI
// status screen can show "backend up, catalog down".
func Routes(rg *gin.RouterGroup, catalog Pinger) {
	rg.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), pingTimeout)
		defer cancel()

		state := "up"
		if err := catalog.Ping(ctx); err != nil {
			state = "down"
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "catalog": state})
	})
}

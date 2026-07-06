package router

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/auth"
	"github.com/nptdev02/class-reg/internal/class"
	"github.com/nptdev02/class-reg/internal/config"
	"github.com/nptdev02/class-reg/internal/registration"
)

// New dựng Gin engine, gắn middleware chung và đăng ký toàn bộ route.
func New(cfg config.Config, db *sql.DB) *gin.Engine {
	r := gin.Default() // đã kèm middleware Logger + Recovery

	// Healthcheck — kiểm tra server + DB còn sống. Dùng cho Docker/monitor.
	r.GET("/health", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Mỗi module tự đăng ký route của mình dưới prefix /api.
	api := r.Group("/api")
	auth.RegisterRoutes(api, cfg, db)         // buổi 1
	class.RegisterRoutes(api, cfg, db)        // buổi 1
	registration.RegisterRoutes(api, cfg, db) // buổi 2

	return r
}

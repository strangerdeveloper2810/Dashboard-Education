package auth

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

// RegisterRoutes gắn các endpoint auth vào group /api.
//
// Buổi 1 sẽ hiện thực:
//   - POST /auth/register: tạo tài khoản phụ huynh, hash mật khẩu bằng bcrypt.
//   - POST /auth/login:    kiểm tra mật khẩu, phát JWT.
//
// Ngoài ra buổi 1 còn viết middleware ở package này:
//   - AuthMiddleware(cfg): verify JWT, gắn user vào gin.Context.
//   - RequireRole("giao_vu"): chặn route chỉ dành cho giáo vụ.
func RegisterRoutes(rg *gin.RouterGroup, cfg config.Config, db *sql.DB) {
	g := rg.Group("/auth")
	g.POST("/register", notImplemented) // TODO buổi 1
	g.POST("/login", notImplemented)    // TODO buổi 1
}

func notImplemented(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "chưa hiện thực"})
}

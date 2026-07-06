package class

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

// RegisterRoutes gắn các endpoint về lớp học.
//
// Buổi 1 sẽ hiện thực:
//   - GET  /classes:      danh sách lớp kèm số chỗ còn (capacity - enrolled).
//   - GET  /classes/:id:  chi tiết lớp + các buổi học (để hiển thị lịch).
//   - POST /admin/classes: giáo vụ tạo lớp + buổi học (cần RequireRole).
//
// Buổi 2 bổ sung phần dashboard:
//   - GET /admin/classes:                 sĩ số enrolled/capacity, % đầy.
//   - GET /admin/classes/:id/registrations: ai đã đăng ký lớp này.
func RegisterRoutes(rg *gin.RouterGroup, cfg config.Config, db *sql.DB) {
	rg.GET("/classes", notImplemented)     // TODO buổi 1
	rg.GET("/classes/:id", notImplemented) // TODO buổi 1

	admin := rg.Group("/admin")
	admin.POST("/classes", notImplemented)                  // TODO buổi 1
	admin.GET("/classes", notImplemented)                   // TODO buổi 2
	admin.GET("/classes/:id/registrations", notImplemented) // TODO buổi 2
}

func notImplemented(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "chưa hiện thực"})
}

package registration

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

// RegisterRoutes gắn các endpoint đăng ký lớp.
//
// Buổi 2 (TRỌNG TÂM concurrency) sẽ hiện thực:
//   - POST   /students:          phụ huynh thêm con.
//   - GET    /students:          danh sách con của phụ huynh đang đăng nhập.
//   - POST   /registrations:     ĐĂNG KÝ lớp — chạy trong 1 transaction:
//                                  (1) chống oversell bằng UPDATE nguyên tử,
//                                  (2) dò trùng giờ với các lớp đang học.
//   - GET    /registrations:     lịch đã đăng ký của các con.
//   - DELETE /registrations/:id: hủy đăng ký, trả ghế lại (enrolled - 1).
func RegisterRoutes(rg *gin.RouterGroup, cfg config.Config, db *sql.DB) {
	rg.POST("/students", notImplemented)            // TODO buổi 2
	rg.GET("/students", notImplemented)             // TODO buổi 2
	rg.POST("/registrations", notImplemented)       // TODO buổi 2 — endpoint nóng nhất
	rg.GET("/registrations", notImplemented)        // TODO buổi 2
	rg.DELETE("/registrations/:id", notImplemented) // TODO buổi 2
}

func notImplemented(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "chưa hiện thực"})
}

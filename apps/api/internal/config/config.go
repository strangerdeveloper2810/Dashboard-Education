package config

import (
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
)

// Config gom toàn bộ cấu hình runtime, nạp một lần lúc khởi động.
type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
	JWTTTL      time.Duration
}

// Load đọc biến môi trường (kèm file .env nếu có) và trả về Config.
func Load() Config {
	// .env chỉ để tiện lúc dev; trên production ta set env thật, không cần file.
	if err := godotenv.Load(); err != nil {
		log.Println("không tìm thấy .env — dùng biến môi trường hệ thống")
	}

	ttl, err := time.ParseDuration(getEnv("JWT_TTL", "24h"))
	if err != nil {
		log.Printf("JWT_TTL không hợp lệ (%v), dùng mặc định 24h", err)
		ttl = 24 * time.Hour
	}

	return Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: getEnv("DATABASE_URL", "postgres://classreg:classreg@localhost:5432/classreg?sslmode=disable"),
		JWTSecret:   getEnv("JWT_SECRET", "dev-secret-doi-truoc-khi-deploy"),
		JWTTTL:      ttl,
	}
}

// getEnv trả về giá trị biến môi trường, hoặc fallback nếu chưa set.
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

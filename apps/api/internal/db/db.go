package db

import (
	"database/sql"
	"fmt"
	"time"

	// Import side-effect: đăng ký driver tên "pgx" cho database/sql.
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Connect mở connection pool tới Postgres rồi ping kiểm tra sống.
func Connect(dsn string) (*sql.DB, error) {
	database, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("mở db: %w", err)
	}

	// Cấu hình pool — quan trọng khi cả trăm request đăng ký ùa vào cùng lúc.
	// Số connection tối đa giới hạn mức song song thực sự chạm tới DB.
	database.SetMaxOpenConns(25)
	database.SetMaxIdleConns(25)
	database.SetConnMaxLifetime(5 * time.Minute)

	if err := database.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return database, nil
}

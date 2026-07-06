package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nptdev02/class-reg/internal/config"
	"github.com/nptdev02/class-reg/internal/db"
	"github.com/nptdev02/class-reg/internal/router"
)

func main() {
	// Nạp cấu hình từ biến môi trường (đọc thêm .env nếu có).
	cfg := config.Load()

	// Kết nối Postgres qua database/sql + driver pgx.
	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("không kết nối được database: %v", err)
	}
	defer database.Close()
	log.Println("đã kết nối Postgres")

	// Dựng Gin engine và đăng ký toàn bộ route.
	engine := router.New(cfg, database)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: engine,
	}

	// Chạy server trong goroutine để main còn lắng nghe tín hiệu tắt.
	go func() {
		log.Printf("server chạy tại http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server lỗi: %v", err)
		}
	}()

	// Graceful shutdown: đợi Ctrl+C / SIGTERM rồi tắt êm các kết nối đang chạy.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("đang tắt server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("tắt server không êm: %v", err)
	}
	log.Println("server đã tắt")
}

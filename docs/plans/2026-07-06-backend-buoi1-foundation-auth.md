# Backend Buổi 1 — Nền tảng chạy được + Auth (Implementation Plan)

> **Cách dùng plan này:** đọc từng Task theo thứ tự, **tự gõ code** vào file (đừng copy-paste vô thức — gõ để nhớ), hiểu phần *Concept* rồi mới qua Task sau. Mỗi Task có lệnh *Verify* — chạy đúng, thấy đúng output rồi mới đi tiếp. Kẹt đâu hỏi mentor.
>
> 📚 **Concept nền tảng** (con trỏ, struct, error, defer...) nằm ngay bên dưới — đọc kỹ trước khi vào Task. Concept riêng của từng task được giải thích chi tiết ngay tại task đó. Cuối file còn **Phụ lục A** để tra nhanh.

**Goal:** Có một backend Go chạy được: kết nối Postgres, đăng ký / đăng nhập (bcrypt + JWT), và middleware phân quyền — nền cho các module sau.

**Architecture:** REST API bằng Gin. Mỗi module chia 3 lớp **handler → service → repository** (phụ thuộc đi một chiều). Auth phát JWT; middleware verify JWT và chặn theo role. DB truy cập bằng `database/sql` + driver `pgx` (raw SQL, không ORM).

**Tech Stack:** Go 1.26, Gin, `database/sql` + `jackc/pgx/v5`, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, PostgreSQL (Docker).

**Đã xong trước plan này:** `internal/config/config.go` (nạp env), `migrations/0001_init.sql` (5 bảng), `go.mod` (đang có `godotenv`).

---

## Concept nền tảng — ĐỌC KỸ trước khi code

6 thứ dưới đây xuất hiện từ Task 1 và lặp lại khắp dự án. Nắm chắc thì đọc code sau nhẹ tênh. (Concept riêng của từng task — Gin, goroutine, bcrypt, JWT, transaction... — giải thích ngay tại task.)

### a) Biến & zero value
- `x := 5` — khai báo + Go tự đoán kiểu, **chỉ dùng trong hàm**. `var x int` — khai báo tường minh, dùng cả ngoài hàm.
- Biến chưa gán KHÔNG phải `undefined` mà là **zero value**: số→`0`, `string`→`""`, `bool`→`false`, con trỏ/slice/map/error→`nil`.
- Biến khai báo mà **không dùng** → **lỗi compile** (không chỉ cảnh báo như JS). Import thừa cũng lỗi. Chủ ý để code sạch.

### b) Con trỏ `*` và `&` — (khó nhất, đọc chậm)
Con trỏ là biến **chứa ĐỊA CHỈ** của biến khác, thay vì chứa giá trị. JS giấu khái niệm này; Go cho bạn tự chọn truyền *bản sao* hay *địa chỉ*.

Hình dung bộ nhớ là dãy tủ có số (địa chỉ):
```go
x := 10
p := &x          // & = "lấy ĐỊA CHỈ của x". p có kiểu *int
fmt.Println(*p)  // * = "đi tới địa chỉ, lấy giá trị" -> 10
*p = 20          // sửa giá trị tại địa chỉ đó
fmt.Println(x)   // 20  (x đổi theo, vì p trỏ tới chính x)
```
**Vì sao cần?** (1) cho hàm **sửa được biến gốc**: `Scan(&id)` truyền địa chỉ để DB *ghi* kết quả vào `id`; nếu truyền `id` (bản sao) thì ghi vào bản sao, vô ích. (2) tránh copy struct lớn: truyền `*User` chỉ chuyển 1 địa chỉ.
> `nil` = con trỏ chưa trỏ tới đâu. `*p` khi `p == nil` → **panic** (crash).

### c) Struct, method, receiver
`struct` gom nhiều field (≈ object/`type` bên TS). `method` là hàm gắn vào một kiểu; `receiver` là "chủ" của method (giống `this`).
```go
type Counter struct{ n int }

func (c *Counter) Inc()     { c.n++ }        // POINTER receiver: SỬA được bản gốc
func (c Counter)  Get() int { return c.n }   // VALUE receiver: c là bản sao -> chỉ đọc
```
- Value receiver `(c Counter)`: Go **copy** struct → sửa không ăn ra ngoài.
- Pointer receiver `(c *Counter)`: nhận địa chỉ → **sửa được** (và không copy struct lớn).
- Go **không có** `constructor`; quy ước dùng hàm `NewXxx` trả về `*Xxx`:
```go
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }
```

### d) Error — lỗi là GIÁ TRỊ (không có try/catch)
Hàm nào có thể lỗi thì trả thêm một `error` ở cuối. Bạn **chủ động** kiểm tra:
```go
res, err := doSomething()
if err != nil { /* xử lý */ }
```
4 kỹ thuật sẽ dùng nhiều:
- **Sentinel error** (lỗi có tên): `var ErrNotFound = errors.New("...")`.
- **`errors.Is(err, ErrNotFound)`** — so lỗi với sentinel (đừng so bằng chuỗi).
- **Bọc `%w`**: `fmt.Errorf("mở db: %w", err)` — thêm ngữ cảnh nhưng GIỮ lỗi gốc để `errors.Is` sau vẫn nhận ra.
- **`errors.As`** — bóc lỗi ra một kiểu cụ thể để đọc chi tiết (dùng ở buổi 2 với mã lỗi Postgres).
> Sai lầm chết người: `res, _ := f()` (bỏ qua err) rồi dùng `res` → bug ngầm. Luôn check `err`.

### e) `defer`
`defer` hoãn một lệnh tới khi **hàm kết thúc** (dù return ở đâu). Đặt ngay cạnh lệnh mở tài nguyên để không quên dọn:
```go
f, _ := os.Open("x"); defer f.Close()   // chắc chắn đóng
```
Nhiều `defer` chạy **ngược thứ tự** (LIFO). Dùng: `defer database.Close()`, `defer rows.Close()`, `defer tx.Rollback()`.

### f) Package & export (Hoa/thường)
Mỗi thư mục = 1 `package`. Muốn dùng thứ ở package khác: `import` theo đường dẫn module + tên phải **viết Hoa**.
```go
func Load()   {} // public — gọi được từ package khác
func getEnv() {} // private — chỉ trong package
import "github.com/nptdev02/class-reg/internal/config" // -> gọi config.Load()
```
Thư mục `internal/` chỉ code cùng module import được. Cấm import vòng (A↔B) → nên phụ thuộc một chiều `handler → service → repo`.

---

## Task 0: Chuẩn bị môi trường (không viết code)

**Mục tiêu:** Postgres chạy + schema đã tạo, để backend có cái mà nói chuyện.

**Các bước:**
```bash
# 1) Bật Postgres bằng Docker (từ thư mục gốc repo)
pnpm db:up          # hoặc: docker compose up -d

# 2) Tạo schema (5 bảng)
psql "postgres://classreg:classreg@localhost:5432/classreg?sslmode=disable" \
  -f apps/api/migrations/0001_init.sql

# 3) Kiểm tra bảng đã tạo
psql "postgres://classreg:classreg@localhost:5432/classreg?sslmode=disable" -c "\dt"
```
**Verify:** lệnh `\dt` liệt kê 5 bảng: `users`, `students`, `classes`, `class_sessions`, `registrations`.

---

## Task 1: `main.go` — server Gin chạy được (chưa DB)

**Mục tiêu:** `go run` → server lên → `curl /health` trả `{"status":"ok"}`.

**Files:**
- Create: `apps/api/cmd/server/main.go`

**Concept mới (chi tiết):**

**Gin engine** — `gin.Default()` tạo một *router* (bộ định tuyến) kèm sẵn 2 middleware: **Logger** (in log mỗi request) và **Recovery** (nếu code panic thì chặn lại, server không sập).

**Handler & `gin.Context`** — handler là hàm nhận `c *gin.Context`. `c` gói cả request lẫn response; qua nó bạn đọc input và ghi output. `c.JSON(status, data)` trả JSON kèm HTTP status. `gin.H` chỉ là `map[string]any` (xem map ở buổi 2 / giống object JS), nên `gin.H{"status":"ok"}` ≈ `{status:"ok"}`.

**goroutine — chạy song song.** `go f()` chạy `f` trên một "luồng nhẹ" riêng và **KHÔNG chờ** nó xong. Ở đây bắt buộc, vì `srv.ListenAndServe()` **block mãi mãi** (chạy tới khi server tắt); nếu gọi thẳng trong `main` thì các dòng bên dưới (bắt tín hiệu tắt) không bao giờ tới. Đưa server vào goroutine để `main` rảnh tay đi tiếp.
> ⚠️ Khác JS: JS đơn luồng (async/await + event loop). Go chạy **đa luồng thật** — nhiều goroutine đồng thời trên nhiều CPU. Đây là nền của bài "chống tranh chỗ" ở buổi 2.

**channel + signal — chờ tín hiệu tắt.** `channel` là "đường ống" truyền dữ liệu **an toàn** giữa các goroutine.
- `quit := make(chan os.Signal, 1)` tạo ống nhận tín hiệu.
- `signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)` bảo Go: khi có Ctrl+C (SIGINT) hoặc lệnh dừng của Docker (SIGTERM) thì đẩy tín hiệu vào ống.
- `<-quit` **ĐỨNG CHỜ** tại dòng đó tới khi ống có tín hiệu → nhờ vậy `main` không thoát, server cứ chạy.
- Nhận được tín hiệu mới chạy `srv.Shutdown(ctx)` — tắt êm: ngừng nhận request mới, đợi request đang dở xong (tối đa 10s) rồi mới đóng.

**Cài Gin:**
```bash
cd apps/api && go get github.com/gin-gonic/gin
```

**Code — `apps/api/cmd/server/main.go`:**
```go
// Package main là điểm khởi động của backend.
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

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

func main() {
	cfg := config.Load() // nạp PORT, DATABASE_URL, JWT...

	r := gin.Default()
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Bọc engine trong http.Server để kiểm soát vòng đời + tắt êm.
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: r}

	// Chạy server trong goroutine để main còn xuống dưới chờ tín hiệu tắt.
	go func() {
		log.Printf("server chạy tại http://localhost:%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server lỗi: %v", err)
		}
	}()

	// Graceful shutdown: <-quit đứng chờ tới khi có Ctrl+C / SIGTERM.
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
```

**Verify:**
```bash
go run ./cmd/server
# tab khác:
curl -s localhost:8080/health   # -> {"status":"ok"}
# quay lại tab server: Ctrl+C -> thấy "đang tắt server..." rồi "server đã tắt"
```

**Commit:**
```bash
git add apps/api/cmd/server/main.go apps/api/go.mod apps/api/go.sum
git commit -m "feat(api): main + Gin server + /health"
```

---

## Task 2: `internal/db` — kết nối Postgres

**Mục tiêu:** một hàm `Connect(dsn)` trả về `*sql.DB` đã ping thành công.

**Files:**
- Create: `apps/api/internal/db/db.go`

**Concept mới:**
- **`database/sql`**: API chuẩn của Go để nói chuyện với SQL DB. `*sql.DB` KHÔNG phải 1 kết nối, mà là **connection pool** (nhiều kết nối tái dùng) — quan trọng khi nhiều request cùng lúc.
- **driver pgx**: `import _ "github.com/jackc/pgx/v5/stdlib"` — dấu `_` nghĩa là import chỉ để chạy `init()` đăng ký driver tên `"pgx"`, không dùng trực tiếp.
- **`%w`**: bọc lỗi giữ nguyên gốc để truy vết (`fmt.Errorf("...: %w", err)`).

**Cài pgx:**
```bash
go get github.com/jackc/pgx/v5
```

**Code — `apps/api/internal/db/db.go`:**
```go
package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // đăng ký driver "pgx"
)

func Connect(dsn string) (*sql.DB, error) {
	database, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("mở db: %w", err)
	}

	// Cấu hình pool — giới hạn số kết nối song song chạm tới Postgres.
	database.SetMaxOpenConns(25)
	database.SetMaxIdleConns(25)
	database.SetConnMaxLifetime(5 * time.Minute)

	if err := database.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return database, nil
}
```

**Verify:** chưa gọi ở đâu nên chỉ cần compile:
```bash
go build ./...   # BUILD OK (không in gì)
```

---

## Task 3: `internal/router` + nối DB vào `main`

**Mục tiêu:** tách phần dựng route ra `router.New(cfg, db)`; `/health` giờ ping cả DB; `main` kết nối DB lúc khởi động.

**Files:**
- Create: `apps/api/internal/router/router.go`
- Modify: `apps/api/cmd/server/main.go`

**Concept mới:**
- **Tách lớp**: `main` chỉ lo khởi động (config, db, server). `router` lo gắn route. Dễ đọc, dễ mở rộng.
- **`r.Group("/api")`**: gom route chung prefix — mọi endpoint nghiệp vụ nằm dưới `/api`.

**Code — `apps/api/internal/router/router.go`:**
```go
package router

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

func New(cfg config.Config, db *sql.DB) *gin.Engine {
	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		if err := db.Ping(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "db_down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	api := r.Group("/api")
	_ = api // Task 5 sẽ gắn auth vào đây

	return r
}
```

**Sửa `main.go`** — thay đoạn tạo `r := gin.Default()` + route health bằng:
```go
	// sau cfg := config.Load()
	database, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("không kết nối được database: %v", err)
	}
	defer database.Close()
	log.Println("đã kết nối Postgres")

	r := router.New(cfg, database)
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: r}
	// ... phần goroutine + graceful shutdown giữ nguyên
```
Nhớ thêm import: `"github.com/nptdev02/class-reg/internal/db"` và `"github.com/nptdev02/class-reg/internal/router"`, và bỏ import `"github.com/gin-gonic/gin"` khỏi main nếu không còn dùng (Go báo lỗi import thừa).

**Verify:**
```bash
go run ./cmd/server
curl -s localhost:8080/health   # -> {"status":"ok"} (khi Postgres đang chạy)
# thử tắt Postgres (pnpm db:down) rồi curl lại -> {"status":"db_down"}
```

**Commit:** `git commit -am "feat(api): kết nối Postgres + tách router"`

---

## Task 4: Auth — `model.go` (struct + DTO)

**Mục tiêu:** định nghĩa kiểu dữ liệu cho user và cho request/response.

**Files:**
- Create: `apps/api/internal/auth/model.go`

**Concept mới:**
- **struct tag** `` `json:"email" binding:"required,email"` ``: chỉ dẫn cho Gin biết field JSON tên gì + luật validate. `binding` do Gin dùng để tự kiểm tra input.
- **Tách DTO khỏi model DB**: `User` (khớp bảng) khác `RegisterRequest` (dữ liệu client gửi) khác `UserResponse` (trả ra, **không có password**). Đây là thói quen mid-level: không phơi hash password ra ngoài.

**Code — `apps/api/internal/auth/model.go`:**
```go
package auth

import "time"

// User khớp với bảng users trong DB.
type User struct {
	ID           int64
	Email        string
	PasswordHash string
	FullName     string
	Role         string
	CreatedAt    time.Time
}

// RegisterRequest — dữ liệu client gửi khi đăng ký.
// Chú ý: KHÔNG có Role — role do server quyết (mặc định "parent"),
// tránh client tự phong mình làm giáo vụ.
type RegisterRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
	FullName string `json:"fullName" binding:"required"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// UserResponse — bản rút gọn trả cho client (không lộ password_hash).
type UserResponse struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"fullName"`
	Role     string `json:"role"`
}

type AuthResponse struct {
	Token string       `json:"token"`
	User  UserResponse `json:"user"`
}
```

**Verify:** `go build ./...` → BUILD OK.

---

## Task 5: Auth — `repository.go` (SQL thuần)

**Mục tiêu:** hai hàm chạm DB: tạo user, lấy user theo email.

**Files:**
- Create: `apps/api/internal/auth/repository.go`

**Concept mới (chi tiết):** *(method/receiver, con trỏ, sentinel error đã có ở "Concept nền tảng"; đây là phần riêng cho DB)*

- **`QueryRowContext(ctx, sql, args...)` + `Scan(&...)`** — chạy SQL trả về ĐÚNG 1 dòng, rồi `Scan` "đổ" từng cột vào biến Go **theo đúng thứ tự** trong SELECT. Phải truyền **địa chỉ** (`&u.ID`) để `Scan` *ghi* kết quả vào biến (nhớ dấu `&` — xem con trỏ ở phần nền tảng).
- **Placeholder `$1, $2`** — chỗ điền tham số **an toàn**. TUYỆT ĐỐI không nối chuỗi SQL bằng `+ email +` → dính **SQL injection**. Đây là điểm bảo mật mid-level.
- **`RETURNING id`** — mẹo của Postgres: `INSERT ... RETURNING id` trả luôn `id` vừa sinh, khỏi phải query lại.
- **`errors.Is(err, sql.ErrNoRows)`** — khi query không có dòng nào, `database/sql` trả lỗi đặc biệt `sql.ErrNoRows`. Ta bắt nó rồi đổi sang sentinel `ErrUserNotFound` cho lớp `service` dễ xử lý.
- **`context.Context` (tham số ĐẦU TIÊN)** — "gói tín hiệu" đi kèm request, mang deadline + tín hiệu huỷ (giống `AbortController` khi `fetch` bên JS). Truyền `ctx` xuyên từ handler → service → repo → DB; nếu client ngắt kết nối, câu query cũng dừng, không phí tài nguyên. Quy ước: luôn là tham số đầu.

**Code — `apps/api/internal/auth/repository.go`:**
```go
package auth

import (
	"context"
	"database/sql"
	"errors"
)

var ErrUserNotFound = errors.New("không tìm thấy user")

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateUser(ctx context.Context, u *User) (int64, error) {
	const q = `
		INSERT INTO users (email, password_hash, full_name, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id`
	var id int64
	err := r.db.QueryRowContext(ctx, q, u.Email, u.PasswordHash, u.FullName, u.Role).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	const q = `
		SELECT id, email, password_hash, full_name, role
		FROM users WHERE email = $1`
	var u User
	err := r.db.QueryRowContext(ctx, q, email).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound // không có dòng nào -> đổi sang lỗi có tên
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}
```

> ⚠️ Cạm bẫy: dùng `$1, $2` (placeholder) chứ **tuyệt đối không** nối chuỗi SQL bằng `+` — dính SQL injection. Đây là điểm bảo mật mid-level.

**Verify:** `go build ./...` → BUILD OK.

---

## Task 6: Auth — `jwt.go` (phát / đọc token)

**Mục tiêu:** `GenerateToken(...)` tạo JWT ký bằng secret; `ParseToken(...)` verify + đọc claims.

**Files:**
- Create: `apps/api/internal/auth/jwt.go`

**Concept mới:**
- **JWT** = chuỗi gồm 3 phần (header.payload.signature). Server ký bằng `secret`; ai sửa payload thì chữ ký sai → lộ ngay.
- **Claims**: dữ liệu nhét trong token (ở đây: userID + role + hạn dùng).
- **Embed struct** `jwt.RegisteredClaims`: nhúng struct có sẵn để tái dùng field chuẩn (exp, iat).

**Cài lib:**
```bash
go get github.com/golang-jwt/jwt/v5
```

**Code — `apps/api/internal/auth/jwt.go`:**
```go
package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateToken(userID int64, role, secret string, ttl time.Duration) (string, error) {
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

func ParseToken(tokenStr, secret string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	return claims, nil
}
```

**Verify (viết test đầu tiên! — introduce `go test`):**

Tạo `apps/api/internal/auth/jwt_test.go`:
```go
package auth

import (
	"testing"
	"time"
)

func TestGenerateAndParseToken(t *testing.T) {
	secret := "test-secret"
	token, err := GenerateToken(42, "parent", secret, time.Hour)
	if err != nil {
		t.Fatalf("tạo token lỗi: %v", err)
	}

	claims, err := ParseToken(token, secret)
	if err != nil {
		t.Fatalf("parse token lỗi: %v", err)
	}
	if claims.UserID != 42 {
		t.Errorf("UserID = %d, muốn 42", claims.UserID)
	}
	if claims.Role != "parent" {
		t.Errorf("Role = %q, muốn parent", claims.Role)
	}
}
```
Chạy:
```bash
go test ./internal/auth/ -run TestGenerateAndParseToken -v   # PASS
```

**Commit:** `git commit -am "feat(auth): model + repository + jwt (+test)"`

---

## Task 7: Auth — `service.go` (nghiệp vụ)

**Mục tiêu:** `Register` (hash + chống trùng email + tạo user + phát token) và `Login` (so mật khẩu + phát token).

**Files:**
- Create: `apps/api/internal/auth/service.go`

**Concept mới:**
- **bcrypt**: hàm băm mật khẩu 1 chiều, có "muối" tự động. Lưu hash chứ không lưu mật khẩu gốc.
- **`errors.Is`**: so lỗi với sentinel để rẽ nhánh xử lý.
- **Bảo mật**: khi login sai, trả CÙNG một lỗi cho "email không tồn tại" và "sai mật khẩu" → tránh lộ email nào có thật.

**Cài bcrypt:**
```bash
go get golang.org/x/crypto/bcrypt
```

**Code — `apps/api/internal/auth/service.go`:**
```go
package auth

import (
	"context"
	"errors"

	"golang.org/x/crypto/bcrypt"

	"github.com/nptdev02/class-reg/internal/config"
)

var (
	ErrEmailTaken         = errors.New("email đã được đăng ký")
	ErrInvalidCredentials = errors.New("email hoặc mật khẩu không đúng")
)

type Service struct {
	repo *Repository
	cfg  config.Config
}

func NewService(repo *Repository, cfg config.Config) *Service {
	return &Service{repo: repo, cfg: cfg}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (*AuthResponse, error) {
	// 1) email đã tồn tại?
	existing, err := s.repo.GetUserByEmail(ctx, req.Email)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, ErrEmailTaken
	}

	// 2) hash mật khẩu
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// 3) tạo user — role mặc định "parent" (KHÔNG lấy từ client)
	u := &User{
		Email:        req.Email,
		PasswordHash: string(hash),
		FullName:     req.FullName,
		Role:         "parent",
	}
	id, err := s.repo.CreateUser(ctx, u)
	if err != nil {
		return nil, err
	}
	u.ID = id

	return s.buildAuthResponse(u)
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthResponse, error) {
	u, err := s.repo.GetUserByEmail(ctx, req.Email)
	if errors.Is(err, ErrUserNotFound) {
		return nil, ErrInvalidCredentials // không lộ "email không tồn tại"
	}
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}
	return s.buildAuthResponse(u)
}

func (s *Service) buildAuthResponse(u *User) (*AuthResponse, error) {
	token, err := GenerateToken(u.ID, u.Role, s.cfg.JWTSecret, s.cfg.JWTTTL)
	if err != nil {
		return nil, err
	}
	return &AuthResponse{
		Token: token,
		User: UserResponse{
			ID:       u.ID,
			Email:    u.Email,
			FullName: u.FullName,
			Role:     u.Role,
		},
	}, nil
}
```

**Verify:** `go build ./...` → BUILD OK.

---

## Task 8: Auth — `handler.go` (HTTP) + wiring

**Mục tiêu:** 2 endpoint `POST /api/auth/register` và `/login`; ráp repo → service → handler.

**Files:**
- Create: `apps/api/internal/auth/handler.go`
- Modify: `apps/api/internal/router/router.go` (gọi `auth.RegisterRoutes`)

**Concept mới:**
- **`c.ShouldBindJSON(&req)`**: đọc body JSON vào struct + chạy luật `binding`. Lỗi → trả 400.
- **Dependency injection bằng tay**: trong `RegisterRoutes`, tự tạo `repo → service → handler` rồi truyền vào nhau.
- **Map lỗi → HTTP status**: 409 (trùng email), 401 (sai đăng nhập), 400 (input sai), 500 (lỗi hệ thống).

**Code — `apps/api/internal/auth/handler.go`:**
```go
package auth

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/config"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes ráp các lớp rồi gắn route vào group /api.
func RegisterRoutes(rg *gin.RouterGroup, cfg config.Config, db *sql.DB) {
	repo := NewRepository(db)
	service := NewService(repo, cfg)
	h := NewHandler(service)

	g := rg.Group("/auth")
	g.POST("/register", h.register)
	g.POST("/login", h.login)
}

func (h *Handler) register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.service.Register(c.Request.Context(), req)
	switch {
	case errors.Is(err, ErrEmailTaken):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
	default:
		c.JSON(http.StatusCreated, res)
	}
}

func (h *Handler) login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := h.service.Login(c.Request.Context(), req)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
	default:
		c.JSON(http.StatusOK, res)
	}
}
```

**Sửa `router.go`** — thay `_ = api` bằng:
```go
	auth.RegisterRoutes(api, cfg, db)
```
và thêm import `"github.com/nptdev02/class-reg/internal/auth"`.

**Verify:**
```bash
go run ./cmd/server
# Đăng ký:
curl -s -X POST localhost:8080/api/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"email":"a@b.com","password":"secret1","fullName":"Nguyen A"}'
# -> 201 + {"token":"...","user":{...,"role":"parent"}}

# Đăng ký lại y hệt -> 409 {"error":"email đã được đăng ký"}
# Đăng nhập đúng:
curl -s -X POST localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"a@b.com","password":"secret1"}'      # -> 200 + token
# Sai mật khẩu -> 401
```

**Commit:** `git commit -am "feat(auth): register/login endpoints + wiring"`

---

## Task 9: Auth — `middleware.go` (bảo vệ route)

**Mục tiêu:** `AuthMiddleware` verify JWT rồi gắn user vào context; `RequireRole` chặn theo vai trò.

**Files:**
- Create: `apps/api/internal/auth/middleware.go`

**Concept mới:**
- **Middleware trong Gin** = hàm trả về `gin.HandlerFunc`, chạy *trước* handler. `c.Next()` cho đi tiếp, `c.Abort()` chặn.
- **`c.Set` / `c.GetString`**: nhét/đọc dữ liệu trong context của request (ví dụ userID sau khi verify).
- **Header `Authorization: Bearer <token>`**: chuẩn mang JWT.

**Code — `apps/api/internal/auth/middleware.go`:**
```go
package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	CtxUserID = "userID"
	CtxRole   = "role"
)

func AuthMiddleware(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "thiếu token"})
			c.Abort()
			return
		}
		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims, err := ParseToken(tokenStr, secret)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "token không hợp lệ"})
			c.Abort()
			return
		}
		c.Set(CtxUserID, claims.UserID)
		c.Set(CtxRole, claims.Role)
		c.Next()
	}
}

func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString(CtxRole) != role {
			c.JSON(http.StatusForbidden, gin.H{"error": "không đủ quyền"})
			c.Abort()
			return
		}
		c.Next()
	}
}
```

**Verify (tạm):** thêm route thử trong `router.go` để test middleware:
```go
	// route tạm để kiểm tra middleware — xóa sau khi có module thật
	api.GET("/me", auth.AuthMiddleware(cfg.JWTSecret), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"userID": c.GetInt64(auth.CtxUserID),
			"role":   c.GetString(auth.CtxRole),
		})
	})
```
```bash
# lấy token từ login, rồi:
curl -s localhost:8080/api/me -H "Authorization: Bearer <TOKEN>"   # -> {"userID":1,"role":"parent"}
curl -s localhost:8080/api/me                                       # -> 401 thiếu token
```
Test xong nhớ **xóa route `/me` tạm**.

**Commit:** `git commit -am "feat(auth): JWT middleware + RequireRole"`

---

## Xong buổi 1 — checklist tự đánh giá

- [ ] `go build ./...` và `go vet ./...` sạch, `gofmt -l .` trống.
- [ ] `go test ./...` xanh (test JWT).
- [ ] register → 201, trùng email → 409, login đúng → 200, sai → 401.
- [ ] `/health` phản ánh trạng thái DB.
- [ ] Hiểu được: vì sao chia handler/service/repo, vì sao role không lấy từ client, bcrypt để làm gì, middleware chạy khi nào.

## Cấu trúc sau buổi 1
```
apps/api/
├── cmd/server/main.go
├── internal/
│   ├── config/config.go
│   ├── db/db.go
│   ├── router/router.go
│   └── auth/
│       ├── model.go
│       ├── repository.go
│       ├── jwt.go        + jwt_test.go
│       ├── service.go
│       ├── handler.go
│       └── middleware.go
└── migrations/0001_init.sql
```

## Tiếp theo (plan riêng — buổi 2)
- `class` (giáo vụ tạo lớp + list còn chỗ) & `student` (phụ huynh thêm con).
- `registration` — **trọng tâm concurrency**: naive → test 100 goroutine thấy oversell → fix bằng atomic `UPDATE` trong transaction → dò trùng giờ.
- Dashboard giáo vụ. Cách tạo tài khoản `giao_vu`: `UPDATE users SET role='giao_vu' WHERE email='...';`

---

# Phụ lục A — Concept Go nền tảng (kèm ví dụ nhỏ)

Mỗi mục: giải thích ngắn + ví dụ độc lập (không liên quan dự án cho dễ ngấm) + so với JS.

### A1. Package & export (Hoa/thường)
Mọi file thuộc một `package`. Tên bắt đầu bằng **chữ Hoa = public**, chữ thường = private trong package. Go **không có** từ khóa `export`.
```go
package mathx

func Add(a, b int) int { return a + b } // Add: gọi được từ package khác
func helper() int      { return 0 }      // helper: chỉ trong package này
```

### A2. Biến: `:=`, `var`, và zero value
`:=` = khai báo + suy kiểu (chỉ trong hàm). `var` khai báo có kiểu. Biến chưa gán nhận **zero value** (không phải `undefined`).
```go
x := 5          // int
var y int       // 0
var s string    // ""
var ok bool     // false
var p *int      // nil
```
> JS: `let y;` → `undefined`. Go: `var y int` → `0`. Go không có undefined.

### A3. Struct & struct literal
Struct gom nhiều field — giống `type`/object bên TS.
```go
type Point struct {
	X int
	Y int
}

p := Point{X: 1, Y: 2}   // tạo giá trị
fmt.Println(p.X)          // 1
```

### A4. Con trỏ (`*` và `&`)
`&x` = lấy địa chỉ của `x`. `*p` = lấy giá trị tại địa chỉ đó.
```go
x := 10
p := &x       // p trỏ tới x
*p = 20       // sửa x qua con trỏ
fmt.Println(x) // 20
```
> Trong dự án: `*sql.DB`, `*gin.Context`, `NewRepository` trả `*Repository` — con trỏ để nhiều nơi dùng chung một thứ, không copy.

### A5. Method + receiver (value vs pointer)
Method là hàm "gắn" vào một kiểu. `receiver` giống `this`.
```go
type Counter struct{ n int }

func (c *Counter) Inc()     { c.n++ }        // pointer receiver: SỬA được bản gốc
func (c Counter)  Get() int { return c.n }   // value receiver: chỉ đọc (bản sao)

c := &Counter{}
c.Inc()
fmt.Println(c.Get()) // 1
```
> Dùng `*` receiver khi method cần thay đổi struct (như `Repository` giữ `db`).

### A6. Xử lý lỗi (error)
Go trả lỗi như một giá trị, kiểm tra ngay bằng `if err != nil`.
```go
func div(a, b int) (int, error) {
	if b == 0 {
		return 0, errors.New("chia cho 0")
	}
	return a / b, nil
}

res, err := div(10, 0)
if err != nil {
	fmt.Println("lỗi:", err)
}
```
**Sentinel error** (lỗi có tên) + `errors.Is` để rẽ nhánh:
```go
var ErrNotFound = errors.New("not found")

if errors.Is(err, ErrNotFound) { /* xử lý riêng */ }
```
**Bọc lỗi** giữ gốc bằng `%w`:
```go
return fmt.Errorf("mở db: %w", err) // errors.Is vẫn nhận ra lỗi gốc bên trong
```
> JS dùng `try/catch`. Go: lỗi là giá trị trả về — rõ ràng, không "ném" ngầm.

### A7. Slice & map
```go
nums := []int{1, 2, 3}       // slice = mảng động (giống array JS)
nums = append(nums, 4)        // [1 2 3 4]

m := map[string]int{"a": 1}  // map (giống object JS)
m["b"] = 2
val, ok := m["a"]            // ok=true nếu key tồn tại
```
> `gin.H` chính là `map[string]any`.

### A8. `[]byte` vs `string`
```go
s := "hello"
b := []byte(s)    // string -> []byte
s2 := string(b)   // []byte -> string
```
> bcrypt và JWT nhận `[]byte`, nên hay phải ép kiểu `[]byte(password)`.

### A9. Interface (ngầm định)
Kiểu nào có đủ method của interface thì "là" interface đó — **không cần `implements`**.
```go
type Stringer interface {
	String() string
}

type User struct{ Name string }
func (u User) String() string { return "User:" + u.Name }
// User tự động "là" Stringer vì có method String()
```
> Nhờ vậy `*gin.Engine` "là" `http.Handler` → cắm thẳng vào `http.Server`.

### A10. Hàm trả về hàm (closure) — nền của middleware
```go
func multiplier(factor int) func(int) int {
	return func(n int) int { return n * factor }
}

double := multiplier(2)
fmt.Println(double(5)) // 10
```
> `AuthMiddleware(secret)` dùng đúng kiểu này: nhận `secret`, trả về một handler "nhớ" secret đó.

### A11. goroutine & channel
`go f()` chạy `f` song song (luồng nhẹ). `channel` là ống truyền dữ liệu an toàn giữa các goroutine.
```go
ch := make(chan string)
go func() {
	ch <- "xong"   // gửi vào channel
}()
msg := <-ch        // ĐỨNG CHỜ tới khi nhận được
fmt.Println(msg)   // xong
```
> `main.go` dùng channel để chờ tín hiệu Ctrl+C rồi mới tắt server.

### A12. `defer`
Hoãn một lệnh tới khi hàm kết thúc — để dọn tài nguyên.
```go
func read() {
	f, _ := os.Open("file.txt")
	defer f.Close() // chắc chắn chạy khi hàm return, dù return ở đâu
	// ... đọc file ...
}
```
> Trong `main`: `defer database.Close()`.

### A13. `context.Context`
Mang deadline/tín hiệu hủy xuyên suốt chuỗi gọi. Theo convention là **tham số đầu tiên**.
```go
func fetch(ctx context.Context, id int) error {
	// truyền ctx xuống hàm DB để nếu request bị hủy thì dừng luôn
	return nil
}
```
> Mọi hàm chạm DB trong dự án đều nhận `ctx` (ví dụ `CreateUser(ctx, u)`).

### A14. struct tag
Metadata gắn vào field, các thư viện đọc để biết cách xử lý.
```go
type Req struct {
	Email string `json:"email" binding:"required,email"`
}
```
> `json:"email"` → khi trả JSON field tên `email`. `binding:"required,email"` → Gin tự validate.

### A15. `switch` không điều kiện (thay if/else if dài)
```go
switch {
case errors.Is(err, ErrEmailTaken):
	// 409
case err != nil:
	// 500
default:
	// 201 OK
}
```
> Gọn và dễ đọc hơn chuỗi `if ... else if ...`; dùng ở `handler.go` để map lỗi → HTTP status.

# Backend Buổi 2 — Students · Classes · Registration (Concurrency) · Dashboard

> **Tiếp nối** `2026-07-06-backend-buoi1-foundation-auth.md`. Concept cơ bản (con trỏ, struct/method, error, defer, package...) xem mục **"Concept nền tảng"** ở đầu plan buổi 1. Ở đây chỉ giải thích concept MỚI, ngay tại task dùng nó.
>
> Cách dùng: tự gõ, chạy *Verify*, hiểu rồi đi tiếp. Kẹt → hỏi mentor.

**Goal:** Hoàn thiện backend: phụ huynh thêm con → xem lớp → **đăng ký lớp an toàn khi tranh nhau** (chống oversell + trùng giờ) → giáo vụ xem dashboard.

**Architecture:** Vẫn handler → service → repository. Điểm nhấn: mọi thao tác đăng ký nằm trong **một transaction**; chống oversell bằng **UPDATE nguyên tử**; có **test 100 goroutine** chứng minh không oversell.

**Tiền đề:** buổi 1 xong (auth chạy được), Postgres đang chạy, migration đã áp.

**Concept MỚI của buổi 2:** transaction (`BeginTx`/`Commit`/`Rollback`), `defer tx.Rollback()`, UPDATE nguyên tử + `RowsAffected`, `errors.As` + mã lỗi Postgres, JOIN nhiều bảng, `sync.WaitGroup` + `sync/atomic`, integration test.

---

## Task 10: Module `student`

**Mục tiêu:** phụ huynh thêm con + xem danh sách con của mình. (Bỏ `dob` cho gọn — cột vẫn còn, để NULL; thêm sau nếu cần.)

**Files:**
- Create: `apps/api/internal/student/{model.go,repository.go,service.go,handler.go}`

**Concept mới:** lấy `userID` (phụ huynh đang đăng nhập) từ context do `AuthMiddleware` gắn: `c.GetInt64(auth.CtxUserID)`.

**`model.go`:**
```go
package student

type Student struct {
	ID       int64  `json:"id"`
	ParentID int64  `json:"parentId"`
	FullName string `json:"fullName"`
}

type CreateStudentRequest struct {
	FullName string `json:"fullName" binding:"required"`
}
```

**`repository.go`:**
```go
package student

import (
	"context"
	"database/sql"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, parentID int64, fullName string) (int64, error) {
	const q = `INSERT INTO students (parent_id, full_name) VALUES ($1, $2) RETURNING id`
	var id int64
	err := r.db.QueryRowContext(ctx, q, parentID, fullName).Scan(&id)
	return id, err
}

func (r *Repository) ListByParent(ctx context.Context, parentID int64) ([]Student, error) {
	const q = `SELECT id, parent_id, full_name FROM students WHERE parent_id = $1 ORDER BY id`
	rows, err := r.db.QueryContext(ctx, q, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close() // LUÔN đóng rows

	var out []Student
	for rows.Next() { // lặp từng dòng
		var s Student
		if err := rows.Scan(&s.ID, &s.ParentID, &s.FullName); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err() // kiểm tra lỗi phát sinh trong lúc lặp
}
```
> **Concept — đọc NHIỀU dòng:** khác `QueryRow` (1 dòng), `Query` trả `*sql.Rows`; phải `defer rows.Close()`, lặp `rows.Next()` + `rows.Scan(...)`, và cuối cùng check `rows.Err()`.

**`service.go`:**
```go
package student

import "context"

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, parentID int64, fullName string) (*Student, error) {
	id, err := s.repo.Create(ctx, parentID, fullName)
	if err != nil {
		return nil, err
	}
	return &Student{ID: id, ParentID: parentID, FullName: fullName}, nil
}

func (s *Service) List(ctx context.Context, parentID int64) ([]Student, error) {
	return s.repo.ListByParent(ctx, parentID)
}
```

**`handler.go`:**
```go
package student

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/auth"
)

type Handler struct{ service *Service }

// RegisterRoutes: rg đã được gắn AuthMiddleware ở router (nên chắc chắn có userID).
func RegisterRoutes(rg *gin.RouterGroup, db *sql.DB) {
	h := &Handler{service: NewService(NewRepository(db))}
	rg.POST("/students", h.create)
	rg.GET("/students", h.list)
}

func (h *Handler) create(c *gin.Context) {
	var req CreateStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	parentID := c.GetInt64(auth.CtxUserID) // do AuthMiddleware gắn
	s, err := h.service.Create(c.Request.Context(), parentID, req.FullName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusCreated, s)
}

func (h *Handler) list(c *gin.Context) {
	parentID := c.GetInt64(auth.CtxUserID)
	list, err := h.service.List(c.Request.Context(), parentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusOK, list)
}
```
*(Wiring vào router làm ở Task 15. Verify cả cụm ở cuối.)*

---

## Task 11: Module `class`

**Mục tiêu:** giáo vụ tạo lớp + buổi học (trong 1 transaction); ai cũng xem được danh sách lớp (kèm **còn chỗ**) và chi tiết.

**Files:**
- Create: `apps/api/internal/class/{model.go,repository.go,service.go,handler.go}`

**`model.go`:**
```go
package class

type Session struct {
	DayOfWeek int    `json:"dayOfWeek"` // 0=CN..6=T7
	StartTime string `json:"startTime"` // "18:00"
	EndTime   string `json:"endTime"`   // "19:30"
}

type Class struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Level       string    `json:"level"`
	TeacherName string    `json:"teacherName"`
	Capacity    int       `json:"capacity"`
	Enrolled    int       `json:"enrolled"`
	SeatsLeft   int       `json:"seatsLeft"` // = capacity - enrolled
	Status      string    `json:"status"`
	Sessions    []Session `json:"sessions,omitempty"`
}

type CreateClassRequest struct {
	Name        string    `json:"name" binding:"required"`
	Level       string    `json:"level"`
	TeacherName string    `json:"teacherName"`
	Capacity    int       `json:"capacity" binding:"required,gt=0"`
	Sessions    []Session `json:"sessions" binding:"required,dive"`
}
```
> **Concept — `binding:"...,dive"`**: `dive` bảo validator kiểm tra từng phần tử trong slice `Sessions`.

**`repository.go`:**
```go
package class

import (
	"context"
	"database/sql"
	"errors"
)

var ErrClassNotFound = errors.New("không tìm thấy lớp")

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// Create tạo lớp + các buổi trong MỘT transaction (cùng thành công hoặc cùng huỷ).
func (r *Repository) Create(ctx context.Context, c *CreateClassRequest) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback() // nếu chưa Commit thì tự rollback -> không để lớp "nửa vời"

	var id int64
	const insClass = `
		INSERT INTO classes (name, level, teacher_name, capacity)
		VALUES ($1, $2, $3, $4) RETURNING id`
	if err := tx.QueryRowContext(ctx, insClass, c.Name, c.Level, c.TeacherName, c.Capacity).Scan(&id); err != nil {
		return 0, err
	}

	const insSes = `
		INSERT INTO class_sessions (class_id, day_of_week, start_time, end_time)
		VALUES ($1, $2, $3, $4)`
	for _, s := range c.Sessions {
		if _, err := tx.ExecContext(ctx, insSes, id, s.DayOfWeek, s.StartTime, s.EndTime); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (r *Repository) List(ctx context.Context) ([]Class, error) {
	const q = `
		SELECT id, name, COALESCE(level,''), COALESCE(teacher_name,''),
		       capacity, enrolled, status
		FROM classes ORDER BY id`
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Class
	for rows.Next() {
		var c Class
		if err := rows.Scan(&c.ID, &c.Name, &c.Level, &c.TeacherName,
			&c.Capacity, &c.Enrolled, &c.Status); err != nil {
			return nil, err
		}
		c.SeatsLeft = c.Capacity - c.Enrolled
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*Class, error) {
	const q = `
		SELECT id, name, COALESCE(level,''), COALESCE(teacher_name,''),
		       capacity, enrolled, status
		FROM classes WHERE id = $1`
	var c Class
	err := r.db.QueryRowContext(ctx, q, id).Scan(&c.ID, &c.Name, &c.Level,
		&c.TeacherName, &c.Capacity, &c.Enrolled, &c.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrClassNotFound
	}
	if err != nil {
		return nil, err
	}
	c.SeatsLeft = c.Capacity - c.Enrolled

	// lấy các buổi học (dùng ::text để scan TIME ra string cho dễ)
	const sq = `
		SELECT day_of_week, start_time::text, end_time::text
		FROM class_sessions WHERE class_id = $1 ORDER BY day_of_week, start_time`
	rows, err := r.db.QueryContext(ctx, sq, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.DayOfWeek, &s.StartTime, &s.EndTime); err != nil {
			return nil, err
		}
		c.Sessions = append(c.Sessions, s)
	}
	return &c, rows.Err()
}
```
> **Concept — `COALESCE(level,'')`**: cột `level` có thể NULL; `COALESCE` đổi NULL thành `''` để `Scan` vào `string` không lỗi. **`::text`**: ép kiểu TIME sang text để scan vào `string` gọn gàng.

**`service.go`:**
```go
package class

import "context"

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, req *CreateClassRequest) (int64, error) {
	return s.repo.Create(ctx, req)
}
func (s *Service) List(ctx context.Context) ([]Class, error)             { return s.repo.List(ctx) }
func (s *Service) Get(ctx context.Context, id int64) (*Class, error)     { return s.repo.GetByID(ctx, id) }
```

**`handler.go`:**
```go
package class

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func newHandler(db *sql.DB) *Handler {
	return &Handler{service: NewService(NewRepository(db))}
}

// Route công khai: xem lớp.
func RegisterPublicRoutes(rg *gin.RouterGroup, db *sql.DB) {
	h := newHandler(db)
	rg.GET("/classes", h.list)
	rg.GET("/classes/:id", h.detail)
}

// Route giáo vụ: tạo lớp (rg đã gắn RequireRole("giao_vu")).
func RegisterAdminRoutes(rg *gin.RouterGroup, db *sql.DB) {
	h := newHandler(db)
	rg.POST("/classes", h.create)
}

func (h *Handler) list(c *gin.Context) {
	list, err := h.service.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *Handler) detail(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id không hợp lệ"})
		return
	}
	cl, err := h.service.Get(c.Request.Context(), id)
	if errors.Is(err, ErrClassNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusOK, cl)
}

func (h *Handler) create(c *gin.Context) {
	var req CreateClassRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id, err := h.service.Create(c.Request.Context(), &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}
```
> **Concept — `strconv.ParseInt(c.Param("id"), 10, 64)`**: `:id` trên URL là string, phải đổi sang số.

---

## Task 12: Module `registration` — TRÁI TIM ⭐

**Mục tiêu:** đăng ký lớp an toàn (chống oversell + trùng giờ) trong 1 transaction; huỷ; xem lịch.

**Files:**
- Create: `apps/api/internal/registration/{model.go,repository.go,service.go,handler.go}`

**`model.go`:**
```go
package registration

type RegisterRequest struct {
	StudentID int64 `json:"studentId" binding:"required"`
	ClassID   int64 `json:"classId" binding:"required"`
}

type RegistrationView struct {
	ID        int64  `json:"id"`
	StudentID int64  `json:"studentId"`
	ClassID   int64  `json:"classId"`
	ClassName string `json:"className"`
	Status    string `json:"status"`
}
```

**`repository.go` — phần quan trọng nhất cả dự án:**
```go
package registration

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrClassFull         = errors.New("lớp đã đầy")
	ErrScheduleConflict  = errors.New("trùng lịch học với lớp đang học")
	ErrAlreadyRegistered = errors.New("học viên đã đăng ký lớp này")
	ErrRegistrationNotFound = errors.New("không tìm thấy đăng ký")
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// Register: TẤT CẢ trong 1 transaction. Đây là chỗ chống race condition.
func (r *Repository) Register(ctx context.Context, studentID, classID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // an toàn: nếu return trước Commit -> mọi thay đổi bị huỷ

	// (1) DÒ TRÙNG GIỜ: có buổi nào của lớp mới chồng giờ với lớp học viên đang học?
	//     Hai khoảng [a1,a2) và [b1,b2) chồng nhau <=> a1 < b2 AND b1 < a2.
	const conflictQ = `
		SELECT COUNT(*)
		FROM class_sessions new_cs
		JOIN class_sessions old_cs
		     ON new_cs.day_of_week = old_cs.day_of_week
		    AND new_cs.start_time < old_cs.end_time
		    AND old_cs.start_time < new_cs.end_time
		JOIN registrations reg
		     ON reg.class_id = old_cs.class_id
		    AND reg.student_id = $1
		    AND reg.status = 'active'
		WHERE new_cs.class_id = $2`
	var conflicts int
	if err := tx.QueryRowContext(ctx, conflictQ, studentID, classID).Scan(&conflicts); err != nil {
		return err
	}
	if conflicts > 0 {
		return ErrScheduleConflict
	}

	// (2) CHỐNG OVERSELL bằng UPDATE NGUYÊN TỬ: chỉ +1 nếu còn chỗ.
	//     Điều kiện enrolled < capacity nằm ngay trong WHERE -> không có khe hở race.
	const seatQ = `UPDATE classes SET enrolled = enrolled + 1
	               WHERE id = $1 AND enrolled < capacity`
	res, err := tx.ExecContext(ctx, seatQ, classID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrClassFull // 0 dòng bị sửa = đã đầy (hoặc lớp không tồn tại)
	}

	// (3) GHI bản đăng ký. Nếu trùng (unique index) -> đã đăng ký rồi.
	const insQ = `INSERT INTO registrations (student_id, class_id) VALUES ($1, $2)`
	if _, err := tx.ExecContext(ctx, insQ, studentID, classID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // 23505 = unique_violation
			return ErrAlreadyRegistered // defer Rollback sẽ hoàn lại enrolled đã +1
		}
		return err
	}

	return tx.Commit() // tới đây mới "chốt" — enrolled++ và bản ghi cùng có hiệu lực
}

// Cancel: đánh dấu huỷ + trả ghế lại, trong 1 transaction.
func (r *Repository) Cancel(ctx context.Context, regID, parentID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// chỉ huỷ được đăng ký 'active' thuộc con của CHÍNH phụ huynh này.
	const cancelQ = `
		UPDATE registrations SET status = 'cancelled'
		WHERE id = $1 AND status = 'active'
		  AND student_id IN (SELECT id FROM students WHERE parent_id = $2)
		RETURNING class_id`
	var classID int64
	err = tx.QueryRowContext(ctx, cancelQ, regID, parentID).Scan(&classID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRegistrationNotFound
	}
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE classes SET enrolled = enrolled - 1 WHERE id = $1`, classID); err != nil {
		return err
	}
	return tx.Commit()
}

// List: các đăng ký active của tất cả con của phụ huynh.
func (r *Repository) ListByParent(ctx context.Context, parentID int64) ([]RegistrationView, error) {
	const q = `
		SELECT reg.id, reg.student_id, reg.class_id, cls.name, reg.status
		FROM registrations reg
		JOIN students s ON s.id = reg.student_id
		JOIN classes cls ON cls.id = reg.class_id
		WHERE s.parent_id = $1 AND reg.status = 'active'
		ORDER BY reg.id`
	rows, err := r.db.QueryContext(ctx, q, parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegistrationView
	for rows.Next() {
		var v RegistrationView
		if err := rows.Scan(&v.ID, &v.StudentID, &v.ClassID, &v.ClassName, &v.Status); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
```
> **Concept — transaction:** `BeginTx` mở giao dịch; mọi lệnh chạy qua `tx.` (không phải `r.db.`); `Commit` chốt, `Rollback` huỷ. `defer tx.Rollback()` là mẹo an toàn: nếu hàm return vì lỗi (chưa Commit), rollback tự chạy → không để lại dữ liệu "nửa vời". Sau `Commit`, `Rollback` thành no-op nên gọi thừa cũng không sao.
>
> **Concept — vì sao UPDATE nguyên tử chống được race:** hai request cùng lúc đều chạy `UPDATE ... WHERE enrolled < capacity`. Postgres tự khoá dòng khi UPDATE, nên chúng nối đuôi nhau; khi tới request làm `enrolled` chạm `capacity`, điều kiện `WHERE` sai → 0 dòng bị sửa → biết ngay là hết chỗ. Không hề có bước "đọc rồi mới ghi" tách rời để mà bị chen.
>
> **Concept — `errors.As` + mã `23505`:** khi INSERT vi phạm unique index, Postgres trả lỗi có mã `23505`. `errors.As` "bóc" lỗi ra kiểu `*pgconn.PgError` để đọc `.Code`. Nhờ đó ta phân biệt "đã đăng ký rồi" với lỗi khác.

**`service.go`:**
```go
package registration

import "context"

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) Register(ctx context.Context, studentID, classID int64) error {
	return s.repo.Register(ctx, studentID, classID)
}
func (s *Service) Cancel(ctx context.Context, regID, parentID int64) error {
	return s.repo.Cancel(ctx, regID, parentID)
}
func (s *Service) List(ctx context.Context, parentID int64) ([]RegistrationView, error) {
	return s.repo.ListByParent(ctx, parentID)
}
```
> *Lưu ý mid-level (TODO):* nên kiểm tra `studentID` có đúng là con của `parentID` không trước khi đăng ký (chống phụ huynh đăng ký hộ con người khác). Ở MVP tạm bỏ qua; có thể thêm 1 truy vấn kiểm tra trong `service`.

**`handler.go`:**
```go
package registration

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/auth"
)

type Handler struct{ service *Service }

func RegisterRoutes(rg *gin.RouterGroup, db *sql.DB) {
	h := &Handler{service: NewService(NewRepository(db))}
	rg.POST("/registrations", h.register)
	rg.DELETE("/registrations/:id", h.cancel)
	rg.GET("/registrations", h.list)
}

func (h *Handler) register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	err := h.service.Register(c.Request.Context(), req.StudentID, req.ClassID)
	switch {
	case errors.Is(err, ErrClassFull),
		errors.Is(err, ErrScheduleConflict),
		errors.Is(err, ErrAlreadyRegistered):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()}) // 409
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
	default:
		c.JSON(http.StatusCreated, gin.H{"status": "đăng ký thành công"})
	}
}

func (h *Handler) cancel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id không hợp lệ"})
		return
	}
	parentID := c.GetInt64(auth.CtxUserID)
	err = h.service.Cancel(c.Request.Context(), id, parentID)
	switch {
	case errors.Is(err, ErrRegistrationNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
	default:
		c.JSON(http.StatusOK, gin.H{"status": "đã huỷ"})
	}
}

func (h *Handler) list(c *gin.Context) {
	parentID := c.GetInt64(auth.CtxUserID)
	list, err := h.service.List(c.Request.Context(), parentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusOK, list)
}
```

**Commit:** `git commit -am "feat: student + class + registration modules"`

---

## Task 13: Test concurrency — chứng minh KHÔNG oversell ⭐

**Mục tiêu:** bắn 100 goroutine đăng ký cùng lúc vào lớp `capacity=30`, khẳng định **đúng 30** thành công và `enrolled=30`.

**Files:**
- Create: `apps/api/internal/registration/register_integration_test.go`

**Concept mới (chi tiết):**

**Race condition — chính là bug trung tâm của dự án.** Khi nhiều goroutine cùng đọc/ghi MỘT dữ liệu chung mà không bảo vệ, kết quả sai ngẫu nhiên. Xét đoạn "1000 goroutine cùng `count++`":
```go
var count int
// ... 1000 goroutine cùng chạy: count++
// kết quả thường < 1000 (KHÔNG ổn định)
```
`count++` thực ra gồm 3 bước: **đọc → cộng 1 → ghi**. Hai goroutine có thể cùng đọc `5`, cùng ghi `6` → mất một lần đếm. Đây **đúng y** cảnh "hai phụ huynh cùng thấy còn 1 chỗ, cùng bấm đăng ký → oversell". Test này dựng lại đúng tình huống đó với 100 goroutine tranh 30 chỗ.

**`sync.WaitGroup` — đợi mọi goroutine xong.**
```go
wg.Add(1)              // trước khi bung mỗi goroutine: +1 việc
go func() {
	defer wg.Done()    // trong goroutine: báo "xong" (-1)
	// ...
}()
wg.Wait()              // đứng chờ tới khi mọi việc Done
```
Không có `Wait()`, hàm test sẽ thoát trước khi goroutine kịp chạy.

**`sync/atomic` — đếm an toàn.** Vì lý do race ở trên, đếm số lần thành công bằng `int` thường sẽ SAI. `atomic.AddInt64(&success, 1)` cộng **nguyên tử** (không thể bị chen) → con số chính xác. (Cách khác: bọc bằng `sync.Mutex`.)

**Integration test.** Khác unit test thuần logic (như test JWT ở buổi 1), test này cần **Postgres thật**. Nếu không kết nối được thì `t.Skip(...)` để khỏi fail oan. Dữ liệu seed được dọn ở cuối bằng `defer` (xoá phụ huynh → khoá ngoại `ON DELETE CASCADE` tự xoá luôn students/registrations liên quan).

**Code:**
```go
package registration

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nptdev02/class-reg/internal/db"
)

func testDSN() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://classreg:classreg@localhost:5432/classreg?sslmode=disable"
}

func TestRegister_NoOversell(t *testing.T) {
	database, err := db.Connect(testDSN())
	if err != nil {
		t.Skipf("bỏ qua: cần Postgres đang chạy (%v)", err)
	}
	defer database.Close()

	ctx := context.Background()
	const capacity = 30
	const numStudents = 100

	// seed 1 phụ huynh + 100 học viên + 1 lớp capacity=30
	var parentID int64
	err = database.QueryRow(`INSERT INTO users (email, password_hash, full_name, role)
		VALUES ('race@test.local', 'x', 'Race Parent', 'parent') RETURNING id`).Scan(&parentID)
	if err != nil {
		t.Fatalf("seed parent: %v", err)
	}
	// dọn sạch cuối test (CASCADE xoá luôn students/registrations liên quan)
	defer database.Exec(`DELETE FROM users WHERE id = $1`, parentID)

	studentIDs := make([]int64, numStudents)
	for i := range studentIDs {
		if err := database.QueryRow(
			`INSERT INTO students (parent_id, full_name) VALUES ($1, 'HV') RETURNING id`,
			parentID).Scan(&studentIDs[i]); err != nil {
			t.Fatalf("seed student: %v", err)
		}
	}
	var classID int64
	if err := database.QueryRow(
		`INSERT INTO classes (name, capacity) VALUES ('Lớp Hot', $1) RETURNING id`,
		capacity).Scan(&classID); err != nil {
		t.Fatalf("seed class: %v", err)
	}
	defer database.Exec(`DELETE FROM classes WHERE id = $1`, classID)

	// bắn 100 goroutine đăng ký CÙNG LÚC
	repo := NewRepository(database)
	var wg sync.WaitGroup
	var success int64
	for _, sid := range studentIDs {
		wg.Add(1)
		go func(studentID int64) {
			defer wg.Done()
			if err := repo.Register(ctx, studentID, classID); err == nil {
				atomic.AddInt64(&success, 1)
			}
		}(sid)
	}
	wg.Wait()

	if success != capacity {
		t.Errorf("số đăng ký thành công = %d, PHẢI = %d (oversell!)", success, capacity)
	}
	var enrolled int
	database.QueryRow(`SELECT enrolled FROM classes WHERE id = $1`, classID).Scan(&enrolled)
	if enrolled != capacity {
		t.Errorf("enrolled = %d, PHẢI = %d", enrolled, capacity)
	}
}
```

**Verify:**
```bash
# Postgres phải đang chạy + migration đã áp
go test ./internal/registration/ -run TestRegister_NoOversell -v   # PASS
# chạy nhiều lần cho chắc (concurrency bug hay ẩn):
go test ./internal/registration/ -run TestRegister_NoOversell -count=5
```

> 🔬 **Muốn TẬN MẮT thấy bug oversell?** Tạm thay bước (2) trong `Register` bằng bản NGÂY THƠ:
> ```go
> // đọc rồi mới ghi -> có khe hở race
> var enrolled, capacity int
> tx.QueryRowContext(ctx, `SELECT enrolled, capacity FROM classes WHERE id=$1`, classID).Scan(&enrolled, &capacity)
> if enrolled >= capacity { return ErrClassFull }
> tx.ExecContext(ctx, `UPDATE classes SET enrolled = enrolled + 1 WHERE id=$1`, classID)
> ```
> Chạy lại test → `success` sẽ **> 30** (oversell). Đổi về bản UPDATE nguyên tử → PASS. Đó là bài học đắt nhất của cả dự án.

**Commit:** `git commit -am "test(registration): 100-goroutine no-oversell test"`

---

## Task 14: Dashboard giáo vụ

**Mục tiêu:** giáo vụ xem danh sách lớp kèm sĩ số (đã có `GET /classes`), và xem ai đăng ký một lớp.

**Files:**
- Modify: `apps/api/internal/class/repository.go` (thêm 1 hàm)
- Modify: `apps/api/internal/class/handler.go` (thêm route admin)

**Thêm vào `class/repository.go`:**
```go
type Enrollee struct {
	StudentID   int64  `json:"studentId"`
	StudentName string `json:"studentName"`
	ParentName  string `json:"parentName"`
}

func (r *Repository) ListEnrollees(ctx context.Context, classID int64) ([]Enrollee, error) {
	const q = `
		SELECT s.id, s.full_name, u.full_name
		FROM registrations reg
		JOIN students s ON s.id = reg.student_id
		JOIN users u ON u.id = s.parent_id
		WHERE reg.class_id = $1 AND reg.status = 'active'
		ORDER BY s.full_name`
	rows, err := r.db.QueryContext(ctx, q, classID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Enrollee
	for rows.Next() {
		var e Enrollee
		if err := rows.Scan(&e.StudentID, &e.StudentName, &e.ParentName); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
```

**Thêm vào `class/handler.go`** — trong `RegisterAdminRoutes`:
```go
	rg.GET("/classes", h.list)                        // dashboard: danh sách lớp + sĩ số
	rg.GET("/classes/:id/registrations", h.enrollees) // ai đăng ký lớp
```
và handler:
```go
func (h *Handler) enrollees(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id không hợp lệ"})
		return
	}
	list, err := h.service.repo.ListEnrollees(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "lỗi hệ thống"})
		return
	}
	c.JSON(http.StatusOK, list)
}
```
> *(Để `handler` gọi được `repo`, thêm getter hoặc để `service` expose. Gợi ý gọn: thêm method `func (s *Service) ListEnrollees(...)` trong `service.go` gọi xuống `repo`, rồi handler gọi `h.service.ListEnrollees(...)` — sạch hơn là chọc thẳng `service.repo`.)*

---

## Task 15: Ráp router hoàn chỉnh + chạy end-to-end

**Mục tiêu:** gắn mọi module vào router với đúng lớp bảo vệ.

**Sửa `internal/router/router.go`:**
```go
package router

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nptdev02/class-reg/internal/auth"
	"github.com/nptdev02/class-reg/internal/class"
	"github.com/nptdev02/class-reg/internal/config"
	"github.com/nptdev02/class-reg/internal/registration"
	"github.com/nptdev02/class-reg/internal/student"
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

	// công khai
	auth.RegisterRoutes(api, cfg, db)
	class.RegisterPublicRoutes(api, db)

	// cần đăng nhập (mọi role)
	authed := api.Group("")
	authed.Use(auth.AuthMiddleware(cfg.JWTSecret))
	student.RegisterRoutes(authed, db)
	registration.RegisterRoutes(authed, db)

	// chỉ giáo vụ
	admin := api.Group("/admin")
	admin.Use(auth.AuthMiddleware(cfg.JWTSecret), auth.RequireRole("giao_vu"))
	class.RegisterAdminRoutes(admin, db)

	return r
}
```
> **Concept — middleware theo nhóm:** `group.Use(mw)` áp middleware cho MỌI route trong nhóm. `authed` yêu cầu token; `admin` yêu cầu token + role `giao_vu`. Route công khai không qua middleware.

**Verify end-to-end (chạy server rồi lần lượt):**
```bash
go build ./... && go run ./cmd/server

# 1) tạo phụ huynh + đăng nhập -> lấy $PARENT_TOKEN
# 2) tạo giáo vụ: đăng ký 1 tài khoản rồi nâng quyền trong DB:
psql "$DATABASE_URL" -c "UPDATE users SET role='giao_vu' WHERE email='gv@b.com';"
#    đăng nhập lại -> $GV_TOKEN (token mới có role giao_vu)

# 3) giáo vụ tạo lớp (capacity 2, có buổi học)
curl -s -X POST localhost:8080/api/admin/classes \
  -H "Authorization: Bearer $GV_TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"IELTS 6.5","capacity":2,"sessions":[{"dayOfWeek":2,"startTime":"18:00","endTime":"19:30"}]}'

# 4) phụ huynh thêm con
curl -s -X POST localhost:8080/api/students \
  -H "Authorization: Bearer $PARENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"fullName":"Bé An"}'

# 5) phụ huynh đăng ký con vào lớp 1
curl -s -X POST localhost:8080/api/registrations \
  -H "Authorization: Bearer $PARENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"studentId":1,"classId":1}'        # -> 201

# 6) xem còn chỗ
curl -s localhost:8080/api/classes/1       # seatsLeft giảm 1

# 7) giáo vụ xem ai đăng ký
curl -s localhost:8080/api/admin/classes/1/registrations -H "Authorization: Bearer $GV_TOKEN"

# 8) thử đăng ký lớp khác TRÙNG GIỜ (cùng thứ 3 18:00-19:30) -> 409 trùng lịch
# 9) đăng ký cho tới khi đầy -> 409 lớp đã đầy
```

**Commit:** `git commit -am "feat: dashboard + wiring router hoàn chỉnh"`

---

## Xong toàn bộ Backend — checklist tổng

- [ ] `go build ./...`, `go vet ./...` sạch; `gofmt -l .` trống.
- [ ] `go test ./...` xanh (JWT test + concurrency test).
- [ ] Luồng end-to-end Task 15 chạy đúng: tạo lớp → thêm con → đăng ký → còn chỗ giảm → trùng giờ 409 → hết chỗ 409 → dashboard thấy danh sách.
- [ ] Test 100 goroutine: đúng `capacity` thành công, không oversell (chạy `-count=5` vẫn ổn định).
- [ ] Hiểu: transaction, UPDATE nguyên tử chống race, dò trùng giờ bằng JOIN, middleware theo nhóm.

## Cấu trúc backend hoàn chỉnh
```
apps/api/internal/
├── config/   · db/   · router/
├── auth/         (model, repository, jwt, service, handler, middleware)
├── student/      (model, repository, service, handler)
├── class/        (model, repository, service, handler)
└── registration/ (model, repository, service, handler, register_integration_test.go)
```

## Sau backend → Frontend (buổi 3&4)
Angular: HttpClient service + JWT interceptor + route guard → Login, danh sách lớp, đăng ký (hiện lỗi 409), lịch con, dashboard. Dùng `packages/types` cho DTO khớp API. (Plan riêng khi tới đó.)

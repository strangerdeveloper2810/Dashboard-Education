# Trang đăng ký lớp học — Thiết kế

> Dự án học Go/backend, dựng từ `phong_van_hai_trinh_vi.pdf` (EvolIT Labs).
> Ngày: 2026-07-06 · Deadline: ~3 ngày (4 buổi).

## 1. Bối cảnh & vấn đề

Trung tâm tiếng Anh, mỗi kỳ mở mấy chục lớp. Cần trang cho **phụ huynh tự đăng ký cho con**, và **giáo vụ** nhìn vào nắm tình hình lớp. Ba nỗi đau phải chặn:

1. **Lớp nhận quá tải** → giới hạn sĩ số (capacity), không cho vượt.
2. **Đăng ký xong tới ngày mới biết đầy** → trạng thái còn/hết chỗ phải chính xác, real-time.
3. **Một học viên ôm 2-3 lớp trùng giờ** → dò trùng lịch theo từng học viên.

Lưu ý kỹ thuật quan trọng: *"mùa đăng ký mở ra là phụ huynh tranh nhau, lớp hot kín trong vài phút"* → bài toán **concurrency / race condition** — trọng tâm học tập.

Tính sau (ngoài phạm vi MVP): thu học phí online, biên lai, điểm danh, báo cáo doanh thu, phân quyền giáo viên/giáo vụ chi tiết.

## 2. Mục tiêu học tập (quyết định của người làm)

- Ưu tiên **hiểu sâu Go backend** (thiên stdlib) + **chinh phục bài concurrency**.
- **Người học tự viết code Go** — Claude đóng vai mentor (giải thích, gợi ý, review), không viết hộ logic.

## 3. Tech stack

| Lớp | Chọn | Lý do |
|-----|------|-------|
| Web framework | **Gin** | Framework Go phổ biến; học được; dọn phần lặt vặt |
| DB access | **database/sql + pgx (raw SQL, KHÔNG ORM)** | Thấy rõ transaction, lock, pool |
| Auth | **JWT (golang-jwt) + bcrypt** | Học đầy đủ auth + middleware phân quyền |
| Database | **PostgreSQL (Docker)** | Dạy đúng bài chống oversell: transaction, FOR UPDATE, constraint |
| Frontend | **Angular 20 + pnpm** | Người học muốn thử Angular (đang từ React) |
| Monorepo | **pnpm workspace + Turborepo** | apps/api + apps/web + packages/types |
| Redis | **Stretch goal** | Đếm ghế bằng DECR, so sánh với Postgres (nếu còn thời gian) |
| Kafka | **Hoãn** | Thuộc nhóm tính năng "tính sau" |

## 4. Mô hình dữ liệu

5 bảng (chi tiết trong `apps/api/migrations/0001_init.sql`):

- `users` — id, email, password_hash, full_name, role(`parent`/`giao_vu`).
- `students` — con của phụ huynh (parent_id). Trùng giờ xét theo học viên.
- `classes` — capacity + **enrolled** (bộ đếm ghế, denormalized), status.
- `class_sessions` — day_of_week + start_time + end_time (để dò trùng giờ).
- `registrations` — student_id + class_id + status. Partial `UNIQUE(student_id, class_id) WHERE status='active'`.

Chốt chặn ở tầng DB: `CHECK (enrolled <= capacity)` + partial unique index chống đăng ký trùng lớp.

## 5. Chống race condition (trái tim của bài)

**Bug (naive):** đọc count → so với capacity → INSERT. Hai request cùng lúc cùng đọc "còn 1 chỗ" → cả hai INSERT → oversell (TOCTOU).

**Cách làm chính — atomic conditional UPDATE trong transaction:**

```sql
BEGIN;
-- Guard nằm ngay trong WHERE: chỉ tăng nếu còn chỗ. Câu này tự khóa dòng.
UPDATE classes SET enrolled = enrolled + 1
 WHERE id = $classID AND enrolled < capacity;
-- Nếu 0 dòng bị ảnh hưởng → hết chỗ → ROLLBACK, trả 409.
-- (trong cùng transaction) dò trùng giờ với các lớp học viên đang học;
--   nếu chồng giờ → ROLLBACK, trả 409.
INSERT INTO registrations (student_id, class_id) VALUES ($sid, $cid);
COMMIT;
```

**Cần hiểu thêm:** `SELECT ... FOR UPDATE` (pessimistic lock) — trong suốt hơn để học. Sẽ viết **test bắn 100 goroutine** để thấy oversell ở bản naive rồi chứng minh bản đã fix là đúng.

Trùng giờ + còn chỗ: mọi kiểm tra và INSERT phải nằm **trong một transaction**.

## 6. API (prefix /api, nhóm bằng Gin)

**Auth (công khai):** `POST /auth/register`, `POST /auth/login`.
**Phụ huynh (JWT role=parent):** `POST|GET /students`, `GET /classes`, `GET /classes/:id`, `POST /registrations`, `GET /registrations`, `DELETE /registrations/:id`.
**Giáo vụ (JWT role=giao_vu):** `POST /admin/classes`, `GET /admin/classes` (dashboard), `GET /admin/classes/:id/registrations`.

Middleware tự viết: `AuthMiddleware` (verify JWT → gắn user vào context), `RequireRole("giao_vu")`.
Mã lỗi: `201` tạo mới, `409` hết chỗ / trùng giờ, `401/403` auth.

## 7. Frontend (Angular — 5 màn, gọn)

Login/Đăng ký · Danh sách lớp (badge còn chỗ) · Đăng ký (chọn con, hiện lỗi 409) · Lịch của con · Dashboard giáo vụ.
Đối xứng để học: HTTP interceptor ↔ Gin AuthMiddleware; route guard ↔ RequireRole.

## 8. Kế hoạch 4 buổi

- **Buổi 1 (BE):** monorepo + Postgres + migration; auth (bcrypt + JWT) + middleware; CRUD lớp.
- **Buổi 2 (BE — TRỌNG TÂM):** `POST /registrations` (naive → test 100 goroutine thấy oversell → fix atomic UPDATE); dò trùng giờ; hủy đăng ký; dashboard.
- **Buổi 3 (FE):** Angular HttpClient + JWT interceptor + route guard; Login + Danh sách lớp.
- **Buổi 4 (FE + tích hợp):** màn Đăng ký + Lịch con + Dashboard; nối Turbo chạy 2 app; demo end-to-end; README.
- *Buffer:* nếu đuối, FE rút bớt màn — backend + test concurrency là phần bất khả xâm phạm.

## 9. Cách chạy

```bash
pnpm install            # cài deps JS (turbo, angular)
pnpm db:up              # dựng Postgres bằng Docker
pnpm db:migrate         # tạo schema (cần DATABASE_URL trong môi trường)
cd apps/api && go mod tidy && go run ./cmd/server   # chạy API (:8080)
# GET http://localhost:8080/health  → {"status":"ok"}
```

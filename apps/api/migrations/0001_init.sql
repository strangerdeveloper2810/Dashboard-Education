-- 0001_init.sql — schema khởi tạo cho trang đăng ký lớp học.
-- Chạy:  psql "$DATABASE_URL" -f apps/api/migrations/0001_init.sql
-- Hoặc:  pnpm db:migrate   (đọc DATABASE_URL từ môi trường)

-- 1) Tài khoản: phụ huynh và giáo vụ (phân quyền qua cột role).
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    full_name     TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('parent', 'giao_vu')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2) Học viên (con của phụ huynh). Trùng giờ được xét theo TỪNG học viên.
CREATE TABLE IF NOT EXISTS students (
    id         BIGSERIAL PRIMARY KEY,
    parent_id  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    full_name  TEXT NOT NULL,
    dob        DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 3) Lớp học.
--    capacity = sĩ số tối đa.
--    enrolled = bộ đếm ghế đã dùng (denormalized) — chính nó cho phép chống
--    oversell bằng một câu UPDATE nguyên tử, và hiển thị "còn chỗ" tức thì.
CREATE TABLE IF NOT EXISTS classes (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT NOT NULL,
    level        TEXT,
    teacher_name TEXT,
    capacity     INT NOT NULL CHECK (capacity > 0),
    enrolled     INT NOT NULL DEFAULT 0 CHECK (enrolled >= 0),
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Chốt chặn cuối ở tầng DB: enrolled không bao giờ được vượt capacity.
    -- Dù code có bug, ràng buộc này vẫn khiến giao dịch oversell thất bại.
    CONSTRAINT enrolled_le_capacity CHECK (enrolled <= capacity)
);

-- 4) Các buổi học trong tuần của lớp — dùng để dò TRÙNG GIỜ.
CREATE TABLE IF NOT EXISTS class_sessions (
    id          BIGSERIAL PRIMARY KEY,
    class_id    BIGINT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    day_of_week INT NOT NULL CHECK (day_of_week BETWEEN 0 AND 6), -- 0 = Chủ nhật
    start_time  TIME NOT NULL,
    end_time    TIME NOT NULL,
    CONSTRAINT start_before_end CHECK (start_time < end_time)
);

-- 5) Đăng ký — bảng nối học viên ↔ lớp. Tâm điểm của race condition.
CREATE TABLE IF NOT EXISTS registrations (
    id         BIGSERIAL PRIMARY KEY,
    student_id BIGINT NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    class_id   BIGINT NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    status     TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Một học viên KHÔNG đăng ký trùng cùng một lớp hai lần (khi còn 'active').
-- Dùng partial unique index để bản ghi đã 'cancelled' không chặn đăng ký lại.
CREATE UNIQUE INDEX IF NOT EXISTS uniq_active_registration
    ON registrations (student_id, class_id)
    WHERE status = 'active';

-- Index tăng tốc các truy vấn hay dùng.
CREATE INDEX IF NOT EXISTS idx_reg_class ON registrations (class_id);
CREATE INDEX IF NOT EXISTS idx_reg_student ON registrations (student_id);
CREATE INDEX IF NOT EXISTS idx_sessions_class ON class_sessions (class_id);

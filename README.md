# Class Registration — Trang đăng ký lớp học

Dự án học **Go + backend** (từ frontend React chuyển sang), dựng từ requirement
`phong_van_hai_trinh_vi.pdf`. Monorepo: **Angular + Go/Gin + PostgreSQL**.

> Thiết kế đầy đủ: [`docs/plans/2026-07-06-class-registration-design.md`](docs/plans/2026-07-06-class-registration-design.md)

## Cấu trúc

```
.
├── apps/
│   ├── api/          # Backend Go (Gin + database/sql + pgx, KHÔNG ORM)
│   │   ├── cmd/server/          # entrypoint
│   │   ├── internal/
│   │   │   ├── config/          # đọc env
│   │   │   ├── db/              # kết nối Postgres
│   │   │   ├── router/          # dựng Gin + gắn route
│   │   │   ├── auth/            # (buổi 1) register/login + JWT middleware
│   │   │   ├── class/           # (buổi 1) lớp học + dashboard
│   │   │   └── registration/    # (buổi 2) đăng ký — concurrency
│   │   └── migrations/          # 0001_init.sql (5 bảng)
│   └── web/          # Frontend Angular 20 (buổi 3&4)
├── packages/
│   └── types/        # TS DTO dùng chung FE ↔ BE
├── docker-compose.yml   # PostgreSQL
├── turbo.json           # điều phối dev/build 2 app
└── pnpm-workspace.yaml
```

## Chạy

```bash
# 1) Cài deps JS (turbo, angular)
pnpm install

# 2) Dựng Postgres
pnpm db:up

# 3) Tạo schema (cần export DATABASE_URL, xem .env.example)
export DATABASE_URL=postgres://classreg:classreg@localhost:5432/classreg?sslmode=disable
pnpm db:migrate

# 4) Chạy backend (:8080)
cd apps/api && cp .env.example .env && go run ./cmd/server
# Kiểm tra: curl http://localhost:8080/health  → {"status":"ok"}

# 5) (buổi 3&4) Chạy frontend
pnpm dev:web
```

## Lộ trình 4 buổi

| Buổi | Nội dung |
|------|----------|
| 1 | BE: auth (bcrypt + JWT) + middleware; CRUD lớp |
| 2 | BE (trọng tâm): đăng ký chống oversell + dò trùng giờ; test concurrency |
| 3 | FE: Angular HttpClient + JWT interceptor + guard; Login + danh sách lớp |
| 4 | FE + tích hợp: đăng ký, lịch con, dashboard; demo end-to-end |

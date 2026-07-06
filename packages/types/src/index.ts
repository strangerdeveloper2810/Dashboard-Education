// Kiểu dữ liệu dùng chung giữa API (Go) và frontend (Angular).
// Giữ khớp với JSON mà backend trả về để FE gõ đúng, không đoán mò.
// Buổi 3&4: Angular import package này qua path alias @class-reg/types.

export type UserRole = 'parent' | 'giao_vu';

export interface User {
  id: number;
  email: string;
  fullName: string;
  role: UserRole;
}

export interface AuthResponse {
  token: string;
  user: User;
}

export interface Student {
  id: number;
  parentId: number;
  fullName: string;
  dob: string | null; // ISO date "2015-04-20"
}

export interface ClassSession {
  id: number;
  classId: number;
  dayOfWeek: number; // 0 = Chủ nhật ... 6 = Thứ Bảy
  startTime: string; // "18:00"
  endTime: string; // "19:30"
}

export type ClassStatus = 'open' | 'closed';

export interface ClassInfo {
  id: number;
  name: string;
  level: string | null;
  teacherName: string | null;
  capacity: number;
  enrolled: number;
  seatsLeft: number; // capacity - enrolled
  status: ClassStatus;
  sessions?: ClassSession[];
}

export type RegistrationStatus = 'active' | 'cancelled';

export interface Registration {
  id: number;
  studentId: number;
  classId: number;
  status: RegistrationStatus;
  createdAt: string;
}

// Backend trả lỗi theo hình dạng nhất quán này (409 hết chỗ / trùng giờ, ...).
export interface ApiError {
  error: string;
  code?: string;
}

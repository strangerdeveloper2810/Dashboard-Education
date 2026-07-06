// Environment MẶC ĐỊNH — dùng cho production build (ng build).
// Khi chạy dev (ng serve), Angular thay file này bằng environment.development.ts
// nhờ cấu hình "fileReplacements" trong angular.json.
export const environment = {
  production: true,
  // ĐỔI thành URL API thật khi deploy. Nếu FE và BE cùng domain (qua reverse
  // proxy) thì để '/api' là đủ.
  apiUrl: '/api',
};

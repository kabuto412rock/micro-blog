import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [vue()],
  base: "/",
  server: {
    host: "0.0.0.0",
    port: 5173,
    strictPort: true,
    // 預覽與 Go 的公開文章頁共用 prose.css
    fs: { allow: [".", "../internal/static/css"] },
    proxy: {
      "^/$": "http://127.0.0.1:8080",
      "/api": "http://127.0.0.1:8080",
      "/account": "http://127.0.0.1:8080",
      "/articles": "http://127.0.0.1:8080",
      "/login": "http://127.0.0.1:8080",
      "/logout": "http://127.0.0.1:8080",
      "/register": "http://127.0.0.1:8080",
      "/verify-email": "http://127.0.0.1:8080",
      "/forgot-password": "http://127.0.0.1:8080",
      "/reset-password": "http://127.0.0.1:8080",
      "/css": "http://127.0.0.1:8080",
      "/js": "http://127.0.0.1:8080",
      "/img": "http://127.0.0.1:8080",
    },
  },
});

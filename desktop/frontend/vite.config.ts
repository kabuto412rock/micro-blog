import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig({
  plugins: [vue()],
  // 編輯器取自網站的 frontend/，但一律使用這裡安裝的 Vue
  resolve: { dedupe: ["vue"] },
});

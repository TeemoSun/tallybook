import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// 构建产物由 go:embed 打入后端二进制；base 必须是相对路径。
export default defineConfig({
  base: './',
  plugins: [react()],
  build: {
    // 直接输出到后端 embed 目录（Makefile 负责 go build 前置此构建）
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    host: true,
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
})

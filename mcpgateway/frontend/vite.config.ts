import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  experimental: {
    // 管理画面の経路はテナントごとに違うので、ゲートウェイが配るときに {{base}} を置き換える。
    renderBuiltUrl: (filename, { hostType }) =>
      hostType === 'html' ? `{{base}}/${filename}` : { relative: true },
  },
})

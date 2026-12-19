import { createFileRoute, redirect } from '@tanstack/react-router'

// AI エージェントの使い方の入口は廃止した (REQ-FRONTEND-010)。保存済みのリンクは、
// 管理対象の入口である Agent の一覧へ転送する。
export const Route = createFileRoute('/admin/ai-agents')({
  beforeLoad: () => {
    throw redirect({ to: '/admin/agents', replace: true })
  },
})

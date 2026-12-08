import { createFileRoute, redirect } from '@tanstack/react-router'

export const Route = createFileRoute('/admin/agents_/$agentId/guardrail/edit')({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: '/admin/agents/$agentId/edit',
      params,
      hash: 'agent-guardrails',
      replace: true,
    })
  },
})

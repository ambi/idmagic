import { createFileRoute, notFound, redirect } from '@tanstack/react-router'
import { listAgentWorkloadBindings } from '../../../api/admin'
import { requirePortalAccount } from '../../-guards'

export const Route = createFileRoute(
  '/admin/workload-identity_/$trustBundleId/bindings/$bindingId/edit',
)({
  loader: async ({ location, params }) => {
    await requirePortalAccount('admin', location.pathname, location.searchStr)
    const bindings = await listAgentWorkloadBindings(params.trustBundleId)
    const binding = bindings.find((item) => item.id === params.bindingId)
    if (!binding) throw notFound()
    throw redirect({
      to: '/admin/agents/$agentId/credentials',
      params: { agentId: binding.agent_id },
      hash: 'workload-bindings',
      replace: true,
    })
  },
})

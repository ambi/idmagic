import { createFileRoute } from '@tanstack/react-router'
import { AccessReviewPlanEditor } from '../../../features/access-reviews/AccessReviewPlanEditor'
import { requirePortalAccount } from '../../-guards'
import { accessReviewCatalogs, accessReviewNames, accessReviewPlan } from '../../-access-reviews'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/access-reviews_/$planId/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [initial, catalogs] = await Promise.all([
      accessReviewPlan(params.planId),
      accessReviewCatalogs(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      initial,
      names: await accessReviewNames(initial),
      ...catalogs,
    }
  },
  component: () => (
    <PageMarker kind="admin-access-review-edit">
      <AccessReviewPlanEditor {...Route.useLoaderData()} />
    </PageMarker>
  ),
})

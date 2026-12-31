import { IconUsers } from '@tabler/icons-react'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminDashboardPage, DashboardMetricCard, SecurityTaskCard } from './AdminDashboardPage'
import { adminDashboardDictionary } from './AdminDashboardPage.i18n'

const baseProps = {
  actorUsername: 'taro',
  userCount: 10,
  activeUserCount: 8,
  disabledUserCount: 2,
  clientCount: 3,
  grantedConsentCount: 5,
}

describe('AdminDashboardPage', () => {
  it('renders in English by default', async () => {
    await renderWithRouter(<AdminDashboardPage {...baseProps} />)
    expect(
      screen.getByRole('heading', { name: adminDashboardDictionary.en.title }),
    ).toBeInTheDocument()
    expect(screen.getByText(adminDashboardDictionary.en.totalUsersLabel)).toBeInTheDocument()
  })

  it('renders in Japanese when explicitly selected', async () => {
    await renderWithRouter(<AdminDashboardPage {...baseProps} />, {
      locale: 'ja',
    })
    expect(
      screen.getByRole('heading', { name: adminDashboardDictionary.ja.title }),
    ).toBeInTheDocument()
    expect(screen.getByText(adminDashboardDictionary.ja.totalUsersLabel)).toBeInTheDocument()
  })

  for (const locale of ['en', 'ja'] as const) {
    it(`summarizes only the observed user, application, and consent counts in ${locale}`, async () => {
      const t = adminDashboardDictionary[locale]
      await renderWithRouter(<AdminDashboardPage {...baseProps} />, { locale })

      const summary = screen.getByRole('region', { name: t.summarySectionLabel })
      const userBreakdown = `${t.activeRateLabel.replace('{rate}', '80')} · ${t.disabledLabel.replace('{count}', '2')}`
      expect(Array.from(summary.children, (card) => card.textContent)).toEqual([
        `${t.totalUsersLabel}10${userBreakdown}`,
        `${t.registeredApplicationsLabel}3${t.clientDescription}`,
        `${t.grantedConsentsLabel}5${t.consentDescription}`,
      ])
    })
  }

  it('links the MFA recommendation to the sign-in policy', async () => {
    await renderWithRouter(<AdminDashboardPage {...baseProps} />)

    expect(screen.getByRole('link', { name: /Configure policy/ })).toHaveAttribute(
      'href',
      '/admin/sign-in-policy',
    )
  })
})

describe('dashboard presentation components', () => {
  it('renders metrics and navigation labels from props', () => {
    render(
      <ul>
        <DashboardMetricCard label="All Users" value={12} icon={IconUsers} tone="blue" />
        <SecurityTaskCard
          title="MFA"
          description="Enable MFA"
          href="/admin"
          actionLabel="Settings"
        />
      </ul>,
    )
    expect(screen.getByText('All Users')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Settings/ })).toHaveAttribute('href', '/admin')
  })
})

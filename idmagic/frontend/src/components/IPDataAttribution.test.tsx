import { describe, expect, it } from 'bun:test'
import { screen } from '@testing-library/react'
import { renderWithRouter } from '../test/renderWithRouter'
import { IPDataAttribution } from './IPDataAttribution'

describe('IPDataAttribution', () => {
  //spec:covers REQ-AUTHENTICATION-058: 提供元の名前を、提供元の URL へのリンクとして表示する。
  it('links each provider of the IP data', async () => {
    await renderWithRouter(
      <IPDataAttribution
        sources={[
          { name: 'DB-IP', url: 'https://db-ip.com' },
          { name: 'IPinfo', url: 'https://ipinfo.io' },
        ]}
      />,
    )
    expect(screen.getByRole('link', { name: 'DB-IP' })).toHaveAttribute('href', 'https://db-ip.com')
    expect(screen.getByRole('link', { name: 'IPinfo' })).toHaveAttribute(
      'href',
      'https://ipinfo.io',
    )
  })

  it('shows nothing when no IP data is configured', async () => {
    const { container } = await renderWithRouter(<IPDataAttribution sources={[]} />)
    expect(container).toHaveTextContent('')
  })
})

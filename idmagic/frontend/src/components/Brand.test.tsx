import { describe, it, expect } from 'bun:test'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { fireEvent, render, screen } from '@testing-library/react'
import { Brand } from './Brand'
import { productMarkPaths } from './ProductMark'

const frontendRoot = resolve(import.meta.dirname, '../..')

describe('Brand Component', () => {
  it('renders brand name and subtitle by default', () => {
    render(<Brand />)
    expect(screen.getByText('IdMagic')).toBeInTheDocument()
    expect(screen.getByText('Identity & Access')).toBeInTheDocument()
  })

  it('renders only brand name when compact is true', () => {
    render(<Brand compact={true} />)
    expect(screen.getByText('IdMagic')).toBeInTheDocument()
    expect(screen.queryByText('Identity & Access')).not.toBeInTheDocument()
  })

  it('applies inverse styling classes', () => {
    const { container } = render(<Brand inverse={true} />)
    // The outermost container has the flex layout
    const brandElement = container.firstChild as HTMLElement
    expect(brandElement).toHaveClass('text-white')
    expect(brandElement).not.toHaveClass('text-slate-950')
  })

  //spec:covers EX-TENANCY-004-01: login、同意、account portal が共有する Brand は realm 配下の同一 origin logo URL を画像へ反映する。
  it('renders a same-origin realm branding asset URL as the logo', () => {
    const { container } = render(
      <Brand logoURL="/realms/acme/tenant-branding-assets/logo/logo-key" />,
    )

    expect(container.querySelector('img')).toHaveAttribute(
      'src',
      '/realms/acme/tenant-branding-assets/logo/logo-key',
    )
  })

  it('shows the IdMagic product mark when no tenant logo is set', () => {
    const { container } = render(<Brand />)

    expect(container.querySelector('[data-slot="product-mark"]')).toBeInTheDocument()
    expect(container.querySelector('img')).not.toBeInTheDocument()
  })

  it('falls back to the product mark for an unsafe logo URL', () => {
    const { container } = render(
      <Brand logoURL="https://evil.example/tenant-branding-assets/logo/logo-key" />,
    )

    expect(container.querySelector('[data-slot="product-mark"]')).toBeInTheDocument()
    expect(container.querySelector('img')).not.toBeInTheDocument()
  })

  //spec:covers REQ-FRONTEND-005: ブランドロゴの読み込みに失敗した場合、デフォルトのアイコンとプロダクト名を表示する。
  it('falls back to the product mark and name when the tenant logo fails to load', () => {
    const { container } = render(
      <Brand productName="Acme" logoURL="/realms/acme/tenant-branding-assets/logo/logo-key" />,
    )

    fireEvent.error(container.querySelector('img') as HTMLImageElement)

    expect(container.querySelector('img')).not.toBeInTheDocument()
    expect(container.querySelector('[data-slot="product-mark"]')).toBeInTheDocument()
    expect(screen.getByText('Acme')).toBeInTheDocument()
  })

  it('gives each product mark its own gradient so two brands on one page do not collide', () => {
    const { container } = render(
      <>
        <Brand inverse />
        <Brand />
      </>,
    )

    const ids = [...container.querySelectorAll('[data-slot="product-mark"] linearGradient')].map(
      (gradient) => gradient.id,
    )
    expect(ids).toHaveLength(2)
    expect(new Set(ids).size).toBe(2)
  })

  it('declares the IdMagic product mark as the default favicon', () => {
    const html = readFileSync(resolve(frontendRoot, 'index.html'), 'utf8')
    const favicon = readFileSync(resolve(frontendRoot, 'public/idmagic-mark.svg'), 'utf8')

    expect(html).toContain('<link rel="icon" type="image/svg+xml" href="/idmagic-mark.svg" />')
    for (const d of Object.values(productMarkPaths)) {
      expect(favicon).toContain(`d="${d}"`)
    }
  })
})

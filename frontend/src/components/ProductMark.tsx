import { useId } from 'react'

// IdMagic の製品のマーク。指紋の渦を二本の開いた弧に描き直し、中心に光を置く。
// 外側の弧はホログラムの色で、内側の弧と光は文字色 (currentColor) に従う。
// public/idmagic-mark.svg (ファビコン) は同じ図形を使う。Brand.test.tsx が一致を検査する。
export const productMarkPaths = {
  innerArc: 'M7.77 13.54A4.5 4.5 0 1 1 14.25 15.9',
  outerArc: 'M9.09 19.99A8.5 8.5 0 1 1 19.99 14.91',
  spark: 'M12 9.7Q12.41 11.59 14.3 12Q12.41 12.41 12 14.3Q11.59 12.41 9.7 12Q11.59 11.59 12 9.7Z',
} as const

type ProductMarkProps = {
  size: number
}

export function ProductMark({ size }: ProductMarkProps) {
  // 同じ画面に Brand が二つ並ぶ (サインイン画面の側面の枠と本文) ため、グラデーションの ID を分ける。
  const gradientID = `product-mark-${useId()}`
  return (
    <svg
      data-slot="product-mark"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      strokeWidth={1.7}
      strokeLinecap="round"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={gradientID} x1="0" y1="1" x2="1" y2="0">
          <stop offset="0" stopColor="#22d3ee" />
          <stop offset="0.5" stopColor="#818cf8" />
          <stop offset="1" stopColor="#f472b6" />
        </linearGradient>
      </defs>
      <path d={productMarkPaths.innerArc} stroke="currentColor" />
      <path d={productMarkPaths.outerArc} stroke={`url(#${gradientID})`} />
      <path d={productMarkPaths.spark} fill="currentColor" />
    </svg>
  )
}

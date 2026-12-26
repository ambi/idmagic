import { useEffect, useRef } from 'react'

/** ErrorArea は、操作が失敗した理由を示す場所である。失敗したら、見える位置まで動かす。 */
export function ErrorArea({ message }: { message: string | undefined }) {
  const area = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (message) area.current?.scrollIntoView({ block: 'nearest' })
  }, [message])
  return (
    <div role="alert" ref={area} className="empty:hidden">
      {message && (
        <p className="rounded-lg border border-destructive-border bg-destructive-soft px-4 py-3 wrap-anywhere text-destructive">
          {message}
        </p>
      )}
    </div>
  )
}

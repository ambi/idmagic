import { type ReactNode, useState } from 'react'
import { useConsole } from '../console'
import { cn } from '../lib/utils'
import { ButtonLink } from './link'
import { Card, Cell, Empty, Table } from './page'
import { Button } from './ui/button'

/** MasterDetail は、左の表で選んだ項目の要約と操作を右に示す。IdMagic の管理コンソールの一覧と同じ操作である。 */
export function MasterDetail<T>({
  columns,
  items,
  id,
  label,
  cells,
  pane,
  empty,
}: {
  columns: string[]
  items: T[]
  id: (item: T) => string
  label: (item: T) => string
  /** cells は、名前の後ろに並べる列である。 */
  cells: (item: T) => [string, ReactNode][]
  pane: (item: T) => ReactNode
  empty: string[]
}) {
  const [chosen, setChosen] = useState<string>()
  const selected = items.find((item) => id(item) === chosen) ?? items[0]
  if (selected === undefined)
    return (
      <Empty>
        {empty.map((text) => (
          <p key={text}>{text}</p>
        ))}
      </Empty>
    )
  return (
    <div className="grid items-start gap-4 min-[1100px]:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="overflow-hidden rounded-lg border border-border bg-card">
        <Table columns={columns}>
          {items.map((item) => (
            // 行のどこを押しても選べるが、キーボードと支援技術には名前のボタンが同じ操作を渡す。
            <tr
              key={id(item)}
              onClick={() => setChosen(id(item))}
              className={cn('cursor-pointer hover:bg-muted', item === selected && 'bg-accent')}
            >
              <Cell className="whitespace-nowrap">
                <button
                  type="button"
                  aria-pressed={item === selected}
                  className="cursor-pointer text-left font-semibold"
                >
                  {label(item)}
                </button>
              </Cell>
              {cells(item).map(([column, value]) => (
                <Cell key={column}>{value}</Cell>
              ))}
            </tr>
          ))}
        </Table>
      </div>
      <Card>{pane(selected)}</Card>
    </div>
  )
}

export function PaneActions({ path, onDelete }: { path: string; onDelete: () => void }) {
  const { t } = useConsole()
  return (
    <div className="mt-1 flex gap-2 *:flex-1">
      <ButtonLink to={path} variant="default">
        {t('Details', '詳細')}
      </ButtonLink>
      <ButtonLink to={`${path}/edit`}>{t('Edit', '編集')}</ButtonLink>
      <Button variant="destructive" onClick={onDelete}>
        {t('Delete', '削除')}
      </Button>
    </div>
  )
}

import { Dialog } from '@base-ui/react/dialog'
import { type ReactNode, useState } from 'react'
import { useConsole, useOperation } from '../console'
import { ErrorArea } from './alert'
import { Button } from './ui/button'

export type Deletion = {
  target: string
  description: string
  /** action は削除する。done は、確認を閉じた後に画面を最新にする。 */
  action: () => Promise<void>
  done: () => Promise<void>
}

/** useDeletion は、削除の前に確認を求める。返す dialog を画面に置き、ask で確認を始める。 */
export function useDeletion(): { ask: (deletion: Deletion) => void; dialog: ReactNode } {
  const [deletion, setDeletion] = useState<Deletion>()
  return {
    ask: setDeletion,
    dialog: deletion && <DeletionDialog deletion={deletion} close={() => setDeletion(undefined)} />,
  }
}

function DeletionDialog({ deletion, close }: { deletion: Deletion; close: () => void }) {
  const { t, notify } = useConsole()
  const { busy, run } = useOperation()
  const [failure, setFailure] = useState<string>()
  const { target, description, action, done } = deletion
  const confirm = () =>
    run(async () => {
      await action()
      close()
      await done()
      notify(t(`Deleted ${target}.`, `${target} を削除しました。`))
    }, setFailure)
  return (
    <Dialog.Root open disablePointerDismissal onOpenChange={(open) => !open && !busy && close()}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-slate-950/35" />
        <Dialog.Popup className="fixed inset-0 z-50 m-auto flex h-fit w-[calc(100%-2rem)] max-w-lg flex-col gap-4 rounded-lg border border-border bg-card p-6 shadow-2xl outline-none">
          <Dialog.Title className="text-base font-semibold">{t('Delete', '削除')}</Dialog.Title>
          <p className="font-mono text-[0.8125rem] wrap-anywhere">{target}</p>
          <Dialog.Description className="text-[0.8125rem] text-muted-foreground">
            {description}
          </Dialog.Description>
          <ErrorArea message={failure} />
          <div className="flex justify-end gap-2">
            <Button onClick={close}>{t('Cancel', 'キャンセル')}</Button>
            <Button variant="destructive" onClick={confirm}>
              {t('Delete', '削除')}
            </Button>
          </div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

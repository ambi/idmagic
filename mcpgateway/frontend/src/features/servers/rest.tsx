import { useEffect, useEffectEvent, useRef, useState } from 'react'
import { ErrorArea } from '../../components/alert'
import { Check, Details, Field, Item } from '../../components/form'
import { Mono } from '../../components/page'
import { Button } from '../../components/ui/button'
import { Input, Textarea } from '../../components/ui/input'
import { useConsole } from '../../console'
import { errorMessage } from '../../lib/errors'
import { type OpenAPIContent, type Operation, readOpenAPI } from './openapi'

/** RestOperations は OpenAPI の文書を読み、ツールにする操作を選ばせる。onRead は、読んだ文書の内容を受け取る。 */
export function RestOperations({
  openapi,
  operations,
  onOpenAPIChange,
  onOperationsChange,
  onRead,
}: {
  openapi: string
  operations: Operation[]
  onOpenAPIChange: (openapi: string) => void
  onOperationsChange: (operations: Operation[]) => void
  onRead: (found: OpenAPIContent) => void
}) {
  const { t } = useConsole()
  const [failure, setFailure] = useState<string>()
  // 入力の途中では読まず、欄を離れたときに、変わっていれば読む。
  const lastRead = useRef('')
  const read = (text: string) => {
    if (text === lastRead.current) return
    lastRead.current = text
    setFailure(undefined)
    if (!text.trim()) return
    try {
      onRead(readOpenAPI(text, t))
    } catch (error) {
      setFailure(errorMessage(error, t))
    }
  }
  // 保存済みの文書からは、まだ公開していない操作も並べる。
  const readSaved = useEffectEvent(() => read(openapi))
  useEffect(() => readSaved(), [])

  const readFile = async (file: File | undefined) => {
    if (!file) return
    const text = await file.text()
    onOpenAPIChange(text)
    read(text)
  }
  const change = (index: number, next: Partial<Operation>) =>
    onOperationsChange(
      operations.map((operation, at) => (at === index ? { ...operation, ...next } : operation)),
    )
  const selectAll = (selected: boolean) =>
    onOperationsChange(operations.map((operation) => ({ ...operation, selected })))

  return (
    <div className="flex flex-col gap-4">
      <Field label={t('OpenAPI file (JSON)', 'OpenAPI のファイル（JSON）')}>
        {(control) => (
          <Input
            {...control}
            type="file"
            accept=".json,application/json"
            onChange={(event) => void readFile(event.target.files?.[0])}
          />
        )}
      </Field>
      <Details
        open={openapi !== ''}
        summary={t('Paste or edit the document', '文書を貼り付けるか編集する')}
      >
        <Field label={t('OpenAPI document (JSON)', 'OpenAPI の文書（JSON）')}>
          {(control) => (
            <Textarea
              {...control}
              spellCheck={false}
              value={openapi}
              onChange={(event) => onOpenAPIChange(event.target.value)}
              onBlur={() => read(openapi)}
            />
          )}
        </Field>
      </Details>
      <ErrorArea message={failure} />
      {operations.length > 1 && (
        <div className="flex gap-2">
          <Button size="sm" onClick={() => selectAll(true)}>
            {t('Select all', 'すべて選ぶ')}
          </Button>
          <Button size="sm" onClick={() => selectAll(false)}>
            {t('Clear', 'すべて外す')}
          </Button>
        </div>
      )}
      {operations.map((operation, index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: 並びは文書だけが決め、operationId は重複し得る
        <Item key={index}>
          <Check
            checked={operation.selected}
            onChange={(selected) => change(index, { selected })}
            label={
              <>
                <Mono>{operation.operation_id}</Mono>
                {operation.endpoint && (
                  <span className="block font-mono text-[0.8125rem] text-muted-foreground">
                    {operation.endpoint}
                  </span>
                )}
              </>
            }
          />
          {operation.selected && (
            <div className="grid grid-cols-[repeat(auto-fit,minmax(12rem,1fr))] gap-x-4 gap-y-3">
              <Field label={t('Tool name', 'ツール名')}>
                {(control) => (
                  <Input
                    {...control}
                    required
                    value={operation.name}
                    onChange={(event) => change(index, { name: event.target.value })}
                  />
                )}
              </Field>
              <Field label={t('Description for agents', 'エージェントへの説明')}>
                {(control) => (
                  <Input
                    {...control}
                    required
                    value={operation.description}
                    onChange={(event) => change(index, { description: event.target.value })}
                  />
                )}
              </Field>
            </div>
          )}
        </Item>
      ))}
    </div>
  )
}

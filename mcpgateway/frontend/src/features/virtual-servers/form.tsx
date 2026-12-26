import { useState } from 'react'
import type { Aggregation } from '../../api'
import { ErrorArea } from '../../components/alert'
import { Check, Choices, Field, Form, FormSection, Item, NameField } from '../../components/form'
import { Mono, Muted, NotFound, Page } from '../../components/page'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { useConsole, useOperation } from '../../console'
import { fetchTools } from '../../lib/tools'
import { cannotCombine, type MemberDraft, toMemberDraft, toMembers } from './draft'
import { virtualServersCrumb } from './screens'

/** VirtualServerForm は仮想 MCP サーバーを登録する。path を渡すと、その仮想 MCP サーバーを編集する。 */
export function VirtualServerForm({ path }: { path?: string }) {
  const { api, t, session, settings, version, navigate, notify } = useConsole()
  const current = settings.aggregations.find((aggregation) => aggregation.path === path)
  const [name, setName] = useState(current?.path ?? '')
  const [audience, setAudience] = useState(current?.audience ?? '')
  const [members, setMembers] = useState(() =>
    settings.upstreams.map((server) => toMemberDraft(server, current)),
  )
  if (path !== undefined && !current) return <NotFound section={virtualServersCrumb(t)} />

  const save = async () => {
    const next: Aggregation = {
      path: name.trim(),
      members: toMembers(members, t),
      ...(audience.trim() && { audience: audience.trim() }),
    }
    const aggregations = current
      ? settings.aggregations.map((other) => (other === current ? next : other))
      : [...settings.aggregations, next]
    await api.saveSettings({ version, settings: { ...settings, aggregations } })
    await navigate(`virtual-servers/${next.path}`)
    notify(
      current
        ? t('Saved.', '保存しました。')
        : t('Added the virtual MCP server.', '仮想 MCP サーバーを登録しました。'),
    )
  }
  return (
    <Page
      trail={[
        virtualServersCrumb(t),
        ...(current ? [[current.path, `virtual-servers/${current.path}`] as [string, string]] : []),
      ]}
      title={
        current
          ? t('Edit the virtual MCP server', '仮想 MCP サーバーの編集')
          : t('Add a virtual MCP server', '仮想 MCP サーバーの登録')
      }
    >
      <Form
        submit={save}
        submitLabel={current ? t('Save', '保存') : t('Add', '登録')}
        cancel={current ? `virtual-servers/${current.path}` : 'virtual-servers'}
      >
        <FormSection title={t('Basics', '基本')}>
          <NameField value={name} onChange={setName} />
          {session.features.audience && (
            <Field
              label={t('Audience', 'オーディエンス')}
              hint={t('When empty, it is the MCP server URL.', '空ならMCP サーバーの URL です。')}
            >
              {(control) => (
                <Input
                  {...control}
                  value={audience}
                  onChange={(event) => setAudience(event.target.value)}
                />
              )}
            </Field>
          )}
        </FormSection>
        <FormSection
          title={t('MCP servers', 'まとめる MCP サーバー')}
          description={t(
            'The tool policies of each MCP server also apply here.',
            'MCP サーバーごとに決めたツールのポリシーが、ここでも適用されます。',
          )}
        >
          {members.map((member) => (
            <MemberItem
              key={member.server.path}
              member={member}
              onChange={(next) =>
                setMembers((before) =>
                  before.map((other) =>
                    other.server === member.server ? { ...other, ...next } : other,
                  ),
                )
              }
            />
          ))}
        </FormSection>
      </Form>
    </Page>
  )
}

function MemberItem({
  member,
  onChange,
}: {
  member: MemberDraft
  onChange: (next: Partial<MemberDraft>) => void
}) {
  const console = useConsole()
  const { t } = console
  const { run } = useOperation()
  const [failure, setFailure] = useState<string>()
  const { server, included, range, known, chosen } = member
  // すでに載せている項目は、取り除けるように止めない。
  const [initiallyIncluded] = useState(included)
  const blocked = cannotCombine(server)
  const fetchKnown = () =>
    run(async () => {
      const { tools } = await fetchTools(console, server.upstream, server.connector_id)
      onChange({ known: [...new Set([...known, ...tools.map((tool) => tool.name)])] })
    }, setFailure)
  return (
    <Item>
      <Check
        checked={included}
        disabled={blocked && !initiallyIncluded}
        onChange={(next) => onChange({ included: next })}
        label={
          <>
            <strong className="block font-semibold">{server.path}</strong>
            <span className="block font-mono text-[0.8125rem] wrap-anywhere text-muted-foreground">
              {server.upstream}
            </span>
          </>
        }
      />
      {blocked && (
        <Muted>
          {t(
            'An MCP server that asks for approval or exchanges tokens cannot be included.',
            '承認を求める MCP サーバーと、トークンを交換する MCP サーバーは、まとめられません。',
          )}
        </Muted>
      )}
      {included && (
        <Choices
          legend={t('Tools', 'ツール')}
          value={range}
          onChange={(next) => onChange({ range: next })}
          options={[
            { value: 'all', label: t('All tools', 'すべてのツール') },
            { value: 'some', label: t('Selected tools', '選んだツールだけ') },
          ]}
        />
      )}
      {included && range === 'some' && (
        <>
          {!server.rest && (
            <div>
              <Button size="sm" onClick={fetchKnown}>
                {t('Get the tools', 'ツールを取得')}
              </Button>
            </div>
          )}
          <ErrorArea message={failure} />
          <div className="flex flex-wrap gap-x-5 gap-y-1.5">
            {known.map((tool) => (
              <Check
                key={tool}
                label={<Mono>{tool}</Mono>}
                checked={chosen.includes(tool)}
                onChange={(checked) =>
                  onChange({
                    chosen: checked ? [...chosen, tool] : chosen.filter((other) => other !== tool),
                  })
                }
              />
            ))}
          </div>
        </>
      )}
    </Item>
  )
}

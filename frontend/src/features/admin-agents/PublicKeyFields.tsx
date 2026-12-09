import type { ReactNode } from 'react'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { AgentKeyGenerator } from './AgentKeyGenerator'

// KeySource は公開鍵の渡し方である。どれも private_key_jwt のクライアントになり、違いは鍵の出どころだけである。
export type KeySource = 'paste' | 'generate' | 'jwks_uri'

type FieldBinding = { props: Record<string, unknown>; error: ReactNode }

// PublicKeyFields は公開鍵の渡し方の選択と、選んだ渡し方の入力である。検査は呼び出し元のフォームが持つ。
export function PublicKeyFields({
  idPrefix,
  source,
  onSourceChange,
  publicKey,
  onPublicKeyChange,
  jwksURI,
  onJwksURIChange,
  publicKeyField,
  jwksURIField,
  disabled,
}: {
  idPrefix: string
  source: KeySource
  onSourceChange: (source: KeySource) => void
  publicKey: string
  onPublicKeyChange: (value: string) => void
  jwksURI: string
  onJwksURIChange: (value: string) => void
  publicKeyField: FieldBinding
  jwksURIField: FieldBinding
  disabled: boolean
}) {
  const flow = useDictionary(agentCreateFlowDictionary)
  const keyArea = (label: string, readOnly: boolean) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`${idPrefix}-public-key`} required>
        {label}
      </Label>
      <textarea
        id={`${idPrefix}-public-key`}
        rows={5}
        value={publicKey}
        readOnly={readOnly}
        disabled={disabled}
        onChange={(event) => onPublicKeyChange(event.target.value)}
        className="rounded-md border border-slate-300 bg-white p-2 font-mono text-xs text-slate-900 focus:border-blue-500 focus:outline-none read-only:bg-slate-50"
        {...publicKeyField.props}
      />
      {publicKeyField.error}
    </div>
  )
  return (
    <div className="grid gap-3">
      <p className="text-sm text-slate-600">{flow.keyDescription}</p>
      <fieldset className="grid gap-2">
        <legend className="text-sm font-medium">{flow.keySourceLabel}</legend>
        <div className="flex flex-wrap gap-4 text-sm">
          {(
            [
              ['paste', flow.keySourcePaste],
              ['generate', flow.keySourceGenerate],
              ['jwks_uri', flow.keySourceJwksUri],
            ] as const
          ).map(([value, label]) => (
            <label key={value} className="flex items-center gap-2">
              <input
                type="radio"
                name={`${idPrefix}-key-source`}
                value={value}
                checked={source === value}
                disabled={disabled}
                onChange={() => onSourceChange(value)}
              />
              {label}
            </label>
          ))}
        </div>
      </fieldset>
      {source === 'paste' ? keyArea(flow.publicKeyLabel, false) : null}
      {source === 'generate' ? (
        <>
          <AgentKeyGenerator disabled={disabled} onUsePublicKey={onPublicKeyChange} />
          {publicKey ? keyArea(flow.generatedPublicKeyLabel, true) : null}
        </>
      ) : null}
      {source === 'jwks_uri' ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${idPrefix}-jwks-uri`} required>
            {flow.jwksUriLabel}
          </Label>
          <Input
            id={`${idPrefix}-jwks-uri`}
            type="url"
            value={jwksURI}
            disabled={disabled}
            onChange={(event) => onJwksURIChange(event.target.value)}
            {...jwksURIField.props}
          />
          {jwksURIField.error}
          <p className="text-xs text-slate-500">{flow.jwksUriHelp}</p>
        </div>
      ) : null}
    </div>
  )
}

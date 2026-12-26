import { useState } from 'react'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { defineDictionary, useDictionary } from '../../lib/i18n'

const dictionary = defineDictionary(
  {
    generate: '鍵の組を生成',
    download: '秘密鍵をダウンロード',
    use: '秘密鍵を保存したので、この鍵を使う',
    failed: '鍵の生成またはダウンロードに失敗しました。',
    unavailable: 'このブラウザーでは鍵を生成できません。公開鍵を入力してください。',
  },
  {
    generate: 'Generate a key pair',
    download: 'Download private key',
    use: 'I saved the private key. Use this key.',
    failed: 'Could not generate or download the key.',
    unavailable: 'Key generation is unavailable in this browser. Enter a public key.',
  },
)

export function AgentKeyGenerator({
  disabled,
  onUsePublicKey,
}: {
  disabled?: boolean
  onUsePublicKey: (publicKey: string) => void
}) {
  const t = useDictionary(dictionary)
  const [pair, setPair] = useState<CryptoKeyPair>()
  const [publicKey, setPublicKey] = useState('')
  const [downloadStarted, setDownloadStarted] = useState(false)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  if (!globalThis.crypto?.subtle) return <p className="text-sm text-slate-600">{t.unavailable}</p>

  async function generate() {
    setBusy(true)
    setFailed(false)
    setDownloadStarted(false)
    setPair(undefined)
    try {
      const keys = await crypto.subtle.generateKey(
        {
          name: 'RSA-PSS',
          modulusLength: 3072,
          publicExponent: new Uint8Array([1, 0, 1]),
          hash: 'SHA-384',
        },
        true,
        ['sign', 'verify'],
      )
      const { kty, n, e } = await crypto.subtle.exportKey('jwk', keys.publicKey)
      setPublicKey(JSON.stringify({ kty, n, e, alg: 'PS384', use: 'sig' }))
      setPair(keys)
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }

  async function download(key: CryptoKey) {
    setBusy(true)
    setFailed(false)
    try {
      const bytes = new Uint8Array(await crypto.subtle.exportKey('pkcs8', key))
      const base64 = btoa(String.fromCharCode(...bytes))
      const body = base64.match(/.{1,64}/g)?.join('\n')
      const pem = `-----BEGIN PRIVATE KEY-----\n${body}\n-----END PRIVATE KEY-----\n`
      const url = URL.createObjectURL(new Blob([pem], { type: 'application/x-pem-file' }))
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = 'idmagic-agent-private-key.pem'
      document.body.appendChild(anchor)
      try {
        anchor.click()
        setDownloadStarted(true)
      } finally {
        anchor.remove()
        setTimeout(() => URL.revokeObjectURL(url), 0)
      }
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" disabled={disabled || busy} onClick={generate}>
          {t.generate}
        </Button>
        {pair && (
          <>
            <Button
              type="button"
              variant="outline"
              disabled={disabled || busy}
              onClick={() => void download(pair.privateKey)}
            >
              {t.download}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={disabled || busy || !downloadStarted}
              onClick={() => {
                onUsePublicKey(publicKey)
                setPair(undefined)
              }}
            >
              {t.use}
            </Button>
          </>
        )}
      </div>
      {failed && <Alert variant="destructive">{t.failed}</Alert>}
    </div>
  )
}

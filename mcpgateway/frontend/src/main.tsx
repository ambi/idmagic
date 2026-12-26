import './styles.css'

import { CSPProvider } from '@base-ui/react/csp-provider'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app'
import { LocaleProvider } from './lib/i18n'

const root = document.getElementById('root')
if (!root) throw new Error('the root element is missing')

// 画面ごとに URL の深さが違うので、管理画面の経路は配る側が data-base に入れる。
createRoot(root).render(
  <StrictMode>
    {/* style-src 'self' は style 要素の挿入を拒むので、Base UI に挿入させない。 */}
    <CSPProvider disableStyleElements>
      <LocaleProvider>
        <App base={root.dataset.base ?? ''} />
      </LocaleProvider>
    </CSPProvider>
  </StrictMode>,
)

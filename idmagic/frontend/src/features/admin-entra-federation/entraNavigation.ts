import { tenantURL } from '../../api'

// Entra の連携は Microsoft Entra ID のアプリが所有するので、ドメインの画面はアプリの下に置く。
export const ENTRA_ID_REGISTER_PATH = '/admin/applications/entra-id/new'

export const ENTRA_REALM = 'urn:federation:MicrosoftOnline'

function applicationPath(applicationID: string): string {
  return `/admin/applications/${encodeURIComponent(applicationID)}`
}

export function microsoft365ApplicationURL(applicationID: string): string {
  return tenantURL(applicationPath(applicationID))
}

// microsoft365AssignmentsURL は、アプリの編集の画面の割り当ての節である。
export function microsoft365AssignmentsURL(applicationID: string): string {
  return tenantURL(`${applicationPath(applicationID)}/edit#assignments`)
}

export function entraDomainAddURL(applicationID: string): string {
  return tenantURL(`${applicationPath(applicationID)}/entra/new`)
}

export function entraDomainURL(applicationID: string, domain: string): string {
  return tenantURL(`${applicationPath(applicationID)}/entra/${encodeURIComponent(domain)}`)
}

export function entraDomainEditURL(applicationID: string, domain: string): string {
  return tenantURL(`${applicationPath(applicationID)}/entra/${encodeURIComponent(domain)}/edit`)
}

const noticeKey = (url: string) => `idmagic:entra-notice:${url}`

// 保存が確定した後だけ通知を預け、ドメインの詳細へページ全体で移る。詳細が一度だけ読む。
export function returnToEntraDomain(applicationID: string, domain: string, message: string) {
  leaveWithNotice(entraDomainURL(applicationID, domain), message)
}

export function takeEntraDomainNotice(applicationID: string, domain: string): string {
  return takeNotice(noticeKey(entraDomainURL(applicationID, domain)))
}

// 解除が確定した後だけ通知を預け、アプリの詳細へページ全体で移る。解除したドメインの詳細はもうないためである。
export function returnToMicrosoft365Application(applicationID: string, message: string) {
  leaveWithNotice(microsoft365ApplicationURL(applicationID), message)
}

export function takeMicrosoft365ApplicationNotice(applicationID: string): string {
  return takeNotice(noticeKey(microsoft365ApplicationURL(applicationID)))
}

function leaveWithNotice(url: string, message: string) {
  try {
    sessionStorage.setItem(noticeKey(url), message)
  } catch {
    // 通知を預けられなくても、変更は済んでいるので移る。
  }
  window.location.assign(url)
}

function takeNotice(key: string): string {
  try {
    const message = sessionStorage.getItem(key) ?? ''
    sessionStorage.removeItem(key)
    return message
  } catch {
    return ''
  }
}

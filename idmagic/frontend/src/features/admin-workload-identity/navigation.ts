import { workloadIdentityDetailURL } from '../../lib/workloadIdentityNavigation'

const noticeKey = (bundleID: string) =>
  `idmagic:workload-binding-notice:${workloadIdentityDetailURL(bundleID)}`

export function returnToBundle(bundleID: string, message: string) {
  sessionStorage.setItem(noticeKey(bundleID), message)
  window.location.assign(workloadIdentityDetailURL(bundleID))
}

export function takeBundleNotice(bundleID: string): string {
  const key = noticeKey(bundleID)
  const message = sessionStorage.getItem(key) ?? ''
  sessionStorage.removeItem(key)
  return message
}

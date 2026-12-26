import { currentUserScope } from '../../api/sessionScope'
import { isEmbeddedAndroidApp } from '../../utils/runtime'

export interface GoogleProposal {
  email: string
  ticket: string
}
export interface Approved {
  status: 'approved'
  access_token: string
  refresh_token: string
}
export function allowGooglePopup() {
  return !isEmbeddedAndroidApp() && !(window as any).Telegram?.WebApp?.initData && window.top === window
}

// Carry the proposal through Telegram sign-in only in this page. In particular,
// never expose the temporary linking ticket in navigation history or storage.
let pending: { proposal: GoogleProposal; owner: string } | undefined
export function proposeGoogleLink(proposal: GoogleProposal, owner: string) {
  if (owner !== 'anon' && currentUserScope() === owner) pending = { proposal, owner }
}
export function takeGoogleLink(owner: string) {
  const item = pending
  pending = undefined
  return item?.owner === owner && currentUserScope() === owner ? item.proposal : undefined
}

interface GoogleSDK {
  initialize(options: { client_id: string; nonce: string; callback: (data: { credential?: string }) => void }): void
  renderButton(target: HTMLElement, options: Record<string, string | number>): void
}

let loading: Promise<GoogleSDK> | undefined
export function loadGoogle(): Promise<GoogleSDK> {
  const sdk = (): GoogleSDK | undefined => (window as any).google?.accounts?.id
  const loaded = sdk()
  if (loaded) return Promise.resolve(loaded)
  if (loading) return loading
  loading = new Promise((resolve, reject) => {
    const script = document.createElement('script')
    const timeout = setTimeout(fail, 10000)
    function fail() {
      clearTimeout(timeout)
      script.remove()
      loading = undefined
      reject(new Error('Google unavailable'))
    }
    script.src = 'https://accounts.google.com/gsi/client'
    script.async = true
    script.referrerPolicy = 'strict-origin-when-cross-origin'
    script.onerror = fail
    script.onload = () => {
      clearTimeout(timeout)
      const id = sdk()
      if (id) resolve(id)
      else fail()
    }
    document.head.appendChild(script)
  })
  return loading
}

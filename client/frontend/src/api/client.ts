import type {
  Account,
  Amount,
  BalanceResult,
  Catalog,
  HistoryEntry,
  OrderLine,
  Profiles,
  Quote,
  Receipt,
} from './types'

export class ClientError extends Error {
  constructor(
    message: string,
    readonly uncertain = false,
  ) {
    super(message)
  }
}

const accessStorageKey = 'ckks-store.local-access'

export function captureAccessToken() {
  const fragment = new URLSearchParams(location.hash.slice(1))
  const token = fragment.get('access_token')
  if (token === null) return
  history.replaceState(history.state, '', location.pathname + location.search)
  if (/^[\w-]{43}$/.test(token)) sessionStorage.setItem(accessStorageKey, token)
}

function writesBalanceOrActivation(path: string, body: unknown) {
  return body !== undefined && /\/(activate|topup|transact)$/.test(path)
}

async function request(path: string, body?: unknown): Promise<Response> {
  const headers = new Headers({ 'X-CKKS-Local': '1' })
  const accessToken = sessionStorage.getItem(accessStorageKey)
  if (accessToken) headers.set('X-CKKS-Access', accessToken)
  const isFile = body instanceof Blob
  if (body !== undefined) {
    headers.set('Content-Type', isFile ? 'application/zip' : 'application/json')
  }
  let response: Response
  try {
    response = await fetch(`/local${path}`, {
      method: body === undefined ? 'GET' : 'POST',
      headers,
      body: body === undefined ? undefined : isFile ? body : JSON.stringify(body),
      cache: 'no-store',
    })
  } catch {
    if (writesBalanceOrActivation(path, body)) {
      throw new ClientError(
        'The local connection was lost. Check the account before retrying.',
        true,
      )
    }
    throw new ClientError('Could not reach the local client. Check that it is running.')
  }
  if (!response.ok) {
    const problem = await response.json().catch(() => null)
    throw new ClientError(
      problem?.error ?? 'The local client could not complete the request.',
      problem?.uncertain === true ||
        (problem === null && response.status >= 500 && writesBalanceOrActivation(path, body)),
    )
  }
  return response
}

async function json<T>(path: string, body?: unknown): Promise<T> {
  const response = await request(path, body)
  try {
    return (await response.json()) as T
  } catch {
    if (writesBalanceOrActivation(path, body)) {
      throw new ClientError('The response was incomplete. Check the account before retrying.', true)
    }
    throw new ClientError('The local client returned an unreadable response.')
  }
}

const accountPath = (id: string) => `/accounts/${encodeURIComponent(id)}`

export const api = {
  accounts: () => json<Account[]>('/accounts'),
  profiles: () => json<Profiles>('/profiles'),
  catalog: () => json<Catalog>('/catalog'),
  activate: (user_id: string, profile: string) =>
    json<BalanceResult>('/accounts/activate', { user_id, profile }),
  importAccount: (file: File) => json<Account>('/accounts/import', file),
  exportAccount: async (id: string) => (await request(`${accountPath(id)}/export`)).blob(),
  balance: (id: string) => json<BalanceResult>(`${accountPath(id)}/balance`),
  topup: (id: string, amount: number) =>
    json<{ balance: Amount }>(`${accountPath(id)}/topup`, { amount }),
  purchase: (id: string, line: OrderLine) => json<Receipt>(`${accountPath(id)}/transact`, line),
  history: (id: string) => json<HistoryEntry[]>(`${accountPath(id)}/transactions`),
  quote: (id: string, items: OrderLine[]) =>
    json<Quote>(`${accountPath(id)}/batch-quote`, { items }),
}

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { api, tokens, ApiError } from '@/lib/api'
import { applyAccountLocale } from '@/i18n'

export interface Actor {
  scope: 'client' | 'admin' | 'api'
  id: number
  client_id: number
  contact_id: number
  email: string
  name: string
  role_id: number
  permissions: string[]
}

export interface ClientAccount {
  id: number
  client_number: string
  first_name: string
  last_name: string
  company_name: string
  email: string
  credit: string
  currency: string
  status: string
  country: string
  is_company: boolean
}

interface LoginResult {
  access_token: string
  refresh_token: string
  expires_at: string
  token_type: string
  requires_2fa?: boolean
  challenge?: string
}

interface AuthContextValue {
  actor: Actor | null
  client: ClientAccount | null
  ready: boolean
  isAdmin: boolean
  isClient: boolean
  can: (permission: string) => boolean
  login: (scope: 'client' | 'admin', email: string, password: string, code?: string, challenge?: string) => Promise<LoginResult>
  logout: () => Promise<void>
  refreshProfile: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [actor, setActor] = useState<Actor | null>(null)
  const [client, setClient] = useState<ClientAccount | null>(null)
  const [ready, setReady] = useState(false)

  const loadProfile = useCallback(async () => {
    if (!tokens.access) {
      setActor(null)
      setClient(null)
      setReady(true)
      return
    }
    try {
      const { data } = await api.get<{ actor: Actor; client?: ClientAccount; language?: string }>('/me')
      setActor(data.actor)
      setClient(data.client ?? null)
      // The account's saved language wins over the browser guess; a change
      // here reloads the page, so it only happens when they actually differ.
      applyAccountLocale(data.language)
    } catch (error) {
      // An invalid or revoked token must not leave a half-signed-in UI.
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
        tokens.clear()
      }
      setActor(null)
      setClient(null)
    } finally {
      setReady(true)
    }
  }, [])

  useEffect(() => {
    void loadProfile()
  }, [loadProfile])

  const login = useCallback(
    async (
      scope: 'client' | 'admin',
      email: string,
      password: string,
      code?: string,
      challenge?: string,
    ): Promise<LoginResult> => {
      const path = scope === 'admin' ? '/auth/admin/login' : '/auth/login'
      const { data } = await api.post<LoginResult>(
        path,
        { email, password, code: code ?? '', challenge: challenge ?? '' },
        { anonymous: true },
      )
      // A two factor challenge is not yet a session.
      if (data.requires_2fa) return data

      tokens.set(data.access_token, data.refresh_token)
      await loadProfile()
      return data
    },
    [loadProfile],
  )

  const logout = useCallback(async () => {
    const refresh = tokens.refresh
    tokens.clear()
    setActor(null)
    setClient(null)
    if (refresh) {
      // Revoking server side is best effort; the local session is already gone.
      try {
        await api.post('/auth/logout', { refresh_token: refresh }, { anonymous: true })
      } catch {
        /* ignore */
      }
    }
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({
      actor,
      client,
      ready,
      isAdmin: actor?.scope === 'admin' || actor?.scope === 'api',
      isClient: actor?.scope === 'client',
      can: (permission) =>
        !!actor &&
        (actor.scope === 'admin' || actor.scope === 'api') &&
        (actor.permissions?.includes('*') || actor.permissions?.includes(permission)),
      login,
      logout,
      refreshProfile: loadProfile,
    }),
    [actor, client, ready, login, logout, loadProfile],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth must be used inside AuthProvider')
  return context
}

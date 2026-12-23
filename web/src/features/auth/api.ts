import axios from 'axios'

import { flushAuditEvents } from '@/features/audit/tracker'
import { api, type ApiEnvelope } from '@/lib/api'
import type {
  AuthUser,
  LoginInput,
  RegisterInput,
  StatusInfo,
} from './types'

export async function getSelf(): Promise<AuthUser | null> {
  try {
    const { data } = await api.get<ApiEnvelope<{ user: AuthUser }>>('/user/self')
    return data.data?.user ?? null
  } catch (error) {
    if (axios.isAxiosError(error) && error.response?.status === 401) {
      return null
    }
    throw error
  }
}

export async function loginRequest(
  input: LoginInput
): Promise<ApiEnvelope<{ user: AuthUser; expires_at: string }>> {
  // Deliver pending audit events under the current session before the login
  // switches the cookie to the new account.
  await flushAuditEvents()
  const { data } = await api.post<ApiEnvelope<{ user: AuthUser; expires_at: string }>>(
    '/user/login',
    input
  )
  return data
}

export async function registerRequest(
  input: RegisterInput
): Promise<ApiEnvelope<{ user: AuthUser }>> {
  const { data } = await api.post<ApiEnvelope<{ user: AuthUser }>>('/user/register', input)
  return data
}

export async function logoutRequest(): Promise<void> {
  // Deliver pending audit events before the session is revoked so they keep
  // the account attribution they happened under.
  await flushAuditEvents()
  await api.post('/user/auth/logout')
}

export async function sendVerificationCode(input: {
  channel: 'email' | 'sms'
  email?: string
  phone?: string
}): Promise<ApiEnvelope<{ sent: boolean }>> {
  const { data } = await api.post<ApiEnvelope<{ sent: boolean }>>('/verification/send', {
    channel: input.channel,
    email: input.email,
    phone: input.phone,
    purpose: 'register',
  })
  return data
}

export async function getStatus(): Promise<StatusInfo> {
  const { data } = await api.get<ApiEnvelope<StatusInfo>>('/status')
  if (!data.success || !data.data) {
    throw new Error(data.message || 'Failed to load server status')
  }
  return data.data
}

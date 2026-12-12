import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { sendVerificationCode } from '@/features/auth/api'
import {
  isValidMainlandMobile,
  VERIFICATION_COUNTDOWN_SECONDS,
  type VerificationChannel,
} from '@/features/auth/schemas'
import { apiErrorMessage } from '@/lib/api'

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

// One hook for both channels: the countdown, the toast copy and the failure
// handling are identical, and keeping them together is what stops the two
// forms drifting apart.
export function useVerificationCode() {
  const { t } = useTranslation()
  const [secondsLeft, setSecondsLeft] = useState(0)
  const [isSending, setIsSending] = useState(false)

  useEffect(() => {
    if (secondsLeft <= 0) return
    const timer = window.setTimeout(() => setSecondsLeft((value) => value - 1), 1000)
    return () => window.clearTimeout(timer)
  }, [secondsLeft])

  const sendCode = useCallback(
    async (channel: VerificationChannel, target: string): Promise<boolean> => {
      const value = target.trim()
      if (channel === 'email') {
        if (!value || !emailPattern.test(value)) {
          toast.error(t('Please enter a valid email address'))
          return false
        }
      } else if (!isValidMainlandMobile(value)) {
        toast.error(t('Please enter a valid mainland mobile phone number'))
        return false
      }

      setIsSending(true)
      try {
        const response = await sendVerificationCode({
          channel,
          email: channel === 'email' ? value : undefined,
          phone: channel === 'sms' ? value : undefined,
        })
        if (!response.success) {
          toast.error(t(response.message || 'Failed to send verification code'))
          return false
        }
        toast.success(t('Verification code sent'))
        setSecondsLeft(VERIFICATION_COUNTDOWN_SECONDS)
        return true
      } catch (error) {
        toast.error(apiErrorMessage(error) ?? t('Failed to send verification code'))
        return false
      } finally {
        setIsSending(false)
      }
    },
    [t]
  )

  return {
    isSending,
    secondsLeft,
    isActive: secondsLeft > 0,
    sendCode,
  }
}

import { zodResolver } from '@hookform/resolvers/zod'
import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { PasswordInput } from '@/components/password-input'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { registerRequest } from '@/features/auth/api'
import { OAuthButtons } from '@/features/auth/oauth-buttons'
import { registerSchema, type RegisterValues } from '@/features/auth/schemas'
import { useVerificationCode } from '@/features/auth/use-verification-code'
import { useStatus } from '@/hooks/use-status'
import { apiErrorMessage } from '@/lib/api'

interface SignUpFormProps {
  redirectTo?: string
}

export function SignUpForm({ redirectTo }: SignUpFormProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data: status } = useStatus()
  const emailEnabled = status?.email_verification_enabled ?? false
  const smsEnabled = status?.sms_verification_enabled ?? false
  const verificationEnabled = emailEnabled || smsEnabled
  const registerEnabled = status?.register_enabled ?? true
  const { isSending, isActive, secondsLeft, sendCode } = useVerificationCode()

  const form = useForm<RegisterValues>({
    resolver: zodResolver(registerSchema),
    defaultValues: {
      // Phone is the default channel: only fall back to email when SMS is off.
      channel: smsEnabled ? 'sms' : 'email',
      username: '',
      email: '',
      phone: '',
      verificationCode: '',
      password: '',
      confirmPassword: '',
    },
  })

  const channel = form.watch('channel')
  const identifier = channel === 'sms' ? form.watch('phone') : form.watch('email')

  // The status query resolves after the form is created, and react-hook-form
  // only reads defaultValues once. Without this, a page loaded with SMS on
  // would still start on the email tab (the fallback) and never move.
  const channelTouched = useRef(false)
  useEffect(() => {
    if (!status || channelTouched.current) return
    const preferred = smsEnabled ? 'sms' : 'email'
    if (form.getValues('channel') !== preferred) {
      form.setValue('channel', preferred, { shouldValidate: false })
    }
  }, [status, smsEnabled, form])

  const onSubmit = form.handleSubmit(async (values) => {
    const code = values.verificationCode?.trim() ?? ''
    if (verificationEnabled && !code) {
      form.setError('verificationCode', { message: 'Please enter the verification code' })
      return
    }

    try {
      const response = await registerRequest({
        username: values.username.trim(),
        channel: values.channel,
        email: values.channel === 'email' ? values.email?.trim() : undefined,
        phone: values.channel === 'sms' ? values.phone?.trim() : undefined,
        password: values.password,
        verification_code: code,
      })
      if (!response.success) {
        toast.error(t(response.message || 'Registration failed'))
        return
      }
      toast.success(t('Account created! Please sign in'))
      navigate({
        to: '/sign-in',
        search: { redirect: redirectTo },
        replace: true,
      })
    } catch (error) {
      const message = apiErrorMessage(error)
      toast.error(message ? t(message) : t('Registration failed'))
    }
  })

  if (!registerEnabled) {
    return (
      <div className='space-y-6 text-center'>
        <div className='space-y-1.5'>
          <h1 className='text-[28px] font-bold tracking-tight'>{t('Registration closed')}</h1>
          <p className='text-sm text-muted-foreground'>
            {t('New account registration is currently disabled.')}
          </p>
        </div>
        <Link
          to='/sign-in'
          className='inline-flex text-sm font-medium underline-offset-4 hover:underline'
        >
          {t('Back to sign in')}
        </Link>
      </div>
    )
  }

  return (
    <div className='space-y-6'>
      <div className='space-y-1.5'>
        <p className='auth-form-kicker'>{t('auth.signUpKicker')}</p>
        <h1 className='text-[28px] font-bold tracking-tight'>{t('Create an account')}</h1>
        <p className='text-sm text-muted-foreground'>
          {t('Join MedRouter to publish and discover models')}
        </p>
      </div>

      <form className='space-y-4' onSubmit={onSubmit} noValidate>
        {emailEnabled && smsEnabled ? (
          <div className='flex items-center gap-2' role='tablist' aria-label={t('Verification method')}>
            <span className='text-[13px] font-bold'>{t('Verification method')}</span>
            {(['email', 'sms'] as const).map((value) => (
              <Button
                key={value}
                type='button'
                role='tab'
                aria-selected={channel === value}
                variant={channel === value ? 'default' : 'outline'}
                className='h-8 px-3'
                onClick={() => {
                  channelTouched.current = true
                  form.setValue('channel', value, { shouldValidate: false })
                  form.clearErrors(['email', 'phone'])
                }}
              >
                {value === 'email' ? t('Email') : t('Mobile phone')}
              </Button>
            ))}
          </div>
        ) : null}

        <div className='space-y-2'>
          <Label htmlFor='username'>{t('Username')}</Label>
          <Input
            id='username'
            autoComplete='username'
            autoFocus
            placeholder={t('Choose a username')}
            aria-invalid={Boolean(form.formState.errors.username)}
            {...form.register('username')}
          />
          {form.formState.errors.username ? (
            <p className='text-sm text-destructive'>
              {t(form.formState.errors.username.message ?? '')}
            </p>
          ) : null}
        </div>

        {channel === 'sms' ? (
          <div className='space-y-2'>
            <Label htmlFor='phone'>{t('Mobile phone')}</Label>
            <Input
              id='phone'
              type='tel'
              inputMode='tel'
              autoComplete='tel'
              placeholder={t('Enter your mobile phone number')}
              aria-invalid={Boolean(form.formState.errors.phone)}
              {...form.register('phone')}
            />
            {form.formState.errors.phone ? (
              <p className='text-sm text-destructive'>
                {t(form.formState.errors.phone.message ?? '')}
              </p>
            ) : null}
          </div>
        ) : (
          <div className='space-y-2'>
            <Label htmlFor='email'>{t('Email')}</Label>
            <Input
              id='email'
              type='email'
              autoComplete='email'
              placeholder={t('Enter your email')}
              aria-invalid={Boolean(form.formState.errors.email)}
              {...form.register('email')}
            />
            {form.formState.errors.email ? (
              <p className='text-sm text-destructive'>
                {t(form.formState.errors.email.message ?? '')}
              </p>
            ) : null}
          </div>
        )}

        {verificationEnabled ? (
          <div className='space-y-2'>
            <Label htmlFor='verificationCode'>{t('Verification code')}</Label>
            <div className='flex gap-2'>
              <Input
                id='verificationCode'
                inputMode='numeric'
                autoComplete='one-time-code'
                maxLength={6}
                placeholder={t('6-digit code')}
                aria-invalid={Boolean(form.formState.errors.verificationCode)}
                {...form.register('verificationCode')}
              />
              <Button
                type='button'
                variant='outline'
                className='h-11 shrink-0 rounded-lg px-3'
                disabled={isSending || isActive}
                onClick={() => {
                  void sendCode(channel, identifier ?? '')
                }}
              >
                {isActive
                  ? t('Resend ({{seconds}}s)', { seconds: secondsLeft })
                  : isSending
                    ? t('Sending...')
                    : t('Send code')}
              </Button>
            </div>
            {form.formState.errors.verificationCode ? (
              <p className='text-sm text-destructive'>
                {t(form.formState.errors.verificationCode.message ?? '')}
              </p>
            ) : null}
            <p className='text-xs text-muted-foreground'>{t('auth.codeHint')}</p>
          </div>
        ) : null}

        <div className='space-y-2'>
          <Label htmlFor='password'>{t('Password')}</Label>
          <PasswordInput
            id='password'
            autoComplete='new-password'
            placeholder={t('Enter your password')}
            aria-invalid={Boolean(form.formState.errors.password)}
            {...form.register('password')}
          />
          {form.formState.errors.password ? (
            <p className='text-sm text-destructive'>
              {t(form.formState.errors.password.message ?? '')}
            </p>
          ) : (
            <p className='text-xs text-muted-foreground'>
              {t('8-20 characters with uppercase, lowercase and a digit.')}
            </p>
          )}
        </div>

        <div className='space-y-2'>
          <Label htmlFor='confirmPassword'>{t('Confirm password')}</Label>
          <PasswordInput
            id='confirmPassword'
            autoComplete='new-password'
            placeholder={t('Re-enter your password')}
            aria-invalid={Boolean(form.formState.errors.confirmPassword)}
            {...form.register('confirmPassword')}
          />
          {form.formState.errors.confirmPassword ? (
            <p className='text-sm text-destructive'>
              {t(form.formState.errors.confirmPassword.message ?? '')}
            </p>
          ) : null}
        </div>

        <Button className='h-11 w-full rounded-lg font-semibold' type='submit' disabled={form.formState.isSubmitting}>
          {form.formState.isSubmitting ? t('Creating account...') : t('Create account')}
        </Button>
      </form>

      {status?.oauth_providers?.length ? (
        <OAuthButtons providers={status.oauth_providers} redirectTo={redirectTo} />
      ) : null}

      <p className='flex h-10 items-center justify-center gap-1 rounded-lg bg-secondary text-sm font-medium text-primary'>
        {t('Already have an account?')}{' '}
        <Link
          to='/sign-in'
          search={{ redirect: redirectTo }}
          className='font-semibold text-primary hover:underline'
        >
          {t('Sign in')}
        </Link>
      </p>
    </div>
  )
}

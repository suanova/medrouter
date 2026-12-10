import { z } from 'zod'

export const loginSchema = z.object({
  username: z.string().min(1, 'Please enter your username or email'),
  password: z.string().min(1, 'Please enter your password'),
})

export type LoginValues = z.infer<typeof loginSchema>

export const VERIFICATION_COUNTDOWN_SECONDS = 60

export const VERIFICATION_CHANNELS = ['email', 'sms'] as const
export type VerificationChannel = (typeof VERIFICATION_CHANNELS)[number]

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

// Mirrors the server's NormalizePhone: strip separators, drop one leading
// international prefix, then hold mainland numbers to the mobile shape.
export function normalizePhoneForValidation(raw: string): string {
  let value = raw.replace(/[\s()-]/g, '')
  if (value.startsWith('+')) value = value.slice(1)
  else if (value.startsWith('00')) value = value.slice(2)
  if (value.length === 13 && value.startsWith('86')) value = value.slice(2)
  return value
}

export function isValidMainlandMobile(raw: string): boolean {
  return /^1[3-9]\d{9}$/.test(normalizePhoneForValidation(raw))
}

export const registerSchema = z
  .object({
    // Defaulted so an email-only payload validates exactly as it did before
    // SMS existed.
    channel: z.enum(VERIFICATION_CHANNELS).default('email'),
    username: z
      .string()
      .min(1, 'Please enter your username')
      .regex(
        /^[A-Za-z0-9][A-Za-z0-9_.-]{2,31}$/,
        'Username must be 3-32 characters and may contain letters, digits, dots, hyphens and underscores'
      ),
    email: z.string().optional(),
    phone: z.string().optional(),
    verificationCode: z.string().optional(),
    password: z
      .string()
      .min(1, 'Please enter your password')
      .min(8, 'Password must be between 8 and 20 characters')
      .max(20, 'Password must be at most 20 characters long')
      .regex(
        /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).*$/,
        'Password must contain at least one uppercase letter, one lowercase letter and one digit'
      ),
    confirmPassword: z.string().min(1, 'Please confirm your password'),
  })
  .superRefine((data, ctx) => {
    if (data.channel === 'sms') {
      const phone = (data.phone ?? '').trim()
      if (!phone) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['phone'],
          message: 'Please enter your mobile phone number',
        })
      } else if (!isValidMainlandMobile(phone)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['phone'],
          message: 'Please enter a valid mainland mobile phone number',
        })
      }
    } else {
      const email = (data.email ?? '').trim()
      if (!email) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['email'],
          message: 'Please enter your email',
        })
      } else if (!emailPattern.test(email)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['email'],
          message: 'Please enter a valid email address',
        })
      }
    }

    if (data.password !== data.confirmPassword) {
      ctx.addIssue({
        code: z.ZodIssueCode.custom,
        path: ['confirmPassword'],
        message: "Passwords don't match.",
      })
    }
  })

export type RegisterValues = z.infer<typeof registerSchema>

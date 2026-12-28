import { describe, expect, it } from 'vitest'

import { isCommercialLicense, isValidInquiryContact } from './labels'

describe('isCommercialLicense', () => {
  it('recognises commercial licence values', () => {
    expect(isCommercialLicense('商业化授权')).toBe(true)
    expect(isCommercialLicense('商业授权')).toBe(true)
    expect(isCommercialLicense('Commercial')).toBe(true)
    expect(isCommercialLicense('commercial license')).toBe(true)
  })

  it('rejects explicit non-commercial labels', () => {
    expect(isCommercialLicense('non-commercial')).toBe(false)
    expect(isCommercialLicense('Non-Commercial')).toBe(false)
    expect(isCommercialLicense('非商业授权')).toBe(false)
    expect(isCommercialLicense('非商业化授权')).toBe(false)
  })

  it('leaves open licences and empty values alone', () => {
    expect(isCommercialLicense('Apache-2.0')).toBe(false)
    expect(isCommercialLicense('MIT')).toBe(false)
    expect(isCommercialLicense('')).toBe(false)
    expect(isCommercialLicense(undefined)).toBe(false)
  })
})

describe('isValidInquiryContact', () => {
  it('accepts email addresses and phone numbers', () => {
    expect(isValidInquiryContact('alice@example.com')).toBe(true)
    expect(isValidInquiryContact('13800138000')).toBe(true)
    expect(isValidInquiryContact('+86 138 0013 8000')).toBe(true)
    expect(isValidInquiryContact('008613800138000')).toBe(true)
    expect(isValidInquiryContact('+86 10 6552 1234')).toBe(true)
    expect(isValidInquiryContact('010-65521234')).toBe(true)
    expect(isValidInquiryContact('+1 415 555 0100')).toBe(true)
  })

  it('rejects arbitrary text and malformed values', () => {
    expect(isValidInquiryContact('')).toBe(false)
    expect(isValidInquiryContact('   ')).toBe(false)
    expect(isValidInquiryContact('WeChat: alice')).toBe(false)
    expect(isValidInquiryContact('WeChat: alice13800138000')).toBe(false)
    expect(isValidInquiryContact('not-an-email-13800138000@')).toBe(false)
    expect(isValidInquiryContact('12345')).toBe(false)
    expect(isValidInquiryContact('alice@')).toBe(false)
  })
})

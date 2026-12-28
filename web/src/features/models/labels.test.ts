import { describe, expect, it } from 'vitest'

import { isCommercialLicense } from './labels'

describe('isCommercialLicense', () => {
  it('recognises commercial licence values', () => {
    expect(isCommercialLicense('商业化授权')).toBe(true)
    expect(isCommercialLicense('商业授权')).toBe(true)
    expect(isCommercialLicense('Commercial')).toBe(true)
    expect(isCommercialLicense('commercial license')).toBe(true)
  })

  it('leaves open licences and empty values alone', () => {
    expect(isCommercialLicense('Apache-2.0')).toBe(false)
    expect(isCommercialLicense('MIT')).toBe(false)
    expect(isCommercialLicense('')).toBe(false)
    expect(isCommercialLicense(undefined)).toBe(false)
  })
})

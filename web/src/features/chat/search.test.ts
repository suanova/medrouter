import { describe, expect, it } from 'vitest'

import { preferredTab } from './search'

describe('preferredTab', () => {
  it('keeps an explicit tab', () => {
    expect(preferredTab({ tab: 'chat', model: 'medcpt-u2-svc' }, ['medcpt-u2-svc'])).toBe('chat')
    expect(preferredTab({ tab: 'run', model: 'qwen2' }, [])).toBe('run')
  })

  it('sends native-task deployments to the run tab without a tab param', () => {
    // The Studio Open link used to land on the chat tab for these services,
    // which has no endpoint to talk to.
    expect(preferredTab({ model: 'medcpt-u2-svc', new: '1' }, ['medcpt-u2-svc'])).toBe('run')
  })

  it('keeps chat models on the chat tab', () => {
    expect(preferredTab({ model: 'qwen2-5-7b-svc', new: '1' }, ['medcpt-u2-svc'])).toBe('chat')
  })

  it('defaults to chat when no model is requested', () => {
    expect(preferredTab({}, ['medcpt-u2-svc'])).toBe('chat')
    expect(preferredTab({ new: '1' }, [])).toBe('chat')
  })
})
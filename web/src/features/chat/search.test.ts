import { describe, expect, it } from 'vitest'

import { needsRunTabRedirect, preferredTab } from './search'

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
describe('needsRunTabRedirect', () => {
  it('does not override an explicit chat tab on a native-task model link', () => {
    expect(
      needsRunTabRedirect(
        { tab: 'chat', model: 'biomedclip-u2-svc' },
        ['biomedclip-u2-svc']
      )
    ).toBe(false)
  })

  it('fills in the run tab when a native-task model link has no tab', () => {
    expect(
      needsRunTabRedirect({ model: 'biomedclip-u2-svc' }, ['biomedclip-u2-svc'])
    ).toBe(true)
  })

  it('leaves explicit tabs and chat models alone', () => {
    expect(
      needsRunTabRedirect(
        { tab: 'run', model: 'biomedclip-u2-svc' },
        ['biomedclip-u2-svc']
      )
    ).toBe(false)
    expect(
      needsRunTabRedirect({ model: 'qwen2-5-7b-svc' }, ['biomedclip-u2-svc'])
    ).toBe(false)
  })
})

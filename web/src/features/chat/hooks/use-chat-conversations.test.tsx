import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'

import { useChatConversations } from './use-chat-conversations'

describe('useChatConversations session ids', () => {
  beforeEach(() => {
    window.localStorage.clear()
  })

  it('pre-generates a session id for new science conversations', async () => {
    const { result } = renderHook(() =>
      useChatConversations(7, 'science', 'deepseek-v4.1-flash', 'science')
    )
    await waitFor(() => expect(result.current.conversations).toEqual([]))
    act(() => {
      result.current.createConversation({ preset: 'science', model: 'deepseek-v4.1-flash' })
    })
    expect(result.current.activeConversation?.sessionId).toMatch(/^api-/)
  })

  it('keeps chat conversations unchanged until a task creates the session', async () => {
    const { result } = renderHook(() =>
      useChatConversations(7, 'standard', 'deepseek-v4.1-flash', 'chat')
    )
    await waitFor(() => expect(result.current.conversations).toEqual([]))
    act(() => {
      result.current.createConversation({ preset: 'standard', model: 'deepseek-v4.1-flash' })
    })
    expect(result.current.activeConversation?.sessionId).toBe('')
  })
})

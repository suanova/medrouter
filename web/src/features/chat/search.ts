import { z } from 'zod'

// Chat page modes. `model` deep-links to one runnable model (used by Studio);
// `new` is the nonce Studio's Open button uses to start a fresh conversation.
export const chatSearchSchema = z.object({
  tab: z.enum(['chat', 'run']).optional().catch(undefined),
  model: z.string().optional().catch(undefined),
  new: z.string().optional().catch(undefined),
})

export type ChatSearch = z.infer<typeof chatSearchSchema>

/**
 * Which tab a link should land on. An explicit `tab` always wins; otherwise a
 * model that only exposes a native task (NER, rerank, segmentation …) belongs
 * on the run tab, because the chat tab cannot address it. Without this, a
 * Studio link to such a service opened the chat tab and looked broken.
 */
export function preferredTab(
  search: ChatSearch,
  nativeModels: Iterable<string> = []
): 'chat' | 'run' {
  if (search.tab) {
    return search.tab
  }
  if (needsRunTabRedirect(search, nativeModels)) {
    return 'run'
  }
  return 'chat'
}

/**
 * Whether a URL with a native-task model but no explicit tab should be
 * rewritten to `tab=run`. An explicit tab always wins, so clicking the chat
 * tab on a `?tab=run&model=<native-task>` link is not redirected back.
 */
export function needsRunTabRedirect(
  search: ChatSearch,
  nativeModels: Iterable<string> = []
): boolean {
  if (search.tab || !search.model) {
    return false
  }
  for (const name of nativeModels) {
    if (name === search.model) {
      return true
    }
  }
  return false
}

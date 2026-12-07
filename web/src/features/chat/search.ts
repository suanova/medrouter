import { z } from 'zod'

// Chat page modes. `model` deep-links to one runnable model (used by Studio);
// `new` is the nonce Studio's Open button uses to start a fresh conversation.
export const chatSearchSchema = z.object({
  tab: z.enum(['chat', 'run']).optional().catch(undefined),
  model: z.string().optional().catch(undefined),
  new: z.string().optional().catch(undefined),
})

export type ChatSearch = z.infer<typeof chatSearchSchema>

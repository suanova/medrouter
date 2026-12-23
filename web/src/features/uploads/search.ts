import { z } from 'zod'

export const uploadSearchSchema = z.object({
  kind: z.enum(['model', 'dataset']).optional().catch(undefined),
  visibility: z.enum(['private', 'public']).optional().catch(undefined),
  name: z.string().optional().catch(undefined),
})

export type UploadSearch = z.infer<typeof uploadSearchSchema>

import { api, type ApiEnvelope } from '@/lib/api'

export type DirectUploadKind = 'model' | 'dataset'
export type DirectUploadVisibility = 'private' | 'public'

export const DIRECT_UPLOAD_INTERRUPTED = 'DIRECT_UPLOAD_INTERRUPTED'

export interface UploadReceipt {
  kind: string
  visibility: string
  name: string
  path: string
  size: number
  parts: number
  etag?: string
}

interface DirectInitResponse {
  mode: 'single' | 'multipart'
  session_id: number
  content_type: string
  size: number
  part_size?: number
  part_count?: number
  url?: string
  expires_at?: string
  uploaded_parts?: { part_number: number; size?: number }[]
}

interface DirectPartURL {
  part_number: number
  url: string
  expires_at: string
}

export interface DirectUploadInput {
  file: File
  path: string
  kind: DirectUploadKind
  visibility: DirectUploadVisibility
  name: string
  threads?: number
}

function interrupted(): Error {
  return new Error(DIRECT_UPLOAD_INTERRUPTED)
}

function isInterrupted(error: unknown): boolean {
  return error instanceof Error && error.message === DIRECT_UPLOAD_INTERRUPTED
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function putBlob(
  url: string,
  blob: Blob,
  headers: Record<string, string>,
  onProgress?: (loaded: number) => void
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.withCredentials = false
    for (const [key, value] of Object.entries(headers)) {
      xhr.setRequestHeader(key, value)
    }
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && onProgress) onProgress(event.loaded)
    }
    xhr.onerror = () => reject(interrupted())
    xhr.onabort = () => reject(interrupted())
    xhr.ontimeout = () => reject(interrupted())
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve()
        return
      }
      reject(interrupted())
    }
    xhr.send(blob)
  })
}

async function signPart(
  sessionId: number,
  partNumber: number
): Promise<string> {
  const response = await api.post<
    ApiEnvelope<{ parts: DirectPartURL[] }>
  >(`/uploads/direct/${sessionId}/parts`, {
    part_numbers: [partNumber],
  })
  if (!response.data.success || !response.data.data) {
    throw new Error(response.data.message || 'Could not prepare upload')
  }
  const part = response.data.data.parts.find(
    (entry) => entry.part_number === partNumber
  )
  if (!part?.url) {
    throw new Error('Could not prepare upload')
  }
  return part.url
}

async function retryPart(
  sessionId: number,
  partNumber: number,
  chunk: Blob,
  onLoaded: (loaded: number) => void
): Promise<void> {
  let lastError: unknown
  for (let attempt = 0; attempt < 4; attempt++) {
    try {
      const url = await signPart(sessionId, partNumber)
      onLoaded(0)
      await putBlob(url, chunk, {}, onLoaded)
      return
    } catch (error) {
      lastError = error
      if (!isInterrupted(error)) throw error
      if (attempt < 3) await delay(400 * 2 ** attempt)
    }
  }
  throw lastError ?? interrupted()
}

export async function uploadFileDirect(
  input: DirectUploadInput,
  onProgress: (percent: number) => void
): Promise<UploadReceipt> {
  const { file, path, kind, visibility, name } = input
  const fingerprint = `${path}:${file.size}:${file.lastModified}:${file.name}`.slice(
    0,
    200
  )
  const initResponse = await api.post<ApiEnvelope<DirectInitResponse>>(
    '/uploads/direct/init',
    {
      kind,
      visibility,
      name,
      path,
      size: file.size,
      content_type: file.type || 'application/octet-stream',
      fingerprint,
    }
  )
  if (!initResponse.data.success || !initResponse.data.data) {
    throw new Error(initResponse.data.message || 'Could not start upload')
  }
  const init = initResponse.data.data

  if (init.mode === 'single') {
    if (!init.url) throw new Error('Could not start upload')
    let lastError: unknown
    for (let attempt = 0; attempt < 3; attempt++) {
      try {
        await putBlob(
          init.url,
          file,
          { 'Content-Type': init.content_type },
          (loaded) => {
            if (file.size > 0) {
              onProgress(Math.min(99, Math.round((loaded / file.size) * 100)))
            }
          }
        )
        lastError = undefined
        break
      } catch (error) {
        lastError = error
        if (!isInterrupted(error)) throw error
        if (attempt < 2) await delay(500 * 2 ** attempt)
      }
    }
    if (lastError) throw lastError
  } else {
    const partSize = init.part_size ?? 0
    const partCount = init.part_count ?? 0
    if (partSize <= 0 || partCount <= 0) {
      throw new Error('Could not start upload')
    }
    const uploaded = new Map<number, number>()
    for (const part of init.uploaded_parts ?? []) {
      if (part.part_number < 1 || part.part_number > partCount) continue
      const start = (part.part_number - 1) * partSize
      const naturalSize = Math.min(partSize, file.size - start)
      uploaded.set(part.part_number, part.size ?? naturalSize)
    }
    const loaded = new Map<number, number>()
    const report = () => {
      let total = 0
      for (const value of uploaded.values()) total += value
      for (const [partNumber, value] of loaded.entries()) {
        if (!uploaded.has(partNumber)) total += value
      }
      if (file.size > 0) {
        onProgress(Math.min(99, Math.floor((total / file.size) * 100)))
      }
    }
    report()
    const remaining: number[] = []
    for (let partNumber = 1; partNumber <= partCount; partNumber++) {
      if (!uploaded.has(partNumber)) remaining.push(partNumber)
    }
    const threads = Math.max(
      1,
      Math.min(16, Math.floor(input.threads ?? 8), remaining.length || 1)
    )
    let cursor = 0
    let stop = false
    const worker = async () => {
      while (!stop) {
        const index = cursor++
        if (index >= remaining.length) return
        const partNumber = remaining[index]
        const start = (partNumber - 1) * partSize
        const end = Math.min(file.size, start + partSize)
        const chunk = file.slice(start, end)
        try {
          await retryPart(init.session_id, partNumber, chunk, (value) => {
            loaded.set(partNumber, value)
            report()
          })
          uploaded.set(partNumber, chunk.size)
          loaded.delete(partNumber)
          report()
        } catch (error) {
          stop = true
          throw error
        }
      }
    }
    await Promise.all(Array.from({ length: threads }, () => worker()))
  }

  const complete = await api.post<ApiEnvelope<UploadReceipt>>(
    `/uploads/direct/${init.session_id}/complete`
  )
  if (!complete.data.success || !complete.data.data) {
    throw new Error(complete.data.message || 'Could not finish upload')
  }
  return complete.data.data
}

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  CheckCircle2,
  Download,
  FolderUp,
  Loader2,
  RotateCw,
  Trash2,
  Upload,
  XCircle,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api, apiErrorMessage, type ApiEnvelope } from '@/lib/api'
import { apiBase } from '@/lib/base-path'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

interface UploadStatus {
  enabled: boolean
  max_bytes: number
  multipart_size: number
  multipart_threads: number
  private_layout: string
  public_layout: string
  registration_enabled?: boolean
}

interface UploadReceipt {
  kind: string
  visibility: string
  name: string
  path: string
  size: number
  parts: number
  etag?: string
}

interface MineFile {
  id: number
  path: string
  size: number
  updated_at: string
}

interface MineGroup {
  kind: UploadKind
  visibility: Visibility
  name: string
  file_count: number
  total_size: number
  updated_at: string
  files: MineFile[]
}

export interface RegisterReceipt {
  kind: string
  catalog_name: string
  version: string
  cr_name: string
  destination: string
}

export type UploadKind = 'model' | 'dataset'
export type Visibility = 'private' | 'public'

interface UploadItem {
  id: string
  file: File
  path: string
  state: 'pending' | 'uploading' | 'done' | 'error'
  progress: number
  error?: string
}

interface RegisterFormState {
  display_name: string
  publisher: string
  license: string
  task: string
  tags: string
  description: string
  architecture: string
  quantization: string
  format: string
  size: string
  record_count: string
}

const emptyRegisterForm: RegisterFormState = {
  display_name: '',
  publisher: '',
  license: '',
  task: '',
  tags: '',
  description: '',
  architecture: '',
  quantization: '',
  format: 'Parquet',
  size: '',
  record_count: '',
}

function formatBytes(bytes: number): string {
  if (bytes <= 0) return '0 B'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${value.toFixed(value >= 10 || unit === 0 ? 0 : 1)} ${units[unit]}`
}

function fetchUploadStatus(): Promise<UploadStatus> {
  return api
    .get<ApiEnvelope<UploadStatus>>('/uploads/status')
    .then((response) => {
      if (!response.data.success || !response.data.data) {
        throw new Error(response.data.message || 'Uploads are unavailable')
      }
      return response.data.data
    })
}

async function fetchMineUploads(): Promise<MineGroup[]> {
  const response = await api.get<ApiEnvelope<{ groups: MineGroup[] }>>('/uploads/mine')
  if (!response.data.success || !response.data.data) {
    throw new Error(response.data.message || 'Upload history is unavailable')
  }
  return response.data.data.groups
}

function uploadOne(
  file: File,
  path: string,
  fields: { kind: UploadKind; visibility: Visibility; name: string },
  onProgress: (percent: number) => void
): Promise<UploadReceipt> {
  return new Promise((resolve, reject) => {
    const params = new URLSearchParams({
      kind: fields.kind,
      visibility: fields.visibility,
      name: fields.name,
      path,
    })
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `${apiBase}/uploads?${params.toString()}`)
    xhr.withCredentials = true
    xhr.setRequestHeader('Content-Type', file.type || 'application/octet-stream')
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) {
        onProgress(Math.round((event.loaded / event.total) * 100))
      }
    }
    xhr.onerror = () => reject(new Error('Network error while uploading'))
    xhr.onload = () => {
      let payload: ApiEnvelope<UploadReceipt> | null = null
      try {
        payload = JSON.parse(xhr.responseText) as ApiEnvelope<UploadReceipt>
      } catch {
        payload = null
      }
      if (xhr.status >= 200 && xhr.status < 300 && payload?.success && payload.data) {
        resolve(payload.data)
        return
      }
      reject(new Error(payload?.message || `Upload failed (${xhr.status})`))
    }
    xhr.send(file)
  })
}

export interface UploadCreatePanelProps {
  initialKind?: UploadKind
  initialVisibility?: Visibility
  initialName?: string
  showKindSelector?: boolean
  showMine?: boolean
  plain?: boolean
  onClose?: () => void
  onUploaded?: (info: {
    kind: UploadKind
    visibility: Visibility
    name: string
  }) => void
  onRegistered?: (receipt: RegisterReceipt) => void
}

export function UploadCreatePanel({
  initialKind,
  initialVisibility,
  initialName,
  showKindSelector = true,
  showMine = false,
  plain = false,
  onClose,
  onUploaded,
  onRegistered,
}: UploadCreatePanelProps) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language.startsWith('zh') ? 'zh-CN' : 'en-US'
  const user = useAuthStore((state) => state.user)
  const queryClient = useQueryClient()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const dirInputRef = useRef<HTMLInputElement>(null)
  const registerRef = useRef<HTMLDivElement>(null)

  const [kind, setKind] = useState<UploadKind>(initialKind ?? 'model')
  const [visibility, setVisibility] = useState<Visibility>(
    initialVisibility ?? 'private'
  )
  const [name, setName] = useState(initialName ?? '')
  const [items, setItems] = useState<UploadItem[]>([])
  const [uploading, setUploading] = useState(false)
  const [formError, setFormError] = useState('')
  const [privateUploaded, setPrivateUploaded] = useState(false)

  const [registerTarget, setRegisterTarget] = useState<{
    kind: UploadKind
    name: string
  } | null>(null)
  const [regForm, setRegForm] = useState<RegisterFormState>(emptyRegisterForm)
  const [regError, setRegError] = useState('')
  const [regSubmitting, setRegSubmitting] = useState(false)
  const [regReceipt, setRegReceipt] = useState<RegisterReceipt | null>(null)

  useEffect(() => {
    dirInputRef.current?.setAttribute('webkitdirectory', '')
    dirInputRef.current?.setAttribute('directory', '')
  }, [])

  useEffect(() => {
    if (initialKind) setKind(initialKind)
  }, [initialKind])
  useEffect(() => {
    if (initialVisibility) setVisibility(initialVisibility)
  }, [initialVisibility])
  useEffect(() => {
    if (initialName !== undefined) setName(initialName)
  }, [initialName])

  useEffect(() => {
    if (!registerTarget) return
    setRegForm({
      ...emptyRegisterForm,
      display_name: registerTarget.name,
      format: 'Parquet',
    })
    setRegError('')
    setRegReceipt(null)
  }, [registerTarget])

  const statusQuery = useQuery({
    queryKey: ['uploads', 'status'],
    queryFn: fetchUploadStatus,
    staleTime: 60_000,
    retry: 1,
  })
  const mineQuery = useQuery({
    queryKey: ['uploads', 'mine'],
    queryFn: fetchMineUploads,
    enabled: showMine && Boolean(user),
    staleTime: 0,
    retry: 1,
  })
  const status = statusQuery.data
  const enabled = status?.enabled === true
  const groups = mineQuery.data ?? []

  const refreshMine = () => {
    void queryClient.invalidateQueries({ queryKey: ['uploads', 'mine'] })
  }

  const addFiles = (list: FileList | null) => {
    if (!list || list.length === 0) return
    setFormError('')
    const incoming: UploadItem[] = Array.from(list).map((file, index) => {
      const relative =
        (file as File & { webkitRelativePath?: string }).webkitRelativePath ||
        file.name
      return {
        id: `${Date.now()}-${index}-${relative}`,
        file,
        path: relative.replace(/^\/+/, ''),
        state: 'pending',
        progress: 0,
      }
    })
    setItems((current) => {
      const seen = new Set(current.map((item) => item.path))
      return [...current, ...incoming.filter((item) => !seen.has(item.path))]
    })
  }

  const removeItem = (id: string) => {
    setItems((current) => current.filter((item) => item.id !== id))
  }

  const destinationPrefix = (() => {
    const trimmed = name.trim().replace(/^\/+|\/+$/g, '')
    if (!trimmed) return ''
    const dir = kind === 'model' ? 'models' : 'datasets'
    if (visibility === 'private') {
      return `${dir}/private/${user?.id ?? '<id>'}/${trimmed}`
    }
    return `${dir}/${trimmed}`
  })()

  const startUpload = async () => {
    setFormError('')
    setPrivateUploaded(false)
    const trimmedName = name.trim().replace(/^\/+|\/+$/g, '')
    if (!enabled) {
      setFormError(t('uploads.errors.disabled'))
      return
    }
    if (!trimmedName) {
      setFormError(t('uploads.errors.nameRequired'))
      return
    }
    if (items.length === 0) {
      setFormError(t('uploads.errors.filesRequired'))
      return
    }
    const pending = items.filter((item) => item.state !== 'done')
    if (pending.length === 0) return

    setUploading(true)
    let succeeded = 0
    for (const item of pending) {
      setItems((current) =>
        current.map((entry) =>
          entry.id === item.id
            ? { ...entry, state: 'uploading', progress: 0, error: undefined }
            : entry
        )
      )
      try {
        await uploadOne(
          item.file,
          item.path,
          { kind, visibility, name: trimmedName },
          (percent) => {
            setItems((current) =>
              current.map((entry) =>
                entry.id === item.id ? { ...entry, progress: percent } : entry
              )
            )
          }
        )
        succeeded++
        setItems((current) =>
          current.map((entry) =>
            entry.id === item.id ? { ...entry, state: 'done', progress: 100 } : entry
          )
        )
      } catch (error) {
        const message =
          error instanceof Error ? error.message : t('uploads.errors.failed')
        setItems((current) =>
          current.map((entry) =>
            entry.id === item.id
              ? { ...entry, state: 'error', error: message }
              : entry
          )
        )
      }
    }
    setUploading(false)
    if (succeeded > 0) {
      refreshMine()
      onUploaded?.({ kind, visibility, name: trimmedName })
      if (visibility === 'public') {
        setRegisterTarget({ kind, name: trimmedName })
      } else {
        setPrivateUploaded(true)
      }
    }
  }

  const retryFailed = () => {
    setItems((current) =>
      current.map((entry) =>
        entry.state === 'error'
          ? { ...entry, state: 'pending', progress: 0, error: undefined }
          : entry
      )
    )
  }

  const selectForRegister = (group: MineGroup) => {
    setRegisterTarget({ kind: group.kind, name: group.name })
    requestAnimationFrame(() => {
      registerRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    })
  }

  const submitRegister = async () => {
    if (!registerTarget) return
    setRegError('')
    const trimmedName = registerTarget.name.trim().replace(/^\/+|\/+$/g, '')
    const payload = {
      kind: registerTarget.kind,
      visibility: 'public',
      name: trimmedName,
      display_name: regForm.display_name.trim(),
      publisher: regForm.publisher.trim(),
      license: regForm.license.trim(),
      task: regForm.task.trim(),
      tags: regForm.tags.trim(),
      description: regForm.description.trim(),
      architecture: regForm.architecture.trim(),
      quantization: regForm.quantization.trim(),
      format: regForm.format.trim(),
      size: regForm.size.trim(),
      record_count: regForm.record_count.trim()
        ? Number(regForm.record_count.trim())
        : null,
    }
    if (registerTarget.kind === 'model') {
      if (!payload.architecture || !payload.quantization) {
        setRegError(t('uploads.register.errors.modelRequired'))
        return
      }
    } else if (!payload.format) {
      setRegError(t('uploads.register.errors.datasetRequired'))
      return
    }
    if (payload.record_count !== null && (!Number.isFinite(payload.record_count) || payload.record_count <= 0)) {
      setRegError(t('uploads.register.errors.recordCount'))
      return
    }
    setRegSubmitting(true)
    try {
      const response = await api.post<ApiEnvelope<RegisterReceipt>>(
        '/uploads/register',
        payload
      )
      if (!response.data.success || !response.data.data) {
        throw new Error(response.data.message || t('uploads.register.errors.failed'))
      }
      setRegReceipt(response.data.data)
      toast.success(t('uploads.register.success'))
      void queryClient.invalidateQueries({
        queryKey: [registerTarget.kind === 'model' ? 'models' : 'datasets', 'list'],
      })
      onRegistered?.(response.data.data)
    } catch (error) {
      setRegError(apiErrorMessage(error) || t('uploads.register.errors.failed'))
    } finally {
      setRegSubmitting(false)
    }
  }

  const downloadMineFile = async (file: MineFile) => {
    try {
      const response = await api.get<ApiEnvelope<{ url: string; filename: string }>>(
        `/uploads/items/${file.id}/download`
      )
      if (!response.data.success || !response.data.data?.url) {
        throw new Error(response.data.message || t('uploads.errors.failed'))
      }
      const anchor = document.createElement('a')
      anchor.href = response.data.data.url
      anchor.target = '_blank'
      anchor.rel = 'noopener'
      anchor.click()
    } catch (error) {
      toast.error(apiErrorMessage(error) || t('uploads.errors.failed'))
    }
  }

  const deleteMineFile = async (file: MineFile) => {
    if (!window.confirm(t('uploads.mine.confirmDelete'))) return
    try {
      await api.delete(`/uploads/items/${file.id}`)
      toast.success(t('uploads.mine.deleted'))
      refreshMine()
    } catch (error) {
      toast.error(apiErrorMessage(error) || t('uploads.errors.failed'))
    }
  }

  const failedCount = items.filter((item) => item.state === 'error').length

  if (statusQuery.isLoading) {
    return (
      <div className='flex items-center gap-2 text-sm text-muted-foreground'>
        <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
        {t('uploads.checking')}
      </div>
    )
  }
  if (!enabled) {
    return (
      <div className='rounded-2xl border border-destructive/30 bg-destructive/5 p-5 text-sm text-destructive'>
        {t('uploads.errors.disabled')}
      </div>
    )
  }

  return (
    <div className={plain ? 'space-y-5' : 'space-y-6'}>
            <div className={plain ? 'space-y-5' : 'rounded-2xl border bg-card p-6 text-card-foreground shadow-sm'}>
              <div className={cn('grid gap-5', showKindSelector && 'sm:grid-cols-2')}>
                {showKindSelector ? (
                  <div className='space-y-2'>
                    <Label className='block'>{t('uploads.kind.label')}</Label>
                    <div className='inline-flex rounded-lg border bg-muted/40 p-1'>
                      {(['model', 'dataset'] as UploadKind[]).map((value) => (
                        <button
                          key={value}
                          type='button'
                          disabled={uploading}
                          onClick={() => setKind(value)}
                          className={cn(
                            'rounded-md px-3 py-1.5 text-sm transition',
                            kind === value
                              ? 'bg-background font-medium shadow-sm'
                              : 'text-muted-foreground hover:text-foreground'
                          )}
                        >
                          {t(`uploads.kind.${value}`)}
                        </button>
                      ))}
                    </div>
                  </div>
                ) : null}

                <div className='space-y-2'>
                  <Label className='block'>{t('uploads.visibility.label')}</Label>
                  <div className='inline-flex w-fit rounded-lg border bg-muted/40 p-1'>
                    {(['private', 'public'] as Visibility[]).map((value) => (
                      <button
                        key={value}
                        type='button'
                        disabled={uploading}
                        onClick={() => setVisibility(value)}
                        className={cn(
                          'rounded-md px-3 py-1.5 text-sm transition',
                          visibility === value
                            ? 'bg-background font-medium shadow-sm'
                            : 'text-muted-foreground hover:text-foreground'
                        )}
                      >
                        {t(`uploads.visibility.${value}`)}
                      </button>
                    ))}
                  </div>
                </div>
              </div>

              <div className='mt-5 space-y-2'>
                <Label htmlFor='upload-name'>{t('uploads.name.label')}</Label>
                <Input
                  id='upload-name'
                  value={name}
                  disabled={uploading}
                  onChange={(event) => setName(event.target.value)}
                  placeholder={kind === 'model' ? 'qwen3-8b/v1' : 'pubmedqa/1.0'}
                />
                <p className='text-xs text-muted-foreground'>
                  {t('uploads.name.hint')}
                </p>
                {destinationPrefix ? (
                  <p className='break-all font-mono text-xs text-muted-foreground'>
                    s3://medrouter/{destinationPrefix}/&lt;file&gt;
                  </p>
                ) : null}
                <p className='text-xs text-muted-foreground'>
                  {visibility === 'private'
                    ? t('uploads.visibility.privateHint')
                    : t('uploads.visibility.publicHint')}
                </p>
              </div>

              <div className='mt-5 space-y-3'>
                <Label>{t('uploads.files.label')}</Label>
                <div className='flex flex-wrap gap-2'>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    disabled={uploading}
                    onClick={() => fileInputRef.current?.click()}
                  >
                    <Upload aria-hidden='true' className='h-4 w-4' />
                    {t('uploads.files.choose')}
                  </Button>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    disabled={uploading}
                    onClick={() => dirInputRef.current?.click()}
                  >
                    <FolderUp aria-hidden='true' className='h-4 w-4' />
                    {t('uploads.files.chooseFolder')}
                  </Button>
                  {failedCount > 0 && !uploading ? (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={retryFailed}
                    >
                      <RotateCw aria-hidden='true' className='h-4 w-4' />
                      {t('uploads.files.retryFailed', { count: failedCount })}
                    </Button>
                  ) : null}
                  {items.length > 0 ? (
                    <Button
                      type='button'
                      variant='ghost'
                      size='sm'
                      disabled={uploading}
                      onClick={() => setItems([])}
                    >
                      {t('uploads.files.clear')}
                    </Button>
                  ) : null}
                </div>
                <input
                  ref={fileInputRef}
                  type='file'
                  multiple
                  className='hidden'
                  onChange={(event) => {
                    addFiles(event.target.files)
                    event.target.value = ''
                  }}
                />
                <input
                  ref={dirInputRef}
                  type='file'
                  multiple
                  className='hidden'
                  onChange={(event) => {
                    addFiles(event.target.files)
                    event.target.value = ''
                  }}
                />
                <p className='text-xs text-muted-foreground'>
                  {(status?.max_bytes ?? 0) > 0
                    ? t('uploads.files.limits', {
                        max: formatBytes(status?.max_bytes ?? 0),
                        part: formatBytes(status?.multipart_size ?? 0),
                        threads: status?.multipart_threads ?? 8,
                      })
                    : t('uploads.files.limitsUnlimited', {
                        part: formatBytes(status?.multipart_size ?? 0),
                        threads: status?.multipart_threads ?? 8,
                      })}
                </p>
              </div>

              {items.length > 0 ? (
                <ul className='mt-4 divide-y rounded-xl border'>
                  {items.map((item) => (
                    <li key={item.id} className='flex items-center gap-3 px-4 py-3'>
                      <div className='min-w-0 flex-1'>
                        <p className='truncate text-sm font-medium'>{item.path}</p>
                        <p className='mt-0.5 text-xs text-muted-foreground'>
                          {formatBytes(item.file.size)}
                          {item.state === 'uploading' ? ` · ${item.progress}%` : ''}
                          {item.state === 'error' && item.error ? ` · ${item.error}` : ''}
                        </p>
                        {item.state === 'uploading' ? (
                          <div className='mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-muted'>
                            <div
                              className='h-full rounded-full bg-primary transition-all'
                              style={{ width: `${item.progress}%` }}
                            />
                          </div>
                        ) : null}
                      </div>
                      {item.state === 'done' ? (
                        <CheckCircle2
                          aria-hidden='true'
                          className='h-5 w-5 shrink-0 text-emerald-600'
                        />
                      ) : item.state === 'error' ? (
                        <XCircle
                          aria-hidden='true'
                          className='h-5 w-5 shrink-0 text-destructive'
                        />
                      ) : item.state === 'uploading' ? (
                        <Loader2
                          aria-hidden='true'
                          className='h-5 w-5 shrink-0 animate-spin text-muted-foreground'
                        />
                      ) : (
                        <button
                          type='button'
                          disabled={uploading}
                          className='text-xs text-muted-foreground hover:text-foreground'
                          onClick={() => removeItem(item.id)}
                        >
                          {t('uploads.files.remove')}
                        </button>
                      )}
                    </li>
                  ))}
                </ul>
              ) : null}

              {formError ? (
                <p className='mt-4 text-sm text-destructive'>{formError}</p>
              ) : null}

              <div className='mt-5 flex items-center justify-end gap-3'>
                <Button type='button' disabled={uploading} onClick={() => void startUpload()}>
                  {uploading ? (
                    <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
                  ) : (
                    <Upload aria-hidden='true' className='h-4 w-4' />
                  )}
                  {uploading ? t('uploads.uploading') : t('uploads.submit')}
                </Button>
              </div>

              {privateUploaded ? (
                <div className='mt-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-sm'>
                  <span>{t('uploads.privateDone')}</span>
                  <Link
                    to='/upload'
                    onClick={onClose}
                    className='font-medium underline underline-offset-4'
                  >
                    {t('uploads.mine.open')}
                  </Link>
                </div>
              ) : null}
            </div>

            {registerTarget && status?.registration_enabled ? (
              <div
                ref={registerRef}
                className={plain ? 'space-y-5' : 'rounded-2xl border bg-card p-6 text-card-foreground shadow-sm'}
              >
                <div className='flex flex-wrap items-start justify-between gap-3'>
                  <div>
                    <h2 className='text-lg font-semibold'>
                      {t('uploads.register.title')}
                    </h2>
                    <p className='mt-1 text-sm text-muted-foreground'>
                      {t('uploads.register.subtitle', {
                        kind: t(`uploads.kind.${registerTarget.kind}`),
                        name: registerTarget.name,
                      })}
                    </p>
                  </div>
                  <button
                    type='button'
                    className='text-xs text-muted-foreground hover:text-foreground'
                    onClick={() => setRegisterTarget(null)}
                  >
                    {t('uploads.register.close')}
                  </button>
                </div>

                {regReceipt ? (
                  <div className='mt-4 rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4 text-sm'>
                    <p className='flex items-center gap-2 font-medium text-emerald-700'>
                      <CheckCircle2 aria-hidden='true' className='h-4 w-4' />
                      {t('uploads.register.success')}
                    </p>
                    <p className='mt-1 text-muted-foreground'>
                      {regReceipt.catalog_name} · {regReceipt.version} ·{' '}
                      <span className='font-mono text-xs'>{regReceipt.cr_name}</span>
                    </p>
                    <div className='mt-2 flex flex-wrap gap-4'>
                      <Link
                        to={regReceipt.kind === 'model' ? '/models/$name' : '/datasets/$name'}
                        params={{ name: regReceipt.catalog_name }}
                        onClick={onClose}
                        className='inline-flex text-sm font-medium underline underline-offset-4'
                      >
                        {t('uploads.register.viewDetail')}
                      </Link>
                      <Link
                        to={regReceipt.kind === 'model' ? '/models' : '/datasets'}
                        search={{ mine: true }}
                        onClick={onClose}
                        className='inline-flex text-sm font-medium underline underline-offset-4'
                      >
                        {regReceipt.kind === 'model'
                          ? t('uploads.register.viewModels')
                          : t('uploads.register.viewDatasets')}
                      </Link>
                    </div>
                  </div>
                ) : (
                  <>
                    <div className='mt-4 grid gap-4 sm:grid-cols-2'>
                      <div className='space-y-2'>
                        <Label htmlFor='reg-display-name'>
                          {t('uploads.register.fields.displayName')}
                        </Label>
                        <Input
                          id='reg-display-name'
                          value={regForm.display_name}
                          onChange={(event) =>
                            setRegForm((prev) => ({
                              ...prev,
                              display_name: event.target.value,
                            }))
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label htmlFor='reg-publisher'>
                          {t('uploads.register.fields.publisher')}
                        </Label>
                        <Input
                          id='reg-publisher'
                          value={regForm.publisher}
                          onChange={(event) =>
                            setRegForm((prev) => ({
                              ...prev,
                              publisher: event.target.value,
                            }))
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label htmlFor='reg-task'>
                          {t('uploads.register.fields.task')}
                        </Label>
                        <Input
                          id='reg-task'
                          value={regForm.task}
                          placeholder='chat / sft'
                          onChange={(event) =>
                            setRegForm((prev) => ({ ...prev, task: event.target.value }))
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label htmlFor='reg-license'>
                          {t('uploads.register.fields.license')}
                        </Label>
                        <Input
                          id='reg-license'
                          value={regForm.license}
                          placeholder='Apache-2.0'
                          onChange={(event) =>
                            setRegForm((prev) => ({
                              ...prev,
                              license: event.target.value,
                            }))
                          }
                        />
                      </div>
                      {registerTarget.kind === 'model' ? (
                        <>
                          <div className='space-y-2'>
                            <Label htmlFor='reg-architecture'>
                              {t('uploads.register.fields.architecture')} *
                            </Label>
                            <Input
                              id='reg-architecture'
                              value={regForm.architecture}
                              placeholder='qwen2'
                              onChange={(event) =>
                                setRegForm((prev) => ({
                                  ...prev,
                                  architecture: event.target.value,
                                }))
                              }
                            />
                          </div>
                          <div className='space-y-2'>
                            <Label htmlFor='reg-quantization'>
                              {t('uploads.register.fields.quantization')} *
                            </Label>
                            <Input
                              id='reg-quantization'
                              value={regForm.quantization}
                              placeholder='bf16'
                              onChange={(event) =>
                                setRegForm((prev) => ({
                                  ...prev,
                                  quantization: event.target.value,
                                }))
                              }
                            />
                          </div>
                        </>
                      ) : (
                        <>
                          <div className='space-y-2'>
                            <Label htmlFor='reg-format'>
                              {t('uploads.register.fields.format')} *
                            </Label>
                            <Input
                              id='reg-format'
                              value={regForm.format}
                              placeholder='Parquet'
                              onChange={(event) =>
                                setRegForm((prev) => ({
                                  ...prev,
                                  format: event.target.value,
                                }))
                              }
                            />
                          </div>
                          <div className='space-y-2'>
                            <Label htmlFor='reg-size'>
                              {t('uploads.register.fields.size')}
                            </Label>
                            <Input
                              id='reg-size'
                              value={regForm.size}
                              placeholder='1.2Gi'
                              onChange={(event) =>
                                setRegForm((prev) => ({
                                  ...prev,
                                  size: event.target.value,
                                }))
                              }
                            />
                          </div>
                          <div className='space-y-2'>
                            <Label htmlFor='reg-records'>
                              {t('uploads.register.fields.recordCount')}
                            </Label>
                            <Input
                              id='reg-records'
                              inputMode='numeric'
                              value={regForm.record_count}
                              placeholder='120000'
                              onChange={(event) =>
                                setRegForm((prev) => ({
                                  ...prev,
                                  record_count: event.target.value,
                                }))
                              }
                            />
                          </div>
                        </>
                      )}
                      <div className='space-y-2 sm:col-span-2'>
                        <Label htmlFor='reg-tags'>
                          {t('uploads.register.fields.tags')}
                        </Label>
                        <Input
                          id='reg-tags'
                          value={regForm.tags}
                          placeholder='qwen2, medical'
                          onChange={(event) =>
                            setRegForm((prev) => ({ ...prev, tags: event.target.value }))
                          }
                        />
                      </div>
                      <div className='space-y-2 sm:col-span-2'>
                        <Label htmlFor='reg-description'>
                          {t('uploads.register.fields.description')}
                        </Label>
                        <textarea
                          id='reg-description'
                          rows={3}
                          value={regForm.description}
                          onChange={(event) =>
                            setRegForm((prev) => ({
                              ...prev,
                              description: event.target.value,
                            }))
                          }
                          className='flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
                        />
                      </div>
                    </div>
                    {regError ? (
                      <p className='mt-3 text-sm text-destructive'>{regError}</p>
                    ) : null}
                    <div className='mt-4 flex justify-end'>
                      <Button
                        type='button'
                        disabled={regSubmitting}
                        onClick={() => void submitRegister()}
                      >
                        {regSubmitting ? (
                          <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
                        ) : null}
                        {t('uploads.register.submit')}
                      </Button>
                    </div>
                  </>
                )}
              </div>
            ) : null}

            {registerTarget && !status?.registration_enabled ? (
              <div className='rounded-2xl border bg-muted/30 p-5 text-sm text-muted-foreground'>
                {t('uploads.register.unavailable')}
              </div>
            ) : null}

            {showMine ? (
            <section className='rounded-2xl border bg-card p-6 text-card-foreground shadow-sm'>
              <div className='flex flex-wrap items-center justify-between gap-3'>
                <div>
                  <h2 className='text-lg font-semibold'>{t('uploads.mine.title')}</h2>
                  <p className='mt-1 text-sm text-muted-foreground'>
                    {t('uploads.mine.subtitle')}
                  </p>
                </div>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={refreshMine}
                  disabled={mineQuery.isFetching}
                >
                  <RotateCw
                    aria-hidden='true'
                    className={cn('h-4 w-4', mineQuery.isFetching && 'animate-spin')}
                  />
                  {t('uploads.mine.refresh')}
                </Button>
              </div>

              {mineQuery.isLoading ? (
                <div className='mt-4 flex items-center gap-2 text-sm text-muted-foreground'>
                  <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
                  {t('uploads.mine.loading')}
                </div>
              ) : groups.length === 0 ? (
                <p className='mt-4 text-sm text-muted-foreground'>
                  {t('uploads.mine.empty')}
                </p>
              ) : (
                <div className='mt-4 space-y-4'>
                  {groups.map((group) => (
                    <div
                      key={`${group.kind}-${group.visibility}-${group.name}`}
                      className='rounded-xl border'
                    >
                      <div className='flex flex-wrap items-center justify-between gap-3 border-b bg-muted/20 px-4 py-3'>
                        <div className='min-w-0'>
                          <div className='flex flex-wrap items-center gap-2'>
                            <span
                              className={cn(
                                'rounded-full px-2 py-0.5 text-xs font-medium',
                                group.visibility === 'private'
                                  ? 'bg-amber-500/15 text-amber-700'
                                  : 'bg-emerald-500/15 text-emerald-700'
                              )}
                            >
                              {t(`uploads.visibility.${group.visibility}`)}
                            </span>
                            <span className='text-xs text-muted-foreground'>
                              {t(`uploads.kind.${group.kind}`)}
                            </span>
                            <span className='truncate text-sm font-medium'>
                              {group.name}
                            </span>
                          </div>
                          <p className='mt-1 text-xs text-muted-foreground'>
                            {t('uploads.mine.summary', {
                              count: group.file_count,
                              size: formatBytes(group.total_size),
                              time: new Date(group.updated_at).toLocaleString(locale),
                            })}
                          </p>
                        </div>
                        {group.visibility === 'public' && status?.registration_enabled ? (
                          <Button
                            type='button'
                            size='sm'
                            variant='outline'
                            onClick={() => selectForRegister(group)}
                          >
                            {t('uploads.mine.register')}
                          </Button>
                        ) : null}
                      </div>
                      <ul className='divide-y'>
                        {group.files.map((file) => (
                          <li
                            key={file.id}
                            className='flex items-center justify-between gap-3 px-4 py-2.5'
                          >
                            <div className='min-w-0'>
                              <p className='truncate text-sm'>{file.path}</p>
                              <p className='text-xs text-muted-foreground'>
                                {formatBytes(file.size)}
                              </p>
                            </div>
                            <div className='flex shrink-0 items-center gap-1'>
                              <Button
                                type='button'
                                variant='ghost'
                                size='sm'
                                onClick={() => void downloadMineFile(file)}
                              >
                                <Download aria-hidden='true' className='h-4 w-4' />
                                {t('uploads.mine.download')}
                              </Button>
                              {group.visibility === 'private' ? (
                                <Button
                                  type='button'
                                  variant='ghost'
                                  size='sm'
                                  onClick={() => void deleteMineFile(file)}
                                >
                                  <Trash2
                                    aria-hidden='true'
                                    className='h-4 w-4 text-destructive'
                                  />
                                  {t('uploads.mine.delete')}
                                </Button>
                              ) : null}
                            </div>
                          </li>
                        ))}
                      </ul>
                    </div>
                  ))}
                </div>
              )}
            </section>
            ) : null}
    </div>
  )
}

import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import {
  CheckCircle2,
  Download,
  FileText,
  FolderUp,
  Globe,
  Loader2,
  Lock,
  RotateCw,
  Trash2,
  Upload,
  XCircle,
} from 'lucide-react'
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
} from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api, apiErrorMessage, type ApiEnvelope } from '@/lib/api'
import { apiBase } from '@/lib/base-path'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import {
  DIRECT_UPLOAD_INTERRUPTED,
  uploadFileDirect,
  type UploadReceipt,
} from './upload-direct'

import './upload.css'

interface UploadStatus {
  enabled: boolean
  direct_upload?: boolean
  max_bytes: number
  multipart_size: number
  multipart_threads: number
  private_layout: string
  public_layout: string
  registration_enabled?: boolean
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
  ref?: string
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
  overview: string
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
  overview: '',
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

interface SegmentOption<T extends string> {
  value: T
  label: string
  icon?: ReactNode
}

function SegmentedControl<T extends string>({
  value,
  options,
  onChange,
  disabled,
  ariaLabel,
}: {
  value: T
  options: SegmentOption<T>[]
  onChange: (value: T) => void
  disabled?: boolean
  ariaLabel: string
}) {
  const activeIndex = Math.max(
    0,
    options.findIndex((option) => option.value === value)
  )
  const buttonRefs = useRef<Array<HTMLButtonElement | null>>([])
  const onKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (disabled) return
    let next = -1
    if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
      next = (activeIndex + 1) % options.length
    } else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
      next = (activeIndex - 1 + options.length) % options.length
    } else if (event.key === 'Home') {
      next = 0
    } else if (event.key === 'End') {
      next = options.length - 1
    }
    if (next < 0) return
    event.preventDefault()
    onChange(options[next].value)
    buttonRefs.current[next]?.focus()
  }
  return (
    <div
      role='radiogroup'
      aria-label={ariaLabel}
      onKeyDown={onKeyDown}
      className='relative inline-grid w-fit rounded-full border border-border/60 bg-muted/60 p-1 shadow-inner'
      style={{
        gridTemplateColumns: `repeat(${options.length}, minmax(0, 1fr))`,
      }}
    >
      <span
        aria-hidden='true'
        className='pointer-events-none absolute inset-y-1 left-1 rounded-full bg-background shadow-sm ring-1 ring-black/5 transition-transform duration-200 ease-out'
        style={{
          width: `calc((100% - 0.5rem) / ${options.length})`,
          transform: `translateX(${activeIndex * 100}%)`,
        }}
      />
      {options.map((option, index) => (
        <button
          key={option.value}
          ref={(node) => {
            buttonRefs.current[index] = node
          }}
          type='button'
          role='radio'
          aria-checked={value === option.value}
          tabIndex={value === option.value ? 0 : -1}
          disabled={disabled}
          onClick={() => onChange(option.value)}
          className={cn(
            'relative z-10 inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-full px-4 py-1.5 text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-60',
            value === option.value
              ? 'font-medium text-foreground'
              : 'text-muted-foreground hover:text-foreground'
          )}
        >
          {option.icon}
          {option.label}
        </button>
      ))}
    </div>
  )
}

export interface UploadCreatePanelProps {
  initialKind?: UploadKind
  initialVisibility?: Visibility
  initialName?: string
  showKindSelector?: boolean
  showMine?: boolean
  plain?: boolean
  inlineMetadata?: boolean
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
  inlineMetadata = false,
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
  const readmeInputRef = useRef<HTMLInputElement>(null)
  const registerRef = useRef<HTMLDivElement>(null)
  const regRequestSeq = useRef(0)

  const setDirectoryInput = (node: HTMLInputElement | null) => {
    dirInputRef.current = node
    if (!node) return
    node.setAttribute('webkitdirectory', '')
    node.setAttribute('directory', '')
    ;(node as HTMLInputElement & { webkitdirectory?: boolean }).webkitdirectory = true
  }

  const [kind, setKind] = useState<UploadKind>(initialKind ?? 'model')
  const [visibility, setVisibility] = useState<Visibility>(
    initialVisibility ?? 'private'
  )
  const [name, setName] = useState(initialName ?? '')
  const [items, setItems] = useState<UploadItem[]>([])
  const [uploading, setUploading] = useState(false)
  const [formError, setFormError] = useState('')

  const [registerTarget, setRegisterTarget] = useState<{
    kind: UploadKind
    name: string
    visibility: Visibility
  } | null>(null)
  const [regForm, setRegForm] = useState<RegisterFormState>(emptyRegisterForm)
  const [regError, setRegError] = useState('')
  const [regSubmitting, setRegSubmitting] = useState(false)
  const [regReceipt, setRegReceipt] = useState<RegisterReceipt | null>(null)
  const [showExample, setShowExample] = useState(false)
  const [readmeImporting, setReadmeImporting] = useState(false)
  const [inlinePending, setInlinePending] = useState<{
    kind: UploadKind
    name: string
    visibility: Visibility
  } | null>(null)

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
    regRequestSeq.current++
    if (!registerTarget) return
    setRegForm({
      ...emptyRegisterForm,
      display_name: registerTarget.name,
      format: 'Parquet',
    })
    setRegError('')
    setRegReceipt(null)
    setShowExample(false)
  }, [registerTarget])

  const destinationKey = `${kind}|${visibility}|${name.trim().replace(/^\/+|\/+$/g, '')}`
  useEffect(() => {
    setItems((current) =>
      current.some((item) => item.state === 'done')
        ? current.map((item) =>
            item.state === 'done'
              ? { ...item, state: 'pending', progress: 0, error: undefined }
              : item
          )
        : current
    )
  }, [destinationKey])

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

  const addFiles = (list: FileList | null, stripFolderRoot = false) => {
    if (!list || list.length === 0) return
    setFormError('')
    const incoming: UploadItem[] = Array.from(list).map((file, index) => {
      const rawRelative =
        (file as File & { webkitRelativePath?: string }).webkitRelativePath ||
        file.name
      let relative = rawRelative.replace(/^\/+/, '')
      if (stripFolderRoot) {
        // Folder pickers expose "selected-folder/sub/file". Upload relative to
        // the selected folder itself so model config.json stays at the root.
        const slash = relative.indexOf('/')
        if (slash >= 0) relative = relative.slice(slash + 1)
      }
      if (!relative) relative = file.name
      return {
        id: `${Date.now()}-${index}-${relative}`,
        file,
        path: relative,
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

  const startUpload = async () => {
    setFormError('')
    if (readmeImporting) {
      setFormError(t('uploads.register.overview.importing'))
      return
    }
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
    if (inlineMetadata) {
      if (!status?.registration_enabled) {
        setFormError(t('uploads.register.unavailable'))
        return
      }
      const invalid = validateRegisterFields(kind)
      if (invalid) {
        setFormError(invalid)
        return
      }
    }
    const pending = items.filter((item) => item.state !== 'done')
    if (pending.length === 0) return

    setRegReceipt(null)
    setRegError('')
    setInlinePending(null)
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
        const onProgress = (percent: number) => {
          setItems((current) =>
            current.map((entry) =>
              entry.id === item.id ? { ...entry, progress: percent } : entry
            )
          )
        }
        if (status?.direct_upload) {
          await uploadFileDirect(
            {
              file: item.file,
              path: item.path,
              kind,
              visibility,
              name: trimmedName,
              threads: status.multipart_threads,
            },
            onProgress
          )
        } else {
          await uploadOne(
            item.file,
            item.path,
            { kind, visibility, name: trimmedName },
            onProgress
          )
        }
        succeeded++
        setItems((current) =>
          current.map((entry) =>
            entry.id === item.id ? { ...entry, state: 'done', progress: 100 } : entry
          )
        )
      } catch (error) {
        const interrupted =
          error instanceof Error && error.message === DIRECT_UPLOAD_INTERRUPTED
        const message = interrupted
          ? t('uploads.errors.interrupted')
          : apiErrorMessage(error) ||
            (error instanceof Error ? error.message : '') ||
            t('uploads.errors.failed')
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
    const failed = pending.length - succeeded
    if (succeeded > 0) {
      refreshMine()
      onUploaded?.({ kind, visibility, name: trimmedName })
      if (inlineMetadata) {
        if (failed === 0) {
          const target = { kind, name: trimmedName, visibility }
          setInlinePending(target)
          await submitRegister(target)
        } else {
          setFormError(t('uploads.errors.partialFailed'))
        }
      } else {
        setRegisterTarget({ kind, name: trimmedName, visibility })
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
    setRegisterTarget({
      kind: group.kind,
      name: group.name,
      visibility: group.visibility,
    })
    requestAnimationFrame(() => {
      registerRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    })
  }

  const validateRegisterFields = (targetKind: UploadKind): string => {
    if (!regForm.display_name.trim()) {
      return t('uploads.register.errors.displayNameRequired')
    }
    if (targetKind === 'model') {
      if (!regForm.architecture.trim() || !regForm.quantization.trim()) {
        return t('uploads.register.errors.modelRequired')
      }
    } else if (!regForm.format.trim()) {
      return t('uploads.register.errors.datasetRequired')
    }
    const rawCount = regForm.record_count.trim()
    if (
      rawCount &&
      (!Number.isFinite(Number(rawCount)) ||
        !Number.isInteger(Number(rawCount)) ||
        Number(rawCount) <= 0)
    ) {
      return t('uploads.register.errors.recordCount')
    }
    if (new TextEncoder().encode(regForm.overview).length > 64 * 1024) {
      return t('uploads.register.errors.readmeTooLarge')
    }
    return ''
  }

  const importReadme = async (file: File | undefined) => {
    if (!file) return
    if (file.size > 64 * 1024) {
      setRegError(t('uploads.register.errors.readmeTooLarge'))
      return
    }
    setReadmeImporting(true)
    try {
      const text = await file.text()
      setRegForm((prev) => ({ ...prev, overview: text }))
      setRegError('')
    } catch {
      setRegError(t('uploads.register.errors.failed'))
    } finally {
      setReadmeImporting(false)
    }
  }

  const submitRegister = async (
    targetOverride?: {
      kind: UploadKind
      name: string
      visibility: Visibility
    } | null
  ) => {
    const target = targetOverride ?? registerTarget
    if (!target) return
    if (readmeImporting) {
      setRegError(t('uploads.register.overview.importing'))
      return
    }
    setRegError('')
    const trimmedName = target.name.trim().replace(/^\/+|\/+$/g, '')
    const payload = {
      kind: target.kind,
      visibility: target.visibility,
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
      overview: regForm.overview.trim(),
    }
    const invalid = validateRegisterFields(target.kind)
    if (invalid) {
      setRegError(invalid)
      return
    }
    const requestId = ++regRequestSeq.current
    setRegSubmitting(true)
    try {
      const response = await api.post<ApiEnvelope<RegisterReceipt>>(
        '/uploads/register',
        payload
      )
      if (requestId !== regRequestSeq.current) return
      if (!response.data.success || !response.data.data) {
        throw new Error(response.data.message || t('uploads.register.errors.failed'))
      }
      const receipt = response.data.data
      setRegReceipt(receipt)
      toast.success(t('uploads.register.success'))
      const resource = receipt.kind === 'model' ? 'models' : 'datasets'
      void queryClient.invalidateQueries({ queryKey: [resource, 'list'] })
      void queryClient.invalidateQueries({ queryKey: [resource, 'page'] })
      void queryClient.invalidateQueries({
        queryKey: [resource, 'detail', receipt.catalog_name],
      })
      onRegistered?.(receipt)
    } catch (error) {
      if (requestId !== regRequestSeq.current) return
      setRegError(apiErrorMessage(error) || t('uploads.register.errors.failed'))
    } finally {
      if (requestId === regRequestSeq.current) setRegSubmitting(false)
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

  const registerFields = (
<div className='upload-basic'>
  {inlineMetadata ? (
    <p className='upload-basic-title'>{t('uploads.register.basicTitle')}</p>
  ) : null}
<fieldset
  disabled={uploading || regSubmitting || readmeImporting}
  className='upload-fields mt-4 grid gap-4 border-0 p-0 sm:grid-cols-2'
>
  <div className='space-y-2'>
    <Label htmlFor='reg-display-name'>
      {t('uploads.register.fields.displayName')} *
    </Label>
    <Input
      id='reg-display-name'
      placeholder='Qwen3-8B'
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
  {(registerTarget?.kind ?? kind) === 'model' ? (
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
  <div className='space-y-2 sm:col-span-2'>
    <div className='flex flex-wrap items-center justify-between gap-2'>
      <Label htmlFor='reg-overview'>
        {t('uploads.register.overview.label')}
      </Label>
      <div className='flex flex-wrap items-center gap-1'>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          disabled={uploading || regSubmitting}
          onClick={() => readmeInputRef.current?.click()}
        >
          <FileText aria-hidden='true' className='h-4 w-4' />
          {t('uploads.register.overview.importReadme')}
        </Button>
        <Button
          type='button'
          variant='ghost'
          size='sm'
          disabled={uploading || regSubmitting}
          onClick={() => setShowExample((value) => !value)}
        >
          {showExample
            ? t('uploads.register.overview.exampleHide')
            : t('uploads.register.overview.exampleShow')}
        </Button>
      </div>
    </div>
    <p className='text-xs text-muted-foreground'>
      {t('uploads.register.overview.hint')}
    </p>
    <input
      ref={readmeInputRef}
      type='file'
      accept='.md,.markdown,.txt,text/markdown,text/plain'
      className='hidden'
      onChange={(event) => {
        void importReadme(event.target.files?.[0])
        event.target.value = ''
      }}
    />
    <textarea
      id='reg-overview'
      rows={6}
      value={regForm.overview}
      disabled={uploading || regSubmitting}
      placeholder={t('uploads.register.overview.placeholder')}
      onChange={(event) =>
        setRegForm((prev) => ({ ...prev, overview: event.target.value }))
      }
      className='flex w-full rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2'
    />
    {showExample ? (
      <div className='rounded-lg border bg-muted/30 p-3 text-xs'>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <span className='font-medium'>
            {t('uploads.register.overview.exampleTitle')}
          </span>
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={uploading || regSubmitting}
            onClick={() =>
              setRegForm((prev) => ({
                ...prev,
                overview: t('uploads.register.overview.template'),
              }))
            }
          >
            {t('uploads.register.overview.useExample')}
          </Button>
        </div>
        <pre className='mt-2 whitespace-pre-wrap font-mono text-xs text-muted-foreground'>
          {t('uploads.register.overview.template')}
        </pre>
      </div>
    ) : null}
  </div>
</fieldset>
</div>
  )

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
    <div className={cn('upload-panel', plain ? 'space-y-5' : 'space-y-6')}>
            <div className={plain ? 'space-y-5' : 'rounded-2xl border bg-card p-6 text-card-foreground shadow-sm'}>
              <div className={cn('grid gap-5', showKindSelector && 'sm:grid-cols-2')}>
                {showKindSelector ? (
                  <div className='space-y-2'>
                    <Label className='block'>{t('uploads.kind.label')}</Label>
                    <SegmentedControl
                      value={kind}
                      disabled={uploading}
                      ariaLabel={t('uploads.kind.label')}
                      onChange={setKind}
                      options={[
                        {
                          value: 'model',
                          label: t('uploads.kind.model'),
                        },
                        {
                          value: 'dataset',
                          label: t('uploads.kind.dataset'),
                        },
                      ]}
                    />
                  </div>
                ) : null}

                <div className='upload-visibility space-y-2'>
                  <Label className='block'>{t('uploads.visibility.label')}</Label>
                  <div
                    className='grid gap-3 sm:grid-cols-2'
                    role='radiogroup'
                    aria-label={t('uploads.visibility.label')}
                  >
                    {(['private', 'public'] as const).map((value) => {
                      const selected = visibility === value
                      const Icon = value === 'private' ? Lock : Globe
                      return (
                        <button
                          key={value}
                          type='button'
                          role='radio'
                          aria-checked={selected}
                          disabled={uploading}
                          onClick={() => setVisibility(value)}
                          className={cn('upload-vis-card', selected && 'is-active')}
                        >
                          <span className='flex items-center gap-1.5 text-[13px] font-bold'>
                            <span
                              aria-hidden='true'
                              className={cn(
                                'inline-flex h-3.5 w-3.5 items-center justify-center rounded-full border',
                                selected ? 'border-primary' : 'border-muted-foreground/50'
                              )}
                            >
                              {selected ? (
                                <span className='h-2 w-2 rounded-full bg-primary' />
                              ) : null}
                            </span>
                            <Icon aria-hidden='true' className='h-3.5 w-3.5' />
                            {t(
                              value === 'private'
                                ? 'uploads.visibility.private'
                                : 'uploads.visibility.public'
                            )}
                          </span>
                          <span className='mt-1 block pl-5 text-xs text-muted-foreground'>
                            {t(
                              value === 'private'
                                ? 'uploads.visibility.privateHint'
                                : 'uploads.visibility.publicHint'
                            )}
                          </span>
                        </button>
                      )
                    })}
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
              </div>

              {inlineMetadata ? (
                <div className='mt-5'>{registerFields}</div>
              ) : null}

              <div className='upload-files-box mt-5 space-y-3'>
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
                  ref={setDirectoryInput}
                  type='file'
                  multiple
                  className='hidden'
                  onChange={(event) => {
                    addFiles(event.target.files, true)
                    event.target.value = ''
                  }}
                />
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

              <div className='upload-footer mt-5 flex flex-wrap items-center justify-between gap-3'>
                <p className='text-xs text-muted-foreground'>
                  {t('uploads.dialog.requiredHint')}
                </p>
                <div className='flex items-center gap-3'>
                  {onClose ? (
                    <Button
                      type='button'
                      variant='outline'
                      className='h-10 rounded-lg bg-card px-5'
                      onClick={onClose}
                    >
                      {t('uploads.dialog.cancel')}
                    </Button>
                  ) : null}
                  <Button
                    type='button'
                    className='upload-submit h-10 rounded-lg px-5'
                    disabled={
                      uploading ||
                      readmeImporting ||
                      (inlineMetadata && (regSubmitting || Boolean(regReceipt)))
                    }
                    onClick={() => void startUpload()}
                  >
                    {uploading ? (
                      <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
                    ) : (
                      <Upload aria-hidden='true' className='h-4 w-4' />
                    )}
                    {uploading ? t('uploads.uploading') : t('uploads.submit')}
                  </Button>
                </div>
              </div>

              {inlineMetadata && regError ? (
                <div className='mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm'>
                  <span className='text-destructive'>{regError}</span>
                  {inlinePending ? (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      disabled={uploading || regSubmitting}
                      onClick={() => void submitRegister(inlinePending)}
                    >
                      {regSubmitting ? (
                        <Loader2 aria-hidden='true' className='h-4 w-4 animate-spin' />
                      ) : (
                        <RotateCw aria-hidden='true' className='h-4 w-4' />
                      )}
                      {t('uploads.register.retry')}
                    </Button>
                  ) : null}
                </div>
              ) : null}

              {inlineMetadata && regReceipt ? (
                <div className='rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-4 text-sm'>
                  <p className='flex items-center gap-2 font-medium text-emerald-700'>
                    <CheckCircle2 aria-hidden='true' className='h-4 w-4' />
                    {t('uploads.register.success')}
                  </p>
                  <p className='mt-1 text-muted-foreground'>
                    {regReceipt.catalog_name} · {regReceipt.version}
                  </p>
                  <div className='mt-2 flex flex-wrap gap-4'>
                    <Link
                      to={regReceipt.kind === 'model' ? '/models/$name' : '/datasets/$name'}
                      params={{ name: regReceipt.ref || regReceipt.catalog_name }}
                      search={{ mine: true }}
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
              ) : null}
            </div>

            {!inlineMetadata && registerTarget && status?.registration_enabled ? (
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
                      {regReceipt.catalog_name} · {regReceipt.version}
                    </p>
                    <div className='mt-2 flex flex-wrap gap-4'>
                      <Link
                        to={regReceipt.kind === 'model' ? '/models/$name' : '/datasets/$name'}
                        params={{ name: regReceipt.ref || regReceipt.catalog_name }}
                        search={{ mine: true }}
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
                    {registerFields}
                    {regError ? (
                      <p className='mt-3 text-sm text-destructive'>{regError}</p>
                    ) : null}
                    <div className='mt-4 flex justify-end'>
                      <Button
                        type='button'
                        disabled={regSubmitting || uploading || readmeImporting}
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

            {!inlineMetadata && registerTarget && !status?.registration_enabled ? (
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

              {mineQuery.isError ? (
                <div className='mt-4 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-destructive/30 bg-destructive/5 px-4 py-3 text-sm text-destructive'>
                  <span>{t('uploads.mine.loadFailed')}</span>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={refreshMine}
                  >
                    {t('uploads.mine.refresh')}
                  </Button>
                </div>
              ) : mineQuery.isLoading ? (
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
                            {t(
                              group.file_count === 1
                                ? 'uploads.mine.summaryOne'
                                : 'uploads.mine.summaryOther',
                              {
                                count: group.file_count,
                                size: formatBytes(group.total_size),
                                time: new Date(group.updated_at).toLocaleString(locale),
                              }
                            )}
                          </p>
                        </div>
                        {status?.registration_enabled ? (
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

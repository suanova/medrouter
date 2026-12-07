import { useMutation } from '@tanstack/react-query'
import { Download, Loader2, Play } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { apiErrorMessage } from '@/lib/api'

import type { Workspace } from '../studio/workspaces-api'

import {
  invokeModel,
  type InvokeKind,
  type InvokePayload,
  type NerResult,
  type ScoreResult,
  type SegmentResult,
  type TotalSegResult,
} from './api'

import './run.css'

const IMAGE_TYPES = '.png,.jpg,.jpeg,.webp,.bmp'

function readBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = String(reader.result ?? '')
      resolve(result.slice(result.indexOf(',') + 1))
    }
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

function downloadBase64(name: string, b64: string, mime: string): void {
  const bytes = Uint8Array.from(atob(b64), (char) => char.charCodeAt(0))
  const url = URL.createObjectURL(new Blob([bytes], { type: mime }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  URL.revokeObjectURL(url)
}

function lines(value: string): string[] {
  return value
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
}

/** Renders the native task form for one running custom model. */
export function RunPanel({ workspace }: { workspace: Workspace }) {
  const { t } = useTranslation()
  const kind = workspace.invoke_kind as InvokeKind
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const [articles, setArticles] = useState('')
  const [labels, setLabels] = useState('')
  const [image, setImage] = useState<{ name: string; b64: string } | null>(null)
  const [nifti, setNifti] = useState<{ name: string; b64: string } | null>(null)
  const [box, setBox] = useState({ x1: '', y1: '', x2: '', y2: '' })
  const [task, setTask] = useState('total')

  const mutation = useMutation({
    mutationFn: (payload: InvokePayload) => invokeModel(workspace.name, payload),
  })

  const pickFile = async (file: File | undefined, set: (value: { name: string; b64: string } | null) => void) => {
    if (!file) {
      set(null)
      return
    }
    set({ name: file.name, b64: await readBase64(file) })
  }

  const run = () => {
    const payload: InvokePayload = { action: kind }
    if (kind === 'ner') payload.text = text
    if (kind === 'zeroshot') {
      payload.image_b64 = image?.b64
      payload.labels = labels
        .split(',')
        .map((label) => label.trim())
        .filter(Boolean)
    }
    if (kind === 'rerank') {
      payload.query = query
      payload.articles = lines(articles)
    }
    if (kind === 'segment') {
      payload.image_b64 = image?.b64
      const values = [box.x1, box.y1, box.x2, box.y2]
      if (values.every((value) => value.trim() !== '')) {
        payload.box = values.map(Number)
      }
    }
    if (kind === 'totalseg') {
      payload.nifti_b64 = nifti?.b64
      payload.task = task
    }
    mutation.mutate(payload)
  }

  const result = mutation.data
  const error = mutation.isError ? (apiErrorMessage(mutation.error) ?? t('studio.run.failed')) : null
  const canRun =
    (kind === 'ner' && text.trim().length > 0) ||
    (kind === 'zeroshot' && Boolean(image) && labels.trim().length > 0) ||
    (kind === 'rerank' && query.trim().length > 0 && lines(articles).length > 0) ||
    (kind === 'segment' && Boolean(image) && [box.x1, box.y1, box.x2, box.y2].every((value) => value !== '')) ||
    (kind === 'totalseg' && Boolean(nifti))

  return (
    <div className='st-run-form'>
      <p className='st-run-hint'>{t(`studio.run.hints.${kind}`)}</p>

      {kind === 'ner' ? (
        <label className='st-run-field'>
          <span>{t('studio.run.fields.text')}</span>
          <textarea
            rows={5}
            value={text}
            onChange={(event) => setText(event.target.value)}
            placeholder={t('studio.run.placeholders.text')}
          />
        </label>
      ) : null}

      {kind === 'rerank' ? (
        <>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.query')}</span>
            <input value={query} onChange={(event) => setQuery(event.target.value)} />
          </label>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.articles')}</span>
            <textarea
              rows={6}
              value={articles}
              onChange={(event) => setArticles(event.target.value)}
              placeholder={t('studio.run.placeholders.articles')}
            />
          </label>
        </>
      ) : null}

      {kind === 'zeroshot' ? (
        <>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.image')}</span>
            <input
              type='file'
              accept={IMAGE_TYPES}
              onChange={(event) => void pickFile(event.target.files?.[0], setImage)}
            />
            {image ? <small>{image.name}</small> : null}
          </label>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.labels')}</span>
            <input
              value={labels}
              onChange={(event) => setLabels(event.target.value)}
              placeholder={t('studio.run.placeholders.labels')}
            />
          </label>
        </>
      ) : null}

      {kind === 'segment' ? (
        <>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.image')}</span>
            <input
              type='file'
              accept={IMAGE_TYPES}
              onChange={(event) => void pickFile(event.target.files?.[0], setImage)}
            />
            {image ? <small>{image.name}</small> : null}
          </label>
          <div className='st-run-field'>
            <span>{t('studio.run.fields.box')}</span>
            <div className='st-run-box'>
              {(['x1', 'y1', 'x2', 'y2'] as const).map((key) => (
                <input
                  key={key}
                  type='number'
                  inputMode='numeric'
                  aria-label={t(`studio.run.fields.${key}`)}
                  placeholder={key.toUpperCase()}
                  value={box[key]}
                  onChange={(event) => setBox((current) => ({ ...current, [key]: event.target.value }))}
                />
              ))}
            </div>
          </div>
        </>
      ) : null}

      {kind === 'totalseg' ? (
        <>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.nifti')}</span>
            <input
              type='file'
              accept='.nii,.nii.gz,application/gzip'
              onChange={(event) => void pickFile(event.target.files?.[0], setNifti)}
            />
            {nifti ? <small>{nifti.name}</small> : null}
          </label>
          <label className='st-run-field'>
            <span>{t('studio.run.fields.task')}</span>
            <select value={task} onChange={(event) => setTask(event.target.value)}>
              <option value='total'>total</option>
              <option value='total_mr'>total_mr</option>
              <option value='lung_vessels'>lung_vessels</option>
              <option value='cerebral_bleed'>cerebral_bleed</option>
            </select>
          </label>
        </>
      ) : null}

      <div className='st-run-actions'>
        <button
          type='button'
          className='ml-btn ml-btn-primary'
          disabled={!canRun || mutation.isPending}
          onClick={run}
        >
          {mutation.isPending ? (
            <Loader2 className='st-spin' aria-hidden='true' />
          ) : (
            <Play aria-hidden='true' />
          )}
          {mutation.isPending ? t('studio.run.running') : t('studio.run.run')}
        </button>
      </div>

      {error ? (
        <p className='st-run-error' role='alert'>
          {error}
        </p>
      ) : null}

      {result ? (
        <RunResult
          kind={kind}
          result={result}
          labels={labels
            .split(',')
            .map((label) => label.trim())
            .filter(Boolean)}
          articles={lines(articles)}
        />
      ) : null}
    </div>
  )
}

function RunResult({
  kind,
  result,
  labels,
  articles,
}: {
  kind: InvokeKind
  result: Record<string, unknown>
  labels: string[]
  articles: string[]
}) {
  const { t } = useTranslation()
  if (kind === 'ner') {
    const entities = (result as unknown as NerResult).entities ?? []
    if (entities.length === 0) {
      return <p className='st-run-empty'>{t('studio.run.noEntities')}</p>
    }
    return (
      <table className='st-run-table'>
        <thead>
          <tr>
            <th>{t('studio.run.entity')}</th>
            <th>{t('studio.run.word')}</th>
            <th>{t('studio.run.score')}</th>
            <th>{t('studio.run.span')}</th>
          </tr>
        </thead>
        <tbody>
          {entities.map((entity, index) => (
            <tr key={`${entity.start}-${entity.end}-${index}`}>
              <td>{entity.entity_group}</td>
              <td>{entity.word}</td>
              <td>{entity.score.toFixed(3)}</td>
              <td>
                {entity.start}–{entity.end}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    )
  }

  if (kind === 'rerank') {
    return <ScoreList items={articles} scores={(result as unknown as ScoreResult).scores ?? []} />
  }

  if (kind === 'zeroshot') {
    return <ScoreList items={labels} scores={(result as unknown as ScoreResult).scores ?? []} />
  }

  if (kind === 'segment') {
    const data = result as unknown as SegmentResult
    return (
      <div className='st-run-mask'>
        <img src={`data:image/png;base64,${data.mask_b64}`} alt={t('studio.run.mask')} />
        <div className='st-run-mask-foot'>
          <span>{t('studio.run.score')}: {Number(data.score).toFixed(3)}</span>
          <button
            type='button'
            className='ml-btn ml-btn-secondary ml-btn-sm'
            onClick={() => downloadBase64('mask.png', data.mask_b64, 'image/png')}
          >
            <Download aria-hidden='true' />
            {t('studio.run.downloadMask')}
          </button>
        </div>
      </div>
    )
  }

  const data = result as unknown as TotalSegResult
  return (
    <button
      type='button'
      className='ml-btn ml-btn-secondary'
      onClick={() => downloadBase64('segmentation.zip', data.zip_b64, 'application/zip')}
    >
      <Download aria-hidden='true' />
      {t('studio.run.downloadZip')}
    </button>
  )
}

function ScoreList({ items, scores }: { items: string[]; scores: number[] }) {
  const ranked = scores
    .map((score, index) => ({ score, index }))
    .sort((left, right) => right.score - left.score)
  return (
    <ol className='st-run-scores'>
      {ranked.map(({ score, index }) => (
        <li key={index}>
          <span className='st-run-score-value'>{score.toFixed(4)}</span>
          <span className='st-run-score-item'>{items[index] ?? `#${index + 1}`}</span>
        </li>
      ))}
    </ol>
  )
}

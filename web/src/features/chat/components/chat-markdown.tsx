import type { Components } from 'react-markdown'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

import { artifactUrl } from '../api'
import type { ChatArtifact } from '../types'

interface ChatMarkdownProps {
  text: string
  taskId: string
  artifacts: ChatArtifact[]
  apiBase: string
}

function normalizePath(value: string): string {
  return value.split(/[?#]/, 1)[0].replace(/\\/g, '/').replace(/^\.?\//, '')
}

function decodePath(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

/**
 * Map a relative Markdown link/image (`figures/plot.png`, `./report.pdf`) to
 * the artifact the task produced. Prefer the workspace-relative path; older
 * stored turns without a path fall back to a unique basename.
 */
export function findReplyArtifact(
  artifacts: ChatArtifact[],
  href: string
): ChatArtifact | undefined {
  const target = normalizePath(decodePath(href))
  if (!target) return undefined
  const byPath = artifacts.find(
    (artifact) => artifact.path && normalizePath(artifact.path) === target
  )
  if (byPath) return byPath
  if (target.includes('/')) {
    const suffix = `/${target}`
    const nested = artifacts.find(
      (artifact) => artifact.path && `/${normalizePath(artifact.path)}`.endsWith(suffix)
    )
    if (nested) return nested
  }
  const name = target.split('/').pop()
  if (!name) return undefined
  return artifacts.find((artifact) => artifact.name === name)
}

function isExternalLink(href: string): boolean {
  return /^(https?:|mailto:|tel:)/i.test(href)
}

export function ChatMarkdown({ text, taskId, artifacts, apiBase }: ChatMarkdownProps) {
  const components: Components = {
    a({ href, children }) {
      const link = href ?? ''
      if (link.startsWith('#')) {
        return <a href={link}>{children}</a>
      }
      if (isExternalLink(link)) {
        return (
          <a href={link} target='_blank' rel='noreferrer'>
            {children}
          </a>
        )
      }
      const artifact = findReplyArtifact(artifacts, link)
      if (artifact) {
        return (
          <a
            href={artifactUrl(taskId, artifact.key, apiBase)}
            download={artifact.name}
            title={artifact.path || artifact.name}
          >
            {children}
          </a>
        )
      }
      // A relative path the turn did not surface cannot be served by the
      // download route. Keep the text without navigating to a dead SPA URL.
      return <span className='chat-md-link-missing'>{children}</span>
    },
    img({ src, alt }) {
      const source = typeof src === 'string' ? src : ''
      if (/^https?:\/\//i.test(source)) {
        return (
          <img
            src={source}
            alt={alt ?? ''}
            loading='lazy'
            referrerPolicy='no-referrer'
          />
        )
      }
      const artifact = source ? findReplyArtifact(artifacts, source) : undefined
      if (!artifact) {
        return (
          <span className='chat-md-image-missing'>
            {alt || source || 'Image unavailable'}
          </span>
        )
      }
      const url = artifactUrl(taskId, artifact.key, apiBase)
      return (
        <a
          className='chat-md-image-link'
          href={url}
          download={artifact.name}
          title={artifact.path || artifact.name}
        >
          <img src={url} alt={alt || artifact.name} loading='lazy' />
        </a>
      )
    },
    table({ children }) {
      return (
        <div className='chat-md-table-wrap'>
          <table>{children}</table>
        </div>
      )
    },
  }

  return (
    <div className='chat-reply chat-markdown'>
      <Markdown components={components} remarkPlugins={[remarkGfm]} skipHtml>
        {text}
      </Markdown>
    </div>
  )
}

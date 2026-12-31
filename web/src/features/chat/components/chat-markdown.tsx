import {
  Children,
  cloneElement,
  createContext,
  isValidElement,
  useContext,
  useMemo,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from 'react'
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

interface RenderContextValue {
  taskId: string
  artifacts: ChatArtifact[]
  apiBase: string
}

const ChatMarkdownContext = createContext<RenderContextValue | null>(null)

function decodePath(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

/** Normalize an artifact's workspace path. Literal `#`/`?` stay part of it. */
function normalizeArtifactPath(value: string): string {
  return value.replace(/\\/g, '/').replace(/^\.?\//, '')
}

/** Strip URL query/fragment first, then decode, so `%23` stays a literal `#`. */
function normalizeHrefPath(href: string): string {
  const raw = href.trim().split(/[?#]/, 1)[0]
  return normalizeArtifactPath(decodePath(raw))
}

function basenameOf(path: string): string {
  return path.split('/').pop() ?? ''
}

/**
 * Map a link/image destination in the reply to the artifact the task produced.
 *
 * - Relative links match a workspace-relative path exactly. Older stored turns
 *   without paths can still fall back to a unique basename.
 * - Absolute workspace links (for example `/data/workspace/2/figures/a.png`)
 *   match the longest artifact path that is a path-boundary suffix, so a
 *   shorter unrelated tail never wins.
 */
export function findReplyArtifact(
  artifacts: ChatArtifact[],
  href: string
): ChatArtifact | undefined {
  const raw = href.trim()
  if (!raw || raw.startsWith('#')) return undefined
  const absolute = raw.startsWith('/') && !raw.startsWith('//')
  const target = normalizeHrefPath(raw)
  if (!target && !absolute) return undefined

  if (absolute) {
    const full = decodePath(raw.split(/[?#]/, 1)[0]).replace(/\\/g, '/')
    const byPath = artifacts
      .filter((artifact) => Boolean(artifact.path))
      .map((artifact) => ({
        artifact,
        path: normalizeArtifactPath(artifact.path ?? ''),
      }))
      .filter(({ path }) => path !== '' && (full === path || full.endsWith(`/${path}`)))
      .sort((left, right) => right.path.length - left.path.length)[0]
    if (byPath) return byPath.artifact
    const name = basenameOf(full)
    const pathless = artifacts.filter((artifact) => !artifact.path && artifact.name === name)
    return pathless.length === 1 ? pathless[0] : undefined
  }

  const exact = artifacts.find(
    (artifact) => Boolean(artifact.path) && normalizeArtifactPath(artifact.path ?? '') === target
  )
  if (exact) return exact
  const name = basenameOf(target)
  const pathless = artifacts.filter((artifact) => !artifact.path && artifact.name === name)
  return pathless.length === 1 ? pathless[0] : undefined
}

function isExternalLink(href: string): boolean {
  return /^(https?:|mailto:|tel:|\/\/)/i.test(href)
}

function isExternalImage(source: string): boolean {
  return /^(https?:)?\/\//i.test(source)
}

function MarkdownImage({
  src,
  alt,
  linked = false,
}: ComponentProps<'img'> & { linked?: boolean }) {
  const context = useContext(ChatMarkdownContext)
  const source = typeof src === 'string' ? src : ''
  if (isExternalImage(source)) {
    return (
      <img
        src={source}
        alt={alt ?? ''}
        loading='lazy'
        referrerPolicy='no-referrer'
      />
    )
  }
  const artifact =
    context && source ? findReplyArtifact(context.artifacts, source) : undefined
  if (!artifact || !context) {
    return (
      <span className='chat-md-image-missing'>
        {alt || source || 'Image unavailable'}
      </span>
    )
  }
  const url = artifactUrl(context.taskId, artifact.key, context.apiBase)
  const image = <img src={url} alt={alt || artifact.name || ''} loading='lazy' />
  // A Markdown link around an image already owns the outer anchor; keep the
  // image bare there to avoid invalid nested anchors.
  if (linked) return image
  return (
    <a
      className='chat-md-image-link'
      href={url}
      download={artifact.name}
      title={artifact.path || artifact.name}
    >
      {image}
    </a>
  )
}

function withLinkedImages(children: ReactNode): ReactNode {
  return Children.map(children, (child) => {
    if (isValidElement(child) && child.type === MarkdownImage) {
      return cloneElement(child as ReactElement<{ linked?: boolean }>, { linked: true })
    }
    return child
  })
}

function MarkdownLink({ href, children }: ComponentProps<'a'>) {
  const context = useContext(ChatMarkdownContext)
  const link = href ?? ''
  const content = withLinkedImages(children)
  if (link.startsWith('#')) {
    return <a href={link}>{content}</a>
  }
  if (isExternalLink(link)) {
    return (
      <a href={link} target='_blank' rel='noreferrer'>
        {content}
      </a>
    )
  }
  const artifact = context ? findReplyArtifact(context.artifacts, link) : undefined
  if (artifact && context) {
    return (
      <a
        href={artifactUrl(context.taskId, artifact.key, context.apiBase)}
        download={artifact.name}
        title={artifact.path || artifact.name}
      >
        {content}
      </a>
    )
  }
  // A relative path the turn did not surface cannot be served by the download
  // route. Keep the text without navigating to a dead SPA URL.
  return <span className='chat-md-link-missing'>{content}</span>
}

function MarkdownTable({ children }: ComponentProps<'table'>) {
  return (
    <div className='chat-md-table-wrap'>
      <table>{children}</table>
    </div>
  )
}

const MARKDOWN_COMPONENTS: Components = {
  a: MarkdownLink,
  img: MarkdownImage,
  table: MarkdownTable,
}

export function ChatMarkdown({ text, taskId, artifacts, apiBase }: ChatMarkdownProps) {
  const context = useMemo(
    () => ({ taskId, artifacts, apiBase }),
    [taskId, artifacts, apiBase]
  )
  return (
    <ChatMarkdownContext.Provider value={context}>
      <div className='chat-reply chat-markdown'>
        <Markdown components={MARKDOWN_COMPONENTS} remarkPlugins={[remarkGfm]} skipHtml>
          {text}
        </Markdown>
      </div>
    </ChatMarkdownContext.Provider>
  )
}

import type { ReactNode } from 'react'

/**
 * Matches the inline markdown we expect in model metadata: bold, italic,
 * inline code and links. Bold alternatives come first so `**x**` is not
 * misread as two italics.
 */
const INLINE_PATTERN =
  /(\*\*([^*\n]+)\*\*|_(?<!\w)_([^_\n]+)_(?!\w)_|`([^`\n]+)`|\*([^*\n]+)\*|(?<!\w)_([^_\n]+)_(?!\w)|\[([^\]\n]+)\]\((https?:\/\/[^)\s]+)\))/g

function renderInline(text: string): ReactNode[] {
  const nodes: ReactNode[] = []
  let cursor = 0
  let key = 0
  for (const match of text.matchAll(INLINE_PATTERN)) {
    const index = match.index ?? 0
    if (index > cursor) nodes.push(text.slice(cursor, index))
    const [token, , boldStar, boldUnderscore, code, italicStar, italicUnderscore, linkText, linkHref] = match
    if (boldStar !== undefined || boldUnderscore !== undefined) {
      nodes.push(<strong key={key++}>{boldStar ?? boldUnderscore}</strong>)
    } else if (code !== undefined) {
      nodes.push(<code key={key++}>{code}</code>)
    } else if (italicStar !== undefined || italicUnderscore !== undefined) {
      nodes.push(<em key={key++}>{italicStar ?? italicUnderscore}</em>)
    } else if (linkText !== undefined) {
      nodes.push(
        <a key={key++} href={linkHref} target='_blank' rel='noreferrer'>
          {linkText}
        </a>
      )
    } else {
      nodes.push(token)
    }
    cursor = index + token.length
  }
  if (cursor < text.length) nodes.push(text.slice(cursor))
  return nodes
}

interface InlineMarkdownProps {
  text: string
}

export function InlineMarkdown({ text }: InlineMarkdownProps) {
  return <>{renderInline(text)}</>
}

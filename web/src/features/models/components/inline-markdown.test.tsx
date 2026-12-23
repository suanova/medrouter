import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { InlineMarkdown } from './inline-markdown'

describe('InlineMarkdown', () => {
  it('renders bold markers as strong elements', () => {
    const { container } = render(
      <InlineMarkdown text='**OpenMed-NER** 是基于 **DeBERTa-v3** 的模型' />
    )
    const strongs = container.querySelectorAll('strong')
    expect(Array.from(strongs).map((el) => el.textContent)).toEqual([
      'OpenMed-NER',
      'DeBERTa-v3',
    ])
    expect(container.textContent).not.toContain('**')
  })

  it('renders inline code and safe links', () => {
    const { container } = render(
      <InlineMarkdown text='见 `README` 和 [文档](https://example.com)' />
    )
    expect(container.querySelector('code')?.textContent).toBe('README')
    const link = screen.getByRole('link', { name: '文档' })
    expect(link.getAttribute('href')).toBe('https://example.com')
  })

  it('renders underscore bold and italic without touching snake_case', () => {
    const { container } = render(
      <InlineMarkdown text='__Bold__ and _italic_ but snake_case_name stays' />
    )
    expect(container.querySelector('strong')?.textContent).toBe('Bold')
    expect(container.querySelector('em')?.textContent).toBe('italic')
    expect(container.textContent).toContain('snake_case_name')
  })

  it('keeps long bracket runs as plain text', () => {
    const text = '['.repeat(4000)
    const { container } = render(<InlineMarkdown text={text} />)
    expect(container.textContent).toBe(text)
  })

  it('leaves plain text untouched', () => {
    const { container } = render(<InlineMarkdown text='普通文本 1 + 1 = 2' />)
    expect(container.textContent).toBe('普通文本 1 + 1 = 2')
  })
})

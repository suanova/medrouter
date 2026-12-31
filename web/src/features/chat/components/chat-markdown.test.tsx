import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { ChatMarkdown, findReplyArtifact } from './chat-markdown'
import type { ChatArtifact } from '../types'

const artifacts: ChatArtifact[] = [
  {
    key: 'buri_trajectories.png',
    type: 'image',
    name: 'buri_trajectories.png',
    mimeType: 'image/png',
    path: 'artifacts/buri-trajectories/v1/buri_trajectories.png',
  },
  {
    key: 'buri_trajectories-2.png',
    type: 'image',
    name: 'buri_trajectories.png',
    mimeType: 'image/png',
    path: 'figures/buri_trajectories.png',
  },
  {
    key: 'buri_walkthrough.pdf',
    type: 'file',
    name: 'buri_walkthrough.pdf',
    mimeType: 'application/pdf',
    path: 'reports/buri_walkthrough.pdf',
  },
]

describe('findReplyArtifact', () => {
  it('prefers the workspace-relative path over a duplicate basename', () => {
    expect(findReplyArtifact(artifacts, 'figures/buri_trajectories.png')?.key).toBe(
      'buri_trajectories-2.png'
    )
    expect(findReplyArtifact(artifacts, './reports/buri_walkthrough.pdf')?.key).toBe(
      'buri_walkthrough.pdf'
    )
  })

  it('falls back to the basename only when one pathless artifact matches', () => {
    expect(
      findReplyArtifact(
        [{ key: 'plot.png', type: 'image', name: 'plot.png' }],
        'figures/plot.png'
      )?.key
    ).toBe('plot.png')
    expect(
      findReplyArtifact(
        [
          { key: 'a.png', type: 'image', name: 'plot.png' },
          { key: 'b.png', type: 'image', name: 'plot.png' },
        ],
        'figures/plot.png'
      )
    ).toBeUndefined()
  })

  it('never matches a different nested artifact for a missing relative path', () => {
    expect(
      findReplyArtifact(
        [{ key: 'plot.png', type: 'image', name: 'plot.png', path: 'other/plot.png' }],
        'results/plot.png'
      )
    ).toBeUndefined()
  })

  it('matches absolute workspace links by the longest path suffix', () => {
    expect(
      findReplyArtifact(artifacts, '/data/workspace/2/figures/buri_trajectories.png')?.key
    ).toBe('buri_trajectories-2.png')
    expect(
      findReplyArtifact(
        [
          { key: 'short.png', type: 'image', name: 'a.png', path: 'a.png' },
          { key: 'long.png', type: 'image', name: 'a.png', path: 'nested/a.png' },
        ],
        '/data/workspace/2/nested/a.png'
      )?.key
    ).toBe('long.png')
  })

  it('preserves literal hash and question characters in filenames', () => {
    const names: ChatArtifact[] = [
      { key: 'hash-1.png', type: 'image', name: 'plot#1.png', path: 'figures/plot#1.png' },
      { key: 'hash-2.png', type: 'image', name: 'plot#2.png', path: 'figures/plot#2.png' },
    ]
    expect(findReplyArtifact(names, 'figures/plot%232.png')?.key).toBe('hash-2.png')
    expect(findReplyArtifact([...names, artifacts[2]], 'reports/buri_walkthrough.pdf?v=2#top')?.key).toBe(
      'buri_walkthrough.pdf'
    )
  })
})

describe('ChatMarkdown', () => {
  it('renders headings, tables and GFM formatting', () => {
    const { container } = render(
      <ChatMarkdown
        text={'## Results\n\n| gen | count |\n|---:|---:|\n| 1 | 106 |\n\n**bold**'}
        taskId='task-1'
        artifacts={[]}
        apiBase='/science'
      />
    )
    expect(container.querySelector('h2')?.textContent).toBe('Results')
    expect(container.querySelector('table')).not.toBeNull()
    expect(container.querySelector('strong')?.textContent).toBe('bold')
    expect(container.textContent).not.toContain('| gen |')
  })

  it('resolves relative images and links to their task artifacts', () => {
    render(
      <ChatMarkdown
        text={'![trajectories](figures/buri_trajectories.png)\n\n[report](reports/buri_walkthrough.pdf)'}
        taskId='task-1'
        artifacts={artifacts}
        apiBase='/science'
      />
    )
    const image = screen.getByRole('img', { name: 'trajectories' })
    expect(image.getAttribute('src')).toContain('/science/tasks/task-1/files/buri_trajectories-2.png')
    const link = screen.getByRole('link', { name: 'report' })
    expect(link.getAttribute('href')).toContain('/science/tasks/task-1/files/buri_walkthrough.pdf')
  })

  it('keeps external protocol-relative links and images usable', () => {
    render(
      <ChatMarkdown
        text={'[source](//example.org/paper)\n\n![remote](//cdn.example.org/a.png)'}
        taskId='task-1'
        artifacts={[]}
        apiBase='/science'
      />
    )
    const link = screen.getByRole('link', { name: 'source' })
    expect(link.getAttribute('href')).toBe('//example.org/paper')
    expect(link.getAttribute('target')).toBe('_blank')
    expect(screen.getByRole('img', { name: 'remote' }).getAttribute('src')).toBe(
      '//cdn.example.org/a.png'
    )
  })

  it('does not nest anchors when a Markdown link wraps an image', () => {
    const { container } = render(
      <ChatMarkdown
        text={'[![trajectories](figures/buri_trajectories.png)](https://example.org/report)'}
        taskId='task-1'
        artifacts={artifacts}
        apiBase='/science'
      />
    )
    expect(container.querySelectorAll('a')).toHaveLength(1)
    expect(container.querySelector('a')?.getAttribute('href')).toBe('https://example.org/report')
    const image = screen.getByRole('img', { name: 'trajectories' })
    expect(image.getAttribute('src')).toContain('/science/tasks/task-1/files/buri_trajectories-2.png')
  })

  it('keeps component identity stable when only unrelated props change', () => {
    const { container, rerender } = render(
      <ChatMarkdown
        text={'[report](reports/buri_walkthrough.pdf)'}
        taskId='task-1'
        artifacts={artifacts}
        apiBase='/science'
      />
    )
    const link = container.querySelector('a')
    expect(link).not.toBeNull()
    rerender(
      <ChatMarkdown
        text={'[report](reports/buri_walkthrough.pdf)'}
        taskId='task-1'
        artifacts={artifacts}
        apiBase='/science'
      />
    )
    expect(container.querySelector('a')).toBe(link)
  })

  it('does not link relative files the task did not produce', () => {
    const { container } = render(
      <ChatMarkdown
        text={'[missing](reports/missing.pdf)'}
        taskId='task-1'
        artifacts={artifacts}
        apiBase='/science'
      />
    )
    expect(container.querySelector('a')).toBeNull()
    expect(container.textContent).toContain('missing')
  })
})

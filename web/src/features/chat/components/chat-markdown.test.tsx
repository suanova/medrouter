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

  it('falls back to the basename for older stored artifacts without a path', () => {
    expect(
      findReplyArtifact(
        [{ key: 'plot.png', type: 'image', name: 'plot.png' }],
        'figures/plot.png'
      )?.key
    ).toBe('plot.png')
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

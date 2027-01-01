import { describe, expect, it } from 'vitest'

import type { ChatArtifact } from '../types'
import { selectVisibleArtifacts } from './artifacts'

const file = (path: string, name = path): ChatArtifact => ({
  key: path,
  name,
  path,
  type: 'file',
})

describe('selectVisibleArtifacts', () => {
  it('shows only PPTX files for chat turns', () => {
    const artifacts = [
      file('fonts/NotoSansCJKsc-Regular.otf'),
      file('scripts/create_ppt.py'),
      file('preview/slide-1.png'),
      file('deck/2027-outlook.pptx'),
      file('deck/backup.PPT'),
    ]
    expect(selectVisibleArtifacts(artifacts, 'chat').map((item) => item.path)).toEqual([
      'deck/2027-outlook.pptx',
      'deck/backup.PPT',
    ])
  })

  it('shows only the rendered report entry for science turns', () => {
    const artifacts = [
      file('experiments/E01/results/primary_counts.csv'),
      file('experiments/E01/results/buri_trajectories.png'),
      file('reports/index.qmd'),
      file('reports/_site/artifacts.html'),
      file('reports/_site/index.html'),
    ]
    expect(selectVisibleArtifacts(artifacts, 'science').map((item) => item.path)).toEqual([
      'reports/_site/index.html',
    ])
  })

  it('falls back to the first document deliverable when no Quarto index exists', () => {
    const artifacts = [
      file('experiments/E01/code/run.py'),
      file('reports/report.pdf'),
      file('reports/report.docx'),
    ]
    expect(selectVisibleArtifacts(artifacts, 'science').map((item) => item.path)).toEqual([
      'reports/report.pdf',
    ])
  })

  it('shows no artifact list for science when only intermediate files exist', () => {
    expect(
      selectVisibleArtifacts([file('figures/plot.png'), file('results/data.csv')], 'science')
    ).toEqual([])
  })
})

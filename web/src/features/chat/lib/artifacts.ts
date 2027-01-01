import type { ChatArtifact } from '../types'

export type ArtifactScope = 'chat' | 'science'

function artifactPath(artifact: ChatArtifact): string {
  return (artifact.path || artifact.name || artifact.key || '').replace(/\\/g, '/')
}

/**
 * Pick the deliverables worth listing under a completed turn. Chat only lists
 * the generated PowerPoint file; Science only lists the final report entry
 * (or the first document deliverable when no rendered report exists). Inline
 * reply links and images still resolve against the full artifact list.
 */
export function selectVisibleArtifacts(
  artifacts: ChatArtifact[],
  scope: ArtifactScope
): ChatArtifact[] {
  if (scope === 'chat') {
    return artifacts.filter((artifact) => /\.pptx?$/i.test(artifactPath(artifact)))
  }

  const reportIndex = artifacts.find((artifact) =>
    /(^|\/)reports\/_site\/index\.html$/i.test(artifactPath(artifact))
  )
  if (reportIndex) {
    return [reportIndex]
  }
  const document = artifacts.find((artifact) =>
    /\.(pdf|pptx?|docx|html)$/i.test(artifactPath(artifact))
  )
  return document ? [document] : []
}

import type { Hunk } from '../types'

// Diff shows the hunks Claude Code recorded for an edit.
export default function Diff({ hunks }: { hunks: Hunk[] }) {
  return (
    <div className="diff-card">
      <div className="diff-card-body">
      {hunks.map((hunk, hunkIndex) => {
        return (
          <div key={hunkIndex} className="diff-hunk">
            {hunkIndex > 0 && <div className="diff-gap">⋯</div>}
            {hunk.lines.map((line, lineIndex) => {
              const marker = line[0]
              const kind = marker === '+' ? 'added' : marker === '-' ? 'removed' : 'context'
              return (
                <div key={lineIndex} className={`diff-line diff-${kind}`}>
                  <span className="diff-text">{line}</span>
                </div>
              )
            })}
          </div>
        )
      })}
      </div>
    </div>
  )
}

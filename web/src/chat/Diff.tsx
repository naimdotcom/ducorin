import type { Hunk } from '../types'

// Diff shows the hunks Claude Code recorded for an edit, with old and new line numbers.
export default function Diff({ hunks }: { hunks: Hunk[] }) {
  return (
    <div className="diff">
      {hunks.map((hunk, hunkIndex) => {
        let oldLine = hunk.oldStart
        let newLine = hunk.newStart
        return (
          <div key={hunkIndex} className="diff-hunk">
            {hunkIndex > 0 && <div className="diff-gap">⋯</div>}
            {hunk.lines.map((line, lineIndex) => {
              const marker = line[0]
              const kind = marker === '+' ? 'added' : marker === '-' ? 'removed' : 'context'
              const oldNumber = kind === 'added' ? '' : oldLine++
              const newNumber = kind === 'removed' ? '' : newLine++
              return (
                <div key={lineIndex} className={`diff-line diff-${kind}`}>
                  <span className="diff-number">{oldNumber}</span>
                  <span className="diff-number">{newNumber}</span>
                  <span className="diff-marker">{kind === 'context' ? ' ' : marker}</span>
                  <span className="diff-text">{line.slice(1)}</span>
                </div>
              )
            })}
          </div>
        )
      })}
    </div>
  )
}

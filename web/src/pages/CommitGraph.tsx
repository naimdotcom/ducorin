import { ChevronDown, ChevronRight, GitCommitHorizontal, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { useApi } from '../api'
import { formatAgo } from '../format'
import type { GitCommit, GitLogResponse, GitRef } from '../types'
import CommitDetailSheet from './CommitDetailSheet'

type Props = {
  projectId: string
  repoName: string
  reloadTick: number
}

type OutgoingEdge = {
  toLane: number
  colorLane: number
  straight: boolean
}

type GraphRow = {
  commit: GitCommit
  lane: number
  isHead: boolean
  hasIncoming: boolean
  passThroughLanes: number[]
  incomingMergeLanes: number[]
  outgoingEdges: OutgoingEdge[]
}

const MAX_GRAPH_WIDTH = 132
const LANE_WIDTH = 14
const PADDING_X = 9
const NODE_Y = 20
const CURVE_END_Y = 44

function laneX(lane: number, spacing: number): number {
  return PADDING_X + lane * spacing
}

function laneColor(lane: number): string {
  return `var(--graph-lane-${lane % 5})`
}

function computeGraphRows(commits: GitCommit[]): { rows: GraphRow[]; laneCount: number } {
  const lanes: (string | null)[] = []
  const rows: GraphRow[] = []
  let maxLane = 0

  for (const commit of commits) {
    const matchingCols: number[] = []
    for (let col = 0; col < lanes.length; col++) {
      if (lanes[col] === commit.hash) matchingCols.push(col)
    }

    let commitLane: number
    let hasIncoming = false
    let incomingMergeLanes: number[] = []

    if (matchingCols.length > 0) {
      commitLane = matchingCols[0]
      hasIncoming = true
      incomingMergeLanes = matchingCols.slice(1)
      for (const col of matchingCols) lanes[col] = null
    } else {
      const freeCol = lanes.indexOf(null)
      commitLane = freeCol === -1 ? lanes.length : freeCol
    }

    const passThroughLanes: number[] = []
    for (let col = 0; col < lanes.length; col++) {
      if (lanes[col] !== null) passThroughLanes.push(col)
    }

    const outgoingEdges: OutgoingEdge[] = []
    for (let parentIndex = 0; parentIndex < commit.parents.length; parentIndex++) {
      const parentHash = commit.parents[parentIndex]
      const existingCol = lanes.indexOf(parentHash)

      if (parentIndex === 0) {
        if (existingCol !== -1) {
          outgoingEdges.push({ toLane: existingCol, colorLane: commitLane, straight: false })
        } else {
          lanes[commitLane] = parentHash
          outgoingEdges.push({ toLane: commitLane, colorLane: commitLane, straight: true })
        }
      } else if (existingCol !== -1) {
        outgoingEdges.push({ toLane: existingCol, colorLane: existingCol, straight: false })
      } else {
        const freeCol = lanes.indexOf(null)
        const targetCol = freeCol === -1 ? lanes.length : freeCol
        lanes[targetCol] = parentHash
        outgoingEdges.push({ toLane: targetCol, colorLane: targetCol, straight: false })
      }
    }

    while (lanes.length > 0 && lanes[lanes.length - 1] === null) {
      lanes.pop()
    }

    maxLane = Math.max(
      maxLane,
      commitLane,
      ...passThroughLanes,
      ...incomingMergeLanes,
      ...outgoingEdges.map((edge) => edge.toLane),
    )

    rows.push({
      commit,
      lane: commitLane,
      isHead: commit.refs.some((ref) => ref.kind === 'head'),
      hasIncoming,
      passThroughLanes,
      incomingMergeLanes,
      outgoingEdges,
    })
  }

  return { rows, laneCount: maxLane + 1 }
}

function refChipClass(kind: GitRef['kind']): string {
  switch (kind) {
    case 'head':
      return 'changes-ref-chip is-head'
    case 'branch':
      return 'changes-ref-chip is-branch'
    case 'remote':
      return 'changes-ref-chip is-remote'
    case 'tag':
      return 'changes-ref-chip is-tag'
  }
}

export default function CommitGraph({ projectId, repoName, reloadTick }: Props) {
  const encodedProject = encodeURIComponent(projectId)
  const [expanded, setExpanded] = useState(false)
  const [skip, setSkip] = useState(0)
  const [earlierCommits, setEarlierCommits] = useState<GitCommit[]>([])
  const [prevTick, setPrevTick] = useState(reloadTick)
  const [selectedCommitHash, setSelectedCommitHash] = useState<string | null>(null)

  if (reloadTick !== prevTick) {
    setPrevTick(reloadTick)
    setSkip(0)
    setEarlierCommits([])
  }

  const logUrl = expanded
    ? `/api/projects/${encodedProject}/git/log?repo=${encodeURIComponent(repoName)}&limit=50&skip=${skip}&_r=${reloadTick}`
    : null
  const log = useApi<GitLogResponse>(logUrl)

  const commits = [...earlierCommits, ...(log.data?.commits ?? [])]
  const hasMore = log.data?.hasMore ?? false

  const { rows, laneCount } = computeGraphRows(commits)
  const laneSpacing =
    laneCount > 1
      ? Math.min(LANE_WIDTH, (MAX_GRAPH_WIDTH - 2 * PADDING_X) / (laneCount - 1))
      : LANE_WIDTH
  const svgWidth = Math.min(
    MAX_GRAPH_WIDTH,
    PADDING_X * 2 + Math.max(0, laneCount - 1) * laneSpacing,
  )
  const strokeWidth = laneCount > 14 ? 1.5 : 2
  const headRingRadius = laneCount > 14 ? 5.5 : 6.5
  const countLabel = commits.length > 0 ? `${commits.length}${hasMore ? '+' : ''}` : null

  return (
    <div className="changes-graph">
      <button
        type="button"
        className="changes-graph-toggle"
        aria-expanded={expanded}
        aria-label={`Toggle commit graph${countLabel ? ` (${countLabel})` : ''}`}
        onClick={() => setExpanded((value) => !value)}
      >
        <span className="changes-graph-title">
          <GitCommitHorizontal size={15} strokeWidth={1.75} aria-hidden="true" />
          <span>Graph</span>
          {countLabel && <span className="changes-section-count">{countLabel}</span>}
        </span>
        <span className="changes-chevron" aria-hidden="true">
          {expanded ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
        </span>
      </button>

      {expanded && (
        <div className="changes-graph-body">
          {log.error && <p className="form-error">{log.error.message}</p>}
          {log.loading && commits.length === 0 && <p className="hint changes-sheet-note">Loading commit history…</p>}
          {!log.loading && !log.error && commits.length === 0 && (
            <p className="hint changes-sheet-note">No commits yet.</p>
          )}

          {rows.length > 0 && (
            <ul className="changes-graph-list">
              {rows.map((row) => {
                const { commit } = row
                const nodeX = laneX(row.lane, laneSpacing)
                const nodeColor = laneColor(row.lane)
                const dotRadius = laneCount > 8 ? (row.isHead ? 3 : 3.5) : row.isHead ? 3.5 : 4
                return (
                  <li key={commit.hash} className="changes-graph-item">
                    <button
                      type="button"
                      className="changes-graph-row"
                      onClick={() => setSelectedCommitHash(commit.hash)}
                      aria-label={`View commit ${commit.shortHash}: ${commit.subject}`}
                    >
                      <svg
                        className="changes-graph-svg"
                        width={svgWidth}
                        aria-hidden="true"
                      >
                        {row.passThroughLanes.map((col) => (
                          <line
                            key={`pass-${col}`}
                            x1={laneX(col, laneSpacing)}
                            y1={0}
                            x2={laneX(col, laneSpacing)}
                            y2="100%"
                            stroke={laneColor(col)}
                            strokeWidth={strokeWidth}
                          />
                        ))}

                        {row.hasIncoming && (
                          <line
                            x1={nodeX}
                            y1={0}
                            x2={nodeX}
                            y2={NODE_Y}
                            stroke={nodeColor}
                            strokeWidth={strokeWidth}
                          />
                        )}

                        {row.incomingMergeLanes.map((col) => {
                          const fromX = laneX(col, laneSpacing)
                          const midY = NODE_Y / 2
                          return (
                            <path
                              key={`in-${col}`}
                              d={`M ${fromX} 0 C ${fromX} ${midY}, ${nodeX} ${midY}, ${nodeX} ${NODE_Y}`}
                              fill="none"
                              stroke={laneColor(col)}
                              strokeWidth={strokeWidth}
                            />
                          )
                        })}

                        {row.outgoingEdges.map((edge, edgeIndex) => {
                          const toX = laneX(edge.toLane, laneSpacing)
                          const color = laneColor(edge.colorLane)
                          if (edge.straight) {
                            return (
                              <line
                                key={`out-${edgeIndex}`}
                                x1={nodeX}
                                y1={NODE_Y}
                                x2={toX}
                                y2="100%"
                                stroke={color}
                                strokeWidth={strokeWidth}
                              />
                            )
                          }
                          const midY = (NODE_Y + CURVE_END_Y) / 2
                          return (
                            <g key={`out-${edgeIndex}`}>
                              <path
                                d={`M ${nodeX} ${NODE_Y} C ${nodeX} ${midY}, ${toX} ${midY}, ${toX} ${CURVE_END_Y}`}
                                fill="none"
                                stroke={color}
                                strokeWidth={strokeWidth}
                              />
                              <line
                                x1={toX}
                                y1={CURVE_END_Y}
                                x2={toX}
                                y2="100%"
                                stroke={color}
                                strokeWidth={strokeWidth}
                              />
                            </g>
                          )
                        })}

                        {row.isHead && (
                          <circle
                            cx={nodeX}
                            cy={NODE_Y}
                            r={headRingRadius}
                            fill="var(--surface)"
                            stroke={nodeColor}
                            strokeWidth={strokeWidth}
                          />
                        )}
                        <circle
                          cx={nodeX}
                          cy={NODE_Y}
                          r={dotRadius}
                          fill={nodeColor}
                        />
                      </svg>

                      <div className="changes-graph-content">
                        {commit.refs.length > 0 && (
                          <div className="changes-graph-refs">
                            {commit.refs.map((ref) => (
                              <span key={`${ref.kind}:${ref.name}`} className={refChipClass(ref.kind)}>
                                {ref.name}
                              </span>
                            ))}
                          </div>
                        )}
                        <span className="changes-graph-subject">{commit.subject}</span>
                        <span className="changes-graph-meta">
                          <span className="changes-mono">{commit.shortHash}</span>
                          <span aria-hidden="true">·</span>
                          <span className="changes-graph-meta-author">{commit.author}</span>
                          <span aria-hidden="true">·</span>
                          <span>{formatAgo(commit.date)}</span>
                        </span>
                      </div>
                    </button>
                  </li>
                )
              })}
            </ul>
          )}

          {hasMore && (
            <button
              type="button"
              className="secondary-button changes-load-more"
              disabled={log.loading}
              onClick={() => {
                setEarlierCommits(commits)
                setSkip(commits.length)
              }}
              aria-label="Load more commits"
            >
              {log.loading ? (
                <>
                  <Loader2 size={15} className="changes-spin" aria-hidden="true" />
                  <span>Loading…</span>
                </>
              ) : (
                <span>Load more</span>
              )}
            </button>
          )}
        </div>
      )}

      {selectedCommitHash && (
        <CommitDetailSheet
          projectId={projectId}
          repoName={repoName}
          commitHash={selectedCommitHash}
          onClose={() => setSelectedCommitHash(null)}
        />
      )}
    </div>
  )
}

import { ChevronLeft, Pin, Search as SearchIcon, SearchX } from 'lucide-react'
import { Fragment, useEffect, useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
import AgentBadge from '../components/AgentBadge'
import DrawerButton from '../components/DrawerButton'
import EmptyState from '../components/EmptyState'
import IconLink from '../components/IconLink'
import { ListSkeleton } from '../components/Skeleton'
import { formatAgo } from '../format'
import type { Project } from '../types'
import './search.css'

type SearchResult = {
  project: string
  projectName: string
  session: string
  title: string
  agent: string
  snippet: string
  lastActive: string
  pinned?: boolean
  archived?: boolean
}

const debounceMs = 250

function highlightSnippet(text: string, query: string) {
  const trimmed = query.trim()
  if (!trimmed) return text
  const lowerText = text.toLowerCase()
  const lowerQuery = trimmed.toLowerCase()
  const parts: (string | { match: string; key: number })[] = []
  let cursor = 0
  let key = 0

  while (cursor < text.length) {
    const idx = lowerText.indexOf(lowerQuery, cursor)
    if (idx === -1) {
      parts.push(text.slice(cursor))
      break
    }
    if (idx > cursor) parts.push(text.slice(cursor, idx))
    parts.push({ match: text.slice(idx, idx + trimmed.length), key: key++ })
    cursor = idx + trimmed.length
  }

  return parts.map((part, i) =>
    typeof part === 'string' ? (
      <Fragment key={i}>{part}</Fragment>
    ) : (
      <mark key={`m-${part.key}`} className="search-mark">
        {part.match}
      </mark>
    ),
  )
}

export default function Search({ projectId }: { projectId?: string }) {
  const [query, setQuery] = useState('')
  const [debouncedQuery, setDebouncedQuery] = useState('')
  const [scope, setScope] = useState<'all' | 'project'>(projectId ? 'project' : 'all')
  const projects = useApi<Project[]>(projectId ? '/api/projects' : null)
  const projectName = projects.data?.find((each) => each.id === projectId)?.name

  useEffect(() => {
    const trimmed = query.trim()
    if (!trimmed) return
    const timer = window.setTimeout(() => setDebouncedQuery(trimmed), debounceMs)
    return () => window.clearTimeout(timer)
  }, [query])

  // An emptied box shows no results, even though the last search is still remembered.
  const search = query.trim() ? debouncedQuery : ''
  const scopedProject = projectId && scope === 'project' ? projectId : undefined
  const searchUrl = search
    ? scopedProject
      ? `/api/search?q=${encodeURIComponent(search)}&project=${encodeURIComponent(scopedProject)}`
      : `/api/search?q=${encodeURIComponent(search)}`
    : null
  const results = useApi<SearchResult[]>(searchUrl)

  const backHref = projectId ? `/p/${encodeURIComponent(projectId)}` : '/'
  const backLabel = projectId ? (projectName ?? 'Project') : 'Projects'
  const placeholder = scopedProject
    ? projectName
      ? `Search ${projectName}…`
      : 'Search this project…'
    : 'Search projects, titles, or messages…'
  const emptyHint = scopedProject
    ? projectName
      ? `Search chat titles and messages in ${projectName}.`
      : 'Search chat titles and messages in this project.'
    : 'Search across project names, chat titles, and messages.'

  return (
    <main className="page search-page">
      <header className="search-topbar">
        <DrawerButton />
        <IconLink href={backHref} label={backLabel}>
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <div className="search-field">
          <SearchIcon size={18} strokeWidth={1.8} className="search-field-icon" aria-hidden="true" />
          <input
            type="search"
            className="search-input"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={placeholder}
            aria-label="Search chats"
            autoFocus
          />
        </div>
      </header>

      {projectId && (
        <div className="search-scope-wrap">
          <div className="search-segmented" role="tablist" aria-label="Search scope">
            <button
              type="button"
              role="tab"
              aria-selected={scope === 'all'}
              className={`search-segment${scope === 'all' ? ' is-active' : ''}`}
              onClick={() => setScope('all')}
            >
              All projects
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={scope === 'project'}
              className={`search-segment${scope === 'project' ? ' is-active' : ''}`}
              onClick={() => setScope('project')}
            >
              {projectName ?? 'This project'}
            </button>
          </div>
        </div>
      )}

      {!search && <p className="hint search-empty-hint">{emptyHint}</p>}
      {results.loading && (
        <div className="search-state-pad">
          <ListSkeleton count={3} />
        </div>
      )}
      {results.error && <p className="form-error search-state-pad">{results.error.message}</p>}
      {search && !results.loading && results.data?.length === 0 && (
        <div className="search-state-pad">
          <EmptyState
            icon={<SearchX size={22} strokeWidth={1.75} />}
            description={`No chats matched “${search}”.`}
            action={
              <button type="button" className="secondary-button" onClick={() => setQuery('')}>
                Clear search
              </button>
            }
          />
        </div>
      )}

      {search && !results.loading && results.data && results.data.length > 0 && (
        <div className="search-count">
          {results.data.length} {results.data.length === 1 ? 'result' : 'results'}
        </div>
      )}

      <ul className="search-results">
        {results.data?.map((result) => (
          <li key={`${result.project}/${result.session}`}>
            <Link
              className="search-result-row"
              href={`/p/${encodeURIComponent(result.project)}/s/${encodeURIComponent(result.session)}`}
            >
              <div className="search-result-top">
                <strong className="search-result-title clamp-2">
                  {result.pinned && <Pin size={14} strokeWidth={2} className="pin-icon" aria-label="Pinned" />}
                  {result.title}
                </strong>
                {result.archived && <span className="source-badge">Archived</span>}
              </div>
              <div className="search-result-meta">
                <AgentBadge agent={result.agent} />
                {result.projectName} · {formatAgo(result.lastActive)}
              </div>
              {result.snippet && (
                <div className="search-snippet clamp-2">
                  {highlightSnippet(result.snippet, search)}
                </div>
              )}
            </Link>
          </li>
        ))}
      </ul>
    </main>
  )
}

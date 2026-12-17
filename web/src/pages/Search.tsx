import { ChevronLeft, Pin, Search as SearchIcon, SearchX } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link } from 'wouter'
import { useApi } from '../api'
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
  snippet: string
  lastActive: string
  pinned?: boolean
  archived?: boolean
}

const debounceMs = 250

export default function Search({ projectId }: { projectId?: string }) {
  const [query, setQuery] = useState('')
  const [debouncedQuery, setDebouncedQuery] = useState('')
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
  const searchUrl = search
    ? projectId
      ? `/api/search?q=${encodeURIComponent(search)}&project=${encodeURIComponent(projectId)}`
      : `/api/search?q=${encodeURIComponent(search)}`
    : null
  const results = useApi<SearchResult[]>(searchUrl)

  const backHref = projectId ? `/p/${encodeURIComponent(projectId)}` : '/'
  const backLabel = projectId ? (projectName ?? 'Project') : 'Projects'
  const heading = projectId ? (projectName ? `Search ${projectName}` : 'Search project') : 'Search'
  const placeholder = projectId
    ? projectName
      ? `Search ${projectName} titles or messages…`
      : 'Search chat titles or messages…'
    : 'Search projects, titles, or messages…'
  const emptyHint = projectId
    ? projectName
      ? `Search chat titles and messages in ${projectName}.`
      : 'Search chat titles and messages in this project.'
    : 'Search across project names, chat titles, and messages.'

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href={backHref} label={backLabel}>
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1 className="truncate">{heading}</h1>
      </header>
      <div className="search-field">
        <SearchIcon size={18} strokeWidth={1.75} className="search-field-icon" aria-hidden="true" />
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
      {!search && <p className="hint">{emptyHint}</p>}
      {results.loading && <ListSkeleton count={3} />}
      {results.error && <p className="form-error">{results.error.message}</p>}
      {search && !results.loading && results.data?.length === 0 && (
        <EmptyState
          icon={<SearchX size={22} strokeWidth={1.75} />}
          description={`No chats matched “${search}”.`}
          action={
            <button type="button" className="secondary-button" onClick={() => setQuery('')}>
              Clear search
            </button>
          }
        />
      )}
      <ul className="list">
        {results.data?.map((result) => (
          <li key={`${result.project}/${result.session}`}>
            <Link
              className="list-row search-result"
              href={`/p/${encodeURIComponent(result.project)}/s/${encodeURIComponent(result.session)}`}
            >
              <div className="list-main">
                <strong className="clamp-2 search-result-title">
                  {result.pinned && <Pin size={14} strokeWidth={2} className="pin-icon" aria-label="Pinned" />}
                  {result.title}
                </strong>
                {!projectId && <span className="hint truncate">{result.projectName}</span>}
                {result.snippet && <span className="search-snippet clamp-2">{result.snippet}</span>}
              </div>
              <div className="list-side">
                <span>{formatAgo(result.lastActive)}</span>
                {result.archived && <span className="source-badge">Archived</span>}
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </main>
  )
}

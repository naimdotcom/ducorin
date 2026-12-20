import { Pin, Search as SearchIcon, SearchX, X } from 'lucide-react'
import { Fragment, useEffect, useState } from 'react'
import { Link, useLocation } from 'wouter'
import { useApi } from '../api'
import { useAgentName } from '../chat/useAgent'
import AgentBadge from '../components/AgentBadge'
import EmptyState from '../components/EmptyState'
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

type KindFilter = 'both' | 'chats' | 'messages'

const debounceMs = 250

function highlightMatches(text: string, query: string) {
  const terms = query
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .map((term) => term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  if (terms.length === 0) return text
  const pattern = new RegExp(`(${terms.join('|')})`, 'gi')
  const parts = text.split(pattern)
  return parts.map((part, index) =>
    index % 2 === 1 ? (
      <mark key={index} className="search-mark">
        {part}
      </mark>
    ) : (
      <Fragment key={index}>{part}</Fragment>
    ),
  )
}

export default function Search({ projectId }: { projectId?: string }) {
  const [, navigate] = useLocation()
  const [query, setQuery] = useState('')
  const [debouncedQuery, setDebouncedQuery] = useState('')
  const [scope, setScope] = useState<'all' | 'project'>(projectId ? 'project' : 'all')
  const [kind, setKind] = useState<KindFilter>('both')
  const projects = useApi<Project[]>(projectId ? '/api/projects' : null)
  const nameOf = useAgentName()
  const projectName = projects.data?.find((each) => each.id === projectId)?.name

  useEffect(() => {
    const trimmed = query.trim()
    if (!trimmed) return
    const timer = window.setTimeout(() => setDebouncedQuery(trimmed), debounceMs)
    return () => window.clearTimeout(timer)
  }, [query])

  const search = query.trim() ? debouncedQuery : ''
  const scopedProject = projectId && scope === 'project' ? projectId : undefined
  const searchUrl = search
    ? scopedProject
      ? `/api/search?q=${encodeURIComponent(search)}&project=${encodeURIComponent(scopedProject)}`
      : `/api/search?q=${encodeURIComponent(search)}`
    : null
  const results = useApi<SearchResult[]>(searchUrl)

  const cancelHref = projectId ? `/p/${encodeURIComponent(projectId)}` : '/you'
  const placeholder = scopedProject
    ? projectName
      ? `Search ${projectName}`
      : 'Search this project'
    : 'Search chats and messages'
  const emptyHint = scopedProject
    ? projectName
      ? `Search chat titles and messages in ${projectName}.`
      : 'Search chat titles and messages in this project.'
    : 'Search across project names, chat titles, and messages.'

  const allResults = results.data ?? []
  const messageResults = allResults.filter((result) => result.snippet.trim() !== '')
  const showChats = (kind === 'both' || kind === 'chats') && allResults.length > 0
  const showMessages = (kind === 'both' || kind === 'messages') && messageResults.length > 0

  return (
    <main className="page search-page">
      <header className="search-topbar">
        <div className="search-input-wrap">
          <SearchIcon size={17} strokeWidth={1.9} className="search-field-icon" aria-hidden="true" />
          <input
            type="search"
            className="search-input"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={placeholder}
            aria-label="Search chats and messages"
            autoFocus
          />
          {query && (
            <button
              type="button"
              className="search-clear-btn"
              aria-label="Clear search"
              onClick={() => setQuery('')}
            >
              <X size={15} strokeWidth={2.2} aria-hidden="true" />
            </button>
          )}
        </div>
        <button
          type="button"
          className="search-cancel-btn"
          onClick={() => navigate(cancelHref)}
        >
          Cancel
        </button>
      </header>

      <div className="chips-row search-chips" role="tablist" aria-label="Search filters">
        <button
          type="button"
          role="tab"
          aria-selected={scope === 'all'}
          className={`chip${scope === 'all' ? ' is-active' : ''}`}
          onClick={() => setScope('all')}
        >
          All projects
        </button>
        {projectId && (
          <button
            type="button"
            role="tab"
            aria-selected={scope === 'project'}
            className={`chip${scope === 'project' ? ' is-active' : ''}`}
            onClick={() => setScope('project')}
          >
            {projectName ?? 'This project'}
          </button>
        )}
        <button
          type="button"
          role="tab"
          aria-selected={kind === 'chats'}
          className={`chip${kind === 'chats' ? ' is-active' : ''}`}
          onClick={() => setKind((current) => (current === 'chats' ? 'both' : 'chats'))}
        >
          Chats
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={kind === 'messages'}
          className={`chip${kind === 'messages' ? ' is-active' : ''}`}
          onClick={() => setKind((current) => (current === 'messages' ? 'both' : 'messages'))}
        >
          Messages
        </button>
      </div>

      {!search && <p className="hint search-empty-hint">{emptyHint}</p>}
      {results.loading && (
        <div className="search-state-pad">
          <ListSkeleton count={3} />
        </div>
      )}
      {results.error && <p className="form-error search-state-pad">{results.error.message}</p>}
      {search && !results.loading && results.data && (allResults.length === 0 || (kind === 'messages' && messageResults.length === 0)) && (
        <div className="search-state-pad">
          <EmptyState
            icon={<SearchX size={22} strokeWidth={1.75} />}
            description={
              kind === 'messages' && allResults.length > 0
                ? `No message snippets matched “${search}”.`
                : `No chats matched “${search}”.`
            }
            action={
              <button
                type="button"
                className="btn btn-secondary"
                onClick={() => (kind === 'messages' && allResults.length > 0 ? setKind('both') : setQuery(''))}
              >
                {kind === 'messages' && allResults.length > 0 ? 'Show all matches' : 'Clear search'}
              </button>
            }
          />
        </div>
      )}

      {showChats && (
        <section aria-label="Matching chats">
          <div className="section-label">Chats</div>
          <ul className="ui-list">
            {allResults.map((result) => (
              <li key={`chat-${result.project}/${result.session}`}>
                <Link
                  className="ui-row"
                  href={`/p/${encodeURIComponent(result.project)}/s/${encodeURIComponent(result.session)}`}
                >
                  <AgentBadge agent={result.agent} size={30} />
                  <div className="ui-row-main">
                    <div className="ui-row-title search-row-title">
                      {result.pinned && <Pin size={13} strokeWidth={2} className="pin-icon" aria-label="Pinned" />}
                      <span className="truncate">{highlightMatches(result.title, search)}</span>
                      {result.archived && <span className="source-badge">Archived</span>}
                    </div>
                    <div className="ui-row-sub">
                      {result.projectName} · {formatAgo(result.lastActive)}
                    </div>
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      {showMessages && (
        <section aria-label="Matching messages">
          <div className="section-label">Messages</div>
          <ul className="ui-list search-messages-list">
            {messageResults.map((result) => (
              <li key={`msg-${result.project}/${result.session}`}>
                <Link
                  className="ui-row ui-row-flush search-message-row"
                  href={`/p/${encodeURIComponent(result.project)}/s/${encodeURIComponent(result.session)}`}
                >
                  <div className="ui-row-main">
                    <div className="search-message-snippet clamp-2">
                      “{highlightMatches(result.snippet, search)}”
                    </div>
                    <div className="ui-row-sub">
                      {result.title} · {nameOf(result.agent)}
                    </div>
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
    </main>
  )
}

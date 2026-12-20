import { Bookmark, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { apiDelete, apiPost, apiPut, errorMessage, useApi } from '../api'
import EmptyState from '../components/EmptyState'
import { ListSkeleton } from '../components/Skeleton'
import './prompts.css'
import Sheet from './Sheet'

export type SavedPrompt = {
  id: number
  title: string
  body: string
  createdAt: string
  updatedAt: string
}

type Mode =
  | { kind: 'list' }
  | { kind: 'form'; id?: number; title: string; body: string; saving: boolean }

type Props = {
  draft: string
  initialCreate?: boolean
  onInsert: (body: string) => void
  onClose: () => void
}

export default function PromptsSheet({ draft, initialCreate = false, onInsert, onClose }: Props) {
  const prompts = useApi<SavedPrompt[]>('/api/prompts')
  const [mode, setMode] = useState<Mode>(() =>
    initialCreate ? { kind: 'form', title: '', body: draft, saving: false } : { kind: 'list' },
  )
  const [error, setError] = useState<string>()
  const [deletingId, setDeletingId] = useState<number>()

  const openCreate = (initialBody: string) => {
    setError(undefined)
    setMode({ kind: 'form', title: '', body: initialBody, saving: false })
  }

  const openEdit = (prompt: SavedPrompt) => {
    setError(undefined)
    setMode({ kind: 'form', id: prompt.id, title: prompt.title, body: prompt.body, saving: false })
  }

  const saveForm = async (event: FormEvent) => {
    event.preventDefault()
    if (mode.kind !== 'form' || mode.saving) return
    setError(undefined)
    setMode({ ...mode, saving: true })
    try {
      const payload = { title: mode.title, body: mode.body }
      if (mode.id !== undefined) {
        await apiPut(`/api/prompts/${mode.id}`, payload)
      } else {
        await apiPost('/api/prompts', payload)
      }
      prompts.reload()
      setMode({ kind: 'list' })
    } catch (caught) {
      setError(errorMessage(caught))
      setMode((current) => (current.kind === 'form' ? { ...current, saving: false } : current))
    }
  }

  const removePrompt = async (prompt: SavedPrompt) => {
    if (deletingId !== undefined) return
    setError(undefined)
    setDeletingId(prompt.id)
    try {
      await apiDelete(`/api/prompts/${prompt.id}`)
      prompts.reload()
    } catch (caught) {
      setError(errorMessage(caught))
    } finally {
      setDeletingId(undefined)
    }
  }

  const title = mode.kind === 'form' ? (mode.id !== undefined ? 'Edit prompt' : 'Save prompt') : 'Saved prompts'

  return (
    <Sheet title={title} onClose={onClose}>
      {error && <p className="sheet-note form-error">{error}</p>}
      {mode.kind === 'form' ? (
        <form className="prompt-form" onSubmit={saveForm}>
          <input
            type="text"
            className="prompt-input"
            value={mode.title}
            onChange={(event) => setMode({ ...mode, title: event.target.value })}
            placeholder="Prompt name"
            aria-label="Prompt name"
            autoFocus
          />
          <textarea
            className="prompt-textarea"
            rows={5}
            value={mode.body}
            onChange={(event) => setMode({ ...mode, body: event.target.value })}
            placeholder="Prompt text"
            aria-label="Prompt text"
          />
          <div className="prompt-form-actions">
            <button
              type="button"
              className="secondary-button"
              onClick={() => {
                setError(undefined)
                setMode({ kind: 'list' })
              }}
              disabled={mode.saving}
            >
              Cancel
            </button>
            <button type="submit" className="prompt-save-button" disabled={mode.saving}>
              {mode.saving ? 'Saving…' : 'Save'}
            </button>
          </div>
        </form>
      ) : (
        <>
          <div className="prompts-actions">
            {draft.trim() !== '' && (
              <button type="button" className="secondary-button" onClick={() => openCreate(draft)}>
                <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
                Save current draft
              </button>
            )}
            <button type="button" className="secondary-button" onClick={() => openCreate('')}>
              <Plus size={16} strokeWidth={1.75} aria-hidden="true" />
              New prompt
            </button>
          </div>
          {prompts.loading && !prompts.data && <ListSkeleton count={2} />}
          {prompts.error && <p className="sheet-note form-error">{prompts.error.message}</p>}
          {prompts.data?.length === 0 && (
            <EmptyState
              compact
              icon={<Bookmark size={20} strokeWidth={1.75} />}
              description="Save reusable instructions here to insert them with one tap."
              action={
                <button type="button" className="secondary-button" onClick={() => openCreate(draft)}>
                  Create a prompt
                </button>
              }
            />
          )}
          <div className="prompts-list">
            {prompts.data?.map((prompt) => (
              <div className="prompt-row" key={prompt.id}>
                <button
                  type="button"
                  className="prompt-pick"
                  onClick={() => {
                    onInsert(prompt.body)
                    onClose()
                  }}
                >
                  <span className="prompt-title">{prompt.title}</span>
                  <span className="prompt-body">{prompt.body}</span>
                </button>
                <div className="prompt-row-actions">
                  <button
                    type="button"
                    className="prompt-icon-button"
                    onClick={() => openEdit(prompt)}
                    aria-label={`Edit ${prompt.title}`}
                    title="Edit"
                  >
                    <Pencil size={16} strokeWidth={1.75} aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    className="prompt-icon-button prompt-delete"
                    onClick={() => removePrompt(prompt)}
                    disabled={deletingId === prompt.id}
                    aria-label={`Delete ${prompt.title}`}
                    title="Delete"
                  >
                    <Trash2 size={16} strokeWidth={1.75} aria-hidden="true" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        </>
      )}
    </Sheet>
  )
}

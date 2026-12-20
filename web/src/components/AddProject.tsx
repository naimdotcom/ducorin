import { FolderPlus } from 'lucide-react'
import { useState } from 'react'
import { useLocation } from 'wouter'
import { apiPost, errorMessage, useApi } from '../api'
import Sheet, { SheetOption } from '../chat/Sheet'
import '../chat/chat.css'
import type { FolderList } from '../types'

type Picker = { kind: 'closed' } | { kind: 'browsing'; path: string; error?: string } | { kind: 'adding'; path: string }

type AddProjectProps = {
  label?: string
  variant?: 'button' | 'link'
}

export default function AddProject({ label = 'Add folder', variant = 'button' }: AddProjectProps) {
  const [picker, setPicker] = useState<Picker>({ kind: 'closed' })
  const folders = useApi<FolderList>(picker.kind === 'closed' ? null : `/api/folders?path=${encodeURIComponent(picker.path)}`)
  const [, navigate] = useLocation()

  const open = (path: string) => setPicker({ kind: 'browsing', path })

  const add = async (path: string) => {
    setPicker({ kind: 'adding', path })
    try {
      const added = await apiPost<{ projectId: string }>('/api/projects', { path })
      navigate(`/p/${encodeURIComponent(added.projectId)}`)
    } catch (caught) {
      setPicker({ kind: 'browsing', path, error: errorMessage(caught) })
    }
  }

  const list = folders.data
  return (
    <>
      {variant === 'link' ? (
        <button type="button" className="section-label-action" onClick={() => open('')}>
          {label}
        </button>
      ) : (
        <button type="button" className="btn btn-secondary btn-block add-project-button" onClick={() => open('')}>
          <FolderPlus size={18} strokeWidth={1.8} aria-hidden="true" />
          {label}
        </button>
      )}
      {picker.kind !== 'closed' && (
        <Sheet title="Add folder" tall onClose={() => setPicker({ kind: 'closed' })}>
          {picker.kind === 'browsing' && picker.error && <p className="sheet-note form-error">{picker.error}</p>}
          {folders.error && <p className="sheet-note form-error">{folders.error.message}</p>}
          {folders.loading && !list && <p className="sheet-note">Loading folders…</p>}
          {list?.path && (
            <>
              <p className="sheet-note">{list.path}</p>
              <SheetOption label="Use this folder" disabled={picker.kind === 'adding'} onClick={() => add(list.path)} />
              <SheetOption label="Back" onClick={() => open(list.parent)} />
            </>
          )}
          {list?.folders.map((folder) => (
            <SheetOption
              key={folder.path}
              label={folder.name}
              description={list.path ? undefined : folder.path}
              onClick={() => open(folder.path)}
            />
          ))}
        </Sheet>
      )}
    </>
  )
}

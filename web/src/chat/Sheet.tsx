import { useEffect, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

type Props = { title: string; onClose: () => void; tall?: boolean; children: ReactNode }

// A panel that slides up from the bottom of the screen, the phone's version of a popup menu.
export default function Sheet({ title, onClose, tall, children }: Props) {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [onClose])

  return createPortal(
    <div className="sheet-backdrop" onClick={onClose}>
      <div
        className={`sheet${tall ? ' sheet-tall' : ''}`}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(event) => event.stopPropagation()}
      >
        <div className="sheet-handle" aria-hidden="true" />
        <div className="sheet-header">
          <h2 className="sheet-title">{title}</h2>
          <button type="button" className="sheet-close" onClick={onClose} aria-label="Close">
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18" /></svg>
          </button>
        </div>
        <div className="sheet-body">{children}</div>
      </div>
    </div>,
    document.body,
  )
}

type OptionProps = {
  label: string
  description?: string
  selected?: boolean
  disabled?: boolean
  onClick: () => void
}

export function SheetOption({ label, description, selected, disabled, onClick }: OptionProps) {
  return (
    <button type="button" className={`sheet-option${selected ? ' sheet-option-selected' : ''}`} onClick={onClick} disabled={disabled}>
      <span className="sheet-option-text">
        <span className="sheet-option-label">{label}</span>
        {description && <span className="sheet-option-description">{description}</span>}
      </span>
      {selected && <span className="sheet-option-check">✓</span>}
    </button>
  )
}

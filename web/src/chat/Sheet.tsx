import { Check, X } from 'lucide-react'
import { useEffect, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

type Props = { title: string; onClose: () => void; tall?: boolean; footer?: ReactNode; children: ReactNode }

// A panel that slides up from the bottom of the screen, the phone's version of a popup menu.
export default function Sheet({ title, onClose, tall, footer, children }: Props) {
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
        <div className="sheet-top">
          <div className="sheet-handle" aria-hidden="true" />
          <div className="sheet-header">
            <h2 className="sheet-title">{title}</h2>
            <button type="button" className="sheet-close" onClick={onClose} aria-label="Close">
              <X size={22} strokeWidth={1.8} aria-hidden="true" />
            </button>
          </div>
        </div>
        <div className="sheet-body">{children}</div>
        {footer && <div className="sheet-footer">{footer}</div>}
      </div>
    </div>,
    document.body,
  )
}

type OptionProps = {
  label: string
  badge?: string
  description?: string
  selected?: boolean
  disabled?: boolean
  onClick: () => void
}

export function SheetOption({ label, badge, description, selected, disabled, onClick }: OptionProps) {
  return (
    <button type="button" className={`sheet-option${selected ? ' sheet-option-selected' : ''}`} onClick={onClick} disabled={disabled}>
      <span className="sheet-option-text">
        <span className="sheet-option-label">
          {label}
          {badge && <span className="sheet-option-badge"> · {badge}</span>}
        </span>
        {description && <span className="sheet-option-description">{description}</span>}
      </span>
      <span className={`sheet-option-check${selected ? ' sheet-option-check-selected' : ''}`} aria-hidden="true">
        {selected && <Check size={14} strokeWidth={2.8} />}
      </span>
    </button>
  )
}

import { lazy, Suspense, useId } from 'react'
import Sheet from '../chat/Sheet'

const Markdown = lazy(() => import('../chat/Markdown'))

type PlanViewProps = {
  plan: string
  changes: string
  onChangesChange: (value: string) => void
  open: boolean
  onOpenChange: (open: boolean) => void
  sending: boolean
  error?: string
  onApprove: () => void
  onSendChanges: () => void
}

type PlanChangesFormProps = {
  changes: string
  onChangesChange: (value: string) => void
  sending: boolean
  error?: string
  onApprove?: () => void
  onSendChanges: () => void
}

function PlanChangesForm({ changes, onChangesChange, sending, error, onApprove, onSendChanges }: PlanChangesFormProps) {
  const textareaId = useId()
  const empty = changes.trim() === ''

  return (
    <form
      className="plan-changes"
      onSubmit={(event) => {
        event.preventDefault()
        if (!empty && !sending) onSendChanges()
      }}
    >
      <label className="plan-changes-label" htmlFor={textareaId}>
        Want changes to this plan?
      </label>
      <textarea
        id={textareaId}
        rows={3}
        placeholder="Describe the changes you want…"
        value={changes}
        onChange={(event) => onChangesChange(event.target.value)}
      />
      {error && <p className="form-error">{error}</p>}
      <div className="permission-actions">
        {onApprove && (
          <button type="button" className="primary-button" disabled={sending} onClick={onApprove}>
            Yes
          </button>
        )}
        <button type="submit" className={onApprove ? 'secondary-button' : 'primary-button'} disabled={sending || empty}>
          Send changes to Claude
        </button>
      </div>
    </form>
  )
}

export default function PlanView({
  plan,
  changes,
  onChangesChange,
  open,
  onOpenChange,
  sending,
  error,
  onApprove,
  onSendChanges,
}: PlanViewProps) {
  return (
    <>
      <div className="plan-preview">
        <Suspense fallback={<div className="plan-text-fallback">{plan}</div>}>
          <Markdown text={plan} />
        </Suspense>
        <div className="plan-preview-fade" aria-hidden="true" />
      </div>
      <button type="button" className="secondary-button plan-read-button" onClick={() => onOpenChange(true)}>
        Read full plan
      </button>
      <PlanChangesForm changes={changes} onChangesChange={onChangesChange} sending={sending} onSendChanges={onSendChanges} />
      {open && (
        <Sheet title="Plan" tall onClose={() => onOpenChange(false)}>
          <div className="plan-full">
            <div className="plan-full-markdown">
              <Suspense fallback={<div className="plan-text-fallback">{plan}</div>}>
                <Markdown text={plan} />
              </Suspense>
            </div>
            <PlanChangesForm
              changes={changes}
              onChangesChange={onChangesChange}
              sending={sending}
              error={error}
              onApprove={onApprove}
              onSendChanges={onSendChanges}
            />
          </div>
        </Sheet>
      )}
    </>
  )
}

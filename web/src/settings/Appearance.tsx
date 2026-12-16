import { Check } from 'lucide-react'
import { resolveTheme, themeChoices, type ThemeChoice } from '../theme'

export default function Appearance({ theme }: { theme: [ThemeChoice, (choice: ThemeChoice) => void] }) {
  const [choice, choose] = theme
  return (
    <section className="card">
      <h2>Theme</h2>
      <div className="theme-preview" aria-hidden="true">
        <div className="preview-line preview-removed">
          <span>1</span>
          <span>-</span>
          <span>{'console.log("Hello, World!")'}</span>
        </div>
        <div className="preview-line preview-added">
          <span>1</span>
          <span>+</span>
          <span>{'console.log("Hello, Claude!")'}</span>
        </div>
        <div className="theme-swatches">
          <span style={{ background: 'var(--accent)' }} />
          <span style={{ background: 'var(--permission)' }} />
          <span style={{ background: 'var(--ok)' }} />
          <span style={{ background: 'var(--error)' }} />
          <span style={{ background: 'var(--warning)' }} />
        </div>
      </div>
      <div className="theme-grid" role="radiogroup" aria-label="Theme">
        {themeChoices.map((option) => {
          const selected = choice === option.id
          const previewTheme = option.id === 'auto' ? resolveTheme('auto') : option.id
          return (
            <label key={option.id} className={`theme-card${selected ? ' theme-card-selected' : ''}`} data-theme={previewTheme}>
              <input className="sr-only" type="radio" name="theme" checked={selected} onChange={() => choose(option.id)} />
              <span className="theme-card-top">
                <span className="theme-card-dots" aria-hidden="true">
                  <span style={{ background: 'var(--accent)' }} />
                  <span style={{ background: 'var(--permission)' }} />
                  <span style={{ background: 'var(--ok)' }} />
                  <span style={{ background: 'var(--error)' }} />
                </span>
                {selected && <Check size={15} strokeWidth={2.5} className="theme-card-check" aria-hidden="true" />}
              </span>
              <span className="theme-card-name">{option.label}</span>
            </label>
          )
        })}
      </div>
      <p className="hint">Saved on this device only.</p>
    </section>
  )
}

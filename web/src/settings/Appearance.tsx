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
          <span className="swatch-accent" />
          <span className="swatch-permission" />
          <span className="swatch-ok" />
          <span className="swatch-error" />
          <span className="swatch-warning" />
        </div>
      </div>
      <div className="theme-grid" role="radiogroup" aria-label="Theme">
        {[...themeChoices].sort((a, b) => {
          const order = ['light', 'dark', 'auto']
          return (order.indexOf(a.id) < 0 ? 3 : order.indexOf(a.id)) - (order.indexOf(b.id) < 0 ? 3 : order.indexOf(b.id))
        }).map((option) => {
          const selected = choice === option.id
          const previewTheme = option.id === 'auto' ? resolveTheme('auto') : option.id
          return (
            <label key={option.id} className={`theme-card${['light', 'dark', 'auto'].includes(option.id) ? ' theme-card-primary' : ''}${selected ? ' theme-card-selected' : ''}`} data-theme={previewTheme}>
              <input className="sr-only" type="radio" name="theme" checked={selected} onChange={() => choose(option.id)} />
              <span className="theme-card-top">
                <span className="theme-card-dots" aria-hidden="true">
                  <span className="swatch-accent" />
                  <span className="swatch-permission" />
                  <span className="swatch-ok" />
                  <span className="swatch-error" />
                </span>
                {selected && <Check size={15} strokeWidth={2.5} className="theme-card-check" aria-hidden="true" />}
              </span>
              <span className="theme-card-name">{option.id === 'light' ? 'Light' : option.id === 'dark' ? 'Dark' : option.id === 'auto' ? 'System' : option.label}</span>
            </label>
          )
        })}
      </div>
      <p className="hint">Saved on this device only.</p>
    </section>
  )
}

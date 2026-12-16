import { themeChoices, type ThemeChoice } from '../theme'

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
      <div className="choice-list" role="radiogroup">
        {themeChoices.map((option) => (
          <label key={option.id} className="choice">
            <input type="radio" name="theme" checked={choice === option.id} onChange={() => choose(option.id)} />
            {option.label}
          </label>
        ))}
      </div>
      <p className="hint">Saved on this device only.</p>
    </section>
  )
}

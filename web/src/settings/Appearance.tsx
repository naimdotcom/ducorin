import { Check } from 'lucide-react'
import { resolveTheme, themeChoices, type ThemeChoice } from '../theme'

const primaryOrder: ThemeChoice[] = ['ember-light', 'ember-dark', 'auto']
const primaryLabels: Partial<Record<ThemeChoice, string>> = {
  'ember-light': 'Light',
  'ember-dark': 'Dark',
  auto: 'System',
}

export default function Appearance({ theme }: { theme: [ThemeChoice, (choice: ThemeChoice) => void] }) {
  const [choice, choose] = theme
  const primaryChoices = primaryOrder
    .map((id) => themeChoices.find((option) => option.id === id))
    .filter((option): option is (typeof themeChoices)[number] => Boolean(option))
  const extraChoices = themeChoices.filter((option) => !primaryOrder.includes(option.id))

  return (
    <div className="settings-appearance">
      <div className="segmented settings-theme-segmented" role="radiogroup" aria-label="Theme">
        {primaryChoices.map((option) => {
          const selected = choice === option.id
          const label = primaryLabels[option.id]
          return (
            <label
              key={option.id}
              className={`segmented-item settings-theme-option${selected ? ' is-active' : ''}`}
            >
              <input
                className="sr-only"
                type="radio"
                name="theme"
                checked={selected}
                onChange={() => choose(option.id)}
              />
              <span>{label}</span>
            </label>
          )
        })}
      </div>

      {extraChoices.length > 0 && (
        <details className="theme-more">
          <summary className="theme-more-summary">
            <span>More themes</span>
            {!primaryOrder.includes(choice) && (
              <span className="theme-more-active">
                {themeChoices.find((option) => option.id === choice)?.label}
              </span>
            )}
          </summary>
          <div className="theme-extra-grid" role="radiogroup" aria-label="Additional themes">
            {extraChoices.map((option) => {
              const selected = choice === option.id
              const previewTheme = option.id === 'auto' ? resolveTheme('auto') : option.id
              return (
                <label
                  key={option.id}
                  className={`theme-extra-item${selected ? ' is-selected' : ''}`}
                  data-theme={previewTheme}
                >
                  <input
                    className="sr-only"
                    type="radio"
                    name="theme"
                    checked={selected}
                    onChange={() => choose(option.id)}
                  />
                  <span>{option.label}</span>
                  {selected && <Check size={14} strokeWidth={2.5} aria-hidden="true" />}
                </label>
              )
            })}
          </div>
        </details>
      )}
    </div>
  )
}

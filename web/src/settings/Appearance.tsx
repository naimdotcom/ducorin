import { Check, RotateCcw } from 'lucide-react'
import type { CSSProperties } from 'react'
import {
  customBase,
  customChoice,
  resolveTheme,
  themeChoices,
  type BuiltinTheme,
  type CustomTheme,
  type ThemeChoice,
  type ThemeState,
} from '../theme'

const primaryOrder: BuiltinTheme[] = ['ember-light', 'ember-dark', 'auto']
const primaryLabels: Partial<Record<BuiltinTheme, string>> = {
  'ember-light': 'Light',
  'ember-dark': 'Dark',
  auto: 'System',
}

function previewStyle(theme: CustomTheme): CSSProperties {
  return Object.fromEntries(Object.entries(theme.colors).map(([name, value]) => [`--${name}`, value])) as CSSProperties
}

function ThemeChip({
  label,
  selected,
  onChoose,
  dataTheme,
  style,
}: {
  label: string
  selected: boolean
  onChoose: () => void
  dataTheme: string
  style?: CSSProperties
}) {
  return (
    <label className={`theme-extra-item${selected ? ' is-selected' : ''}`} data-theme={dataTheme} style={style}>
      <input className="sr-only" type="radio" name="theme" checked={selected} onChange={onChoose} />
      <span>{label}</span>
      {selected && <Check size={14} strokeWidth={2.5} aria-hidden="true" />}
    </label>
  )
}

export default function Appearance({ theme }: { theme: ThemeState }) {
  const { choice, choose, files, reloadFiles } = theme
  const primaryChoices = themeChoices.filter((option) => primaryOrder.includes(option.id))
  primaryChoices.sort((first, second) => primaryOrder.indexOf(first.id) - primaryOrder.indexOf(second.id))
  const extraChoices = themeChoices.filter((option) => !primaryOrder.includes(option.id))
  const customThemes = (files?.themes ?? []).flatMap((file) => (file.theme ? [file.theme] : []))
  const brokenFiles = (files?.themes ?? []).filter((file) => file.problem)

  const activeLabel = (selected: ThemeChoice) =>
    themeChoices.find((option) => option.id === selected)?.label ??
    customThemes.find((custom) => customChoice(custom) === selected)?.name

  return (
    <div className="settings-appearance">
      <div className="segmented settings-theme-segmented" role="radiogroup" aria-label="Theme">
        {primaryChoices.map((option) => {
          const selected = choice === option.id
          return (
            <label key={option.id} className={`segmented-item settings-theme-option${selected ? ' is-active' : ''}`}>
              <input className="sr-only" type="radio" name="theme" checked={selected} onChange={() => choose(option.id)} />
              <span>{primaryLabels[option.id]}</span>
            </label>
          )
        })}
      </div>

      <details className="theme-more">
        <summary className="theme-more-summary">
          <span>More themes</span>
          {!primaryOrder.includes(choice as BuiltinTheme) && <span className="theme-more-active">{activeLabel(choice)}</span>}
        </summary>

        <div className="theme-extra-grid" role="radiogroup" aria-label="Additional themes">
          {extraChoices.map((option) => (
            <ThemeChip
              key={option.id}
              label={option.label}
              selected={choice === option.id}
              onChoose={() => choose(option.id)}
              dataTheme={resolveTheme(option.id)}
            />
          ))}
        </div>

        {files && (
          <div className="theme-custom">
            <div className="theme-custom-head">
              <span className="theme-custom-title">Your themes</span>
              <button type="button" className="theme-custom-reload" onClick={reloadFiles}>
                <RotateCcw size={13} strokeWidth={2} aria-hidden="true" />
                Reload
              </button>
            </div>
            {customThemes.length > 0 && (
              <div className="theme-extra-grid theme-custom-grid" role="radiogroup" aria-label="Your themes">
                {customThemes.map((custom) => (
                  <ThemeChip
                    key={custom.id}
                    label={custom.name}
                    selected={choice === customChoice(custom)}
                    onChoose={() => choose(customChoice(custom))}
                    dataTheme={customBase(custom)}
                    style={previewStyle(custom)}
                  />
                ))}
              </div>
            )}
            {brokenFiles.map((file) => (
              <p key={file.file} className="theme-custom-problem">
                <strong>{file.file}</strong>: {file.problem}
              </p>
            ))}
            <p className="theme-custom-hint">
              Add a theme by saving a <code>.json</code> file in <code>{files.folder}</code> on your computer, then tap
              Reload. See <code>docs/themes.md</code> for the format.
            </p>
          </div>
        )}
      </details>
    </div>
  )
}

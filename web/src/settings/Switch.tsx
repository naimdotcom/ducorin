export function Switch({
  checked,
  disabled,
  label,
  onChange,
}: {
  checked: boolean
  disabled?: boolean
  label: string
  onChange: (checked: boolean) => void
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={`settings-switch${checked ? ' is-on' : ''}`}
      disabled={disabled}
      onClick={() => onChange(!checked)}
    >
      <span className="settings-switch-thumb" />
    </button>
  )
}

export function SwitchRow({
  title,
  subtitle,
  checked,
  disabled,
  onChange,
}: {
  title: string
  subtitle?: string
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <div className="ui-row ui-row-flush">
      <div className="ui-row-main">
        <div className="ui-row-title">{title}</div>
        {subtitle && <div className="ui-row-sub settings-wrap-sub">{subtitle}</div>}
      </div>
      <Switch checked={checked} disabled={disabled} label={title} onChange={onChange} />
    </div>
  )
}

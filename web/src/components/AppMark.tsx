import './appMark.css'

export default function AppMark() {
  return (
    <svg className="app-mark" viewBox="0 0 100 100" aria-hidden="true">
      <defs>
        <linearGradient id="tether-mark-bg" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#e28362" />
          <stop offset="100%" stopColor="#c96442" />
        </linearGradient>
      </defs>
      <rect width="100" height="100" rx="22" fill="url(#tether-mark-bg)" />
      <rect x="16" y="46" width="20" height="34" rx="5" fill="none" stroke="#fff" strokeWidth="6.5" />
      <rect x="48" y="18" width="36" height="25" rx="5" fill="none" stroke="#fff" strokeWidth="6.5" />
      <path d="M59 49h14" fill="none" stroke="#fff" strokeWidth="6" strokeLinecap="round" />
      <path d="M26 46C26 32 34 30 48 30" fill="none" stroke="#fff" strokeWidth="6.5" strokeLinecap="round" />
    </svg>
  )
}

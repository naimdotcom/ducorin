import './appMark.css'

export default function AppMark() {
  return (
    <svg className="app-mark" viewBox="0 0 100 100" aria-hidden="true">
      <defs>
        <linearGradient id="ducorin-mark-gradient" gradientUnits="userSpaceOnUse" x1="-30" y1="30" x2="30" y2="-30">
          <stop offset="0" stopColor="#B4492A" />
          <stop offset="1" stopColor="#EC8B62" />
        </linearGradient>
      </defs>
      <rect width="100" height="100" rx="22" fill="#F7EBDD" />
      <path
        transform="translate(50 50) scale(0.88) translate(-0.75 0.75)"
        fill="url(#ducorin-mark-gradient)"
        d="M-4.17 -26.37L26.37 4.17A28 28 0 1 1 -4.17 -26.37ZM7.2 -31H31V-7.2Z"
      />
    </svg>
  )
}

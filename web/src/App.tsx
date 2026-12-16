import { useEffect, useState } from 'react'
import Connect from './Connect'

type HealthState = 'checking' | 'ok' | 'down'

export default function App() {
  if (window.location.pathname === '/connect') return <Connect />
  return <Home />
}

function Home() {
  const [health, setHealth] = useState<HealthState>('checking')

  useEffect(() => {
    fetch('/api/health')
      .then((response) => response.json())
      .then((body) => setHealth(body.ok ? 'ok' : 'down'))
      .catch(() => setHealth('down'))
  }, [])

  return (
    <main className="placeholder">
      <h1>Tether</h1>
      <p className={`health health-${health}`}>
        {health === 'checking' && 'Checking server…'}
        {health === 'ok' && 'Server OK'}
        {health === 'down' && 'Server not reachable'}
      </p>
    </main>
  )
}

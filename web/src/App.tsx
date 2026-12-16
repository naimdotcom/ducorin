import { useApi } from './api'
import Connect from './Connect'

export default function App() {
  if (window.location.pathname === '/connect') return <Connect />
  return <Home />
}

function Home() {
  const health = useApi<{ ok: boolean }>('/api/health')

  return (
    <main className="placeholder">
      <h1>Tether</h1>
      {health.loading && <p className="health">Checking server…</p>}
      {!health.loading && health.data?.ok && <p className="health health-ok">Server OK</p>}
      {!health.loading && !health.data?.ok && <p className="health health-down">Server not reachable</p>}
    </main>
  )
}

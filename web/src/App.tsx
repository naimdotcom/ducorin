import { apiPost, useApi } from './api'
import Connect from './Connect'
import Login from './Login'
import Settings from './Settings'
import Setup from './Setup'

type AuthStatus = { authenticated: boolean; local: boolean; setupComplete: boolean }

export default function App() {
  const status = useApi<AuthStatus>('/api/auth/status')

  if (!status.data) {
    return (
      <main className="placeholder">
        {status.error && <p className="health health-down">Server not reachable</p>}
      </main>
    )
  }

  const { authenticated, local, setupComplete } = status.data
  if (!setupComplete) {
    if (local) return <Setup onDone={status.reload} />
    return (
      <main className="placeholder">
        <h1>Tether</h1>
        <p className="hint">Finish setup on your Mac first.</p>
      </main>
    )
  }
  if (!authenticated) return <Login onLoggedIn={status.reload} />
  if (window.location.pathname === '/connect') return <Connect />
  if (window.location.pathname === '/settings') return <Settings local={local} onSignedOut={status.reload} />
  return <Home local={local} onLoggedOut={status.reload} />
}

function Home({ local, onLoggedOut }: { local: boolean; onLoggedOut: () => void }) {
  const logOut = () => apiPost('/api/auth/logout', {}).finally(onLoggedOut)

  return (
    <main className="placeholder">
      <h1>Tether</h1>
      <p className="health health-ok">Server OK</p>
      <a className="link-button" href="/settings">
        Security settings
      </a>
      {!local && (
        <button type="button" className="link-button" onClick={logOut}>
          Log out
        </button>
      )}
    </main>
  )
}

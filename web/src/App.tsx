import { lazy, Suspense } from 'react'
import { Route, Switch } from 'wouter'
import { useApi } from './api'
import Connect from './pages/Connect'
import Login from './pages/Login'
import Projects from './pages/Projects'
import Sessions from './pages/Sessions'
import Settings from './pages/Settings'
import Setup from './pages/Setup'

// The chat page carries markdown and code highlighting; load it only when a chat is opened.
const Chat = lazy(() => import('./pages/Chat'))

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

  return (
    <Switch>
      <Route path="/">{() => <Projects />}</Route>
      <Route path="/p/:project">{(params) => <Sessions projectId={params.project} />}</Route>
      <Route path="/p/:project/s/:session">
        {(params) => (
          <Suspense fallback={<main className="page hint">Loading…</main>}>
            <Chat projectId={params.project} sessionId={params.session} />
          </Suspense>
        )}
      </Route>
      <Route path="/settings">{() => <Settings local={local} onSignedOut={status.reload} />}</Route>
      <Route path="/connect">{() => <Connect />}</Route>
      <Route>{() => <Projects />}</Route>
    </Switch>
  )
}

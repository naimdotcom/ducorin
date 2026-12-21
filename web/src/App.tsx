import { lazy, Suspense, useEffect } from 'react'
import { Route, Switch, useLocation } from 'wouter'
import { useApi } from './api'
import { AgentFilterProvider } from './agentFilter'
import AgentsProvider from './chat/AgentsProvider'
import OfflineBanner from './components/OfflineBanner'
import Shell from './components/Shell'
import { ChatSkeleton } from './components/Skeleton'
import Changes from './pages/Changes'
import Connect from './pages/Connect'
import Diagnostics from './pages/Diagnostics'
import History from './pages/History'
import Login from './pages/Login'
import Preview from './pages/Preview'
import Projects from './pages/Projects'
import Schedules from './pages/Schedules'
import Search from './pages/Search'
import Sessions from './pages/Sessions'
import Settings from './pages/Settings'
import Setup from './pages/Setup'
import Usage from './pages/Usage'
import Waiting from './pages/Waiting'
import You from './pages/You'
import Addons from './settings/Addons'
import Artifacts from './settings/Artifacts'
import AutoRules from './settings/AutoRules'
import CommitMessages from './settings/CommitMessages'
import Notifications from './settings/Notifications'
import Security from './settings/Security'
import VoiceInput from './settings/VoiceInput'
import { refreshPushSubscription } from './push'
import { useTheme } from './theme'

// The chat page carries markdown and code highlighting; load it only when a chat is opened.
const Chat = lazy(() => import('./pages/Chat'))
const NewChat = lazy(() => import('./pages/NewChat'))

type AuthStatus = {
  authenticated: boolean
  local: boolean
  setupComplete: boolean
  loginFactors: 'both' | 'either'
  passkeys?: boolean
}

export default function App() {
  const status = useApi<AuthStatus>('/api/auth/status')
  const authenticated = status.data?.authenticated ?? false
  const theme = useTheme(authenticated)
  const [, navigate] = useLocation()

  // A tapped notification asks an open window to show its session (see public/sw.js).
  useEffect(() => {
    if (!('serviceWorker' in navigator)) return
    const onMessage = (event: MessageEvent) => {
      if (event.data?.type === 'open' && typeof event.data.path === 'string') navigate(event.data.path)
    }
    navigator.serviceWorker.addEventListener('message', onMessage)
    return () => navigator.serviceWorker.removeEventListener('message', onMessage)
  }, [navigate])

  useEffect(() => {
    if (authenticated) refreshPushSubscription().catch((error: unknown) => console.warn('push subscription:', error))
  }, [authenticated])

  if (!status.data) {
    return (
      <main className="placeholder">
        {status.error && (
          <div className="placeholder-offline">
            <OfflineBanner />
            <button type="button" className="btn btn-secondary" onClick={status.reload}>
              Retry
            </button>
          </div>
        )}
      </main>
    )
  }

  const { local, setupComplete } = status.data
  if (!setupComplete) {
    if (local) return <Setup onDone={status.reload} />
    return (
      <main className="placeholder">
        <h1>Ducorin</h1>
        <p className="hint">Finish setup on your computer first.</p>
      </main>
    )
  }
  if (!authenticated) return <Login factors={status.data.loginFactors} passkeys={status.data.passkeys ?? false} onLoggedIn={status.reload} />

  return (
    <AgentsProvider>
      <AgentFilterProvider>
        <Shell>
          <Switch>
            <Route path="/">{() => <Projects local={local} />}</Route>
            <Route path="/waiting">{() => <Waiting />}</Route>
            <Route path="/you">{() => <You />}</Route>
            <Route path="/search">{() => <Search />}</Route>
            <Route path="/usage">{() => <Usage />}</Route>
            <Route path="/changes">{() => <Changes />}</Route>
            <Route path="/preview">{() => <Preview />}</Route>
            <Route path="/p/:project">{(params) => <Sessions projectId={params.project} />}</Route>
            <Route path="/p/:project/search">{(params) => <Search projectId={params.project} />}</Route>
            <Route path="/p/:project/changes">{(params) => <Changes projectId={params.project} />}</Route>
            <Route path="/p/:project/preview">{(params) => <Preview projectId={params.project} />}</Route>
            <Route path="/p/:project/schedules">{(params) => <Schedules projectId={params.project} />}</Route>
            <Route path="/p/:project/new">
              {(params) => (
                <Suspense fallback={<main className="page"><ChatSkeleton /></main>}>
                  <NewChat projectId={params.project} />
                </Suspense>
              )}
            </Route>
            <Route path="/p/:project/s/:session">
              {(params) => (
                <Suspense fallback={<main className="page"><ChatSkeleton /></main>}>
                  <Chat projectId={params.project} sessionId={params.session} />
                </Suspense>
              )}
            </Route>
            <Route path="/settings">{() => <Settings onSignedOut={status.reload} theme={theme} />}</Route>
            <Route path="/settings/notifications">{() => <Notifications local={local} />}</Route>
            <Route path="/settings/voice">{() => <VoiceInput />}</Route>
            <Route path="/settings/commit-messages">{() => <CommitMessages />}</Route>
            <Route path="/settings/artifacts">{() => <Artifacts />}</Route>
            <Route path="/settings/auto-rules">{() => <AutoRules />}</Route>
            <Route path="/settings/agents">{() => <Addons local={local} />}</Route>
            <Route path="/settings/security">{() => <Security local={local} onSignedOut={status.reload} />}</Route>
            <Route path="/history">{() => <History />}</Route>
            <Route path="/diagnostics">{() => <Diagnostics />}</Route>
            <Route path="/connect">{() => <Connect />}</Route>
            <Route>{() => <Projects local={local} />}</Route>
          </Switch>
        </Shell>
      </AgentFilterProvider>
    </AgentsProvider>
  )
}

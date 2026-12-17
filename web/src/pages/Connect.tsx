import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'

export default function Connect() {
  const connect = useApi<{ phoneUrl: string }>('/api/connect')

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <h1>Open on phone</h1>
      </header>
      {connect.loading ? null : !connect.data?.phoneUrl ? (
        <p className="health health-down">
          {connect.error ? 'Only available on the computer running Tether.' : 'Tailscale is not connected on this computer.'}
        </p>
      ) : (
        <div style={{ textAlign: 'center' }}>
          <img className="qr" src="/api/connect/qr.png" alt={`QR code for ${connect.data.phoneUrl}`} />
          <p className="phone-url">{connect.data.phoneUrl}</p>
          <p className="hint">Scan once to log in. Your phone needs Tailscale, signed in to the same account.</p>
        </div>
      )}
    </main>
  )
}

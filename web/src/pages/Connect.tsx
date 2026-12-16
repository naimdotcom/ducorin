import { useApi } from '../api'

export default function Connect() {
  const connect = useApi<{ phoneUrl: string }>('/api/connect')

  if (connect.loading) return <main className="placeholder" />

  if (!connect.data?.phoneUrl) {
    return (
      <main className="placeholder">
        <h1>Open on phone</h1>
        <p className="health health-down">
          {connect.error ? 'Only available on the computer running Tether.' : 'Tailscale is not connected on this computer.'}
        </p>
      </main>
    )
  }

  return (
    <main className="placeholder">
      <h1>Open on phone</h1>
      <img className="qr" src="/api/connect/qr.png" alt={`QR code for ${connect.data.phoneUrl}`} />
      <p className="phone-url">{connect.data.phoneUrl}</p>
      <p className="hint">Scan once to log in. Your phone needs Tailscale, signed in to the same account.</p>
    </main>
  )
}

import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import './connect.css'

export default function Connect() {
  const connect = useApi<{ phoneUrl: string }>('/api/connect')

  return (
    <main className="page connect-page">
      <header className="page-header connect-header">
        <DrawerButton />
        <div className="connect-heading"><h1>Connect your phone</h1><div>Pair a new device</div></div>
      </header>
      {connect.loading ? <div className="connect-loading" aria-label="Loading" /> : !connect.data?.phoneUrl ? (
        <p className="health health-down connect-error">
          {connect.error ? 'Only available on the computer running Tether.' : 'Tailscale is not connected on this computer.'}
        </p>
      ) : (
        <div className="connect-content">
          <img className="qr" src="/api/connect/qr.png" alt={`QR code for ${connect.data.phoneUrl}`} />
          <p className="phone-url">{connect.data.phoneUrl}</p>
          <div className="connect-steps"><div><b>1</b><span>Install Tailscale on your phone and sign in</span></div><div><b>2</b><span>Scan this code with the camera</span></div><div><b>3</b><span>Tap Add to Home Screen</span></div></div>
          <button className="connect-copy" type="button" onClick={() => navigator.clipboard.writeText(connect.data!.phoneUrl)}><span aria-hidden="true">↗</span> Copy link</button>
        </div>
      )}
    </main>
  )
}

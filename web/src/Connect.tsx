import { useEffect, useState } from 'react'

export default function Connect() {
  const [phoneUrl, setPhoneUrl] = useState<string | null>(null)
  const [loaded, setLoaded] = useState(false)

  useEffect(() => {
    fetch('/api/connect')
      .then((response) => response.json())
      .then((body) => setPhoneUrl(body.phoneUrl || null))
      .catch(() => setPhoneUrl(null))
      .finally(() => setLoaded(true))
  }, [])

  if (!loaded) return <main className="placeholder" />

  if (!phoneUrl) {
    return (
      <main className="placeholder">
        <h1>Open on phone</h1>
        <p className="health health-down">Tailscale is not connected on this computer.</p>
      </main>
    )
  }

  return (
    <main className="placeholder">
      <h1>Open on phone</h1>
      <img className="qr" src="/api/connect/qr.png" alt={`QR code for ${phoneUrl}`} />
      <p className="phone-url">{phoneUrl}</p>
      <p className="hint">Your phone needs Tailscale, signed in to the same account.</p>
    </main>
  )
}

export type ArtifactSettings = {
  enabled: boolean
  allowHtmlScripts: boolean
}

// parseArtifactPath extracts an absolute filesystem path from a file:// URL if it ends with .md or .html.
export function parseArtifactPath(href: string | undefined): string | null {
  if (!href || !href.startsWith('file://')) return null
  const withoutHash = href.split('#')[0].split('?')[0]
  try {
    const url = new URL(withoutHash)
    if (url.protocol !== 'file:') return null
    const decoded = decodeURIComponent(url.pathname)
    const lower = decoded.toLowerCase()
    if (!lower.endsWith('.md') && !lower.endsWith('.html')) return null
    return decoded
  } catch {
    return null
  }
}

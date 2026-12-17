export function formatUSD(amount: number): string {
  if (amount >= 100) return `$${amount.toFixed(0)}`
  if (amount >= 10) return `$${amount.toFixed(1)}`
  return `$${amount.toFixed(2)}`
}

export function formatCompactTokens(tokens: number): string {
  if (tokens >= 1_000_000_000) return `${(tokens / 1_000_000_000).toFixed(1)}B`
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(1)}M`
  if (tokens >= 1_000) return `${(tokens / 1_000).toFixed(1)}k`
  return String(tokens)
}

export function formatResetTime(resetsAt: string): string {
  const target = Date.parse(resetsAt)
  if (Number.isNaN(target)) return ''
  const diffMs = target - Date.now()
  if (diffMs <= 0) return 'now'
  const totalMinutes = Math.round(diffMs / 60_000)
  const days = Math.floor(totalMinutes / (24 * 60))
  const hours = Math.floor((totalMinutes % (24 * 60)) / 60)
  const minutes = totalMinutes % 60
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}

export type WeeklyPace = {
  pacePercent: number
  over: boolean
  diffPercent: number
  label: string
}

const sevenDaysMs = 7 * 24 * 60 * 60 * 1000

export function weeklyPace(utilization: number, resetsAt: string): WeeklyPace | null {
  const windowEnd = Date.parse(resetsAt)
  if (Number.isNaN(windowEnd)) return null
  const windowStart = windowEnd - sevenDaysMs
  const elapsed = Math.min(1, Math.max(0, (Date.now() - windowStart) / sevenDaysMs))
  const pacePercent = elapsed * 100
  const delta = utilization - pacePercent
  const over = delta > 0.05
  const diffPercent = Math.round(Math.abs(delta))
  return {
    pacePercent,
    over,
    diffPercent,
    label: over ? `Over pace by ${diffPercent}%` : `On pace: ${diffPercent}% under`,
  }
}

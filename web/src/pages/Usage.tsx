import { ChevronLeft } from 'lucide-react'
import { useState } from 'react'
import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import IconLink from '../components/IconLink'
import ReloadButton from '../components/ReloadButton'
import { UsageSkeleton } from '../components/Skeleton'
import UsageBar from '../components/UsageBar'
import { useLiveChanges } from '../live'
import type { UsageReport } from '../types'
import { formatCompactTokens, formatUSD } from '../usageFormat'
import './usage.css'

type Period = 'today' | '7d' | '30d'

const weekdayFormatter = new Intl.DateTimeFormat(undefined, { weekday: 'short' })

function shortDayLabel(dateStr: string, isLast: boolean): string {
  if (isLast) return 'Today'
  const parsed = new Date(`${dateStr}T12:00:00`)
  if (Number.isNaN(parsed.getTime())) return dateStr.slice(5)
  return weekdayFormatter.format(parsed)
}

export default function Usage() {
  const usage = useApi<UsageReport>('/api/usage')
  useLiveChanges(usage.reload)
  const data = usage.data
  const [period, setPeriod] = useState<Period>('7d')

  const planMonthlyUsd = data?.planMonthlyUsd ?? 0
  const multiple = planMonthlyUsd > 0 && data ? data.last30Days.costUsd / planMonthlyUsd : 0

  const periodTotals = data
    ? period === 'today'
      ? data.today
      : period === '7d'
        ? data.last7Days
        : data.last30Days
    : null
  const periodLabel = period === 'today' ? 'today' : period === '7d' ? '7 days' : '30 days'

  const sevenDays = data ? data.daily.slice(-7) : []
  const max7dCost = Math.max(...sevenDays.map((day) => day.costUsd), 0.01)
  const max30dCost = data ? Math.max(...data.daily.map((day) => day.costUsd), 0.01) : 1

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={22} strokeWidth={1.8} aria-hidden="true" />
        </IconLink>
        <h1>Usage</h1>
        <ReloadButton />
      </header>

      {usage.error && <p className="form-error">{usage.error.message}</p>}
      {!data && !usage.error && <UsageSkeleton />}

      {data && periodTotals && (
        <div className="usage-page-sections">
          <div className="usage-segmented" role="tablist" aria-label="Usage timeframe">
            <button
              type="button"
              role="tab"
              aria-selected={period === 'today'}
              className={`usage-segment${period === 'today' ? ' is-active' : ''}`}
              onClick={() => setPeriod('today')}
            >
              Today
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={period === '7d'}
              className={`usage-segment${period === '7d' ? ' is-active' : ''}`}
              onClick={() => setPeriod('7d')}
            >
              7 days
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={period === '30d'}
              className={`usage-segment${period === '30d' ? ' is-active' : ''}`}
              onClick={() => setPeriod('30d')}
            >
              30 days
            </button>
          </div>

          <section className="usage-hero-card" aria-label="Estimated cost">
            <div className="usage-hero-label">Estimated cost</div>
            <div className="usage-hero-value">{formatUSD(periodTotals.costUsd)}</div>
            <div className="usage-hero-sub">
              {formatUSD(data.today.costUsd)} today · {formatUSD(data.last7Days.costUsd)} this week ·{' '}
              {formatUSD(data.last30Days.costUsd)} this month
            </div>

            {period === '30d' ? (
              <>
                <div className="usage-bars-30d" role="img" aria-label="Daily API-price estimate for the last 30 days">
                  {data.daily.map((day) => {
                    const height = day.costUsd > 0 ? Math.max(4, Math.round((day.costUsd / max30dCost) * 100)) : 2
                    return (
                      <div
                        key={day.date}
                        className={`usage-bar-30d${day.costUsd > 0 ? ' has-cost' : ''}`}
                        style={{ height: `${height}%` }}
                        title={`${day.date}: ${formatUSD(day.costUsd)} (${formatCompactTokens(day.totalTokens)} tokens)`}
                      />
                    )
                  })}
                </div>
                <div className="usage-chart-axis-row">
                  <span>{data.daily[0]?.date.slice(5)}</span>
                  <span>Today</span>
                </div>
              </>
            ) : (
              <div className="usage-bars-7d" role="img" aria-label="Daily API-price estimate for the last 7 days">
                {sevenDays.map((day, idx) => {
                  const isLast = idx === sevenDays.length - 1
                  const heightPx = day.costUsd > 0 ? Math.max(6, Math.round((day.costUsd / max7dCost) * 104)) : 4
                  return (
                    <div
                      key={day.date}
                      className="usage-bar-col"
                      title={`${day.date}: ${formatUSD(day.costUsd)} (${formatCompactTokens(day.totalTokens)} tokens)`}
                    >
                      <div
                        className={`usage-bar-rect${isLast ? ' is-today' : ''}`}
                        style={{ height: `${heightPx}px` }}
                      />
                      <span className="usage-bar-day">{shortDayLabel(day.date, isLast)}</span>
                    </div>
                  )
                })}
              </div>
            )}

            {planMonthlyUsd > 0 && (
              <div className="usage-hero-note">
                {multiple.toFixed(1)}× the ${planMonthlyUsd}/mo {data.planLimits?.subscription_type} plan (30d)
              </div>
            )}
            {data.allTime.unpricedTokens > 0 && (
              <div className="usage-hero-note">
                {formatCompactTokens(data.allTime.unpricedTokens)} unpriced tokens excluded from USD totals.
              </div>
            )}
          </section>

          <UsageBar report={data} linkToPage={false} />

          <div className="usage-section-label">Tokens</div>
          <section className="usage-group-card" aria-label="Token breakdown">
            <div className="usage-group-row">
              <div className="usage-group-main">
                <div className="usage-group-title">Input tokens</div>
                <div className="usage-group-sub">{periodLabel}</div>
              </div>
              <b className="usage-group-value">{formatCompactTokens(periodTotals.inputTokens)}</b>
            </div>
            <div className="usage-group-row">
              <div className="usage-group-main">
                <div className="usage-group-title">Output tokens</div>
                <div className="usage-group-sub">{periodLabel}</div>
              </div>
              <b className="usage-group-value">{formatCompactTokens(periodTotals.outputTokens)}</b>
            </div>
            {periodTotals.cacheReadTokens > 0 && (
              <div className="usage-group-row">
                <div className="usage-group-main">
                  <div className="usage-group-title">Cache read tokens</div>
                  <div className="usage-group-sub">{periodLabel}</div>
                </div>
                <b className="usage-group-value">{formatCompactTokens(periodTotals.cacheReadTokens)}</b>
              </div>
            )}
          </section>

          <div className="usage-section-label">By model</div>
          <section className="usage-group-card" aria-label="Usage by model">
            {data.models.length === 0 ? (
              <div className="usage-empty-note">No model usage recorded yet.</div>
            ) : (
              data.models.map((item) => (
                <div key={item.model} className="usage-group-row">
                  <div className="usage-group-main">
                    <div className="usage-group-title truncate">{item.model}</div>
                    <div className="usage-group-sub">{formatCompactTokens(item.totalTokens)} tokens</div>
                  </div>
                  <b className="usage-group-value">
                    {item.priced ? formatUSD(item.costUsd) : <span className="source-badge">Unpriced</span>}
                  </b>
                </div>
              ))
            )}
          </section>

          <div className="usage-section-label">By project</div>
          <section className="usage-group-card" aria-label="Usage by project">
            {data.projects.length === 0 ? (
              <div className="usage-empty-note">No project usage recorded yet.</div>
            ) : (
              data.projects.map((item) => (
                <div key={item.id} className="usage-group-row">
                  <div className="usage-group-main">
                    <div className="usage-group-title truncate">{item.name}</div>
                    <div className="usage-group-sub">{formatCompactTokens(item.totalTokens)} tokens</div>
                  </div>
                  <b className="usage-group-value">{formatUSD(item.costUsd)}</b>
                </div>
              ))
            )}
          </section>
        </div>
      )}
    </main>
  )
}

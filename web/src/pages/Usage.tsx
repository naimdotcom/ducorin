import { ChevronLeft } from 'lucide-react'
import { useApi } from '../api'
import DrawerButton from '../components/DrawerButton'
import IconLink from '../components/IconLink'
import ReloadButton from '../components/ReloadButton'
import { UsageSkeleton } from '../components/Skeleton'
import UsageBar from '../components/UsageBar'
import { useLiveChanges } from '../live'
import type { UsageReport } from '../types'
import { formatCompactTokens, formatUSD } from '../usageFormat'

export default function Usage() {
  const usage = useApi<UsageReport>('/api/usage')
  useLiveChanges(usage.reload)
  const data = usage.data

  const maxDailyCost = data ? Math.max(...data.daily.map((day) => day.costUsd), 0.01) : 1
  const planMonthlyUsd = data?.planMonthlyUsd ?? 0
  const multiple = planMonthlyUsd > 0 && data ? data.last30Days.costUsd / planMonthlyUsd : 0

  return (
    <main className="page">
      <header className="page-header">
        <DrawerButton />
        <IconLink href="/" label="Projects">
          <ChevronLeft size={20} strokeWidth={1.75} aria-hidden="true" />
        </IconLink>
        <h1>Usage</h1>
        <ReloadButton />
      </header>

      {usage.error && <p className="form-error">{usage.error.message}</p>}
      {!data && !usage.error && <UsageSkeleton />}

      {data && (
        <div className="usage-page-sections">
          <UsageBar report={data} linkToPage={false} />

          <section className="usage-cost-grid" aria-label="API-price estimate totals">
            <CostCard label="Today" cost={data.today.costUsd} tokens={data.today.totalTokens} />
            <CostCard label="7 days" cost={data.last7Days.costUsd} tokens={data.last7Days.totalTokens} />
            <CostCard label="30 days" cost={data.last30Days.costUsd} tokens={data.last30Days.totalTokens} />
          </section>

          <section className="card">
            <div className="usage-card-header">
              <h2>API-price estimate</h2>
              <span className="hint">30d vs subscription</span>
            </div>
            <p className="usage-estimate-value">{formatUSD(data.last30Days.costUsd)}</p>
            {planMonthlyUsd > 0 ? (
              <p className="hint">
                {multiple.toFixed(1)}× the ${planMonthlyUsd}/mo {data.planLimits?.subscription_type} plan
              </p>
            ) : (
              <p className="hint">All-time API-price estimate: {formatUSD(data.allTime.costUsd)}</p>
            )}
            {data.allTime.unpricedTokens > 0 && (
              <p className="hint">{formatCompactTokens(data.allTime.unpricedTokens)} unpriced tokens excluded from USD totals.</p>
            )}
          </section>

          <section className="card">
            <div className="usage-card-header">
              <h2>Last 30 days</h2>
              <span className="hint">Peak {formatUSD(maxDailyCost)}/day</span>
            </div>
            <div className="usage-chart" role="img" aria-label="Daily API-price estimate for the last 30 days">
              {data.daily.map((day) => {
                const height = day.costUsd > 0 ? Math.max(4, Math.round((day.costUsd / maxDailyCost) * 100)) : 2
                return (
                  <div
                    key={day.date}
                    className={`usage-chart-bar ${day.costUsd > 0 ? 'has-cost' : ''}`}
                    style={{ height: `${height}%` }}
                    title={`${day.date}: ${formatUSD(day.costUsd)} (${formatCompactTokens(day.totalTokens)} tokens)`}
                  />
                )
              })}
            </div>
            <div className="usage-chart-axis">
              <span>{data.daily[0]?.date.slice(5)}</span>
              <span>{data.daily[data.daily.length - 1]?.date.slice(5)}</span>
            </div>
          </section>

          <section className="card">
            <h2>By model</h2>
            {data.models.length === 0 ? (
              <p className="hint">No model usage recorded yet.</p>
            ) : (
              <div className="usage-table-wrap">
                <table className="usage-table">
                  <thead>
                    <tr>
                      <th>Model</th>
                      <th className="num">Tokens</th>
                      <th className="num">API-price</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.models.map((item) => (
                      <tr key={item.model}>
                        <td className="usage-name-cell">
                          <span className="truncate">{item.model}</span>
                        </td>
                        <td className="num">{formatCompactTokens(item.totalTokens)}</td>
                        <td className="num">
                          {item.priced ? formatUSD(item.costUsd) : <span className="source-badge">Unpriced</span>}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <section className="card">
            <h2>By project</h2>
            {data.projects.length === 0 ? (
              <p className="hint">No project usage recorded yet.</p>
            ) : (
              <div className="usage-table-wrap">
                <table className="usage-table">
                  <thead>
                    <tr>
                      <th>Project</th>
                      <th className="num">Tokens</th>
                      <th className="num">API-price</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.projects.map((item) => (
                      <tr key={item.id}>
                        <td className="usage-name-cell">
                          <span className="truncate">{item.name}</span>
                        </td>
                        <td className="num">{formatCompactTokens(item.totalTokens)}</td>
                        <td className="num">{formatUSD(item.costUsd)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      )}
    </main>
  )
}

function CostCard({ label, cost, tokens }: { label: string; cost: number; tokens: number }) {
  return (
    <div className="card usage-cost-card">
      <span className="hint">{label}</span>
      <strong>{formatUSD(cost)}</strong>
      <span className="hint">{formatCompactTokens(tokens)} tok</span>
    </div>
  )
}

import { ChevronLeft, ChevronRight, RefreshCw } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { apiPost, apiPut, errorMessage, useApi } from '../api'
import { useAgentName, useAgents } from '../chat/useAgent'
import AgentBadge from '../components/AgentBadge'
import IconLink from '../components/IconLink'
import ReloadButton from '../components/ReloadButton'
import { UsageSkeleton } from '../components/Skeleton'
import UsageBar from '../components/UsageBar'
import { formatAgo } from '../format'
import { useLiveChanges } from '../live'
import type { AgentPlanLimit, CodexRateLimitWindow, UsageReport } from '../types'
import { formatCompactTokens, formatResetTime, formatUSD } from '../usageFormat'
import './usage.css'

type Period = 'today' | '7d' | '30d'

type LimitStatus =
  | { kind: 'idle' }
  | { kind: 'saving' }
  | { kind: 'saved' }
  | { kind: 'error'; message: string }

const weekdayFormatter = new Intl.DateTimeFormat(undefined, { weekday: 'narrow' })
const closeLimitThreshold = 70

function shortDayLabel(dateStr: string, isLast: boolean): string {
  if (isLast) return 'Today'
  const parsed = new Date(`${dateStr}T12:00:00`)
  if (Number.isNaN(parsed.getTime())) return dateStr.slice(5)
  return weekdayFormatter.format(parsed)
}

function formatWindowMinutes(minutes: number): string {
  if (minutes <= 0) return 'Window'
  if (minutes % (24 * 60) === 0) {
    const days = minutes / (24 * 60)
    return days === 7 ? 'Weekly' : `${days}d window`
  }
  if (minutes % 60 === 0) {
    return `${minutes / 60}h window`
  }
  return `${minutes}m window`
}

function CodexLimitRow({ window }: { window: CodexRateLimitWindow }) {
  const used = Math.min(100, Math.max(0, Math.round(window.usedPercent)))
  const isClose = used >= closeLimitThreshold
  const reset = window.resetsAt ? formatResetTime(window.resetsAt) : ''
  return (
    <div className="usage-limit-item">
      <div className="usage-limit-top">
        <span>{formatWindowMinutes(window.windowMinutes)}</span>
        <span className={isClose ? 'usage-limit-close' : undefined}>{used}%</span>
      </div>
      <div className="usage-limit-track">
        <div
          className={`usage-limit-fill${isClose ? ' is-close' : ''}`}
          style={{ width: `${used}%` }}
        />
      </div>
      {reset && <div className="usage-limit-sub">Resets in {reset}</div>}
    </div>
  )
}

function AgentLimitsSection({
  entry,
  fullReport,
}: {
  entry: AgentPlanLimit
  fullReport: UsageReport
}) {
  if (entry.agent === 'claude') {
    return (
      <div className="usage-limit-agent-block">
        <div className="usage-limit-agent-head">
          <AgentBadge agent="claude" size={20} />
          <span>{entry.name}</span>
          {entry.planLimits?.subscription_type && (
            <span className="source-badge">{entry.planLimits.subscription_type}</span>
          )}
        </div>
        <UsageBar report={fullReport} linkToPage={false} />
      </div>
    )
  }
  const codex = entry.codexLimits
  return (
    <div className="usage-limit-agent-block">
      <div className="usage-limit-agent-head">
        <AgentBadge agent={entry.agent} size={20} />
        <span>{entry.name}</span>
        {codex?.planType && <span className="source-badge">{codex.planType}</span>}
      </div>
      <section className="ui-group usage-limits-card" aria-label={`${entry.name} limits`}>
        {codex && (codex.primary || codex.secondary) ? (
          <>
            {codex.primary && <CodexLimitRow window={codex.primary} />}
            {codex.secondary && <CodexLimitRow window={codex.secondary} />}
          </>
        ) : (
          <p className="hint usage-unavailable">
            {entry.error || `Plan limits are not reported by ${entry.name}.`}
          </p>
        )}
      </section>
    </div>
  )
}

export default function Usage() {
  const [selectedAgent, setSelectedAgent] = useState<string>('all')
  const [period, setPeriod] = useState<Period>('7d')
  const [refreshingPrices, setRefreshingPrices] = useState(false)
  const [priceNotice, setPriceNotice] = useState<string>()
  const [priceError, setPriceError] = useState<string>()
  const [limitDraft, setLimitDraft] = useState<string | null>(null)
  const [limitStatus, setLimitStatus] = useState<LimitStatus>({ kind: 'idle' })

  const query = new URLSearchParams({ period })
  if (selectedAgent !== 'all') query.set('agent', selectedAgent)
  const usage = useApi<UsageReport>(`/api/usage?${query}`)
  useLiveChanges(usage.reload)
  const { data: configuredAgents } = useAgents()
  const getAgentName = useAgentName()

  const data = usage.data
  const showAll = selectedAgent === 'all'

  // Build chip list: All + every ready agent + any agent with recorded usage history.
  const chipIds: string[] = []
  const addChip = (id: string) => {
    if (id && !chipIds.includes(id)) chipIds.push(id)
  }
  for (const agent of configuredAgents ?? []) {
    if (agent.state === 'ready') addChip(agent.id)
  }
  for (const entry of data?.agents ?? []) {
    addChip(entry.agent)
  }

  const refreshPrices = async () => {
    setRefreshingPrices(true)
    setPriceNotice(undefined)
    setPriceError(undefined)
    try {
      const result = await apiPost<{ updated: number }>('/api/usage/prices/refresh', {})
      setPriceNotice(
        result.updated > 0
          ? `Updated pricing for ${result.updated} ${result.updated === 1 ? 'model' : 'models'}.`
          : 'All model prices are already up to date.',
      )
      usage.reload()
    } catch (caught) {
      setPriceError(errorMessage(caught))
    } finally {
      setRefreshingPrices(false)
    }
  }

  const planMonthlyUsd = showAll || selectedAgent === 'claude' ? (data?.planMonthlyUsd ?? 0) : 0
  const multiple = planMonthlyUsd > 0 && data ? data.last30Days.costUsd / planMonthlyUsd : 0

  const periodTotals = data
    ? period === 'today'
      ? data.today
      : period === '7d'
        ? data.last7Days
        : data.last30Days
    : null
  const periodLabel = period === 'today' ? 'Today' : period === '7d' ? '7 days' : '30 days'
  const scopeLabel = showAll ? 'All agents' : getAgentName(selectedAgent)

  const sevenDays = data ? data.daily.slice(-7) : []
  const max7dCost = Math.max(...sevenDays.map((day) => day.costUsd), 0.01)
  const max30dCost = data ? Math.max(...data.daily.map((day) => day.costUsd), 0.01) : 1

  const allAgentLimits = data?.agentLimits ?? []
  const visibleLimits = showAll
    ? allAgentLimits
    : allAgentLimits.filter((entry) => entry.agent === selectedAgent)

  const savedDailyLimit = data?.dailyLimitUsd ?? 0
  const limitInputValue = limitDraft ?? String(savedDailyLimit)

  const saveDailyLimit = async (event: FormEvent) => {
    event.preventDefault()
    const parsed = limitInputValue.trim() === '' ? 0 : Number(limitInputValue)
    if (!Number.isFinite(parsed) || parsed < 0) {
      setLimitStatus({ kind: 'error', message: 'Enter a dollar amount of 0 or more.' })
      return
    }
    setLimitStatus({ kind: 'saving' })
    try {
      await apiPut<{ dailyLimitUsd: number }>('/api/usage/daily-limit', { limitUsd: parsed })
      setLimitDraft(null)
      setLimitStatus({ kind: 'saved' })
      usage.reload()
    } catch (caught) {
      setLimitStatus({ kind: 'error', message: errorMessage(caught) })
    }
  }

  return (
    <main className="page usage-page">
      <header className="page-header">
        <IconLink href="/you" label="Back">
          <ChevronLeft size={22} strokeWidth={1.9} aria-hidden="true" />
        </IconLink>
        <h1>Usage</h1>
        <ReloadButton />
      </header>

      {usage.error && <p className="form-error">{usage.error.message}</p>}
      {!data && !usage.error && <UsageSkeleton />}

      {data && periodTotals && (
        <div className="usage-page-sections">
          {chipIds.length > 0 && (
            <div className="chips-row" role="group" aria-label="Filter usage by agent">
              <button
                type="button"
                aria-pressed={showAll}
                className={`chip chip-sm${showAll ? ' is-active' : ''}`}
                onClick={() => setSelectedAgent('all')}
              >
                All
              </button>
              {chipIds.map((id) => {
                const active = selectedAgent === id
                return (
                  <button
                    key={id}
                    type="button"
                    aria-pressed={active}
                    className={`chip chip-sm${active ? ' is-active' : ''}`}
                    onClick={() => setSelectedAgent(active ? 'all' : id)}
                  >
                    <AgentBadge agent={id} size={20} />
                    <span>{getAgentName(id)}</span>
                  </button>
                )
              })}
            </div>
          )}

          <div className="segmented" role="tablist" aria-label="Usage timeframe">
            <button
              type="button"
              role="tab"
              aria-selected={period === 'today'}
              className={`segmented-item${period === 'today' ? ' is-active' : ''}`}
              onClick={() => setPeriod('today')}
            >
              Today
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={period === '7d'}
              className={`segmented-item${period === '7d' ? ' is-active' : ''}`}
              onClick={() => setPeriod('7d')}
            >
              7 days
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={period === '30d'}
              className={`segmented-item${period === '30d' ? ' is-active' : ''}`}
              onClick={() => setPeriod('30d')}
            >
              30 days
            </button>
          </div>

          <section className="ui-group usage-hero-card" aria-label="Estimated cost">
            <div className="usage-hero-label">
              Estimated cost · {periodLabel} · {scopeLabel}
            </div>
            <div className="usage-hero-value">{formatUSD(periodTotals.costUsd)}</div>
            <div className="usage-hero-sub">
              {period === 'today'
                ? `${formatUSD(data.last7Days.costUsd)} in 7 days · ${formatUSD(data.last30Days.costUsd)} in 30 days`
                : `${formatUSD(data.today.costUsd)} today · ${formatUSD(data.last30Days.costUsd)} in 30 days`}
            </div>

            {period === '30d' ? (
              <>
                <div className="usage-bars-30d" role="img" aria-label="Daily API-price estimate for the last 30 days">
                  {data.daily.map((day, idx) => {
                    const isLast = idx === data.daily.length - 1
                    const height = day.costUsd > 0 ? Math.max(5, Math.round((day.costUsd / max30dCost) * 100)) : 3
                    return (
                      <div
                        key={day.date}
                        className={`usage-bar-30d${isLast ? ' is-today' : day.costUsd > 0 ? ' has-cost' : ''}`}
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
                  const heightPx = day.costUsd > 0 ? Math.max(8, Math.round((day.costUsd / max7dCost) * 96)) : 6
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
            {periodTotals.unpricedTokens > 0 && (
              <div className="usage-hero-note">
                {formatCompactTokens(periodTotals.unpricedTokens)} tokens have no known price, so they aren&apos;t in this total.
              </div>
            )}
            <div className="usage-hero-note">
              Estimated at public API prices, not your subscription bill
              {data.pricesUpdatedAt ? ` · prices updated ${formatAgo(data.pricesUpdatedAt)}` : ''}.
            </div>
          </section>

          <div className="section-label usage-section-label">Daily limit</div>
          <section className="ui-group" aria-label="Daily limit">
            <form className="usage-daily-limit" onSubmit={(event) => void saveDailyLimit(event)}>
              <div className="usage-daily-limit-row">
                <label className="usage-daily-limit-field" aria-label="Daily limit in USD">
                  <span className="usage-daily-limit-prefix" aria-hidden="true">$</span>
                  <input
                    type="number"
                    min={0}
                    step={1}
                    inputMode="decimal"
                    className="usage-daily-limit-input"
                    value={limitInputValue}
                    disabled={limitStatus.kind === 'saving'}
                    onChange={(event) => {
                      setLimitDraft(event.target.value)
                      if (limitStatus.kind !== 'idle') setLimitStatus({ kind: 'idle' })
                    }}
                  />
                </label>
                <button
                  type="submit"
                  className="btn btn-primary btn-sm"
                  disabled={limitStatus.kind === 'saving'}
                >
                  {limitStatus.kind === 'saving' ? 'Saving…' : 'Save'}
                </button>
              </div>
              <p className="ui-row-sub usage-daily-limit-sub">
                Warns you at 80% and 100% of today&apos;s estimate. At 100%, scheduled runs pause until midnight. Your own chats never stop.
              </p>
              {savedDailyLimit > 0 && period === 'today' && (
                <p className="usage-daily-limit-progress">
                  {formatUSD(data.today.costUsd)} of {formatUSD(savedDailyLimit)} today
                </p>
              )}
              {limitStatus.kind === 'error' && <p className="form-error">{limitStatus.message}</p>}
              {limitStatus.kind === 'saved' && <p className="form-success">Saved.</p>}
            </form>
          </section>

          {showAll && (data.agents?.length ?? 0) > 0 && (
            <>
              <div className="section-label usage-section-label">By agent · {periodLabel}</div>
              <section className="ui-group" aria-label="Usage by agent">
                {(data.agents ?? []).map((item) => {
                  const onlyUnpriced = item.costUsd === 0 && item.unpricedTokens > 0
                  return (
                    <button
                      key={item.agent}
                      type="button"
                      className="ui-row usage-agent-row"
                      onClick={() => setSelectedAgent(item.agent)}
                    >
                      <AgentBadge agent={item.agent} size={30} />
                      <div className="ui-row-main">
                        <div className="usage-row-label truncate">{getAgentName(item.agent)}</div>
                        <div className="ui-row-sub">
                          {formatCompactTokens(item.totalTokens)} tokens
                          {item.unpricedTokens > 0 && !onlyUnpriced
                            ? ` · ${formatCompactTokens(item.unpricedTokens)} without a known price`
                            : ''}
                        </div>
                      </div>
                      <b className="usage-row-value">
                        {onlyUnpriced ? (
                          <span className="source-badge">Price unknown</span>
                        ) : (
                          formatUSD(item.costUsd)
                        )}
                      </b>
                      <ChevronRight size={16} strokeWidth={1.8} className="ui-row-chevron" aria-hidden="true" />
                    </button>
                  )
                })}
              </section>
            </>
          )}

          <div className="section-label usage-section-label">Plan limits</div>
          {visibleLimits.length > 0 ? (
            <div className="usage-limits-stack">
              {visibleLimits.map((entry) => (
                <AgentLimitsSection key={entry.agent} entry={entry} fullReport={data} />
              ))}
            </div>
          ) : (
            <section className="ui-group usage-limits-card" aria-label="Plan limits">
              <p className="hint usage-unavailable">
                Plan limits are not reported by {showAll ? 'these agents' : getAgentName(selectedAgent)}.
              </p>
            </section>
          )}

          <div className="section-label usage-section-label">Tokens</div>
          <section className="ui-group" aria-label="Token breakdown">
            <div className="ui-row ui-row-no-icon usage-token-row">
              <div className="ui-row-main">
                <div className="usage-row-label">Input</div>
              </div>
              <b className="usage-row-value">{formatCompactTokens(periodTotals.inputTokens)}</b>
            </div>
            <div className="ui-row ui-row-no-icon usage-token-row">
              <div className="ui-row-main">
                <div className="usage-row-label">Output</div>
              </div>
              <b className="usage-row-value">{formatCompactTokens(periodTotals.outputTokens)}</b>
            </div>
            <div className="ui-row ui-row-no-icon usage-token-row">
              <div className="ui-row-main">
                <div className="usage-row-label">Cache read</div>
              </div>
              <b className="usage-row-value">{formatCompactTokens(periodTotals.cacheReadTokens)}</b>
            </div>
            {periodTotals.cacheWriteTokens > 0 && (
              <div className="ui-row ui-row-no-icon usage-token-row">
                <div className="ui-row-main">
                  <div className="usage-row-label">Cache write</div>
                </div>
                <b className="usage-row-value">{formatCompactTokens(periodTotals.cacheWriteTokens)}</b>
              </div>
            )}
          </section>

          <div className="section-label usage-section-label usage-section-head">
            <span>By model · {periodLabel}</span>
            <button
              type="button"
              className="section-label-action usage-refresh-prices-btn"
              disabled={refreshingPrices}
              onClick={() => void refreshPrices()}
            >
              <RefreshCw size={12} strokeWidth={2} className={refreshingPrices ? 'usage-spin' : undefined} aria-hidden="true" />
              <span>{refreshingPrices ? 'Refreshing…' : 'Refresh prices'}</span>
            </button>
          </div>
          {priceError && <p className="form-error">{priceError}</p>}
          {priceNotice && <p className="form-success">{priceNotice}</p>}
          <section className="ui-group" aria-label="Usage by model">
            {data.models.length === 0 ? (
              <div className="usage-empty-note">
                {showAll
                  ? 'No model usage recorded yet.'
                  : `No token usage reported by ${getAgentName(selectedAgent)} yet.`}
              </div>
            ) : (
              data.models.map((item) => {
                const agentId = item.agent || 'claude'
                return (
                  <div key={`${agentId}:${item.model}`} className="ui-row usage-detail-row">
                    <AgentBadge agent={agentId} size={20} />
                    <div className="ui-row-main">
                      <div className="usage-row-label truncate">{item.model}</div>
                      <div className="ui-row-sub">
                        {showAll ? `${getAgentName(agentId)} · ` : ''}
                        {formatCompactTokens(item.totalTokens)} tokens
                      </div>
                    </div>
                    <b className="usage-row-value">
                      {item.priced ? formatUSD(item.costUsd) : <span className="source-badge">Price unknown</span>}
                    </b>
                  </div>
                )
              })
            )}
          </section>

          <div className="section-label usage-section-label">By project · {periodLabel}</div>
          <section className="ui-group" aria-label="Usage by project">
            {data.projects.length === 0 ? (
              <div className="usage-empty-note">No project usage recorded yet.</div>
            ) : (
              data.projects.map((item) => {
                const agentNames = (item.agents ?? []).map((id) => getAgentName(id))
                return (
                  <div key={item.id} className="ui-row ui-row-no-icon usage-detail-row">
                    <div className="ui-row-main">
                      <div className="usage-row-label truncate">{item.name}</div>
                      <div className="ui-row-sub truncate">
                        {formatCompactTokens(item.totalTokens)} tokens
                        {showAll && agentNames.length > 0 ? ` · ${agentNames.join(', ')}` : ''}
                      </div>
                    </div>
                    <b className="usage-row-value">{formatUSD(item.costUsd)}</b>
                  </div>
                )
              })
            )}
          </section>
        </div>
      )}
    </main>
  )
}

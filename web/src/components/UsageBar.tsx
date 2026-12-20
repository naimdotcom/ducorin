import { ChevronRight } from 'lucide-react'
import { Link } from 'wouter'
import { useApi } from '../api'
import { useLiveChanges } from '../live'
import type { UsageReport } from '../types'
import { formatResetTime, formatUSD, weeklyPace } from '../usageFormat'
import '../pages/usage.css'

const closeLimitThreshold = 70

type Props = {
  compact?: boolean
  slim?: boolean
  report?: UsageReport
  linkToPage?: boolean
}

export default function UsageBar({ compact = false, slim = false, report: externalReport, linkToPage = true }: Props) {
  const fetched = useApi<UsageReport>(externalReport ? null : '/api/usage')
  useLiveChanges(fetched.reload)
  const report = externalReport ?? fetched.data
  if (!report) return null

  const limits = report.planLimits
  const available = Boolean(limits?.rate_limits_available)
  const fiveHour = limits?.rate_limits.five_hour
  const sevenDay = limits?.rate_limits.seven_day
  const pace = sevenDay ? weeklyPace(sevenDay.utilization, sevenDay.resets_at) : null

  if (slim) {
    return (
      <Link href="/usage" className="usage-slim" aria-label="Plan limits">
        {available && (fiveHour || sevenDay) ? (
          <>
            {fiveHour && (
              <span className="usage-slim-item">
                <span>
                  5h <strong className="usage-slim-value">{Math.round(fiveHour.utilization)}%</strong>
                </span>
                <span className="usage-slim-track" aria-hidden="true">
                  <span
                    className={`usage-slim-fill${fiveHour.utilization >= closeLimitThreshold ? ' is-warn' : ''}`}
                    style={{ width: `${Math.min(100, Math.max(0, fiveHour.utilization))}%` }}
                  />
                </span>
              </span>
            )}
            {sevenDay && (
              <span className="usage-slim-item">
                <span>
                  Week{' '}
                  <strong className={`usage-slim-value${pace?.over || sevenDay.utilization >= closeLimitThreshold ? ' is-warn' : ''}`}>
                    {Math.round(sevenDay.utilization)}%
                  </strong>
                </span>
                <span className="usage-slim-track" aria-hidden="true">
                  <span
                    className={`usage-slim-fill${pace?.over || sevenDay.utilization >= closeLimitThreshold ? ' is-warn' : ''}`}
                    style={{ width: `${Math.min(100, Math.max(0, sevenDay.utilization))}%` }}
                  />
                </span>
              </span>
            )}
          </>
        ) : (
          <span className="usage-slim-fallback">Today {formatUSD(report.today.costUsd)}</span>
        )}
        <ChevronRight size={15} strokeWidth={1.9} className="usage-slim-chevron" aria-hidden="true" />
      </Link>
    )
  }

  if (compact) {
    return (
      <Link href="/usage" className="usage-compact" aria-label="Usage and cost">
        {available && (fiveHour || sevenDay) ? (
          <>
            {fiveHour && (
              <span className="usage-compact-item">
                <span className="usage-compact-label">5h</span>
                <span className="usage-compact-track">
                  <span
                    className={`usage-compact-fill${fiveHour.utilization >= closeLimitThreshold ? ' is-over' : ''}`}
                    style={{ width: `${Math.min(100, Math.max(0, fiveHour.utilization))}%` }}
                  />
                </span>
                <span>{Math.round(fiveHour.utilization)}%</span>
                <span className="hint">{formatResetTime(fiveHour.resets_at)}</span>
              </span>
            )}
            {sevenDay && (
              <span className="usage-compact-item">
                <span className="usage-compact-label">7d</span>
                <span className="usage-compact-track">
                  <span
                    className={`usage-compact-fill${pace?.over || sevenDay.utilization >= closeLimitThreshold ? ' is-over' : ''}`}
                    style={{ width: `${Math.min(100, Math.max(0, sevenDay.utilization))}%` }}
                  />
                  {pace && <span className="usage-pace-marker" style={{ left: `${pace.pacePercent}%` }} />}
                </span>
                <span className={pace?.over || sevenDay.utilization >= closeLimitThreshold ? 'usage-over-text' : ''}>
                  {Math.round(sevenDay.utilization)}%
                </span>
                {pace && (
                  <span className={pace.over ? 'usage-over-text' : 'hint'}>
                    {pace.over ? `+${pace.diffPercent}%` : `-${pace.diffPercent}%`}
                  </span>
                )}
              </span>
            )}
          </>
        ) : (
          <span className="hint">Limits unavailable · Today {formatUSD(report.today.costUsd)}</span>
        )}
      </Link>
    )
  }

  const content = (
    <section className="ui-group usage-limits-card" aria-label={available ? 'Plan limits' : 'Usage'}>
      {available && (fiveHour || sevenDay) ? (
        <>
          {fiveHour && (
            <WindowRow
              label="5-hour window"
              utilization={fiveHour.utilization}
              resetsAt={fiveHour.resets_at}
            />
          )}
          {sevenDay && (
            <WindowRow
              label="Weekly"
              utilization={sevenDay.utilization}
              resetsAt={sevenDay.resets_at}
              pacePercent={pace?.pacePercent}
              over={pace?.over}
              paceLabel={pace?.label}
            />
          )}
        </>
      ) : (
        <p className="hint usage-unavailable">
          {report.limitsError || `Plan limits unavailable (not on a subscription). Today ${formatUSD(report.today.costUsd)}.`}
        </p>
      )}
    </section>
  )

  if (!linkToPage) return content
  return (
    <Link href="/usage" className="usage-card-link">
      {content}
    </Link>
  )
}

function WindowRow({
  label,
  utilization,
  resetsAt,
  pacePercent,
  over,
  paceLabel,
}: {
  label: string
  utilization: number
  resetsAt: string
  pacePercent?: number
  over?: boolean
  paceLabel?: string
}) {
  const used = Math.min(100, Math.max(0, Math.round(utilization)))
  const isClose = used >= closeLimitThreshold || Boolean(over)
  const reset = formatResetTime(resetsAt)

  return (
    <div className="usage-limit-item">
      <div className="usage-limit-top">
        <span>{label}</span>
        <span className={isClose ? 'usage-limit-close' : undefined}>{used}%</span>
      </div>
      <div className="usage-limit-track">
        <div
          className={`usage-limit-fill${isClose ? ' is-close' : ''}`}
          style={{ width: `${used}%` }}
        />
        {pacePercent !== undefined && (
          <div
            className="usage-pace-marker"
            style={{ left: `${pacePercent}%` }}
            title={`Even pace: ${Math.round(pacePercent)}%`}
          />
        )}
      </div>
      {(reset || paceLabel) && (
        <div className="usage-limit-sub">
          {reset ? `Resets in ${reset}` : ''}
          {reset && paceLabel ? ' · ' : ''}
          {paceLabel ?? ''}
        </div>
      )}
    </div>
  )
}

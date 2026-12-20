export type CronPreset =
  | 'every_n_minutes'
  | 'hourly'
  | 'daily'
  | 'weekdays'
  | 'weekly'
  | 'monthly'
  | 'custom'

export type CronPresetState = {
  preset: CronPreset
  minutes: number
  hourMinute: number
  time: string // HH:MM
  weekday: number // 0..6
  monthDay: number // 1..28
  customCron: string
}

export const weekdayNames = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
] as const

function parseIntInRange(value: string, min: number, max: number): number | null {
  if (!/^\d+$/.test(value)) return null
  const num = Number(value)
  if (!Number.isInteger(num) || num < min || num > max) return null
  return num
}

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

export function formatTime(hour: number, minute: number): string {
  return `${pad2(hour)}:${pad2(minute)}`
}

export function parseTime(time: string): { hour: number; minute: number } {
  const [hStr = '8', mStr = '0'] = time.split(':')
  const hour = parseIntInRange(hStr, 0, 23) ?? 8
  const minute = parseIntInRange(mStr, 0, 59) ?? 0
  return { hour, minute }
}

export function parseCronPreset(cron: string): CronPresetState {
  const trimmed = cron.trim()
  const base: CronPresetState = {
    preset: 'custom',
    minutes: 15,
    hourMinute: 0,
    time: '08:00',
    weekday: 1,
    monthDay: 1,
    customCron: trimmed,
  }
  const parts = trimmed.split(/\s+/)
  if (parts.length !== 5) return base
  const [minField, hourField, dayField, monthField, weekdayField] = parts

  // */N * * * *
  if (hourField === '*' && dayField === '*' && monthField === '*' && weekdayField === '*') {
    if (minField.startsWith('*/')) {
      const interval = parseIntInRange(minField.slice(2), 1, 59)
      if (interval !== null) {
        return { ...base, preset: 'every_n_minutes', minutes: interval }
      }
    }
    const minute = parseIntInRange(minField, 0, 59)
    if (minute !== null) {
      return { ...base, preset: 'hourly', hourMinute: minute }
    }
  }

  const minute = parseIntInRange(minField, 0, 59)
  const hour = parseIntInRange(hourField, 0, 23)
  if (minute === null || hour === null || monthField !== '*') return base
  const time = formatTime(hour, minute)

  if (dayField === '*' && weekdayField === '*') {
    return { ...base, preset: 'daily', time }
  }
  if (dayField === '*' && weekdayField === '1-5') {
    return { ...base, preset: 'weekdays', time }
  }
  if (dayField === '*') {
    const weekday = parseIntInRange(weekdayField, 0, 6)
    if (weekday !== null) {
      return { ...base, preset: 'weekly', time, weekday }
    }
  }
  if (weekdayField === '*') {
    const monthDay = parseIntInRange(dayField, 1, 28)
    if (monthDay !== null) {
      return { ...base, preset: 'monthly', time, monthDay }
    }
  }

  return base
}

export function buildCronFromPreset(state: CronPresetState): string {
  const { hour, minute } = parseTime(state.time)
  switch (state.preset) {
    case 'every_n_minutes': {
      const n = Math.min(59, Math.max(1, Math.round(state.minutes || 1)))
      return `*/${n} * * * *`
    }
    case 'hourly': {
      const m = Math.min(59, Math.max(0, Math.round(state.hourMinute || 0)))
      return `${m} * * * *`
    }
    case 'daily':
      return `${minute} ${hour} * * *`
    case 'weekdays':
      return `${minute} ${hour} * * 1-5`
    case 'weekly': {
      const d = Math.min(6, Math.max(0, Math.round(state.weekday)))
      return `${minute} ${hour} * * ${d}`
    }
    case 'monthly': {
      const day = Math.min(28, Math.max(1, Math.round(state.monthDay || 1)))
      return `${minute} ${hour} ${day} * *`
    }
    case 'custom':
      return state.customCron.trim()
  }
}

export function describeCron(cron: string): string {
  const parsed = parseCronPreset(cron)
  switch (parsed.preset) {
    case 'every_n_minutes':
      return parsed.minutes === 1 ? 'Every 1 minute' : `Every ${parsed.minutes} minutes`
    case 'hourly':
      return `Every hour at :${pad2(parsed.hourMinute)}`
    case 'daily':
      return `Every day at ${parsed.time}`
    case 'weekdays':
      return `Weekdays at ${parsed.time}`
    case 'weekly':
      return `${weekdayNames[parsed.weekday]}s at ${parsed.time}`
    case 'monthly':
      return `Monthly on day ${parsed.monthDay} at ${parsed.time}`
    case 'custom':
      return `Custom: ${cron}`
  }
}

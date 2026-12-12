export type AlertLevel = 'normal' | 'warning' | 'danger'
export type AlertMetric = 'cpu' | 'memory' | 'disk'

export interface AlertThresholds {
  warning: number
  danger: number
}

/**
 * Thresholds are percentages of the values pushed by the monitor session:
 * cpu.usage, memory.usage (physical memory only) and disk.usage.
 */
export const ALERT_THRESHOLDS: Record<AlertMetric, AlertThresholds> = {
  cpu: { warning: 70, danger: 85 },
  memory: { warning: 75, danger: 90 },
  disk: { warning: 80, danger: 90 },
}

// A single poll frame is only 3s; a brief spike must not flash a warning.
export const ALERT_TRIGGER_FRAMES = 3

// Return below the threshold by this much before clearing an active alert,
// so a value sitting exactly on the line cannot toggle every other frame.
export const ALERT_HYSTERESIS = 5

const RANK: Record<AlertLevel, number> = {
  normal: 0,
  warning: 1,
  danger: 2,
}

export function normalizeUsage(value: unknown): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return 0
  return Math.max(0, value)
}

export function rawAlertLevel(metric: AlertMetric, value: number): AlertLevel {
  const thresholds = ALERT_THRESHOLDS[metric]
  if (value >= thresholds.danger) return 'danger'
  if (value >= thresholds.warning) return 'warning'
  return 'normal'
}

interface MetricState {
  level: AlertLevel
  candidate: AlertLevel
  streak: number
}

function freshState(): MetricState {
  return { level: 'normal', candidate: 'normal', streak: 0 }
}

export interface MonitorAlertTracker {
  /** Feed one poll frame; returns the level that should be displayed. */
  update(metric: AlertMetric, value: unknown): AlertLevel
  /** Current level without feeding a frame. */
  level(metric: AlertMetric): AlertLevel
  /** Drop all active alerts and streaks (session switch / cache restore). */
  reset(): void
}

export function createMonitorAlertTracker(): MonitorAlertTracker {
  const states: Record<AlertMetric, MetricState> = {
    cpu: freshState(),
    memory: freshState(),
    disk: freshState(),
  }

  function update(metric: AlertMetric, rawValue: unknown): AlertLevel {
    const value = normalizeUsage(rawValue)
    const next = rawAlertLevel(metric, value)
    const state = states[metric]

    // Rising: require consecutive frames at the higher level. A lower frame
    // in between resets the streak, so isolated spikes never trigger.
    if (RANK[next] > RANK[state.level]) {
      if (next === state.candidate) state.streak += 1
      else {
        state.candidate = next
        state.streak = 1
      }
      if (state.streak >= ALERT_TRIGGER_FRAMES) {
        state.level = next
        state.candidate = next
        state.streak = 0
      }
      return state.level
    }

    state.candidate = next
    state.streak = 0

    // Falling: keep the current level until the value clears the threshold
    // minus hysteresis, otherwise a value on the boundary oscillates.
    if (RANK[next] < RANK[state.level]) {
      const thresholds = ALERT_THRESHOLDS[metric]
      if (state.level === 'danger' && value >= thresholds.danger - ALERT_HYSTERESIS) {
        return state.level
      }
      if (state.level === 'warning' && value >= thresholds.warning - ALERT_HYSTERESIS) {
        return state.level
      }
      state.level = next
    }
    return state.level
  }

  return {
    update,
    level: (metric) => states[metric].level,
    reset: () => {
      states.cpu = freshState()
      states.memory = freshState()
      states.disk = freshState()
    },
  }
}

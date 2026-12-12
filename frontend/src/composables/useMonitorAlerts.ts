import { computed, ref } from 'vue'
import type { ComputedRef } from 'vue'
import { useI18n } from '../i18n'
import {
  ALERT_THRESHOLDS,
  createMonitorAlertTracker,
  normalizeUsage,
  rawAlertLevel,
} from '../utils/monitorAlerts'
import type { AlertLevel, AlertMetric } from '../utils/monitorAlerts'

const METRIC_NAME_KEY: Record<AlertMetric, string> = {
  cpu: 'monitor.cpu',
  // Physical memory only — swap is deliberately excluded from alerts.
  memory: 'companion.physMem',
  disk: 'monitor.disk',
}

const METRICS: AlertMetric[] = ['cpu', 'memory', 'disk']

function isAlertMetric(value: string): value is AlertMetric {
  return METRICS.includes(value as AlertMetric)
}

function levelClass(level: AlertLevel): string {
  return level === 'normal' ? '' : `is-${level}`
}

/**
 * Shared alert state for the monitor sidebar and the full monitor tab.
 * Each consumer owns one tracker and feeds it only real perf payloads;
 * restored cache snapshots never enter the state machine.
 */
export function useMonitorAlerts() {
  const { t } = useI18n()
  const tracker = createMonitorAlertTracker()
  const levels = ref<Record<AlertMetric, AlertLevel>>({
    cpu: 'normal',
    memory: 'normal',
    disk: 'normal',
  })

  function feed(frame: Partial<Record<AlertMetric, unknown>>): void {
    const next = { ...levels.value }
    for (const metric of METRICS) {
      if (metric in frame) next[metric] = tracker.update(metric, frame[metric])
    }
    levels.value = next
  }

  function reset(): void {
    tracker.reset()
    levels.value = { cpu: 'normal', memory: 'normal', disk: 'normal' }
  }

  function cssClass(metric: AlertMetric): string {
    return levelClass(levels.value[metric])
  }

  /** Class for a detail row (per-core / per-mount), without debounce. */
  function rawClass(metric: AlertMetric, value: unknown): string {
    return levelClass(rawAlertLevel(metric, normalizeUsage(value)))
  }

  function text(metric: AlertMetric, displayValue: string): string {
    const level = levels.value[metric]
    if (level === 'normal') return ''
    return t(level === 'danger' ? 'monitor.alert.danger' : 'monitor.alert.warning', {
      name: t(METRIC_NAME_KEY[metric]),
      value: displayValue,
      threshold: String(ALERT_THRESHOLDS[metric][level]),
      hint: t(`monitor.alert.${metric}Hint`),
    })
  }

  function selectionMetric(selection: string): AlertMetric | null {
    return isAlertMetric(selection) ? selection : null
  }

  return { levels, feed, reset, cssClass, rawClass, text, selectionMetric }
}

export interface MonitorAlertView {
  cssClass: ComputedRef<string>
  text: ComputedRef<string>
}

export function useAlertView(
  alerts: ReturnType<typeof useMonitorAlerts>,
  metric: AlertMetric,
  displayValue: () => string,
): MonitorAlertView {
  return {
    cssClass: computed(() => alerts.cssClass(metric)),
    text: computed(() => alerts.text(metric, displayValue())),
  }
}

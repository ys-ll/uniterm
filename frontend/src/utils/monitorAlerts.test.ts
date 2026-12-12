import { describe, expect, it } from 'vitest'
import {
  ALERT_THRESHOLDS,
  ALERT_TRIGGER_FRAMES,
  createMonitorAlertTracker,
  normalizeUsage,
  rawAlertLevel,
} from './monitorAlerts'

describe('monitor alert thresholds', () => {
  it('uses the documented defaults and ignores swap', () => {
    expect(ALERT_THRESHOLDS).toEqual({
      cpu: { warning: 70, danger: 85 },
      memory: { warning: 75, danger: 90 },
      disk: { warning: 80, danger: 90 },
    })
    expect(Object.keys(ALERT_THRESHOLDS)).toEqual(['cpu', 'memory', 'disk'])
  })

  it('classifies boundary values by metric', () => {
    expect(rawAlertLevel('cpu', 69.9)).toBe('normal')
    expect(rawAlertLevel('cpu', 70)).toBe('warning')
    expect(rawAlertLevel('cpu', 85)).toBe('danger')
    expect(rawAlertLevel('memory', 90)).toBe('danger')
    expect(rawAlertLevel('disk', 80)).toBe('warning')
  })

  it('normalizes unusable values without raising an alert', () => {
    expect(normalizeUsage(null)).toBe(0)
    expect(normalizeUsage(undefined)).toBe(0)
    expect(normalizeUsage(NaN)).toBe(0)
    expect(normalizeUsage(Infinity)).toBe(0)
    expect(normalizeUsage(-10)).toBe(0)
    expect(normalizeUsage(92.5)).toBe(92.5)
  })
})

describe('monitor alert tracker', () => {
  it('requires consecutive frames before raising an alert', () => {
    const tracker = createMonitorAlertTracker()
    expect(tracker.update('cpu', 92)).toBe('normal')
    expect(tracker.update('cpu', 92)).toBe('normal')
    expect(tracker.update('cpu', 92)).toBe('danger')
    expect(tracker.level('cpu')).toBe('danger')
  })

  it('resets the streak when a frame drops below the level', () => {
    const tracker = createMonitorAlertTracker()
    tracker.update('cpu', 92)
    tracker.update('cpu', 92)
    expect(tracker.update('cpu', 60)).toBe('normal')
    tracker.update('cpu', 92)
    tracker.update('cpu', 92)
    expect(tracker.update('cpu', 92)).toBe('danger')
  })

  it('raises a warning after the configured number of frames', () => {
    const tracker = createMonitorAlertTracker()
    for (let i = 0; i < ALERT_TRIGGER_FRAMES - 1; i++) {
      expect(tracker.update('memory', 78)).toBe('normal')
    }
    expect(tracker.update('memory', 78)).toBe('warning')
    expect(tracker.level('memory')).toBe('warning')
  })

  it('keeps danger inside the hysteresis band and clears it below', () => {
    const tracker = createMonitorAlertTracker()
    for (let i = 0; i < ALERT_TRIGGER_FRAMES; i++) tracker.update('disk', 95)
    expect(tracker.level('disk')).toBe('danger')

    expect(tracker.update('disk', 85)).toBe('danger')
    expect(tracker.update('disk', 80)).toBe('warning')
    expect(tracker.level('disk')).toBe('warning')
  })

  it('keeps warning inside the hysteresis band and clears it below', () => {
    const tracker = createMonitorAlertTracker()
    for (let i = 0; i < ALERT_TRIGGER_FRAMES; i++) tracker.update('cpu', 75)
    expect(tracker.level('cpu')).toBe('warning')

    expect(tracker.update('cpu', 66)).toBe('warning')
    expect(tracker.update('cpu', 64)).toBe('normal')
    expect(tracker.level('cpu')).toBe('normal')
  })

  it('tracks metrics independently and resets on session switch', () => {
    const tracker = createMonitorAlertTracker()
    for (let i = 0; i < ALERT_TRIGGER_FRAMES; i++) tracker.update('cpu', 92)
    expect(tracker.level('cpu')).toBe('danger')
    expect(tracker.level('memory')).toBe('normal')
    expect(tracker.level('disk')).toBe('normal')

    tracker.reset()
    expect(tracker.level('cpu')).toBe('normal')
    expect(tracker.update('cpu', 92)).toBe('normal')
  })
})

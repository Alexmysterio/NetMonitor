import { describe, expect, it } from 'vitest'
import { canonicalStatus, deviceTypeLabel, formatBps, formatDuration, statusClass } from './ui'

describe('ui helpers', () => {
  it('maps statuses to CSS classes', () => {
    expect(statusClass('down')).toBe('status-down')
    expect(statusClass('unknown-value')).toBe('status-unknown')
  })

  it('canonicalizes acknowledged critical states', () => {
    expect(canonicalStatus('down', true)).toBe('acknowledged')
    expect(canonicalStatus('unreachable', true)).toBe('acknowledged')
    expect(canonicalStatus('warning', true)).toBe('warning')
    expect(canonicalStatus('')).toBe('unknown')
  })

  it('formats device type labels', () => {
    expect(deviceTypeLabel('access_point')).toBe('Access Point')
    expect(deviceTypeLabel('')).toBe('Generic')
  })

  it('formats bitrates and durations', () => {
    expect(formatBps(0)).toBe('0 bps')
    expect(formatBps(950)).toBe('950 bps')
    expect(formatBps(1_500_000)).toBe('1.50 Mbps')
    expect(formatDuration(-1)).toBe('—')
    expect(formatDuration(59)).toBe('59s')
    expect(formatDuration(3661)).toBe('1h 1m')
  })
})

import { describe, expect, it } from 'vitest'
import { canonicalStatus, deviceTypeLabel, formatBps, formatDuration, formatMetricNumber, formatMetricValue, serviceValue, statusClass } from './ui'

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

  it('formats probe metrics and whole percentages', () => {
    expect(formatMetricNumber(42.6, '%')).toBe('43')
    expect(formatMetricValue(42.6, '%')).toBe('43%')
    expect(formatMetricValue(48.46, '°C')).toBe('48.5°C')
    expect(formatMetricValue(12.34, 'ms')).toBe('12.3 ms')
    expect(formatMetricValue(3, 'W')).toBe('3 W')
  })

  it('shows text probe values and zero values', () => {
    expect(serviceValue({ last_value: 0, last_value_text: '', unit: '%' })).toBe('0%')
    expect(serviceValue({ last_value: null, last_value_text: '4d 5h 12m', unit: '' })).toBe('4d 5h 12m')
    expect(serviceValue({ last_value: null, last_value_text: '', unit: 'ms' })).toBe('—')
  })
})

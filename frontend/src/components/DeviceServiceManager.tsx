import { useEffect, useState } from 'react'
import { Activity, AlertTriangle, Pencil, Plus, Trash2 } from 'lucide-react'
import { apiGet, apiSend } from '../api'
import { confirmAction } from '../confirm'
import type { DeviceService } from '../types'
import { Button, EmptyState, Field, Modal, Spinner, StatusDot } from '../ui'

type ServiceFormState = {
  custom_name: string
  interval_sec: number
  timeout_ms: number
  down_retries: number
  up_retries: number
  is_critical: boolean
  affects_device_status: boolean
  is_enabled: boolean
}

function serviceLabel(service: DeviceService): string {
  return service.name || service.probe_name || 'Sonda'
}

function serviceForm(service: DeviceService): ServiceFormState {
  return {
    custom_name: service.name || '',
    interval_sec: service.interval_sec || 30,
    timeout_ms: service.timeout_ms || 2000,
    down_retries: service.down_retries || 3,
    up_retries: service.up_retries || 1,
    is_critical: service.is_critical !== false,
    affects_device_status: service.affects_device_status !== false,
    is_enabled: service.is_enabled !== false,
  }
}

export default function DeviceServiceManager({
  deviceId,
  canEdit = false,
  selectedId,
  onSelect,
  onChanged,
}: {
  deviceId: string
  canEdit?: boolean
  selectedId?: string
  onSelect?: (service: DeviceService) => void
  onChanged?: () => void | Promise<void>
}) {
  const [services, setServices] = useState<DeviceService[]>([])
  const [probes, setProbes] = useState<any[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')
  const [addProbe, setAddProbe] = useState('')
  const [editing, setEditing] = useState<DeviceService | null>(null)
  const [form, setForm] = useState<ServiceFormState>({
    custom_name: '', interval_sec: 30, timeout_ms: 2000, down_retries: 3, up_retries: 1,
    is_critical: true, affects_device_status: true, is_enabled: true,
  })
  const [saving, setSaving] = useState(false)

  const reload = async () => {
    setLoading(true)
    setError('')
    try {
      setServices(await apiGet<DeviceService[]>(`/devices/${deviceId}/services`))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    let active = true
    setLoading(true)
    setError('')
    apiGet<DeviceService[]>(`/devices/${deviceId}/services`)
      .then(list => { if (active) setServices(list) })
      .catch(e => { if (active) setError((e as Error).message) })
      .finally(() => { if (active) setLoading(false) })
    return () => { active = false }
  }, [deviceId])

  useEffect(() => {
    if (!canEdit) return
    apiGet<any[]>('/probes').then(setProbes).catch(() => {})
  }, [canEdit])

  const notifyChanged = async () => {
    await reload()
    await onChanged?.()
  }

  const add = async () => {
    if (!addProbe) return
    setBusy('add')
    setError('')
    try {
      await apiSend(`/devices/${deviceId}/services`, 'POST', { probe_id: addProbe })
      setAddProbe('')
      await notifyChanged()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const openEdit = (service: DeviceService) => {
    setError('')
    setEditing(service)
    setForm(serviceForm(service))
  }

  const saveEdit = async () => {
    if (!editing) return
    if (form.interval_sec <= 0 || form.timeout_ms <= 0 || form.down_retries <= 0 || form.up_retries <= 0) {
      setError('Intervalo, timeout y reintentos deben ser mayores que 0')
      return
    }
    setSaving(true)
    setError('')
    try {
      await apiSend(`/devices/${deviceId}/services/${editing.id}`, 'PATCH', form)
      setEditing(null)
      await notifyChanged()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const remove = async (service: DeviceService) => {
    if (!await confirmAction(`¿Quitar la sonda "${serviceLabel(service)}" del dispositivo?`)) return
    setBusy('delete-' + service.id)
    setError('')
    try {
      await apiSend(`/devices/${deviceId}/services/${service.id}`, 'DELETE')
      await notifyChanged()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy('')
    }
  }

  const availableProbes = probes.filter(p => !services.some(s => s.probe_id === p.id))

  return (
    <div className="service-manager">
      {error && !editing && <div className="service-error"><AlertTriangle size={13} /> {error}</div>}
      {loading && !services.length ? (
        <div className="service-loading"><Spinner label="Cargando sondas…" /></div>
      ) : (
        <div className="service-list">
          {services.map(service => (
            <div
              key={service.id}
              className={`service-row service-manager-row ${selectedId === service.id ? 'active' : ''} ${onSelect ? 'selectable' : ''}`}
              role={onSelect ? 'button' : undefined}
              tabIndex={onSelect ? 0 : undefined}
              onClick={() => onSelect?.(service)}
              onKeyDown={e => {
                if (onSelect && (e.key === 'Enter' || e.key === ' ')) {
                  e.preventDefault()
                  onSelect(service)
                }
              }}
            >
              <StatusDot status={service.status} />
              <div className="service-row-main">
                <b>{serviceLabel(service)} <em className="service-probe-type">{service.probe_type}</em></b>
                <span>
                  cada {service.interval_sec}s · timeout {service.timeout_ms} ms · reintentos {service.down_retries}/{service.up_retries ?? 1}
                  {service.is_critical ? ' · crítica' : ''}
                  {service.is_enabled === false ? ' · pausada' : ''}
                </span>
              </div>
              <div className="service-row-value">
                {service.last_value ? service.last_value.toFixed(1) : '—'}<small>{service.unit}</small>
              </div>
              {canEdit && (
                <div className="service-row-actions" onClick={e => e.stopPropagation()} onKeyDown={e => e.stopPropagation()}>
                  <button type="button" title="Editar sonda" onClick={() => openEdit(service)} disabled={!!busy}>
                    <Pencil size={13} />
                  </button>
                  <button type="button" title="Quitar sonda" onClick={() => void remove(service)} disabled={busy === 'delete-' + service.id}>
                    <Trash2 size={13} />
                  </button>
                </div>
              )}
            </div>
          ))}
          {!services.length && (
            <EmptyState
              title="Sin sondas"
              message={canEdit ? 'Añade una sonda para empezar a monitorizar este equipo.' : 'Este dispositivo no tiene sondas asignadas.'}
              icon={<Activity size={22} />}
            />
          )}
        </div>
      )}

      {canEdit && (
        <div className="add-service-row">
          <select
            className="input"
            value={addProbe}
            onChange={e => setAddProbe(e.target.value)}
            disabled={busy === 'add' || !availableProbes.length}
            aria-label="Sonda a añadir"
          >
            <option value="">{availableProbes.length ? 'Añadir sonda…' : 'No hay más sondas disponibles'}</option>
            {availableProbes.map(p => (
              <option key={p.id} value={p.id}>{p.name} · {p.probe_type}</option>
            ))}
          </select>
          <Button variant="secondary" onClick={() => void add()} disabled={!addProbe || busy === 'add'} title="Añadir sonda">
            <Plus size={14} />
          </Button>
        </div>
      )}

      <Modal
        open={!!editing}
        onClose={() => { setEditing(null); setError('') }}
        title={`Editar sonda · ${editing ? serviceLabel(editing) : ''}`}
        subtitle={editing?.probe_name}
        width={560}
        footer={<>
          <Button variant="ghost" onClick={() => { setEditing(null); setError('') }}>Cancelar</Button>
          <Button variant="primary" onClick={() => void saveEdit()} disabled={saving}>{saving ? 'Guardando…' : 'Guardar cambios'}</Button>
        </>}
      >
        {error && <div className="service-error"><AlertTriangle size={13} /> {error}</div>}
        <div className="form-grid two">
          <Field label="Nombre personalizado" hint="Vacío para usar el nombre de la sonda.">
            <input className="input" value={form.custom_name} onChange={e => setForm({ ...form, custom_name: e.target.value })} />
          </Field>
          <Field label="Intervalo (s)">
            <input className="input" type="number" min={1} value={form.interval_sec} onChange={e => setForm({ ...form, interval_sec: Number(e.target.value) })} />
          </Field>
          <Field label="Timeout (ms)">
            <input className="input" type="number" min={1} value={form.timeout_ms} onChange={e => setForm({ ...form, timeout_ms: Number(e.target.value) })} />
          </Field>
          <Field label="Reintentos de caída">
            <input className="input" type="number" min={1} value={form.down_retries} onChange={e => setForm({ ...form, down_retries: Number(e.target.value) })} />
          </Field>
          <Field label="Reintentos de recuperación">
            <input className="input" type="number" min={1} value={form.up_retries} onChange={e => setForm({ ...form, up_retries: Number(e.target.value) })} />
          </Field>
        </div>
        <div className="check-row">
          <label><input type="checkbox" checked={form.is_critical} onChange={e => setForm({ ...form, is_critical: e.target.checked })} /> Crítica</label>
          <label><input type="checkbox" checked={form.affects_device_status} onChange={e => setForm({ ...form, affects_device_status: e.target.checked })} /> Afecta al estado del dispositivo</label>
          <label><input type="checkbox" checked={form.is_enabled} onChange={e => setForm({ ...form, is_enabled: e.target.checked })} /> Activa</label>
        </div>
      </Modal>
    </div>
  )
}

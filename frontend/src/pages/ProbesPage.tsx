import { useEffect, useState } from 'react'
import {
  Activity,
  Braces,
  Check,
  Code2,
  Cpu,
  FlaskConical,
  Globe,
  Mail,
  Network,
  Pencil,
  Play,
  Plus,
  Radar,
  Radio,
  Server,
  Terminal,
  Timer,
  Trash2,
  Wifi,
} from 'lucide-react'
import { apiGet, apiSend, getUser } from '../api'
import { confirmAction } from '../confirm'
import type { Device, FunctionDef, Probe } from '../types'
import { Button, EmptyState, Field, Modal, Spinner } from '../ui'

const PROBE_ICON: Record<string, React.ReactNode> = {
  icmp: <Wifi size={17} />,
  snmp: <Network size={17} />,
  tcp: <Network size={17} />,
  http: <Globe size={17} />,
  dns: <Radar size={17} />,
  function: <Code2 size={17} />,
  logic: <Cpu size={17} />,
  udp: <Radio size={17} />,
  ssh: <Terminal size={17} />,
  smtp: <Mail size={17} />,
  ftp: <Server size={17} />,
}

export default function ProbesPage() {
  const canEdit = getUser()?.role !== 'viewer'
  const [probes, setProbes] = useState<Probe[]>([])
  const [functions, setFunctions] = useState<FunctionDef[]>([])
  const [loading, setLoading] = useState(true)
  const [tab, setTab] = useState<'probes' | 'functions'>('probes')
  const [devices, setDevices] = useState<Device[]>([])
  const [dslTarget, setDslTarget] = useState<'available' | 'value' | 'warning' | 'error'>('value')
  const [dslDevice, setDslDevice] = useState('')
  const [dslTest, setDslTest] = useState('')
  const [probeOpen, setProbeOpen] = useState(false)
  const [probeEditing, setProbeEditing] = useState<Probe | null>(null)
  const [fnOpen, setFnOpen] = useState(false)
  const [fnEditing, setFnEditing] = useState<FunctionDef | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [form, setForm] = useState({
    name: '', type: 'icmp', description: '', config: '{}', available: '', warning: '', errorExpr: '',
    valueExpr: '', unit: 'ms', interval: 30, timeout: 2000, retries: 3,
  })
  const [fnForm, setFnForm] = useState({ name: '', description: '', expression: '', unit: '%' })

  const load = async () => {
    setLoading(true)
    try {
      const [p, f] = await Promise.all([
        apiGet<Probe[]>('/probes'),
        apiGet<FunctionDef[]>('/functions'),
      ])
      setProbes(p)
      setFunctions(f)
    } finally {
      setLoading(false)
    }
  }
  useEffect(() => { void load() }, [])

  useEffect(() => {
    if (!probeOpen) return
    apiGet<Device[]>('/devices').then(setDevices).catch(() => {})
    if (dslDevice === '' && devices[0]) setDslDevice(devices[0].id)
  }, [probeOpen])

  const openProbeModal = (probe?: Probe) => {
    setError('')
    setProbeEditing(probe || null)
    setForm(probe
      ? {
          name: probe.name, type: probe.probe_type, description: probe.description, config: JSON.stringify(probe.config || {}, null, 2),
          available: probe.available_expression || '', warning: probe.warning_expression, errorExpr: probe.error_expression, valueExpr: probe.value_expression,
          unit: probe.unit, interval: probe.default_interval_sec, timeout: probe.default_timeout_ms, retries: probe.default_down_retries,
        }
      : {
          name: '', type: 'icmp', description: '', config: '{}', available: '', warning: '', errorExpr: '',
          valueExpr: '', unit: 'ms', interval: 30, timeout: 2000, retries: 3,
        })
    setProbeOpen(true)
  }

  const saveProbe = async () => {
    setError('')
    setSaving(true)
    try {
      let config: unknown
      try { config = JSON.parse(form.config) } catch { throw new Error('El JSON de configuración no es válido') }
      const payload = {
        name: form.name, probe_type: form.type, description: form.description, config,
        available_expression: form.available,
        warning_expression: form.warning, error_expression: form.errorExpr, value_expression: form.valueExpr,
        unit: form.unit, default_interval_sec: form.interval, default_timeout_ms: form.timeout,
        default_down_retries: form.retries,
      }
      if (probeEditing) await apiSend(`/probes/${probeEditing.id}`, 'PUT', payload)
      else await apiSend('/probes', 'POST', payload)
      setProbeOpen(false)
      setProbeEditing(null)
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const deleteProbe = async (probe: Probe) => {
    if (!await confirmAction(`¿Eliminar la sonda "${probe.name}"?`)) return
    try {
      await apiSend(`/probes/${probe.id}`, 'DELETE')
      await load()
    } catch (e) {
      alert((e as Error).message)
    }
  }

  const openFunctionModal = (fn?: FunctionDef) => {
    setError('')
    setFnEditing(fn || null)
    setFnForm(fn
      ? { name: fn.name, description: fn.description || '', expression: fn.expression_code || '', unit: fn.unit || '' }
      : { name: '', description: '', expression: '', unit: '%' })
    setFnOpen(true)
  }

  const saveFunction = async () => {
    setError('')
    setSaving(true)
    try {
      const payload = {
        name: fnForm.name, description: fnForm.description, expression_code: fnForm.expression, unit: fnForm.unit,
      }
      if (fnEditing) await apiSend(`/functions/${fnEditing.id}`, 'PUT', payload)
      else await apiSend('/functions', 'POST', payload)
      setFnOpen(false)
      setFnEditing(null)
      setFnForm({ name: '', description: '', expression: '', unit: '%' })
      await load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const deleteFunction = async (fn: FunctionDef) => {
    if (!await confirmAction(`¿Eliminar la función "${fn.name}"? Las etiquetas y sondas que la usen dejarán de resolverla.`)) return
    try {
      await apiSend(`/functions/${fn.id}`, 'DELETE')
      await load()
    } catch (e) { setError((e as Error).message) }
  }

  const insertDsl = (snippet: string) => {
    const key = dslTarget === 'available' ? 'available' : dslTarget === 'warning' ? 'warning' : dslTarget === 'error' ? 'errorExpr' : 'valueExpr'
    setForm(prev => ({ ...prev, [key]: (prev as any)[key] ? `${(prev as any)[key]} ${snippet}` : snippet }))
  }

  const testDsl = async () => {
    setError(''); setDslTest('')
    try {
      const data = await apiSend<{ result: string; type: string }>('/tools/evaluate-dsl', 'POST', {
        device_id: dslDevice, expression: (form as any)[dslTarget === 'available' ? 'available' : dslTarget === 'warning' ? 'warning' : dslTarget === 'error' ? 'errorExpr' : 'valueExpr'],
      })
      setDslTest(`${data.result} (${data.type})`)
    } catch (e) { setError((e as Error).message) }
  }

  if (loading) return <div className="page-center"><Spinner /></div>

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <span className="eyebrow">Motor de monitorización</span>
          <h1>Sondas y funciones</h1>
          <p className="page-subtitle">Plantillas de chequeo reutilizables y expresiones SNMP estilo The Dude.</p>
        </div>
        <div className="page-head-actions">
          {canEdit && <>
            <Button variant="secondary" onClick={() => openFunctionModal()}><Braces size={15} /> Nueva función</Button>
            <Button variant="primary" onClick={() => openProbeModal()}><Plus size={15} /> Nueva sonda</Button>
          </>}
        </div>
      </div>

      <div className="segmented page-segmented">
        <button className={tab === 'probes' ? 'active' : ''} onClick={() => setTab('probes')}><Activity size={15} /> Sondas <span>{probes.length}</span></button>
        <button className={tab === 'functions' ? 'active' : ''} onClick={() => setTab('functions')}><Code2 size={15} /> Funciones <span>{functions.length}</span></button>
      </div>

      {tab === 'probes' ? (
        <div className="probe-grid">
          {probes.map(p => (
            <div className="probe-card" key={p.id}>
              <div className="probe-card-head">
                <div className={`probe-icon probe-${p.probe_type}`}>{PROBE_ICON[p.probe_type] || <Activity size={17} />}</div>
                <div><b>{p.name}</b><span>{p.probe_type.toUpperCase()} · cada {p.default_interval_sec}s</span></div>
                {p.is_builtin && <span className="builtin-pill">Built-in</span>}
              </div>
              <p>{p.description || 'Sin descripción.'}</p>
              <div className="probe-meta">
                <span><Timer size={12} /> {p.default_timeout_ms} ms</span>
                <span>{p.default_down_retries} reintentos</span>
                {p.unit && <span className="unit-chip">{p.unit}</span>}
              </div>
              {Object.keys(p.config || {}).length > 0 && (
                <div className="probe-config mono">{JSON.stringify(p.config, null, 0).slice(0, 120)}</div>
              )}
              {(p.available_expression || p.warning_expression || p.error_expression) && (
                <div className="probe-expr">
                  {p.available_expression && <div><span>AVAIL</span><code>{p.available_expression}</code></div>}
                  {p.warning_expression && <div><span>WARN</span><code>{p.warning_expression}</code></div>}
                  {p.error_expression && <div><span>ERR</span><code>{p.error_expression}</code></div>}
                </div>
              )}
              {canEdit && <div className="probe-card-actions">
                <Button variant="secondary" size="sm" onClick={() => openProbeModal(p)}><Pencil size={13} /> Editar</Button>
                {!p.is_builtin && <Button variant="danger" size="sm" onClick={() => deleteProbe(p)}><Trash2 size={13} /></Button>}
              </div>}
            </div>
          ))}
          {!probes.length && <EmptyState title="Sin sondas" message="Crea la primera sonda de monitorización." icon={<Activity size={24} />} />}
        </div>
      ) : (
        <div className="function-grid">
          {functions.map(f => (
            <div className="function-card" key={f.id}>
              <div className="function-head"><span className="fn-name">ƒ {f.name}()</span>{f.unit && <span className="unit-chip">{f.unit}</span>}{f.is_builtin && <span className="builtin-pill">Built-in</span>}</div>
              <p>{f.description || 'Función personalizada.'}</p>
              <pre>{f.expression_code}</pre>
              {canEdit && <div className="probe-card-actions">
                <Button variant="secondary" size="sm" onClick={() => openFunctionModal(f)}><Pencil size={13} /> Editar</Button>
                {!f.is_builtin && <Button variant="danger" size="sm" onClick={() => void deleteFunction(f)}><Trash2 size={13} /></Button>}
              </div>}
            </div>
          ))}
          {!functions.length && <EmptyState title="Sin funciones" message="Añade funciones DSL para reutilizar en etiquetas y sondas." icon={<Code2 size={24} />} />}
        </div>
      )}

      <Modal open={probeOpen} onClose={() => { setProbeOpen(false); setProbeEditing(null) }} title={probeEditing ? 'Editar sonda' : 'Nueva sonda'} subtitle="Plantilla reutilizable. Después se asigna a uno o varios equipos." width={680} footer={<><Button variant="ghost" onClick={() => { setProbeOpen(false); setProbeEditing(null) }}>Cancelar</Button><Button variant="primary" onClick={saveProbe} disabled={saving}>{saving ? 'Guardando…' : probeEditing ? 'Guardar cambios' : 'Crear sonda'}</Button></>}>
        <div className="form-grid two">
          <Field label="Nombre"><input className="input" value={form.name} onChange={e => setForm({ ...form, name: e.target.value })} placeholder="SNMP Temperatura" autoFocus /></Field>
          <Field label="Tipo"><select className="input" value={form.type} onChange={e => setForm({ ...form, type: e.target.value })}><option value="icmp">ICMP</option><option value="snmp">SNMP</option><option value="tcp">TCP</option><option value="http">HTTP</option><option value="dns">DNS</option><option value="udp">UDP</option><option value="ssh">SSH</option><option value="smtp">SMTP</option><option value="ftp">FTP</option><option value="function">Función</option><option value="logic">Lógica AND/OR</option></select></Field>
          <Field label="Descripción"><input className="input" value={form.description} onChange={e => setForm({ ...form, description: e.target.value })} /></Field>
          <Field label="Unidad"><input className="input" value={form.unit} onChange={e => setForm({ ...form, unit: e.target.value })} placeholder="ms, %, °C" /></Field>
          <Field label="Intervalo (s)"><input className="input" type="number" value={form.interval} onChange={e => setForm({ ...form, interval: Number(e.target.value) })} /></Field>
          <Field label="Tiempo máximo (ms)"><input className="input" type="number" value={form.timeout} onChange={e => setForm({ ...form, timeout: Number(e.target.value) })} /></Field>
          <Field label="Reintentos"><input className="input" type="number" value={form.retries} onChange={e => setForm({ ...form, retries: Number(e.target.value) })} /></Field>
        </div>
        <Field label="Configuración JSON" hint={form.type === 'logic'
          ? 'Lógica: {"mode":"all","service_ids":[]}. "all" exige que todos los hijos estén OK; "any" basta con uno. Sin service_ids evalúa el equipo; con scope "map"/"submap" agrega todos los servicios del mapa o de sus submapas.'
          : 'Ej. {"oids":["1.3.6.1.2.1.1.3.0"]} o {"walks":["1.3.6.1.2.1.25.3.3.1.2"]}'}>
          <textarea className="input textarea mono" rows={4} value={form.config} onChange={e => setForm({ ...form, config: e.target.value })} />
        </Field>
        <div className="expr-grid">
          <Field label="Disponibilidad (available)" hint="Si devuelve false o vacío, la sonda pasa a caída. Admite RTT, Value, Loss, Status, Message y oid()."><input className="input mono" value={form.available} onChange={e => setForm({ ...form, available: e.target.value })} placeholder='RTT < 200 && Status == "up"' /></Field>
          <Field label="Valor a graficar" hint="Número o expresión con Value, RTT, Loss, oid()…"><input className="input mono" value={form.valueExpr} onChange={e => setForm({ ...form, valueExpr: e.target.value })} placeholder='oid("1.3.6.1.4.1...")' /></Field>
          <Field label="Expresión de advertencia"><input className="input mono" value={form.warning} onChange={e => setForm({ ...form, warning: e.target.value })} placeholder='if(RTT > 150, "Latencia alta", "")' /></Field>
          <Field label="Expresión de error"><input className="input mono" value={form.errorExpr} onChange={e => setForm({ ...form, errorExpr: e.target.value })} placeholder='if(Loss >= 50, "Pérdida total", "")' /></Field>
        </div>

        <div className="dsl-builder">
          <div className="dsl-builder-head">
            <b><FlaskConical size={14} /> Constructor DSL</b>
            <select className="input" value={dslTarget} onChange={e => setDslTarget(e.target.value as any)}>
              <option value="available">Disponibilidad</option>
              <option value="value">Valor</option>
              <option value="warning">Advertencia</option>
              <option value="error">Error</option>
            </select>
            <select className="input" value={dslDevice} onChange={e => setDslDevice(e.target.value)}>
              <option value="">Equipo para probar…</option>
              {devices.map(d => <option key={d.id} value={d.id}>{d.name}</option>)}
            </select>
            <Button variant="secondary" size="sm" onClick={testDsl} disabled={!dslDevice}><Play size={13} /> Probar</Button>
          </div>
          <div className="dsl-palette">
            {['oid("1.3.6.1.2.1.1.3.0")', 'rate("1.3.6.1.2.1.2.2.1.10.1")', 'if(oid("...") > 0, "OK", "FALLO")', 'round(oid("...") / 10, 1)', 'avg(oid_column("..."))', 'uptime_format(oid("1.3.6.1.2.1.1.3.0"))'].map(snippet => (
              <button key={snippet} className="dsl-chip mono" onClick={() => insertDsl(snippet)}>{snippet.split('(')[0]}()</button>
            ))}
          </div>
          {dslTest && <div className="dsl-result mono"><Check size={13} /> {dslTest}</div>}
        </div>
        {error && <div className="form-error">{error}</div>}
      </Modal>

      <Modal open={fnOpen} onClose={() => { setFnOpen(false); setFnEditing(null) }} title={fnEditing ? 'Editar función DSL' : 'Nueva función DSL'} subtitle="Se podrá usar como [nombre()] en etiquetas y sondas." footer={<><Button variant="ghost" onClick={() => { setFnOpen(false); setFnEditing(null) }}>Cancelar</Button><Button variant="primary" onClick={saveFunction} disabled={saving}>{saving ? 'Guardando…' : fnEditing ? 'Guardar cambios' : 'Crear función'}</Button></>}>
        <div className="form-grid two">
          <Field label="Nombre" hint="Sin paréntesis ni espacios."><input className="input mono" value={fnForm.name} onChange={e => setFnForm({ ...fnForm, name: e.target.value })} placeholder="temp_chasis" autoFocus /></Field>
          <Field label="Unidad"><input className="input" value={fnForm.unit} onChange={e => setFnForm({ ...fnForm, unit: e.target.value })} /></Field>
        </div>
        <Field label="Descripción"><input className="input" value={fnForm.description} onChange={e => setFnForm({ ...fnForm, description: e.target.value })} /></Field>
        <Field label="Expresión" hint="Funciones disponibles: oid(), oid_column(), rate(), if(), concatenate(), round(), avg(), bitrate(), uptime_format().">
          <textarea className="input textarea mono" rows={4} value={fnForm.expression} onChange={e => setFnForm({ ...fnForm, expression: e.target.value })} placeholder='round(oid("1.3.6.1.4.1.14988.1.1.3.10.0") / 10, 1)' />
        </Field>
        {error && <div className="form-error">{error}</div>}
      </Modal>
    </div>
  )
}

import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  Activity,
  AlertTriangle,
  BookOpen,
  Braces,
  Check,
  ChevronDown,
  ChevronRight,
  Pencil,
  Plus,
  Search,
  Shield,
  Trash2,
  Upload,
} from 'lucide-react'
import { apiGet, apiSend, getUser } from '../api'
import { confirmAction } from '../confirm'
import type { SnmpProfile } from '../types'
import { Button, EmptyState, Field, Modal, Spinner } from '../ui'

type MibObject = { module: string; oid: string; name: string; syntax: string; access: string; description?: string }

function mibFunctionName(name: string) {
  let out = (name || '').toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_+|_+$/g, '').replace(/_+/g, '_')
  if (!out || /^[0-9]/.test(out)) out = `mib_${out}`
  return out
}

function buildMibTree(objects: MibObject[]) {
  type Node = { segment: string; oid: string; object?: MibObject; children: Map<string, Node> }
  const root: Node = { segment: '', oid: '', children: new Map() }
  for (const obj of objects) {
    let node = root
    let oid = ''
    for (const segment of obj.oid.split('.')) {
      oid = oid ? `${oid}.${segment}` : segment
      if (!node.children.has(segment)) node.children.set(segment, { segment, oid, children: new Map() })
      node = node.children.get(segment)!
    }
    node.object = obj
  }
  return root
}

function MibTreeNode({ node, depth, selected, onSelect }: { node: any; depth: number; selected: MibObject | null; onSelect: (o: MibObject) => void }) {
  const [open, setOpen] = useState(depth < 3)
  const children = Array.from(node.children.values()) as any[]
  const isSelected = selected?.oid === node.oid && !!node.object
  return (
    <div>
      <div className={`mib-tree-row ${isSelected ? 'selected' : ''}`} style={{ paddingLeft: 8 + depth * 14 }} onClick={() => node.object && onSelect(node.object)}>
        <button className="mib-tree-toggle" onClick={e => { e.stopPropagation(); setOpen(!open) }} disabled={!children.length}>
          {children.length ? (open ? <ChevronDown size={12} /> : <ChevronRight size={12} />) : <span />}
        </button>
        <span className="mono mib-tree-oid">{node.segment}</span>
        <span className="mib-tree-name">{node.object?.name || (children.length ? `${children.length} nodos` : '')}</span>
        {node.object?.access && <small>{node.object.access}</small>}
      </div>
      {open && children.map((child: any) => (
        <MibTreeNode key={child.oid} node={child} depth={depth + 1} selected={selected} onSelect={onSelect} />
      ))}
    </div>
  )
}

export default function SnmpPage() {
  const sessionUser = getUser()
  const isAdmin = sessionUser?.role === 'admin'
  const canEdit = sessionUser?.role !== 'viewer'
  const [params, setParams] = useSearchParams()
  const tab = params.get('tab') === 'mibs' ? 'mibs' : 'profiles'

  const [profiles, setProfiles] = useState<SnmpProfile[]>([])
  const [snmpRefresh, setSnmpRefresh] = useState({ system_sec: 300, interfaces_sec: 60, ips_sec: 300, arp_sec: 300, routes_sec: 600 })
  const [profileOpen, setProfileOpen] = useState(false)
  const [profileEditing, setProfileEditing] = useState<SnmpProfile | null>(null)
  const [profileForm, setProfileForm] = useState({ name: '', version: 'v2c', community: 'public', port: 161, user: '', security: 'authPriv', context: '', auth: 'SHA', authPass: '', priv: 'AES', privPass: '', isDefault: false })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const [mibs, setMibs] = useState<any[]>([])
  const [mibObjects, setMibObjects] = useState<MibObject[]>([])
  const [mibQ, setMibQ] = useState('')
  const [mibModule, setMibModule] = useState('')
  const [mibSelected, setMibSelected] = useState<MibObject | null>(null)
  const [mibLoading, setMibLoading] = useState(false)
  const [mibImporting, setMibImporting] = useState(false)
  const [mibResult, setMibResult] = useState('')
  const [mibError, setMibError] = useState('')
  const [busy, setBusy] = useState('')
  const mibRef = useRef<HTMLInputElement>(null)

  const [labelOpen, setLabelOpen] = useState(false)
  const [labelMaps, setLabelMaps] = useState<any[]>([])
  const [labelMapID, setLabelMapID] = useState('')
  const [labelElements, setLabelElements] = useState<any[]>([])
  const [labelElementID, setLabelElementID] = useState('')

  const loadProfiles = async () => {
    const [p, rf] = await Promise.all([
      apiGet<SnmpProfile[]>('/snmp-profiles'),
      apiGet<any>('/settings/snmp-refresh').catch(() => null),
    ])
    setProfiles(p)
    if (rf) setSnmpRefresh({ system_sec: rf.system_sec, interfaces_sec: rf.interfaces_sec, ips_sec: rf.ips_sec, arp_sec: rf.arp_sec, routes_sec: rf.routes_sec })
  }

  const loadMibs = async () => {
    setMibs(await apiGet<any[]>('/mibs').catch(() => []))
  }

  useEffect(() => {
    setLoading(true)
    Promise.all([loadProfiles(), loadMibs()]).finally(() => setLoading(false))
  }, [])

  const loadMibObjects = async (q = mibQ, module = mibModule) => {
    setMibLoading(true)
    try {
      const query = new URLSearchParams({ q, limit: '1500' })
      if (module) query.set('module', module)
      setMibObjects(await apiGet<MibObject[]>(`/mibs/objects?${query.toString()}`))
    } catch {
      setMibObjects([])
    } finally {
      setMibLoading(false)
    }
  }

  useEffect(() => {
    if (tab !== 'mibs' || mibObjects.length) return
    void loadMibObjects('', '')
  }, [tab])

  const switchTab = (next: 'profiles' | 'mibs') => {
    setError('')
    setMibError('')
    setParams(next === 'mibs' ? { tab: 'mibs' } : {})
  }

  const saveSNMPRefresh = async () => {
    setSaving(true); setError('')
    try {
      const saved = await apiSend<any>('/settings/snmp-refresh', 'PUT', snmpRefresh)
      setSnmpRefresh(saved)
    } catch (e) { setError((e as Error).message) } finally { setSaving(false) }
  }

  const openProfileModal = (profile?: SnmpProfile) => {
    setError('')
    setProfileEditing(profile || null)
    setProfileForm(profile
      ? { name: profile.name, version: profile.version, community: profile.community, port: profile.port,
          user: profile.v3_username || '', security: profile.v3_security_level || 'authPriv',
          context: profile.v3_context_name || '', auth: profile.v3_auth_protocol || 'SHA', authPass: '',
          priv: profile.v3_priv_protocol || 'AES', privPass: '', isDefault: !!profile.is_default }
      : { name: '', version: 'v2c', community: 'public', port: 161, user: '', security: 'authPriv', context: '', auth: 'SHA', authPass: '', priv: 'AES', privPass: '', isDefault: false })
    setProfileOpen(true)
  }

  const saveProfile = async () => {
    setError(''); setSaving(true)
    try {
      const payload = {
        name: profileForm.name, version: profileForm.version, community: profileForm.community, port: profileForm.port,
        v3_username: profileForm.user,
        v3_security_level: profileForm.version === 'v3' ? profileForm.security : '',
        v3_context_name: profileForm.version === 'v3' ? profileForm.context : '',
        v3_auth_protocol: profileForm.auth, v3_auth_pass: profileForm.authPass,
        v3_priv_protocol: profileForm.priv, v3_priv_pass: profileForm.privPass,
        is_default: profileForm.isDefault,
      }
      if (profileEditing) await apiSend(`/snmp-profiles/${profileEditing.id}`, 'PUT', payload)
      else await apiSend('/snmp-profiles', 'POST', payload)
      setProfileOpen(false); setProfileEditing(null); await loadProfiles()
    } catch (e) { setError((e as Error).message) } finally { setSaving(false) }
  }

  const deleteProfile = async (profile: SnmpProfile) => {
    if (!await confirmAction(`¿Eliminar el perfil SNMP "${profile.name}"? Los dispositivos que lo usen quedarán sin perfil.`)) return
    await apiSend(`/snmp-profiles/${profile.id}`, 'DELETE')
    await loadProfiles()
  }

  const toggleProfileDefault = async (profile: SnmpProfile) => {
    setError('')
    try {
      await apiSend(`/snmp-profiles/${profile.id}`, 'PUT', {
        name: profile.name, version: profile.version, port: profile.port, community: profile.community,
        v3_username: profile.v3_username || '', v3_security_level: profile.v3_security_level || '',
        v3_auth_protocol: profile.v3_auth_protocol || '', v3_priv_protocol: profile.v3_priv_protocol || '',
        v3_context_name: profile.v3_context_name || '', is_default: !profile.is_default,
      })
      await loadProfiles()
    } catch (e) { setError((e as Error).message) }
  }

  const importMIB = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(event.target.files || [])
    event.target.value = ''
    if (!files.length) return
    setMibError(''); setMibResult(''); setMibImporting(true)
    try {
      const modules = await Promise.all(files.map(async file => ({
        module: file.name.replace(/\.(mib|txt|my)$/i, ''),
        content: await file.text(),
      })))
      const data = await apiSend<{ modules: Record<string, number> }>('/mibs/import-batch', 'POST', { modules })
      const total = Object.values(data.modules).reduce((a, b) => a + b, 0)
      setMibResult(`${Object.keys(data.modules).length} módulos · ${total} objetos importados`)
      await loadMibs()
      await loadMibObjects('', '')
    } catch (e) {
      setMibError((e as Error).message)
    } finally {
      setMibImporting(false)
    }
  }

  const deleteMIB = async (module: string) => {
    if (!await confirmAction(`¿Eliminar el módulo MIB ${module}?`)) return
    await apiSend(`/mibs/${encodeURIComponent(module)}`, 'DELETE')
    if (mibModule === module) setMibModule('')
    setMibSelected(null)
    await loadMibs()
    await loadMibObjects(mibQ, mibModule === module ? '' : mibModule)
  }

  const createFunctionFromMib = async (obj: MibObject) => {
    setMibError(''); setMibResult(''); setBusy(`fn-${obj.oid}`)
    const name = mibFunctionName(obj.name)
    const oid = obj.oid.endsWith('.0') ? obj.oid : obj.oid + '.0'
    try {
      await apiSend('/functions', 'POST', {
        name, description: `${obj.module} · ${obj.name}`, expression_code: `oid("${oid}")`, unit: '',
      })
      setMibResult(`Función [${name}()] creada. Puedes ajustarla en Sondas y funciones.`)
    } catch (e) {
      setMibError((e as Error).message)
    } finally { setBusy('') }
  }

  const createProbeFromMib = async (obj: MibObject) => {
    setMibError(''); setMibResult(''); setBusy(`probe-${obj.oid}`)
    const oid = obj.oid.endsWith('.0') ? obj.oid : obj.oid + '.0'
    try {
      await apiSend('/probes', 'POST', {
        name: `SNMP · ${obj.name}`, probe_type: 'snmp', description: `${obj.module} · ${obj.oid}`,
        config: { oids: [oid] }, available_expression: '', warning_expression: '', error_expression: '',
        value_expression: `oid("${oid}")`, unit: '', default_interval_sec: 60, default_timeout_ms: 2500, default_down_retries: 2,
      })
      setMibResult(`Sonda «SNMP · ${obj.name}» creada. Asígnala a dispositivos desde Sondas y funciones.`)
    } catch (e) {
      setMibError((e as Error).message)
    } finally { setBusy('') }
  }

  const loadLabelElements = async (mapId: string) => {
    const canvas = await apiGet<any>(`/maps/${mapId}/canvas`)
    setLabelElements((canvas.elements || []).filter((e: any) => e.element_type === 'device' && e.device_id))
  }

  const openMibLabel = async (obj: MibObject) => {
    setMibSelected(obj)
    setError('')
    try {
      const maps = await apiGet<any[]>('/maps')
      setLabelMaps(maps)
      setLabelMapID(maps[0]?.id || '')
      setLabelElementID('')
      setLabelElements([])
      setLabelOpen(true)
      if (maps[0]) await loadLabelElements(maps[0].id)
    } catch (e) { setError((e as Error).message) }
  }

  const applyMibLabel = async () => {
    if (!mibSelected || !labelMapID || !labelElementID) return
    setSaving(true); setError('')
    try {
      const data = await apiSend<{ function: string }>('/mibs/label', 'POST', {
        oid: mibSelected.oid, name: mibSelected.name, map_id: labelMapID, element_id: labelElementID,
      })
      setLabelOpen(false)
      setMibResult(`Función [${data.function}()] añadida a la etiqueta del elemento.`)
    } catch (e) { setError((e as Error).message) } finally { setSaving(false) }
  }

  const mibTree = useMemo(() => buildMibTree(mibObjects), [mibObjects])

  if (loading) return <div className="page-center"><Spinner /></div>

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <span className="eyebrow">Red y SNMP</span>
          <h1>SNMP y MIBs</h1>
          <p className="page-subtitle">Credenciales SNMP v1/v2c/v3, intervalos de refresco y catálogo MIB para explorar OIDs y crear sondas o funciones.</p>
        </div>
        <div className="page-head-actions">
          {tab === 'profiles' && isAdmin && <Button variant="primary" onClick={() => openProfileModal()}><Plus size={15} /> Nuevo perfil</Button>}
          {tab === 'mibs' && canEdit && (
            <>
              <Button variant="primary" onClick={() => mibRef.current?.click()} disabled={mibImporting}>
                <Upload size={14} /> {mibImporting ? 'Importando…' : 'Importar MIB'}
              </Button>
              <input ref={mibRef} type="file" multiple accept=".mib,.txt,.my,text/plain" hidden onChange={importMIB} />
            </>
          )}
        </div>
      </div>

      <div className="segmented page-segmented">
        <button className={tab === 'profiles' ? 'active' : ''} onClick={() => switchTab('profiles')}><Shield size={15} /> Perfiles SNMP <span>{profiles.length}</span></button>
        <button className={tab === 'mibs' ? 'active' : ''} onClick={() => switchTab('mibs')}><BookOpen size={15} /> Catálogo MIB <span>{mibs.length}</span></button>
      </div>

      {error && !profileOpen && !labelOpen && <div className="form-error"><AlertTriangle size={14} /> {error}</div>}

      {tab === 'profiles' && (
        <div className="settings-grid">
          <div className="settings-card" style={{ gridColumn: '1 / -1' }}>
            <div className="settings-icon purple"><Shield size={17} /></div>
            <div className="settings-card-main">
              <div className="settings-card-title"><b>Refresco SNMP global</b></div>
              <span className="settings-type">Los dispositivos sin intervalos propios heredan estos valores. `0` = solo manual.</span>
              <div className="form-grid two" style={{ marginTop: 8 }}>
                <Field label="Sistema (s)"><input className="input" type="number" min={0} max={86400} value={snmpRefresh.system_sec} onChange={e => setSnmpRefresh({ ...snmpRefresh, system_sec: Number(e.target.value) })} /></Field>
                <Field label="Interfaces (s)"><input className="input" type="number" min={0} max={86400} value={snmpRefresh.interfaces_sec} onChange={e => setSnmpRefresh({ ...snmpRefresh, interfaces_sec: Number(e.target.value) })} /></Field>
                <Field label="IPs (s)"><input className="input" type="number" min={0} max={86400} value={snmpRefresh.ips_sec} onChange={e => setSnmpRefresh({ ...snmpRefresh, ips_sec: Number(e.target.value) })} /></Field>
                <Field label="ARP (s)"><input className="input" type="number" min={0} max={86400} value={snmpRefresh.arp_sec} onChange={e => setSnmpRefresh({ ...snmpRefresh, arp_sec: Number(e.target.value) })} /></Field>
                <Field label="Rutas (s)"><input className="input" type="number" min={0} max={86400} value={snmpRefresh.routes_sec} onChange={e => setSnmpRefresh({ ...snmpRefresh, routes_sec: Number(e.target.value) })} /></Field>
              </div>
              <div className="settings-card-actions">{canEdit && <Button variant="primary" size="sm" onClick={saveSNMPRefresh} disabled={saving}>Guardar intervalos</Button>}</div>
            </div>
          </div>
          {profiles.map(p => (
            <div className="settings-card" key={p.id}>
              <div className="settings-icon purple"><Shield size={17} /></div>
              <div className="settings-card-main">
                <div className="settings-card-title"><b>{p.name}</b>{p.is_default && <span className="builtin-pill">default</span>}</div>
                <span className="settings-type">{p.version} · puerto {p.port} · timeout {p.timeout_ms} ms</span>
                <code>community: {p.version === 'v3' ? `user ${p.v3_username} (${p.v3_security_level})` : p.community}</code>
                {isAdmin && <div className="settings-card-actions">
                  <Button variant="secondary" size="sm" onClick={() => toggleProfileDefault(p)}>{p.is_default ? 'Quitar predeterminado' : 'Marcar predeterminado'}</Button>
                  <Button variant="secondary" size="sm" onClick={() => openProfileModal(p)}><Pencil size={13} /> Editar</Button>
                  <Button variant="danger" size="sm" onClick={() => deleteProfile(p)}><Trash2 size={13} /></Button>
                </div>}
              </div>
            </div>
          ))}
          {isAdmin && <button className="settings-card add-card" onClick={() => openProfileModal()}><Plus size={18} /><span>Nuevo perfil SNMP</span></button>}
        </div>
      )}

      {tab === 'mibs' && (
        <div className="mib-browser">
          <div className="mib-modules">
            {mibs.map(m => (
              <div className="mib-module-chip" key={m.module}>
                <BookOpen size={13} />
                <b>{m.module}</b>
                <span>{m.objects} objetos</span>
                {canEdit && <button onClick={() => void deleteMIB(m.module)} title={`Eliminar módulo ${m.module}`} aria-label={`Eliminar módulo ${m.module}`}><Trash2 size={12} /></button>}
              </div>
            ))}
            {!mibs.length && <span className="muted small">Aún no hay módulos MIB importados. Importa el fichero .mib o .txt para empezar.</span>}
          </div>
          {mibError && <div className="form-error"><AlertTriangle size={14} /> {mibError}</div>}
          {mibResult && <div className="notice-ok"><Check size={14} /> <span>{mibResult}</span></div>}
          <div className="mib-toolbar">
            <div className="search-inline">
              <Search size={15} />
              <input className="input" value={mibQ} onChange={e => setMibQ(e.target.value)} placeholder="Buscar por nombre u OID…" onKeyDown={e => { if (e.key === 'Enter') void loadMibObjects() }} />
            </div>
            <select className="input" value={mibModule} onChange={e => { setMibModule(e.target.value); void loadMibObjects(mibQ, e.target.value) }}>
              <option value="">Todos los módulos</option>
              {mibs.map(m => <option key={m.module} value={m.module}>{m.module} ({m.objects})</option>)}
            </select>
            <Button variant="secondary" onClick={() => loadMibObjects()} disabled={mibLoading}><Search size={14} /> {mibLoading ? 'Buscando…' : 'Buscar'}</Button>
          </div>
          <div className="mib-layout">
            <div className="mib-tree">
              {mibLoading ? <Spinner label="Cargando objetos" /> : (
                Array.from((mibTree.children as Map<string, any>).values()).map((child: any) => (
                  <MibTreeNode key={child.oid} node={child} depth={0} selected={mibSelected} onSelect={setMibSelected} />
                ))
              )}
              {!mibObjects.length && !mibLoading && <EmptyState title="Sin objetos MIB" message="Importa una MIB o busca por nombre para explorar su árbol." icon={<BookOpen size={22} />} />}
            </div>
            <div className="mib-detail">
              {mibSelected ? (
                <>
                  <span className="eyebrow">{mibSelected.module}</span>
                  <h3>{mibSelected.name}</h3>
                  <div className="mono mib-oid">{mibSelected.oid}</div>
                  <div className="mib-chips"><span>{mibSelected.syntax}</span><span>{mibSelected.access}</span></div>
                  <p>{mibSelected.description || 'Sin descripción en la MIB.'}</p>
                  {canEdit && <div className="mib-actions">
                    <Button variant="secondary" size="sm" onClick={() => createFunctionFromMib(mibSelected)} disabled={!!busy}><Braces size={13} /> {busy === `fn-${mibSelected.oid}` ? 'Creando…' : 'Crear función'}</Button>
                    <Button variant="secondary" size="sm" onClick={() => createProbeFromMib(mibSelected)} disabled={!!busy}><Activity size={13} /> {busy === `probe-${mibSelected.oid}` ? 'Creando…' : 'Crear sonda'}</Button>
                    <Button variant="primary" size="sm" onClick={() => openMibLabel(mibSelected)}><Plus size={13} /> Añadir a etiqueta</Button>
                  </div>}
                </>
              ) : (
                <EmptyState title="Selecciona un objeto" message="Explora el árbol o busca un OID para crear funciones, sondas o etiquetas." icon={<BookOpen size={22} />} />
              )}
            </div>
          </div>
        </div>
      )}

      <Modal open={profileOpen} onClose={() => { setProfileOpen(false); setProfileEditing(null) }} title={profileEditing ? 'Editar perfil SNMP' : 'Nuevo perfil SNMP'} subtitle="Credenciales SNMP v1, v2c o v3. Deja las contraseñas vacías para conservarlas." width={620} footer={<><Button variant="ghost" onClick={() => { setProfileOpen(false); setProfileEditing(null) }}>Cancelar</Button><Button variant="primary" onClick={saveProfile} disabled={saving}>{saving ? 'Guardando…' : profileEditing ? 'Guardar cambios' : 'Crear perfil'}</Button></>}>
        <div className="form-grid two">
          <Field label="Nombre"><input className="input" value={profileForm.name} onChange={e => setProfileForm({ ...profileForm, name: e.target.value })} placeholder="Cisco IOS v2c" /></Field>
          <Field label="Versión"><select className="input" value={profileForm.version} onChange={e => setProfileForm({ ...profileForm, version: e.target.value })}><option value="v1">SNMP v1</option><option value="v2c">SNMP v2c</option><option value="v3">SNMP v3</option></select></Field>
          <Field label="Puerto"><input className="input" type="number" value={profileForm.port} onChange={e => setProfileForm({ ...profileForm, port: Number(e.target.value) })} /></Field>
          {profileForm.version !== 'v3' ? (
            <Field label="Community"><input className="input mono" value={profileForm.community} onChange={e => setProfileForm({ ...profileForm, community: e.target.value })} /></Field>
          ) : (
            <Field label="Usuario v3"><input className="input" value={profileForm.user} onChange={e => setProfileForm({ ...profileForm, user: e.target.value })} /></Field>
          )}
        </div>
        {profileForm.version === 'v3' && (
          <div className="form-grid two">
            <Field label="Nivel de seguridad v3">
              <select className="input" value={profileForm.security} onChange={e => setProfileForm({ ...profileForm, security: e.target.value })}>
                <option value="authPriv">authPriv (autenticación + cifrado)</option>
                <option value="authNoPriv">authNoPriv (solo autenticación)</option>
                <option value="noAuthNoPriv">noAuthNoPriv (sin autenticación)</option>
              </select>
            </Field>
            <Field label="Contexto v3" hint="Vacío por defecto."><input className="input mono" value={profileForm.context} onChange={e => setProfileForm({ ...profileForm, context: e.target.value })} /></Field>
            <Field label="Auth"><select className="input" value={profileForm.auth} onChange={e => setProfileForm({ ...profileForm, auth: e.target.value })}><option>SHA</option><option>MD5</option><option>SHA256</option><option>SHA512</option></select></Field>
            <Field label="Auth password"><input className="input" type="password" value={profileForm.authPass} onChange={e => setProfileForm({ ...profileForm, authPass: e.target.value })} /></Field>
            <Field label="Priv"><select className="input" value={profileForm.priv} onChange={e => setProfileForm({ ...profileForm, priv: e.target.value })}><option>AES</option><option>DES</option><option>AES256</option></select></Field>
            <Field label="Priv password"><input className="input" type="password" value={profileForm.privPass} onChange={e => setProfileForm({ ...profileForm, privPass: e.target.value })} /></Field>
          </div>
        )}
        <label className="check-label"><input type="checkbox" checked={profileForm.isDefault} onChange={e => setProfileForm({ ...profileForm, isDefault: e.target.checked })} /> Perfil SNMP predeterminado</label>
        {error && <div className="form-error">{error}</div>}
      </Modal>

      <Modal open={labelOpen} onClose={() => setLabelOpen(false)} title="Añadir OID a etiqueta" subtitle={mibSelected ? `${mibSelected.name} · ${mibSelected.oid}` : ''} width={620}
        footer={<><Button variant="ghost" onClick={() => setLabelOpen(false)}>Cancelar</Button><Button variant="primary" onClick={applyMibLabel} disabled={saving || !labelElementID}>{saving ? 'Aplicando…' : 'Añadir a etiqueta'}</Button></>}>
        <div className="form-grid two">
          <Field label="Mapa">
            <select className="input" value={labelMapID} onChange={async e => { setLabelMapID(e.target.value); setLabelElementID(''); await loadLabelElements(e.target.value) }}>
              <option value="">— Selecciona mapa</option>
              {labelMaps.map(m => <option key={m.id} value={m.id}>{m.name}</option>)}
            </select>
          </Field>
          <Field label="Dispositivo del mapa">
            <select className="input" value={labelElementID} onChange={e => setLabelElementID(e.target.value)}>
              <option value="">— Selecciona nodo</option>
              {labelElements.map(e => <option key={e.id} value={e.id}>{e.device?.name || e.rendered_label || e.id}</option>)}
            </select>
          </Field>
        </div>
        <p className="muted small">Se creará una función DSL con el OID y se añadirá a la plantilla de etiqueta del nodo. Si la función ya existe, se reutiliza.</p>
        {error && <div className="form-error">{error}</div>}
      </Modal>
    </div>
  )
}

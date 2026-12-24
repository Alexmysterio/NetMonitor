import {
  Cloud,
  Cpu,
  Monitor,
  Server,
  Shield,
  type LucideIcon,
} from 'lucide-react'
import routerIcon from '../assets/icons3d/router.svg'
import switchIcon from '../assets/icons3d/switch.svg'
import serverIcon from '../assets/icons3d/server.svg'
import firewallIcon from '../assets/icons3d/firewall.svg'
import mapIcon from '../assets/icons3d/map.svg'
import apOutdoorIcon from '../assets/icons3d/ap_outdoor.svg'
import apIndoorIcon from '../assets/icons3d/ap_indoor.svg'
import ptpIcon from '../assets/icons3d/ptp.svg'
import cpeIcon from '../assets/icons3d/cpe.svg'
import printerIcon from '../assets/icons3d/printer.svg'
import upsIcon from '../assets/icons3d/ups.svg'
import cameraIcon from '../assets/icons3d/camera.svg'
import vmIcon from '../assets/icons3d/vm.svg'
import genericIcon from '../assets/icons3d/generic.svg'

export const ICON_OPTIONS: { value: string; label: string }[] = [
  { value: 'router', label: 'Router' },
  { value: 'switch', label: 'Switch' },
  { value: 'server', label: 'Servidor' },
  { value: 'firewall', label: 'Firewall' },
  { value: 'ap_outdoor', label: 'AP Exterior' },
  { value: 'ap_indoor', label: 'AP Interior' },
  { value: 'ptp', label: 'PTP' },
  { value: 'cpe', label: 'CPE / Radio' },
  { value: 'printer', label: 'Impresora' },
  { value: 'ups', label: 'SAI / UPS' },
  { value: 'camera', label: 'Cámara IP' },
  { value: 'vm', label: 'Máquina Virtual (VM)' },
  { value: 'generic', label: 'Genérico' },
]

const ICONS: Record<string, LucideIcon> = {
  network: Server,
  monitor: Monitor,
  cloud: Cloud,
  cpu: Cpu,
  shield: Shield,
}

const ICONS_3D: Record<string, string> = {
  router: routerIcon,
  switch: switchIcon,
  network: switchIcon,
  server: serverIcon,
  storage: serverIcon,
  firewall: firewallIcon,
  shield: firewallIcon,
  map: mapIcon,
  building: mapIcon,
  submap: mapIcon,
  ap_outdoor: apOutdoorIcon,
  access_point: apOutdoorIcon,
  ap_exterior: apOutdoorIcon,
  wifi: apOutdoorIcon,
  ap_indoor: apIndoorIcon,
  ap_interior: apIndoorIcon,
  ptp: ptpIcon,
  wimax: ptpIcon,
  cpe: cpeIcon,
  radio: cpeIcon,
  'radio-tower': cpeIcon,
  printer: printerIcon,
  ups: upsIcon,
  battery: upsIcon,
  'battery-charging': upsIcon,
  camera: cameraIcon,
  vm: vmIcon,
  virtual_machine: vmIcon,
  'virtual-machine': vmIcon,
  generic: genericIcon,
  box: genericIcon,
}

export function resolveIconSource(name: string): string | null {
  const value = (name || '').trim()
  if (!value) return null
  if (value.startsWith('data:') || /^https?:\/\//i.test(value)) return value
  if (value.startsWith('/custom-icons/')) return value
  if (value.startsWith('custom-icons/')) return '/' + value
  if (value.startsWith('custom:')) return '/custom-icons/' + value.slice(7).replace(/^\/+/, '')
  if (/\.(svg|png|jpe?g|webp|gif)$/i.test(value)) return '/custom-icons/' + value.replace(/^\/+/, '')
  return ICONS_3D[value.toLowerCase()] || null
}

export default function NodeIcon({ name, size = 44 }: { name: string; size?: number }) {
  const src = resolveIconSource(name)
  if (src) return <img className="node-icon-img" style={{ width: size, height: size }} src={src} alt="" />
  const Icon = ICONS[(name || '').toLowerCase()] || Server
  return <Icon size={Math.round(size * 0.6)} strokeWidth={2} />
}

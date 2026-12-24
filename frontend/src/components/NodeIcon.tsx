import {
  Building2,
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
import accessPointIcon from '../assets/icons3d/access_point.svg'
import cpeIcon from '../assets/icons3d/cpe.svg'
import printerIcon from '../assets/icons3d/printer.svg'
import upsIcon from '../assets/icons3d/ups.svg'
import cameraIcon from '../assets/icons3d/camera.svg'
import genericIcon from '../assets/icons3d/generic.svg'

export const ICON_OPTIONS: { value: string; label: string }[] = [
  { value: 'router', label: 'Router' },
  { value: 'switch', label: 'Switch' },
  { value: 'server', label: 'Servidor' },
  { value: 'firewall', label: 'Firewall' },
  { value: 'access_point', label: 'Punto de acceso' },
  { value: 'cpe', label: 'CPE / Radio' },
  { value: 'printer', label: 'Impresora' },
  { value: 'ups', label: 'SAI / UPS' },
  { value: 'camera', label: 'Cámara IP' },
  { value: 'generic', label: 'Genérico' },
]

const ICONS: Record<string, LucideIcon> = {
  network: Server,
  building: Building2,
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
  access_point: accessPointIcon,
  wifi: accessPointIcon,
  cpe: cpeIcon,
  radio: cpeIcon,
  'radio-tower': cpeIcon,
  printer: printerIcon,
  ups: upsIcon,
  battery: upsIcon,
  'battery-charging': upsIcon,
  camera: cameraIcon,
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

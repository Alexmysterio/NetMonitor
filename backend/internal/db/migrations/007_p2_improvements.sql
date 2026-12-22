-- Mejoras P2: historial de notificaciones, catálogo RouterOS, retención e índice.

-- 4.6 Historial de entregas de notificaciones (incluye pruebas de canal).
CREATE TABLE IF NOT EXISTS notification_deliveries (
    id BIGSERIAL PRIMARY KEY,
    at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    channel_id UUID REFERENCES notification_channels(id) ON DELETE SET NULL,
    channel_name VARCHAR(120) NOT NULL DEFAULT '',
    channel_type VARCHAR(30) NOT NULL DEFAULT '',
    event_type VARCHAR(40) NOT NULL DEFAULT '',
    device_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    device_name VARCHAR(150) NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'success' CHECK (status IN ('success','failed','skipped')),
    attempts INT NOT NULL DEFAULT 1,
    error TEXT NOT NULL DEFAULT '',
    duration_ms INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_at ON notification_deliveries(at DESC);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_channel ON notification_deliveries(channel_id, at DESC);

-- 4.11 Índice por dispositivo para consultas históricas de métricas.
CREATE INDEX IF NOT EXISTS idx_service_metrics_device_time ON service_metrics(device_id, time DESC);

-- 4.13 `filter_probe_ids` nunca se aplicó a las transiciones de dispositivo.
ALTER TABLE alert_rules DROP COLUMN IF EXISTS filter_probe_ids;

-- 4.3 Catálogo inicial de plantillas RouterOS integradas.
INSERT INTO routeros_templates (id, name, description, category, content, variables, is_builtin, created_by) VALUES
('c0000000-0000-4000-8000-000000000001', 'Identidad y DNS', 'Configura nombre del router, zona horaria y servidores DNS.', 'config', '/system identity set name="{{ default .Device.Name .Vars.identity }}"
/system clock set time-zone-autodetect=no time-zone-name="{{ default "Europe/Madrid" .Vars.timezone }}"
/ip dns set servers="{{ default "1.1.1.1,8.8.8.8" .Vars.dns_servers }}" allow-remote-requests={{ default "no" .Vars.allow_remote_requests }}
', '[{"name":"identity","description":"Nombre visible del equipo"},{"name":"timezone","description":"Zona horaria RouterOS"},{"name":"dns_servers","description":"Servidores DNS separados por coma"},{"name":"allow_remote_requests","description":"yes o no"}]', TRUE, 'system'),
('c0000000-0000-4000-8000-000000000002', 'Monitorización SNMP', 'Activa SNMP y define contacto, ubicación y comunidad de traps.', 'monitoring', '/snmp set enabled=yes contact="{{ default "netmonitor" .Vars.contact }}" location="{{ default .Device.Name .Vars.location }}" trap-community="{{ default "public" .Vars.trap_community }}" trap-version=2
', '[{"name":"contact","description":"Contacto SNMP"},{"name":"location","description":"Ubicación física"},{"name":"trap_community","description":"Comunidad para traps"}]', TRUE, 'system'),
('c0000000-0000-4000-8000-000000000003', 'Syslog remoto', 'Envía los logs del router a un colector Syslog remoto.', 'monitoring', '/system logging action set remote target=remote remote="{{ default "192.0.2.10" .Vars.syslog_host }}" syslog-facility=local7 syslog-time-format=iso8601
/system logging add topics=info,error,warning action=remote
', '[{"name":"syslog_host","description":"IP o host del colector Syslog"}]', TRUE, 'system'),
('c0000000-0000-4000-8000-000000000004', 'Endurecimiento SSH y banner', 'Activa criptografía fuerte en SSH y muestra un banner de acceso.', 'security', '/ip ssh set strong-crypto=yes
/system note set show-at-login=yes note="{{ default "Gestionado por NetMonitor" .Vars.banner }}"
', '[{"name":"banner","description":"Texto mostrado al iniciar sesión"}]', TRUE, 'system')
ON CONFLICT DO NOTHING;

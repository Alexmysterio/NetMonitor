-- Perfil SNMP y credenciales genéricas por tipo de dispositivo.
-- Los dispositivos heredan del tipo salvo que tengan un valor propio o
-- seleccionen explícitamente "Ninguno".

ALTER TABLE device_types
    ADD COLUMN IF NOT EXISTS snmp_profile_id UUID REFERENCES snmp_profiles(id) ON DELETE SET NULL;

ALTER TABLE devices
    ADD COLUMN IF NOT EXISTS snmp_profile_mode VARCHAR(10) NOT NULL DEFAULT 'inherit';
ALTER TABLE devices DROP CONSTRAINT IF EXISTS devices_snmp_profile_mode_check;
ALTER TABLE devices ADD CONSTRAINT devices_snmp_profile_mode_check
    CHECK (snmp_profile_mode IN ('inherit', 'custom', 'none'));
UPDATE devices
SET snmp_profile_mode = 'custom'
WHERE snmp_profile_id IS NOT NULL AND snmp_profile_mode = 'inherit';

CREATE TABLE IF NOT EXISTS device_type_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_type_id UUID NOT NULL REFERENCES device_types(id) ON DELETE CASCADE,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('winbox','web','ssh','api','other')),
    username VARCHAR(120) NOT NULL DEFAULT '',
    password TEXT NOT NULL DEFAULT '',
    port INT NOT NULL DEFAULT 0,
    use_tls BOOLEAN NOT NULL DEFAULT FALSE,
    insecure_tls BOOLEAN NOT NULL DEFAULT FALSE,
    path TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (device_type_id, kind)
);
CREATE INDEX IF NOT EXISTS idx_device_type_credentials_type ON device_type_credentials(device_type_id);

-- Una fila con mode='none' en device_credentials bloquea la herencia del tipo
-- y cualquier respaldo para ese acceso concreto.
ALTER TABLE device_credentials
    ADD COLUMN IF NOT EXISTS mode VARCHAR(10) NOT NULL DEFAULT 'custom';
ALTER TABLE device_credentials DROP CONSTRAINT IF EXISTS device_credentials_mode_check;
ALTER TABLE device_credentials ADD CONSTRAINT device_credentials_mode_check
    CHECK (mode IN ('custom', 'none'));

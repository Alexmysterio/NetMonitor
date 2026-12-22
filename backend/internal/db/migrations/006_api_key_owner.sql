-- Ámbito opcional para API keys: si se asigna un usuario propietario, la clave
-- hereda sus restricciones de mapas, grupos y dispositivos (salvo rol admin).
ALTER TABLE api_keys ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS idx_api_keys_owner ON api_keys(owner_user_id);

-- Timeout por defecto de la sonda Ping: 3000 ms.
UPDATE probes
SET default_timeout_ms = 3000, updated_at = NOW()
WHERE id = 'b0000000-0000-4000-8000-000000000001'
  AND name = 'Ping'
  AND is_builtin = TRUE;

-- Actualiza también los servicios que seguían usando el valor por defecto anterior.
UPDATE device_services
SET timeout_ms = 3000, updated_at = NOW()
WHERE probe_id = 'b0000000-0000-4000-8000-000000000001'
  AND timeout_ms = 1800;

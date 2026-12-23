-- Sondas con valor textual (uptime) y porcentajes sin decimales.
ALTER TABLE device_services ADD COLUMN IF NOT EXISTS last_value_text TEXT NOT NULL DEFAULT '';

-- Los porcentajes integrados se guardan ya redondeados a entero.
UPDATE probes
SET value_expression = 'round(oid("1.3.6.1.4.1.14988.1.1.3.3.0"), 0)'
WHERE id = 'b0000000-0000-4000-8000-000000000005' AND is_builtin = TRUE;

UPDATE functions
SET expression_code = 'round(oid("1.3.6.1.4.1.14988.1.1.3.3.0"), 0)'
WHERE id = 'f0000000-0000-4000-8000-000000000001' AND is_builtin = TRUE;

-- Las sondas de uptime muestran texto legible y no alimentan series numéricas.
UPDATE probes
SET value_expression = 'uptime_format(oid("1.3.6.1.2.1.1.3.0"))', unit = ''
WHERE id = 'b0000000-0000-4000-8000-000000000004' AND is_builtin = TRUE;

UPDATE functions
SET expression_code = 'uptime_format(oid("1.3.6.1.2.1.1.3.0"))'
WHERE id = 'f0000000-0000-4000-8000-000000000003' AND is_builtin = TRUE;

-- Limpia las lecturas antiguas de uptime (ticks crudos) que se mostraban por error.
UPDATE device_services ds
SET last_value = NULL, last_value_text = ''
FROM probes p
WHERE p.id = ds.probe_id
  AND p.value_expression ILIKE '%uptime_format%';

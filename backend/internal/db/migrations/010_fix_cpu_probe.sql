-- Corrige la sonda de CPU integrada: 1.3.6.1.4.1.14988.1.1.3.3.0 era
-- mtxrHlFiveVoltage (5V), no la carga de CPU. Se usa hrProcessorLoad de
-- HOST-RESOURCES-MIB, promediando todos los núcleos.
UPDATE probes
SET description = 'CPU de RouterOS (media de todos los núcleos).',
    config = '{"walks":["1.3.6.1.2.1.25.3.3.1.2"]}'::jsonb,
    warning_expression = 'if(avg(oid_column("1.3.6.1.2.1.25.3.3.1.2")) > 80, "CPU alta", "")',
    error_expression = 'if(avg(oid_column("1.3.6.1.2.1.25.3.3.1.2")) > 95, "CPU crítica", "")',
    value_expression = 'round(avg(oid_column("1.3.6.1.2.1.25.3.3.1.2")), 0)',
    unit = '%',
    updated_at = NOW()
WHERE id = 'b0000000-0000-4000-8000-000000000005' AND is_builtin = TRUE;

UPDATE functions
SET description = 'CPU usage (MikroTik RouterOS, media hrProcessorLoad).',
    expression_code = 'round(avg(oid_column("1.3.6.1.2.1.25.3.3.1.2")), 0)',
    unit = '%',
    updated_at = NOW()
WHERE id = 'f0000000-0000-4000-8000-000000000001' AND is_builtin = TRUE;

-- Elimina las series erróneas de CPU (ticks de sysUpTime/voltaje) para que el
-- gráfico no siga mostrando valores enormes.
DELETE FROM service_metrics
WHERE service_id IN (
    SELECT ds.id
    FROM device_services ds
    JOIN probes p ON p.id = ds.probe_id
    WHERE p.id = 'b0000000-0000-4000-8000-000000000005'
       OR ((p.name ILIKE '%cpu%' OR COALESCE(ds.custom_name,'') ILIKE '%cpu%')
           AND (p.config::text ILIKE '%14988.1.1.3.3.0%'
                OR p.value_expression ILIKE '%14988.1.1.3.3.0%'))
);

UPDATE device_services ds
SET last_value = NULL, last_value_text = ''
FROM probes p
WHERE p.id = ds.probe_id
  AND (p.id = 'b0000000-0000-4000-8000-000000000005'
       OR ((p.name ILIKE '%cpu%' OR COALESCE(ds.custom_name,'') ILIKE '%cpu%')
           AND (p.config::text ILIKE '%14988.1.1.3.3.0%'
                OR p.value_expression ILIKE '%14988.1.1.3.3.0%')));

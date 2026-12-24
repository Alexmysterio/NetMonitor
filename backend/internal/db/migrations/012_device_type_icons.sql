-- Tipos predefinidos nuevos y actualización de AP Exterior.
ALTER TABLE device_types ALTER COLUMN icon TYPE VARCHAR(255);
ALTER TABLE map_elements ALTER COLUMN icon_name TYPE VARCHAR(255);

UPDATE device_types
SET label = 'AP Exterior', icon = 'ap_outdoor'
WHERE name = 'access_point' AND is_builtin = TRUE;

INSERT INTO device_types (name, label, icon, shape, color, is_builtin)
VALUES
    ('ap_indoor', 'AP Interior', 'ap_indoor', 'circle', '#0ea5e9', TRUE),
    ('ptp', 'PTP', 'ptp', 'pill', '#0284c7', TRUE),
    ('vm', 'Máquina Virtual (VM)', 'vm', 'rounded_rect', '#6366f1', TRUE)
ON CONFLICT (name) DO NOTHING;

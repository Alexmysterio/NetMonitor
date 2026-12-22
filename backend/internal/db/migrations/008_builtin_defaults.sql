-- Built-in functions and default NOC notification/rule available even when
-- SEED_DEMO=false (no demo maps, devices or credentials are created here).
INSERT INTO functions (id, name, description, expression_code, unit, is_builtin)
VALUES
('f0000000-0000-4000-8000-000000000001', 'cpu_usage', 'CPU usage (MikroTik RouterOS).', 'oid("1.3.6.1.4.1.14988.1.1.3.3.0")', '%', TRUE),
('f0000000-0000-4000-8000-000000000002', 'board_temp', 'Board temperature (MikroTik RouterOS).', 'round(oid("1.3.6.1.4.1.14988.1.1.3.10.0") / 10, 1)', '°C', TRUE),
('f0000000-0000-4000-8000-000000000003', 'sys_uptime', 'System uptime rendered as 12d 4h 08m.', 'uptime_format(oid("1.3.6.1.2.1.1.3.0"))', '', TRUE),
('f0000000-0000-4000-8000-000000000004', 'poe_power', 'PoE consumption (MikroTik RouterOS).', 'round(oid("1.3.6.1.4.1.14988.1.1.3.12.0") / 10, 1)', 'W', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO notification_channels (id, name, channel_type, config, title_template, body_template)
VALUES ('c0000000-0000-4000-8000-000000000001', 'NOC Browser', 'web_audio', '{"sound":true,"tts":true}', '[{{Status}}] {{Device.Name}}', '{{Device.Name}} ({{Device.FirstAddress}}) - {{Event.Message}}')
ON CONFLICT (id) DO NOTHING;

INSERT INTO alert_rules (id, name, priority, trigger_transitions, delay_sec, channel_ids)
VALUES ('d0000000-0000-4000-8000-000000000001', 'Default NOC alerts', 100, '{down,warning,recovered}', 0, ARRAY['c0000000-0000-4000-8000-000000000001'::uuid])
ON CONFLICT (id) DO NOTHING;

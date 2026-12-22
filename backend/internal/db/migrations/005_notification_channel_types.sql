-- Amplía los tipos de canal de notificación soportados por backend y UI.
-- La restricción original de 001_init.sql no incluía pagerduty, opsgenie,
-- sms ni agent_action, aunque el código ya los implementaba.
ALTER TABLE notification_channels DROP CONSTRAINT IF EXISTS notification_channels_channel_type_check;
ALTER TABLE notification_channels ADD CONSTRAINT notification_channels_channel_type_check
  CHECK (channel_type IN (
    'telegram','email','webhook','slack','discord','teams','syslog','web_audio','ntfy',
    'pagerduty','opsgenie','sms','agent_action','runbook'
  ));

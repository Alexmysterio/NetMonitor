package api

import (
	"strings"
	"testing"
)

func TestRenderTestChannelMessageUsesTemplates(t *testing.T) {
	title, body := renderTestChannelMessage(
		"[{{Status}}] {{Device.Name}} en {{Map.Name}}",
		"{{Device.Name}} ({{Device.FirstAddress}}) - {{Event.Message}}",
	)
	if title != "[TEST] NetMonitor en Prueba de canal" {
		t.Fatalf("unexpected title: %q", title)
	}
	if !strings.Contains(body, "NetMonitor (127.0.0.1)") || !strings.Contains(body, "Prueba de canal correcta") {
		t.Fatalf("unexpected body: %q", body)
	}
}

func TestRedactConfigHidesWebhookURLsAndSecrets(t *testing.T) {
	cfg := map[string]any{
		"url":          "https://hooks.slack.com/services/secret-token",
		"bot_token":    "telegram-token",
		"region":       "eu",
		"port":         float64(514),
		"empty_secret": "",
	}
	redacted, changed := redactConfig(cfg)
	if !changed {
		t.Fatal("redactConfig must report that secrets were redacted")
	}
	if redacted["url"] != "••••••" || redacted["bot_token"] != "••••••" {
		t.Fatalf("secret values were not redacted: %v", redacted)
	}
	if redacted["region"] != "eu" || redacted["port"] != float64(514) {
		t.Fatalf("non-sensitive values changed: %v", redacted)
	}
	if cfg["url"] != "https://hooks.slack.com/services/secret-token" {
		t.Fatal("redactConfig must not mutate the input map")
	}
}

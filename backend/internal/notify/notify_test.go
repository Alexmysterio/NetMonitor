package notify

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func captureRequest(t *testing.T, fn func(ctx context.Context, url string) error) (*http.Request, []byte) {
	t.Helper()
	var gotReq *http.Request
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReq = r.Clone(r.Context())
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	if err := fn(context.Background(), server.URL); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotReq == nil {
		t.Fatal("request was not received")
	}
	return gotReq, gotBody
}

func TestSendWebhookDiscord(t *testing.T) {
	_, body := captureRequest(t, func(ctx context.Context, url string) error {
		return SendWebhook(ctx, "discord", url, "Alerta", "Equipo caído", nil)
	})
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	content, _ := payload["content"].(string)
	if !strings.Contains(content, "Alerta") || !strings.Contains(content, "Equipo caído") {
		t.Fatalf("unexpected discord payload: %s", body)
	}
	if _, ok := payload["text"]; ok {
		t.Fatalf("discord payload must not use 'text': %s", body)
	}
}

func TestSendWebhookTeams(t *testing.T) {
	_, body := captureRequest(t, func(ctx context.Context, url string) error {
		return SendWebhook(ctx, "teams", url, "Alerta", "Equipo caído", nil)
	})
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["@type"] != "MessageCard" || payload["title"] != "Alerta" || payload["text"] != "Equipo caído" {
		t.Fatalf("unexpected teams payload: %s", body)
	}
}

func TestSendWebhookNtfy(t *testing.T) {
	req, body := captureRequest(t, func(ctx context.Context, url string) error {
		return SendWebhook(ctx, "ntfy", url, "Alerta", "Equipo caído", nil)
	})
	if !strings.HasPrefix(req.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("unexpected content type: %s", req.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(body), "Alerta") || !strings.Contains(string(body), "Equipo caído") {
		t.Fatalf("unexpected ntfy body: %s", body)
	}
}

func TestSendWebhookGenericMergesExtra(t *testing.T) {
	req, body := captureRequest(t, func(ctx context.Context, url string) error {
		return SendWebhook(ctx, "webhook", url, "Alerta", "Equipo caído", map[string]any{"device": "router-1", "status": "down"})
	})
	if !strings.HasPrefix(req.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected content type: %s", req.Header.Get("Content-Type"))
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["device"] != "router-1" || payload["status"] != "down" || payload["title"] != "Alerta" || payload["body"] != "Equipo caído" {
		t.Fatalf("unexpected webhook payload: %s", body)
	}
}

func TestSendWebhookChecksHTTPStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer server.Close()
	if err := SendWebhook(context.Background(), "slack", server.URL, "Alerta", "Cuerpo", nil); err == nil {
		t.Fatal("expected error for non-2xx response")
	}
}

func TestSendOpsgenieChecksHTTPStatus(t *testing.T) {
	oldBase := opsgenieAPIBase
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "GenieKey test-key" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/alerts":
			http.Error(w, "boom", http.StatusInternalServerError)
		case "/v2/alerts/netmonitor-dev-1/close":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	opsgenieAPIBase = srv.URL
	defer func() { opsgenieAPIBase = oldBase }()

	if err := SendOpsgenie(context.Background(), "test-key", "us", "Alerta", "Cuerpo", "down", "dev-1"); err == nil || !strings.Contains(err.Error(), "Opsgenie") {
		t.Fatalf("expected Opsgenie HTTP error, got %v", err)
	}
	if err := SendOpsgenie(context.Background(), "test-key", "us", "Alerta", "Cuerpo", "recovered", "dev-1"); err != nil {
		t.Fatalf("expected recovered close to succeed, got %v", err)
	}
}

func TestSendTwilioSMSChecksHTTPStatusAndAuth(t *testing.T) {
	oldBase := twilioAPIBase
	var gotPath, gotFrom, gotTo, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "AC123" || pass != "token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		gotPath = r.URL.Path
		gotFrom = r.Form.Get("From")
		gotTo = r.Form.Get("To")
		gotBody = r.Form.Get("Body")
		if gotTo == "+1bad" {
			http.Error(w, "invalid to", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	twilioAPIBase = srv.URL
	defer func() { twilioAPIBase = oldBase }()

	if err := SendTwilioSMS(context.Background(), "AC123", "token", "+100", "+1bad", "hola"); err == nil || !strings.Contains(err.Error(), "Twilio") {
		t.Fatalf("expected Twilio HTTP error, got %v", err)
	}
	if err := SendTwilioSMS(context.Background(), "AC123", "token", "+100", "+1555", "hola"); err != nil {
		t.Fatalf("unexpected Twilio error: %v", err)
	}
	if gotPath != "/2010-04-01/Accounts/AC123/Messages.json" || gotFrom != "+100" || gotTo != "+1555" || gotBody != "hola" {
		t.Fatalf("unexpected Twilio request: path=%q from=%q to=%q body=%q", gotPath, gotFrom, gotTo, gotBody)
	}
	if err := SendTwilioSMS(context.Background(), "", "token", "+100", "+1555", "hola"); err == nil {
		t.Fatal("expected error for incomplete Twilio config")
	}
}

func TestSendSyslogUDP(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	if err := SendSyslog(context.Background(), "127.0.0.1", port, "Alerta", "Equipo caído"); err != nil {
		t.Fatalf("SendSyslog: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 2048)
	n, _, err := conn.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	message := string(buf[:n])
	if !strings.Contains(message, "Alerta") || !strings.Contains(message, "Equipo caído") {
		t.Fatalf("unexpected syslog message: %q", message)
	}
}

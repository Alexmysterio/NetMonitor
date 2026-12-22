// Package notify centraliza el envío HTTP/UDP de notificaciones para que el
// poller y la prueba de canales usen los mismos formatos por proveedor.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func httpClient() *http.Client {
	return &http.Client{Timeout: 10 * time.Second}
}

func checkResponse(resp *http.Response) error {
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
}

func doChecked(req *http.Request, provider string) error {
	resp, err := httpClient().Do(req)
	if err != nil {
		return err
	}
	if err := checkResponse(resp); err != nil {
		if provider == "" {
			return err
		}
		return fmt.Errorf("%s respondió %w", provider, err)
	}
	return nil
}

// PostJSONWithHeaders envía JSON con cabeceras adicionales y considera error
// cualquier respuesta que no sea 2xx.
func PostJSONWithHeaders(ctx context.Context, provider, targetURL string, payload any, headers map[string]string) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return doChecked(req, provider)
}

var (
	opsgenieAPIBase   = "https://api.opsgenie.com"
	opsgenieEUAPIBase = "https://api.eu.opsgenie.com"
	twilioAPIBase     = "https://api.twilio.com"
)

func opsgenieBase(region string) string {
	if strings.EqualFold(strings.TrimSpace(region), "eu") {
		return opsgenieEUAPIBase
	}
	return opsgenieAPIBase
}

// SendOpsgenieAlert crea una alerta en Opsgenie comprobando el código HTTP.
func SendOpsgenieAlert(ctx context.Context, apiKey, region string, payload map[string]any) error {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return fmt.Errorf("api_key obligatoria")
	}
	return PostJSONWithHeaders(ctx, "Opsgenie", opsgenieBase(region)+"/v2/alerts", payload,
		map[string]string{"Authorization": "GenieKey " + key})
}

// SendOpsgenie notifica una transición y cierra la alerta al recuperarse.
func SendOpsgenie(ctx context.Context, apiKey, region, title, body, transition, deviceID string) error {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return fmt.Errorf("api_key obligatoria")
	}
	alias := "netmonitor-" + deviceID
	if transition == "recovered" {
		endpoint := opsgenieBase(region) + "/v2/alerts/" + url.PathEscape(alias) + "/close"
		return PostJSONWithHeaders(ctx, "Opsgenie", endpoint, map[string]string{"note": "Recuperado"},
			map[string]string{"Authorization": "GenieKey " + key})
	}
	return SendOpsgenieAlert(ctx, key, region, map[string]any{
		"message": title, "description": body, "alias": alias,
		"priority": "P1", "source": "NetMonitor",
	})
}

// SendTwilioSMS envía un SMS mediante la API de Twilio comprobando el código HTTP.
func SendTwilioSMS(ctx context.Context, accountSID, authToken, from, to, text string) error {
	sid := strings.TrimSpace(accountSID)
	token := strings.TrimSpace(authToken)
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if sid == "" || token == "" || from == "" || to == "" {
		return fmt.Errorf("account_sid, auth_token, from y to son obligatorios")
	}
	form := url.Values{"From": {from}, "To": {to}, "Body": {text}}
	endpoint := strings.TrimRight(twilioAPIBase, "/") + "/2010-04-01/Accounts/" + url.PathEscape(sid) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(sid, token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return doChecked(req, "Twilio")
}

// PostJSON envía un documento JSON y considera error cualquier respuesta que
// no sea 2xx.
func PostJSON(ctx context.Context, targetURL string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient().Do(req)
	if err != nil {
		return err
	}
	return checkResponse(resp)
}

func postText(ctx context.Context, targetURL, body string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := httpClient().Do(req)
	if err != nil {
		return err
	}
	return checkResponse(resp)
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// SendWebhook adapta el payload al formato esperado por cada proveedor.
func SendWebhook(ctx context.Context, kind, targetURL, title, body string, extra map[string]any) error {
	if strings.TrimSpace(targetURL) == "" {
		return fmt.Errorf("url vacía")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "discord":
		// Discord usa "content" y limita el mensaje a 2000 caracteres.
		content := strings.TrimSpace(title + "\n\n" + body)
		return PostJSON(ctx, targetURL, map[string]any{
			"content": truncateRunes(content, 2000),
		})
	case "teams":
		// MessageCard compatible con webhooks entrantes clásicos de Teams.
		return PostJSON(ctx, targetURL, map[string]any{
			"@type":    "MessageCard",
			"@context": "https://schema.org/extensions",
			"summary":  title,
			"title":    title,
			"text":     body,
		})
	case "ntfy":
		// ntfy acepta texto plano en el cuerpo del POST a la URL del tema.
		return postText(ctx, targetURL, strings.TrimSpace(title+"\n"+body))
	case "slack":
		return PostJSON(ctx, targetURL, map[string]any{
			"text": strings.TrimSpace(title + "\n" + body),
		})
	default:
		payload := map[string]any{}
		for k, v := range extra {
			payload[k] = v
		}
		payload["text"] = title + ": " + body
		payload["title"] = title
		payload["body"] = body
		return PostJSON(ctx, targetURL, payload)
	}
}

// SendSyslog envía un evento Syslog (UDP, RFC 3164 simplificado).
func SendSyslog(ctx context.Context, host string, port int, title, body string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		host = "127.0.0.1"
	}
	if port <= 0 || port > 65535 {
		port = 514
	}
	message := strings.TrimSpace(title + " - " + body)
	message = strings.ReplaceAll(message, "\r", " ")
	message = strings.ReplaceAll(message, "\n", " ")
	message = truncateRunes(message, 1024)
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := dialer.DialContext(ctx, "udp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	_, err = conn.Write([]byte("<134>NetMonitor: " + message))
	return err
}

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/netmonitor/netmonitor/internal/agents"
	"github.com/netmonitor/netmonitor/internal/notify"
	"github.com/netmonitor/netmonitor/internal/secure"
)

func (s *Server) testChannel(w http.ResponseWriter, r *http.Request) {
	var name, kind, cfgRaw, titleTmpl, bodyTmpl string
	err := s.pool.QueryRow(r.Context(), `
		SELECT name, channel_type, config::text, title_template, body_template
		FROM notification_channels WHERE id=$1
	`, chi.URLParam(r, "id")).Scan(&name, &kind, &cfgRaw, &titleTmpl, &bodyTmpl)
	if err != nil {
		writeError(w, http.StatusNotFound, "canal no encontrado")
		return
	}
	cfg := map[string]any{}
	_ = json.Unmarshal([]byte(secure.UnwrapJSON(cfgRaw)), &cfg)
	title, body := renderTestChannelMessage(titleTmpl, bodyTmpl)
	channelID := chi.URLParam(r, "id")
	started := time.Now()
	ctx := r.Context()
	switch kind {
	case "telegram":
		token, _ := cfg["bot_token"].(string)
		if token == "" {
			token, _ = cfg["token"].(string)
		}
		chat, _ := cfg["chat_id"].(string)
		if chat == "" {
			chat, _ = cfg["chat"].(string)
		}
		token = strings.TrimSpace(token)
		chat = strings.TrimSpace(chat)
		if token == "" || chat == "" {
			writeError(w, http.StatusBadRequest, "bot_token y chat_id son obligatorios")
			return
		}
		err = postChannelJSON(ctx, "https://api.telegram.org/bot"+token+"/sendMessage", map[string]any{
			"chat_id": chat, "text": "<b>" + title + "</b>\n" + body, "parse_mode": "HTML",
		})
	case "webhook", "slack", "discord", "teams", "ntfy":
		url, _ := cfg["url"].(string)
		if url == "" {
			writeError(w, http.StatusBadRequest, "url es obligatoria")
			return
		}
		err = notify.SendWebhook(ctx, kind, url, title, body, nil)
	case "pagerduty":
		key, _ := cfg["routing_key"].(string)
		if key == "" {
			writeError(w, http.StatusBadRequest, "routing_key es obligatoria")
			return
		}
		err = postChannelJSON(ctx, "https://events.pagerduty.com/v2/enqueue", map[string]any{
			"routing_key": key, "event_action": "trigger", "dedup_key": "netmonitor-test",
			"payload": map[string]any{"summary": title, "source": "NetMonitor", "severity": "info"},
		})
	case "opsgenie":
		key, _ := cfg["api_key"].(string)
		if key == "" {
			writeError(w, http.StatusBadRequest, "api_key es obligatoria")
			return
		}
		region, _ := cfg["region"].(string)
		err = notify.SendOpsgenieAlert(ctx, key, region, map[string]any{
			"message": "NetMonitor test", "description": "Prueba de canal",
			"alias": "netmonitor-test", "source": "NetMonitor",
		})
	case "email":
		err = sendTestEmail(cfg, title, body)
	case "syslog":
		host, _ := cfg["host"].(string)
		if host == "" {
			host = "127.0.0.1"
		}
		port := 514
		switch v := cfg["port"].(type) {
		case float64:
			if v > 0 && v <= 65535 {
				port = int(v)
			}
		case string:
			var n int
			if _, scanErr := fmt.Sscanf(strings.TrimSpace(v), "%d", &n); scanErr == nil && n > 0 && n <= 65535 {
				port = n
			}
		}
		err = notify.SendSyslog(ctx, host, port, title, body)
	case "sms":
		sid, _ := cfg["account_sid"].(string)
		token, _ := cfg["auth_token"].(string)
		from, _ := cfg["from"].(string)
		to, _ := cfg["to"].(string)
		if strings.TrimSpace(sid) == "" || strings.TrimSpace(token) == "" ||
			strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
			writeError(w, http.StatusBadRequest, "account_sid, auth_token, from y to son obligatorios")
			return
		}
		err = notify.SendTwilioSMS(ctx, sid, token, from, to, title+"\n"+body)
	case "agent_action", "runbook":
		agentID, _ := cfg["agent_id"].(string)
		action, _ := cfg["action"].(string)
		if strings.EqualFold(action, "ping") {
			action = "icmp"
		}
		target, _ := cfg["target"].(string)
		if agentID == "" || action == "" || target == "" {
			err = fmt.Errorf("agent_id, target y action son obligatorios")
			break
		}
		if s.agentMgr == nil || !s.agentMgr.Online(agentID) {
			err = fmt.Errorf("el agente está offline")
			break
		}
		jobConfig := map[string]any{}
		if raw, ok := cfg["config"].(map[string]any); ok {
			jobConfig = raw
		}
		var result agents.Result
		result, err = s.agentMgr.Execute(ctx, agentID, agents.Job{
			ID: "channel-test", DeviceID: "channel-test", ProbeType: action,
			IP: target, TimeoutMS: 5000, Config: jobConfig,
		})
		if err == nil && !result.OK {
			err = fmt.Errorf("%s", result.Message)
		}
	case "web_audio":
		s.hub.Broadcast(map[string]any{
			"type": "NOC_ALERT_EVENT",
			"payload": map[string]any{
				"transition": "recovered", "severity": "ok", "device_id": "", "device_name": "NetMonitor",
				"message": "Prueba de audio y TTS correcta", "timestamp": time.Now().UTC(),
			},
		})
	default:
		err = fmt.Errorf("tipo de canal no soportado")
	}
	status := "success"
	errMsg := ""
	if err != nil {
		status = "failed"
		errMsg = err.Error()
	}
	s.recordChannelDelivery(ctx, channelID, name, kind, "test", "", "", title, status, 1, errMsg, time.Since(started))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Prueba enviada correctamente"})
}

func renderTestChannelMessage(titleTmpl, bodyTmpl string) (string, string) {
	repl := strings.NewReplacer(
		"{{Status}}", "TEST",
		"{{StatusUpper}}", "TEST",
		"{{Device.Name}}", "NetMonitor",
		"{{Device.FirstAddress}}", "127.0.0.1",
		"{{Map.Name}}", "Prueba de canal",
		"{{Map.ID}}", "",
		"{{Map.URL}}", "",
		"{{Event.Message}}", "Prueba de canal correcta",
		"{{Event.Timestamp}}", time.Now().Format("2006-01-02 15:04:05"),
		"{{StatusIcon}}", "⚪",
	)
	title := "NetMonitor · prueba de canal"
	if strings.TrimSpace(titleTmpl) != "" {
		title = repl.Replace(titleTmpl)
	}
	body := "Si recibes este mensaje, el canal está configurado correctamente."
	if strings.TrimSpace(bodyTmpl) != "" {
		body = repl.Replace(bodyTmpl)
	}
	return title, body
}

func (s *Server) recordChannelDelivery(ctx context.Context, channelID, channelName, kind, eventType, deviceID, deviceName, title, status string, attempts int, errMsg string, duration time.Duration) {
	if s.pool == nil {
		return
	}
	var channelArg, deviceArg any
	if channelID != "" {
		channelArg = channelID
	}
	if deviceID != "" {
		deviceArg = deviceID
	}
	recCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = s.pool.Exec(recCtx, `
		INSERT INTO notification_deliveries
		 (channel_id, channel_name, channel_type, event_type, device_id, device_name, title, status, attempts, error, duration_ms)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, channelArg, truncateText(channelName, 120), kind, eventType, deviceArg, truncateText(deviceName, 150),
		truncateText(title, 1000), status, attempts, truncateText(errMsg, 2000), int(duration.Milliseconds()))
}

func truncateText(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (s *Server) listNotificationDeliveries(w http.ResponseWriter, r *http.Request) {
	channelID := strings.TrimSpace(r.URL.Query().Get("channel_id"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	eventType := strings.TrimSpace(r.URL.Query().Get("event_type"))
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	page := 1
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if n, parseErr := strconv.Atoi(raw); parseErr == nil && n > 0 {
			page = n
		}
	}
	pageSize := 25
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		if n, parseErr := strconv.Atoi(raw); parseErr == nil && n > 0 && n <= 500 {
			pageSize = n
		}
	} else if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, parseErr := strconv.Atoi(raw); parseErr == nil && n > 0 && n <= 500 {
			pageSize = n
		}
	}
	var fromArg, toArg any
	if raw := strings.TrimSpace(r.URL.Query().Get("from")); raw != "" {
		t, parseErr := time.Parse(time.RFC3339, raw)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "from debe ser RFC3339")
			return
		}
		fromArg = t
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("to")); raw != "" {
		t, parseErr := time.Parse(time.RFC3339, raw)
		if parseErr != nil {
			writeError(w, http.StatusBadRequest, "to debe ser RFC3339")
			return
		}
		toArg = t
	}
	const where = `
		WHERE ($1='' OR channel_id::text=$1)
		  AND ($2='' OR status=$2)
		  AND ($3='' OR event_type=$3)
		  AND ($4='' OR channel_name ILIKE '%'||$4||'%' OR channel_type ILIKE '%'||$4||'%'
		       OR device_name ILIKE '%'||$4||'%' OR title ILIKE '%'||$4||'%' OR error ILIKE '%'||$4||'%')
		  AND ($5::timestamptz IS NULL OR at >= $5)
		  AND ($6::timestamptz IS NULL OR at <= $6)
	`
	args := []any{channelID, status, eventType, search, fromArg, toArg}
	var total int
	if err := s.pool.QueryRow(r.Context(), `SELECT count(*) FROM notification_deliveries `+where, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	offset := (page - 1) * pageSize
	rows, err := s.pool.Query(r.Context(), `
		SELECT id, at, COALESCE(channel_id::text,''), channel_name, channel_type, event_type,
		       COALESCE(device_id::text,''), device_name, title, status, attempts, error, duration_ms
		FROM notification_deliveries
	`+where+`
		ORDER BY at DESC LIMIT $7 OFFSET $8
	`, append(args, pageSize, offset)...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var at time.Time
		var chID, chName, chType, eventTypeRow, deviceID, deviceName, title, st, runErr string
		var attempts, durationMS int
		if rows.Scan(&id, &at, &chID, &chName, &chType, &eventTypeRow, &deviceID, &deviceName,
			&title, &st, &attempts, &runErr, &durationMS) == nil {
			out = append(out, map[string]any{
				"id": id, "at": at, "channel_id": chID, "channel_name": chName, "channel_type": chType,
				"event_type": eventTypeRow, "device_id": deviceID, "device_name": deviceName,
				"title": title, "status": st, "attempts": attempts, "error": runErr,
				"duration_ms": durationMS,
			})
		}
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "data": out, "total": total, "page": page,
		"page_size": pageSize, "total_pages": totalPages,
	})
}

func postChannelJSON(ctx context.Context, url string, payload any) error {
	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(data)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("el canal respondió HTTP %d", resp.StatusCode)
	}
	return nil
}

func sendTestEmail(cfg map[string]any, subject, body string) error {
	host, _ := cfg["host"].(string)
	from, _ := cfg["from"].(string)
	to, _ := cfg["to"].(string)
	user, _ := cfg["username"].(string)
	pass, _ := cfg["password"].(string)
	port := 587
	if p, ok := cfg["port"].(float64); ok {
		port = int(p)
	}
	if host == "" || from == "" || to == "" {
		return fmt.Errorf("host, from y to son obligatorios")
	}
	msg := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s", from, to, subject, body))
	return smtp.SendMail(fmt.Sprintf("%s:%d", host, port), smtp.PlainAuth("", user, pass, host), from, []string{to}, msg)
}

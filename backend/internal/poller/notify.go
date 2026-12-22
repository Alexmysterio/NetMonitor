package poller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/netmonitor/netmonitor/internal/agents"
	"github.com/netmonitor/netmonitor/internal/notify"
	"github.com/netmonitor/netmonitor/internal/secure"
)

func jsonUnmarshal(raw string, out any) error { return json.Unmarshal([]byte(raw), out) }

type alertChannel struct {
	id, name, kind, cfg, title, body string
}

var errDeliverySkipped = errors.New("entrega omitida")

type alertRule struct {
	id             string
	channelIDs     []string
	delaySec       int
	repeatInterval int
	maxRepeats     int
	schedule       string
	groupBy        string
	groupWindow    int
	filterMapIDs   []string
}

type alertMap struct {
	ID   string
	Name string
}

type alertTargetInfo struct {
	Name string
	IP   string
	Maps []alertMap
}

func (t alertTargetInfo) primaryMap() alertMap {
	if len(t.Maps) == 0 {
		return alertMap{}
	}
	return t.Maps[0]
}

// mapForFilter selects the first map of the device that matches the rule's
// map filter. When a rule has no map filter it uses the deterministic primary
// map (oldest map-element association, then map name and id).
func (t alertTargetInfo) mapForFilter(filter []string) alertMap {
	if len(t.Maps) == 0 {
		return alertMap{}
	}
	if len(filter) == 0 {
		return t.Maps[0]
	}
	allowed := make(map[string]bool, len(filter))
	for _, id := range filter {
		allowed[id] = true
	}
	for _, m := range t.Maps {
		if allowed[m.ID] {
			return m
		}
	}
	return t.Maps[0]
}

func (t alertTargetInfo) mapIDs() []string {
	out := make([]string, 0, len(t.Maps))
	for _, m := range t.Maps {
		out = append(out, m.ID)
	}
	return out
}

// alertLimiter caps external notification sends per minute across all rules.
// Browser audio/TTS alerts are not limited because they stay inside the NOC.
type alertLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Time
	count  int
}

func (l *alertLimiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.limit <= 0 {
		return true
	}
	if l.window.IsZero() || now.Sub(l.window) >= time.Minute {
		l.window = now
		l.count = 0
	}
	if l.count >= l.limit {
		return false
	}
	l.count++
	return true
}

// notificationContext keeps delayed and repeated notifications alive after the
// originating HTTP request finishes. When the poller is running it uses its
// lifecycle context; otherwise it falls back to context.Background().
func (p *Poller) notificationContext() context.Context {
	if p.ctx != nil {
		return p.ctx
	}
	return context.Background()
}

// alertTarget loads the device identity and all maps where it is displayed, in
// a deterministic order so map selection is stable across polls and replicas.
func (p *Poller) alertTarget(ctx context.Context, deviceID string) alertTargetInfo {
	var target alertTargetInfo
	var mapIDs, mapNames []string
	err := p.pool.QueryRow(ctx, `
		SELECT d.name, host(d.primary_ip),
		       COALESCE(ARRAY_AGG(me.map_id::text ORDER BY me.created_at, m.name, me.map_id)
		                FILTER (WHERE me.map_id IS NOT NULL), '{}'),
		       COALESCE(ARRAY_AGG(m.name::text ORDER BY me.created_at, m.name, me.map_id)
		                FILTER (WHERE me.map_id IS NOT NULL), '{}')
		FROM devices d
		LEFT JOIN map_elements me ON me.device_id=d.id
		LEFT JOIN maps m ON m.id=me.map_id
		WHERE d.id=$1
		GROUP BY d.id, d.name, d.primary_ip
	`, deviceID).Scan(&target.Name, &target.IP, &mapIDs, &mapNames)
	if err == nil {
		for i, id := range mapIDs {
			name := ""
			if i < len(mapNames) {
				name = mapNames[i]
			}
			target.Maps = append(target.Maps, alertMap{ID: id, Name: name})
		}
	}
	return target
}

// NotifyAck sends the acknowledged transition to rules that subscribe to it.
func (p *Poller) NotifyAck(_ context.Context, deviceID string) {
	ctx := p.notificationContext()
	target := p.alertTarget(ctx, deviceID)
	p.recalcMapSummaries(ctx, deviceID)
	p.broadcastDeviceState(ctx, deviceID)
	if p.deviceBlocked(ctx, deviceID) {
		return
	}
	p.notifyExternal(ctx, deviceID, target, "acknowledged", "Incidencia reconocida")
}

// NotifyUnack refreshes map summaries and connected clients after removing an
// acknowledgement without sending an acknowledged alert transition.
func (p *Poller) NotifyUnack(_ context.Context, deviceID string) {
	ctx := p.notificationContext()
	p.recalcMapSummaries(ctx, deviceID)
	p.broadcastDeviceState(ctx, deviceID)
}

// NotifyTrap lets the trap receiver reuse the same alert rules and channels as
// polling transitions. Trap rules decide whether a trap reaches this method.
func (p *Poller) NotifyTrap(_ context.Context, deviceID, reason string) {
	ctx := p.notificationContext()
	if deviceID == "" || p.deviceBlocked(ctx, deviceID) {
		return
	}
	target := p.alertTarget(ctx, deviceID)
	p.notifyExternal(ctx, deviceID, target, "snmp_trap", reason)
}

// NotifyTrapChannels sends a trap to an explicit channel list. It is used when
// a trap rule selects its own recipients, bypassing down/recovered filters.
func (p *Poller) NotifyTrapChannels(_ context.Context, deviceID, reason string, channelIDs []string) {
	ctx := p.notificationContext()
	if deviceID == "" || len(channelIDs) == 0 || p.deviceBlocked(ctx, deviceID) {
		return
	}
	if !p.alertStillRelevant(ctx, deviceID, "snmp_trap") {
		return
	}
	target := p.alertTarget(ctx, deviceID)
	primary := target.primaryMap()
	channels := p.loadAlertChannels(ctx, channelIDs)
	if len(channels) > 0 {
		p.sendChannels(ctx, channels, deviceID, primary.ID, target.Name, target.IP, primary.Name, "snmp_trap", reason)
	}
}

func (p *Poller) notifyFlap(ctx context.Context, deviceID, reason string) {
	if p.deviceBlocked(ctx, deviceID) {
		return
	}
	target := p.alertTarget(ctx, deviceID)
	p.notifyExternal(ctx, deviceID, target, "flapping", reason)
}

func (p *Poller) deviceBlocked(ctx context.Context, deviceID string) bool {
	var blocked bool
	_ = p.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM address_lists l
			JOIN address_list_entries e ON e.list_id=l.id
			JOIN devices d ON d.id=$1
			WHERE l.kind='block' AND d.primary_ip << e.value
		)
	`, deviceID).Scan(&blocked)
	return blocked
}

func (p *Poller) notifyExternal(ctx context.Context, deviceID string, target alertTargetInfo, transition, reason string) {
	if p.deviceBlocked(ctx, deviceID) {
		return
	}
	var tags []string
	_ = p.pool.QueryRow(ctx, `SELECT COALESCE(tags,'{}') FROM devices WHERE id=$1`, deviceID).Scan(&tags)
	ruleRows, err := p.pool.Query(ctx, `
		SELECT id, channel_ids, delay_sec, repeat_interval_sec, max_repeats, active_schedule::text,
		       group_by, group_window_sec, filter_map_ids
		FROM alert_rules
		WHERE is_enabled=TRUE
		  AND $1::text = ANY(trigger_transitions)
		  AND (cardinality(filter_device_ids)=0 OR $2::uuid = ANY(filter_device_ids))
		  AND (cardinality(filter_tags)=0 OR filter_tags && $3::text[])
		  AND (cardinality(filter_map_ids)=0 OR filter_map_ids && $4::uuid[])
		  AND (cardinality(filter_address_list_ids)=0 OR EXISTS(
		      SELECT 1 FROM address_list_entries e JOIN devices dd ON dd.id=$2::uuid
		      WHERE e.list_id = ANY(filter_address_list_ids) AND dd.primary_ip << e.value))
		ORDER BY priority
	`, transition, nullableUUID(deviceID), tags, target.mapIDs())
	if err != nil {
		log.Printf("alert rules: %v", err)
		return
	}
	var rules []alertRule
	for ruleRows.Next() {
		var r alertRule
		if ruleRows.Scan(&r.id, &r.channelIDs, &r.delaySec, &r.repeatInterval, &r.maxRepeats, &r.schedule, &r.groupBy, &r.groupWindow, &r.filterMapIDs) == nil && len(r.channelIDs) > 0 {
			if !p.scheduleAllows(r.schedule, time.Now()) {
				continue
			}
			rules = append(rules, r)
		}
	}
	ruleRows.Close()
	device, ip := target.Name, target.IP
	for _, r := range rules {
		rule := r
		ruleMap := target.mapForFilter(rule.filterMapIDs)
		mapID, mapName := ruleMap.ID, ruleMap.Name
		switch rule.groupBy {
		case "map":
			scope, scopeName := mapID, mapName
			if scope == "" {
				scope, scopeName = "device:"+deviceID, "Sin mapa"
			}
			if scopeName == "" {
				scopeName = "Sin mapa"
			}
			p.enqueueGrouped(ctx, rule, "map:"+scope, scopeName, mapID, deviceID, device, ip, transition, reason)
		case "tag":
			tag := "sin-etiqueta"
			if len(tags) > 0 {
				tag = tags[0]
			}
			p.enqueueGrouped(ctx, rule, "tag:"+strings.ToLower(tag), "Etiqueta: "+tag, mapID, deviceID, device, ip, transition, reason)
		case "submap":
			scope, scopeName := mapID, mapName
			linkMapID := mapID
			if mapID != "" {
				var parentID, parentName string
				_ = p.pool.QueryRow(ctx, `
					SELECT COALESCE(m.parent_map_id::text,''), COALESCE(p.name,'')
					FROM maps m LEFT JOIN maps p ON p.id=m.parent_map_id
					WHERE m.id=$1
				`, mapID).Scan(&parentID, &parentName)
				if parentID != "" {
					scope, scopeName = parentID, parentName
					linkMapID = parentID
				}
			}
			if scope == "" {
				scope, scopeName = "device:"+deviceID, "Sin mapa"
				linkMapID = ""
			}
			p.enqueueGrouped(ctx, rule, "submap:"+scope, scopeName, linkMapID, deviceID, device, ip, transition, reason)
		case "zone":
			scope, scopeName := mapID, mapName
			if mapID != "" {
				var zid, zname string
				_ = p.pool.QueryRow(ctx, `
					SELECT z.id::text, COALESCE(NULLIF(z.label_template,''),'Zona')
					FROM map_elements d
					JOIN map_elements z ON z.map_id=d.map_id AND z.element_type='zone'
					WHERE d.map_id=$1 AND d.device_id=$2
					  AND d.pos_x >= z.pos_x AND d.pos_x <= z.pos_x + z.width
					  AND d.pos_y >= z.pos_y AND d.pos_y <= z.pos_y + z.height
					ORDER BY z.z_index DESC LIMIT 1
				`, mapID, deviceID).Scan(&zid, &zname)
				if zid != "" {
					scope, scopeName = zid, zname
				}
			}
			if scope == "" {
				scope, scopeName = "device:"+deviceID, "Sin zona"
			}
			p.enqueueGrouped(ctx, rule, "zone:"+scope, scopeName, mapID, deviceID, device, ip, transition, reason)
		default:
			go p.runAlertRule(ctx, rule, deviceID, mapID, device, ip, mapName, transition, reason)
		}
	}
}

func (p *Poller) runAlertRule(ctx context.Context, rule alertRule, deviceID, mapID, device, ip, mapName, transition, reason string) {
	if rule.delaySec > 0 {
		timer := time.NewTimer(time.Duration(rule.delaySec) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
	if !p.scheduleAllows(rule.schedule, time.Now()) {
		return
	}
	if !p.alertStillRelevant(ctx, deviceID, transition) {
		return
	}
	channels := p.loadAlertChannels(ctx, rule.channelIDs)
	if len(channels) == 0 {
		return
	}
	p.sendChannels(ctx, channels, deviceID, mapID, device, ip, mapName, transition, reason)
	if transition == "recovered" || transition == "acknowledged" || rule.repeatInterval <= 0 || rule.maxRepeats <= 0 {
		return
	}
	for i := 0; i < rule.maxRepeats; i++ {
		timer := time.NewTimer(time.Duration(rule.repeatInterval) * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if !p.scheduleAllows(rule.schedule, time.Now()) {
			return
		}
		if !p.alertStillRelevant(ctx, deviceID, transition) {
			return
		}
		p.sendChannels(ctx, channels, deviceID, mapID, device, ip, mapName, transition, reason)
	}
}

func (p *Poller) alertStillRelevant(ctx context.Context, deviceID, transition string) bool {
	var status string
	var ack bool
	var ackExpires, maintenance *time.Time
	err := p.pool.QueryRow(ctx, `
		SELECT status, is_acknowledged, ack_expires_at, maintenance_until FROM devices WHERE id=$1
	`, deviceID).Scan(&status, &ack, &ackExpires, &maintenance)
	if err != nil {
		return false
	}
	if ack && ackExpires != nil && !ackExpires.After(time.Now()) {
		ack = false
	}
	if maintenance != nil && time.Now().Before(*maintenance) {
		return false
	}
	var scheduledMaintenance bool
	_ = p.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM maintenance_windows w
			WHERE w.starts_at <= NOW() AND w.ends_at > NOW()
			  AND (
			    (w.scope_type='device' AND w.scope_id=$1::uuid)
			    OR (w.scope_type='map' AND EXISTS(
			        SELECT 1 FROM map_elements me WHERE me.device_id=$1::uuid AND me.map_id=w.scope_id))
			    OR (w.scope_type='tag' AND EXISTS(
			        SELECT 1 FROM devices d WHERE d.id=$1::uuid AND w.scope_tag = ANY(d.tags)))
			    OR (w.scope_type='address_list' AND EXISTS(
			        SELECT 1 FROM address_list_entries e JOIN devices d ON d.id=$1::uuid
			        WHERE e.list_id=w.scope_id AND d.primary_ip << e.value))
			  )
		)
	`, deviceID).Scan(&scheduledMaintenance)
	if scheduledMaintenance {
		return false
	}
	if ack && transition != "recovered" && transition != "acknowledged" {
		return false
	}
	switch transition {
	case "down":
		return status == "down" || status == "unreachable"
	case "warning":
		return status == "warning"
	case "recovered":
		return status == "up"
	case "acknowledged":
		return ack
	case "flapping":
		return true
	case "snmp_trap":
		return true
	default:
		return false
	}
}

func (p *Poller) loadAlertChannels(ctx context.Context, ids []string) []alertChannel {
	rows, err := p.pool.Query(ctx, `
		SELECT id, name, channel_type, config::text, title_template, body_template
		FROM notification_channels WHERE is_enabled=TRUE AND id = ANY($1)
	`, ids)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []alertChannel
	for rows.Next() {
		var c alertChannel
		if rows.Scan(&c.id, &c.name, &c.kind, &c.cfg, &c.title, &c.body) == nil {
			out = append(out, c)
		}
	}
	return out
}

type alertEnvelope struct {
	DeviceID   string
	MapID      string
	MapURL     string
	Device     string
	IP         string
	MapName    string
	Transition string
	Reason     string
}

func (p *Poller) sendChannels(ctx context.Context, channels []alertChannel, deviceID, mapID, device, ip, mapName, transition, reason string) {
	status := strings.ToUpper(transition)
	publicURL := strings.TrimRight(p.cfg.PublicURL, "/")
	mapURL := publicURL
	if mapID != "" {
		mapURL = publicURL + "/maps/" + mapID
	}
	render := func(t string) string {
		r := strings.NewReplacer(
			"{{Status}}", status,
			"{{StatusUpper}}", status,
			"{{Device.Name}}", device,
			"{{Device.FirstAddress}}", ip,
			"{{Map.Name}}", mapName,
			"{{Map.ID}}", mapID,
			"{{Map.URL}}", mapURL,
			"{{Event.Message}}", reason,
			"{{Event.Timestamp}}", time.Now().Format("2006-01-02 15:04:05"),
			"{{StatusIcon}}", statusIcon(transition),
		)
		return r.Replace(t)
	}
	env := alertEnvelope{
		DeviceID: deviceID, MapID: mapID, MapURL: mapURL, Device: device, IP: ip,
		MapName: mapName, Transition: transition, Reason: reason,
	}
	now := time.Now()
	suppressed := false
	for _, c := range channels {
		title := render(c.title)
		body := render(c.body)
		if c.kind != "web_audio" && !p.alerts.allow(now) {
			if !suppressed {
				log.Printf("anti-storm: avisos externos suprimidos (límite %d/min)", p.alerts.limit)
				suppressed = true
			}
			p.recordDelivery(c, env, title, "skipped", 0, fmt.Errorf("suprimido por límite anti-tormenta"), 0)
			continue
		}
		cfg := map[string]any{}
		_ = json.Unmarshal([]byte(secure.UnwrapJSON(c.cfg)), &cfg)
		start := time.Now()
		attempts, err := p.deliverWithRetry(ctx, c, cfg, title, body, env)
		deliveryStatus := "success"
		if err != nil {
			if errors.Is(err, errDeliverySkipped) {
				deliveryStatus = "skipped"
				attempts = 0
			} else {
				deliveryStatus = "failed"
				log.Printf("notification %s (%s): %v", c.kind, c.id, err)
			}
		}
		p.recordDelivery(c, env, title, deliveryStatus, attempts, err, time.Since(start))
	}
}

func (p *Poller) deliverWithRetry(ctx context.Context, c alertChannel, cfg map[string]any, title, body string, env alertEnvelope) (int, error) {
	maxAttempts := 3
	switch c.kind {
	case "agent_action", "runbook", "web_audio":
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		lastErr = p.deliverChannelOnce(ctx, c, cfg, title, body, env)
		if lastErr == nil || errors.Is(lastErr, errDeliverySkipped) || ctx.Err() != nil {
			return attempt, lastErr
		}
		if attempt < maxAttempts {
			timer := time.NewTimer(time.Duration(attempt) * 200 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return attempt, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return maxAttempts, lastErr
}

func (p *Poller) deliverChannelOnce(ctx context.Context, c alertChannel, cfg map[string]any, title, body string, env alertEnvelope) error {
	switch c.kind {
	case "telegram":
		token, _ := cfg["bot_token"].(string)
		chat, _ := cfg["chat_id"].(string)
		if token == "" || chat == "" {
			return fmt.Errorf("%w: bot_token y chat_id son obligatorios", errDeliverySkipped)
		}
		text := fmt.Sprintf("<b>%s</b>\n%s\n<a href=\"%s\">Abrir mapa</a>", title, body, env.MapURL)
		payload := map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true}
		if env.DeviceID != "" && (env.Transition == "down" || env.Transition == "warning" || env.Transition == "flapping") {
			keyboard := [][]map[string]string{
				{{"text": "✅ Reconocer", "callback_data": "ack:" + env.DeviceID}, {"text": "🔇 Silenciar 1h", "callback_data": "mute:" + env.DeviceID}},
				{{"text": "🏓 Ping", "callback_data": "ping:" + env.DeviceID}},
			}
			if env.MapID != "" {
				keyboard = append(keyboard, []map[string]string{{"text": "📍 Localizar en mapa", "url": env.MapURL}})
			}
			payload["reply_markup"] = map[string]any{"inline_keyboard": keyboard}
		}
		return postJSON(ctx, "https://api.telegram.org/bot"+token+"/sendMessage", payload)
	case "webhook", "slack", "discord", "teams", "ntfy":
		targetURL, _ := cfg["url"].(string)
		if targetURL == "" {
			return fmt.Errorf("%w: url obligatoria", errDeliverySkipped)
		}
		extra := map[string]any{
			"device": env.Device, "ip": env.IP, "status": env.Transition,
			"reason": env.Reason, "map": env.MapName, "map_id": env.MapID, "map_url": env.MapURL,
		}
		return notify.SendWebhook(ctx, c.kind, targetURL, title, body, extra)
	case "syslog":
		host, _ := cfg["host"].(string)
		port := 514
		switch v := cfg["port"].(type) {
		case float64:
			if v > 0 && v <= 65535 {
				port = int(v)
			}
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 && n <= 65535 {
				port = n
			}
		}
		return notify.SendSyslog(ctx, host, port, title, body)
	case "pagerduty":
		if key, _ := cfg["routing_key"].(string); key == "" {
			return fmt.Errorf("%w: routing_key obligatoria", errDeliverySkipped)
		}
		return sendPagerDuty(ctx, cfg, title, body, env.Transition, env.DeviceID)
	case "opsgenie":
		if key, _ := cfg["api_key"].(string); key == "" {
			return fmt.Errorf("%w: api_key obligatoria", errDeliverySkipped)
		}
		return sendOpsgenie(ctx, cfg, title, body, env.Transition, env.DeviceID)
	case "sms":
		return sendSMS(ctx, cfg, title+"\n"+body)
	case "email":
		host, _ := cfg["host"].(string)
		from, _ := cfg["from"].(string)
		to, _ := cfg["to"].(string)
		if host == "" || from == "" || to == "" {
			return fmt.Errorf("%w: host, from y to son obligatorios", errDeliverySkipped)
		}
		return sendEmail(cfg, title, body)
	case "agent_action", "runbook":
		return p.runAgentAction(ctx, cfg, title, body, env.DeviceID, env.IP, env.Transition, env.Reason)
	case "web_audio":
		return nil
	default:
		return fmt.Errorf("tipo de canal no soportado: %s", c.kind)
	}
}

func (p *Poller) recordDelivery(c alertChannel, env alertEnvelope, title, status string, attempts int, runErr error, duration time.Duration) {
	if p.pool == nil {
		return
	}
	var channelArg, deviceArg any
	if c.id != "" {
		channelArg = c.id
	}
	if env.DeviceID != "" {
		deviceArg = env.DeviceID
	}
	name := c.name
	if name == "" {
		name = c.id
	}
	errMsg := ""
	if runErr != nil {
		errMsg = runErr.Error()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = p.pool.Exec(ctx, `
		INSERT INTO notification_deliveries
		 (channel_id, channel_name, channel_type, event_type, device_id, device_name, title, status, attempts, error, duration_ms)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, channelArg, truncateDBText(name, 120), c.kind, env.Transition, deviceArg,
		truncateDBText(env.Device, 150), truncateDBText(title, 1000), status, attempts,
		truncateDBText(errMsg, 2000), int(duration.Milliseconds()))
}

func truncateDBText(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (p *Poller) runAgentAction(ctx context.Context, cfg map[string]any, title, body, deviceID, ip, transition, reason string) error {
	agentID, _ := cfg["agent_id"].(string)
	action, _ := cfg["action"].(string)
	if strings.EqualFold(action, "ping") {
		action = "icmp"
	}
	target, _ := cfg["target"].(string)
	target = strings.TrimSpace(target)
	if target == "" {
		target = ip
	}
	status := 200
	var message string
	if agentID == "" || p.agentMgr == nil || !p.agentMgr.Online(agentID) {
		status = 503
		message = "agente offline o no configurado"
	} else {
		allowed := map[string]bool{"icmp": true, "tcp": true, "http": true, "dns": true, "udp": true, "ssh": true, "smtp": true, "ftp": true}
		if !allowed[action] {
			status = 400
			message = "acción no permitida"
		} else {
			config := map[string]any{}
			if raw, ok := cfg["config"].(map[string]any); ok {
				for k, v := range raw {
					config[k] = v
				}
			}
			for _, key := range []string{"port", "send", "path", "scheme", "url", "expect_code", "expect_regex"} {
				if v, ok := cfg[key]; ok {
					config[key] = v
				}
			}
			job := agents.Job{
				ID: "action-" + deviceID, DeviceID: deviceID, ProbeType: action,
				IP: target, TimeoutMS: 5000, Config: config,
			}
			actionCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			res, err := p.agentMgr.Execute(actionCtx, agentID, job)
			if err != nil {
				status = 502
				message = err.Error()
			} else {
				message = res.Message
				if !res.OK {
					status = 502
				}
			}
		}
	}
	details, _ := json.Marshal(map[string]any{
		"action": action, "target": target, "device_id": deviceID,
		"transition": transition, "reason": reason, "message": message,
	})
	_, _ = p.pool.Exec(context.Background(), `
		INSERT INTO audit_logs (username, ip, method, path, status, resource_type, resource_id, details)
		VALUES ('system:agent-action','','JOB','agent_action',$1,'agent',$2,$3::jsonb)
	`, status, agentID, string(details))
	log.Printf("agent action %s → %s (%s): status=%d %s", action, target, agentID, status, message)
	if status >= 400 {
		return fmt.Errorf("%s", message)
	}
	return nil
}

func postJSON(ctx context.Context, url string, payload any) error {
	return notify.PostJSON(ctx, url, payload)
}

func sendPagerDuty(ctx context.Context, cfg map[string]any, title, body, transition, deviceID string) error {
	key, _ := cfg["routing_key"].(string)
	if key == "" {
		return nil
	}
	action := "trigger"
	if transition == "recovered" {
		action = "resolve"
	}
	severity := "error"
	if transition == "warning" {
		severity = "warning"
	}
	payload := map[string]any{
		"routing_key": key, "event_action": action, "dedup_key": "netmonitor-" + deviceID,
		"payload": map[string]any{
			"summary": title + " - " + body, "source": "NetMonitor", "severity": severity,
			"custom_details": map[string]any{"status": transition, "device_id": deviceID},
		},
	}
	return postJSON(ctx, "https://events.pagerduty.com/v2/enqueue", payload)
}

func sendOpsgenie(ctx context.Context, cfg map[string]any, title, body, transition, deviceID string) error {
	key, _ := cfg["api_key"].(string)
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("%w: api_key obligatoria", errDeliverySkipped)
	}
	region, _ := cfg["region"].(string)
	return notify.SendOpsgenie(ctx, key, region, title, body, transition, deviceID)
}

func sendSMS(ctx context.Context, cfg map[string]any, text string) error {
	sid, _ := cfg["account_sid"].(string)
	token, _ := cfg["auth_token"].(string)
	from, _ := cfg["from"].(string)
	to, _ := cfg["to"].(string)
	if strings.TrimSpace(sid) == "" || strings.TrimSpace(token) == "" ||
		strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
		return fmt.Errorf("%w: account_sid, auth_token, from y to son obligatorios", errDeliverySkipped)
	}
	return notify.SendTwilioSMS(ctx, sid, token, from, to, text)
}

func sendEmail(cfg map[string]any, subject, body string) error {
	host, _ := cfg["host"].(string)
	from, _ := cfg["from"].(string)
	to, _ := cfg["to"].(string)
	user, _ := cfg["username"].(string)
	pass, _ := cfg["password"].(string)
	port := 587
	if v, ok := cfg["port"].(float64); ok {
		port = int(v)
	}
	if host == "" || from == "" || to == "" {
		return nil
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	auth := smtp.PlainAuth("", user, pass, host)
	msg := []byte(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s",
		from, to, subject, strings.ReplaceAll(body, "\n", "<br>")))
	return smtp.SendMail(addr, auth, from, []string{to}, msg)
}

func nullableUUID(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func statusIcon(s string) string {
	switch s {
	case "down":
		return "🔴"
	case "warning":
		return "🟡"
	case "recovered", "up":
		return "🟢"
	case "unreachable":
		return "🟠"
	default:
		return "⚪"
	}
}

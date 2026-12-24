package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/netmonitor/netmonitor/internal/auth"
)

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	status := r.URL.Query().Get("status")
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	deviceType := strings.TrimSpace(r.URL.Query().Get("device_type"))
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	monitoring := strings.TrimSpace(r.URL.Query().Get("monitoring"))
	snmp := strings.TrimSpace(r.URL.Query().Get("snmp"))
	user, _ := auth.UserFrom(ctx)
	allowedMapIDs, restricted := s.allowedMapIDs(ctx, user)
	var allowedList []string
	if restricted {
		for id := range allowedMapIDs {
			allowedList = append(allowedList, id)
		}
	}
	var mapFilter any
	if restricted {
		mapFilter = allowedList
	}
	allowedDevices, restrictedGroups := s.allowedDeviceIDs(ctx, user)
	var deviceFilter any
	if restrictedGroups {
		ids := make([]string, 0, len(allowedDevices))
		for id := range allowedDevices {
			ids = append(ids, id)
		}
		deviceFilter = ids
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.name, host(d.primary_ip), COALESCE(ARRAY(SELECT host(x) FROM unnest(d.secondary_ips) x),'{}'),
		       COALESCE(d.dns_name,''), d.device_type,
		       d.status, COALESCE(d.status_reason,''), d.is_acknowledged,
		       COALESCE(d.tags,'{}'), COALESCE(d.custom_fields::text,'{}'),
		       COALESCE(d.snmp_profile_id::text,''), COALESCE(d.notes,''),
		       COALESCE(d.last_seen_up_at, d.created_at), d.is_monitoring_enabled,
		       COALESCE(c.up,0), COALESCE(c.warning,0), COALESCE(c.down,0),
		       COALESCE(ARRAY(SELECT parent_device_id::text FROM device_parents WHERE device_id=d.id),'{}'),
		       d.snmp_profile_mode,
		       COALESCE(effective_profile.id::text,''), COALESCE(effective_profile.name,'')
		FROM devices d
		LEFT JOIN device_types dt ON dt.name = d.device_type
		LEFT JOIN snmp_profiles effective_profile ON effective_profile.id = CASE
			WHEN d.snmp_profile_mode = 'custom' THEN d.snmp_profile_id
			WHEN d.snmp_profile_mode = 'none' THEN NULL
			ELSE dt.snmp_profile_id
		END
		LEFT JOIN LATERAL (
			SELECT count(*) FILTER (WHERE status='up') AS up,
			       count(*) FILTER (WHERE status='warning') AS warning,
			       count(*) FILTER (WHERE status='down') AS down
			FROM device_services WHERE device_id=d.id AND is_enabled=TRUE
		) c ON TRUE
		WHERE ($1='' OR d.status=$1)
		  AND ($2='' OR d.name ILIKE '%'||$2||'%' OR host(d.primary_ip) ILIKE '%'||$2||'%'
		       OR EXISTS (SELECT 1 FROM unnest(d.secondary_ips) sip WHERE host(sip) ILIKE '%'||$2||'%'))
		  AND ($3::uuid[] IS NULL OR EXISTS (
		      SELECT 1 FROM map_elements me WHERE me.device_id=d.id AND me.map_id = ANY($3::uuid[])
		  ))
		  AND ($4::uuid[] IS NULL OR d.id = ANY($4::uuid[]))
		  AND ($5='' OR d.device_type=$5)
		  AND ($6='' OR $6 = ANY(d.tags))
		  AND ($7='' OR ($7='active' AND d.is_monitoring_enabled) OR ($7='paused' AND NOT d.is_monitoring_enabled))
		  AND ($8='' OR ($8='with' AND effective_profile.id IS NOT NULL) OR ($8='without' AND effective_profile.id IS NULL))
		ORDER BY d.name
		LIMIT 1000
	`, status, search, mapFilter, deviceFilter, deviceType, tag, monitoring, snmp)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, ip, dns, typ, st, reason, customJSON, profileID, notes, profileMode, effectiveProfileID, effectiveProfileName string
		var ack, monitoringEnabled bool
		var tags, parents, secondary []string
		var up, warning, down int
		var lastSeen time.Time
		if err := rows.Scan(&id, &name, &ip, &secondary, &dns, &typ, &st, &reason, &ack, &tags, &customJSON,
			&profileID, &notes, &lastSeen, &monitoringEnabled, &up, &warning, &down, &parents,
			&profileMode, &effectiveProfileID, &effectiveProfileName); err != nil {
			continue
		}
		var custom map[string]any
		_ = json.Unmarshal([]byte(customJSON), &custom)
		out = append(out, map[string]any{
			"id": id, "name": name, "primary_ip": ip, "secondary_ips": secondary, "dns_name": dns, "device_type": typ,
			"status": st, "status_text": statusText(st), "status_reason": reason,
			"is_acknowledged": ack, "tags": tags, "custom_fields": custom,
			"snmp_profile_id": profileID, "snmp_profile_mode": profileMode,
			"effective_snmp_profile_id": effectiveProfileID, "snmp_profile_name": effectiveProfileName,
			"notes": notes, "last_seen_up_at": lastSeen,
			"is_monitoring_enabled": monitoringEnabled,
			"services_summary":      map[string]int{"up": up, "warning": warning, "down": down},
			"parent_ids":            parents,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

type deviceRequest struct {
	Name            string         `json:"name"`
	PrimaryIP       string         `json:"primary_ip"`
	SecondaryIPs    []string       `json:"secondary_ips"`
	DNSName         string         `json:"dns_name"`
	MACAddress      string         `json:"mac_address"`
	DeviceType      string         `json:"device_type"`
	SNMPProfileID   string         `json:"snmp_profile_id"`
	SNMPProfileMode string         `json:"snmp_profile_mode"`
	AgentID         string         `json:"agent_id"`
	Tags            []string       `json:"tags"`
	CustomFields    map[string]any `json:"custom_fields"`
	Notes           string         `json:"notes"`
	ParentIDs       []string       `json:"parent_ids"`
	Monitoring      *bool          `json:"is_monitoring_enabled"`
	CreatePing      *bool          `json:"create_default_ping"`
	SysRefresh      *int           `json:"snmp_system_refresh_sec"`
	IfRefresh       *int           `json:"snmp_interfaces_refresh_sec"`
	IPRefresh       *int           `json:"snmp_ips_refresh_sec"`
	ARPRefresh      *int           `json:"snmp_arp_refresh_sec"`
	RouteRefresh    *int           `json:"snmp_routes_refresh_sec"`
}

func (s *Server) createDevice(w http.ResponseWriter, r *http.Request) {
	var req deviceRequest
	if err := decodeBody(r, &req); err != nil || req.Name == "" || req.PrimaryIP == "" {
		writeError(w, http.StatusBadRequest, "name and primary_ip are required")
		return
	}
	user, _ := auth.UserFrom(r.Context())
	allowedProbeTypes := user.AllowedProbeTypes
	if allowedProbeTypes == nil {
		allowedProbeTypes = []string{}
	}
	if req.DeviceType == "" {
		req.DeviceType = "generic"
	}
	if req.Tags == nil {
		req.Tags = []string{}
	}
	custom, _ := json.Marshal(req.CustomFields)
	if req.CustomFields == nil {
		custom = []byte("{}")
	}
	mode := strings.ToLower(strings.TrimSpace(req.SNMPProfileMode))
	profileID := strings.TrimSpace(req.SNMPProfileID)
	switch mode {
	case "":
		if profileID != "" {
			mode = "custom"
		} else {
			mode = "inherit"
		}
	case "inherit", "none":
		profileID = ""
	case "custom":
		if profileID == "" {
			writeError(w, http.StatusBadRequest, "snmp_profile_id es obligatorio en modo personalizado")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "snmp_profile_mode no válido")
		return
	}
	var profile any
	if mode == "custom" {
		var exists bool
		if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM snmp_profiles WHERE id=$1)`, profileID).Scan(&exists); err != nil || !exists {
			writeError(w, http.StatusBadRequest, "perfil SNMP no encontrado")
			return
		}
		profile = profileID
	}
	var agent any
	if req.AgentID != "" {
		if err := s.agentCapacity(r.Context(), req.AgentID, ""); err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		agent = req.AgentID
	}
	monitoring := true
	if req.Monitoring != nil {
		monitoring = *req.Monitoring
	}
	var id string
	err := s.pool.QueryRow(r.Context(), `
		INSERT INTO devices (name, primary_ip, dns_name, device_type, snmp_profile_id, snmp_profile_mode, agent_id, tags, custom_fields, notes, is_monitoring_enabled, snmp_system_refresh_sec, snmp_interfaces_refresh_sec, snmp_ips_refresh_sec, snmp_arp_refresh_sec, snmp_routes_refresh_sec, status)
		VALUES ($1,$2::inet,NULLIF($3,''),$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12,$13,$14,$15,$16,'unknown') RETURNING id
	`, req.Name, req.PrimaryIP, req.DNSName, req.DeviceType, profile, mode, agent, req.Tags, string(custom), req.Notes, monitoring,
		refreshArg(req.SysRefresh), refreshArg(req.IfRefresh), refreshArg(req.IPRefresh), refreshArg(req.ARPRefresh), refreshArg(req.RouteRefresh)).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.MACAddress != "" {
		_, _ = s.pool.Exec(r.Context(), `UPDATE devices SET mac_address=$2 WHERE id=$1`, id, strings.ToLower(strings.TrimSpace(req.MACAddress)))
	}
	if len(req.SecondaryIPs) > 0 {
		_, _ = s.pool.Exec(r.Context(), `UPDATE devices SET secondary_ips=$2::inet[] WHERE id=$1`, id, req.SecondaryIPs)
	}
	_, _ = s.pool.Exec(r.Context(), `
		INSERT INTO device_services (device_id, probe_id, custom_name, interval_sec, timeout_ms, down_retries, up_retries)
		SELECT $1, p.id, p.name, p.default_interval_sec, p.default_timeout_ms, p.default_down_retries, p.default_up_retries
		FROM probes p JOIN device_types dt ON p.id = ANY(dt.probe_ids)
		WHERE dt.name=$2
		  AND (cardinality($3::text[]) = 0 OR p.probe_type = ANY($3::text[]))
		ON CONFLICT DO NOTHING
	`, id, req.DeviceType, allowedProbeTypes)
	for _, parent := range req.ParentIDs {
		_, _ = s.pool.Exec(r.Context(), `INSERT INTO device_parents (device_id,parent_device_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, id, parent)
	}
	createPing := true
	if req.CreatePing != nil {
		createPing = *req.CreatePing
	}
	if createPing && probeTypeAllowed(user, "icmp") {
		_, _ = s.pool.Exec(r.Context(), `
			INSERT INTO device_services (device_id, probe_id, custom_name, interval_sec, timeout_ms, down_retries, up_retries)
			SELECT $1, id, 'Ping', default_interval_sec, default_timeout_ms, default_down_retries, default_up_retries
			FROM probes WHERE name='Ping' LIMIT 1
			ON CONFLICT DO NOTHING
		`, id)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"success": true, "data": map[string]any{"id": id}})
}

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	deviceID := chi.URLParam(r, "id")
	var id, name, ip, dns, mac, vendor, typ, status, reason, profileID, profileMode, effectiveProfileID, effectiveProfileName, agentID, notes, customJSON, maintenanceUntil, maintenanceNote string
	var ack, monitoring bool
	var sysRefresh, ifRefresh, ipRefresh, arpRefresh, routeRefresh int
	var pollInterval, pollRetries, pollNotify int
	var pollAgent string
	var tags, secondary []string
	var lastChange, lastSeen time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT d.id, d.name, host(d.primary_ip), COALESCE(ARRAY(SELECT host(x) FROM unnest(d.secondary_ips) x),'{}'), COALESCE(d.dns_name,''), COALESCE(d.mac_address,''), COALESCE(d.vendor,''),
		       d.device_type, d.status, d.status_reason, COALESCE(d.is_acknowledged,false),
		       COALESCE(d.tags,'{}'), COALESCE(d.custom_fields::text,'{}'), COALESCE(d.snmp_profile_id::text,''),
		       d.snmp_profile_mode,
		       COALESCE(effective_profile.id::text,''), COALESCE(effective_profile.name,''),
		       COALESCE(d.agent_id::text,''), COALESCE(d.notes,''), d.is_monitoring_enabled,
		       COALESCE(d.last_status_change_at, d.created_at), COALESCE(d.last_seen_up_at, d.created_at),
		       COALESCE(d.maintenance_until::text,''), COALESCE(d.maintenance_note,''),
		       COALESCE(d.snmp_system_refresh_sec,-1), COALESCE(d.snmp_interfaces_refresh_sec,-1), COALESCE(d.snmp_ips_refresh_sec,-1), COALESCE(d.snmp_arp_refresh_sec,-1), COALESCE(d.snmp_routes_refresh_sec,-1),
		       COALESCE(d.poll_interval_sec,0), COALESCE(d.poll_down_retries,0), COALESCE(d.poll_agent_id::text,''),
		       COALESCE(d.poll_notifications_enabled::int,-1)
		FROM devices d
		LEFT JOIN device_types dt ON dt.name = d.device_type
		LEFT JOIN snmp_profiles effective_profile ON effective_profile.id = CASE
			WHEN d.snmp_profile_mode = 'custom' THEN d.snmp_profile_id
			WHEN d.snmp_profile_mode = 'none' THEN NULL
			ELSE dt.snmp_profile_id
		END
		WHERE d.id=$1
	`, deviceID).Scan(&id, &name, &ip, &secondary, &dns, &mac, &vendor, &typ, &status, &reason, &ack, &tags,
		&customJSON, &profileID, &profileMode, &effectiveProfileID, &effectiveProfileName, &agentID, &notes, &monitoring, &lastChange, &lastSeen, &maintenanceUntil, &maintenanceNote,
		&sysRefresh, &ifRefresh, &ipRefresh, &arpRefresh, &routeRefresh, &pollInterval, &pollRetries, &pollAgent, &pollNotify)
	if err != nil {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}
	var custom map[string]any
	_ = json.Unmarshal([]byte(customJSON), &custom)
	parents := []string{}
	rows, _ := s.pool.Query(ctx, `SELECT parent_device_id::text FROM device_parents WHERE device_id=$1`, deviceID)
	if rows != nil {
		for rows.Next() {
			var p string
			_ = rows.Scan(&p)
			parents = append(parents, p)
		}
		rows.Close()
	}
	services := []map[string]any{}
	user, _ := auth.UserFrom(ctx)
	srows, err := s.pool.Query(ctx, `
		SELECT ds.id, ds.probe_id, p.name, p.probe_type, COALESCE(ds.custom_name,''), ds.status,
		       ds.interval_sec, ds.timeout_ms, ds.down_retries, ds.up_retries,
		       ds.is_critical, ds.affects_device_status, ds.is_enabled,
		       ds.last_value::float8, COALESCE(ds.last_value_text,''), COALESCE(ds.last_output_message,''), COALESCE(p.unit,''),
		       (COALESCE(p.value_expression,'') ILIKE '%uptime_format%' OR COALESCE(ds.last_value_text,'') <> '') AS is_text,
		       ds.last_check_at, COALESCE(ds.config_overrides::text,'{}')
		FROM device_services ds JOIN probes p ON p.id=ds.probe_id
		WHERE ds.device_id=$1 ORDER BY p.name, ds.custom_name
	`, deviceID)
	if err == nil {
		defer srows.Close()
		for srows.Next() {
			var sid, probeID, pname, ptype, customName, st, unit, msg, valueText, overrides string
			var interval, timeout, retries, upRetries int
			var critical, affects, enabled, isText bool
			var value *float64
			var lastCheck *time.Time
			if srows.Scan(&sid, &probeID, &pname, &ptype, &customName, &st, &interval, &timeout, &retries,
				&upRetries, &critical, &affects, &enabled, &value, &valueText, &msg, &unit, &isText, &lastCheck, &overrides) == nil {
				if !probeTypeAllowed(user, ptype) {
					continue
				}
				var config any
				_ = json.Unmarshal([]byte(overrides), &config)
				services = append(services, map[string]any{
					"id": sid, "probe_id": probeID, "probe_name": pname, "probe_type": ptype,
					"name": customName, "status": st, "status_text": statusText(st),
					"interval_sec": interval, "timeout_ms": timeout, "down_retries": retries,
					"up_retries": upRetries, "is_critical": critical,
					"affects_device_status": affects, "is_enabled": enabled,
					"last_value": value, "last_value_text": valueText, "last_output_message": msg, "unit": unit,
					"is_text":       isText,
					"last_check_at": lastCheck, "config_overrides": config,
				})
			}
		}
	}
	refresh := s.effectiveSNMPRefresh(r, sysRefresh, ifRefresh, ipRefresh, arpRefresh, routeRefresh)
	overrides := map[string]any{}
	if sysRefresh >= 0 {
		overrides["system_sec"] = sysRefresh
	}
	if ifRefresh >= 0 {
		overrides["interfaces_sec"] = ifRefresh
	}
	if ipRefresh >= 0 {
		overrides["ips_sec"] = ipRefresh
	}
	if arpRefresh >= 0 {
		overrides["arp_sec"] = arpRefresh
	}
	if routeRefresh >= 0 {
		overrides["routes_sec"] = routeRefresh
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"id": id, "name": name, "primary_ip": ip, "secondary_ips": secondary, "dns_name": dns, "mac_address": mac, "vendor": vendor,
		"device_type": typ, "status": status, "status_text": statusText(status), "status_reason": reason,
		"is_acknowledged": ack, "tags": tags, "custom_fields": custom, "snmp_profile_id": profileID,
		"snmp_profile_mode": profileMode, "effective_snmp_profile_id": effectiveProfileID,
		"snmp_profile_name": effectiveProfileName,
		"agent_id":          agentID, "notes": notes, "is_monitoring_enabled": monitoring, "last_status_change_at": lastChange,
		"last_seen_up_at": lastSeen, "parent_ids": parents, "services": services,
		"maintenance_until": maintenanceUntil, "maintenance_note": maintenanceNote,
		"poll_interval_sec": pollInterval, "poll_down_retries": pollRetries,
		"poll_agent_id": pollAgent, "poll_notifications": pollNotify,
		"snmp_refresh": map[string]any{
			"system_sec": refresh.SystemSec, "interfaces_sec": refresh.InterfacesSec,
			"ips_sec": refresh.IPsSec, "arp_sec": refresh.ARPSec, "routes_sec": refresh.RoutesSec,
			"overrides": overrides,
		},
	}})
}

type updateDeviceRequest struct {
	Name            *string        `json:"name"`
	PrimaryIP       *string        `json:"primary_ip"`
	SecondaryIPs    []string       `json:"secondary_ips"`
	DNSName         *string        `json:"dns_name"`
	MACAddress      *string        `json:"mac_address"`
	DeviceType      *string        `json:"device_type"`
	SNMPProfileID   *string        `json:"snmp_profile_id"`
	SNMPProfileMode *string        `json:"snmp_profile_mode"`
	AgentID         *string        `json:"agent_id"`
	Tags            []string       `json:"tags"`
	CustomFields    map[string]any `json:"custom_fields"`
	Notes           *string        `json:"notes"`
	ParentIDs       []string       `json:"parent_ids"`
	Monitoring      *bool          `json:"is_monitoring_enabled"`
	SysRefresh      *int           `json:"snmp_system_refresh_sec"`
	IfRefresh       *int           `json:"snmp_interfaces_refresh_sec"`
	IPRefresh       *int           `json:"snmp_ips_refresh_sec"`
	ARPRefresh      *int           `json:"snmp_arp_refresh_sec"`
	RouteRefresh    *int           `json:"snmp_routes_refresh_sec"`
	PollInterval    *int           `json:"poll_interval_sec"`
	PollRetries     *int           `json:"poll_down_retries"`
	PollAgentID     *string        `json:"poll_agent_id"`
	PollNotify      *int           `json:"poll_notifications"`
}

func (s *Server) updateDevice(w http.ResponseWriter, r *http.Request) {
	var req updateDeviceRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	deviceID := chi.URLParam(r, "id")
	profileArg := "__KEEP__"
	modeArg := "__KEEP__"
	if req.SNMPProfileMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*req.SNMPProfileMode))
		switch mode {
		case "inherit", "none":
			modeArg = mode
			profileArg = ""
		case "custom":
			modeArg = "custom"
			if req.SNMPProfileID == nil || strings.TrimSpace(*req.SNMPProfileID) == "" {
				writeError(w, http.StatusBadRequest, "snmp_profile_id es obligatorio en modo personalizado")
				return
			}
			profileArg = strings.TrimSpace(*req.SNMPProfileID)
		default:
			writeError(w, http.StatusBadRequest, "snmp_profile_mode no válido")
			return
		}
	} else if req.SNMPProfileID != nil {
		profileArg = strings.TrimSpace(*req.SNMPProfileID)
		if profileArg == "" {
			modeArg = "none"
		} else {
			modeArg = "custom"
		}
	}
	if modeArg == "custom" {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM snmp_profiles WHERE id=$1)`, profileArg).Scan(&exists); err != nil || !exists {
			writeError(w, http.StatusBadRequest, "perfil SNMP no encontrado")
			return
		}
	}
	agentArg := "__KEEP__"
	if req.AgentID != nil {
		agentArg = *req.AgentID
		if agentArg != "" {
			if err := s.agentCapacity(r.Context(), agentArg, deviceID); err != nil {
				writeError(w, http.StatusConflict, err.Error())
				return
			}
		}
	}
	var customJSON any
	if req.CustomFields != nil {
		b, _ := json.Marshal(req.CustomFields)
		customJSON = string(b)
	}
	req.SysRefresh = normalizeRefresh(req.SysRefresh)
	req.IfRefresh = normalizeRefresh(req.IfRefresh)
	req.IPRefresh = normalizeRefresh(req.IPRefresh)
	req.ARPRefresh = normalizeRefresh(req.ARPRefresh)
	req.RouteRefresh = normalizeRefresh(req.RouteRefresh)
	_, err := s.pool.Exec(ctx, `
		UPDATE devices SET
		 name=COALESCE($2,name), primary_ip=COALESCE(NULLIF($3,''),host(primary_ip))::inet,
		 dns_name=COALESCE($4,dns_name), device_type=COALESCE($5,device_type),
		 snmp_profile_id=CASE WHEN $6::text='__KEEP__' THEN snmp_profile_id WHEN $6::text='' THEN NULL ELSE $6::uuid END,
		 snmp_profile_mode=CASE WHEN $23::text='__KEEP__' THEN snmp_profile_mode ELSE $23::text END,
		 agent_id=CASE WHEN $11::text='__KEEP__' THEN agent_id WHEN $11::text='' THEN NULL ELSE $11::uuid END,
		 tags=COALESCE($7,tags),
		 custom_fields=CASE WHEN $8::text IS NULL THEN custom_fields ELSE $8::jsonb END,
		 notes=COALESCE($9,notes), is_monitoring_enabled=COALESCE($10,is_monitoring_enabled),
		 mac_address=COALESCE($12,mac_address),
		 snmp_system_refresh_sec=CASE WHEN $13::int = -1 THEN NULL ELSE COALESCE($13,snmp_system_refresh_sec) END,
		 snmp_interfaces_refresh_sec=CASE WHEN $14::int = -1 THEN NULL ELSE COALESCE($14,snmp_interfaces_refresh_sec) END,
		 snmp_ips_refresh_sec=CASE WHEN $15::int = -1 THEN NULL ELSE COALESCE($15,snmp_ips_refresh_sec) END,
		 snmp_arp_refresh_sec=CASE WHEN $16::int = -1 THEN NULL ELSE COALESCE($16,snmp_arp_refresh_sec) END,
		 snmp_routes_refresh_sec=CASE WHEN $17::int = -1 THEN NULL ELSE COALESCE($17,snmp_routes_refresh_sec) END,
		 secondary_ips=CASE WHEN $18::inet[] IS NULL THEN secondary_ips ELSE $18::inet[] END,
		 poll_interval_sec=CASE WHEN $19::int = -1 THEN NULL WHEN $19::int > 0 THEN $19 ELSE poll_interval_sec END,
		 poll_down_retries=CASE WHEN $20::int = -1 THEN NULL WHEN $20::int > 0 THEN $20 ELSE poll_down_retries END,
		 poll_agent_id=CASE WHEN $21::text IS NULL THEN poll_agent_id WHEN $21::text='' THEN NULL ELSE $21::uuid END,
		 poll_notifications_enabled=CASE WHEN $22::int = -1 THEN NULL WHEN $22::int = 0 THEN FALSE WHEN $22::int = 1 THEN TRUE ELSE poll_notifications_enabled END,
		 updated_at=NOW()
		WHERE id=$1
	`, deviceID, req.Name, req.PrimaryIP, req.DNSName, req.DeviceType, profileArg, req.Tags, customJSON, req.Notes, req.Monitoring, agentArg, req.MACAddress,
		req.SysRefresh, req.IfRefresh, req.IPRefresh, req.ARPRefresh, req.RouteRefresh, req.SecondaryIPs,
		req.PollInterval, req.PollRetries, req.PollAgentID, req.PollNotify, modeArg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.ParentIDs != nil {
		_, _ = s.pool.Exec(ctx, `DELETE FROM device_parents WHERE device_id=$1`, deviceID)
		for _, p := range req.ParentIDs {
			if p != deviceID {
				_, _ = s.pool.Exec(ctx, `INSERT INTO device_parents (device_id,parent_device_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, deviceID, p)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	_, err := s.pool.Exec(r.Context(), `DELETE FROM devices WHERE id=$1`, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) acknowledgeDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note     string `json:"note"`
		Duration int    `json:"duration_minutes"`
	}
	_ = decodeBody(r, &req)
	u, _ := auth.UserFrom(r.Context())
	var expires any
	if req.Duration > 0 {
		expires = time.Now().Add(time.Duration(req.Duration) * time.Minute)
	}
	_, err := s.pool.Exec(r.Context(), `
		UPDATE devices SET is_acknowledged=TRUE, ack_by=$2, ack_note=$3, ack_expires_at=$4, updated_at=NOW()
		WHERE id=$1
	`, chi.URLParam(r, "id"), u.Username, req.Note, expires)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.pool.Exec(r.Context(), `
		UPDATE outages SET acknowledged=TRUE, acknowledged_by=$2, acknowledged_at=NOW()
		WHERE device_id=$1 AND ended_at IS NULL
	`, chi.URLParam(r, "id"), u.Username)
	if s.notifyAck != nil {
		s.notifyAck(r.Context(), chi.URLParam(r, "id"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) unacknowledgeDevice(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, err := s.pool.Exec(ctx, `
		UPDATE devices SET is_acknowledged=FALSE, ack_by=NULL, ack_note=NULL, ack_expires_at=NULL, updated_at=NOW()
		WHERE id=$1
	`, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE outages SET acknowledged=FALSE, acknowledged_by=NULL, acknowledged_at=NULL
		WHERE device_id=$1 AND ended_at IS NULL
	`, chi.URLParam(r, "id"))
	if s.notifyUnack != nil {
		s.notifyUnack(r.Context(), chi.URLParam(r, "id"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) setMaintenance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Minutes int    `json:"minutes"`
		Note    string `json:"note"`
	}
	_ = decodeBody(r, &req)
	var until any
	if req.Minutes > 0 {
		until = time.Now().Add(time.Duration(req.Minutes) * time.Minute)
	}
	_, err := s.pool.Exec(r.Context(), `
		UPDATE devices SET maintenance_until=$2, maintenance_note=NULLIF($3,''), updated_at=NOW() WHERE id=$1
	`, chi.URLParam(r, "id"), until, req.Note)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) pollNow(w http.ResponseWriter, r *http.Request) {
	_, err := s.pool.Exec(r.Context(), `UPDATE device_services SET last_check_at=NULL WHERE device_id=$1`, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) listServices(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())
	rows, err := s.pool.Query(r.Context(), `
		SELECT ds.id, ds.probe_id, p.name, p.probe_type, COALESCE(ds.custom_name,''), ds.status,
		       ds.interval_sec, ds.timeout_ms, ds.down_retries, ds.up_retries,
		       ds.is_critical, ds.affects_device_status, ds.is_enabled,
		       ds.last_check_at, ds.last_value::float8, COALESCE(ds.last_value_text,''), COALESCE(ds.last_output_message,''),
		       COALESCE(p.unit,''), COALESCE(ds.config_overrides::text,'{}'),
		       (COALESCE(p.value_expression,'') ILIKE '%uptime_format%' OR COALESCE(ds.last_value_text,'') <> '') AS is_text
		FROM device_services ds JOIN probes p ON p.id=ds.probe_id
		WHERE ds.device_id=$1 ORDER BY p.name, ds.custom_name
	`, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, probeID, pname, ptype, customName, st, msg, valueText, unit, overrides string
		var interval, timeout, downRetries, upRetries int
		var critical, affects, enabled, isText bool
		var value *float64
		var last *time.Time
		if rows.Scan(&id, &probeID, &pname, &ptype, &customName, &st, &interval, &timeout,
			&downRetries, &upRetries, &critical, &affects, &enabled, &last, &value,
			&valueText, &msg, &unit, &overrides, &isText) == nil {
			if !probeTypeAllowed(user, ptype) {
				continue
			}
			var config any
			_ = json.Unmarshal([]byte(overrides), &config)
			out = append(out, map[string]any{
				"id": id, "probe_id": probeID, "probe_name": pname, "probe_type": ptype,
				"name": customName, "status": st, "status_text": statusText(st),
				"interval_sec": interval, "timeout_ms": timeout, "down_retries": downRetries,
				"up_retries": upRetries, "is_critical": critical,
				"affects_device_status": affects, "is_enabled": enabled,
				"last_output_message": msg, "last_check_at": last, "last_value": value,
				"last_value_text": valueText, "unit": unit, "is_text": isText, "config_overrides": config,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

type addServiceRequest struct {
	ProbeID       string `json:"probe_id"`
	CustomName    string `json:"custom_name"`
	IntervalSec   int    `json:"interval_sec"`
	TimeoutMs     int    `json:"timeout_ms"`
	DownRetries   int    `json:"down_retries"`
	UpRetries     int    `json:"up_retries"`
	IsCritical    *bool  `json:"is_critical"`
	AffectsDevice *bool  `json:"affects_device_status"`
	Config        any    `json:"config_overrides"`
}

func (s *Server) addService(w http.ResponseWriter, r *http.Request) {
	var req addServiceRequest
	if err := decodeBody(r, &req); err != nil || req.ProbeID == "" {
		writeError(w, http.StatusBadRequest, "probe_id is required")
		return
	}
	user, _ := auth.UserFrom(r.Context())
	var probeType string
	if err := s.pool.QueryRow(r.Context(), `SELECT probe_type FROM probes WHERE id=$1`, req.ProbeID).Scan(&probeType); err != nil {
		writeError(w, http.StatusBadRequest, "sonda no encontrada")
		return
	}
	if !probeTypeAllowed(user, probeType) {
		writeError(w, http.StatusForbidden, "sin permiso para este tipo de sonda")
		return
	}
	if req.IntervalSec <= 0 {
		req.IntervalSec = 30
	}
	if req.TimeoutMs <= 0 {
		req.TimeoutMs = 2000
	}
	if req.DownRetries <= 0 {
		req.DownRetries = 3
	}
	if req.UpRetries <= 0 {
		req.UpRetries = 1
	}
	critical := true
	if req.IsCritical != nil {
		critical = *req.IsCritical
	}
	affects := true
	if req.AffectsDevice != nil {
		affects = *req.AffectsDevice
	}
	overrides, _ := json.Marshal(req.Config)
	if req.Config == nil {
		overrides = []byte("{}")
	}
	name := req.CustomName
	if name == "" {
		_ = s.pool.QueryRow(r.Context(), `SELECT name FROM probes WHERE id=$1`, req.ProbeID).Scan(&name)
	}
	var id string
	err := s.pool.QueryRow(r.Context(), `
		INSERT INTO device_services (device_id, probe_id, custom_name, interval_sec, timeout_ms, down_retries,
		 up_retries, is_critical, affects_device_status, config_overrides)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb) RETURNING id
	`, chi.URLParam(r, "id"), req.ProbeID, name, req.IntervalSec, req.TimeoutMs, req.DownRetries,
		req.UpRetries, critical, affects, string(overrides)).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"success": true, "data": map[string]any{"id": id}})
}

type updateServiceRequest struct {
	CustomName    *string `json:"custom_name"`
	IntervalSec   *int    `json:"interval_sec"`
	TimeoutMs     *int    `json:"timeout_ms"`
	DownRetries   *int    `json:"down_retries"`
	UpRetries     *int    `json:"up_retries"`
	IsCritical    *bool   `json:"is_critical"`
	AffectsDevice *bool   `json:"affects_device_status"`
	IsEnabled     *bool   `json:"is_enabled"`
	Config        any     `json:"config_overrides"`
}

func (s *Server) updateService(w http.ResponseWriter, r *http.Request) {
	var req updateServiceRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	deviceID := chi.URLParam(r, "id")
	serviceID := chi.URLParam(r, "serviceID")
	if req.IntervalSec != nil && *req.IntervalSec <= 0 {
		writeError(w, http.StatusBadRequest, "interval_sec debe ser mayor que 0")
		return
	}
	if req.TimeoutMs != nil && *req.TimeoutMs <= 0 {
		writeError(w, http.StatusBadRequest, "timeout_ms debe ser mayor que 0")
		return
	}
	if req.DownRetries != nil && *req.DownRetries <= 0 {
		writeError(w, http.StatusBadRequest, "down_retries debe ser mayor que 0")
		return
	}
	if req.UpRetries != nil && *req.UpRetries <= 0 {
		writeError(w, http.StatusBadRequest, "up_retries debe ser mayor que 0")
		return
	}
	user, _ := auth.UserFrom(r.Context())
	var probeType string
	err := s.pool.QueryRow(r.Context(), `
		SELECT p.probe_type
		FROM device_services ds JOIN probes p ON p.id=ds.probe_id
		WHERE ds.id=$1 AND ds.device_id=$2
	`, serviceID, deviceID).Scan(&probeType)
	if err != nil {
		writeError(w, http.StatusNotFound, "sonda del dispositivo no encontrada")
		return
	}
	if !probeTypeAllowed(user, probeType) {
		writeError(w, http.StatusForbidden, "sin permiso para este tipo de sonda")
		return
	}
	var customName any
	if req.CustomName != nil {
		customName = strings.TrimSpace(*req.CustomName)
	}
	var configJSON any
	if req.Config != nil {
		encoded, err := json.Marshal(req.Config)
		if err != nil {
			writeError(w, http.StatusBadRequest, "config_overrides inválido")
			return
		}
		configJSON = string(encoded)
	}
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE device_services SET
		 custom_name=COALESCE($3,custom_name),
		 interval_sec=COALESCE($4,interval_sec),
		 timeout_ms=COALESCE($5,timeout_ms),
		 down_retries=COALESCE($6,down_retries),
		 up_retries=COALESCE($7,up_retries),
		 is_critical=COALESCE($8,is_critical),
		 affects_device_status=COALESCE($9,affects_device_status),
		 is_enabled=COALESCE($10,is_enabled),
		 config_overrides=CASE WHEN $11::jsonb IS NULL THEN config_overrides ELSE $11::jsonb END,
		 updated_at=NOW()
		WHERE id=$1 AND device_id=$2
	`, serviceID, deviceID, customName, req.IntervalSec, req.TimeoutMs, req.DownRetries,
		req.UpRetries, req.IsCritical, req.AffectsDevice, req.IsEnabled, configJSON)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "sonda del dispositivo no encontrada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

type ensureProbeRequest struct {
	Method        string `json:"method"`
	TCPPort       int    `json:"tcp_port"`
	SNMPProfileID string `json:"snmp_profile_id"`
}

// ensureDeviceProbe adds a reachability probe that matches how the host was
// discovered. Devices discovered through SNMP/TCP usually block ICMP, so a
// default Ping probe would mark them down forever.
func (s *Server) ensureDeviceProbe(w http.ResponseWriter, r *http.Request) {
	var req ensureProbeRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	deviceID := chi.URLParam(r, "id")
	method := normalizeProbeMethod(req.Method)
	user, _ := auth.UserFrom(r.Context())
	if !s.canAccessDevice(r.Context(), user, deviceID) {
		writeError(w, http.StatusForbidden, "sin acceso a este dispositivo")
		return
	}
	if !probeTypeAllowed(user, method) {
		writeError(w, http.StatusForbidden, "sin permiso para este tipo de sonda")
		return
	}
	var currentProfile string
	if err := s.pool.QueryRow(r.Context(), `
		SELECT COALESCE(CASE
			WHEN d.snmp_profile_mode = 'custom' THEN d.snmp_profile_id
			WHEN d.snmp_profile_mode = 'none' THEN NULL
			ELSE dt.snmp_profile_id
		END::text,'')
		FROM devices d
		LEFT JOIN device_types dt ON dt.name=d.device_type
		WHERE d.id=$1
	`, deviceID).Scan(&currentProfile); err != nil {
		writeError(w, http.StatusNotFound, "device not found")
		return
	}

	rows, err := s.pool.Query(r.Context(), `
		SELECT p.probe_type, COALESCE(ds.custom_name,'')
		FROM device_services ds JOIN probes p ON p.id=ds.probe_id
		WHERE ds.device_id=$1 AND ds.is_enabled=TRUE
	`, deviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var types, names []string
	for rows.Next() {
		var typ, name string
		if rows.Scan(&typ, &name) == nil {
			types = append(types, typ)
			names = append(names, name)
		}
	}
	rows.Close()
	onlyDefaultPing := len(types) == 1 && types[0] == "icmp" && names[0] == "Ping"
	if len(types) > 0 && !(onlyDefaultPing && method != "icmp") {
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
			"created": false, "reason": "el dispositivo ya tiene sondas activas",
		}})
		return
	}

	if method == "snmp" {
		profile := strings.TrimSpace(req.SNMPProfileID)
		if profile != "" {
			var exists bool
			if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM snmp_profiles WHERE id=$1)`, profile).Scan(&exists); err != nil || !exists {
				writeError(w, http.StatusBadRequest, "perfil SNMP no encontrado")
				return
			}
			if _, err := s.pool.Exec(r.Context(), `UPDATE devices SET snmp_profile_id=$2, snmp_profile_mode='custom' WHERE id=$1`, deviceID, profile); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		} else if currentProfile == "" {
			writeError(w, http.StatusBadRequest, "snmp_profile_id is required for an SNMP probe")
			return
		}
	}

	created, err := ensureDefaultProbe(r.Context(), s.pool, deviceID, method, req.TCPPort)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if onlyDefaultPing && method != "icmp" {
		// Disable the old ping only after the replacement probe was created,
		// so an invalid TCP port or missing probe cannot leave the device
		// without any probe affecting its status.
		_, _ = s.pool.Exec(r.Context(), `
			UPDATE device_services ds
			SET is_critical=false, affects_device_status=false
			FROM probes p
			WHERE ds.probe_id=p.id AND ds.device_id=$1 AND p.probe_type='icmp'
		`, deviceID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"created": created, "method": method,
	}})
}

func (s *Server) deleteService(w http.ResponseWriter, r *http.Request) {
	_, err := s.pool.Exec(r.Context(), `DELETE FROM device_services WHERE id=$1 AND device_id=$2`,
		chi.URLParam(r, "serviceID"), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

var _ = strconv.Itoa

func refreshArg(v *int) any {
	if v == nil || *v < 0 {
		return nil
	}
	n := *v
	if n > 86400 {
		n = 86400
	}
	return n
}

func normalizeRefresh(v *int) *int {
	if v == nil {
		return nil
	}
	if *v == -1 {
		n := -1
		return &n
	}
	n := *v
	if n < 0 {
		n = 0
	}
	if n > 86400 {
		n = 86400
	}
	return &n
}

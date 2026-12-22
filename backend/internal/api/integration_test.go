package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netmonitor/netmonitor/internal/auth"
	"github.com/netmonitor/netmonitor/internal/config"
	"github.com/netmonitor/netmonitor/internal/db"
	"github.com/netmonitor/netmonitor/internal/secure"
	"github.com/netmonitor/netmonitor/internal/state"
	"github.com/netmonitor/netmonitor/internal/ws"
	"golang.org/x/crypto/bcrypt"
)

func integrationDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL/Redis integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect TEST_DATABASE_URL: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func integrationRedis(t *testing.T) *state.Store {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("TEST_REDIS_URL"))
	if url == "" {
		t.Skip("TEST_REDIS_URL not set; skipping PostgreSQL/Redis integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	store, err := state.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect TEST_REDIS_URL: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestMigrationsBaseDefaultsAndSecretsIntegration(t *testing.T) {
	pool := integrationDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	oldKey := "integration-old-encryption-key-32-bytes!!"
	newKey := "integration-new-encryption-key-32-bytes!!"
	secure.SetKeys(oldKey, "")
	t.Cleanup(func() { secure.SetKeys(oldKey, "") })

	if err := db.Migrate(ctx, pool, false); err != nil {
		t.Fatalf("migrate (first): %v", err)
	}
	if err := db.Migrate(ctx, pool, false); err != nil {
		t.Fatalf("migrate (second/idempotent): %v", err)
	}

	var functions, templates, channels, rules, demoMaps int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM functions WHERE is_builtin=TRUE`).Scan(&functions)
	if functions < 4 {
		t.Fatalf("expected built-in functions with SEED_DEMO=false, got %d", functions)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM routeros_templates WHERE is_builtin=TRUE`).Scan(&templates)
	if templates < 4 {
		t.Fatalf("expected built-in RouterOS templates, got %d", templates)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM notification_channels WHERE id='c0000000-0000-4000-8000-000000000001'`).Scan(&channels)
	if channels != 1 {
		t.Fatalf("expected default NOC channel, got %d", channels)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM alert_rules WHERE id='d0000000-0000-4000-8000-000000000001'`).Scan(&rules)
	if rules != 1 {
		t.Fatalf("expected default alert rule, got %d", rules)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM maps WHERE id='10000000-0000-4000-8000-000000000001'`).Scan(&demoMaps)
	if demoMaps != 0 {
		t.Fatalf("demo maps must not be created with SEED_DEMO=false")
	}
	var hasIndex, hasDroppedColumn bool
	_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname='idx_service_metrics_device_time')`).Scan(&hasIndex)
	if !hasIndex {
		t.Fatal("expected idx_service_metrics_device_time")
	}
	_ = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_name='alert_rules' AND column_name='filter_probe_ids')`).Scan(&hasDroppedColumn)
	if hasDroppedColumn {
		t.Fatal("filter_probe_ids should be removed by migration 007")
	}
	if err := db.ValidateSecrets(ctx, pool); err != nil {
		t.Fatalf("ValidateSecrets with current key: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var profileID, channelID, routerID, deviceID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO snmp_profiles (name, version, community, v3_auth_pass, v3_priv_pass)
		VALUES ($1,'v3','plain-community','plain-auth','plain-priv') RETURNING id
	`, "itest-profile-"+suffix).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO notification_channels (name, channel_type, config)
		VALUES ($1,'webhook','{"url":"https://example.invalid/hook"}') RETURNING id
	`, "itest-channel-"+suffix).Scan(&channelID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO routeros_credentials (name, username, password)
		VALUES ($1,'api','plain-router-password') RETURNING id
	`, "itest-router-"+suffix).Scan(&routerID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO devices (name, primary_ip, device_type)
		VALUES ($1,'192.0.2.254','generic') RETURNING id
	`, "itest-device-"+suffix).Scan(&deviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO device_credentials (device_id, kind, username, password)
		VALUES ($1,'ssh','root','plain-device-password')
	`, deviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_settings (key, value, updated_at)
		VALUES ('reports.storage', '{"type":"local","path":"./reports"}', NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM snmp_profiles WHERE id=$1`, profileID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM notification_channels WHERE id=$1`, channelID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM routeros_credentials WHERE id=$1`, routerID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM devices WHERE id=$1`, deviceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM system_settings WHERE key='reports.storage'`)
	})

	if err := db.EncryptExistingSecrets(ctx, pool); err != nil {
		t.Fatalf("EncryptExistingSecrets: %v", err)
	}
	var community, authPass, privPass, channelCfg, routerPass, devicePass, storage string
	_ = pool.QueryRow(ctx, `SELECT community, COALESCE(v3_auth_pass,''), COALESCE(v3_priv_pass,'') FROM snmp_profiles WHERE id=$1`, profileID).Scan(&community, &authPass, &privPass)
	_ = pool.QueryRow(ctx, `SELECT config::text FROM notification_channels WHERE id=$1`, channelID).Scan(&channelCfg)
	_ = pool.QueryRow(ctx, `SELECT password FROM routeros_credentials WHERE id=$1`, routerID).Scan(&routerPass)
	_ = pool.QueryRow(ctx, `SELECT password FROM device_credentials WHERE device_id=$1 AND kind='ssh'`, deviceID).Scan(&devicePass)
	_ = pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='reports.storage'`).Scan(&storage)
	if !secure.IsEncrypted(community) || !secure.IsEncrypted(authPass) || !secure.IsEncrypted(privPass) {
		t.Fatal("SNMP profile secrets were not encrypted")
	}
	if !secure.IsWrappedJSON(channelCfg) || !secure.IsEncrypted(routerPass) || !secure.IsEncrypted(devicePass) || !secure.IsWrappedJSON(storage) {
		t.Fatal("legacy plaintext secrets were not wrapped/encrypted")
	}
	if err := db.ValidateSecrets(ctx, pool); err != nil {
		t.Fatalf("ValidateSecrets after encrypt: %v", err)
	}

	count, err := db.RotateSecrets(ctx, pool, oldKey, newKey)
	if err != nil {
		t.Fatalf("RotateSecrets: %v", err)
	}
	if count == 0 {
		t.Fatal("expected rotated secrets")
	}
	if err := db.ValidateSecrets(ctx, pool); err != nil {
		t.Fatalf("ValidateSecrets with new key: %v", err)
	}
	_ = pool.QueryRow(ctx, `SELECT community FROM snmp_profiles WHERE id=$1`, profileID).Scan(&community)
	plain, err := secure.Decrypt(community)
	if err != nil || plain != "plain-community" {
		t.Fatalf("decrypt rotated community: %q, %v", plain, err)
	}
	_ = pool.QueryRow(ctx, `SELECT config::text FROM notification_channels WHERE id=$1`, channelID).Scan(&channelCfg)
	if !strings.Contains(secure.UnwrapJSON(channelCfg), "example.invalid") {
		t.Fatalf("rotated channel config lost data: %s", channelCfg)
	}
	_ = pool.QueryRow(ctx, `SELECT password FROM device_credentials WHERE device_id=$1 AND kind='ssh'`, deviceID).Scan(&devicePass)
	if plain, err := secure.Decrypt(devicePass); err != nil || plain != "plain-device-password" {
		t.Fatalf("decrypt rotated device credential: %q, %v", plain, err)
	}
	secure.SetKey("definitely-wrong-key-for-validation")
	if err := db.ValidateSecrets(ctx, pool); err == nil {
		t.Fatal("ValidateSecrets must fail with the wrong key")
	}
	secure.SetKeys(oldKey, "")
}

func integrationJSON(t *testing.T, router http.Handler, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestHTTPHandlersWithPostgresAndRedisIntegration(t *testing.T) {
	pool := integrationDB(t)
	store := integrationRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	secure.SetKeys("integration-http-encryption-key-32-bytes", "")
	if err := db.Migrate(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "itest-admin-" + suffix
	password := "integration-password-123"
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	var userID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, display_name, role)
		VALUES ($1,$2,'Integration Admin','admin') RETURNING id
	`, username, string(hash)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, userID) })

	// Redis state store round-trip.
	store.SetDevice(ctx, "itest-"+suffix, map[string]any{"status": "up", "rtt_ms": "12.5"})
	if got := store.GetDevice(ctx, "itest-"+suffix); got["status"] != "up" {
		t.Fatalf("redis state round-trip failed: %+v", got)
	}
	_ = store.RDB.Del(ctx, "state:device:itest-"+suffix).Err()

	cfg := config.Config{
		Env: "test", JWTSecret: "integration-jwt-secret-at-least-32-bytes",
		PublicURL: "http://localhost", ReportDir: t.TempDir(),
	}
	srv := New(pool, store, ws.NewHub(), nil, cfg)
	router := srv.Router()

	if code, out := integrationJSON(t, router, http.MethodGet, "/api/v1/health", "", nil); code != http.StatusOK || out["status"] != "ok" {
		t.Fatalf("health = %d %v", code, out)
	}
	code, loginOut := integrationJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", map[string]any{"username": username, "password": password})
	if code != http.StatusOK {
		t.Fatalf("login = %d %v", code, loginOut)
	}
	token, _ := loginOut["token"].(string)
	if token == "" {
		t.Fatalf("login missing token: %v", loginOut)
	}
	if code, out := integrationJSON(t, router, http.MethodGet, "/api/v1/auth/me", token, nil); code != http.StatusOK {
		t.Fatalf("me = %d %v", code, out)
	}
	if code, out := integrationJSON(t, router, http.MethodGet, "/api/v1/dashboard/summary", token, nil); code != http.StatusOK {
		t.Fatalf("dashboard = %d %v", code, out)
	}

	fnName := "itest_fn_" + suffix
	code, fnOut := integrationJSON(t, router, http.MethodPost, "/api/v1/functions", token, map[string]any{
		"name": fnName, "description": "integration", "expression_code": "1 + 1", "unit": "",
	})
	if code != http.StatusCreated {
		t.Fatalf("create function = %d %v", code, fnOut)
	}
	fnID := fnOut["data"].(map[string]any)["id"].(string)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM functions WHERE id=$1`, fnID) })
	if code, out := integrationJSON(t, router, http.MethodPut, "/api/v1/functions/"+fnID, token, map[string]any{
		"name": fnName, "description": "updated", "expression_code": "2 + 2", "unit": "%",
	}); code != http.StatusOK {
		t.Fatalf("update function = %d %v", code, out)
	}
	if code, out := integrationJSON(t, router, http.MethodDelete, "/api/v1/functions/"+fnID, token, nil); code != http.StatusOK {
		t.Fatalf("delete function = %d %v", code, out)
	}

	channelName := "itest-channel-" + suffix
	code, chOut := integrationJSON(t, router, http.MethodPost, "/api/v1/notification-channels", token, map[string]any{
		"name": channelName, "channel_type": "webhook",
		"config":         map[string]any{"url": "https://example.invalid/hook"},
		"title_template": "[{{Status}}] {{Device.Name}}",
		"body_template":  "{{Event.Message}}",
		"is_enabled":     true,
	})
	if code != http.StatusCreated {
		t.Fatalf("create channel = %d %v", code, chOut)
	}
	channelID := chOut["data"].(map[string]any)["id"].(string)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM notification_channels WHERE id=$1`, channelID)
	})
	code, listOut := integrationJSON(t, router, http.MethodGet, "/api/v1/notification-channels", token, nil)
	if code != http.StatusOK || !strings.Contains(fmt.Sprint(listOut["data"]), channelName) {
		t.Fatalf("list channels = %d %v", code, listOut)
	}
	if code, out := integrationJSON(t, router, http.MethodDelete, "/api/v1/notification-channels/"+channelID, token, nil); code != http.StatusOK {
		t.Fatalf("delete channel = %d %v", code, out)
	}
}

func TestRestrictedListingsAndMissingSNMPProfileIntegration(t *testing.T) {
	pool := integrationDB(t)
	store := integrationRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	secure.SetKeys("integration-http-encryption-key-32-bytes", "")
	if err := db.Migrate(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	username := "itest-restricted-" + suffix
	password := "integration-password-123"
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	var userID, mapA, mapB, mapAName, mapBName, deviceID, outageID string
	var eventID, trapID int64
	t.Cleanup(func() {
		cleanup := context.Background()
		if eventID != 0 {
			_, _ = pool.Exec(cleanup, `DELETE FROM events WHERE id=$1`, eventID)
		}
		if trapID != 0 {
			_, _ = pool.Exec(cleanup, `DELETE FROM snmp_traps WHERE id=$1`, trapID)
		}
		if outageID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM outages WHERE id=$1`, outageID)
		}
		if deviceID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM devices WHERE id=$1`, deviceID)
		}
		if mapA != "" || mapB != "" {
			mapIDs := make([]string, 0, 2)
			if mapA != "" {
				mapIDs = append(mapIDs, mapA)
			}
			if mapB != "" {
				mapIDs = append(mapIDs, mapB)
			}
			_, _ = pool.Exec(cleanup, `DELETE FROM maps WHERE id = ANY($1::uuid[])`, mapIDs)
		}
		if userID != "" {
			_, _ = pool.Exec(cleanup, `DELETE FROM users WHERE id=$1`, userID)
		}
	})

	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, password_hash, display_name, role, restrict_maps)
		VALUES ($1,$2,'Integration Restricted','operator',TRUE) RETURNING id
	`, username, string(hash)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	mapAName = "itest-allowed-" + suffix
	mapBName = "itest-hidden-" + suffix
	if err := pool.QueryRow(ctx, `INSERT INTO maps (name, slug) VALUES ($1,$2) RETURNING id`,
		mapBName, "itest-hidden-"+suffix).Scan(&mapB); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO maps (name, slug) VALUES ($1,$2) RETURNING id`,
		mapAName, "itest-allowed-"+suffix).Scan(&mapA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO devices (name, primary_ip, device_type)
		VALUES ($1,'192.0.2.201','generic') RETURNING id
	`, "itest-restricted-device-"+suffix).Scan(&deviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO map_elements (map_id, element_type, device_id, created_at)
		VALUES ($1,'device',$2,NOW()-interval '2 hours'),
		       ($3,'device',$2,NOW()-interval '1 hour')
	`, mapB, deviceID, mapA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO map_permissions (user_id, map_id) VALUES ($1,$2)
	`, userID, mapA); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO outages (device_id, severity, started_at, error_message)
		VALUES ($1,'down',NOW()-interval '5 minutes','integration outage') RETURNING id
	`, deviceID).Scan(&outageID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO events (device_id, severity, event_type, message)
		VALUES ($1,'critical','service_state','integration event') RETURNING id
	`, deviceID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO snmp_traps (device_id, map_id, trap_oid, trap_name, severity, event_type, message, version)
		VALUES ($1,$2,'1.3.6.1.6.3.1.1.5.3','linkDown','critical','snmp_trap','integration trap','v2c') RETURNING id
	`, deviceID, mapB).Scan(&trapID); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Env: "test", JWTSecret: "integration-jwt-secret-at-least-32-bytes",
		PublicURL: "http://localhost", ReportDir: t.TempDir(),
	}
	srv := New(pool, store, ws.NewHub(), nil, cfg)
	router := srv.Router()
	token, err := auth.Issue(cfg.JWTSecret, userID, username, "operator", 0)
	if err != nil {
		t.Fatal(err)
	}

	hasItem := func(out map[string]any, predicate func(map[string]any) bool) bool {
		items, _ := out["data"].([]any)
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			if item != nil && predicate(item) {
				return true
			}
		}
		return false
	}
	for _, path := range []string{"/api/v1/outages", "/api/v1/outages/active"} {
		code, out := integrationJSON(t, router, http.MethodGet, path, token, nil)
		if code != http.StatusOK {
			t.Fatalf("%s = %d %v", path, code, out)
		}
		if !hasItem(out, func(item map[string]any) bool {
			return fmt.Sprint(item["id"]) == outageID && fmt.Sprint(item["map_id"]) == mapA
		}) {
			t.Fatalf("%s did not expose outage with allowed map: %v", path, out)
		}
		if strings.Contains(fmt.Sprint(out["data"]), mapBName) {
			t.Fatalf("%s leaked hidden map: %v", path, out)
		}
	}

	code, eventsOut := integrationJSON(t, router, http.MethodGet, "/api/v1/events", token, nil)
	if code != http.StatusOK {
		t.Fatalf("events = %d %v", code, eventsOut)
	}
	if !hasItem(eventsOut, func(item map[string]any) bool {
		return fmt.Sprint(item["id"]) == fmt.Sprint(eventID) && fmt.Sprint(item["map_name"]) == mapAName
	}) {
		t.Fatalf("events did not expose event with allowed map: %v", eventsOut)
	}
	if strings.Contains(fmt.Sprint(eventsOut["data"]), mapBName) {
		t.Fatalf("events leaked hidden map: %v", eventsOut)
	}

	code, trapsOut := integrationJSON(t, router, http.MethodGet, "/api/v1/traps", token, nil)
	if code != http.StatusOK {
		t.Fatalf("traps = %d %v", code, trapsOut)
	}
	if !hasItem(trapsOut, func(item map[string]any) bool {
		return fmt.Sprint(item["id"]) == fmt.Sprint(trapID) && fmt.Sprint(item["map_id"]) == mapA
	}) {
		t.Fatalf("traps did not expose trap with allowed map: %v", trapsOut)
	}
	if strings.Contains(fmt.Sprint(trapsOut["data"]), mapBName) {
		t.Fatalf("traps leaked hidden map: %v", trapsOut)
	}
	code, trapOut := integrationJSON(t, router, http.MethodGet, fmt.Sprintf("/api/v1/traps/%d", trapID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("trap detail = %d %v", code, trapOut)
	}
	trapData, _ := trapOut["data"].(map[string]any)
	if trapData == nil || fmt.Sprint(trapData["map_id"]) != mapA {
		t.Fatalf("trap detail leaked hidden map: %v", trapOut)
	}

	code, snmpOut := integrationJSON(t, router, http.MethodPost, "/api/v1/tools/snmp-walk", token,
		map[string]any{"device_id": deviceID})
	if code != http.StatusBadRequest {
		t.Fatalf("snmp-walk without profile = %d %v, want 400", code, snmpOut)
	}

	var probeID, serviceID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO probes (name, probe_type, description)
		VALUES ($1,'icmp','integration probe') RETURNING id
	`, "itest-probe-"+suffix).Scan(&probeID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM device_services WHERE probe_id=$1`, probeID)
		_, _ = pool.Exec(cleanup, `DELETE FROM probes WHERE id=$1`, probeID)
	})
	if err := pool.QueryRow(ctx, `
		INSERT INTO device_services (device_id, probe_id, custom_name)
		VALUES ($1,$2,'integration service') RETURNING id
	`, deviceID, probeID).Scan(&serviceID); err != nil {
		t.Fatal(err)
	}
	code, serviceOut := integrationJSON(t, router, http.MethodPatch,
		fmt.Sprintf("/api/v1/devices/%s/services/%s", deviceID, serviceID), token,
		map[string]any{
			"custom_name": "integration service updated", "interval_sec": 45, "timeout_ms": 1500,
			"down_retries": 2, "up_retries": 2, "is_critical": false,
			"affects_device_status": false, "is_enabled": false,
		})
	if code != http.StatusOK {
		t.Fatalf("update device service = %d %v", code, serviceOut)
	}
	var customName string
	var interval, timeout, downRetries, upRetries int
	var critical, affects, enabled bool
	if err := pool.QueryRow(ctx, `
		SELECT custom_name, interval_sec, timeout_ms, down_retries, up_retries,
		       is_critical, affects_device_status, is_enabled
		FROM device_services WHERE id=$1
	`, serviceID).Scan(&customName, &interval, &timeout, &downRetries, &upRetries,
		&critical, &affects, &enabled); err != nil {
		t.Fatal(err)
	}
	if customName != "integration service updated" || interval != 45 || timeout != 1500 ||
		downRetries != 2 || upRetries != 2 || critical || affects || enabled {
		t.Fatalf("service update not persisted: name=%q interval=%d timeout=%d down=%d up=%d critical=%v affects=%v enabled=%v",
			customName, interval, timeout, downRetries, upRetries, critical, affects, enabled)
	}
	code, serviceOut = integrationJSON(t, router, http.MethodGet,
		fmt.Sprintf("/api/v1/devices/%s/services", deviceID), token, nil)
	if code != http.StatusOK || !strings.Contains(fmt.Sprint(serviceOut["data"]), "integration service updated") {
		t.Fatalf("list device services after update = %d %v", code, serviceOut)
	}
	code, serviceOut = integrationJSON(t, router, http.MethodDelete,
		fmt.Sprintf("/api/v1/devices/%s/services/%s", deviceID, serviceID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("delete device service = %d %v", code, serviceOut)
	}
}

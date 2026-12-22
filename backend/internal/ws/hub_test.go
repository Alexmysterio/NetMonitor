package ws

import (
	"testing"
)

func testClient(access Access, all bool) *Client {
	return &Client{send: make(chan []byte, 4), subscriptions: map[string]bool{}, all: all, access: access}
}

func TestScopeFromPayload(t *testing.T) {
	scope := scopeFromPayload([]byte(`{"type":"DEVICE_STATE_PATCH","payload":{"device_id":"dev-1","map_id":"map-1","submap_id":"map-2"}}`), "")
	if scope.DeviceID != "dev-1" || scope.MapID != "map-1" || scope.SubmapID != "map-2" {
		t.Fatalf("unexpected scope: %+v", scope)
	}
	scope = scopeFromPayload([]byte(`{"type":"MAP_SUMMARY_PATCH","map_id":"map-9","payload":{}}`), "")
	if scope.MapID != "map-9" {
		t.Fatalf("envelope map_id not read: %+v", scope)
	}
}

func TestBroadcastRespectsMapAndDeviceAccess(t *testing.T) {
	hub := NewHub()
	all := testClient(Access{Username: "admin"}, true)
	mapA := testClient(Access{Username: "op", Maps: map[string]bool{"map-a": true}, RestrictMaps: true}, false)
	mapA.subscriptions["map-a"] = true
	mapB := testClient(Access{Username: "op2", Maps: map[string]bool{"map-b": true}, RestrictMaps: true}, false)
	mapB.subscriptions["map-a"] = true
	devAllowed := testClient(Access{Username: "dev", Devices: map[string]bool{"dev-1": true}, RestrictDevices: true}, false)
	devDenied := testClient(Access{Username: "dev2", Devices: map[string]bool{"dev-2": true}, RestrictDevices: true}, false)
	hub.clients[all] = struct{}{}
	hub.clients[mapA] = struct{}{}
	hub.clients[mapB] = struct{}{}
	hub.clients[devAllowed] = struct{}{}
	hub.clients[devDenied] = struct{}{}

	hub.Broadcast(map[string]any{"type": "DEVICE_STATE_PATCH", "payload": map[string]any{"device_id": "dev-1", "map_id": "map-a"}})
	if len(all.send) != 1 {
		t.Fatalf("unrestricted client should receive message, got %d", len(all.send))
	}
	if len(mapA.send) != 1 {
		t.Fatalf("allowed map subscriber should receive message, got %d", len(mapA.send))
	}
	if len(mapB.send) != 0 {
		t.Fatalf("restricted map client must not receive other map, got %d", len(mapB.send))
	}
	if len(devAllowed.send) != 1 || len(devDenied.send) != 0 {
		t.Fatalf("device restrictions failed: allowed=%d denied=%d", len(devAllowed.send), len(devDenied.send))
	}
	hub.Broadcast(map[string]any{"type": "NOC_ALERT_EVENT", "payload": map[string]any{"message": "global"}})
	if len(devAllowed.send) != 1 {
		t.Fatalf("restricted device client must not receive identity-less payloads, got %d", len(devAllowed.send))
	}
	if !hub.Online() {
		t.Fatal("hub should report online clients")
	}
}

func TestClientCanSee(t *testing.T) {
	c := testClient(Access{Maps: map[string]bool{"m1": true}, RestrictMaps: true}, false)
	if !c.canSee(broadcastScope{MapID: "m1"}) || c.canSee(broadcastScope{MapID: "m2"}) || c.canSee(broadcastScope{}) {
		t.Fatal("map scope access check failed")
	}
	c = testClient(Access{Devices: map[string]bool{"d1": true}, RestrictDevices: true}, false)
	if !c.canSee(broadcastScope{DeviceID: "d1"}) || c.canSee(broadcastScope{DeviceID: "d2"}) {
		t.Fatal("device scope access check failed")
	}
}

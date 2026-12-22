package receivers

import (
	"testing"

	"github.com/gosnmp/gosnmp"
)

func TestTrapCommunityAllowed(t *testing.T) {
	cases := []struct {
		name     string
		version  gosnmp.SnmpVersion
		packet   string
		expected string
		want     bool
	}{
		{"v2c match", gosnmp.Version2c, "private", "private", true},
		{"v2c mismatch", gosnmp.Version2c, "public", "private", false},
		{"v1 match", gosnmp.Version1, "public", "", true},
		{"v1 mismatch", gosnmp.Version1, "private", "", false},
		{"v3 skips community", gosnmp.Version3, "", "private", true},
	}
	for _, tc := range cases {
		if got := trapCommunityAllowed(tc.version, tc.packet, tc.expected); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTrapHelpers(t *testing.T) {
	if !matchOIDPattern("1.3.6.1.6.3.1.1.5.*", "1.3.6.1.6.3.1.1.5.3") {
		t.Fatal("wildcard OID pattern should match")
	}
	if matchOIDPattern("1.3.6.1.6.3.1.1.5.3", "1.3.6.1.6.3.1.1.5.4") {
		t.Fatal("different OIDs must not match")
	}
	if got := defaultTrapSeverity("linkDown"); got != "critical" {
		t.Fatalf("linkDown severity = %q", got)
	}
	if got := defaultTrapSeverity("linkUp"); got != "info" {
		t.Fatalf("linkUp severity = %q", got)
	}
	msg := renderTrapMessage("{{trap_name}} en {{device_name}} desde {{source_ip}}: {{varbind.ifName}}", "linkDown", "1.3.6.1.6.3.1.1.5.3", "192.0.2.10", "router-1", []varbind{{Name: "ifName", Value: "ether1"}})
	if msg != "linkDown en router-1 desde 192.0.2.10: ether1" {
		t.Fatalf("unexpected rendered message: %q", msg)
	}
	packet := &gosnmp.SnmpPacket{Version: gosnmp.Version2c, Variables: []gosnmp.SnmpPDU{
		{Name: ".1.3.6.1.6.3.1.1.4.1.0", Type: gosnmp.ObjectIdentifier, Value: "1.3.6.1.6.3.1.1.5.3"},
	}}
	if oid := extractTrapOID(packet); oid != "1.3.6.1.6.3.1.1.5.3" {
		t.Fatalf("extractTrapOID = %q", oid)
	}
}

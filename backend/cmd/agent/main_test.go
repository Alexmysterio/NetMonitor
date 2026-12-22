package main

import (
	"net"
	"strings"
	"testing"

	"github.com/netmonitor/netmonitor/internal/agents"
)

func TestChooseDiscoveryNamePreference(t *testing.T) {
	cases := []struct {
		pref, dns, snmp, wantName, wantSource string
	}{
		{"dns_snmp_ip", "dns-name", "snmp-name", "dns-name", "dns"},
		{"snmp_dns_ip", "dns-name", "snmp-name", "snmp-name", "snmp"},
		{"dns_snmp_ip", "", "snmp-name", "snmp-name", "snmp"},
		{"ip_dns_snmp", "dns-name", "snmp-name", "192.0.2.5", "ip"},
		{"unknown", "", "", "192.0.2.5", "ip"},
	}
	for _, tc := range cases {
		name, source := chooseDiscoveryName(tc.pref, "192.0.2.5", tc.dns, tc.snmp)
		if name != tc.wantName || source != tc.wantSource {
			t.Errorf("%s/%q/%q = (%q,%q), want (%q,%q)", tc.pref, tc.dns, tc.snmp, name, source, tc.wantName, tc.wantSource)
		}
	}
}

func TestProbeTCPSendAndExpectRegex(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 32)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("HELLO banner\n"))
	}()
	job := agents.Job{
		IP: "127.0.0.1", TimeoutMS: 1000, ProbeType: "tcp",
		Config: map[string]any{"port": float64(port), "send": "PING\n", "expect_regex": "^HELLO"},
	}
	res := probeTCP(job)
	if !res.OK {
		t.Fatalf("probeTCP failed: %+v", res)
	}

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln2.Close()
	port2 := ln2.Addr().(*net.TCPAddr).Port
	go func() {
		conn, err := ln2.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 32)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("NOPE\n"))
	}()
	job.IP = "127.0.0.1"
	job.TimeoutMS = 1000
	job.Config = map[string]any{"port": float64(port2), "send": "PING\n", "expect_regex": "^HELLO"}
	res = probeTCP(job)
	if res.OK || !strings.Contains(res.Message, "no coincide") {
		t.Fatalf("expected regex mismatch, got %+v", res)
	}
}

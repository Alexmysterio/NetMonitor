package api

import (
	"net"
	"testing"
)

func TestParseDiscoveryCIDRs(t *testing.T) {
	networks, total, err := parseDiscoveryCIDRs("10.0.0.0/24, 192.168.1.0/24")
	if err != nil {
		t.Fatal(err)
	}
	if len(networks) != 2 || total != 512 {
		t.Fatalf("networks=%d total=%d", len(networks), total)
	}
}

func TestParseDiscoveryCIDRsDeduplicates(t *testing.T) {
	networks, total, err := parseDiscoveryCIDRs("10.0.0.0/24\n10.0.0.0/24")
	if err != nil {
		t.Fatal(err)
	}
	if len(networks) != 1 || total != 256 {
		t.Fatalf("networks=%d total=%d", len(networks), total)
	}
}

func TestParseDiscoveryCIDRsAllowsSixteenBit(t *testing.T) {
	_, total, err := parseDiscoveryCIDRs("192.168.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	if total != maxDiscoveryHosts {
		t.Fatalf("total=%d", total)
	}
}

func TestParseDiscoveryCIDRsRejectsLargeRange(t *testing.T) {
	if _, _, err := parseDiscoveryCIDRs("10.0.0.0/8"); err == nil {
		t.Fatal("expected /8 to exceed the limit")
	}
}

func TestParseDiscoveryCIDRsRejectsIPv6(t *testing.T) {
	if _, _, err := parseDiscoveryCIDRs("fd00::/64"); err == nil {
		t.Fatal("expected IPv6 to be rejected")
	}
}

func TestEnumerateIPv4Supports31And32(t *testing.T) {
	_, network31, _ := net.ParseCIDR("192.0.2.0/31")
	got31 := enumerateIPv4(network31)
	if len(got31) != 2 || got31[0] != "192.0.2.0" || got31[1] != "192.0.2.1" {
		t.Fatalf("/31 enumeration = %v", got31)
	}
	_, network32, _ := net.ParseCIDR("192.0.2.7/32")
	got32 := enumerateIPv4(network32)
	if len(got32) != 1 || got32[0] != "192.0.2.7" {
		t.Fatalf("/32 enumeration = %v", got32)
	}
	_, network24, _ := net.ParseCIDR("192.0.2.0/24")
	if got := enumerateIPv4(network24); len(got) != 254 || got[0] != "192.0.2.1" || got[len(got)-1] != "192.0.2.254" {
		t.Fatalf("unexpected /24 enumeration: len=%d", len(got))
	}
}

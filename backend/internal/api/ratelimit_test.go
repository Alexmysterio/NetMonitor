package api

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestLoginGuardBlocksAfterMaxFailures(t *testing.T) {
	guard := newLoginGuard(3, time.Minute)
	key := "192.0.2.10"
	if ok, _ := guard.Allowed(key); !ok {
		t.Fatal("fresh key must be allowed")
	}
	for i := 0; i < 3; i++ {
		guard.Fail(key)
	}
	ok, retry := guard.Allowed(key)
	if ok {
		t.Fatal("key must be blocked after max failures")
	}
	if retry <= 0 {
		t.Fatalf("expected positive retry duration, got %v", retry)
	}
}

func TestLoginGuardSuccessResets(t *testing.T) {
	guard := newLoginGuard(2, time.Minute)
	key := "192.0.2.11"
	guard.Fail(key)
	guard.Success(key)
	guard.Fail(key)
	if ok, _ := guard.Allowed(key); !ok {
		t.Fatal("success must reset accumulated failures")
	}
}

func TestToolLimiterWindow(t *testing.T) {
	limiter := newToolLimiter()
	key := "operator:alice"
	if ok, _ := limiter.Allow(key, 2, 25*time.Millisecond); !ok {
		t.Fatal("first call must be allowed")
	}
	if ok, _ := limiter.Allow(key, 2, 25*time.Millisecond); !ok {
		t.Fatal("second call must be allowed")
	}
	if ok, retry := limiter.Allow(key, 2, 25*time.Millisecond); ok || retry <= 0 {
		t.Fatalf("third call must be limited, ok=%v retry=%v", ok, retry)
	}
	time.Sleep(35 * time.Millisecond)
	if ok, _ := limiter.Allow(key, 2, 25*time.Millisecond); !ok {
		t.Fatal("call must be allowed after window resets")
	}
}

func TestBlockedToolTargets(t *testing.T) {
	blocked := []string{
		"169.254.169.254",
		"169.254.170.2",
		"100.100.100.200",
		"fe80::1",
		"fd00:ec2::254",
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if !isBlockedToolIP(ip) {
			t.Fatalf("%s should be blocked", raw)
		}
		if _, err := resolveAllowedIPs(context.Background(), raw); !errors.Is(err, errBlockedTarget) {
			t.Fatalf("expected blocked target for %s, got %v", raw, err)
		}
	}
	allowed := []string{"192.168.1.10", "10.0.0.1", "8.8.8.8"}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		if isBlockedToolIP(ip) {
			t.Fatalf("%s should be allowed", raw)
		}
	}
}

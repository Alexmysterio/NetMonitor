package poller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDeliverWithRetryRecoversAfterFailure(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	p := &Poller{}
	c := alertChannel{id: "test", name: "Webhook", kind: "webhook"}
	attempts, err := p.deliverWithRetry(context.Background(), c,
		map[string]any{"url": srv.URL}, "title", "body", alertEnvelope{Transition: "down"})
	if err != nil {
		t.Fatalf("delivery did not recover: %v", err)
	}
	if attempts != 2 || calls.Load() != 2 {
		t.Fatalf("attempts=%d calls=%d, want 2", attempts, calls.Load())
	}
}

func TestDeliverWithRetrySkipsIncompleteConfig(t *testing.T) {
	p := &Poller{}
	c := alertChannel{id: "test", kind: "telegram"}
	attempts, err := p.deliverWithRetry(context.Background(), c, map[string]any{}, "title", "body", alertEnvelope{})
	if err == nil {
		t.Fatal("expected skipped error")
	}
	if attempts != 1 {
		t.Fatalf("skipped delivery should not retry, attempts=%d", attempts)
	}
}

func TestDeliverWithRetrySkipsIncompleteSMSConfig(t *testing.T) {
	p := &Poller{}
	c := alertChannel{id: "test", kind: "sms"}
	attempts, err := p.deliverWithRetry(context.Background(), c,
		map[string]any{"from": "+100"}, "title", "body", alertEnvelope{})
	if err == nil {
		t.Fatal("expected skipped error for incomplete SMS config")
	}
	if attempts != 1 {
		t.Fatalf("skipped delivery should not retry, attempts=%d", attempts)
	}
}

func TestNotificationContextPrefersPollerLifecycle(t *testing.T) {
	lifecycle := context.WithValue(context.Background(), "k", "v")
	p := &Poller{ctx: lifecycle}
	if got := p.notificationContext(); got != lifecycle {
		t.Fatal("notificationContext must use poller lifecycle context")
	}
	p.ctx = nil
	if got := p.notificationContext(); got == nil || got.Err() != nil {
		t.Fatal("notificationContext fallback must be a live background context")
	}
}

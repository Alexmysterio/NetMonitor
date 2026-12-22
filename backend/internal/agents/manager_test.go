package agents

import (
	"context"
	"strings"
	"testing"
)

func TestTokenHashAndRandomToken(t *testing.T) {
	if TokenHash("abc") != TokenHash("abc") || TokenHash("abc") == TokenHash("abd") {
		t.Fatal("TokenHash must be deterministic and collision-resistant for different inputs")
	}
	if len(TokenHash("abc")) != 64 {
		t.Fatalf("unexpected sha256 length: %d", len(TokenHash("abc")))
	}
	a, b := RandomToken(), RandomToken()
	if len(a) != 48 || a == b {
		t.Fatalf("unexpected random tokens: %q %q", a, b)
	}
}

func TestClientFailAllDrainsPending(t *testing.T) {
	ch1 := make(chan Result, 1)
	ch2 := make(chan Result, 1)
	c := &client{pending: map[string]chan Result{"a": ch1, "b": ch2}}
	c.failAll("agent disconnected")
	if len(c.pending) != 0 {
		t.Fatalf("pending should be cleared, got %d", len(c.pending))
	}
	for name, ch := range map[string]chan Result{"a": ch1, "b": ch2} {
		select {
		case res := <-ch:
			if res.OK || !strings.Contains(res.Message, "disconnected") {
				t.Fatalf("%s unexpected result: %+v", name, res)
			}
		default:
			t.Fatalf("%s pending channel was not notified", name)
		}
	}
}

func TestManagerOfflineAgent(t *testing.T) {
	m := &Manager{clients: map[string]*client{}}
	if m.Online("missing") {
		t.Fatal("missing agent cannot be online")
	}
	if _, err := m.Execute(context.Background(), "missing", Job{}); err == nil {
		t.Fatal("Execute must fail for an offline agent")
	}
}

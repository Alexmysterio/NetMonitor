package correlation

import "testing"

func TestSelectParentResolutionPrefersNearestRoot(t *testing.T) {
	res := selectParentResolution([]Resolution{
		{Root: Node{ID: "root-b", Name: "B"}, HasRoot: true, Depth: 2},
		{Root: Node{ID: "root-a", Name: "A"}, HasRoot: true, Depth: 1},
		{Root: Node{ID: "root-c", Name: "C"}, HasRoot: true, Depth: 2},
	})
	if !res.HasRoot || res.Root.ID != "root-a" || res.Root.Depth != 1 || res.Root.Via != "parents" {
		t.Fatalf("unexpected resolution: %+v", res)
	}
}

func TestSelectParentResolutionDeterministicTieBreak(t *testing.T) {
	res := selectParentResolution([]Resolution{
		{Root: Node{ID: "b", Name: "same"}, HasRoot: true, Depth: 2},
		{Root: Node{ID: "a", Name: "same"}, HasRoot: true, Depth: 2},
	})
	if res.Root.ID != "a" {
		t.Fatalf("expected deterministic id tie-break, got %+v", res.Root)
	}
}

func TestRankOrder(t *testing.T) {
	if rank("router") >= rank("switch") || rank("switch") >= rank("access_point") || rank("access_point") >= rank("generic") {
		t.Fatalf("unexpected rank order: router=%d switch=%d ap=%d generic=%d",
			rank("router"), rank("switch"), rank("access_point"), rank("generic"))
	}
}

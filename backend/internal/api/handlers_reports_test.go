package api

import (
	"path/filepath"
	"testing"
)

func TestResolveReportLocalPath(t *testing.T) {
	base := t.TempDir()
	inside, err := resolveReportLocalPath(base, filepath.Join(base, "s3", "reports"))
	if err != nil {
		t.Fatalf("inside path rejected: %v", err)
	}
	if inside != filepath.Join(base, "s3", "reports") {
		t.Fatalf("unexpected resolved path: %s", inside)
	}
	if _, err := resolveReportLocalPath(base, base); err != nil {
		t.Fatalf("report dir itself must be allowed: %v", err)
	}
	if _, err := resolveReportLocalPath(base, filepath.Join(base, "..", "outside")); err == nil {
		t.Fatal("expected path outside REPORT_DIR to be rejected")
	}
	if _, err := resolveReportLocalPath(base, filepath.Join(filepath.Dir(base), "..outside-"+filepath.Base(base))); err == nil {
		t.Fatal("expected sibling with .. prefix to be rejected")
	}
}

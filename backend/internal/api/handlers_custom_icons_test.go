package api

import "testing"

func TestValidateUploadedSVG(t *testing.T) {
	valid := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6" fill="#2563eb"/></svg>`)
	if err := validateUploadedSVG(valid); err != nil {
		t.Fatalf("valid SVG rejected: %v", err)
	}
	invalid := map[string][]byte{
		"empty":           {},
		"html":            []byte(`<html><body>nope</body></html>`),
		"script":          []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"event handler":   []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`),
		"foreign object":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><foreignObject></foreignObject></svg>`),
		"embedded entity": []byte(`<!DOCTYPE svg [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><svg></svg>`),
	}
	for name, data := range invalid {
		if err := validateUploadedSVG(data); err == nil {
			t.Errorf("%s SVG should be rejected", name)
		}
	}
}

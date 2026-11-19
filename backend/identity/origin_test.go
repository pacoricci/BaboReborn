package identity

import "testing"

func TestCanonicalOriginsMatchBrowserIdentity(t *testing.T) {
	for input, want := range map[string]string{"https://EXAMPLE.org:443/": "https://example.org", "https://Example.org:8443": "https://example.org:8443", "http://LOCALHOST:80": "http://localhost", "http://[0:0:0:0:0:0:0:1]:8080/": "http://[::1]:8080"} {
		got, err := CanonicalOrigin(input, true)
		if err != nil || got != want {
			t.Fatal(input, got, err)
		}
	}
	for _, input := range []string{"https://user@example.org", "https://example.org:0", "https://example.org:65536", "https://example.org/path", "https://example.org?a=1", "https://[fe80::1%25en0]", "http://192.168.1.1"} {
		if got, err := CanonicalOrigin(input, true); err == nil {
			t.Fatal("invalid origin accepted", got)
		}
	}
}

func TestCleartextListenerRequiresLoopbackDevelopment(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "127.10.0.5:8080", "[::1]:8080", "localhost:8080"} {
		if err := ValidateListener(addr, true, false); err != nil {
			t.Errorf("development listener %q: %v", addr, err)
		}
		if err := ValidateListener(addr, false, false); err == nil {
			t.Errorf("production accepted cleartext on %q", addr)
		}
	}
	for _, addr := range []string{":8080", "0.0.0.0:8080", "[::]:8080", "192.168.1.1:8080", "example.com:8080", "invalid"} {
		if err := ValidateListener(addr, true, false); err == nil {
			t.Errorf("development accepted cleartext on %q", addr)
		}
	}
	if err := ValidateListener(":8443", false, true); err != nil {
		t.Errorf("public TLS listener: %v", err)
	}
}

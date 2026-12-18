package updateproxy

import "testing"

func TestEndpoint(t *testing.T) {
	for _, s := range []string{"http://localhost:8080", "socks5://[::1]:1080"} {
		if _, err := ParseEndpoint(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"http://user:pass@localhost:80", "http://host", "http://:0", "socks5://localhost:65536", "ftp://host:80", "http://host:80/path"} {
		if _, err := ParseEndpoint(s); err == nil {
			t.Fatal(s)
		}
	}
}

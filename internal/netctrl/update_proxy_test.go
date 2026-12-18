package netctrl

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/nikpsov/keenloom/internal/config"
)

func TestSOCKSRemoteDNS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	store, err := config.NewSettingsStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Update(func(c *config.Settings) { c.UpdateConnection = "proxy:socks5://" + ln.Addr().String() })
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		client := http.Client{Transport: UpdateTransport{Settings: store}, Timeout: 4 * time.Second}
		resp, err := client.Get("http://updates.invalid/test")
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()
	ln.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	read := func(n int) []byte {
		t.Helper()
		b := make([]byte, n)
		if _, err := io.ReadFull(c, b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	read(int(read(2)[1]))
	c.Write([]byte{5, 0})
	header := read(5)
	if header[3] != 3 || string(read(int(header[4]))) != "updates.invalid" {
		t.Fatal("expected SOCKS domain destination")
	}
	read(2)
	c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80})
	if _, err := http.ReadRequest(bufio.NewReader(c)); err != nil {
		t.Fatal(err)
	}
	io.WriteString(c, "HTTP/1.1 204 No Content\r\n\r\n")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestUpdateHTTPProxyAndMissingProvider(t *testing.T) {
	store, err := config.NewSettingsStore(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: UpdateTransport{Settings: store}, Timeout: 3 * time.Second}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "updates.invalid" {
			t.Errorf("unexpected target %v", r.URL)
		}
		w.WriteHeader(204)
	}))
	defer proxy.Close()
	set := func(s string) {
		t.Helper()
		if _, err := store.Update(func(c *config.Settings) { c.UpdateConnection = s }); err != nil {
			t.Fatal(err)
		}
	}
	set("proxy:" + proxy.URL)
	resp, err := client.Get("http://updates.invalid/test")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatal(resp.StatusCode)
	}
	set("provider:missing:id")
	if resp, err := client.Get(proxy.URL); err == nil {
		resp.Body.Close()
		t.Fatal("unexpected direct request")
	}
}

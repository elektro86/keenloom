package engines

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPasswordsMerge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "passwords.json")
	put := func(s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	get := func() []byte {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for _, bad := range []string{"", "null", "{}", "{", "{}{}", `{"passwords":{"x":null},"devices":{}}`, `{"passwords":{},"devices":[]}`} {
		put(bad)
		if SyncPasswordsDB(p, nil, PasswordsDBOptions{}) == nil || string(get()) != bad {
			t.Fatal("corrupt database replaced")
		}
	}
	const old = `{"groups":[1],"devices":{"d":{"priv_key":"keep"}},"passwords":{"p":{"max_devices":10,"device_ids":["d"],"up_bytes":9007199254740993,"expires_at":123}}}`
	put(old)
	users := []ServerUser{{Password: "p", Enabled: true}}
	syncDB := func() {
		t.Helper()
		if err := SyncPasswordsDB(p, users, PasswordsDBOptions{MaxDevices: 10, IncludeVKHash: true}); err != nil {
			t.Fatal(err)
		}
	}
	syncDB()
	if string(get()) != old {
		t.Fatal("unchanged DB rewritten")
	}
	users[0].Name = "new"
	users[0].Enabled = false
	syncDB()
	for _, s := range []string{"9007199254740993", "groups", "keep", "device_ids", "expires_at", "new", `"is_deactivated": true`} {
		if !bytes.Contains(get(), []byte(s)) {
			t.Fatal(s)
		}
	}
	users = nil
	syncDB()
	if !bytes.Contains(get(), []byte(`"passwords": {}`)) {
		t.Fatal("deleted user retained")
	}
}

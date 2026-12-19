package api

import "testing"

type countPayload int

func (p *countPayload) MarshalJSON() ([]byte, error) { (*p)++; return []byte("1"), nil }

func TestSSEEncodeOnlyWithListeners(t *testing.T) {
	h := NewSSEHub()
	var p countPayload
	h.Publish("log.line", &p)
	if p != 0 {
		t.Fatal("encoded without clients")
	}
	for range 2 {
		h.clients[make(chan sseMessage, 1)] = struct{}{}
	}
	h.Publish("log.line", &p)
	for ch := range h.clients {
		select {
		case msg := <-ch:
			if string(msg.Data) != "1" {
				t.Fatal(msg)
			}
		default:
			t.Fatal("missing message")
		}
	}
	h.Close()
	h.Publish("log.line", &p)
	if p != 1 {
		t.Fatal(p)
	}
}
func BenchmarkSSEIdle(b *testing.B) {
	h := NewSSEHub()
	payload := map[string]string{"instanceId": "demo", "line": "status"}
	for b.Loop() {
		h.Publish("log.line", payload)
	}
}

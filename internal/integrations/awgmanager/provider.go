package awgmanager

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/nikpsov/keenloom/internal/updateproxy"
)

type Provider struct{ Path string }

func (Provider) ID() string   { return "awgm" }
func (Provider) Name() string { return "AWG Manager · Подписки" }

type subscription struct {
	ID, Label  string
	ListenPort uint16
	Enabled    bool
}

func (p Provider) read() ([]subscription, error) {
	path := p.Path
	if path == "" {
		path = "/opt/etc/awg-manager/subscriptions.json"
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var subs []subscription
	// Never deserialize subscription URLs, headers or server configurations.
	dec := json.NewDecoder(io.LimitReader(f, 16<<20))
	if err := dec.Decode(&subs); err != nil {
		return nil, err
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF {
		return nil, errors.New("некорректный список подписок")
	}
	return subs, nil
}
func (p Provider) List() ([]updateproxy.Option, error) {
	subs, err := p.read()
	if err != nil {
		return nil, err
	}
	var out []updateproxy.Option
	for _, s := range subs {
		if s.ID == "" || s.Label == "" {
			continue
		}
		out = append(out, updateproxy.Option{ID: s.ID, Label: s.Label, Available: s.Enabled && s.ListenPort != 0})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out, nil
}
func (p Provider) Resolve(id string) (string, error) {
	subs, err := p.read()
	if err == nil && id != "" {
		for _, s := range subs {
			if s.ID == id && s.Enabled && s.ListenPort != 0 {
				return fmt.Sprintf("socks5://127.0.0.1:%d", s.ListenPort), nil
			}
		}
	}
	return "", errors.New("подписка AWG Manager недоступна")
}

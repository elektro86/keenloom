package updateproxy

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type Option struct {
	ID, Label string
	Available bool
}

type Provider interface {
	ID() string
	Name() string
	List() ([]Option, error)
	Resolve(id string) (string, error)
}

// Registry is fixed at startup. Saved references survive removal of a provider.
type Registry []Provider

func ParseEndpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	invalid := errors.New("укажите адрес прокси без логина и пароля, например socks5://127.0.0.1:1080 или http://localhost:8080")
	if err != nil || (u.Scheme != "socks5" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return nil, invalid
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return nil, invalid
	}
	return u, nil
}

func (r Registry) Resolve(ref string) (*url.URL, error) {
	provider, id, _ := strings.Cut(ref, ":")
	for _, p := range r {
		if p.ID() == provider {
			raw, err := p.Resolve(id)
			if err != nil {
				return nil, err
			}
			return ParseEndpoint(raw)
		}
	}
	return nil, errors.New("источник прокси недоступен")
}

package hub

import (
	"encoding/json"
	"errors"
	"os"
	"sync"

	"github.com/nikpsov/keenloom/internal/config"
)

// Store хранит персистентный конфиг компонента «Хаб» с атомарной записью на flash.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func NewStore(path string) (*Store, error) {
	s := &Store{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &s.cfg); err != nil {
				return nil, err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *Store) Save(cfg Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := config.WriteFileAtomic(s.path, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	s.cfg = cloneConfig(cfg)
	return nil
}

func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = Config{}
	_ = os.Remove(s.path)
	return nil
}

func cloneConfig(in Config) Config {
	raw, err := json.Marshal(in)
	if err != nil {
		return in
	}
	var out Config
	_ = json.Unmarshal(raw, &out)
	return out
}

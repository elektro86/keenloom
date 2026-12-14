package hub

import (
	"encoding/json"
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
	if _, err := config.ReadJSONFile(path, &s.cfg); err != nil {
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
	if err := config.WriteJSONAtomic(s.path, cfg, 0o600); err != nil {
		return err
	}
	s.cfg = cloneConfig(cfg)
	return nil
}

// Update атомарно выполняет read-modify-write над Config под эксклюзивной блокировкой Store.
// Запись на flash выполняется только если fn вернула dirty == true и err == nil.
func (s *Store) Update(fn func(cfg *Config) (dirty bool, err error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	draft := cloneConfig(s.cfg)
	dirty, err := fn(&draft)
	if err != nil {
		return err
	}
	if !dirty {
		return nil
	}
	if err := config.WriteJSONAtomic(s.path, draft, 0o600); err != nil {
		return err
	}
	s.cfg = draft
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

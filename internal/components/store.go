package components

import (
	"fmt"
	"sync"

	"github.com/nikpsov/keenloom/internal/config"
)

// Store хранит персистентное состояние установленных компонентов (components.json).
type Store struct {
	mu      sync.RWMutex
	path    string
	records map[string]ComponentRecord
}

// NewStore открывает или инициализирует хранилище компонентов по пути path.
func NewStore(path string) (*Store, error) {
	s := &Store{
		path:    path,
		records: make(map[string]ComponentRecord),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	var parsed map[string]ComponentRecord
	ok, err := config.ReadJSONFile(s.path, &parsed)
	if err != nil {
		return fmt.Errorf("load components.json: %w", err)
	}
	if ok && parsed != nil {
		s.records = parsed
	}
	return nil
}

func (s *Store) saveLocked() error {
	return config.WriteJSONAtomic(s.path, s.records, 0o600)
}

func (s *Store) Get(id string) ComponentRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.records[id]
}

func (s *Store) Set(id string, rec ComponentRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, existed := s.records[id]
	if !rec.Installed {
		delete(s.records, id)
	} else {
		s.records[id] = rec
	}
	if err := s.saveLocked(); err != nil {
		if existed {
			s.records[id] = prev
		} else {
			delete(s.records, id)
		}
		return err
	}
	return nil
}

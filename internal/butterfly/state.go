package butterfly

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Relay struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

type State struct {
	Relays []Relay `json:"relays"`
}

func LoadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &State{Relays: []Relay{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	if s.Relays == nil {
		s.Relays = []Relay{}
	}
	return &s, nil
}

func SaveState(path string, s *State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(temp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, path)
}

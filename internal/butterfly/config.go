package butterfly

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/bluesky-social/indigo/atproto/syntax"
)

type Config struct {
	DID      string         `json:"did"`
	Handle   string         `json:"handle"`
	Hostname string         `json:"hostname"`
	DIDDoc   map[string]any `json:"didDoc"`
}

func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if _, err := syntax.ParseDID(c.DID); err != nil {
		return nil, fmt.Errorf("invalid did in config: %w", err)
	}
	if _, err := syntax.ParseHandle(c.Handle); err != nil {
		return nil, fmt.Errorf("invalid handle in config: %w", err)
	}
	if c.Hostname == "" {
		return nil, fmt.Errorf("hostname is empty in config")
	}
	if c.DIDDoc == nil {
		return nil, fmt.Errorf("didDoc is missing in config")
	}
	return &c, nil
}

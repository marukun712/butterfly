package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/marukun712/butterfly/internal/butterfly"
)

func (s *Server) requestCrawlLoop() {
	for {
		for _, relay := range s.enabledRelays() {
			if err := s.requestCrawl(relay.URL); err != nil {
				log.Printf("requestCrawl %s: %v", relay.URL, err)
				continue
			}
			log.Printf("requestCrawl %s: ok", relay.URL)
		}
		time.Sleep(s.CrawlInterval)
	}
}

func (s *Server) enabledRelays() []butterfly.Relay {
	s.mu.Lock()
	defer s.mu.Unlock()
	enabled := []butterfly.Relay{}
	for _, relay := range s.state.Relays {
		if relay.Enabled {
			enabled = append(enabled, relay)
		}
	}
	return enabled
}

func (s *Server) requestCrawl(relayURL string) error {
	body, err := json.Marshal(map[string]string{"hostname": s.Config.Hostname})
	if err != nil {
		return err
	}
	endpoint := strings.TrimSuffix(relayURL, "/") + "/xrpc/com.atproto.sync.requestCrawl"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s: %s", resp.Status, detail)
	}
	return nil
}

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/gin-gonic/gin"
	"github.com/marukun712/butterfly/internal/butterfly"
)

func writeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

func (s *Server) saveState() error {
	return butterfly.SaveState(s.StatePath, s.state)
}

func (s *Server) handleListCollections(c *gin.Context) {
	collections, err := s.Workdir.ListCollections()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"collections": collections})
}

func recordPath(c *gin.Context) (string, string, bool) {
	collection := c.Param("collection")
	rkey := c.Param("rkey")
	if !butterfly.IsValidNSID(collection) {
		writeError(c, http.StatusBadRequest, "invalid collection nsid")
		return "", "", false
	}
	if rkey != "" && !butterfly.IsValidRecordKey(rkey) {
		writeError(c, http.StatusBadRequest, "invalid record key")
		return "", "", false
	}
	return collection, rkey, true
}

func (s *Server) handleAdminListRecords(c *gin.Context) {
	collection, _, ok := recordPath(c)
	if !ok {
		return
	}
	rkeys, err := s.Workdir.ListRecordKeys(collection)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"rkeys": rkeys})
}

func (s *Server) handleAdminGetRecord(c *gin.Context) {
	collection, rkey, ok := recordPath(c)
	if !ok {
		return
	}
	raw, err := os.ReadFile(s.Workdir.RecordFile(collection, rkey))
	if errors.Is(err, os.ErrNotExist) {
		writeError(c, http.StatusNotFound, "no such record")
		return
	}
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.Data(http.StatusOK, "application/json", raw)
}

func (s *Server) handlePutRecord(c *gin.Context) {
	collection, rkey, ok := recordPath(c)
	if !ok {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, atdata.MAX_JSON_RECORD_SIZE))
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := atdata.UnmarshalJSON(raw); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	pretty := new(bytes.Buffer)
	if err := json.Indent(pretty, raw, "", "  "); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.MkdirAll(s.Workdir.CollectionDir(collection), 0o755); err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(s.Workdir.RecordFile(collection, rkey), pretty.Bytes(), 0o644); err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"collection": collection, "rkey": rkey})
}

func (s *Server) handleDeleteRecord(c *gin.Context) {
	collection, rkey, ok := recordPath(c)
	if !ok {
		return
	}
	err := os.Remove(s.Workdir.RecordFile(collection, rkey))
	if errors.Is(err, os.ErrNotExist) {
		writeError(c, http.StatusNotFound, "no such record")
		return
	}
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": collection + "/" + rkey})
}

func (s *Server) handleAdminListBlobs(c *gin.Context) {
	cids, err := s.Workdir.ListBlobCIDs()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	names := []string{}
	for _, blobCID := range cids {
		names = append(names, blobCID.String())
	}
	c.JSON(http.StatusOK, gin.H{"cids": names})
}

func (s *Server) handleUploadBlob(c *gin.Context) {
	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if len(data) == 0 {
		writeError(c, http.StatusBadRequest, "empty blob")
		return
	}
	blobCID, err := butterfly.RawCID(data)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.MkdirAll(s.Workdir.BlobsDir(), 0o755); err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.WriteFile(s.Workdir.BlobFile(blobCID), data, 0o644); err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	mimeType := c.GetHeader("Content-Type")
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	c.JSON(http.StatusOK, gin.H{
		"blob": gin.H{
			"$type":    "blob",
			"ref":      gin.H{"$link": blobCID.String()},
			"mimeType": mimeType,
			"size":     len(data),
		},
	})
}

func (s *Server) handleListRelays(c *gin.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"relays": s.state.Relays})
}

func (s *Server) handleSaveRelay(c *gin.Context) {
	var body butterfly.Relay
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	parsed, err := url.Parse(body.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		writeError(c, http.StatusBadRequest, "relay url must be an https url")
		return
	}

	s.mu.Lock()
	replaced := false
	for i := range s.state.Relays {
		if s.state.Relays[i].URL == body.URL {
			s.state.Relays[i].Enabled = body.Enabled
			replaced = true
			break
		}
	}
	if !replaced {
		s.state.Relays = append(s.state.Relays, body)
	}
	saveErr := s.saveState()
	s.mu.Unlock()
	if saveErr != nil {
		writeError(c, http.StatusInternalServerError, saveErr.Error())
		return
	}
	c.JSON(http.StatusOK, body)
}

func (s *Server) handleDeleteRelay(c *gin.Context) {
	target := c.Query("url")
	s.mu.Lock()
	kept := []butterfly.Relay{}
	for _, relay := range s.state.Relays {
		if relay.URL != target {
			kept = append(kept, relay)
		}
	}
	s.state.Relays = kept
	err := s.saveState()
	s.mu.Unlock()
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": target})
}

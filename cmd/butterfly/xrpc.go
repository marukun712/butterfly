package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/gin-gonic/gin"
	"github.com/ipfs/go-cid"
	"github.com/marukun712/butterfly/internal/butterfly"
)

const defaultListLimit = 50

func xrpcError(c *gin.Context, status int, name, message string) {
	c.JSON(status, gin.H{"error": name, "message": message})
}

func (s *Server) checkRepo(c *gin.Context, params ...string) bool {
	for _, param := range params {
		value := c.Query(param)
		if value == "" {
			continue
		}
		if value == s.Config.DID || value == s.Config.Handle {
			return true
		}
		xrpcError(c, http.StatusBadRequest, "RepoNotFound", "unknown repository: "+value)
		return false
	}
	xrpcError(c, http.StatusBadRequest, "InvalidRequest", "missing repository parameter")
	return false
}

func (s *Server) view(c *gin.Context) *repoView {
	view, err := loadRepoView(c.Request.Context(), s.Workdir)
	if errors.Is(err, butterfly.ErrNotFound) {
		xrpcError(c, http.StatusBadRequest, "RepoNotFound", "no commit has been published yet")
		return nil
	}
	if err != nil {
		xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
		return nil
	}
	return view
}

func (s *Server) handleDescribeServer(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"did":                  s.Config.DID,
		"availableUserDomains": []string{},
	})
}

func (s *Server) handleDescribeRepo(c *gin.Context) {
	if !s.checkRepo(c, "repo") {
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"handle":          s.Config.Handle,
		"did":             s.Config.DID,
		"didDoc":          s.Config.DIDDoc,
		"collections":     view.Collections(),
		"handleIsCorrect": true,
	})
}

func (s *Server) handleGetRecord(c *gin.Context) {
	if !s.checkRepo(c, "repo") {
		return
	}
	collection := c.Query("collection")
	rkey := c.Query("rkey")
	if !butterfly.IsValidNSID(collection) || !butterfly.IsValidRecordKey(rkey) {
		xrpcError(c, http.StatusBadRequest, "InvalidRequest", "invalid collection or rkey")
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	recordCID, found := view.Records[collection+"/"+rkey]
	if !found {
		xrpcError(c, http.StatusBadRequest, "RecordNotFound", "no such record")
		return
	}
	value, err := s.recordValue(c, recordCID)
	if err != nil {
		xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"uri":   "at://" + s.Config.DID + "/" + collection + "/" + rkey,
		"cid":   recordCID.String(),
		"value": value,
	})
}

func (s *Server) handleListRecords(c *gin.Context) {
	if !s.checkRepo(c, "repo") {
		return
	}
	collection := c.Query("collection")
	if !butterfly.IsValidNSID(collection) {
		xrpcError(c, http.StatusBadRequest, "InvalidRequest", "invalid collection")
		return
	}
	limit := readLimit(c, defaultListLimit)
	view := s.view(c)
	if view == nil {
		return
	}
	records := []gin.H{}
	for _, path := range view.Paths {
		nsid, rkey, found := splitPath(path)
		if !found || nsid != collection {
			continue
		}
		if len(records) >= limit {
			break
		}
		recordCID := view.Records[path]
		value, err := s.recordValue(c, recordCID)
		if err != nil {
			xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
			return
		}
		records = append(records, gin.H{
			"uri":   "at://" + s.Config.DID + "/" + nsid + "/" + rkey,
			"cid":   recordCID.String(),
			"value": value,
		})
	}
	c.JSON(http.StatusOK, gin.H{"records": records})
}

func (s *Server) recordValue(c *gin.Context, recordCID cid.Cid) (map[string]any, error) {
	block, err := s.Workdir.Get(c.Request.Context(), recordCID)
	if err != nil {
		return nil, err
	}
	return atdata.UnmarshalCBOR(block.RawData())
}

func (s *Server) handleGetRepo(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	cids := []cid.Cid{view.CommitCID}
	for blockCID := range view.BlockCIDs {
		if blockCID != view.CommitCID {
			cids = append(cids, blockCID)
		}
	}
	s.writeCAR(c, view.CommitCID, cids)
}

func (s *Server) handleGetBlocks(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	cids := []cid.Cid{}
	for _, raw := range c.QueryArray("cids") {
		blockCID, err := cid.Parse(raw)
		if err != nil {
			xrpcError(c, http.StatusBadRequest, "InvalidRequest", "invalid cid: "+raw)
			return
		}
		if !view.BlockCIDs[blockCID] {
			xrpcError(c, http.StatusBadRequest, "BlockNotFound", "no such block: "+raw)
			return
		}
		cids = append(cids, blockCID)
	}
	s.writeCAR(c, view.CommitCID, cids)
}

func (s *Server) handleSyncGetRecord(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	collection := c.Query("collection")
	rkey := c.Query("rkey")
	if !butterfly.IsValidNSID(collection) || !butterfly.IsValidRecordKey(rkey) {
		xrpcError(c, http.StatusBadRequest, "InvalidRequest", "invalid collection or rkey")
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	cids := append([]cid.Cid{view.CommitCID}, view.MSTBlocks()...)
	if recordCID, found := view.Records[collection+"/"+rkey]; found {
		cids = append(cids, recordCID)
	}
	s.writeCAR(c, view.CommitCID, cids)
}

func (s *Server) writeCAR(c *gin.Context, root cid.Cid, cids []cid.Cid) {
	blockList := make([]butterfly.Block, 0, len(cids))
	for _, blockCID := range cids {
		block, err := s.Workdir.Get(c.Request.Context(), blockCID)
		if err != nil {
			xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
			return
		}
		blockList = append(blockList, butterfly.Block{CID: blockCID, Data: block.RawData()})
	}
	carData, err := butterfly.CARBytes([]cid.Cid{root}, blockList)
	if err != nil {
		xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
		return
	}
	c.Data(http.StatusOK, "application/vnd.ipld.car", carData)
}

func (s *Server) handleGetLatestCommit(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"cid": view.CommitCID.String(),
		"rev": view.Commit.Rev,
	})
}

func (s *Server) handleGetRepoStatus(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	view := s.view(c)
	if view == nil {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"did":    s.Config.DID,
		"active": true,
		"rev":    view.Commit.Rev,
	})
}

func (s *Server) handleListRepos(c *gin.Context) {
	view := s.view(c)
	if view == nil {
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"repos": []gin.H{{
			"did":    s.Config.DID,
			"head":   view.CommitCID.String(),
			"rev":    view.Commit.Rev,
			"active": true,
		}},
	})
}

func (s *Server) handleGetBlob(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	blobCID, err := cid.Parse(c.Query("cid"))
	if err != nil {
		xrpcError(c, http.StatusBadRequest, "InvalidRequest", "invalid cid")
		return
	}
	data, err := s.Workdir.ReadBlob(blobCID)
	if errors.Is(err, butterfly.ErrNotFound) {
		xrpcError(c, http.StatusBadRequest, "BlobNotFound", "no such blob")
		return
	}
	if err != nil {
		xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
		return
	}
	c.Data(http.StatusOK, http.DetectContentType(data), data)
}

func (s *Server) handleListBlobs(c *gin.Context) {
	if !s.checkRepo(c, "did") {
		return
	}
	limit := readLimit(c, defaultListLimit)
	cursor := c.Query("cursor")
	all, err := s.Workdir.ListBlobCIDs()
	if err != nil {
		xrpcError(c, http.StatusInternalServerError, "InternalServerError", err.Error())
		return
	}
	cids := []string{}
	for _, blobCID := range all {
		name := blobCID.String()
		if cursor != "" && name <= cursor {
			continue
		}
		if len(cids) >= limit {
			break
		}
		cids = append(cids, name)
	}
	body := gin.H{"cids": cids}
	if len(cids) == limit {
		body["cursor"] = cids[len(cids)-1]
	}
	c.JSON(http.StatusOK, body)
}

func readLimit(c *gin.Context, fallback int) int {
	raw := c.Query("limit")
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

package main

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/repo"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/events"
	"github.com/bluesky-social/indigo/lex/util"
	"github.com/gin-gonic/gin"
	"github.com/ipfs/go-cid"
	"github.com/marukun712/butterfly/internal/butterfly"
)

type pendingBuild struct {
	Snapshot *butterfly.Snapshot
	Prev     *butterfly.PrevState
	Commit   *repo.Commit
	Unsigned []byte
}

func (s *Server) handleBuildPrepare(c *gin.Context) {
	ctx := c.Request.Context()
	snapshot, err := butterfly.BuildSnapshot(ctx, s.Workdir)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	prev, err := butterfly.ReadPrevState(ctx, s.Workdir)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	commit, unsigned, err := butterfly.UnsignedCommit(s.Config.DID, snapshot, butterfly.NextRev(prev))
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}

	id := randomString(16)
	s.mu.Lock()
	s.pending[id] = &pendingBuild{Snapshot: snapshot, Prev: prev, Commit: commit, Unsigned: unsigned}
	s.mu.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"buildId":  id,
		"unsigned": base64.StdEncoding.EncodeToString(unsigned),
		"rev":      commit.Rev,
		"records":  len(snapshot.Records),
	})
}

func (s *Server) handleBuildSign(c *gin.Context) {
	var body struct {
		BuildID   string `json:"buildId"`
		Signature string `json:"signature"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	sig, err := base64.StdEncoding.DecodeString(body.Signature)
	if err != nil {
		writeError(c, http.StatusBadRequest, "signature is not base64")
		return
	}

	s.mu.Lock()
	build, found := s.pending[body.BuildID]
	delete(s.pending, body.BuildID)
	s.mu.Unlock()
	if !found {
		writeError(c, http.StatusBadRequest, "unknown build id")
		return
	}

	result, err := butterfly.Publish(c.Request.Context(), s.Workdir, build.Snapshot, build.Prev, build.Commit, sig)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	seq, err := s.broadcastCommit(result)
	if err != nil {
		writeError(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"commit": result.CommitCID.String(),
		"rev":    result.Commit.Rev,
		"ops":    len(result.Ops),
		"seq":    seq,
	})
}

func (s *Server) broadcastCommit(result *butterfly.BuildResult) (int64, error) {
	carData, err := butterfly.CARBytes([]cid.Cid{result.CommitCID}, result.NewBlocks)
	if err != nil {
		return 0, err
	}
	ops := []*comatproto.SyncSubscribeRepos_RepoOp{}
	for _, op := range result.Ops {
		ops = append(ops, &comatproto.SyncSubscribeRepos_RepoOp{
			Action: op.Action,
			Path:   op.Path,
			Cid:    lexLink(op.CID),
			Prev:   lexLink(op.Prev),
		})
	}

	seq := s.Firehose.NextSeq()
	frame, err := serializeFrame(&events.XRPCStreamEvent{
		RepoCommit: &comatproto.SyncSubscribeRepos_Commit{
			Seq:      seq,
			Time:     syntax.DatetimeNow().String(),
			Repo:     s.Config.DID,
			Commit:   util.LexLink(result.CommitCID),
			Rev:      result.Commit.Rev,
			Since:    result.Since,
			Blocks:   util.LexBytes(carData),
			Ops:      ops,
			Blobs:    []util.LexLink{},
			PrevData: lexLink(result.PrevData),
		},
	})
	if err != nil {
		return 0, err
	}
	s.Firehose.Broadcast(seq, frame)
	return seq, nil
}

func lexLink(c *cid.Cid) *util.LexLink {
	if c == nil {
		return nil
	}
	link := util.LexLink(*c)
	return &link
}

func randomString(size int) string {
	raw := make([]byte, size)
	if _, err := rand.Read(raw); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

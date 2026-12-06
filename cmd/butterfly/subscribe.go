package main

import (
	"context"
	"log"
	"net/http"
	"strconv"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/events"
	"github.com/bluesky-social/indigo/lex/util"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/ipfs/go-cid"
	"github.com/marukun712/butterfly/internal/butterfly"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(_ *http.Request) bool { return true },
}

func (s *Server) handleSubscribeRepos(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	sub := s.Firehose.subscribe()
	defer s.Firehose.unsubscribe(sub)

	sent := int64(0)
	if raw := c.Query("cursor"); raw != "" {
		cursor, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			sendErrorFrame(conn, "InvalidRequest", "cursor is not a number")
			return
		}
		if cursor > s.Firehose.CurrentSeq() {
			sendErrorFrame(conn, "FutureCursor", "cursor is ahead of the stream")
			return
		}
		frames, inRange := s.Firehose.Since(cursor)
		if inRange {
			for _, frame := range frames {
				if err := sendFrame(conn, frame.Data); err != nil {
					return
				}
				sent = frame.Seq
			}
		} else {
			frame, err := s.syncFrame(c.Request.Context())
			if err != nil {
				log.Printf("subscribeRepos: cannot build sync frame: %v", err)
			} else if err := sendFrame(conn, frame); err != nil {
				return
			}
		}
	}

	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				conn.Close()
				return
			}
		}
	}()

	for frame := range sub {
		if frame.Seq <= sent {
			continue
		}
		if err := sendFrame(conn, frame.Data); err != nil {
			return
		}
		sent = frame.Seq
	}
}

func sendFrame(conn *websocket.Conn, data []byte) error {
	return conn.WriteMessage(websocket.BinaryMessage, data)
}

func sendErrorFrame(conn *websocket.Conn, name, message string) {
	data, err := serializeFrame(&events.XRPCStreamEvent{
		Error: &events.ErrorFrame{Error: name, Message: message},
	})
	if err != nil {
		log.Printf("subscribeRepos: cannot build error frame: %v", err)
		return
	}
	sendFrame(conn, data)
}

func (s *Server) syncFrame(ctx context.Context) ([]byte, error) {
	view, err := loadRepoView(ctx, s.Workdir)
	if err != nil {
		return nil, err
	}
	block, err := s.Workdir.Get(ctx, view.CommitCID)
	if err != nil {
		return nil, err
	}
	carData, err := butterfly.CARBytes(
		[]cid.Cid{view.CommitCID},
		[]butterfly.Block{{CID: view.CommitCID, Data: block.RawData()}},
	)
	if err != nil {
		return nil, err
	}
	return serializeFrame(&events.XRPCStreamEvent{
		RepoSync: &comatproto.SyncSubscribeRepos_Sync{
			Seq:    s.Firehose.CurrentSeq(),
			Did:    s.Config.DID,
			Rev:    view.Commit.Rev,
			Blocks: util.LexBytes(carData),
			Time:   syntax.DatetimeNow().String(),
		},
	})
}

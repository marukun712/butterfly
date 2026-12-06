package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/marukun712/butterfly/internal/butterfly"
)

type Server struct {
	Config        *butterfly.Config
	Workdir       butterfly.Workdir
	StatePath     string
	CrawlInterval time.Duration
	Firehose      *Firehose

	mu      sync.Mutex
	state   *butterfly.State
	pending map[string]*pendingBuild
}

func main() {
	configPath := flag.String("config", "config.json", "path to the identity config file")
	statePath := flag.String("state", "state.json", "path to the relay state file")
	workdir := flag.String("workdir", "workdir", "path to the work directory")
	webDir := flag.String("web", "web/dist/client", "path to the built admin screen")
	addr := flag.String("addr", ":8080", "listen address of the public interface")
	adminAddr := flag.String("admin-addr", ":8081", "listen address of the admin screen, to be placed behind Zero Trust")
	crawlInterval := flag.Duration("crawl-interval", 15*time.Minute, "interval between requestCrawl rounds")
	flag.Parse()

	config, err := butterfly.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("cannot load config: %v", err)
	}
	state, err := butterfly.LoadState(*statePath)
	if err != nil {
		log.Fatalf("cannot load state: %v", err)
	}

	server := &Server{
		Config:        config,
		Workdir:       butterfly.Workdir{Root: *workdir},
		StatePath:     *statePath,
		CrawlInterval: *crawlInterval,
		Firehose:      NewFirehose(),
		state:         state,
		pending:       map[string]*pendingBuild{},
	}
	if err := os.MkdirAll(server.Workdir.BlobsDir(), 0o755); err != nil {
		log.Fatal(err)
	}

	go server.requestCrawlLoop()

	gin.SetMode(gin.ReleaseMode)
	go func() {
		log.Printf("admin screen listening on %s", *adminAddr)
		if err := server.adminRoutes(*webDir).Run(*adminAddr); err != nil {
			log.Fatal(err)
		}
	}()

	log.Printf("pds listening on %s as %s", *addr, config.DID)
	if err := server.publicRoutes().Run(*addr); err != nil {
		log.Fatal(err)
	}
}

func (s *Server) publicRoutes() *gin.Engine {
	router := gin.Default()

	xrpc := router.Group("/xrpc")
	xrpc.GET("/com.atproto.server.describeServer", s.handleDescribeServer)
	xrpc.GET("/com.atproto.repo.describeRepo", s.handleDescribeRepo)
	xrpc.GET("/com.atproto.repo.getRecord", s.handleGetRecord)
	xrpc.GET("/com.atproto.repo.listRecords", s.handleListRecords)
	xrpc.GET("/com.atproto.sync.getRepo", s.handleGetRepo)
	xrpc.GET("/com.atproto.sync.getLatestCommit", s.handleGetLatestCommit)
	xrpc.GET("/com.atproto.sync.getRepoStatus", s.handleGetRepoStatus)
	xrpc.GET("/com.atproto.sync.listRepos", s.handleListRepos)
	xrpc.GET("/com.atproto.sync.getRecord", s.handleSyncGetRecord)
	xrpc.GET("/com.atproto.sync.getBlocks", s.handleGetBlocks)
	xrpc.GET("/com.atproto.sync.getBlob", s.handleGetBlob)
	xrpc.GET("/com.atproto.sync.listBlobs", s.handleListBlobs)
	xrpc.GET("/com.atproto.sync.subscribeRepos", s.handleSubscribeRepos)
	return router
}

func (s *Server) adminRoutes(webDir string) *gin.Engine {
	router := gin.Default()

	api := router.Group("/api")
	api.GET("/collections", s.handleListCollections)
	api.GET("/records/:collection", s.handleAdminListRecords)
	api.GET("/records/:collection/:rkey", s.handleAdminGetRecord)
	api.PUT("/records/:collection/:rkey", s.handlePutRecord)
	api.DELETE("/records/:collection/:rkey", s.handleDeleteRecord)
	api.GET("/blobs", s.handleAdminListBlobs)
	api.POST("/blobs", s.handleUploadBlob)
	api.GET("/relays", s.handleListRelays)
	api.POST("/relays", s.handleSaveRelay)
	api.DELETE("/relays", s.handleDeleteRelay)
	api.POST("/build/prepare", s.handleBuildPrepare)
	api.POST("/build/sign", s.handleBuildSign)

	router.NoRoute(gin.WrapH(http.FileServer(http.Dir(webDir))))
	return router
}

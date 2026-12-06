package main

import (
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/bluesky-social/indigo/atproto/repo"
	"github.com/bluesky-social/indigo/atproto/repo/mst"
	"github.com/ipfs/go-cid"
	"github.com/marukun712/butterfly/internal/butterfly"
)

type repoView struct {
	Commit    *repo.Commit
	CommitCID cid.Cid
	Records   map[string]cid.Cid
	Paths     []string
	BlockCIDs map[cid.Cid]bool
}

func loadRepoView(ctx context.Context, w butterfly.Workdir) (*repoView, error) {
	commitCID, err := w.ReadRoot()
	if err != nil {
		return nil, err
	}
	block, err := w.Get(ctx, commitCID)
	if err != nil {
		return nil, err
	}
	var commit repo.Commit
	if err := commit.UnmarshalCBOR(bytes.NewReader(block.RawData())); err != nil {
		return nil, err
	}
	tree, err := mst.LoadTreeFromStore(ctx, w, commit.Data)
	if err != nil {
		return nil, err
	}
	records := map[string]cid.Cid{}
	if err := tree.WriteToMap(records); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(records))
	for path := range records {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	blockCIDs, err := w.ListBlockCIDs()
	if err != nil {
		return nil, err
	}
	return &repoView{
		Commit:    &commit,
		CommitCID: commitCID,
		Records:   records,
		Paths:     paths,
		BlockCIDs: blockCIDs,
	}, nil
}

func (v *repoView) Collections() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, path := range v.Paths {
		nsid, _, found := splitPath(path)
		if !found || seen[nsid] {
			continue
		}
		seen[nsid] = true
		out = append(out, nsid)
	}
	return out
}

func (v *repoView) MSTBlocks() []cid.Cid {
	records := map[cid.Cid]bool{}
	for _, c := range v.Records {
		records[c] = true
	}
	out := []cid.Cid{}
	for c := range v.BlockCIDs {
		if c == v.CommitCID || records[c] {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func splitPath(path string) (nsid string, rkey string, found bool) {
	return strings.Cut(path, "/")
}

package butterfly

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/repo"
	"github.com/bluesky-social/indigo/atproto/repo/mst"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/ipfs/go-cid"
	"github.com/ipfs/go-datastore"
	blockstore "github.com/ipfs/go-ipfs-blockstore"
)

type Snapshot struct {
	Records map[string]cid.Cid
	Blocks  map[cid.Cid][]byte
	Root    cid.Cid
}

type PrevState struct {
	Commit    *repo.Commit
	CommitCID cid.Cid
	Records   map[string]cid.Cid
	BlockCIDs map[cid.Cid]bool
}

type RecordOp struct {
	Action string
	Path   string
	CID    *cid.Cid
	Prev   *cid.Cid
}

type BuildResult struct {
	Commit    *repo.Commit
	CommitCID cid.Cid
	Since     *string
	PrevData  *cid.Cid
	Ops       []RecordOp
	NewBlocks []Block
}

func BuildSnapshot(ctx context.Context, w Workdir) (*Snapshot, error) {
	records := map[string]cid.Cid{}
	blockMap := map[cid.Cid][]byte{}

	collections, err := w.ListCollections()
	if err != nil {
		return nil, err
	}
	for _, nsid := range collections {
		rkeys, err := w.ListRecordKeys(nsid)
		if err != nil {
			return nil, err
		}
		for _, rkey := range rkeys {
			raw, err := os.ReadFile(w.RecordFile(nsid, rkey))
			if err != nil {
				return nil, err
			}
			obj, err := atdata.UnmarshalJSON(raw)
			if err != nil {
				return nil, fmt.Errorf("record %s/%s: %w", nsid, rkey, err)
			}
			data, err := atdata.MarshalCBOR(obj)
			if err != nil {
				return nil, fmt.Errorf("record %s/%s: %w", nsid, rkey, err)
			}
			c, err := DagCborCID(data)
			if err != nil {
				return nil, err
			}
			records[nsid+"/"+rkey] = c
			blockMap[c] = data
		}
	}

	tree, err := mst.LoadTreeFromMap(records)
	if err != nil {
		return nil, err
	}
	nodeStore := blockstore.NewBlockstore(datastore.NewMapDatastore())
	root, err := tree.WriteDiffBlocks(ctx, nodeStore)
	if err != nil {
		return nil, err
	}
	keys, err := nodeStore.AllKeysChan(ctx)
	if err != nil {
		return nil, err
	}
	for key := range keys {
		nodeCID := cid.NewCidV1(cid.DagCBOR, key.Hash())
		block, err := nodeStore.Get(ctx, nodeCID)
		if err != nil {
			return nil, err
		}
		blockMap[nodeCID] = block.RawData()
	}

	return &Snapshot{Records: records, Blocks: blockMap, Root: *root}, nil
}

func ReadPrevState(ctx context.Context, w Workdir) (*PrevState, error) {
	commitCID, err := w.ReadRoot()
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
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
	blockCIDs, err := w.ListBlockCIDs()
	if err != nil {
		return nil, err
	}
	return &PrevState{
		Commit:    &commit,
		CommitCID: commitCID,
		Records:   records,
		BlockCIDs: blockCIDs,
	}, nil
}

func NextRev(prev *PrevState) string {
	if prev == nil {
		return syntax.NewTIDNow(0).String()
	}
	clock := syntax.ClockFromTID(syntax.TID(prev.Commit.Rev))
	return clock.Next().String()
}

func UnsignedCommit(did string, snap *Snapshot, rev string) (*repo.Commit, []byte, error) {
	commit := repo.Commit{
		DID:     did,
		Version: repo.ATPROTO_REPO_VERSION,
		Prev:    nil,
		Data:    snap.Root,
		Rev:     rev,
	}
	unsigned, err := commit.UnsignedBytes()
	if err != nil {
		return nil, nil, err
	}
	return &commit, unsigned, nil
}

func Publish(ctx context.Context, w Workdir, snap *Snapshot, prev *PrevState, commit *repo.Commit, sig []byte) (*BuildResult, error) {
	commit.Sig = sig

	buf := new(bytes.Buffer)
	if err := commit.MarshalCBOR(buf); err != nil {
		return nil, err
	}
	commitData := buf.Bytes()
	commitCID, err := DagCborCID(commitData)
	if err != nil {
		return nil, err
	}

	blockMap := map[cid.Cid][]byte{commitCID: commitData}
	for c, data := range snap.Blocks {
		blockMap[c] = data
	}

	result := &BuildResult{
		Commit:    commit,
		CommitCID: commitCID,
		Ops:       diffOps(prevRecords(prev), snap.Records),
		NewBlocks: newBlocks(blockMap, prev),
	}
	if prev != nil {
		since := prev.Commit.Rev
		prevData := prev.Commit.Data
		result.Since = &since
		result.PrevData = &prevData
	}

	if err := w.ReplaceOut(blockMap, commitCID); err != nil {
		return nil, err
	}
	return result, nil
}

func prevRecords(prev *PrevState) map[string]cid.Cid {
	if prev == nil {
		return map[string]cid.Cid{}
	}
	return prev.Records
}

func diffOps(before, after map[string]cid.Cid) []RecordOp {
	ops := []RecordOp{}
	for path, newCID := range after {
		value := newCID
		oldCID, existed := before[path]
		if !existed {
			ops = append(ops, RecordOp{Action: "create", Path: path, CID: &value})
			continue
		}
		if oldCID != newCID {
			old := oldCID
			ops = append(ops, RecordOp{Action: "update", Path: path, CID: &value, Prev: &old})
		}
	}
	for path, oldCID := range before {
		if _, stillThere := after[path]; stillThere {
			continue
		}
		old := oldCID
		ops = append(ops, RecordOp{Action: "delete", Path: path, Prev: &old})
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].Path < ops[j].Path })
	return ops
}

func newBlocks(blockMap map[cid.Cid][]byte, prev *PrevState) []Block {
	known := map[cid.Cid]bool{}
	if prev != nil {
		known = prev.BlockCIDs
	}
	out := []Block{}
	for c, data := range blockMap {
		if known[c] {
			continue
		}
		out = append(out, Block{CID: c, Data: data})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CID.String() < out[j].CID.String() })
	return out
}

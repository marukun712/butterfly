package butterfly

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	blocks "github.com/ipfs/go-block-format"
	"github.com/ipfs/go-cid"
)

var ErrNotFound = errors.New("not found")

type Workdir struct {
	Root string
}

func (w Workdir) RepoDir() string  { return filepath.Join(w.Root, "repo") }
func (w Workdir) BlobsDir() string { return filepath.Join(w.Root, "repo", "blobs") }
func (w Workdir) OutDir() string   { return filepath.Join(w.Root, "out") }
func (w Workdir) RootFile() string { return filepath.Join(w.Root, "out", "root") }

func (w Workdir) CollectionDir(nsid string) string {
	return filepath.Join(w.Root, "repo", nsid)
}

func (w Workdir) RecordFile(nsid, rkey string) string {
	return filepath.Join(w.Root, "repo", nsid, rkey+".json")
}

func (w Workdir) BlockFile(c cid.Cid) string {
	return filepath.Join(w.Root, "out", c.String())
}

func (w Workdir) BlobFile(c cid.Cid) string {
	return filepath.Join(w.Root, "repo", "blobs", c.String())
}

func (w Workdir) Get(ctx context.Context, c cid.Cid) (blocks.Block, error) {
	b, err := os.ReadFile(w.BlockFile(c))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: block %s", ErrNotFound, c)
	}
	if err != nil {
		return nil, err
	}
	return blocks.NewBlockWithCid(b, c)
}

func (w Workdir) ReadBlob(c cid.Cid) ([]byte, error) {
	b, err := os.ReadFile(w.BlobFile(c))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: blob %s", ErrNotFound, c)
	}
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (w Workdir) ReadRoot() (cid.Cid, error) {
	b, err := os.ReadFile(w.RootFile())
	if errors.Is(err, os.ErrNotExist) {
		return cid.Undef, fmt.Errorf("%w: out/root", ErrNotFound)
	}
	if err != nil {
		return cid.Undef, err
	}
	return cid.Parse(strings.TrimSpace(string(b)))
}

func (w Workdir) ListBlockCIDs() (map[cid.Cid]bool, error) {
	entries, err := os.ReadDir(w.OutDir())
	if errors.Is(err, os.ErrNotExist) {
		return map[cid.Cid]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[cid.Cid]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "root" {
			continue
		}
		c, err := cid.Parse(entry.Name())
		if err != nil {
			continue
		}
		out[c] = true
	}
	return out, nil
}

func (w Workdir) ReplaceOut(blockMap map[cid.Cid][]byte, root cid.Cid) error {
	if err := os.RemoveAll(w.OutDir()); err != nil {
		return err
	}
	if err := os.MkdirAll(w.OutDir(), 0o755); err != nil {
		return err
	}
	for c, data := range blockMap {
		if err := os.WriteFile(w.BlockFile(c), data, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(w.RootFile(), []byte(root.String()+"\n"), 0o644)
}

func (w Workdir) ListCollections() ([]string, error) {
	entries, err := os.ReadDir(w.RepoDir())
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "blobs" {
			continue
		}
		if !IsValidNSID(entry.Name()) {
			continue
		}
		out = append(out, entry.Name())
	}
	sort.Strings(out)
	return out, nil
}

func (w Workdir) ListRecordKeys(nsid string) ([]string, error) {
	entries, err := os.ReadDir(w.CollectionDir(nsid))
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		rkey := strings.TrimSuffix(entry.Name(), ".json")
		if !IsValidRecordKey(rkey) {
			continue
		}
		out = append(out, rkey)
	}
	sort.Strings(out)
	return out, nil
}

func (w Workdir) ListBlobCIDs() ([]cid.Cid, error) {
	entries, err := os.ReadDir(w.BlobsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []cid.Cid{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	out := []cid.Cid{}
	for _, name := range names {
		c, err := cid.Parse(name)
		if err != nil {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

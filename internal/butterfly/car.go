package butterfly

import (
	"bytes"
	"io"

	"github.com/ipfs/go-cid"
	car "github.com/ipld/go-car"
	carutil "github.com/ipld/go-car/util"
)

type Block struct {
	CID  cid.Cid
	Data []byte
}

func WriteCAR(w io.Writer, roots []cid.Cid, blockList []Block) error {
	if err := car.WriteHeader(&car.CarHeader{Roots: roots, Version: 1}, w); err != nil {
		return err
	}
	for _, block := range blockList {
		if err := carutil.LdWrite(w, block.CID.Bytes(), block.Data); err != nil {
			return err
		}
	}
	return nil
}

func CARBytes(roots []cid.Cid, blockList []Block) ([]byte, error) {
	buf := new(bytes.Buffer)
	if err := WriteCAR(buf, roots, blockList); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

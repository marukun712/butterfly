package butterfly

import (
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
)

func IsValidNSID(s string) bool {
	_, err := syntax.ParseNSID(s)
	return err == nil
}

func IsValidRecordKey(s string) bool {
	_, err := syntax.ParseRecordKey(s)
	return err == nil
}

func DagCborCID(data []byte) (cid.Cid, error) {
	return cid.V1Builder{Codec: cid.DagCBOR, MhType: multihash.SHA2_256}.Sum(data)
}

func RawCID(data []byte) (cid.Cid, error) {
	return cid.V1Builder{Codec: cid.Raw, MhType: multihash.SHA2_256}.Sum(data)
}

package main

import (
	"bytes"
	"sync"
	"time"

	"github.com/bluesky-social/indigo/events"
)

func serializeFrame(evt *events.XRPCStreamEvent) ([]byte, error) {
	buf := new(bytes.Buffer)
	if err := evt.Serialize(buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const retainedFrames = 100

type storedFrame struct {
	Seq  int64
	Data []byte
}

type Firehose struct {
	mu      sync.Mutex
	frames  []storedFrame
	lastSeq int64
	subs    map[chan storedFrame]bool
}

func NewFirehose() *Firehose {
	return &Firehose{subs: map[chan storedFrame]bool{}}
}

func (f *Firehose) NextSeq() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	seq := time.Now().UnixMilli()
	if f.lastSeq+1 > seq {
		seq = f.lastSeq + 1
	}
	f.lastSeq = seq
	return seq
}

func (f *Firehose) CurrentSeq() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now().UnixMilli()
	if f.lastSeq > now {
		return f.lastSeq
	}
	return now
}

func (f *Firehose) Broadcast(seq int64, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	frame := storedFrame{Seq: seq, Data: data}
	f.frames = append(f.frames, frame)
	if len(f.frames) > retainedFrames {
		f.frames = f.frames[len(f.frames)-retainedFrames:]
	}
	for sub := range f.subs {
		select {
		case sub <- frame:
		default:
		}
	}
}

func (f *Firehose) Since(cursor int64) (frames []storedFrame, inRange bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.frames) == 0 || cursor < f.frames[0].Seq-1 {
		return nil, false
	}
	for _, frame := range f.frames {
		if frame.Seq > cursor {
			frames = append(frames, frame)
		}
	}
	return frames, true
}

func (f *Firehose) subscribe() chan storedFrame {
	sub := make(chan storedFrame, retainedFrames)
	f.mu.Lock()
	f.subs[sub] = true
	f.mu.Unlock()
	return sub
}

func (f *Firehose) unsubscribe(sub chan storedFrame) {
	f.mu.Lock()
	delete(f.subs, sub)
	f.mu.Unlock()
}

package wire

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"baboreborn/backend/core"
	"baboreborn/backend/gameconfig"
)

// The matching reader is frontend/src/network/batch.ts. Each WebSocket message
// contains one counted batch. An explicitly empty batch advances the event cut
// across a private gap without mistaking a truncated payload for that gap.
type batchWriter struct {
	data []byte
	err  error
}

func (w *batchWriter) integer(n int) {
	w.data = binary.AppendUvarint(w.data, uint64(n))
}

func (w *batchWriter) text(s string) {
	w.integer(len(s))
	w.data = append(w.data, s...)
}

func (w *batchWriter) number(x float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		w.err = fmt.Errorf("non-finite event number")
	}
	w.data = binary.LittleEndian.AppendUint64(w.data, math.Float64bits(x))
}

// Shots and pellets frequently share an origin or height. Omit only identical
// components, keeping every transmitted coordinate at its original precision.
func (w *batchWriter) vector(v, base core.Vec3) {
	mask := len(w.data)
	w.data = append(w.data, 0)
	for i, component := range [3][2]float64{{v.X, base.X}, {v.Y, base.Y}, {v.Z, base.Z}} {
		if math.Float64bits(component[0]) != math.Float64bits(component[1]) {
			w.data[mask] |= 1 << i
			w.number(component[0])
		}
	}
}

func (w *batchWriter) header(atMS int64, id, tick, round int, kind string, ownerID, life int, position core.Vec3) {
	w.data = binary.AppendUvarint(w.data, uint64(atMS))
	w.integer(id)
	w.integer(tick)
	w.integer(round)
	w.text(kind)
	w.integer(ownerID)
	w.integer(life)
	w.vector(position, core.Vec3{})
}

// EncodeEvent detaches one required record before recipient filtering.
func EncodeEvent(e Event) ([]byte, error) {
	w := batchWriter{data: make([]byte, 0, 64)}
	w.header(e.OccurredAtMS, e.ID, e.Tick, e.Round, e.Kind, e.OwnerID, e.Life, e.Position)
	w.integer(e.SourceID)
	w.integer(e.Action)
	w.text(e.Signal)
	w.text(e.Phase)
	w.text(e.Weapon)
	w.number(e.Amount)
	var activity []byte
	if e.Activity != nil {
		var err error
		activity, err = json.Marshal(e.Activity)
		if err != nil {
			return nil, err
		}
	}
	w.integer(len(activity))
	return append(w.data, activity...), w.err
}

func (w *batchWriter) shot(s *Shot, origin core.Vec3) {
	flags := 0
	if s.Surface {
		flags |= 1
	}
	if s.Killed {
		flags |= 2
	}
	w.integer(flags)
	w.text(s.Kind)
	w.vector(s.From, origin)
	w.vector(s.To, s.From)
	w.integer(len(s.Pellets))
	for _, pellet := range s.Pellets {
		if pellet == nil || len(pellet.Pellets) != 0 {
			w.err = fmt.Errorf("invalid shot pellets")
			return
		}
		w.shot(pellet, s.From)
	}
}

// EncodeCues detaches a single shared list of visual records per capture.
func EncodeCues(cues []Cue) ([]byte, error) {
	w := batchWriter{data: make([]byte, 0, 64*len(cues))}
	for _, c := range cues {
		w.header(c.OccurredAtMS, c.ID, c.Tick, c.Round, c.Kind, c.OwnerID, c.Life, c.Position)
		flags := 0
		if c.Radius != 0 {
			flags |= 1
		}
		if c.Shot != nil {
			flags |= 2
		}
		w.integer(flags)
		if c.Radius != 0 {
			w.number(c.Radius)
		}
		if c.Shot != nil {
			w.shot(c.Shot, c.Position)
		}
	}
	return w.data, w.err
}

// BatchBody prefixes the recipient's selected records. Through is carried
// exactly once, in the delivery header.
func BatchBody(tick, after, count, recordBytes int) []byte {
	w := batchWriter{data: make([]byte, 0, 18+recordBytes)}
	w.integer(tick)
	w.integer(after)
	w.integer(count)
	return w.data
}

func EncodeBatchDelivery(connection string, sequence, generation, through int, sentAtMS int64, cues bool, body []byte) []byte {
	w := batchWriter{data: make([]byte, 0, 32+len(connection)+len(body))}
	w.integer(0) // Field number zero cannot start a Protobuf snapshot.
	w.integer(gameconfig.ProtocolVersion)
	if cues {
		w.integer(1)
	} else {
		w.integer(0)
	}
	w.text(connection)
	w.integer(sequence)
	w.integer(generation)
	w.integer(through)
	w.data = binary.AppendUvarint(w.data, uint64(sentAtMS))
	return append(w.data, body...)
}

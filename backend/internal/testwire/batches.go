package testwire

import (
	"encoding/json"
	"errors"
	"math"

	"google.golang.org/protobuf/encoding/protowire"

	"baboreborn/backend/core"
	"baboreborn/backend/gameconfig"
	"baboreborn/backend/server/wire"
)

// Decode the positional format independently of the server's writer. The first
// read error stops the batch, including incomplete trailing records.
type batchReader struct {
	data []byte
	err  error
}

func (r *batchReader) advance(n int) {
	if n < 0 {
		r.err = protowire.ParseError(n)
		return
	}
	r.data = r.data[n:]
}

func (r *batchReader) integer() int {
	v, n := protowire.ConsumeVarint(r.data)
	r.advance(n)
	return int(v)
}

func (r *batchReader) text() string {
	v, n := protowire.ConsumeString(r.data)
	r.advance(n)
	return v
}

func (r *batchReader) number() float64 {
	v, n := protowire.ConsumeFixed64(r.data)
	r.advance(n)
	return math.Float64frombits(v)
}

func (r *batchReader) mask(bits int) int {
	v := r.integer()
	if v&^bits != 0 {
		r.err = errors.New("invalid batch flags")
	}
	return v
}

func (r *batchReader) vector(base core.Vec3) core.Vec3 {
	mask := r.mask(7)
	if mask&1 != 0 {
		base.X = r.number()
	}
	if mask&2 != 0 {
		base.Y = r.number()
	}
	if mask&4 != 0 {
		base.Z = r.number()
	}
	return base
}

func (r *batchReader) shot(base core.Vec3, pellet bool) *wire.Shot {
	flags := r.mask(3)
	s := &wire.Shot{Surface: flags&1 != 0, Killed: flags&2 != 0, Kind: r.text(), From: r.vector(base)}
	s.To = r.vector(s.From)
	count := r.integer()
	if count < 0 || count > gameconfig.ShotgunPellets || pellet && count != 0 {
		r.err = errors.New("invalid pellet count")
		return nil
	}
	for range count {
		s.Pellets = append(s.Pellets, r.shot(s.From, true))
	}
	return s
}

func expandBatch(data []byte) ([]byte, error) {
	r := batchReader{data: data}
	version, kind := r.integer(), r.mask(1)
	connection, sequence, generation := r.text(), r.integer(), r.integer()
	through, sent := r.integer(), r.integer()
	b := wire.EventBatch{Type: "events", Version: version, Tick: r.integer(), After: r.integer(), Through: through, Events: []wire.Event{}, Cues: []wire.Cue{}}
	count := r.integer()
	for len(r.data) > 0 && r.err == nil && count > 0 {
		count--
		at, id, tick, round := int64(r.integer()), r.integer(), r.integer(), r.integer()
		name, owner, life, position := r.text(), r.integer(), r.integer(), r.vector(core.Vec3{})
		if kind == 0 {
			e := wire.Event{OccurredAtMS: at, ID: id, Tick: tick, Round: round, Kind: name, OwnerID: owner, Life: life, Position: position,
				SourceID: r.integer(), Action: r.integer(), Signal: r.text(), Phase: r.text(), Weapon: r.text(), Amount: r.number()}
			if activity := r.text(); activity != "" {
				if err := json.Unmarshal([]byte(activity), &e.Activity); err != nil {
					return nil, err
				}
			}
			b.Events = append(b.Events, e)
		} else {
			c := wire.Cue{OccurredAtMS: at, ID: id, Tick: tick, Round: round, Kind: name, OwnerID: owner, Life: life, Position: position}
			mask := r.mask(3)
			if mask&1 != 0 {
				c.Radius = r.number()
			}
			if mask&2 != 0 {
				c.Shot = r.shot(position, false)
			}
			b.Cues = append(b.Cues, c)
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	if count != 0 || len(r.data) != 0 {
		return nil, errors.New("inconsistent batch length")
	}
	return json.Marshal(map[string]any{
		"type": "delivery", "version": version, "kind": []string{"events", "cues"}[kind],
		"connection": connection, "sequence": sequence, "generation": generation,
		"eventThrough": through, "sentAtMs": sent, "body": b,
	})
}

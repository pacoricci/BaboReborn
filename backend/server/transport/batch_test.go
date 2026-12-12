package transport

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"baboreborn/backend/core"
	"baboreborn/backend/gameconfig"
	"baboreborn/backend/internal/testwire"
	"baboreborn/backend/server/replication"
	"baboreborn/backend/server/wire"
)

// Compare the compact delivery with the original typed records in both readers.
func TestBatchProtocolContract(t *testing.T) {
	position := core.Vec3{X: math.Pi, Y: math.Copysign(0, -1), Z: .25}
	const owner = 1<<53 - 1
	events := []wire.Event{
		{Kind: "damage", SourceID: 2, Amount: math.SmallestNonzeroFloat64, Weapon: "smg"},
		{Kind: "death", Weapon: "grenade"},
		{Kind: "hit", Action: 1 << 34},
		{Kind: "phase", Phase: "intermission"},
		{Kind: "signal", Signal: "reload"},
		{Kind: "activity", Activity: &wire.Activity{ID: 7, Tick: 10, Round: 1, Kind: "connected", Actor: wire.Participant{ID: owner, Nickname: "▣ Bot 01", Team: "none"}}},
	}
	for i := range events {
		e := &events[i]
		e.ID, e.Tick, e.Round, e.OccurredAtMS = i+2, 10, 1, 120
		e.OwnerID, e.Life, e.Position = owner, 255, position
	}
	s := &wire.Shot{From: position, To: core.Vec3{X: 3, Z: .25}, Kind: "sniper", Surface: true}
	first := *s
	s.Pellets = []*wire.Shot{&first, {From: core.Vec3{}, To: position, Killed: true}}
	cues := []wire.Cue{
		{Kind: "shot", Shot: s},
		{Kind: "shot", Shot: &wire.Shot{From: position, To: position, Kind: "minibot"}},
		{Kind: "explosion", Radius: .75},
		{Kind: "player-impact"},
	}
	for i := range cues {
		c := &cues[i]
		c.ID, c.Tick, c.Round, c.OccurredAtMS = i+1, 10, 1, 120
		c.OwnerID, c.Life, c.Position = owner, 255, position
	}
	type fixture struct {
		Data []byte          `json:"data"`
		Body wire.EventBatch `json:"body"`
	}
	var fixtures []fixture
	for _, batch := range []wire.EventBatch{
		{After: 1, Through: 7, Events: events, Cues: []wire.Cue{}},
		{After: 7, Through: 7, Events: []wire.Event{}, Cues: cues},
		{After: 7, Through: 8, Events: []wire.Event{}, Cues: []wire.Cue{}},
	} {
		batch.Type, batch.Version, batch.Tick = "events", gameconfig.ProtocolVersion, 12
		records, err := wire.EncodeCues(batch.Cues)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range batch.Events {
			record, err := wire.EncodeEvent(event)
			if err != nil {
				t.Fatal(err)
			}
			records = append(records, record...)
		}
		body := wire.BatchBody(batch.Tick, batch.After, len(batch.Events)+len(batch.Cues), len(records))
		kind := replication.Events
		if len(batch.Cues) > 0 {
			kind = replication.Cues
		}
		data, err := encodeDelivery(replication.Envelope{Connection: "batch", Sequence: 128, Generation: 1, EventThrough: batch.Through, SentAtMS: 123, Kind: kind, Body: append(body, records...)})
		if err != nil {
			t.Fatal(err)
		}
		var decoded struct{ Body wire.EventBatch }
		if err := testwire.Unmarshal(data, &decoded); err != nil || !reflect.DeepEqual(decoded.Body, batch) {
			t.Fatal("batch mismatch", err, decoded.Body)
		}
		fixtures = append(fixtures, fixture{data, batch})
	}
	matchFixture(t, fmt.Sprintf("testdata/v%d-batches.json", gameconfig.ProtocolVersion), fixtures)
}

func TestBatchRejectsNonFiniteValues(t *testing.T) {
	if _, err := wire.EncodeEvent(wire.Event{Amount: math.NaN()}); err == nil {
		t.Fatal("accepted NaN")
	}
	if _, err := wire.EncodeCues([]wire.Cue{{Shot: &wire.Shot{To: core.Vec3{X: math.Inf(1)}}}}); err == nil {
		t.Fatal("accepted infinity")
	}
}

package wire_test

import (
	"bytes"
	"math"
	"testing"

	"google.golang.org/protobuf/proto"

	"baboreborn/backend/core"
	"baboreborn/backend/server/wire"
	"baboreborn/backend/server/wire/pb"
)

func TestLocalDeltaReconstructsExactCheckpoint(t *testing.T) {
	active := wire.LocalCheckpoint{
		ID: 7, Ack: 41, Seed: math.MaxUint32, DiedTick: -1,
		State: core.Player{
			X: math.Pi, Y: 2, VX: 1.2345, VY: -1, Angle: 0.3, Cooldown: 0.4, Spread: 2,
			Equipment: core.Equipment{
				Heat: 1, Overheated: true, Charge: 0.11, FireTime: 0.12, SinceShot: 0.13, ScopeHeight: 8,
				RocketActive: true, RocketAge: 0.14, PrimaryAction: "rocket", Barrel: 1, SecondaryActivated: true,
				Primary: "bazooka", Secondary: "knives", Grenades: 2, Molotovs: 1, Shells: 4,
				MeleeDelay: 0.15, ThrowDelay: 0.16, Protection: 0.17, Action: "knives",
			},
		},
	}
	reset := wire.LocalCheckpoint{ID: active.ID}
	moving := reset
	moving.State.VX = math.Copysign(0, -1)
	moving.State.Equipment.Heat = math.SmallestNonzeroFloat64
	full := func(v wire.LocalCheckpoint) []byte {
		t.Helper()
		data, err := wire.EncodeLocal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var restored pb.Local
	before := active
	if err := proto.Unmarshal(full(before), &restored); err != nil {
		t.Fatal(err)
	}
	for i, value := range []wire.LocalCheckpoint{active, reset, moving, reset, active} {
		patch, err := wire.EncodeLocalDelta(value, before)
		if err != nil {
			t.Fatal(err)
		}
		var sparse pb.Local
		if err := proto.Unmarshal(patch, &sparse); err != nil {
			t.Fatal(err)
		}
		gear := sparse.GetState().GetEquipment()
		if sparse.GetState().HasCooldown() || gear.HasCharge() || gear.HasSinceShot() || gear.HasProtection() ||
			gear.HasMeleeDelay() || gear.HasPrimary() || gear.HasSecondary() || gear.HasShells() {
			t.Fatal("local delta repeated shared roster fields")
		}
		if i == 0 {
			if sparse.GetId() != uint64(active.ID) || sparse.GetAck() != uint64(active.Ack) || sparse.HasDiedTick() || sparse.HasSeed() ||
				!sparse.GetState().HasEquipment() || proto.Size(sparse.GetState().GetEquipment()) != 0 || sparse.GetState().HasX() {
				t.Fatal("unchanged checkpoint must contain just ID, ack and nested containers")
			}
		}
		if err := (proto.UnmarshalOptions{Merge: true}).Unmarshal(patch, &restored); err != nil {
			t.Fatal(err)
		}
		roster := wire.Player{State: value.State}.Remote().State
		restored.GetState().SetCooldown(roster.Cooldown)
		gear = restored.GetState().GetEquipment()
		gear.SetPrimary(roster.Equipment.Primary)
		gear.SetSecondary(roster.Equipment.Secondary)
		gear.SetShells(uint32(roster.Equipment.Shells))
		gear.SetCharge(roster.Equipment.Charge)
		gear.SetSinceShot(roster.Equipment.SinceShot)
		gear.SetProtection(roster.Equipment.Protection)
		gear.SetMeleeDelay(roster.Equipment.MeleeDelay)
		encoded, err := proto.Marshal(&restored)
		if err != nil || !bytes.Equal(encoded, full(value)) {
			t.Fatalf("checkpoint %d diverged from full binary encoding: %v", i, err)
		}
		before = value
	}
}

func TestLocalDeltaRejectsInvalidCheckpoint(t *testing.T) {
	before := wire.LocalCheckpoint{ID: 1}
	if _, err := wire.EncodeLocalDelta(wire.LocalCheckpoint{ID: 2}, before); err == nil {
		t.Fatal("accepted a different owner")
	}
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		before.State.Equipment.Heat = invalid
		if _, err := wire.EncodeLocalDelta(before, before); err == nil {
			t.Fatal("accepted non-finite checkpoint")
		}
	}
}

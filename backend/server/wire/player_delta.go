package wire

import (
	"fmt"
	"math"

	"baboreborn/backend/gameconfig"
	"baboreborn/backend/server/match"
	"baboreborn/backend/server/wire/pb"
)

// EncodePlayerDelta is shared by all peers on the previous capture. Roster
// identity and order are checked by replication. Subtract the *quantized*
// endpoints, never round the displacement, to avoid accumulating pose error.
func EncodePlayerDelta(baseTick int, previous, players []Player) ([]byte, error) {
	if len(previous) != len(players) || len(players) > match.MaxPlayers {
		return nil, fmt.Errorf("player delta requires a matching roster")
	}
	e := &protoEncoder{}
	group := new(pb.Snapshot)
	group.SetPlayerBaseTick(uint64(baseTick))
	pose := make([]int32, 0, len(players)*3)
	for i, player := range players {
		before := previous[i]
		if before.ID != player.ID {
			return nil, fmt.Errorf("player order changed")
		}
		old, current := before.State, player.State
		dx := int64(e.position(current.X)) - int64(e.position(old.X))
		dy := int64(e.position(current.Y)) - int64(e.position(old.Y))
		if dx < math.MinInt32 || dx > math.MaxInt32 || dy < math.MinInt32 || dy > math.MaxInt32 {
			return nil, e.err // Wider displacements require a full roster.
		}
		pose = append(pose, int32(dx), int32(dy), int32(int16(e.angle(current.Angle)-e.angle(old.Angle))))
		if override := e.playerOverride(&before, &player); override != nil {
			group.SetPlayers(append(group.GetPlayers(), override))
		}
	}
	group.SetPoseDelta(pose)
	return e.marshal(group)
}

// Most remote clocks advance by exactly one capture interval. The browser
// repeats each binary64 operation. A reset, pause or even a one-bit difference
// sends the authority value instead. Full encodings already check finiteness.
func (e *protoEncoder) playerOverride(before, current *Player) *pb.Player {
	was, now := before.State, current.State
	old, eq := was.Equipment, now.Equipment
	if before.Status == "alive" {
		for range match.SnapshotEvery {
			was.Cooldown = math.Max(0, was.Cooldown-gameconfig.TickSeconds)
			old.SinceShot += gameconfig.TickSeconds
			old.Protection = math.Max(0, old.Protection-gameconfig.TickSeconds)
			old.MeleeDelay = math.Max(0, old.MeleeDelay-gameconfig.TickSeconds)
		}
	}
	changed := func(a, b float64) bool { return math.Float64bits(a) != math.Float64bits(b) }
	var equipment *pb.RemoteEquipment
	if old.Primary != eq.Primary || old.Secondary != eq.Secondary || old.Shells != eq.Shells ||
		changed(old.Charge, eq.Charge) || changed(old.SinceShot, eq.SinceShot) ||
		changed(old.Protection, eq.Protection) || changed(old.MeleeDelay, eq.MeleeDelay) {
		equipment = new(pb.RemoteEquipment)
		setField(false, eq.Primary, old.Primary, equipment.SetPrimary)
		setField(false, eq.Secondary, old.Secondary, equipment.SetSecondary)
		setField(false, uint32(eq.Shells), uint32(old.Shells), equipment.SetShells)
		e.setDouble(false, eq.Charge, old.Charge, equipment.SetCharge)
		e.setDouble(false, eq.SinceShot, old.SinceShot, equipment.SetSinceShot)
		e.setDouble(false, eq.Protection, old.Protection, equipment.SetProtection)
		e.setDouble(false, eq.MeleeDelay, old.MeleeDelay, equipment.SetMeleeDelay)
	}
	if equipment == nil && !changed(was.Cooldown, now.Cooldown) && !changed(before.HP, current.HP) &&
		before.Status == current.Status && before.Life == current.Life && before.BornTick == current.BornTick {
		return nil
	}
	p := new(pb.Player)
	p.SetId(uint64(current.ID))
	if equipment != nil || changed(was.Cooldown, now.Cooldown) {
		state := new(pb.RemoteState)
		e.setDouble(false, now.Cooldown, was.Cooldown, state.SetCooldown)
		if equipment != nil {
			state.SetEquipment(equipment)
		}
		p.SetState(state)
	}
	e.setDouble(false, current.HP, before.HP, p.SetHp)
	setField(false, current.Status, before.Status, p.SetStatus)
	setField(false, uint64(current.Life), uint64(before.Life), p.SetLife)
	setField(false, int64(current.BornTick), int64(before.BornTick), p.SetBornTick)
	return p
}

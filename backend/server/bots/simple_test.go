package bots

import (
	"reflect"
	"testing"

	"baboreborn/backend/core"
)

type openNavigation struct{}

func (openNavigation) Waypoint(_, to core.Vec2) (core.Vec2, bool) { return to, true }
func (openNavigation) CanTravel(_, _ core.Vec2) bool              { return true }
func (openNavigation) PatrolPoint(_ float64) core.Vec2            { return core.Vec2{X: 12, Y: 12} }

func TestReactionLostSightMemoryAndReset(t *testing.T) {
	b := NewSimple(Standard(), 1)
	o := Observation{Time: 1, HP: 100, Self: core.NewPlayer(core.Vec2{X: 2, Y: 2}, 0), Opponents: []Opponent{{ID: 2, Position: core.Vec2{X: 10, Y: 2}}}}
	if b.Decide(o, openNavigation{}).Fire {
		t.Fatal("instant reaction")
	}
	o.Time = 1.6
	o.Self.Equipment.Grenades = 0
	if !b.Decide(o, openNavigation{}).Fire {
		t.Fatal("never engages")
	}
	o.Opponents = nil
	o.Time = 1.7
	input := b.Decide(o, openNavigation{})
	if input.Fire || input.Secondary || input.Grenade || input.Molotov || input.X <= 0 || input.Y != 0 {
		t.Fatal("must search last visible position without firing", input)
	}
	o.Time = 5
	input = b.Decide(o, openNavigation{})
	if input.Fire || input.Y <= 0 {
		t.Fatal("must abandon stale target and patrol", input)
	}
	b.Reset()
	o.Opponents = []Opponent{{ID: 2, Position: core.Vec2{X: 10, Y: 2}}}
	if b.Decide(o, openNavigation{}).Fire {
		t.Fatal("respawn retained combat memory")
	}
}
func TestDeterministicReplayAndRetreat(t *testing.T) {
	a, b := NewSimple(Standard(), 77), NewSimple(Standard(), 77)
	o := Observation{HP: 20, Self: core.NewPlayer(core.Vec2{X: 8, Y: 8}, 0), Opponents: []Opponent{{ID: 3, Position: core.Vec2{X: 12, Y: 8}}}}
	for i := 0; i < 100; i++ {
		o.Time = float64(i) / 10
		x, y := a.Decide(o, openNavigation{}), b.Decide(o, openNavigation{})
		if !reflect.DeepEqual(x, y) {
			t.Fatal("same seed did not replay")
		}
		if x.X >= 0 {
			t.Fatal("injured bot did not retreat", x)
		}
		if x.Aim == o.Opponents[0].Position {
			t.Fatal("aim has no error")
		}
	}
}

func TestReacquisitionRestartsReaction(t *testing.T) {
	b := NewSimple(Standard(), 1)
	o := Observation{Time: 1, HP: 40, Self: core.NewPlayer(core.Vec2{}, 0), Opponents: []Opponent{{ID: 2, Position: core.Vec2{X: .5}}}}
	b.Decide(o, openNavigation{})
	o.Time = 1.6
	b.Decide(o, openNavigation{})
	rivals := o.Opponents
	o.Opponents = nil
	o.Time = 1.7
	b.Decide(o, openNavigation{})
	o.Opponents = rivals
	o.Time = 1.8
	input := b.Decide(o, openNavigation{})
	if input.Fire || input.Secondary || input.Grenade || input.Molotov {
		t.Fatal("reacquisition bypassed reaction", input)
	}
}

func TestVisibleCarrierTakesPriorityWithoutSkippingReactionOrPickup(t *testing.T) {
	tuning := Standard()
	tuning.AimError = 0
	b := NewSimple(tuning, 1)
	o := Observation{
		HP: 100, Self: core.NewPlayer(core.Vec2{X: 6, Y: 6}, 0),
		Objective: &Objective{Position: core.Vec2{X: 4, Y: 6}},
		Opponents: []Opponent{{ID: 1, Position: core.Vec2{X: 8, Y: 6}}},
	}
	o.Self.Equipment.Grenades, o.Self.Equipment.Molotovs = 0, 0
	b.Decide(o, openNavigation{})
	carrier := Opponent{ID: 2, Position: core.Vec2{X: 6, Y: 12}, CarriesFlag: true}
	o.Opponents = append(o.Opponents, carrier)
	o.Time = 1
	in := b.Decide(o, openNavigation{})
	if in.Fire || in.Aim != carrier.Position || in.X != -1 || in.Y != 0 {
		t.Fatal("bot must turn to the carrier and keep moving toward the flag", in)
	}
	o.Time += tuning.ReactionSeconds
	if in = b.Decide(o, openNavigation{}); !in.Fire || in.Aim != carrier.Position {
		t.Fatal("did not engage visible carrier after reaction delay", in)
	}
	o.Opponents = nil
	o.Time += .1
	if in = b.Decide(o, openNavigation{}); in.Fire || in.X != -1 {
		t.Fatal("fired at lost carrier or abandoned pickup", in)
	}
}

func TestCoverAllowsLocalMovementWithoutChasingAwayFromPost(t *testing.T) {
	b := NewSimple(Standard(), 1)
	o := Observation{
		HP: 100, Self: core.NewPlayer(core.Vec2{X: 6, Y: 6}, 0),
		Objective: &Objective{Position: core.Vec2{X: 6, Y: 6}, Radius: 2},
		Opponents: []Opponent{{ID: 1, Position: core.Vec2{X: 8, Y: 6}}},
	}
	if in := b.Decide(o, openNavigation{}); in.X >= 0 {
		t.Fatal("support bot stood still at its post", in)
	}
	o.Self.X = 3
	if in := b.Decide(o, openNavigation{}); in.X <= 0 {
		t.Fatal("support bot left its assigned area", in)
	}
}

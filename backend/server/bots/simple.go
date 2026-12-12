package bots

import (
	"math"

	"baboreborn/backend/core"
)

// Tuning changes behavior without changing the Brain contract or game rules.
type Tuning struct {
	ReactionSeconds   float64
	MemorySeconds     float64
	AimError          float64
	PreferredDistance float64
	RetreatHP         float64
}

func Standard() Tuning {
	return Tuning{ReactionSeconds: .5, MemorySeconds: 1.5, AimError: .6, PreferredDistance: 6, RetreatHP: 30}
}

type Simple struct {
	visible            bool
	tuning             Tuning
	seed               uint32
	target             int
	seenAt, acquiredAt float64
	lastKnown, patrol  core.Vec2
	hasPatrol          bool
	nextPatrol         float64
	nextUtility        float64
}

func NewSimple(tuning Tuning, seed uint32) *Simple { return &Simple{tuning: tuning, seed: seed} }
func (b *Simple) Reset() {
	b.target = 0
	b.visible = false
	b.hasPatrol = false
	b.seenAt, b.acquiredAt, b.nextPatrol = 0, 0, 0
	b.lastKnown = core.Vec2{}
	b.nextUtility = 0
}
func distance(a, c core.Vec2) float64 { return math.Hypot(a.X-c.X, a.Y-c.Y) }

func (b *Simple) selectTarget(pos core.Vec2, opponents []Opponent) *Opponent {
	var nearest, current *Opponent
	for i := range opponents {
		candidate := &opponents[i]
		if candidate.CarriesFlag {
			return candidate
		}
		if candidate.ID == b.target {
			current = candidate
		}
		if nearest == nil || distance(pos, candidate.Position) < distance(pos, nearest.Position) {
			nearest = candidate
		}
	}
	if current != nil {
		return current
	}
	return nearest
}

func (b *Simple) Decide(o Observation, nav Navigator) core.Input {
	pos := core.Vec2{X: o.Self.X, Y: o.Self.Y}
	input := core.Input{Aim: core.Vec2{X: pos.X + math.Cos(o.Self.Angle)*2, Y: pos.Y + math.Sin(o.Self.Angle)*2}}
	target := b.selectTarget(pos, o.Opponents)
	var goal core.Vec2
	if target != nil {
		if target.ID != b.target || !b.visible {
			b.acquiredAt = o.Time
		}
		b.target, b.lastKnown, b.seenAt = target.ID, target.Position, o.Time
		input.Aim = core.Vec2{X: target.Position.X + (core.NextRandom(&b.seed)*2-1)*b.tuning.AimError, Y: target.Position.Y + (core.NextRandom(&b.seed)*2-1)*b.tuning.AimError}
		d := distance(pos, target.Position)
		b.combat(o, d, o.Time-b.acquiredAt >= b.tuning.ReactionSeconds, &input)
		goal = b.combatGoal(o, nav, pos, target.Position, d)
	} else if o.Objective != nil {
		if o.Time-b.seenAt > b.tuning.MemorySeconds {
			b.target = 0
		}
		goal = o.Objective.Position
	} else if b.target != 0 && o.Time-b.seenAt <= b.tuning.MemorySeconds && distance(pos, b.lastKnown) > .5 {
		goal = b.lastKnown
		input.Aim = b.lastKnown
	} else {
		b.target = 0
		goal = b.patrolGoal(o.Time, pos, nav)
	}
	if point, ok := nav.Waypoint(pos, goal); ok {
		dx, dy := point.X-pos.X, point.Y-pos.Y
		d := math.Hypot(dx, dy)
		if d > .15 {
			input.X, input.Y = dx/d, dy/d
		}
		if target == nil {
			input.Aim = point
		}
	}
	b.visible = target != nil
	return input
}

// Aim independently of movement. Pickups and captures require contact, while
// guards and escorts can manoeuvre inside their assigned area.
func (b *Simple) combatGoal(o Observation, nav Navigator, pos, target core.Vec2, d float64) core.Vec2 {
	area := o.Objective
	if area != nil && (area.Radius == 0 || distance(pos, area.Position) > area.Radius) {
		return area.Position
	}

	goal := target
	preferred := b.preferredDistance(o.Self.Equipment.Primary)
	if o.HP <= b.tuning.RetreatHP || d < preferred-1 {
		if d > .01 {
			away := core.Vec2{X: pos.X + (pos.X-target.X)/d*3, Y: pos.Y + (pos.Y-target.Y)/d*3}
			if nav.CanTravel(pos, away) {
				goal = away
			} else if area != nil {
				return area.Position
			} else {
				return b.patrolGoal(o.Time, pos, nav)
			}
		}
	} else if d < preferred+1 {
		// Change strafe direction slowly, instead of jittering every decision.
		side := 1.
		if (int(o.Time/1.5)+b.target)%2 == 0 {
			side = -1
		}
		goal = core.Vec2{X: pos.X - (target.Y-pos.Y)/d*side*2, Y: pos.Y + (target.X-pos.X)/d*side*2}
		if !nav.CanTravel(pos, goal) {
			return pos
		}
	}
	if area != nil {
		if offset := distance(goal, area.Position); offset > area.Radius {
			goal.X = area.Position.X + (goal.X-area.Position.X)*area.Radius/offset
			goal.Y = area.Position.Y + (goal.Y-area.Position.Y)*area.Radius/offset
		}
		if !nav.CanTravel(pos, goal) {
			return area.Position
		}
	}
	return goal
}

func (b *Simple) patrolGoal(now float64, pos core.Vec2, nav Navigator) core.Vec2 {
	if !b.hasPatrol || distance(pos, b.patrol) < .7 || now >= b.nextPatrol {
		b.patrol = nav.PatrolPoint(core.NextRandom(&b.seed))
		b.hasPatrol = true
		b.nextPatrol = now + 8
	}
	return b.patrol
}

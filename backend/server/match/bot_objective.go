package match

import (
	"math"
	"slices"

	"baboreborn/backend/core"
	"baboreborn/backend/gameconfig"
	"baboreborn/backend/server/bots"
)

type flagDuty uint8

const (
	carryFlag flagDuty = iota + 1
	recoverFlag
	takeFlag
	escortCarrier
	guardBase
	interceptCarrier
	supportTeam
)

const (
	dutyMarginCells    = 2.
	coverRadiusCells   = 2.5
	baseGuardCells     = 5.
	interceptLeadCells = 4.
	guardShiftTicks    = 3 * gameconfig.TickHz
)

func (w *World) teamFlags(team Team) (own, enemy Flag) {
	if w.Flags[0].Team == team {
		return w.Flags[0], w.Flags[1]
	}
	return w.Flags[1], w.Flags[0]
}

// Plan from living teammates and public flags only. The brain still needs its
// own line of sight to engage an opponent, even when chasing a stolen flag.
func (w *World) planCTF(team Team) {
	own, enemy := w.teamFlags(team)
	home, away := w.teamBase(team).Base, w.teamBase(enemy.Team).Base
	free := make(flagSquad, 0, MaxPlayers)
	var carrier *Player
	var human, guarded bool
	for _, p := range w.Players {
		if p.Team != team || p.Status != "alive" {
			continue
		}
		if !p.IsBot() {
			human = true
			if math.Hypot(p.State.X-home.X, p.State.Y-home.Y) < baseGuardCells {
				guarded = true
			}
		} else if p.ID == enemy.Carrier {
			carrier = p
		} else {
			free = append(free, p)
		}
	}

	needsRecovery := own.State != "home"
	if carrier != nil {
		// Don't drag our carrier into a pursuit unless alone. A nearby loose
		// flag is worth the short detour, even when teammates are available.
		goal := home
		alone := len(free) == 0 && !human
		nearDrop := own.State == "dropped" && flagDistance(enemy.Position, own.Position) < 2 &&
			carrier.bot.navigation.CanTravel(enemy.Position, own.Position)
		if needsRecovery && (alone || nearDrop) {
			goal = own.Position
			needsRecovery = false
		}
		carrier.bot.assign(carryFlag, goal, 0)
	}
	if needsRecovery && len(free) > 0 {
		radius := 0.
		if own.Carrier != 0 {
			radius = coverRadiusCells
		}
		free.send(recoverFlag, own.Position, radius)
	}
	if len(free) == 0 {
		return
	}

	nav := free[0].bot.navigation
	length := flagDistance(home, away)
	route := flagRoute{
		nav: nav, home: home, midfield: length / 2,
		axis: core.Vec2{X: (away.X - home.X) / length, Y: (away.Y - home.Y) / length},
	}
	if enemy.Carrier == 0 {
		free.send(takeFlag, enemy.Position, 0)
	} else {
		// Leave the scoring point and the carrier's path clear.
		free.send(escortCarrier, route.cover(enemy.Position, -1, 2), coverRadiusCells)
	}
	if len(free) == 0 {
		return
	}

	if own.State == "home" && !guarded {
		side := 2.
		if w.Tick/guardShiftTicks%2 == 0 {
			side = -side
		}
		free.send(guardBase, route.cover(home, 3, side), coverRadiusCells)
	} else if own.Carrier != 0 {
		free.intercept(nav, own.Position, away)
	}
	if enemy.Carrier != 0 && len(free) > 0 {
		free.send(escortCarrier, route.cover(enemy.Position, 1, -2), coverRadiusCells)
	}

	// When both flags are out, reinforcements help the recovery.
	focus := enemy.Position
	if own.State != "home" && enemy.Carrier != 0 {
		focus = own.Position
	}
	for i, p := range free {
		point := route.supportPoint(p, i, focus, enemy.State == "home")
		p.bot.assign(supportTeam, point, coverRadiusCells)
	}
}

type flagSquad []*Player

func (b *botController) assign(duty flagDuty, point core.Vec2, radius float64) {
	b.duty = duty
	b.objective = bots.Objective{Position: point, Radius: radius}
}

func flagDistance(a, b core.Vec2) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// Keep close calls with the current runner. A clear approach beats an
// equally near bot behind a wall. Player order breaks remaining ties.
func (s *flagSquad) send(duty flagDuty, point core.Vec2, radius float64) {
	best, cost := 0, math.Inf(1)
	for i, p := range *s {
		pos := core.Vec2{X: p.State.X, Y: p.State.Y}
		d := flagDistance(pos, point)
		if p.bot.duty == duty {
			d -= min(dutyMarginCells, d/3)
		}
		if d < cost && !p.bot.navigation.CanTravel(pos, point) {
			d += dutyMarginCells
		}
		if d < cost {
			best, cost = i, d
		}
	}
	(*s)[best].bot.assign(duty, point, radius)
	*s = slices.Delete(*s, best, best+1)
}

// Cut across the escape route instead of following the first pursuer.
func (s *flagSquad) intercept(nav bots.Navigator, from, away core.Vec2) {
	next, ok := nav.Waypoint(from, away)
	if !ok {
		return
	}
	if d := flagDistance(from, next); d > interceptLeadCells {
		next.X = from.X + (next.X-from.X)*interceptLeadCells/d
		next.Y = from.Y + (next.Y-from.Y)*interceptLeadCells/d
	}
	s.send(interceptCarrier, next, coverRadiusCells)
}

// Offsets are relative to the line between the bases, including vertical maps.
type flagRoute struct {
	nav        bots.Navigator
	home, axis core.Vec2
	midfield   float64
}

func (r flagRoute) offset(center core.Vec2, forward, side float64) core.Vec2 {
	return core.Vec2{X: center.X + r.axis.X*forward - r.axis.Y*side, Y: center.Y + r.axis.Y*forward + r.axis.X*side}
}

// The runner goes straight for the flag. Support fans out from the base, crosses
// midfield on separate sides, then covers the flag from an offset.
func (r flagRoute) supportPoint(p *Player, slot int, focus core.Vec2, attacking bool) core.Vec2 {
	side := 1.
	if slot%2 == 0 {
		side = -1
	}
	spacing := float64(slot/2) * 2
	progress := (p.State.X-r.home.X)*r.axis.X + (p.State.Y-r.home.Y)*r.axis.Y
	if attacking && progress < r.midfield-1 {
		if progress < 1 {
			entry := r.offset(r.home, 2, side*(4+spacing))
			if r.nav.CanTravel(r.home, entry) {
				return entry
			}
		}
		lane := r.offset(r.home, r.midfield, side*(4+spacing))
		// An open cell may be isolated. Check the route once on assignment.
		if p.bot.duty == supportTeam && p.bot.objective.Position == lane {
			return lane
		}
		if r.nav.CanTravel(lane, lane) {
			if _, ok := r.nav.Waypoint(r.home, lane); ok {
				return lane
			}
		}
	}
	return r.cover(focus, -2-spacing, side*3)
}

// Try other sides in cramped passages. Never order cover inside a wall.
func (r flagRoute) cover(center core.Vec2, forward, side float64) core.Vec2 {
	for range 4 {
		point := r.offset(center, forward, side)
		if r.nav.CanTravel(center, point) {
			return point
		}
		forward, side = -side, forward
	}
	for _, step := range []core.Vec2{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}} {
		point := core.Vec2{X: center.X + step.X, Y: center.Y + step.Y}
		if r.nav.CanTravel(center, point) {
			return point
		}
	}
	return center
}

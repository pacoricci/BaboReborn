package match

import "baboreborn/backend/core"

// Objectives are public flag information, never hidden opponents. Carriers and
// alternating defenders recover their flag; remaining bots attack the enemy flag.
func (w *World) botObjective(p *Player) *core.Vec2 {
	if w.Rules.Mode != ModeCTF {
		return nil
	}
	var own, enemy Flag
	for _, f := range w.Flags {
		if f.Team == p.Team {
			own = f
		} else {
			enemy = f
		}
	}
	goal := enemy.Position
	if enemy.Carrier == p.ID {
		goal = w.teamBase(p.Team).Base
		if own.State != "home" {
			goal = own.Position
		}
	} else if own.State != "home" && w.recoversFlag(p) {
		goal = own.Position
	} else if enemy.Carrier != 0 {
		goal = w.teamBase(p.Team).Base
	}
	return &goal
}

// Automatic team assignment already alternates player IDs. Give the first
// bot on each team recovery duty, then alternate within that team.
func (w *World) recoversFlag(p *Player) bool {
	recovering := true
	for _, other := range w.Players {
		if other == p {
			break
		}
		if other.Team == p.Team && other.IsBot() {
			recovering = !recovering
		}
	}
	return recovering
}

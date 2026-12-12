package match

import (
	"testing"

	"baboreborn/backend/core"
	"baboreborn/backend/server/bots"
	"baboreborn/backend/server/navigation"
)

func TestCTFOpeningSplitsAttackCoverAndDefenseOnBothTeams(t *testing.T) {
	w := modeWorld(t, ModeCTF)
	for range 8 {
		addTestBot(t, w, &recordingBrain{})
	}
	w.Step()
	for i, own := range w.Flags {
		enemy := w.Flags[1-i]
		var runners, guards, support int
		positions := map[core.Vec2]bool{}
		for _, p := range w.Players {
			if p.Team != own.Team {
				continue
			}
			goal := p.bot.brain.(*recordingBrain).observations[0].Objective
			if goal == nil || positions[goal.Position] || goal.Position == own.Position {
				t.Fatalf("%s: duplicate, absent or blocking goal %+v", own.Team, goal)
			}
			positions[goal.Position] = true
			switch {
			case goal.Position == enemy.Position && goal.Radius == 0:
				runners++
			case p.bot.duty == guardBase && goal.Radius > 0 && flagDistance(goal.Position, own.Position) < 5:
				guards++
			case goal.Radius > 0:
				support++
			}
			goal.Position = core.Vec2{}
			if p.bot.objective.Position == goal.Position {
				t.Fatal("brain could mutate the team plan")
			}
		}
		if runners != 1 || guards != 1 || support != 2 {
			t.Fatalf("%s: runners=%d guards=%d support=%d", own.Team, runners, guards, support)
		}
	}
}

func TestCTFBothFlagsOutAndSoloFallback(t *testing.T) {
	w := modeWorld(t, ModeCTF)
	carrier := addTestBot(t, w, &recordingBrain{})
	thief := w.Add()
	helper := addTestBot(t, w, &recordingBrain{})
	for _, p := range w.Players {
		w.Spawn(p)
	}
	home, away := w.Flags[0].Position, w.Flags[1].Position
	carrier.State = core.NewPlayer(away, 0)
	thief.State = core.NewPlayer(home, 0)
	w.updateFlags()
	thief.State.X += 2
	w.updateFlags()
	w.planCTF(TeamBlue)
	if carrier.bot.objective.Position != home || helper.bot.objective.Position != w.Flags[0].Position {
		t.Fatal("carrier should head home while helper recovers", carrier.bot.objective, helper.bot.objective)
	}
	if len(w.observeBot(carrier).Opponents) != 0 {
		t.Fatal("public flag position revealed a hidden target")
	}
	// The centre pillar on Twin Forts separates two players within sight range.
	helper.State = core.NewPlayer(core.Vec2{X: 14, Y: 12}, 0)
	thief.State = core.NewPlayer(core.Vec2{X: 18, Y: 12}, 0)
	w.updateFlags()
	w.planCTF(TeamBlue)
	if helper.bot.objective.Position != w.Flags[0].Position || len(w.observeBot(helper).Opponents) != 0 {
		t.Fatal("flag pursuit must not reveal a target through a wall")
	}
	thief.State = core.NewPlayer(core.Vec2{X: home.X + 2, Y: home.Y}, 0)
	w.updateFlags()
	helper.State = core.NewPlayer(home, 0)
	seen := w.observeBot(helper).Opponents
	if len(seen) != 1 || !seen[0].CarriesFlag || seen[0].ID != thief.ID {
		t.Fatal("visible flag thief was not identified", seen)
	}
	helper.Status = "dead"
	w.planCTF(TeamBlue)
	if carrier.bot.objective.Position != w.Flags[0].Position {
		t.Fatal("lone carrier waited for a dead teammate")
	}
	helper.Status = "alive"
	thief.State = core.NewPlayer(core.Vec2{X: away.X - 1, Y: away.Y}, 0)
	w.dropFlag(thief)
	w.planCTF(TeamBlue)
	if carrier.bot.objective.Position != w.Flags[0].Position || helper.bot.duty != escortCarrier {
		t.Fatal("carrier ignored a nearby loose flag or both went for it")
	}
}

func TestCTFRecoveryKeepsCloseCallsAndSwitchesForAClearAdvantage(t *testing.T) {
	w := modeWorld(t, ModeCTF)
	a, b := addTestBot(t, w, &recordingBrain{}), addTestBot(t, w, &recordingBrain{})
	a.Team, b.Team = TeamBlue, TeamBlue
	w.Spawn(a)
	w.Spawn(b)
	w.Flags[0].State = "dropped"
	a.State = core.NewPlayer(core.Vec2{X: 9, Y: 12.5}, 0)
	b.State = core.NewPlayer(core.Vec2{X: 8, Y: 12.5}, 0)
	w.planCTF(TeamBlue)
	if b.bot.duty != recoverFlag {
		t.Fatal("did not choose the closer teammate")
	}
	a.State.X = 7.9
	w.planCTF(TeamBlue)
	if b.bot.duty != recoverFlag {
		t.Fatal("changed roles over a fraction of a cell")
	}
	a.State.X = 5.2
	w.planCTF(TeamBlue)
	if a.bot.duty != recoverFlag {
		t.Fatal("ignored teammate within reach of the flag")
	}
}

func TestCTFBotsEscortHumanCarrierAndReactToDrop(t *testing.T) {
	w := modeWorld(t, ModeCTF)
	human := w.Add()
	w.Spawn(human)
	escort := addTestBot(t, w, &recordingBrain{})
	escort.Team = human.Team
	w.Spawn(escort)
	human.State = core.NewPlayer(w.Flags[1].Position, 0)
	w.updateFlags()
	human.State.X -= 5
	w.updateFlags()
	w.planCTF(TeamBlue)
	carried := w.Flags[1].Position
	point := escort.bot.objective.Position
	if point == carried || point == w.Flags[0].Position || flagDistance(point, carried) > 3 || !escort.bot.navigation.CanTravel(carried, point) {
		t.Fatal("escort failed to cover carrier from a clear offset", point, carried)
	}
	w.Remove(human.ID)
	w.planCTF(TeamBlue)
	if escort.bot.objective != (bots.Objective{Position: carried}) {
		t.Fatal("escort did not take over dropped flag", escort.bot.objective)
	}
}

func TestCTFPursuerAndInterceptorLeaveOneRunner(t *testing.T) {
	w := modeWorld(t, ModeCTF)
	thief := w.Add()
	thief.Team = TeamRed
	w.Spawn(thief)
	thief.State = core.NewPlayer(w.Flags[0].Position, 0)
	w.updateFlags()
	thief.State.X = 18
	w.updateFlags()
	for _, x := range []float64{19, 22, 27} {
		p := addTestBot(t, w, &recordingBrain{})
		p.Team = TeamBlue
		w.Spawn(p)
		p.State = core.NewPlayer(core.Vec2{X: x, Y: thief.State.Y}, 0)
	}
	w.planCTF(TeamBlue)
	chase, cut, attack := w.Players[1].bot, w.Players[2].bot, w.Players[3].bot
	if chase.objective.Position != w.Flags[0].Position || attack.objective.Position != w.Flags[1].Position {
		t.Fatal("lost the chase or abandoned the counterattack")
	}
	point := cut.objective.Position
	if point.X <= thief.State.X || point.X >= w.Flags[1].Position.X || !cut.navigation.CanTravel(w.Flags[0].Position, point) {
		t.Fatal("interceptor failed to get ahead of the carrier", point)
	}
}

func TestCTFSupportAvoidsIsolatedMidfieldCell(t *testing.T) {
	nav := navigation.New(core.NewGrid(core.Wall{W: 32, H: 24}, []core.Wall{
		{X: 15, Y: 7, W: 3, H: 1}, {X: 15, Y: 9, W: 3, H: 1},
		{X: 15, Y: 8, W: 1, H: 1}, {X: 17, Y: 8, W: 1, H: 1},
	}))
	route := flagRoute{home: core.Vec2{X: 4.5, Y: 12.5}, axis: core.Vec2{X: 1}, midfield: 12, nav: nav}
	p := &Player{bot: &botController{}, State: core.Player{X: 8, Y: 12}}
	point := route.supportPoint(p, 0, core.Vec2{X: 28.5, Y: 12.5}, true)
	if _, ok := nav.Waypoint(route.home, point); !ok {
		t.Fatal("support sent to an unreachable flank", point)
	}
}

package match

import (
	"fmt"

	"baboreborn/backend/core"
	"baboreborn/backend/maps"
	"baboreborn/backend/server/bots"
)

type preparedMap struct {
	arena      Arena
	geometry   core.World
	navigation bots.Navigator
}

// ConfigureRotation runs before the owner starts. Navigation is supplied by composition,
// so the Deathmatch lifecycle does not import a concrete routing implementation.
func (w *World) ConfigureRotation(arenas []maps.Arena, navigator func(core.Grid) bots.Navigator) error {
	if w.Tick != 0 || len(w.Players) != 0 {
		return fmt.Errorf("configure rotation before adding players")
	}
	if len(arenas) == 0 {
		return fmt.Errorf("rotation must contain a map")
	}
	prepared := make([]preparedMap, 0, len(arenas))
	for _, a := range arenas {
		a, err := ownArena(a)
		if err != nil {
			return err
		}
		if w.Rules.Mode == ModeCTF && a.Teams == nil {
			return fmt.Errorf("CTF requires team map %q", a.ID)
		}
		walls := a.GeometryWalls()
		geometry := core.World{Walls: walls, Grid: core.NewGrid(core.Wall{W: a.Width, H: a.Height}, walls)}
		var nav bots.Navigator
		if navigator != nil {
			nav = navigator(geometry.Grid)
			if nav == nil {
				return fmt.Errorf("navigator factory returned nil for map %q", a.ID)
			}
		}
		prepared = append(prepared, preparedMap{a, geometry, nav})
	}
	w.rotation = prepared
	w.activateMap(0)
	w.resetFlags()
	return nil
}

// Rooms share prepared arenas, so each world validates and keeps its own slices.
func ownArena(a maps.Arena) (maps.Arena, error) {
	if err := a.Validate(); err != nil {
		return maps.Arena{}, err
	}
	return a.Clone(), nil
}
func (w *World) activateMap(index int) {
	m := w.rotation[index]
	w.Arena = m.arena
	w.Geometry = m.geometry
	for _, p := range w.Players {
		if p.bot != nil && m.navigation != nil {
			p.bot.navigation = m.navigation
		}
	}
}

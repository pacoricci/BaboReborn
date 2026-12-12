// Package maps defines and validates authored map data, independent of match lifecycle.
package maps

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"baboreborn/backend/core"
)

const MaxBytes = 1 << 20

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)

type TeamBase struct {
	Base   core.Vec2   `json:"base"`
	Spawns []core.Vec2 `json:"spawns"`
}
type TeamLayout struct {
	Blue TeamBase `json:"blue"`
	Red  TeamBase `json:"red"`
}
type Arena struct {
	Decals []Decal     `json:"decals,omitempty"`
	Theme  string      `json:"theme,omitempty"`
	Teams  *TeamLayout `json:"teams,omitempty"`
	Schema int         `json:"schema"`
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Author string      `json:"author"`
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	Walls  []Wall      `json:"walls"`
	Spawns []core.Vec2 `json:"spawns"`
}

// Clone gives each rotation slot its own editable geometry and spawns.
func (a Arena) Clone() Arena {
	a.Walls = slices.Clone(a.Walls)
	a.Decals = slices.Clone(a.Decals)
	a.Spawns = slices.Clone(a.Spawns)
	if a.Teams != nil {
		teams := *a.Teams
		teams.Blue.Spawns = slices.Clone(teams.Blue.Spawns)
		teams.Red.Spawns = slices.Clone(teams.Red.Spawns)
		a.Teams = &teams
	}
	return a
}

func Parse(data []byte) (Arena, error) {
	var a Arena
	if len(data) > MaxBytes {
		return a, fmt.Errorf("map exceeds 1 MiB")
	}
	if err := json.Unmarshal(data, &a, json.RejectUnknownMembers(true)); err != nil {
		return a, fmt.Errorf("map JSON: %w", err)
	}
	// Typed zero values cannot distinguish an omitted field from an authored zero or null.
	var authored struct {
		Decals jsontext.Value              `json:"decals"`
		Teams  jsontext.Value              `json:"teams"`
		Walls  []map[string]jsontext.Value `json:"walls"`
		Spawns []map[string]jsontext.Value `json:"spawns"`
	}
	if err := json.Unmarshal(data, &authored); err != nil {
		return a, err
	}
	if authored.Teams != nil && a.Teams == nil {
		return a, fmt.Errorf("teams must be an object when supplied")
	}
	if authored.Decals != nil {
		if a.Schema != SchemaVersion || a.Decals == nil {
			return a, fmt.Errorf("decals require a schema %d array", SchemaVersion)
		}
		var decals []map[string]jsontext.Value
		if err := json.Unmarshal(authored.Decals, &decals); err != nil {
			return a, err
		}
		for _, d := range decals {
			for _, key := range []string{"asset", "x", "y", "w", "h", "angle", "opacity"} {
				if raw, ok := d[key]; !ok || raw.Kind() == 'n' {
					return a, fmt.Errorf("decal requires %s", key)
				}
			}
		}
	}
	for _, group := range []struct {
		values []map[string]jsontext.Value
		fields []string
	}{{authored.Walls, []string{"x", "y", "w", "h"}}, {authored.Spawns, []string{"x", "y"}}} {
		for _, item := range group.values {
			for _, field := range group.fields {
				raw, ok := item[field]
				if !ok || raw.Kind() == 'n' {
					return a, fmt.Errorf("map geometry requires numeric %s", field)
				}
			}
		}
	}
	for i, w := range authored.Walls {
		if _, ok := w["height"]; ok && a.Walls[i].Height <= 0 {
			return a, fmt.Errorf("wall %d height must be positive when supplied", i)
		}
		if _, ok := w["material"]; ok && a.Walls[i].Material == "" {
			return a, fmt.Errorf("wall %d material must be a nonempty identifier when supplied", i)
		}
	}
	return a, a.Validate()
}

func (a Arena) Validate() error {
	if !identifier.MatchString(a.Theme) {
		return fmt.Errorf("invalid theme id")
	}
	for _, wall := range a.Walls {
		if wall.Material != "" && !identifier.MatchString(wall.Material) {
			return fmt.Errorf("invalid wall material")
		}
	}
	whole := func(v, min, max float64) bool {
		return !math.IsNaN(v) && !math.IsInf(v, 0) && v == math.Trunc(v) && v >= min && v <= max
	}
	if a.Schema != SchemaVersion {
		return fmt.Errorf("map schema must be %d", SchemaVersion)
	}
	if len(a.Decals) > MaxDecals {
		return fmt.Errorf("map allows at most %d decals", MaxDecals)
	}
	for i, d := range a.Decals {
		if !d.valid(a.Width, a.Height) {
			return fmt.Errorf("decal %d has invalid asset, bounds or appearance", i)
		}
	}
	if !identifier.MatchString(a.ID) {
		return fmt.Errorf("map id must be 1..48 lowercase letters, digits or hyphens")
	}
	for field, value := range map[string]string{"name": a.Name, "author": a.Author} {
		if strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > 80 {
			return fmt.Errorf("map %s must be 1..80 characters", field)
		}
	}
	if !whole(a.Width, 8, 128) || !whole(a.Height, 8, 128) {
		return fmt.Errorf("map width and height must be integers in 8..128")
	}
	if a.Walls == nil || len(a.Walls) > 4096 {
		return fmt.Errorf("map walls must be an array of at most 4096 rectangles")
	}
	for i, w := range a.Walls {
		if !whole(w.X, 0, a.Width-1) || !whole(w.Y, 0, a.Height-1) || !whole(w.W, 1, a.Width-w.X) || !whole(w.H, 1, a.Height-w.Y) || math.IsNaN(w.Height) || math.IsInf(w.Height, 0) || w.Height < 0 || w.Height > 64 {
			return fmt.Errorf("wall %d has invalid bounds or height", i)
		}
	}
	if len(a.Spawns) < 1 || len(a.Spawns) > 64 {
		return fmt.Errorf("map needs 1..64 spawns")
	}
	for i, p := range a.Spawns {
		if err := a.validateSpawn(p); err != nil {
			return fmt.Errorf("spawn %d: %w", i, err)
		}
	}
	if a.Teams != nil {
		for _, side := range []TeamBase{a.Teams.Blue, a.Teams.Red} {
			if len(side.Spawns) < 1 || len(side.Spawns) > 32 {
				return fmt.Errorf("team needs 1..32 spawns")
			}
			if err := a.validateSpawn(side.Base); err != nil {
				return fmt.Errorf("team base: %w", err)
			}
			for i, p := range side.Spawns {
				if err := a.validateSpawn(p); err != nil {
					return fmt.Errorf("team spawn %d: %w", i, err)
				}
			}
		}
		if math.Hypot(a.Teams.Blue.Base.X-a.Teams.Red.Base.X, a.Teams.Blue.Base.Y-a.Teams.Red.Base.Y) < 4 {
			return fmt.Errorf("bases must be at least four cells apart")
		}
	}
	return nil
}

func (a *Arena) validateSpawn(p core.Vec2) error {
	const margin = core.Radius + core.Clearance
	if math.IsNaN(p.X) || math.IsNaN(p.Y) || p.X < 1+margin || p.Y < 1+margin || p.X > a.Width-1-margin || p.Y > a.Height-1-margin {
		return fmt.Errorf("must clear the map boundary")
	}
	for _, w := range a.Walls {
		if p.X > w.X-margin && p.X < w.X+w.W+margin && p.Y > w.Y-margin && p.Y < w.Y+w.H+margin {
			return fmt.Errorf("overlaps a wall or lacks player clearance")
		}
	}
	return nil
}

// Wall keeps cosmetic references outside the core geometry contract.
type Wall struct {
	core.Wall
	Material string `json:"material,omitempty"`
}

func (a Arena) GeometryWalls() []core.Wall {
	walls := make([]core.Wall, len(a.Walls))
	for i, w := range a.Walls {
		walls[i] = w.Wall
	}
	return walls
}

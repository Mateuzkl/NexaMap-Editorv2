package mapedit

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// patchShare is the percentage of the open ground covered by spots.
const patchShare = 28

func (e *Editor) areaObject(t *otitems.Type) bool {
	return t != nil && !e.Brushes.isBorder(t.EffectiveID()) && !t.IsGround() && !t.IsDoor() && !t.IsBorder() && t.Flags&(otitems.FlagMeta|otitems.FlagFloorChange|otitems.FlagHangable) == 0 &&
		t.Kind != otitems.KindTeleport && t.Kind != otitems.KindMagicField
}

// Match the loaded project's brush names and item definitions, never a fixed
// server-ID list. The preview lets the mapper remove or add individual IDs.
func (e *Editor) areaMaterials(m *RoomMaterials) {
	for _, g := range e.Brushes.grounds {
		if len(e.areaGrounds(g, false).ids) != 0 {
			m.Surfaces = append(m.Surfaces, g.Name)
		}
		if len(e.areaGrounds(g, true).ids) != 0 {
			m.Massifs = append(m.Massifs, g.Name)
		}
	}
	slices.Sort(m.Surfaces)
	slices.Sort(m.Massifs)
	m.Objects = map[string][]uint32{}
	sets := map[string][]string{
		"dungeon":  {"wooden chest", "wooden chair", "coal basin (immovable)", "cobweb", "wooden barrel"},
		"cave":     {"stalagmite", "gray rocks", "small debris", "bones", "light mushrooms", "stone cave rocks", "small rocks"},
		"mountain": {"gray rocks", "small rocks", "grass tufts", "small debris", "tree stubs", "bushes", "dead trees", "flowers (white)"},
		"forest":   {"green trees", "trees", "bushes", "grass tufts", "flowers (yellow)", "flowers (white)", "light mushrooms"},
	}
	// Generic "tree" often denotes individual parts of a composite crown.
	// Prefer the named standalone trees when the loaded client has them.
	trees := []string{"birch", "pine", "pear tree", "orange tree", "old tree", "cherry blossom tree", "magic tree", "oak"}
	e.Items.Each(func(t *otitems.Type) {
		if t.Flags.Has(otitems.FlagUnpassable) && e.areaObject(t) {
			if i := slices.Index(trees, strings.ToLower(t.Name)); i >= 0 {
				m.Objects["forest"] = append(m.Objects["forest"], t.EffectiveID())
				trees = slices.Delete(trees, i, i+1)
			}
		}
	})
	for key, names := range sets {
		for _, name := range names {
			if (name == "green trees" || name == "trees") && len(m.Objects[key]) >= 3 {
				continue
			}
			d := e.Brushes.Doodad(name)
			if d == nil {
				continue
			}
			n := 0
			for _, alt := range d.alts {
				for _, choice := range alt.singles {
					id := uint32(choice.item.ID)
					if n < 3 && e.areaObject(e.itemType(id)) && !slices.Contains(m.Objects[key], id) {
						m.Objects[key] = append(m.Objects[key], id)
						n++
					}
				}
			}
		}
	}
	// Named items are useful when a custom OTB has no matching doodad brush.
	extras := map[string]string{
		"barrel": "dungeon", "crate": "dungeon", "chest": "dungeon", "wooden chair": "dungeon",
		"skeleton": "cave", "stalagmite": "cave", "small stone": "cave", "stone": "mountain",
		"bush": "forest", "flowers": "forest", "mango tree": "forest", "amazonian tree": "forest",
	}
	e.Items.Each(func(t *otitems.Type) {
		name := strings.ToLower(t.Name)
		if key := extras[name]; key != "" && e.areaObject(t) {
			if !slices.Contains(m.Objects[key], t.EffectiveID()) {
				m.Objects[key] = append(m.Objects[key], t.EffectiveID())
			}
			delete(extras, name)
		}
	})
}

// Keep only real, weighted ground variants of the required collision type.
func (e *Editor) areaGrounds(brush *GroundBrush, solid bool) chanceList {
	var list chanceList
	if brush != nil {
		for i, id := range brush.items.ids {
			weight := brush.items.cumulative[i]
			if i > 0 {
				weight -= brush.items.cumulative[i-1]
			}
			if weight <= 0 && brush.items.total > 0 {
				continue
			}
			t := e.Items.Get(id)
			if t != nil && t.IsGround() && t.Flags&(otitems.FlagMeta|otitems.FlagFloorChange) == 0 && t.Flags.Has(otitems.FlagUnpassable) == solid {
				list.total += weight
				list.ids = append(list.ids, id)
				list.cumulative = append(list.cumulative, list.total)
			}
		}
	}
	return list
}

func (e *Editor) areaEntry(o RoomOptions, w, h int, rng *rand.Rand) (roomPoint, string, bool) {
	sides := []string{"south", "west", "north", "east"}
	if o.Entrance != "auto" {
		sides = []string{o.Entrance}
	} else {
		rng.Shuffle(4, func(i, j int) { sides[i], sides[j] = sides[j], sides[i] })
	}
	var fallback roomPoint
	for i, side := range sides {
		p, dx, dy := roomPoint{}, 0, 0
		switch side {
		case "north":
			p, dy = roomPoint{w / 2, 0}, -1
		case "south":
			p, dy = roomPoint{w / 2, h - 1}, 1
		case "west":
			p, dx = roomPoint{0, h / 2}, -1
		case "east":
			p, dx = roomPoint{w - 1, h / 2}, 1
		default:
			return p, "", false
		}
		if i == 0 {
			fallback = p
		}
		out, ok := o.Box.From.Add(p.x+dx, p.y+dy, 0)
		if ok && !e.blocking(e.Map.Tile(out)) {
			return p, side, true
		}
	}
	return fallback, sides[0], false
}

func (e *Editor) planArea(o RoomOptions, p RoomPlan, w, h int) (RoomPlan, error) {
	seed := uint64(o.Seed)
	a := areaMask{w: w, h: h, open: make([]bool, w*h), route: make([]bool, w*h), rng: rand.New(rand.NewPCG(seed, 31))}
	entry, side, pass := e.areaEntry(o, w, h, a.rng)
	if side == "" {
		return p, errors.New("Entrada inválida.")
	}
	p.Entrance, p.OutsideWalkable = side, pass
	scale := min(30, max(6, o.Scale))
	built := o.Layout == "dungeon"
	var doors []roomPoint
	if built {
		doors = a.rooms(scale, entry)
	} else if o.Layout == "cave" {
		a.chambers(scale, entry)
	} else if o.Layout == "mountain" && o.Peak {
		a.peak(scale)
	} else {
		a.outdoors(scale, entry, o.Layout == "forest")
	}
	// Leave room for a cliff to either side of the entrance. A one-tile
	// cut in the perimeter would put both border pieces on the passage.
	if !built {
		for i, route := range a.route {
			x, y := i%w, i/w
			if route && (x == 0 || y == 0 || x == w-1 || y == h-1) {
				for _, d := range orthogonalSteps {
					nx, ny := x+d[0], y+d[1]
					if a.inside(nx, ny) {
						a.open[ny*w+nx] = true
					}
				}
			}
		}
	}
	if !built {
		a.solidify()
	}
	a.connected(entry)
	if !built {
		a.solidify() // sealed pockets leave thin rock behind
	}

	surface, massif := e.Brushes.Ground(o.Surface), e.Brushes.Ground(o.Massif)
	floors, rocks := e.alikeOnly(e.areaGrounds(surface, false), o.Base), e.alikeOnly(e.areaGrounds(massif, true), 0)
	patch := e.Brushes.Ground(o.Patch)
	patches := e.alikeOnly(e.areaGrounds(patch, false), 0)
	if o.Patch != "" && len(patches.ids) == 0 {
		return p, errors.New("Escolha um segundo piso transitável.")
	}
	if o.Surface == "" && roomFloor(e.itemType(o.Floor)) {
		surface = e.Brushes.GroundOf(o.Floor)
	} else if len(floors.ids) == 0 {
		return p, errors.New("Escolha um terreno transitável ou um ID de piso.")
	}
	wall := e.Brushes.Wall(o.Wall)
	if built {
		if !roomFloor(e.itemType(o.Floor)) {
			return p, errors.New("Escolha um piso para as salas.")
		}
		if o.Wall != "" && (wall == nil || wall.decoration) {
			return p, ErrNoBrush
		}
		if wall == nil && !roomWall(e.itemType(o.WallItem)) {
			return p, errors.New("Escolha uma parede ou um bloco sólido.")
		}
	} else if len(rocks.ids) == 0 && (o.Massif != "" || !roomWall(e.itemType(o.WallItem))) {
		return p, errors.New("Escolha um terreno bloqueado ou um ID de bloco sólido.")
	}

	var doorAt map[int]uint32
	if built {
		doorAt = e.areaDoors(o, wall, &a, append(doors, entry))
		p.DoorID = doorAt[entry.y*w+entry.x]
	}
	if !built && len(rocks.ids) > 0 {
		e.widen(o, &a, entry, surface, massif)
	}
	second := make([]bool, w*h)
	if !built && len(patches.ids) > 0 {
		second = a.patched(o)
	}

	// Generate the full footprint first. Wall connections and terrain borders
	// must see the final neighbours, including corners on the other side of a chunk.
	p.Tiles = make([]TileSpec, w*h)
	brushes := make([]*GroundBrush, w*h)
	corners := make([]bool, w*h)
	outline := make([]bool, w*h)
	for i := range p.Tiles {
		x, y := i%w, i/w
		pos, _ := o.Box.From.Add(x, y, 0)
		tile := &p.Tiles[i]
		tile.Pos = pos
		tile.Ground = o.Floor
		if o.Surface != "" {
			tile.Ground = uint32(floors.pick(a.rng))
		}
		brushes[i] = surface
		if built {
			if a.open[i] {
				tile.Ground = o.Floor
				outline[i] = doorAt[i] != 0
			} else {
				for _, n := range neighbors8 {
					if a.free(x+n[0], y+n[1]) {
						outline[i] = true
						// The outside shows beside the wall of an outer corner.
						corners[i] = o.Surface != "" && !a.free(x-1, y) && !a.free(x+1, y) && !a.free(x, y-1) && !a.free(x, y+1)
						if !corners[i] {
							tile.Ground = o.Floor
							break
						}
					}
				}
			}
		} else if !a.open[i] {
			if len(rocks.ids) > 0 {
				tile.Ground = uint32(rocks.pick(a.rng))
				brushes[i] = massif
			} else {
				tile.Items = []uint32{o.WallItem}
			}
		} else if second[i] {
			tile.Ground = uint32(patches.pick(a.rng))
			brushes[i] = patch
		}
	}
	if built {
		for i, solid := range outline {
			if !solid {
				continue
			}
			x, y := i%w, i/w
			id := o.WallItem
			if door := doorAt[i]; door != 0 {
				id = door
			} else if wall != nil {
				mask := 0
				for _, n := range wallNeighborOffsets {
					nx, ny := x+n.dx, y+n.dy
					if a.inside(nx, ny) && outline[ny*w+nx] {
						mask |= n.bit
					}
				}
				id = uint32(wall.roomPiece(mask))
				if !roomWall(e.itemType(id)) {
					return RoomPlan{}, errors.New("Parede sem uma das junções. Troque o material.")
				}
			}
			p.Tiles[i].Items = []uint32{id}
		}
	}
	if o.BorderStyle != "off" && (built || len(rocks.ids) > 0 || len(patches.ids) > 0) {
		if built {
			for i, tile := range p.Tiles {
				brushes[i] = e.Brushes.GroundOf(tile.Ground)
			}
		}
		e.areaBorders(o, &p, brushes, &a)
	}
	// A second random stream keeps the layout stable while editing the palette.
	for i, open := range a.open {
		if !open {
			a.route[i] = true
		}
	}
	e.scatterObjects(o, &p, w, h, a.route)
	if o.Layout == "mountain" && o.DecoratePeak && len(rocks.ids) > 0 {
		scatterPeak(o, &p, brushes, massif, w, h)
	}
	return p, nil
}

func (e *Editor) areaBorders(o RoomOptions, p *RoomPlan, brushes []*GroundBrush, a *areaMask) {
	tiles := p.Tiles
	w, h := a.w, a.h
	place := func(i int) {
		t := &tiles[i]
		if len(t.Items) > 0 || (o.Layout == "dungeon" && a.open[i]) { // walls and blocks
			return
		}
		cliffs := (o.BorderStyle == "cliffs" || (o.BorderStyle == "" && o.Layout == "mountain")) && a.open[i]
		plan := e.planBorders(t.Pos, brushes[i], cliffs, func(pos otmap.Position) *GroundBrush {
			x, y := int(pos.X)-int(o.Box.From.X), int(pos.Y)-int(o.Box.From.Y)
			if x < 0 || y < 0 || x >= w || y >= h {
				if outside := e.groundBrushOf(e.Map.Tile(pos)); outside != nil {
					return outside
				}
				// Continue the nearest edge through empty space. This keeps
				// diagonal borders consistent at the end of a selection.
				x, y = min(w-1, max(0, x)), min(h-1, max(0, y))
			}
			return brushes[y*w+x]
		})
		for _, id := range e.areaBorderIDs(plan, a, i) {
			p.Borders++
			t.Items = append(t.Items, uint32(id))
		}
	}
	for i := range tiles {
		place(i)
	}
	// A border left out to keep the way free may fit once the ones around it
	// are placed.
	left := slices.Compact(a.skipped)
	a.skipped = nil
	for _, i := range left {
		if !a.route[i] && a.canBlock(i%w, i/w) {
			p.Borders -= len(tiles[i].Items)
			tiles[i].Items = nil
			place(i)
		} else {
			a.skipped = append(a.skipped, i)
		}
	}
}

// maxWidenings bounds the passes that make room for borders.
const maxWidenings = 6

// widen removes rock where a border piece that blocks the way would have to
// be left out, which shows as a square notch in the rock or shore.
func (e *Editor) widen(o RoomOptions, a *areaMask, entry roomPoint, surface, massif *GroundBrush) {
	o.BorderStyle = "cliffs" // the terrain is the same for every border style
	for range maxWidenings {
		plan := RoomPlan{Tiles: make([]TileSpec, len(a.open))}
		brushes := make([]*GroundBrush, len(a.open))
		for i, open := range a.open {
			plan.Tiles[i].Pos, _ = o.Box.From.Add(i%a.w, i/a.w, 0)
			brushes[i] = massif
			if open {
				brushes[i] = surface
			}
		}
		trial := *a
		trial.open = slices.Clone(a.open)
		trial.skipped = nil
		e.areaBorders(o, &plan, brushes, &trial)
		changed := false
		for _, i := range trial.skipped {
			for _, d := range neighbors8 {
				x, y := i%a.w+d[0], i/a.w+d[1]
				if x > 0 && y > 0 && x < a.w-1 && y < a.h-1 && !a.open[y*a.w+x] && (roomPoint{x, y}) != a.summit {
					a.open[y*a.w+x], changed = true, true
				}
			}
		}
		if !changed {
			return
		}
		a.solidify()
		a.connected(entry)
	}
}

func (e *Editor) areaBorderIDs(plan borderPlan, a *areaMask, i int) []uint16 {
	w := a.w
	ids := plan.ids[:0]
	for _, id := range plan.ids {
		item := e.Items.Get(id)
		if item == nil || item.IsGround() || item.Flags&(otitems.FlagMeta|otitems.FlagFloorChange) != 0 {
			continue
		}
		// Shallow shores and cliff faces may block movement. Give them
		// space along the banks but keep the route and narrow passes open.
		if a.open[i] && item.Flags.Has(otitems.FlagUnpassable) {
			if a.route[i] || !a.canBlock(i%w, i/w) {
				a.skipped = append(a.skipped, i)
				continue
			}
			a.open[i] = false
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *Editor) decorateExisting(o RoomOptions, w, h int) (RoomPlan, error) {
	p := RoomPlan{Tiles: make([]TileSpec, w*h)}
	keep := make([]bool, w*h)
	for i := range p.Tiles {
		pos, _ := o.Box.From.Add(i%w, i/w, 0)
		t := &p.Tiles[i]
		t.Pos = pos
		tile := e.Map.Tile(pos)
		if tile == nil {
			keep[i] = true
			continue
		}
		t.Ground = tile.Ground.ID
		for _, item := range tile.Items {
			t.Items = append(t.Items, item.ID)
		}
		keep[i] = tile.Ground.Ext != nil || len(tile.Items) > 0 || tile.Spawn() != nil || tile.SpawnNPC() != nil || len(tile.Creatures()) != 0
	}
	e.scatterObjects(o, &p, w, h, keep)
	if len(p.Additions) == 0 {
		return p, errors.New("Nenhum local livre. Selecione piso existente e escolha objetos e densidade.")
	}
	return p, nil
}

// alikeOnly leaves out the variants that do not look like the main one: a
// brush may hold light and dark grass, which in a random mix make a
// checkerboard. main 0 takes the likeliest variant.
func (e *Editor) alikeOnly(list chanceList, main uint32) chanceList {
	if e.Alike == nil || len(list.ids) == 0 {
		return list
	}
	base := list.likeliest()
	if main <= 0xFFFF && list.has(uint16(main)) {
		base = uint16(main)
	}
	var out chanceList
	for i, id := range list.ids {
		weight := list.cumulative[i]
		if i > 0 {
			weight -= list.cumulative[i-1]
		}
		if id == base || e.Alike(base, id) {
			out.total += weight
			out.ids = append(out.ids, id)
			out.cumulative = append(out.cumulative, out.total)
		}
	}
	return out
}

// areaDoors returns the door item of the openings in walls and keeps the
// tiles in front of every opening free.
func (e *Editor) areaDoors(o RoomOptions, wall *WallBrush, a *areaMask, doors []roomPoint) map[int]uint32 {
	at := map[int]uint32{}
	for _, d := range doors {
		align := wallVertical
		if a.free(d.x, d.y-1) || a.free(d.x, d.y+1) {
			align = wallHorizontal
		}
		for _, step := range orthogonalSteps {
			if x, y := d.x+step[0], d.y+step[1]; a.free(x, y) {
				a.route[y*a.w+x] = true
			}
		}
		if wall == nil || !o.Door {
			continue
		}
		if id := uint32(wall.doorFor(align, doorTypeNormal, true)); e.itemType(id) != nil {
			at[d.y*a.w+d.x] = id
		}
	}
	return at
}

// patched returns the cells of the second ground.
func (a *areaMask) patched(o RoomOptions) []bool {
	if !o.PatchPath {
		return a.spots(patchShare)
	}
	path := make([]bool, len(a.open))
	for i, route := range a.route {
		if !route {
			continue
		}
		// The trail is a line one tile wide: border pieces need two.
		for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			if x, y := i%a.w+d[0], i/a.w+d[1]; a.free(x, y) {
				path[y*a.w+x] = true
			}
		}
	}
	return path
}

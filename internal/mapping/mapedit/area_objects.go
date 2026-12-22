package mapedit

import (
	"math/rand/v2"
	"slices"

	"github.com/nekiro/ots-creator/internal/core/otitems"
)

// Blocking objects are safe only when every adjacent walkable side can
// still reach every other side around this tile. This local check preserves
// connectivity after each placement, without a map-wide flood fill per item.
func (a *areaMask) canBlock(x, y int) bool {
	// Walk around the ring twice, starting at a free cardinal neighbour.
	ring := [8]roomPoint{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}
	var free [8]bool
	start := -1
	for k, n := range ring {
		free[k] = a.free(x+n.x, y+n.y)
		if k%2 == 0 && free[k] {
			start = k
		}
	}
	if start < 0 {
		return false
	}
	var reached [8]bool
	for _, dir := range []int{1, -1} {
		for k := 0; k < 8; k++ {
			i := (start + k*dir + 8) % 8
			if !free[i] {
				break
			}
			reached[i] = true
		}
	}
	for k := 0; k < 8; k += 2 {
		if free[k] && !reached[k] {
			return false
		}
	}
	return true
}

func (e *Editor) scatterObjects(o RoomOptions, p *RoomPlan, w, h int, keep []bool) {
	if o.Density == 0 || len(o.Objects) == 0 {
		return
	}
	a := areaMask{w: w, h: h, open: make([]bool, w*h), rng: rand.New(rand.NewPCG(uint64(o.Seed), 83))}
	for i, tile := range p.Tiles {
		a.open[i] = roomFloor(e.itemType(tile.Ground))
		for _, id := range tile.Items {
			if t := e.itemType(id); t == nil || t.Flags.Has(otitems.FlagUnpassable) {
				a.open[i] = false
			}
		}
	}
	patch := a.noise(max(3, min(w, h)/5))
	theme := themes{o.Seed, o.Objects}
	indoors := o.Layout != "cave" && o.Layout != "mountain" && o.Layout != "forest" && o.Layout != "decorate"
	placed := make([]bool, w*h)
	for _, i := range a.rng.Perm(w * h) {
		x, y := i%w, i/w
		if x == 0 || y == 0 || x == w-1 || y == h-1 || !a.open[i] || (keep != nil && keep[i]) || len(p.Tiles[i].Items) > 0 {
			continue
		}
		u, v, width, _ := roomCoord(x, y, w, h, p.Entrance)
		if p.Entrance != "" && v <= 2 && u >= width/2-1 && u <= width/2+1 {
			continue
		}
		nearWall, nearItem := false, false
		for _, d := range orthogonalSteps {
			j := i + d[0] + d[1]*w
			nearItem = nearItem || placed[j]
			nearWall = nearWall || !a.open[j]
		}
		prob := float64(o.Density) * (.35 + patch[i]*1.3)
		if nearWall {
			prob *= 1.6
		}
		if nearItem {
			prob *= .3
		}
		if a.rng.Float64()*100 >= prob {
			continue
		}
		id := theme.at(x, y, a.rng.IntN(1<<16))
		t := e.itemType(id)
		// Furniture that blocks stands at the walls, out of the way.
		if !nearWall && (slices.Contains(o.Hugging, id) || (indoors && t.Flags.Has(otitems.FlagUnpassable))) {
			continue
		}
		if t.Flags.Has(otitems.FlagUnpassable) {
			if !a.canBlock(x, y) {
				continue
			}
			a.open[i] = false
		}
		placed[i] = true
		p.addDecoration(i, id)
	}
}

func (p *RoomPlan) addDecoration(i int, id uint32) {
	tile := &p.Tiles[i]
	tile.Items = append(tile.Items, id)
	p.Additions = append(p.Additions, TileSpec{Pos: tile.Pos, Items: []uint32{id}})
}

// The summit is already impassable. Scatter sparsely in its interior, using
// a separate stream so toggling it never rerolls the trail or its objects.
func scatterPeak(o RoomOptions, p *RoomPlan, brushes []*GroundBrush, massif *GroundBrush, w, h int) {
	if len(o.Objects) == 0 || o.Density == 0 {
		return
	}
	rng := rand.New(rand.NewPCG(uint64(o.Seed), 97))
	for i, brush := range brushes {
		x, y := i%w, i/w
		if brush != massif || x == 0 || y == 0 || x == w-1 || y == h-1 || len(p.Tiles[i].Items) > 0 || rng.IntN(250) >= o.Density {
			continue
		}
		clear := true
		for _, d := range neighbors8 {
			j := i + d[0] + d[1]*w
			if brushes[j] != massif || len(p.Tiles[j].Items) != 0 {
				clear = false
				break
			}
		}
		if clear {
			p.addDecoration(i, o.Objects[rng.IntN(len(o.Objects))])
		}
	}
}

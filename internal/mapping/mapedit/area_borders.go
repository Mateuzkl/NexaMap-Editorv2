package mapedit

import (
	"errors"
	"slices"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

type areaBorderEdit struct {
	pos   otmap.Position
	items []otmap.Item
}

// Only replace material borders. Foreign sprites, object attributes and
// the stack above them must survive a border-only pass unchanged.
func (e *Editor) planExistingBorders(o RoomOptions, w, h int) (RoomPlan, error) {
	p := RoomPlan{Tiles: make([]TileSpec, w*h)}
	a := areaMask{w: w, h: h, open: make([]bool, w*h), route: make([]bool, w*h)}
	skip := make([]bool, w*h)
	managed := func(id uint32) bool {
		info := e.Brushes.info[id]
		return info != nil && info.border
	}
	ground := func(pos otmap.Position) *GroundBrush { return e.groundBrushOf(e.Map.Tile(pos)) }
	for i := range p.Tiles {
		pos, _ := o.Box.From.Add(i%w, i/w, 0)
		spec := &p.Tiles[i]
		spec.Pos = pos
		tile := e.Map.Tile(pos)
		if tile == nil {
			skip[i] = true
			continue
		}
		spec.Ground = tile.Ground.ID
		skip[i] = ground(pos) == nil || tile.Ground.Ext != nil || tile.Spawn() != nil || tile.SpawnNPC() != nil || len(tile.Creatures()) != 0
		a.open[i] = roomFloor(e.itemType(spec.Ground))
		for _, item := range tile.Items {
			spec.Items = append(spec.Items, item.ID)
			if managed(item.ID) {
				if item.Ext != nil {
					skip[i] = true
				}
			} else if t := e.itemType(item.ID); t == nil || t.Flags.Has(otitems.FlagUnpassable) {
				a.open[i] = false
			}
		}
		if skip[i] {
			a.open[i] = !e.blocking(tile)
		}
	}
	for i := range p.Tiles {
		if skip[i] {
			continue
		}
		spec := &p.Tiles[i]
		pos := spec.Pos
		tile := e.Map.Tile(pos)
		optional := false
		if o.BorderStyle == "cliffs" && roomFloor(e.itemType(spec.Ground)) {
			for _, offset := range neighbors8 {
				at, ok := pos.Add(offset[0], offset[1], 0)
				if !ok {
					continue
				}
				if g := ground(at); g != nil && g.optional != nil && !roomFloor(e.itemType(e.Map.Tile(at).Ground.ID)) {
					optional = true
					break
				}
			}
		}
		plan := e.planBorders(pos, ground(pos), optional, ground)
		ids := e.areaBorderIDs(plan, &a, i)
		if len(ids) == 0 && len(plan.ids) != 0 {
			continue
		}
		items := e.restack(tile.Items, ids, managed)
		if slices.EqualFunc(items, tile.Items, func(left, right otmap.Item) bool { return left.ID == right.ID }) {
			continue
		}
		spec.Items = nil
		for j, item := range items {
			items[j] = item.Clone()
			spec.Items = append(spec.Items, item.ID)
		}
		p.borderEdits = append(p.borderEdits, areaBorderEdit{pos, items})
	}
	p.Borders = len(p.borderEdits)
	if p.Borders == 0 {
		return p, errors.New("Nenhuma borda para ajustar. Inclua os dois terrenos na seleção e confira os pincéis do cliente.")
	}
	return p, nil
}

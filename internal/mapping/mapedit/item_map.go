package mapedit

import (
	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// ItemMap gives the items of another server their ids in this one. 0, or an
// id that is not listed, leaves the item out.
type ItemMap struct {
	IDs   map[uint32]uint32
	Items *otitems.DB
}

// item returns the item with its new id; whatever a container holds is
// changed too, and is left out with it.
func (m *ItemMap) item(item otmap.Item) (otmap.Item, bool) {
	to := m.IDs[item.ID]
	if to == 0 {
		return otmap.Item{}, false
	}
	out := item.Clone()
	out.ID = to
	if out.Ext != nil && len(out.Ext.Items) > 0 {
		out.Ext.Items = m.items(out.Ext.Items)
		out.Compact()
	}
	return out, true
}

func (m *ItemMap) items(items []otmap.Item) []otmap.Item {
	var out []otmap.Item
	for _, item := range items {
		if mapped, ok := m.item(item); ok {
			out = append(out, mapped)
		}
	}
	return out
}

func (m *ItemMap) isGround(id uint32) bool {
	itemType := m.Items.Get32(id)
	return itemType != nil && itemType.IsGround()
}

// stack changes the items of a tile. A ground that becomes a common item, or
// the other way around, moves to where it belongs.
func (m *ItemMap) stack(ground otmap.Item, items []otmap.Item) (otmap.Item, []otmap.Item) {
	var newGround otmap.Item
	var newItems []otmap.Item
	place := func(item otmap.Item) {
		if newGround.ID == 0 && m.isGround(item.ID) {
			newGround = item
		} else {
			newItems = append(newItems, item)
		}
	}
	if ground.ID != 0 {
		if mapped, ok := m.item(ground); ok {
			place(mapped)
		}
	}
	for _, item := range items {
		if mapped, ok := m.item(item); ok {
			place(mapped)
		}
	}
	return newGround, newItems
}

// Convert returns a copy of the clip with the items of this server.
func (c *Clip) Convert(ids *ItemMap) *Clip {
	out := *c
	out.Tiles = make([]ClipTile, 0, len(c.Tiles))
	for _, tile := range c.Tiles {
		var ground otmap.Item
		if tile.Ground != nil {
			ground = *tile.Ground
		}
		ground, tile.Items = ids.stack(ground, tile.Items)
		tile.Ground = nil
		if ground.ID != 0 {
			tile.Ground = &ground
		}
		if !tile.empty() {
			out.Tiles = append(out.Tiles, tile)
		}
	}
	out.TotalTiles = len(out.Tiles)
	return &out
}

// CountItems counts the items of the clip by id, contents of containers
// included.
func (c *Clip) CountItems() map[uint32]int {
	counts := map[uint32]int{}
	for i := range c.Tiles {
		if ground := c.Tiles[i].Ground; ground != nil {
			countItem(counts, ground)
		}
		countItems(counts, c.Tiles[i].Items)
	}
	return counts
}

// CountMapItems counts the items of a map by id, contents of containers
// included.
func CountMapItems(source *otmap.Map) map[uint32]int {
	counts := map[uint32]int{}
	source.Each(func(_ otmap.Position, tile *otmap.Tile) {
		if tile.Ground.ID != 0 {
			countItem(counts, &tile.Ground)
		}
		countItems(counts, tile.Items)
	})
	return counts
}

func countItem(counts map[uint32]int, item *otmap.Item) {
	counts[item.ID]++
	if item.Ext != nil {
		countItems(counts, item.Ext.Items)
	}
}

func countItems(counts map[uint32]int, items []otmap.Item) {
	for i := range items {
		countItem(counts, &items[i])
	}
}

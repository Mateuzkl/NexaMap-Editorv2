package mapedit

import (
	"slices"

	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// Tools of the classic editors (RME / NexaMap v1) that v2 did not have:
// Edit › Other Options › Clear Action/Unique IDs and Selection › Remove
// Monsters. The find kinds "corpse", "wallsUponWalls" and "creature" are in
// tools.go (Find).

// ClearActionIDs removes the action id of every item (containers included)
// and returns how many items changed.
func (e *Editor) ClearActionIDs(inSelection bool) int {
	return e.clearItemIDs("Clear action ids", inSelection, func(ext *otmap.ItemExt) bool {
		if ext.ActionID == 0 {
			return false
		}
		ext.ActionID = 0
		return true
	})
}

// ClearUniqueIDs removes the unique id of every item (containers included)
// and returns how many items changed.
func (e *Editor) ClearUniqueIDs(inSelection bool) int {
	return e.clearItemIDs("Clear unique ids", inSelection, func(ext *otmap.ItemExt) bool {
		if ext.UniqueID == 0 {
			return false
		}
		ext.UniqueID = 0
		return true
	})
}

// clearItemIDs applies clear to a copy of each item's attributes; the list
// is only copied when an item of it changes.
func (e *Editor) clearItemIDs(label string, inSelection bool, clear func(ext *otmap.ItemExt) bool) int {
	cleared := 0
	e.rewriteItems(label, inSelection, func(items []otmap.Item) ([]otmap.Item, bool) {
		var rewritten []otmap.Item
		for i := range items {
			if items[i].Ext == nil {
				continue
			}
			ext := *items[i].Ext
			if !clear(&ext) {
				continue
			}
			if rewritten == nil {
				rewritten = slices.Clone(items)
			}
			// The shallow copy shares Items/Attrs with the history, which is
			// read-only; rewriteItems clones containers it rewrites.
			rewritten[i].Ext = &ext
			rewritten[i].Compact()
			cleared++
		}
		if rewritten == nil {
			return items, false
		}
		return rewritten, true
	})
	return cleared
}

// RemoveMonsters removes the monsters (not the NPCs) standing on the tiles
// and returns how many were removed. Spawn areas are kept.
func (e *Editor) RemoveMonsters(inSelection bool) int {
	tx := e.Begin("Remove monsters", 0)
	removed := 0
	e.eachTile(inSelection, func(pos otmap.Position, tile *otmap.Tile) {
		creatures := tile.Creatures()
		monsters := 0
		for _, creature := range creatures {
			if !creature.NPC {
				monsters++
			}
		}
		if monsters == 0 {
			return
		}
		editTile := tx.Edit(pos)
		editTile.Ext.Creatures = slices.DeleteFunc(slices.Clone(editTile.Ext.Creatures), func(creature otmap.Creature) bool {
			return !creature.NPC
		})
		editTile.Compact()
		removed += monsters
	})
	tx.Commit()
	return removed
}

// wallsUponWalls reports whether a tile holds more than one item of a wall
// brush (a wall drawn over another, RME's "Find Walls Upon Walls").
func (e *Editor) wallsUponWalls(tile *otmap.Tile) (otmap.Item, bool) {
	if e.Brushes == nil {
		return otmap.Item{}, false
	}
	walls := 0
	for _, item := range tile.Items {
		if wall, _ := e.Brushes.wallOf(item.ID); wall != nil {
			walls++
			if walls > 1 {
				return item, true
			}
		}
	}
	return otmap.Item{}, false
}

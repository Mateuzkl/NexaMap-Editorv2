package mapedit

import (
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func TestClearActionIDsKeepsUniqueIDsAndUndoes(t *testing.T) {
	e := testEditor(t)
	both := otmap.Item{ID: stoneID, Ext: &otmap.ItemExt{ActionID: 1000, UniqueID: 2000}}
	toolsPut(e, at(1, 1), sandID, toolsWithAction(coinID, 1001), both, toolsBag(toolsWithAction(coinID, 1002)))
	toolsPut(e, at(2, 1), sandID, otmap.Item{ID: treeID})

	if got := e.ClearActionIDs(false); got != 3 {
		t.Fatalf("ClearActionIDs = %d, want 3 (coin, stone and the coin in the bag)", got)
	}
	tile := e.Map.Tile(at(1, 1))
	if tile.Items[0].Ext != nil {
		t.Fatalf("coin keeps attributes %+v, want none: its only attribute was the action id", tile.Items[0].Ext)
	}
	if tile.Items[1].ActionID() != 0 || tile.Items[1].UniqueID() != 2000 {
		t.Fatalf("stone = aid %d uid %d, want aid 0 and the unique id kept", tile.Items[1].ActionID(), tile.Items[1].UniqueID())
	}
	if inner := tile.Items[2].Ext.Items[0]; inner.ActionID() != 0 {
		t.Fatalf("coin in the bag keeps aid %d, want 0", inner.ActionID())
	}
	if both.Ext.ActionID != 1000 {
		t.Fatal("the original item was changed in place; the history needs it untouched")
	}
	e.Undo()
	if got := e.Map.Tile(at(1, 1)).Items[0].ActionID(); got != 1001 {
		t.Fatalf("after undo the coin has aid %d, want 1001", got)
	}
}

func TestClearUniqueIDsInSelectionOnly(t *testing.T) {
	e := testEditor(t)
	toolsPut(e, at(1, 1), sandID, toolsWithUnique(coinID, 5))
	toolsPut(e, at(2, 1), sandID, toolsWithUnique(coinID, 6))
	e.SelectTiles([]otmap.Position{at(1, 1)}, false)

	if got := e.ClearUniqueIDs(true); got != 1 {
		t.Fatalf("ClearUniqueIDs(selection) = %d, want 1", got)
	}
	if e.Map.Tile(at(2, 1)).Items[0].UniqueID() != 6 {
		t.Fatal("an item outside the selection lost its unique id")
	}
}

func TestRemoveMonstersKeepsNPCs(t *testing.T) {
	e := testEditor(t)
	creaturesPut(e, at(1, 1), []otmap.Creature{{Name: "Rat"}, {Name: "Sam", NPC: true}, {Name: "Orc"}})
	creaturesPut(e, at(2, 1), []otmap.Creature{{Name: "Wolf"}})

	if got := e.RemoveMonsters(false); got != 3 {
		t.Fatalf("RemoveMonsters = %d, want 3", got)
	}
	if creatures := e.Map.Tile(at(1, 1)).Creatures(); len(creatures) != 1 || creatures[0].Name != "Sam" {
		t.Fatalf("creatures left = %+v, want only the NPC Sam", creatures)
	}
	if e.Map.Tile(at(2, 1)).Ext != nil {
		t.Fatal("a tile with no creature left keeps an empty extension")
	}
	e.Undo()
	if got := len(e.Map.Tile(at(1, 1)).Creatures()); got != 3 {
		t.Fatalf("after undo %d creatures, want 3", got)
	}
}

func TestFindV1Kinds(t *testing.T) {
	e := testEditor(t)
	e.Items.Get(coinID).Flags |= otitems.FlagCorpse
	toolsPut(e, at(1, 1), sandID, otmap.Item{ID: wallH}, otmap.Item{ID: wallV})
	e.Map.SetTile(at(2, 1), &otmap.Tile{
		Ground: otmap.Item{ID: sandID},
		Items:  []otmap.Item{{ID: wallH}},
		Ext:    &otmap.TileExt{Creatures: []otmap.Creature{{Name: "Rat"}, {Name: "Sam", NPC: true}}},
	})
	toolsPut(e, at(3, 1), sandID, otmap.Item{ID: coinID})

	if found, _ := e.Find(FindQuery{Kind: "wallsUponWalls"}); len(found) != 1 || found[0].Pos != at(1, 1) {
		t.Fatalf("Find(wallsUponWalls) = %+v, want only the tile with two walls", found)
	}
	if found, _ := e.Find(FindQuery{Kind: "corpse"}); len(found) != 1 || found[0].Pos != at(3, 1) {
		t.Fatalf("Find(corpse) = %+v, want the corpse", found)
	}
	found, _ := e.Find(FindQuery{Kind: "creature"})
	if len(found) != 2 || found[0].Detail != "monster" || found[1].Detail != "npc" {
		t.Fatalf("Find(creature) = %+v, want the monster and the NPC", found)
	}
}

func TestFirstDuplicateLongStacks(t *testing.T) {
	items := make([]otmap.Item, duplicateScanMax+4)
	for i := range items {
		items[i].ID = uint32(1000 + i)
	}
	if _, found := firstDuplicate(items); found {
		t.Fatal("found a duplicate in distinct items")
	}
	items[len(items)-1].ID = 1003
	if item, found := firstDuplicate(items); !found || item.ID != 1003 {
		t.Fatalf("firstDuplicate = %+v %v, want item 1003", item, found)
	}
	if _, found := firstDuplicate(items[:3]); found {
		t.Fatal("short distinct stack reported a duplicate")
	}
}

func creaturesPut(e *Editor, pos otmap.Position, creatures []otmap.Creature) {
	e.Map.SetTile(pos, &otmap.Tile{Ground: otmap.Item{ID: sandID}, Ext: &otmap.TileExt{Creatures: creatures}})
}

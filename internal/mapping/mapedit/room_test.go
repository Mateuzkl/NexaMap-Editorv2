package mapedit

import (
	"slices"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func selectRoom(e *Editor, w, h int) RoomOptions {
	e.SelectRect(*rect(10+w-1, 10+h-1, 10, 10), FloorsCurrent, false, false, false)
	return RoomOptions{Box: *e.SelectionBox(), Rev: e.Map.Rev, Floor: sandID, Wall: "stone wall", Layout: "room", Entrance: "auto"}
}

func TestRoomEmptySelectionAndUndo(t *testing.T) {
	e := testEditor(t)
	o := selectRoom(e, 9, 7)
	o.Door = true
	if e.SelectionCount() != 0 || e.Map.TileCount() != 0 || e.Copy() != nil {
		t.Fatal("drag created phantom tiles")
	}
	plan, err := e.PlanRoom(o)
	if err != nil || len(plan.Tiles) != 63 || plan.DoorID != doorHOpn || plan.OutsideWalkable {
		t.Fatalf("preview: door %d, %v", plan.DoorID, err)
	}
	if e.Changed() || e.Map.Rev != o.Rev || e.CanUndo() {
		t.Fatal("preview changed the map")
	}
	if n, err := e.GenerateRoom(o, false); n != 63 || err != nil {
		t.Fatalf("generate = %d, %v", n, err)
	}
	for pos, want := range map[otmap.Position]uint16{at(10, 10): wallPoleID, at(11, 10): wallH, at(10, 11): wallV, at(18, 16): wallC, at(14, 16): doorHOpn} {
		if !slices.Equal(itemIDs(e.Map.Tile(pos)), []uint16{want}) {
			t.Fatalf("%v expected %d", pos, want)
		}
	}
	if e.SelectionBox() != nil || e.Map.TileCount() != 63 {
		t.Fatal("selection or bounds")
	}
	if e.Undo() != "Generate room" || e.Map.TileCount() != 0 || e.CanUndo() {
		t.Fatal("room should undo in one step")
	}
	if e.Redo() != "Generate room" || e.Map.TileCount() != 63 {
		t.Fatal("redo")
	}
}

func TestRoomPaths(t *testing.T) {
	for _, layout := range []string{"room", "hall", "corridor"} {
		for _, size := range [][2]int{{11, 11}, {12, 13}, {19, 24}} {
			for _, side := range []string{"north", "south", "west", "east"} {
				e := testEditor(t)
				w, h := size[0], size[1]
				o := selectRoom(e, w, h)
				o.Layout, o.Entrance, o.Decoration = layout, side, treeID
				if _, err := e.GenerateRoom(o, false); err != nil {
					t.Fatal(err)
				}
				var start otmap.Position
				free, openings := 0, 0
				for y := range h {
					for x := range w {
						pos := at(10+x, 10+y)
						if e.blocking(e.Map.Tile(pos)) {
							continue
						}
						free++
						if x == 0 || y == 0 || x == w-1 || y == h-1 {
							start = pos
							openings++
						}
					}
				}
				queue := []otmap.Position{start}
				seen := map[otmap.Position]bool{start: true}
				for len(queue) > 0 {
					p := queue[0]
					queue = queue[1:]
					for _, step := range orthogonalSteps {
						next := at(int(p.X)+step[0], int(p.Y)+step[1])
						if !seen[next] && !e.blocking(e.Map.Tile(next)) {
							seen[next] = true
							queue = append(queue, next)
						}
					}
				}
				if openings != 1 || len(seen) != free {
					t.Fatalf("%s %v %s: %d entrances, reachable %d/%d", layout, size, side, openings, len(seen), free)
				}
			}
		}
	}
}

func TestRoomCarpetAndPillars(t *testing.T) {
	e := wallsEditor(t)
	c := e.Brushes.Carpet("full rug")
	if c == nil {
		t.Fatal("missing test carpet")
	}
	for _, part := range c.parts {
		for _, id := range part.ids {
			e.Items.Get(id).Flags &^= otitems.FlagUnpassable
		}
	}
	o := selectRoom(e, 15, 11)
	o.Layout, o.Carpet, o.Pillar = "hall", c.Name, treeID
	if _, err := e.GenerateRoom(o, false); err != nil {
		t.Fatal(err)
	}
	for pos, want := range map[otmap.Position]uint16{
		at(13, 12): treeID, at(21, 18): treeID,
		// RME names a piece by the directions in which the carpet continues.
		at(16, 12): fullRugBase + edgeCSE, at(17, 15): fullRugBase + edgeCenter, at(18, 18): fullRugBase + edgeCNW,
	} {
		if got := itemIDs(e.Map.Tile(pos)); !slices.Equal(got, []uint16{want}) {
			t.Fatalf("tile %v has %v, want %d", pos, got, want)
		}
	}
}

func TestRoomLocalMaterialsAndReplacement(t *testing.T) {
	e := testEditor(t)
	e.Map.SetTile(at(9, 14), &otmap.Tile{Ground: otmap.Item{ID: sandID}})
	e.Map.SetTile(at(11, 12), &otmap.Tile{Ground: otmap.Item{ID: grassB}, Items: []otmap.Item{{ID: stoneID}}, HouseID: 42, Flags: otmap.FlagPZ, Ext: &otmap.TileExt{Zones: []uint16{7}}})
	o := selectRoom(e, 7, 9)
	m := e.RoomMaterials()
	if m.Floor != grassB || !slices.Contains(m.Walls, "stone wall") {
		t.Fatalf("materials %+v", m)
	}
	o.Door = true
	p, err := e.PlanRoom(o)
	if err != nil || p.Entrance != "west" || !p.OutsideWalkable || p.DoorID != 0 || p.Replaced != 1 {
		t.Fatalf("auto entry %+v %v", p, err)
	}
	if _, err := e.GenerateRoom(o, false); err == nil || e.Map.Rev != o.Rev {
		t.Fatal("overwrote objects without confirmation")
	}
	if _, err := e.GenerateRoom(o, true); err != nil {
		t.Fatal(err)
	}
	tile := e.Map.Tile(at(11, 12))
	if tile.HouseID != 42 || tile.Flags != otmap.FlagPZ || !slices.Equal(tile.Zones(), []uint16{7}) || len(tile.Items) != 0 {
		t.Fatal("metadata changed")
	}
	if e.blocking(e.Map.Tile(at(10, 14))) || e.Map.TileCount() != 64 || e.Map.Tile(at(9, 14)).Ground.ID != sandID {
		t.Fatal("unexpected bounds or blocked entrance")
	}
	e.Undo()
	if !slices.Equal(itemIDs(e.Map.Tile(at(11, 12))), []uint16{stoneID}) || e.SelectionCount() != 1 {
		t.Fatal("original tile not restored")
	}
}

func TestRoomRejectsUnsafeRequests(t *testing.T) {
	e := testEditor(t)
	for _, size := range [][2]int{{4, 8}, {128, 129}} {
		o := selectRoom(e, size[0], size[1])
		if _, err := e.GenerateRoom(o, true); err == nil {
			t.Fatal("accepted invalid size")
		}
	}
	o := selectRoom(e, 8, 8)
	e.ClearSelection()
	if _, err := e.GenerateRoom(o, true); err == nil {
		t.Fatal("stale empty drag")
	}
	for _, mode := range []string{FloorsVisible, FloorsLower} {
		e.SelectRect(o.Box, mode, false, false, false)
		if e.SelectionBox() != nil {
			t.Fatal("multi-floor drag")
		}
	}
	o = selectRoom(e, 8, 8)
	e.SelectRect(o.Box, FloorsCurrent, true, false, false)
	if e.SelectionBox() != nil {
		t.Fatal("additive selection")
	}
	for _, tile := range []*otmap.Tile{
		{Ground: otmap.Item{ID: grassA, Ext: &otmap.ItemExt{ActionID: 1}}},
		{Items: []otmap.Item{{ID: stoneID, Ext: &otmap.ItemExt{UniqueID: 123}}}},
		{Ext: &otmap.TileExt{Creatures: []otmap.Creature{{Name: "rat"}}}},
		{Ext: &otmap.TileExt{Spawn: &otmap.Spawn{Radius: 2}}},
	} {
		e.Map.SetTile(at(16, 16), tile)
		o = selectRoom(e, 7, 7)
		if _, err := e.GenerateRoom(o, true); err == nil || e.Map.TileCount() != 1 || e.CanUndo() {
			t.Fatal("protected tile was overwritten")
		}
	}
}

func TestRoomRaw32Bit(t *testing.T) {
	db := otitems.NewDB(otitems.ModeClient, []*otitems.Type{
		{ID32: 70001, ClientID32: 70001, Flags: otitems.FlagGround, Name: "wooden floor"},
		{ID32: 70002, ClientID32: 70002, Flags: otitems.FlagUnpassable, Name: "wall"},
		{ID32: 70003, ClientID32: 70003, Name: "lamp"},
	})
	e := New(otmap.New(128, 128), db, NewBrushes(db, nil))
	o := selectRoom(e, 5, 5)
	m := e.RoomMaterials()
	o.Floor, o.Wall, o.WallItem, o.Decoration = m.Floor, "", m.WallItem, 70003
	if _, err := e.GenerateRoom(o, false); err != nil {
		t.Fatal(err)
	}
	if e.Map.Tile(at(10, 10)).Items[0].ID != 70002 || e.Map.Tile(at(11, 11)).Items[0].ID != 70003 || e.Map.Tile(at(12, 12)).Ground.ID != 70001 {
		t.Fatal("truncated room item ID")
	}
}

package mapedit

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func areaFixture(t *testing.T, layout string, w, h int) (*Editor, RoomOptions) {
	e := testEditor(t)
	o := selectRoom(e, w, h)
	o.Layout, o.Scale, o.Seed, o.Entrance = layout, 10, 49, "west"
	o.Objects, o.Density = []uint32{treeID, stoneID}, 70
	if layout == "dungeon" {
		o.Surface = "grass"
	} else {
		// Simulate a client where the shoreline itself blocks passage.
		for _, id := range []uint16{grassA, grassB} {
			e.Items.Get(id).Flags |= otitems.FlagUnpassable
		}
		for id := uint16(borderN); id <= borderDSW; id++ {
			e.Items.Get(id).Flags |= otitems.FlagUnpassable
		}
		o.Surface, o.Massif = "sand", "grass"
	}
	return e, o
}

func TestAreaSeedPreviewApplyAndUndo(t *testing.T) {
	for _, layout := range []string{"cave", "dungeon", "forest", "mountain"} {
		t.Run(layout, func(t *testing.T) {
			e, o := areaFixture(t, layout, 35, 29)
			first, err := e.PlanRoom(o)
			if err != nil || len(first.Additions) == 0 {
				t.Fatalf("no objects generated, %v", err)
			}
			o.Seed++
			different, err := e.PlanRoom(o)
			if err != nil || reflect.DeepEqual(first.Tiles, different.Tiles) {
				t.Fatalf("seed failed to vary plan, %v", err)
			}
			o.Seed--
			repeat, err := e.PlanRoom(o)
			if err != nil || !reflect.DeepEqual(first, repeat) || e.CanUndo() || e.Map.TileCount() != 0 {
				t.Fatalf("unstable or mutating preview, %v", err)
			}
			if n, err := e.GenerateRoom(o, false); err != nil || n != 35*29 || e.Map.TileCount() != n {
				t.Fatalf("apply %d, %v", n, err)
			}
			for i, spec := range first.Tiles {
				tile := e.Map.Tile(spec.Pos)
				if spec.Pos != at(10+i%35, 10+i/35) || tile == nil || spec.Ground != tile.Ground.ID || len(spec.Items) != len(tile.Items) {
					t.Fatalf("mismatch at %v", spec.Pos)
				}
				for j, id := range spec.Items {
					if id != tile.Items[j].ID {
						t.Fatalf("item mismatch at %v", spec.Pos)
					}
				}
			}
			e.Undo()
			if e.CanUndo() || e.Map.TileCount() != 0 {
				t.Fatal("expected one undo step")
			}
		})
	}
}

func TestAreaPathsWithBlockingDecorAndBorders(t *testing.T) {
	for _, layout := range []string{"cave", "dungeon", "mountain", "forest"} {
		for _, size := range [][2]int{{5, 5}, {8, 35}, {41, 16}, {34, 43}, {128, 128}} {
			w, h := size[0], size[1]
			for k, side := range []string{"west", "east", "north", "south"} {
				e, o := areaFixture(t, layout, w, h)
				o.Entrance, o.Objects, o.Density, o.Seed = side, []uint32{treeID}, 100, uint32(k+103)
				if _, err := e.GenerateRoom(o, false); err != nil {
					t.Fatal(err)
				}
				inside := func(pos otmap.Position) bool {
					tile := e.Map.Tile(pos)
					return !e.blocking(tile) && (layout != "dungeon" || tile.Ground.ID == sandID)
				}
				var start, end otmap.Position
				count := 0
				for y := range h {
					for x := range w {
						p := at(x+10, y+10)
						if inside(p) {
							count++
						}
						u, v, width, depth := roomCoord(x, y, w, h, side)
						if u == width/2 && v == 0 {
							start = p
						}
						if u == width/2 && v == depth-1 {
							end = p
						}
					}
				}
				queue := []otmap.Position{start}
				seen := map[otmap.Position]bool{start: true}
				for i := 0; i < len(queue); i++ {
					for _, d := range orthogonalSteps {
						p, ok := queue[i].Add(d[0], d[1], 0)
						if ok && !seen[p] && inside(p) {
							queue = append(queue, p)
							seen[p] = true
						}
					}
				}
				if !inside(start) || len(seen) != count || ((layout == "forest" || layout == "mountain") && !seen[end]) {
					t.Fatalf("%s %v %s reachable %d of %d", layout, size, side, len(seen), count)
				}
			}
		}
	}
}

func TestDecorateOnlyPreservesExistingTiles(t *testing.T) {
	e := testEditor(t)
	for y := 10; y < 29; y++ {
		for x := 10; x < 27; x++ {
			e.Map.SetTile(at(x, y), &otmap.Tile{Ground: otmap.Item{ID: sandID}, Flags: otmap.FlagPZ, HouseID: 4})
		}
	}
	e.Map.Tile(at(12, 12)).Items = []otmap.Item{{ID: coinID, Ext: &otmap.ItemExt{ActionID: 42}}}
	e.Map.Tile(at(12, 13)).Ext = &otmap.TileExt{Spawn: &otmap.Spawn{Radius: 2}}
	e.Map.Tile(at(12, 14)).Ext = &otmap.TileExt{Creatures: []otmap.Creature{{Name: "rat"}}}
	e.Map.Tile(at(12, 15)).Ground.Ext = &otmap.ItemExt{ActionID: 7}
	o := selectRoom(e, 23, 23)
	o.Layout, o.Seed, o.Density, o.Objects = "decorate", 123, 100, []uint32{stoneID}
	p, err := e.PlanRoom(o)
	if err != nil || p.Replaced != 0 || len(p.Additions) == 0 {
		t.Fatalf("preview: %v", err)
	}
	if n, err := e.GenerateRoom(o, false); err != nil || n != len(p.Additions) {
		t.Fatalf("apply: %d %v", n, err)
	}
	if e.Map.TileCount() != 17*19 || !slices.Equal(itemIDs(e.Map.Tile(at(12, 12))), []uint16{coinID}) || e.Map.Tile(at(12, 12)).Items[0].Ext.ActionID != 42 {
		t.Fatal("changed existing objects or filled empty space")
	}
	for y := 13; y <= 15; y++ {
		if len(e.Map.Tile(at(12, y)).Items) != 0 {
			t.Fatal("decorated a protected tile")
		}
	}
	for _, add := range p.Additions {
		tile := e.Map.Tile(add.Pos)
		if tile.Ground.ID != sandID || tile.Flags != otmap.FlagPZ || tile.HouseID != 4 || !slices.Equal(itemIDs(tile), []uint16{stoneID}) {
			t.Fatalf("unexpected edit at %v", add.Pos)
		}
	}
	e.Undo()
	for _, add := range p.Additions {
		if len(e.Map.Tile(add.Pos).Items) != 0 {
			t.Fatal("decoration survived undo")
		}
	}
}

func TestStandalonePeakAndBorderSwitch(t *testing.T) {
	e, o := areaFixture(t, "mountain", 27, 21)
	o.Peak, o.Density, o.BorderStyle = true, 0, "cliffs"
	p, err := e.PlanRoom(o)
	if err != nil || p.Borders == 0 {
		t.Fatalf("expected cliff edges, %v", err)
	}
	for i, tile := range p.Tiles {
		x, y := i%27, i/27
		if x == 13 && y == 10 && tile.Ground == sandID {
			t.Fatal("missing summit")
		}
		if (x == 0 || y == 0 || x == 26 || y == 20) && (tile.Ground != sandID || len(tile.Items) != 0) {
			t.Fatal("blocked perimeter")
		}
	}
	o.DecoratePeak, o.Density = true, 80
	decorated, err := e.PlanRoom(o)
	if err != nil {
		t.Fatal(err)
	}
	o.DecoratePeak = false
	plain, err := e.PlanRoom(o)
	if err != nil {
		t.Fatal(err)
	}
	extra := 0
	for i, tile := range decorated.Tiles {
		if !reflect.DeepEqual(tile, plain.Tiles[i]) {
			extra++
			if tile.Ground == sandID || len(plain.Tiles[i].Items) != 0 || len(tile.Items) != 1 {
				t.Fatal("summit decoration changed the trail or a border")
			}
		}
	}
	if extra == 0 {
		t.Fatal("no summit decoration")
	}
	o.Density = 0
	o.BorderStyle = "off"
	bare, err := e.PlanRoom(o)
	if err != nil || bare.Borders != 0 {
		t.Fatalf("disable borders: %v", err)
	}
	for i, tile := range bare.Tiles {
		if tile.Ground != p.Tiles[i].Ground || len(tile.Items) != 0 {
			t.Fatal("disabling borders changed the terrain")
		}
	}
}

func TestBorderOnlyPreservesObjectsAndOutside(t *testing.T) {
	e := testEditor(t)
	for x := 9; x < 21; x++ {
		for y := 9; y < 21; y++ {
			ground := uint32(sandID)
			if y < 15 {
				ground = grassA
			}
			e.Map.SetTile(at(x, y), &otmap.Tile{Ground: otmap.Item{ID: ground}, Flags: otmap.FlagPZ, HouseID: 14})
		}
	}
	marker := at(12, 15)
	e.Map.Tile(marker).Items = []otmap.Item{{ID: borderE}, {ID: foreignBorder}, {ID: stoneID, Ext: &otmap.ItemExt{ActionID: 73}}}
	e.Map.Tile(at(13, 15)).Items = []otmap.Item{{ID: borderS, Ext: &otmap.ItemExt{UniqueID: 88}}}
	e.Map.Tile(at(14, 15)).Ext = &otmap.TileExt{Spawn: &otmap.Spawn{Radius: 2}}
	o := selectRoom(e, 10, 10)
	o.Layout, o.BorderStyle = "borders", "cliffs"
	p, err := e.PlanRoom(o)
	if err != nil || p.Borders != 8 || p.Replaced != 0 || e.Map.Tile(marker).Items[0].ID != borderE {
		t.Fatalf("preview edits=%d, %v", p.Borders, err)
	}
	if n, err := e.GenerateRoom(o, false); err != nil || n != p.Borders {
		t.Fatalf("apply %d, %v", n, err)
	}
	got := e.Map.Tile(marker)
	if !slices.Equal(itemIDs(got), []uint16{borderN, foreignBorder, stoneID}) || got.Items[2].Ext.ActionID != 73 || got.Ground.ID != sandID || got.Flags != otmap.FlagPZ || got.HouseID != 14 {
		t.Fatalf("stack changed: %+v", got)
	}
	if len(e.Map.Tile(at(9, 15)).Items) != 0 || len(e.Map.Tile(at(20, 15)).Items) != 0 || len(e.Map.Tile(at(14, 15)).Items) != 0 || e.Map.Tile(at(13, 15)).Items[0].Ext.UniqueID != 88 {
		t.Fatal("edited a protected or unselected tile")
	}
	e.Undo()
	if !slices.Equal(itemIDs(e.Map.Tile(marker)), []uint16{borderE, foreignBorder, stoneID}) || e.CanUndo() {
		t.Fatal("undo did not restore original border")
	}
}

func TestAreaInvalidInputs(t *testing.T) {
	e, o := areaFixture(t, "cave", 17, 13)
	for _, change := range []func(*RoomOptions){
		func(o *RoomOptions) { o.Layout = "decorate" },
		func(o *RoomOptions) { o.Surface = "grass" },
		func(o *RoomOptions) { o.Massif = "sand" },
		func(o *RoomOptions) { o.Entrance = "other" },
		func(o *RoomOptions) { o.Density = 101 },
		func(o *RoomOptions) { o.Objects = []uint32{sandID} },
		func(o *RoomOptions) { o.Objects = []uint32{borderN} },
		func(o *RoomOptions) { o.Objects = []uint32{doorHOpn} },
		func(o *RoomOptions) { o.Objects = []uint32{99999} },
		func(o *RoomOptions) { o.Objects = slices.Repeat([]uint32{treeID}, 65) },
	} {
		bad := o
		change(&bad)
		if _, err := e.GenerateRoom(bad, true); err == nil || e.Map.TileCount() != 0 || e.CanUndo() {
			t.Fatalf("accepted unsafe request %+v", bad)
		}
	}
}

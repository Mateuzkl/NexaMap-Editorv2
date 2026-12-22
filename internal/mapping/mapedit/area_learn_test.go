package mapedit

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func portalEditor(t *testing.T) *Editor {
	e := testEditor(t)
	e.Items.Get(bagID).Kind = otitems.KindTeleport
	return e
}

func TestLearnAreasFromMap(t *testing.T) {
	e := portalEditor(t)
	for _, id := range []uint16{wallH, wallV, wallC, wallPoleID} {
		e.Items.Get(id).Flags |= otitems.FlagBlockMissile
	}
	for _, id := range []uint16{grassA, grassB} {
		e.Items.Get(id).Flags |= otitems.FlagUnpassable
	}
	e.Items.Get(stoneID).Flags = 0
	tree := e.Items.Get(treeID)
	tree.LightLevel = 5
	for y := range 12 {
		for x := range 20 {
			tile := &otmap.Tile{Ground: otmap.Item{ID: sandID}}
			switch {
			case x > 12 && x%2 == 1 && y > 1:
				tile.Ground.ID = grassA
			case y == 0:
				tile.Items = []otmap.Item{{ID: wallH}, {ID: coinID}}
			case y == 1 && x%3 == 0:
				tile.Items = []otmap.Item{{ID: treeID}}
			case y == 1 && x%3 == 1:
				tile.Items = []otmap.Item{{ID: bagID}}
			case y == 6 && x%2 == 0:
				tile.Items = []otmap.Item{{ID: stoneID}}
			}
			e.Map.SetTile(at(x+30, y+30), tile)
		}
	}
	m := e.RoomMaterials()
	kinds := map[string]AreaStyle{}
	for _, style := range m.Styles {
		kinds[style.Kind] = style
	}
	room := kinds["built"]
	if room.Floor != sandID || room.Wall != "stone wall" || !slices.Contains(room.Objects, treeID) || !slices.Contains(room.Objects, stoneID) || slices.Contains(room.Objects, coinID) {
		t.Fatalf("room style %+v", room)
	}
	shore := kinds["forest"]
	if shore.Surface != "sand" || shore.Massif != "grass" || slices.Contains(shore.Objects, treeID) || !slices.Contains(shore.Objects, stoneID) {
		t.Fatalf("shore style %+v", shore)
	}
	if m.Teleport != bagID || m.Lamp != treeID || !slices.Contains(m.Hugging, treeID) || slices.Contains(m.Hugging, stoneID) {
		t.Fatalf("teleport %d, lamp %d, hugging %v", m.Teleport, m.Lamp, m.Hugging)
	}
}

func TestTeleportRoom(t *testing.T) {
	for _, side := range []string{"west", "east", "north", "south"} {
		for _, wanted := range []int{0, 1, 4, 7} {
			e := portalEditor(t)
			o := selectRoom(e, 13, 13)
			o.Layout, o.Entrance, o.Door, o.Portals, o.Teleport, o.Lamp = "teleport", side, true, wanted, bagID, treeID
			o.Objects, o.Density = []uint32{treeID}, 100
			p, err := e.PlanRoom(o)
			if err != nil {
				t.Fatal(err)
			}
			want := wanted
			if want == 0 {
				want = 5
			}
			open := areaMask{w: 13, h: 13, open: make([]bool, 13*13)}
			var portals []int
			for i, tile := range p.Tiles {
				open.open[i] = !slices.ContainsFunc(tile.Items, func(id uint32) bool { return e.itemType(id).Flags.Has(otitems.FlagUnpassable) })
				if slices.Contains(tile.Items, bagID) {
					portals = append(portals, i)
				}
			}
			if len(portals) != want || p.Portals != want {
				t.Fatalf("%s: %d portals, want %d", side, len(portals), want)
			}
			open.connected(roomPoint{6, 6})
			for _, i := range portals {
				if !open.open[i] {
					t.Fatalf("%s: teleport %d of %d cannot be reached", side, i, want)
				}
			}
		}
	}
	e := portalEditor(t)
	o := selectRoom(e, 7, 7)
	o.Layout, o.Teleport, o.Portals = "teleport", bagID, 50
	if _, err := e.PlanRoom(o); err == nil {
		t.Fatal("accepted more teleports than fit")
	}
	o.Portals, o.Teleport = 0, stoneID
	if _, err := e.PlanRoom(o); err == nil {
		t.Fatal("accepted a stone as teleport")
	}
}

func TestRoomsShareWallsAndDoors(t *testing.T) {
	for seed := range uint64(40) {
		a := areaMask{w: 40, h: 31, open: make([]bool, 40*31), route: make([]bool, 40*31), rng: rand.New(rand.NewPCG(seed, 1))}
		entry := roomPoint{20, 30}
		doors := a.rooms(9, entry)
		if len(doors) < 2 {
			t.Fatalf("seed %d: %d doors", seed, len(doors))
		}
		count := func() (n int) {
			for _, open := range a.open {
				if open {
					n++
				}
			}
			return n
		}
		before := count()
		for _, d := range doors {
			upright := a.free(d.x, d.y-1) && a.free(d.x, d.y+1) && !a.free(d.x-1, d.y) && !a.free(d.x+1, d.y)
			level := a.free(d.x-1, d.y) && a.free(d.x+1, d.y) && !a.free(d.x, d.y-1) && !a.free(d.x, d.y+1)
			if !upright && !level {
				t.Fatalf("seed %d: door %v is not in a straight wall", seed, d)
			}
		}
		if a.connected(entry); count() != before {
			t.Fatalf("seed %d: a room has no way in", seed)
		}
	}
}

func TestSolidifyLeavesNoThinRock(t *testing.T) {
	a := areaMask{w: 30, h: 30, open: make([]bool, 900), rng: rand.New(rand.NewPCG(4, 2))}
	for i := range a.open {
		a.open[i] = a.rng.IntN(5) < 2
	}
	a.solidify()
	for y := 1; y < 29; y++ {
		for x := 1; x < 29; x++ {
			if a.free(x, y) {
				continue
			}
			if (a.free(x-1, y) && a.free(x+1, y)) || (a.free(x, y-1) && a.free(x, y+1)) {
				t.Fatalf("thin rock at %d, %d", x, y)
			}
		}
	}
}

func TestSurfaceMixesOnlyAlikeVariants(t *testing.T) {
	e := testEditor(t)
	list := e.areaGrounds(e.Brushes.Ground("grass"), false)
	if got := e.alikeOnly(list, 0); len(got.ids) != 2 {
		t.Fatalf("without looks: %v", got.ids)
	}
	e.Alike = func(a, b uint16) bool { return a == b }
	if got := e.alikeOnly(list, grassB); !slices.Equal(got.ids, []uint16{grassB}) || got.pick(rand.New(rand.NewPCG(1, 1))) != grassB {
		t.Fatalf("different looks: %v", got.ids)
	}
}

func TestPatchBordersStayOffSolidBlocks(t *testing.T) {
	for _, path := range []bool{false, true} {
		borders := 0
		for seed := range uint32(20) {
			e := testEditor(t)
			o := selectRoom(e, 30, 24)
			o.Layout, o.Seed, o.Scale, o.Entrance = "forest", seed+1, 10, "south"
			o.Surface, o.Wall, o.WallItem, o.Patch, o.PatchPath = "sand", "", treeID, "grass", path
			p, err := e.PlanRoom(o)
			if err != nil {
				t.Fatal(err)
			}
			borders += p.Borders
			for _, tile := range p.Tiles {
				if slices.Contains(tile.Items, treeID) && len(tile.Items) > 1 {
					t.Fatalf("seed %d: border on a solid block at %v: %v", o.Seed, tile.Pos, tile.Items)
				}
			}
		}
		if borders == 0 {
			t.Fatal("the second ground got no borders")
		}
	}
}

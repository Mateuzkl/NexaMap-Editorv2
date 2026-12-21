package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/mapping/mapedit"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func TestRoomPreviewApplySaveReopen(t *testing.T) {
	ms, s := mapTestService(t)
	proj, err := s.Project()
	if err != nil {
		t.Fatal(err)
	}
	block, _ := proj.Thing(thing.CategoryItem, 101)
	block.Props.Unpassable, block.Props.Unmoveable = true, true
	if err := proj.UpdateThing(block); err != nil {
		t.Fatal(err)
	}
	info, err := ms.NewMap(NewMapOptions{Width: 128, Height: 128})
	if err != nil {
		t.Fatal(err)
	}
	box := mapedit.Rect{From: otmap.Position{X: 25, Y: 28, Z: 7}, To: otmap.Position{X: 37, Y: 36, Z: 7}}
	sel := mustChange(t)(ms.SelectRect(info.ID, box, mapedit.FloorsCurrent, false, false, false))
	if sel.Info.SelectionBox == nil || *sel.Info.SelectionBox != box || sel.Info.Selection != 0 {
		t.Fatal("empty marquee lost")
	}
	m, err := ms.RoomMaterials(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	o := mapedit.RoomOptions{Box: box, Rev: sel.Info.Rev, Layout: "corridor", Floor: m.Floor, WallItem: 101, Entrance: "south"}
	p, err := ms.PreviewRoom(info.ID, o)
	if err != nil || !strings.HasPrefix(p.Image, "data:image/png;base64,iVBOR") {
		t.Fatalf("preview %v", err)
	}
	change := mustChange(t)(ms.GenerateRoom(info.ID, o, false))
	if change.Count != 117 || len(change.Chunks) != 4 || change.Info.SelectionBox != nil {
		t.Fatalf("change %+v", change)
	}
	if _, err := ms.GenerateRoom(info.ID, o, false); err == nil {
		t.Fatal("applied stale preview")
	}
	if undo := mustChange(t)(ms.Undo(info.ID)); undo.Info.Tiles != 0 {
		t.Fatal("undo")
	}
	mustChange(t)(ms.Redo(info.ID))
	path := filepath.Join(t.TempDir(), "room.otbm")
	if _, err := ms.SaveMap(info.ID, path); err != nil {
		t.Fatal(err)
	}
	ms.CloseMap(info.ID)
	reopened, err := ms.OpenMap(path, ItemIDsChoice{})
	if err != nil || reopened.Info.Tiles != 117 {
		t.Fatalf("reopen: %v", err)
	}
	tile, err := ms.Tile(reopened.Info.ID, box.From)
	if err != nil || tile.Ground == nil || tile.Ground.ID != 100 || len(tile.Items) != 1 || tile.Items[0].ID != 101 {
		t.Fatalf("corner: %+v %v", tile, err)
	}
}

package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/client"
	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/core/project"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/mapping/itemmatch"
	"github.com/nekiro/ots-creator/internal/mapping/mapedit"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// matchClient makes a client whose items, from 100 on, are filled with one
// color each. Items of the color ground are grounds, of the color chest
// containers.
const (
	colorGround = 10
	colorChest  = 50
	colorCoin   = 90
	colorOnlyA  = 200
)

func matchClient(t *testing.T, name string, colors ...byte) *project.Project {
	t.Helper()
	proj := project.New(client.FindByValue(1098)[0], client.Features{})
	for range len(colors) - 1 {
		if _, err := proj.AddThing(thing.CategoryItem); err != nil {
			t.Fatal(err)
		}
	}
	for i, color := range colors {
		pixels := make([]byte, 32*32*4)
		for p := 0; p < len(pixels); p += 4 {
			pixels[p], pixels[p+1], pixels[p+2], pixels[p+3] = color, 255-color, color/2, 255
		}
		sprites, err := proj.AddSprites([][]byte{pixels})
		if err != nil {
			t.Fatal(err)
		}
		object, _ := proj.Thing(thing.CategoryItem, uint32(100+i))
		object.FrameGroups[0].Sprites[0] = sprites[0]
		object.Props.Ground = color == colorGround
		object.Props.Container = color == colorChest
		if err := proj.UpdateThing(object); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if err := proj.Compile(project.CompileOptions{DatPath: filepath.Join(dir, name+".dat"), SprPath: filepath.Join(dir, name+".spr")}); err != nil {
		t.Fatal(err)
	}
	return proj
}

func matchService(t *testing.T, proj *project.Project) (*MapService, *Session) {
	t.Helper()
	session := NewSession(nil)
	session.Set(proj)
	return NewMapService(session, NewMapStore(filepath.Join(t.TempDir(), "mapeditor.json"))), session
}

func newClientMap(t *testing.T, ms *MapService) int {
	t.Helper()
	info, err := ms.NewMap(NewMapOptions{Width: 128, Height: 128, ItemIDs: ItemIDsChoice{Mode: otitems.ModeClient}})
	if err != nil {
		t.Fatal(err)
	}
	return info.ID
}

func drawRaw(t *testing.T, ms *MapService, id int, item uint32, pos otmap.Position) {
	t.Helper()
	mustChange(t)(ms.Draw(id, mapedit.DrawRequest{Kind: mapedit.KindRaw, Item: item, Points: []otmap.Position{pos}}))
}

func planRow(t *testing.T, plan MatchPlan, id uint32) MatchItem {
	t.Helper()
	i := slices.IndexFunc(plan.Items, func(row MatchItem) bool { return row.ID == id })
	if i < 0 {
		t.Fatalf("no row for item %d in %+v", id, plan.Items)
	}
	return plan.Items[i]
}

// drawForeign draws ground 100, chest 101 with a coin 102 inside, and the
// item 103 only client A has.
func drawForeign(t *testing.T, ms *MapService, id int, pos otmap.Position) {
	t.Helper()
	drawRaw(t, ms, id, 100, pos)
	drawRaw(t, ms, id, 101, pos)
	chest := mapedit.ItemRef{Pos: pos, Index: 0}
	mustChange(t)(ms.UpdateItem(id, chest, mapedit.ItemPatch{ActionID: ptr(uint16(777))}))
	mustChange(t)(ms.AddToContainer(id, chest, 102))
	drawRaw(t, ms, id, 103, pos)
}

func checkConverted(t *testing.T, tile TileInfo) {
	t.Helper()
	// In client B the ground is 102, the chest 100, the coin 101.
	if tile.Ground == nil || tile.Ground.ID != 102 || len(tile.Items) != 1 || tile.Items[0].ID != 100 {
		t.Fatalf("tile = %+v, want ground 102 and chest 100", tile)
	}
	chest := tile.Items[0]
	if chest.Ext == nil || chest.Ext.ActionID != 777 || len(chest.Contents) != 1 || chest.Contents[0].ID != 101 {
		t.Fatalf("chest = %+v, want action id 777 with item 101 inside", chest)
	}
}

func TestPasteFromAnotherServer(t *testing.T) {
	clientA := matchClient(t, "a", colorGround, colorChest, colorCoin, colorOnlyA)
	clientB := matchClient(t, "b", colorChest, colorCoin, colorGround)
	ms, session := matchService(t, clientA)
	source := newClientMap(t, ms)
	from, to := otmap.Position{X: 20, Y: 20, Z: 7}, otmap.Position{X: 40, Y: 40, Z: 7}
	drawForeign(t, ms, source, from)
	mustChange(t)(ms.SelectRect(source, mapedit.Rect{From: from, To: from}, mapedit.FloorsCurrent, false, false, false))
	if _, err := ms.Copy(source); err != nil {
		t.Fatal(err)
	}
	if state, err := ms.ClipboardState(source); err != nil || state != ClipboardReady {
		t.Fatalf("state = %v, %v; want ready", state, err)
	}

	session.Set(clientB)
	ms.forgetClient()
	// Set runs it in the background too.
	ms.mu.Lock()
	kept := ms.clipboardData
	ms.mu.Unlock()
	if kept != nil {
		t.Fatal("the clipboard keeps the closed client in memory")
	}
	target := newClientMap(t, ms)
	if state, err := ms.ClipboardState(target); err != nil || state != ClipboardMatch {
		t.Fatalf("state = %v, %v; want match", state, err)
	}
	if _, err := ms.Paste(target, to); err != errClipboardItems {
		t.Fatalf("Paste = %v, want the items to be matched first", err)
	}
	plan, err := ms.MatchClipboard(target)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uint32]uint32{100: 102, 101: 100, 102: 101} {
		if row := planRow(t, plan, id); row.State != itemmatch.StateChanged || row.To != want || row.Image == "" || row.Count != 1 {
			t.Errorf("row of %d = %+v, want changed to %d", id, row, want)
		}
	}
	if row := planRow(t, plan, 103); row.State != itemmatch.StateMissing || plan.Items[0].ID != 103 {
		t.Errorf("row of 103 = %+v, want it missing and first", row)
	}
	if _, err := ms.ApplyClipboardMatch(target, plan.Token, nil); err == nil {
		t.Fatal("applied although an item has no choice")
	}
	if _, err := ms.ApplyClipboardMatch(target, plan.Token, []MatchChoice{{ID: 103, To: 999}}); err == nil {
		t.Fatal("applied an item that does not exist")
	}
	if warning, err := ms.ApplyClipboardMatch(target, plan.Token, []MatchChoice{{ID: 103}}); err != nil || warning != "" {
		t.Fatalf("apply = %q, %v", warning, err)
	}
	mustChange(t)(ms.Paste(target, to))
	tile, err := ms.Tile(target, to)
	if err != nil {
		t.Fatal(err)
	}
	checkConverted(t, tile)

	// The choice is remembered, and copying in this map starts over.
	if plan, err = ms.MatchClipboard(target); err != nil || !planRow(t, plan, 103).Remembered {
		t.Fatalf("plan = %+v, %v; want the choice remembered", plan, err)
	}
	ms.CancelMatch(plan.Token)
	if ms.match != nil {
		t.Fatal("a canceled plan is kept")
	}
	if _, err := ms.ApplyClipboardMatch(target, plan.Token, nil); err != errMatchGone {
		t.Fatalf("apply after cancel = %v", err)
	}
	mustChange(t)(ms.SelectRect(target, mapedit.Rect{From: to, To: to}, mapedit.FloorsCurrent, false, false, false))
	if _, err := ms.Copy(target); err != nil {
		t.Fatal(err)
	}
	if clip, err := ms.ClipboardPreview(target, 10); err != nil || clip.TotalTiles != 1 || clip.Tiles[0].Ground.ID != 102 {
		t.Fatalf("preview = %+v, %v", clip, err)
	}
}

func TestImportFromAnotherServer(t *testing.T) {
	clientA := matchClient(t, "a", colorGround, colorChest, colorCoin, colorOnlyA)
	clientB := matchClient(t, "b", colorChest, colorCoin, colorGround)
	msA, _ := matchService(t, clientA)
	source := newClientMap(t, msA)
	pos := otmap.Position{X: 20, Y: 20, Z: 7}
	drawForeign(t, msA, source, pos)
	drawRaw(t, msA, source, 100, otmap.Position{X: 2, Y: 20, Z: 7})
	path := filepath.Join(t.TempDir(), "foreign.otbm")
	mustChange(t)(msA.SaveMap(source, path))

	ms, _ := matchService(t, clientB)
	target := newClientMap(t, ms)
	info := clientA.Info()
	request := OpenRequest{DatPath: info.DatPath, SprPath: info.SprPath, Version: &info.Version, Features: info.Features}
	plan, err := ms.MatchImport(target, path, ImportSource{Client: request})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ms.ApplyClipboardMatch(target, plan.Token, []MatchChoice{{ID: 103}}); err != errMatchGone {
		t.Fatalf("an import applied to the clipboard = %v", err)
	}
	change := mustChange(t)(ms.ApplyImportMatch(target, plan.Token, []MatchChoice{{ID: 103}}, mapedit.ImportOptions{DX: -5}))
	// The tile at x 2 does not fit: the rest is imported and the plan is done.
	if change.Count != 1 || !change.Info.CanUndo || !slices.Contains(change.Warnings, mapedit.ErrTilesSkipped.Error()) {
		t.Fatalf("change = %+v", change)
	}
	tile, err := ms.Tile(target, otmap.Position{X: 15, Y: 20, Z: 7})
	if err != nil {
		t.Fatal(err)
	}
	checkConverted(t, tile)
	if ms.match != nil {
		t.Fatal("the imported map is kept in memory")
	}
}

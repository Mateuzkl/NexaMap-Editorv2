package app

import (
	"strings"
	"testing"

	"github.com/nekiro/ots-creator/internal/mapping/materials"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

func creatureData(scanned ...*materials.CreatureType) *mapData {
	data := &mapData{materials: materials.New(), scanned: scanned, creatures: map[string]*materials.CreatureType{}}
	for _, creature := range data.allCreatures() {
		data.creatures[strings.ToLower(creature.Name)] = creature
	}
	return data
}

func TestOutfitWithoutLookTakesTheBuiltinOne(t *testing.T) {
	data := creatureData(
		&materials.CreatureType{Name: "Rat"},
		&materials.CreatureType{Name: "Custom Boss", Outfit: materials.Outfit{LookType: 1500}},
		&materials.CreatureType{Name: "Custom Shade"},
	)
	if outfit, known := data.outfit("RAT"); !known || outfit.LookType != 21 {
		t.Errorf("rat = %+v, %v, want the builtin outfit", outfit, known)
	}
	if outfit, _ := data.outfit("custom boss"); outfit.LookType != 1500 {
		t.Errorf("custom boss = %+v", outfit)
	}
	if outfit, known := data.outfit("Custom Shade"); !known || outfit.Visible() {
		t.Errorf("custom shade = %+v, %v, want known without a look", outfit, known)
	}
}

func TestCreatureWarnings(t *testing.T) {
	gameMap := otmap.New(64, 64)
	put := func(x uint16, names ...string) {
		tile := &otmap.Tile{Ext: &otmap.TileExt{}}
		for _, name := range names {
			tile.Ext.Creatures = append(tile.Ext.Creatures, otmap.Creature{Name: name})
		}
		gameMap.SetTile(otmap.Position{X: x, Y: 1, Z: 7}, tile)
	}
	data := creatureData(&materials.CreatureType{Name: "Custom Boss", Outfit: materials.Outfit{LookType: 1500}})
	put(1, "Rat", "custom boss")
	if warnings := data.creatureWarnings(gameMap); warnings != nil {
		t.Fatalf("warnings %q for known creatures", warnings)
	}
	put(2, "Zz F", "Zz A", "zz a", "Zz B")
	put(3, "Zz C", "Zz D", "Zz E", "Zz A")
	warnings := data.creatureWarnings(gameMap)
	if len(warnings) != 1 || !strings.HasPrefix(warnings[0], "6 creatures") || !strings.Contains(warnings[0], "(Zz A, Zz B, Zz C, Zz D, Zz E, ...)") || strings.Contains(warnings[0], "Zz F") {
		t.Fatalf("warnings = %q", warnings)
	}
}

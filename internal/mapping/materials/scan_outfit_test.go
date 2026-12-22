package materials

import (
	"strings"
	"testing"
)

func scanByName(t *testing.T, files map[string]string) map[string]*CreatureType {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	found, err := ScanCreatures(dir)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*CreatureType{}
	for _, creature := range found {
		if byName[creature.Name] != nil {
			t.Fatalf("%s found twice", creature.Name)
		}
		byName[creature.Name] = creature
	}
	return byName
}

func TestScanLuaOutfitForms(t *testing.T) {
	found := scanByName(t, map[string]string{
		"npc/reset.lua": "local npcType = assert(Game.createNpcType(\"Reset\"))\nnpcType:outfit({lookType = 16})\n",
		// The call only repeats the table with variables.
		"npc/trader.lua": "local definition = {\n\tkey = \"Trader\",\n\tlook = { type = 451, addons = 2 }\n}\nlocal npcType = Game.createNpcType(definition.key)\n" +
			"npcType:outfit({lookType=definition.look.type or 0, lookHead=definition.look.head or 0})\n",
		"monster/variables_first.lua": "local mType = Game.createMonsterType(\"Early\")\nmType:outfit({lookType=row.look.type or 0})\nlocal row = { look = { type = 9 } }\n",
		"monster/quote.lua":           "local mType = Game.createMonsterType(\"Mooh'Tah Master\")\nmonster.outfit = { lookType = 29 }\n",
		"monster/comment.lua":         "local mType = Game.createMonsterType(\"Old\")\n-- monster.outfit = { lookType = 1 }\n--[[ monster.outfit = { lookType = 2 } ]]\nmonster.outfit = {\n\tlookType = 3, -- was lookType = 4\n}\n",
		"monster/dummy.lua":           "local mType = Game.createMonsterType(\"Dummy\")\nmonster.outfit = {lookTypeEx = 1551}\n",
		"monster/wide.lua":            "local mType = Game.createMonsterType(\"Wide\")\nmonster.outfit = {lookType = 65557}\n",
		"monster/mount.lua":           "local mType = Game.createMonsterType(\"Rider\")\nmonster.outfit = {lookType = 5, lookMount = 6, lookMountHead = 7, lookMountFeet = 8}\n",
	})
	want := map[string]Outfit{
		"Reset": {LookType: 16}, "Trader": {LookType: 451, Addons: 2}, "Early": {LookType: 9},
		"Mooh'Tah Master": {LookType: 29}, "Old": {LookType: 3}, "Dummy": {LookItem: 1551}, "Wide": {},
		"Rider": {LookType: 5, Mount: 6, MountHead: 7, MountFeet: 8},
	}
	for name, outfit := range want {
		if got := found[name]; got == nil || got.Outfit != outfit {
			t.Errorf("%s = %+v, want %+v", name, got, outfit)
		}
	}
	if !found["Reset"].NPC || found["Old"].NPC {
		t.Error("npc and monster mixed up")
	}
}

func TestScanSeveralLuaCreaturesInAFile(t *testing.T) {
	found := scanByName(t, map[string]string{
		"monster/pack.lua": "local a = Game.createMonsterType(\"Alpha\")\na:outfit({lookType = 10})\n" +
			"local b = Game.createMonsterType(\"Beta\")\n" +
			"local c = Game.createNpcType('Gamma')\nc:outfit({lookType = 12})\n",
	})
	if len(found) != 3 || found["Alpha"].Outfit.LookType != 10 || found["Gamma"].Outfit.LookType != 12 || !found["Gamma"].NPC {
		t.Fatalf("found %+v", found)
	}
	// Beta sets no outfit: it must not wear another creature's.
	if found["Beta"].Outfit.Visible() {
		t.Fatalf("beta = %+v", found["Beta"])
	}
}

func TestScanXMLOutfitForms(t *testing.T) {
	license := "<!-- " + strings.Repeat("x", 1500) + " -->"
	found := scanByName(t, map[string]string{
		"npc/Old Sam.xml":     `<npc name="Sam"><look type="131" addon="2"/></npc>`,
		"npc/Sam.xml":         `<npc name="Sam"><look type="140"/></npc>`,
		"monster/golem.xml":   `<monster name="Golem"><look item="1234"/></monster>`,
		"monster/chest.xml":   `<monster name="Chest"><look lookex="1235"/></monster>`,
		"monster/license.xml": `<?xml version="1.0"?>` + license + `<monster name="Licensed"><look type="7" mount="8" mounthead="9"/></monster>`,
		"a/twice.xml":         `<monster name="Twice"/>`,
		"b/twice.xml":         `<monster name="twice"><look type="50"/></monster>`,
	})
	want := map[string]Outfit{
		// The file name is what maps spawn: "Sam" is Sam.xml.
		"Old Sam": {LookType: 131, Addons: 2}, "Sam": {LookType: 140},
		"Golem": {LookItem: 1234}, "Chest": {LookItem: 1235},
		"Licensed": {LookType: 7, Mount: 8, MountHead: 9}, "Twice": {LookType: 50},
	}
	if len(found) != len(want) {
		t.Errorf("found %d creatures, want %d", len(found), len(want))
	}
	for name, outfit := range want {
		if got := found[name]; got == nil || got.Outfit != outfit {
			t.Errorf("%s = %+v, want %+v", name, got, outfit)
		}
	}
}

func TestScanLuaOutfitOfTheRegisteredTable(t *testing.T) {
	found := scanByName(t, map[string]string{
		// The tables are filled before the creatures are created.
		"monster/before.lua": "local alpha = {}\nalpha.outfit = {lookType = 21}\n" +
			"local a = Game.createMonsterType(\"Alpha\")\na:register(alpha)\n" +
			"local beta = {}\nbeta.outfit = {lookType = 22}\n" +
			"local b = Game.createMonsterType(\"Beta\")\nb:register(beta)\n",
		// One name used again for every creature.
		"monster/again.lua": "local mType = Game.createMonsterType(\"One\")\nlocal monster = {}\nmonster.outfit = {lookType = 31}\nmType:register(monster)\n" +
			"mType = Game.createMonsterType(\"Two\")\nmonster = {}\nmonster.outfit = {lookType = 32}\nmType:register(monster)\n",
	})
	for name, look := range map[string]uint16{"Alpha": 21, "Beta": 22, "One": 31, "Two": 32} {
		if got := found[name]; got == nil || got.Outfit.LookType != look {
			t.Errorf("%s = %+v, want look %d", name, got, look)
		}
	}
}

func TestScanLuaLongStringsAreNotComments(t *testing.T) {
	found := scanByName(t, map[string]string{
		"monster/long.lua": "local mType = Game.createMonsterType(\"Long\")\nlocal note = [[--]]; monster.outfit = {lookType = 21}\n" +
			"--[=[ monster.outfit = {lookType = 1} ]=]\nmType:register(monster)\n",
	})
	if got := found["Long"]; got == nil || got.Outfit.LookType != 21 {
		t.Fatalf("Long = %+v, want look 21", got)
	}
}

func TestScanXMLAddonList(t *testing.T) {
	found := scanByName(t, map[string]string{
		"monster/list.xml": `<monster name="List"><look type="5" addons="1,3"/></monster>`,
		"monster/mask.xml": `<monster name="Mask"><look type="5" addon="3"/></monster>`,
	})
	if found["List"].Outfit.Addons != 5 || found["Mask"].Outfit.Addons != 3 {
		t.Fatalf("addons %d and %d, want 5 and 3", found["List"].Outfit.Addons, found["Mask"].Outfit.Addons)
	}
}

func TestScanLuaNewTableDropsTheOldOutfit(t *testing.T) {
	found := scanByName(t, map[string]string{
		"monster/reused.lua": "local mType = Game.createMonsterType(\"First\")\nlocal monster = {}\nmonster.outfit = {lookType = 41}\nmType:register(monster)\n" +
			"mType = Game.createMonsterType(\"Second\")\nmonster = {}\nmType:register(monster)\n",
	})
	if found["First"].Outfit.LookType != 41 || found["Second"].Outfit.Visible() {
		t.Fatalf("First %+v, Second %+v: want 41 and none", found["First"].Outfit, found["Second"].Outfit)
	}
}

func TestScanLuaOutfitOfAnotherTableIsNotTaken(t *testing.T) {
	found := scanByName(t, map[string]string{
		"monster/after.lua": "local alpha = {}\nlocal a = Game.createMonsterType(\"Alpha\")\na:register(alpha)\n" +
			"local beta = {}\nbeta.outfit = {lookType = 22}\nlocal b = Game.createMonsterType(\"Beta\")\nb:register(beta)\n",
		"monster/between.lua": "local gamma, delta = {}, {}\nlocal c = Game.createMonsterType(\"Gamma\")\ndelta.outfit = {lookType = 24}\nc:register(gamma)\n" +
			"local d = Game.createMonsterType(\"Delta\")\nd:register(delta)\n",
	})
	for name, look := range map[string]uint16{"Alpha": 0, "Beta": 22, "Gamma": 0, "Delta": 24} {
		if got := found[name]; got == nil || got.Outfit.LookType != look {
			t.Errorf("%s = %+v, want look %d", name, got, look)
		}
	}
}

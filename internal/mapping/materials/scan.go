package materials

import (
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nekiro/ots-creator/internal/formats/xmltree"

	"github.com/nekiro/ots-creator/internal/core/otitems"
)

const (
	maxScanFiles    = 50000
	maxScanFileSize = 2 << 20
	// xmlSniffBytes is how much of an XML file is checked for a creature
	// root before parsing it.
	// Files may start with a long license or author comment.
	xmlSniffBytes = 4096
)

var (
	reMonsterType = regexp.MustCompile(`Game\.createMonsterType\(\s*` + luaString)
	reNpcType     = regexp.MustCompile(`Game\.createNpcType\(\s*` + luaString)
	reNpcVar      = regexp.MustCompile(`(?:internalNpcName|npcName)\s*=\s*` + luaString)
	reNpcConfig   = regexp.MustCompile(`npcConfig\.name\s*=\s*` + luaString)
	reTableName   = regexp.MustCompile(`(?m)^\s*(?:key|name)\s*=\s*` + luaString)
	// reOutfit finds outfit tables: monster.outfit = {..}, look = {..} and
	// mType:outfit({..}).
	reOutfit   = regexp.MustCompile(`(?s)\b(?:outfit|look)\s*(?:=|\()\s*\{(.*?)\}`)
	reKeyValue = regexp.MustCompile(`(\w+)\s*=\s*(\d+)`)
	// reLuaToken finds comments, and strings so that a "--" inside one is
	// not taken for a comment.
	reLuaToken = regexp.MustCompile(`(?s)--\[\[.*?\]\]|--\[=\[.*?\]=\]|--[^\n]*|\[\[.*?\]\]|\[=\[.*?\]=\]|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'`)
	// reOwnedOutfit finds the outfit of a named table: alpha.outfit = {..}.
	reOwnedOutfit = regexp.MustCompile(`(?s)\b(\w+)\s*[.:]\s*(?:outfit|look)\s*(?:=|\()\s*\{(.*?)\}`)
	// reLuaRegister finds the table a creature is registered with.
	reLuaRegister = regexp.MustCompile(`:\s*register\s*\(\s*(\w+)\s*\)`)
)

// luaString matches a quoted string; the other quote may be in it
// ("Mooh'Tah Master"). See quoted.
const luaString = `(?:"([^"\n]+)"|'([^'\n]+)')`

// quoted returns the text of the luaString that ends a pattern.
func quoted(match []string) string { return match[len(match)-2] + match[len(match)-1] }

var ignoredCreatureDirs = map[string]bool{
	"node_modules":    true,
	"vcpkg_installed": true,
	"vcpkg":           true,
	"build":           true,
	"dist":            true,
	"cmake":           true,
	"src":             true,
	"source":          true,
	"sources":         true,
	"obj":             true,
	"bin":             true,
	"cache":           true,
	"backup":          true,
	"backups":         true,
	"world":           true,
	"world-dbu":       true,
	"logs":            true,
	"log":             true,
	"actions":         true,
	"movements":       true,
	"talkactions":     true,
	"spells":          true,
	"weapons":         true,
	"creaturescripts": true,
	"globalevents":    true,
	"chatchannels":    true,
	"events":          true,
	"lib":             true,
	"libs":            true,
	"items":           true,
	"migrations":      true,
	"raids":           true,
	"xml":             true,
	"schemas":         true,
	"modules":         true,
	"mods":            true,
	"layouts":         true,
	"things":          true,
	"assets":          true,
	"android":         true,
	"browser":         true,
	"tools":           true,
	"docs":            true,
	"tests":           true,
}

// ScanCreatures finds monsters and NPCs in a server data folder: TFS XML
// (monster/*.xml, npc/*.xml) and Lua scripts (revscripts). A registry
// (monsters.xml, npcs.xml) names its creatures itself, as the server does:
// a file may hold another name than the one the map spawns.
func ScanCreatures(dir string) ([]*CreatureType, error) {
	var out []*CreatureType
	seen := map[string]*CreatureType{}
	add := func(creature *CreatureType) {
		key := strings.ToLower(creature.Name)
		if creature.Name == "" {
			return
		}
		if known := seen[key]; known != nil {
			// The first definition wins, unless only a later one has a look.
			if !known.Outfit.Visible() {
				known.Outfit = creature.Outfit
			}
			return
		}
		seen[key] = creature
		out = append(out, creature)
	}
	// npcNames are the names inside npc files called otherwise.
	var npcNames []*CreatureType
	// xmlFiles holds the creature of each xml file by its cleaned lower case
	// path, for the registries resolved after the walk.
	xmlFiles := map[string]*CreatureType{}
	var registries []string
	fileCount := 0
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries are skipped
		}
		if entry.IsDir() {
			name := strings.ToLower(entry.Name())
			if path != dir && (strings.HasPrefix(name, ".") || ignoredCreatureDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		fileCount++
		if fileCount > maxScanFiles {
			return filepath.SkipAll
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".xml" && ext != ".lua" {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() > maxScanFileSize {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if ext == ".xml" {
			if isCreatureList(data) {
				if list, err := ParseRMECreatures(data); err == nil {
					for _, creature := range list {
						add(creature)
					}
				}
			} else if isCreatureRegistry(data) {
				registries = append(registries, path)
			} else if creature := xmlCreature(data); creature != nil {
				xmlFiles[strings.ToLower(filepath.Clean(path))] = creature
				// Servers load an npc by its file name, which is the name
				// maps spawn it with.
				file := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
				if creature.NPC && !strings.EqualFold(creature.Name, file) {
					byFile := *creature
					byFile.Name = file
					add(&byFile)
					npcNames = append(npcNames, creature)
				} else {
					add(creature)
				}
			}
			return nil
		}
		for _, creature := range luaCreatures(string(data)) {
			add(creature)
		}
		return nil
	})
	for _, creature := range npcNames {
		add(creature)
	}
	for _, registry := range registries {
		for _, creature := range registryCreatures(registry, xmlFiles) {
			add(creature)
		}
	}
	slices.SortFunc(out, func(left, right *CreatureType) int {
		return strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})
	return out, err
}

func isCreatureList(data []byte) bool {
	head := strings.ToLower(string(data[:min(len(data), xmlSniffBytes)]))
	return strings.Contains(head, "<creatures")
}

func isCreatureRegistry(data []byte) bool {
	head := strings.ToLower(string(data[:min(len(data), xmlSniffBytes)]))
	return strings.Contains(head, "<monsters") || strings.Contains(head, "<npcs")
}

func registryCreatures(path string, xmlFiles map[string]*CreatureType) []*CreatureType {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	root, err := xmltree.Parse(data)
	if err != nil || (root.Name != "monsters" && root.Name != "npcs") {
		return nil
	}
	var out []*CreatureType
	for _, node := range root.Children {
		name, file := node.Str("name"), node.Str("file")
		if name == "" || file == "" {
			continue
		}
		creature := xmlFiles[strings.ToLower(filepath.Clean(filepath.Join(filepath.Dir(path), file)))]
		if creature == nil || strings.EqualFold(creature.Name, name) {
			continue
		}
		registered := *creature
		registered.Name = name
		out = append(out, &registered)
	}
	return out
}

func xmlCreature(data []byte) *CreatureType {
	// Cheap check before parsing every xml file of a server.
	head := strings.ToLower(string(data[:min(len(data), xmlSniffBytes)]))
	if !strings.Contains(head, "<monster") && !strings.Contains(head, "<npc") {
		return nil
	}
	root, err := xmltree.Parse(data)
	if err != nil || (root.Name != "monster" && root.Name != "npc") || root.Str("name") == "" {
		return nil
	}
	creature := &CreatureType{Name: root.Str("name"), NPC: root.Name == "npc"}
	for _, node := range root.Children {
		if node.Name != "look" {
			continue
		}
		creature.Outfit = Outfit{
			LookType: node.U16("type"), Head: uint8(node.Int("head")), Body: uint8(node.Int("body")),
			Legs: uint8(node.Int("legs")), Feet: uint8(node.Int("feet")),
			Addons:    lookAddons(node.Str("addons")) | lookAddons(node.Str("addon")),
			Mount:     node.U16("mount"),
			MountHead: uint8(node.Int("mounthead")), MountBody: uint8(node.Int("mountbody")),
			MountLegs: uint8(node.Int("mountlegs")), MountFeet: uint8(node.Int("mountfeet")),
		}
		for _, key := range []string{"typeex", "item", "lookex"} {
			if creature.Outfit.LookItem == 0 {
				creature.Outfit.LookItem = node.U16(key)
			}
		}
	}
	return creature
}

func luaCreatures(script string) []*CreatureType {
	if !strings.Contains(script, "createMonsterType") && !strings.Contains(script, "createNpcType") && !strings.Contains(script, "npcConfig") {
		return nil
	}
	script = withoutLuaComments(script)
	if several := luaCreatureCalls(script); len(several) > 1 {
		return several
	}
	if strings.Contains(script, "createMonsterType") {
		for _, pattern := range []*regexp.Regexp{reMonsterType, reTableName} {
			if match := pattern.FindStringSubmatch(script); match != nil {
				return []*CreatureType{{Name: quoted(match), Outfit: luaOutfit(script)}}
			}
		}
	}
	if !strings.Contains(script, "createNpcType") && !strings.Contains(script, "npcConfig") {
		return nil
	}
	for _, pattern := range []*regexp.Regexp{reNpcType, reNpcVar, reNpcConfig, reTableName} {
		if match := pattern.FindStringSubmatch(script); match != nil {
			return []*CreatureType{{Name: quoted(match), NPC: true, Outfit: luaOutfit(script)}}
		}
	}
	return nil
}

// luaCreatureCalls returns the creatures a script creates by name, each
// with the outfit of the table it is registered with, or else the one set
// between its creation and the next one.
func luaCreatureCalls(script string) []*CreatureType {
	type call struct {
		start int
		*CreatureType
	}
	var calls []call
	for _, pattern := range []*regexp.Regexp{reMonsterType, reNpcType} {
		for _, at := range pattern.FindAllStringIndex(script, -1) {
			name := quoted(pattern.FindStringSubmatch(script[at[0]:at[1]]))
			calls = append(calls, call{at[0], &CreatureType{Name: name, NPC: pattern == reNpcType}})
		}
	}
	slices.SortFunc(calls, func(left, right call) int { return left.start - right.start })
	out := make([]*CreatureType, len(calls))
	for i, creature := range calls {
		end := len(script)
		if i+1 < len(calls) {
			end = calls[i+1].start
		}
		creature.Outfit = luaRegisteredOutfit(script, creature.start, end)
		if !creature.Outfit.Visible() {
			creature.Outfit = luaOutfit(luaOwnPart(script, creature.start, end))
		}
		out[i] = creature.CreatureType
	}
	return out
}

// luaOwnPart returns what a script says about the creature created at start
// (the next one at end): up to its registration, without the outfits of tables
// that other creatures are registered with.
func luaOwnPart(script string, start, end int) string {
	table := ""
	if register := reLuaRegister.FindStringSubmatchIndex(script[start:end]); register != nil {
		table = script[start+register[2] : start+register[3]]
		end = start + register[0]
	}
	others := map[string]bool{}
	for _, match := range reLuaRegister.FindAllStringSubmatch(script, -1) {
		others[match[1]] = match[1] != table
	}
	return reOwnedOutfit.ReplaceAllStringFunc(script[start:end], func(owned string) string {
		if others[reOwnedOutfit.FindStringSubmatch(owned)[1]] {
			return ""
		}
		return owned
	})
}

// luaRegisteredOutfit returns the outfit of the table that the creature
// created at start (the next one at end) is registered with: the last one
// set before that, also when the table is filled before the creation.
func luaRegisteredOutfit(script string, start, end int) Outfit {
	register := reLuaRegister.FindStringSubmatchIndex(script[start:end])
	if register == nil {
		return Outfit{}
	}
	table := script[start+register[2] : start+register[3]]
	before := script[:start+register[0]]
	// A name used again for a new table does not keep the old outfit.
	if made := regexp.MustCompile(`\b`+table+`\s*=[^=]`).FindAllStringIndex(before, -1); len(made) > 0 {
		before = before[made[len(made)-1][0]:]
	}
	var found Outfit
	for _, match := range reOwnedOutfit.FindAllStringSubmatch(before, -1) {
		if match[1] != table {
			continue
		}
		if outfit := luaOutfitTable(match[2]); outfit.Visible() {
			found = outfit
		}
	}
	return found
}

func withoutLuaComments(script string) string {
	return reLuaToken.ReplaceAllStringFunc(script, func(token string) string {
		if strings.HasPrefix(token, "--") {
			return ""
		}
		return token
	})
}

// luaOutfit reads the first outfit table of a script that shows something:
// a table of variables (lookType = row.look.type) has no numbers to read.
func luaOutfit(script string) Outfit {
	for _, match := range reOutfit.FindAllStringSubmatch(script, -1) {
		if outfit := luaOutfitTable(match[1]); outfit.Visible() {
			return outfit
		}
	}
	return Outfit{}
}

func luaOutfitTable(table string) Outfit {
	var outfit Outfit
	for _, pair := range reKeyValue.FindAllStringSubmatch(table, -1) {
		// Out of range reads as 0: a wrapped number is another creature's look.
		wide, _ := strconv.ParseUint(pair[2], 10, 64)
		var look uint16
		var part uint8
		if wide <= math.MaxUint16 {
			look = uint16(wide)
		}
		if wide <= math.MaxUint8 {
			part = uint8(wide)
		}
		switch strings.TrimPrefix(strings.ToLower(pair[1]), "look") {
		case "type":
			outfit.LookType = look
		case "typeex":
			outfit.LookItem = look
		case "head":
			outfit.Head = part
		case "body":
			outfit.Body = part
		case "legs":
			outfit.Legs = part
		case "feet":
			outfit.Feet = part
		case "addons":
			outfit.Addons = part
		case "mount":
			outfit.Mount = look
		case "mounthead":
			outfit.MountHead = part
		case "mountbody":
			outfit.MountBody = part
		case "mountlegs":
			outfit.MountLegs = part
		case "mountfeet":
			outfit.MountFeet = part
		}
	}
	return outfit
}

func AutoTilesets(db *otitems.DB) []*Tileset {
	groups := []struct {
		name string
		test func(itemType *otitems.Type) bool
	}{
		{"Grounds", func(itemType *otitems.Type) bool { return itemType.IsGround() }},
		{"Borders", func(itemType *otitems.Type) bool { return itemType.TopOrder == 1 }},
		{"Walls", func(itemType *otitems.Type) bool { return itemType.TopOrder == 2 && !itemType.IsDoor() }},
		{"Doors", func(itemType *otitems.Type) bool { return itemType.IsDoor() }},
		{"Teleports", func(itemType *otitems.Type) bool { return itemType.IsTeleport() }},
		{"Stairs & holes", func(itemType *otitems.Type) bool {
			return itemType.Flags.Has(otitems.FlagFloorChange)
		}},
		{"Containers", func(itemType *otitems.Type) bool { return itemType.IsContainer() }},
		{"Fluids & splashes", func(itemType *otitems.Type) bool {
			return itemType.Flags&(otitems.FlagSplash|otitems.FlagFluidContainer) != 0
		}},
		{"Hangables", func(itemType *otitems.Type) bool { return itemType.Flags.Has(otitems.FlagHangable) }},
		{"Top items", func(itemType *otitems.Type) bool { return itemType.TopOrder == 3 }},
		{"Light sources", func(itemType *otitems.Type) bool {
			return itemType.Flags.Has(otitems.FlagLight) && !itemType.Flags.Has(otitems.FlagPickupable)
		}},
		{"Blocking decoration", func(itemType *otitems.Type) bool {
			return itemType.Flags.Has(otitems.FlagUnpassable) && !itemType.Flags.Has(otitems.FlagPickupable)
		}},
		{"Decoration", func(itemType *otitems.Type) bool { return !itemType.Flags.Has(otitems.FlagPickupable) }},
		{"Pickupable items", func(itemType *otitems.Type) bool { return itemType.Flags.Has(otitems.FlagPickupable) }},
	}
	sets := make([]*Tileset, len(groups))
	for i, group := range groups {
		sets[i] = &Tileset{Name: group.name, Auto: true}
	}
	db.Each(func(itemType *otitems.Type) {
		if itemType.Flags.Has(otitems.FlagMeta) || itemType.EffectiveClientID() == 0 || itemType.EffectiveID() > 0xFFFF {
			return
		}
		for i, group := range groups {
			if group.test(itemType) {
				sets[i].Raw = append(sets[i].Raw, itemType.ID)
				return
			}
		}
	})
	return slices.DeleteFunc(sets, func(tileset *Tileset) bool { return len(tileset.Raw) == 0 })
}

// lookAddons reads the addons of a look: a comma list of addon numbers
// ("1,2,4") or, without a comma, the bitmask most servers store (3 is
// addons 1 and 2).
func lookAddons(value string) uint8 {
	if !strings.Contains(value, ",") {
		mask, _ := strconv.Atoi(strings.TrimSpace(value))
		return uint8(mask)
	}
	var mask uint8
	for part := range strings.SplitSeq(value, ",") {
		if addon, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && addon >= 1 && addon <= 8 {
			mask |= 1 << (addon - 1)
		}
	}
	return mask
}

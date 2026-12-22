package mapedit

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// AreaStyle is a set of materials the open map itself uses together. Names of
// custom clients are often wrong, so what a mapper already drew tells more.
type AreaStyle struct {
	// Kind is "built", "cave", "mountain" or "forest".
	Kind string `json:"kind"`
	// Floor is the most used floor item, Solid a piece of the wall or rock.
	Floor   uint32   `json:"floor"`
	Solid   uint32   `json:"solid"`
	Wall    string   `json:"wall"`
	Surface string   `json:"surface"`
	Massif  string   `json:"massif"`
	Patches []string `json:"patches"`
	Objects []uint32 `json:"objects"`
	Count   int      `json:"count"`
}

const (
	maxAreaStyles    = 12
	maxStyleObjects  = 14
	maxStylePatches  = 6
	minStyleCount    = 8
	minObjectCount   = 3
	surfaceFloor     = 7
	compositeShare   = 0.6
	huggingShare     = 0.55
	typicalShare     = 0.2
	indoorShare      = 0.3
	teleportLampNear = 2
)

// styleGround is a ground brush, or a single item that no brush owns.
type styleGround struct {
	brush *GroundBrush
	item  uint32
}

type objectHabit struct {
	total, walls int
	grounds      map[styleGround]int
	// next counts the objects on the tiles around, by direction.
	next [8]map[uint32]int
}

type builtPair struct {
	wall  *WallBrush
	floor uint32
}

type naturalPair struct {
	kind            string
	surface, massif *GroundBrush
}

// areaLearner counts, in one pass over the map, what lies next to what.
type areaLearner struct {
	e           *Editor
	walls       map[*WallBrush]bool
	built       map[builtPair]int
	natural     map[naturalPair]int
	patches     map[[2]*GroundBrush]int
	floors      map[uint32]int
	objects     map[uint32]*objectHabit
	teleports   map[uint32]int
	lamps       map[uint32]int
	nearPortals map[uint32]int
	scratch     otmap.Tile
	items       [32]otmap.Item
}

// learnAreas adds what the map shows to the materials of the generator.
// walls are the names of the walls with all the needed pieces.
func (e *Editor) learnAreas(m *RoomMaterials) {
	l := areaLearner{
		e: e, walls: map[*WallBrush]bool{}, built: map[builtPair]int{}, natural: map[naturalPair]int{},
		patches: map[[2]*GroundBrush]int{}, floors: map[uint32]int{}, objects: map[uint32]*objectHabit{},
		teleports: map[uint32]int{}, lamps: map[uint32]int{}, nearPortals: map[uint32]int{},
	}
	for _, name := range m.Walls {
		wall := e.Brushes.Wall(name)
		// Fences and railings let shots pass: they close no room.
		piece := e.Items.Get(wall.roomPiece(wallHorizontal))
		l.walls[wall] = piece != nil && piece.Flags.Has(otitems.FlagBlockMissile)
	}
	e.Map.Each(l.count)
	m.Styles = append(l.builtStyles(), l.naturalStyles()...)
	m.Teleport = mostUsed(l.teleports)
	m.Lamp = cmp.Or(mostUsed(l.nearPortals), mostUsed(l.lamps))
	for _, id := range slices.Sorted(maps.Keys(l.objects)) {
		if habit := l.objects[id]; habit.total >= minObjectCount && float64(habit.walls) >= huggingShare*float64(habit.total) {
			m.Hugging = append(m.Hugging, id)
		}
	}
	if m.Teleport == 0 {
		e.Items.Each(func(t *otitems.Type) {
			if m.Teleport == 0 && portalItem(t) {
				m.Teleport = t.EffectiveID()
			}
		})
	}
}

func portalItem(t *otitems.Type) bool {
	return t != nil && t.IsTeleport() && !t.IsGround() && !t.Flags.Has(otitems.FlagMeta)
}

func mostUsed(counts map[uint32]int) uint32 {
	var best uint32
	for id, n := range counts {
		if n > counts[best] || (n == counts[best] && id < best) {
			best = id
		}
	}
	return best
}

// count sees each pair of neighbors once: the tile with the ones to the
// east and south of it.
func (l *areaLearner) count(pos otmap.Position, tile *otmap.Tile) {
	e := l.e
	here := l.side(tile)
	if here.walkable {
		l.floors[tile.Ground.ID]++
	}
	for _, d := range [2][2]int{{1, 0}, {0, 1}} {
		if at, ok := pos.Add(d[0], d[1], 0); ok {
			if next := e.Map.Peek(at, &l.scratch, l.items[:]); next != nil && (next.Ground.ID != tile.Ground.ID || len(next.Items)+len(tile.Items) > 0) {
				there := l.side(next)
				l.pair(here, there, pos.Z)
				l.pair(there, here, pos.Z)
			}
		}
	}
	// What shares a tile with a wall hangs on it.
	for _, item := range tile.Items {
		if t := e.itemType(item.ID); portalItem(t) {
			l.teleports[item.ID]++
			l.countLamps(pos)
		} else if here.walkable && !here.walled && item.Ext == nil && l.object(t) {
			l.countObject(item.ID, t, styleGround{here.brush, 0}, tile.Ground.ID, pos)
		}
	}
}

// areaSide is what a tile shows to the ones beside it.
type areaSide struct {
	ground           uint32
	brush            *GroundBrush
	walkable, walled bool
	wall             *WallBrush // of a room, see learnAreas
}

func (l *areaLearner) side(tile *otmap.Tile) areaSide {
	ground := l.e.itemType(tile.Ground.ID)
	s := areaSide{ground: tile.Ground.ID, brush: l.e.groundBrushOf(tile), walkable: roomFloor(ground)}
	for _, item := range tile.Items {
		if wall, _ := l.e.Brushes.wallOf(item.ID); wall != nil {
			s.walled = true
			if s.wall == nil && l.walls[wall] {
				s.wall = wall
			}
		}
	}
	return s
}

// pair counts a tile beside a walkable one.
func (l *areaLearner) pair(tile, floor areaSide, z uint8) {
	if !floor.walkable {
		return
	}
	if tile.wall != nil {
		l.built[builtPair{tile.wall, floor.ground}]++
	}
	if tile.brush == nil || floor.brush == nil || tile.brush == floor.brush {
		return
	}
	if tile.walkable {
		l.patches[[2]*GroundBrush{floor.brush, tile.brush}]++
		return
	}
	if ground := l.e.itemType(tile.ground); ground == nil || !ground.Flags.Has(otitems.FlagUnpassable) {
		return
	}
	kind := "forest"
	if tile.brush.optional != nil { // only rock has cliff pieces
		kind = "mountain"
		if z > surfaceFloor {
			kind = "cave"
		}
	}
	l.natural[naturalPair{kind, floor.brush, tile.brush}]++
}

// object reports whether an item decorates: not a piece of a wall, carpet or
// table, which only look right together.
func (l *areaLearner) object(t *otitems.Type) bool {
	if !l.e.areaObject(t) || (t.Kind != otitems.KindNone && t.Kind != otitems.KindContainer) ||
		t.Flags&(otitems.FlagPickupable|otitems.FlagCorpse|otitems.FlagSplash) != 0 || passage(t.Name) {
		return false
	}
	// Blocking pieces named like a ground ("mountain") are its slopes.
	if t.Flags.Has(otitems.FlagUnpassable) && l.e.Brushes.Ground(t.Name) != nil {
		return false
	}
	info := l.e.Brushes.info[t.EffectiveID()]
	return info == nil || (info.wall == nil && info.carpet == nil && info.table == nil)
}

// lamp reports whether an item is a standing light. Flames and sparks that
// can be walked through are effects that would cover the teleports.
func (l *areaLearner) lamp(t *otitems.Type) bool {
	return t != nil && t.LightLevel > 0 && t.Flags.Has(otitems.FlagUnpassable) && l.object(t)
}

// passage recognizes stairs and doors that the item file does not mark as such.
func passage(name string) bool {
	return slices.ContainsFunc([]string{"stair", "ladder", "ramp", "door"}, func(word string) bool { return strings.Contains(lower(name), word) })
}

func (l *areaLearner) countLamps(pos otmap.Position) {
	for y := -teleportLampNear; y <= teleportLampNear; y++ {
		for x := -teleportLampNear; x <= teleportLampNear; x++ {
			at, ok := pos.Add(x, y, 0)
			if !ok {
				continue
			}
			tile := l.e.Map.Peek(at, &l.scratch, l.items[:])
			if tile == nil {
				continue
			}
			for _, item := range tile.Items {
				if t := l.e.itemType(item.ID); l.lamp(t) {
					l.nearPortals[item.ID]++
				}
			}
		}
	}
}

func (l *areaLearner) isWall(item otmap.Item) bool {
	wall, _ := l.e.Brushes.wallOf(item.ID)
	return wall != nil
}

func (l *areaLearner) countObject(id uint32, t *otitems.Type, key styleGround, ground uint32, pos otmap.Position) {
	if key.brush == nil {
		key.item = ground
	}
	habit := l.objects[id]
	if habit == nil {
		habit = &objectHabit{grounds: map[styleGround]int{}}
		l.objects[id] = habit
	}
	habit.total++
	habit.grounds[key]++
	if l.lamp(t) {
		l.lamps[id]++
	}
	wall := false
	for k, d := range neighbors8 {
		at, ok := pos.Add(d[0], d[1], 0)
		if !ok {
			continue
		}
		next := l.e.Map.Peek(at, &l.scratch, l.items[:])
		if next == nil {
			continue
		}
		if slices.ContainsFunc(next.Items, l.isWall) {
			wall = wall || d[0] == 0 || d[1] == 0
			continue
		}
		for _, item := range next.Items {
			if other := l.e.itemType(item.ID); other != nil && !l.e.Brushes.isBorder(item.ID) && !other.IsBorder() && !portalItem(other) {
				if habit.next[k] == nil {
					habit.next[k] = map[uint32]int{}
				}
				habit.next[k][item.ID]++
			}
		}
	}
	if wall {
		habit.walls++
	}
}

// piece reports whether an object is a part of a larger one: the same item
// lies on the same side of it nearly everywhere.
func (h *objectHabit) piece() bool {
	for _, side := range h.next {
		for _, n := range side {
			if n >= minObjectCount && float64(n) >= compositeShare*float64(h.total) {
				return true
			}
		}
	}
	return false
}

// objectsOn returns the objects typical of a ground: often there, and there
// more than elsewhere. Outdoors leaves out what mostly stands at walls.
func (l *areaLearner) objectsOn(key styleGround, indoors bool) []uint32 {
	score := map[uint32]float64{}
	for id, habit := range l.objects {
		if n := habit.grounds[key]; n >= minObjectCount && float64(n) >= typicalShare*float64(habit.total) && !habit.piece() &&
			(indoors || float64(habit.walls) < indoorShare*float64(habit.total)) {
			score[id] = float64(n) * math.Sqrt(float64(n)/float64(habit.total))
		}
	}
	return ranked(score, maxStyleObjects)
}

func ranked(score map[uint32]float64, limit int) []uint32 {
	ids := slices.Collect(maps.Keys(score))
	slices.SortFunc(ids, func(a, b uint32) int { return cmp.Or(cmp.Compare(score[b], score[a]), cmp.Compare(a, b)) })
	return ids[:min(len(ids), limit)]
}

func sortStyles(styles []AreaStyle) []AreaStyle {
	slices.SortFunc(styles, func(a, b AreaStyle) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Wall+a.Surface+a.Massif, b.Wall+b.Surface+b.Massif), cmp.Compare(a.Floor, b.Floor))
	})
	return styles[:min(len(styles), maxAreaStyles)]
}

func (l *areaLearner) builtStyles() []AreaStyle {
	var styles []AreaStyle
	for pair, n := range l.built {
		if n < minStyleCount {
			continue
		}
		key := styleGround{l.e.Brushes.GroundOf(pair.floor), 0}
		if key.brush == nil {
			key.item = pair.floor
		}
		styles = append(styles, AreaStyle{
			Kind: "built", Floor: pair.floor, Solid: uint32(pair.wall.roomPiece(wallHorizontal)), Wall: pair.wall.Name,
			Count: n, Objects: l.objectsOn(key, true),
		})
	}
	return sortStyles(styles)
}

func (l *areaLearner) naturalStyles() []AreaStyle {
	byKind := map[string][]AreaStyle{}
	// Floors that mostly lie at walls belong to buildings.
	indoors := map[*GroundBrush]int{}
	for pair, n := range l.built {
		indoors[l.e.Brushes.GroundOf(pair.floor)] += n
	}
	outdoors := map[*GroundBrush]int{}
	for pair, n := range l.natural {
		outdoors[pair.surface] += n
	}
	for pair, n := range l.natural {
		massif := l.e.areaGrounds(pair.massif, true)
		if n < minStyleCount || passage(pair.surface.Name) || indoors[pair.surface] > 2*outdoors[pair.surface] || len(massif.ids) == 0 || len(l.e.areaGrounds(pair.surface, false).ids) == 0 ||
			!l.e.bordersBetween(pair.surface, pair.massif) {
			continue
		}
		// Grass meets rock below ground too, but a cave is the ground that
		// lies there and rarely anywhere else.
		if pair.kind == "cave" {
			n = max(1, n*n/outdoors[pair.surface])
		}
		byKind[pair.kind] = append(byKind[pair.kind], AreaStyle{
			Kind: pair.kind, Floor: l.commonest(pair.surface), Solid: uint32(massif.likeliest()),
			Surface: pair.surface.Name, Massif: pair.massif.Name, Count: n,
			Objects: l.objectsOn(styleGround{pair.surface, 0}, false), Patches: l.patchesOn(pair.surface),
		})
	}
	var styles []AreaStyle
	for _, kind := range []string{"cave", "mountain", "forest"} {
		styles = append(styles, sortStyles(byKind[kind])...)
	}
	return styles
}

// commonest returns the variant of a ground the map uses most.
func (l *areaLearner) commonest(brush *GroundBrush) uint32 {
	list := l.e.areaGrounds(brush, false)
	best := uint32(list.likeliest())
	for _, id := range list.ids {
		if l.floors[uint32(id)] > l.floors[best] {
			best = uint32(id)
		}
	}
	return best
}

// patchesOn returns the grounds the map mixes into another one, with borders.
func (l *areaLearner) patchesOn(surface *GroundBrush) []string {
	score := map[uint32]float64{}
	names := map[uint32]string{}
	for pair, n := range l.patches {
		if pair[0] == surface && n >= minStyleCount && l.e.bordersBetween(surface, pair[1]) && len(l.e.areaGrounds(pair[1], false).ids) > 0 {
			id := uint32(pair[1].id)
			score[id], names[id] = float64(n), pair[1].Name
		}
	}
	var out []string
	for _, id := range ranked(score, maxStylePatches) {
		out = append(out, names[id])
	}
	return out
}

// bordersBetween reports whether two grounds side by side get a border.
func (e *Editor) bordersBetween(a, b *GroundBrush) bool {
	center := otmap.Position{X: 2, Y: 2}
	for _, pair := range [2][2]*GroundBrush{{a, b}, {b, a}} {
		plan := e.planBorders(center, pair[0], true, func(pos otmap.Position) *GroundBrush {
			if pos.Y < center.Y {
				return pair[1]
			}
			return pair[0]
		})
		if len(plan.ids) > 0 {
			return true
		}
	}
	return false
}

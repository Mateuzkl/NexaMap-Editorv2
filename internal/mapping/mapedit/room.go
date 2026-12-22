package mapedit

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

// RoomOptions pins a preview to the exact drag and map revision it came from.
type RoomOptions struct {
	Box          Rect     `json:"box"`
	Rev          uint64   `json:"rev"`
	Layout       string   `json:"layout"`
	Seed         uint32   `json:"seed"`
	Scale        int      `json:"scale"`
	BorderStyle  string   `json:"borderStyle"`
	Peak         bool     `json:"peak"`
	DecoratePeak bool     `json:"decoratePeak"`
	Density      int      `json:"density"`
	Surface      string   `json:"surface"`
	Massif       string   `json:"massif"`
	Objects      []uint32 `json:"objects"`
	Entrance     string   `json:"entrance"`
	Door         bool     `json:"door"`
	Floor        uint32   `json:"floor"`
	Wall         string   `json:"wall"`
	WallItem     uint32   `json:"wallItem"`
	Pillar       uint32   `json:"pillar"`
	Carpet       string   `json:"carpet"`
	Decoration   uint32   `json:"decoration"`
	// Base is the main variant of the surface (0: the likeliest one).
	Base uint32 `json:"base"`
	// Patch is a second ground in spots or, with PatchPath, along the trail.
	Patch     string `json:"patch"`
	PatchPath bool   `json:"patchPath"`
	// Hugging lists the objects that only stand at walls.
	Hugging []uint32 `json:"hugging"`
	// Portals is the number of teleports of a teleport room (0: as many as fit).
	Portals  int    `json:"portals"`
	Teleport uint32 `json:"teleport"`
	Lamp     uint32 `json:"lamp"`
}

type RoomMaterials struct {
	Floor    uint32              `json:"floor"`
	Pillar   uint32              `json:"pillar"`
	Carpets  []string            `json:"carpets"`
	Surfaces []string            `json:"surfaces"`
	Massifs  []string            `json:"massifs"`
	Objects  map[string][]uint32 `json:"objects"`
	Walls    []string            `json:"walls"`
	WallItem uint32              `json:"wallItem"`
	// Styles, Teleport, Lamp and Hugging (objects that stand at walls) are
	// learned from the open map.
	Styles   []AreaStyle `json:"styles"`
	Teleport uint32      `json:"teleport"`
	Lamp     uint32      `json:"lamp"`
	Hugging  []uint32    `json:"hugging"`
}

func roomFloor(t *otitems.Type) bool {
	return t != nil && t.IsGround() && t.Flags&(otitems.FlagUnpassable|otitems.FlagFloorChange|otitems.FlagMeta) == 0
}

func roomWall(t *otitems.Type) bool {
	return t != nil && !t.IsGround() && !t.IsDoor() && t.Flags.Has(otitems.FlagUnpassable) &&
		t.Flags&(otitems.FlagMoveable|otitems.FlagMeta) == 0
}

// Prefer the local floor and walls, then the client's own building materials.
// Custom clients without wall brushes can also use a single blocking item.
func (e *Editor) RoomMaterials() RoomMaterials {
	var m RoomMaterials
	floors := map[uint32]int{}
	walls := map[string]int{}
	if box := e.SelectionBox(); box != nil && e.SelectionCount() <= maxRoomSide*maxRoomSide {
		for pos := range e.selectedPositions {
			tile := e.Map.Tile(pos)
			if tile == nil {
				continue
			}
			if id := tile.Ground.ID; roomFloor(e.itemType(id)) {
				floors[id]++
				if floors[id] > floors[m.Floor] || (floors[id] == floors[m.Floor] && id < m.Floor) {
					m.Floor = id
				}
			}
			for _, item := range tile.Items {
				if wall, _ := e.Brushes.wallOf(item.ID); wall != nil {
					walls[wall.Name]++
				}
			}
		}
	}
	var preferred string
	for _, wall := range e.Brushes.walls {
		if wall.decoration {
			continue
		}
		complete := true
		for _, shape := range []int{wallHorizontal, wallVertical, wallPole, wallNWDiagonal} {
			if !roomWall(e.Items.Get(wall.roomPiece(shape))) {
				complete = false
				break
			}
		}
		if complete {
			m.Walls = append(m.Walls, wall.Name)
			if strings.EqualFold(wall.Name, "stone wall") {
				preferred = wall.Name
			}
		}
	}
	slices.Sort(m.Walls)
	for _, name := range m.Walls {
		if walls[name] > walls[preferred] {
			preferred = name
		}
	}
	if i := slices.Index(m.Walls, preferred); i > 0 {
		m.Walls[0], m.Walls[i] = m.Walls[i], m.Walls[0]
	}
	for _, carpet := range e.Brushes.carpets {
		if strings.Contains(strings.ToLower(carpet.Name), "carpet") && e.usableRoomCarpet(carpet) {
			m.Carpets = append(m.Carpets, carpet.Name)
		}
	}
	slices.Sort(m.Carpets)
	// No fixed sprite IDs. On an empty drag prefer a building floor to dirt.
	var tiled, named, fallback uint32
	e.Items.Each(func(t *otitems.Type) {
		if m.Floor == 0 && roomFloor(t) {
			if fallback == 0 {
				fallback = t.EffectiveID()
			}
			if named == 0 && strings.Contains(strings.ToLower(t.Name), "floor") {
				named = t.EffectiveID()
			}
			if tiled == 0 && strings.EqualFold(t.Name, "tiled floor") {
				tiled = t.EffectiveID()
			}
		}
		if roomWall(t) {
			if m.WallItem == 0 && strings.Contains(strings.ToLower(t.Name), "wall") {
				m.WallItem = t.EffectiveID()
			}
			if m.Pillar == 0 && strings.EqualFold(t.Name, "pillar") {
				m.Pillar = t.EffectiveID()
			}
		}
	})
	if m.Floor == 0 {
		m.Floor = cmp.Or(tiled, named, fallback)
	}
	e.areaMaterials(&m)
	e.learnAreas(&m)
	return m
}

func (e *Editor) usableRoomCarpet(c *CarpetBrush) bool {
	if c == nil {
		return false
	}
	for _, edge := range []int{edgeCenter, edgeN, edgeS, edgeE, edgeW, edgeCNW, edgeCNE, edgeCSW, edgeCSE} {
		ids := c.parts[edge].ids
		if len(ids) == 0 {
			return false
		}
		t := e.Items.Get(ids[0])
		if t == nil || t.IsGround() || t.Flags&(otitems.FlagUnpassable|otitems.FlagFloorChange|otitems.FlagMeta) != 0 {
			return false
		}
	}
	return true
}

// Use the full RME mask where available, then the traditional four shapes.
// Keep the first variant stable between preview and apply.
func (w *WallBrush) roomPiece(mask int) uint16 {
	for _, align := range []int{mask, wallShape(mask, false)} {
		for wall, depth := w, 0; wall != nil && depth < maxWallRedirects; wall, depth = wall.redirect, depth+1 {
			if ids := wall.nodes[align].items.ids; len(ids) > 0 {
				return ids[0]
			}
		}
	}
	return 0
}

type RoomPlan struct {
	Tiles           []TileSpec
	Additions       []TileSpec
	Borders         int
	borderEdits     []areaBorderEdit
	Entrance        string
	DoorID          uint32
	Portals         int
	Replaced        int
	OutsideWalkable bool
}

const maxRoomSide = 128

type roomPoint struct{ x, y int }

// The room is oriented from the entrance, so the corridor always lines up
// with the opening even when the long side is vertical.
func roomCoord(x, y, w, h int, side string) (u, v, width, depth int) {
	switch side {
	case "north":
		return x, y, w, h
	case "east":
		return y, w - 1 - x, h, w
	case "west":
		return y, x, h, w
	default:
		return x, h - 1 - y, w, h
	}
}

func (e *Editor) PlanRoom(o RoomOptions) (RoomPlan, error) {
	var p RoomPlan
	if box := e.SelectionBox(); box == nil || *box != o.Box || o.Rev != e.Map.Rev {
		return p, errors.New("A seleção mudou. Selecione novamente a área em um único andar.")
	}
	x0, y0, x1, y1 := o.Box.bounds()
	z := int(o.Box.From.Z)
	w, h := x1-x0+1, y1-y0+1
	if w < 5 || h < 5 || max(w, h) > maxRoomSide {
		return p, fmt.Errorf("Selecione de 5 a %d tiles por lado.", maxRoomSide)
	}
	if x1 >= int(e.Map.Width) || y1 >= int(e.Map.Height) {
		return p, errors.New("A seleção ultrapassa os limites do mapa.")
	}
	if o.Density < 0 || o.Density > 100 || len(o.Objects) > 64 {
		return p, errors.New("Use de 0 a 100% de decoração e no máximo 64 objetos.")
	}
	for _, id := range o.Objects {
		if !e.areaObject(e.itemType(id)) {
			return p, fmt.Errorf("O item %d não é um objeto decorativo válido.", id)
		}
	}
	switch o.BorderStyle {
	case "", "auto", "cliffs", "off":
	default:
		return p, errors.New("Estilo de borda inválido.")
	}
	if o.Layout == "borders" {
		return e.planExistingBorders(o, w, h)
	}
	if o.Layout == "decorate" {
		return e.decorateExisting(o, w, h)
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if tile := e.Map.Tile(posAt(x, y, z)); tile != nil {
				if tile.Ground.Ext != nil || slices.ContainsFunc(tile.Items, func(item otmap.Item) bool { return item.Ext != nil }) ||
					len(tile.Creatures()) > 0 || tile.Spawn() != nil || tile.SpawnNPC() != nil {
					return RoomPlan{}, fmt.Errorf("O tile %d, %d contém atributos, criatura ou spawn. Escolha outra área.", x, y)
				}
				p.Replaced += len(tile.Items)
			}
		}
	}
	switch o.Layout {
	case "dungeon", "cave", "mountain", "forest":
		return e.planArea(o, p, w, h)
	}
	if !roomFloor(e.itemType(o.Floor)) {
		return p, errors.New("Escolha um piso transitável.")
	}
	wall := e.Brushes.Wall(o.Wall)
	if o.Wall == "" {
		if !roomWall(e.itemType(o.WallItem)) {
			return p, errors.New("Escolha um item de parede fixo que bloqueie a passagem.")
		}
	} else if wall == nil || wall.decoration {
		return p, ErrNoBrush
	}
	carpet := e.Brushes.Carpet(o.Carpet)
	if o.Carpet != "" && !e.usableRoomCarpet(carpet) {
		return p, errors.New("Tapete incompleto ou bloqueado neste cliente.")
	}
	if o.Layout == "hall" && o.Pillar != 0 && !roomWall(e.itemType(o.Pillar)) {
		return p, errors.New("Escolha uma coluna sólida e fixa.")
	}
	if o.Decoration != 0 {
		t := e.itemType(o.Decoration)
		if !e.areaObject(t) {
			return p, errors.New("Escolha um objeto decorativo válido.")
		}
	}
	if !slices.Contains([]string{"room", "hall", "corridor", "teleport"}, o.Layout) {
		return p, errors.New("Modelo de sala inválido.")
	}
	if o.Layout == "teleport" {
		if min(w, h) < 7 {
			return p, errors.New("A sala de teleportes precisa de pelo menos 7 × 7 tiles.")
		}
		if !portalItem(e.itemType(o.Teleport)) {
			return p, errors.New("Escolha um item de teleporte.")
		}
		if o.Portals < 0 {
			return p, errors.New("Quantidade de teleportes inválida.")
		}
		if o.Lamp != 0 && !e.areaObject(e.itemType(o.Lamp)) {
			return p, errors.New("Escolha uma luz decorativa válida.")
		}
	}
	if o.Layout == "hall" && min(w, h) < 7 {
		return p, errors.New("O salão com colunas precisa de pelo menos 7 × 7 tiles.")
	}
	// In auto mode prefer an entrance facing existing walkable ground.
	var entry roomPoint
	horizontal := false
	for _, side := range []string{"south", "north", "east", "west"} {
		if o.Entrance != "auto" && o.Entrance != side {
			continue
		}
		_, _, width, depth := roomCoord(0, 0, w, h, side)
		if o.Layout == "corridor" && (width < 11 || depth < 7) {
			continue
		}
		c := width / 2
		var candidate, outside roomPoint
		switch side {
		case "north":
			candidate, outside = roomPoint{c, 0}, roomPoint{c, -1}
		case "south":
			candidate, outside = roomPoint{c, h - 1}, roomPoint{c, h}
		case "east":
			candidate, outside = roomPoint{w - 1, c}, roomPoint{w, c}
		case "west":
			candidate, outside = roomPoint{0, c}, roomPoint{-1, c}
		}
		x, y := x0+outside.x, y0+outside.y
		pass := inRange(x, y) && !e.blocking(e.Map.Tile(posAt(x, y, z)))
		if p.Entrance == "" || pass {
			p.Entrance, p.OutsideWalkable = side, pass
			entry = candidate
			horizontal = side == "north" || side == "south"
			if pass {
				break
			}
		}
	}
	if p.Entrance == "" {
		return p, errors.New("Para o corredor, escolha uma entrada no lado com pelo menos 11 tiles e profundidade mínima de 7.")
	}
	if wall != nil && o.Door {
		align := wallVertical
		if horizontal {
			align = wallHorizontal
		}
		p.DoorID = uint32(wall.doorFor(align, doorTypeNormal, true))
		if e.itemType(p.DoorID) == nil {
			p.DoorID = 0
		}
	}

	isWall := func(x, y int) bool {
		if x < 0 || y < 0 || x >= w || y >= h {
			return false
		}
		if x == 0 || y == 0 || x == w-1 || y == h-1 {
			return (roomPoint{x, y}) != entry || p.DoorID != 0
		}
		u, v, width, depth := roomCoord(x, y, w, h, p.Entrance)
		switch o.Layout {
		case "hall":
			// Paired rows leave the center aisle and all four edges clear.
			inset := max(2, width/4)
			return (u == inset || u == width-1-inset) && (v == 2 || v == depth-3 || (v > 2 && v <= depth-6 && (v-2)%4 == 0))
		case "corridor":
			return (u == width/2-2 || u == width/2+2) && v != depth/2
		}
		return false
	}
	// A centered runner stops before the door, columns and corner objects.
	rugX, rugY := w/2, h/2
	rx, ry := (w-5)/2, (h-5)/2
	if o.Layout == "teleport" {
		if horizontal {
			rx = 1
		} else {
			ry = 1
		}
	} else if o.Layout != "room" {
		if horizontal {
			rx = 1
		} else {
			ry = 1
		}
	}
	if o.Layout == "hall" && ((horizontal && w < 9) || (!horizontal && h < 9)) {
		rx, ry = 0, 0
	}
	onRug := func(x, y int) bool {
		return carpet != nil && rx >= 1 && ry >= 1 && x >= rugX-rx && x <= rugX+rx && y >= rugY-ry && y <= rugY+ry
	}
	var portals portalPlan
	if o.Layout == "teleport" {
		_, _, width, depth := roomCoord(0, 0, w, h, p.Entrance)
		portals = planPortals(width, depth, o.Portals)
		p.Portals = len(portals.teleports)
		if o.Portals > p.Portals {
			return p, fmt.Errorf("Cabem %d teleportes nesta sala. Aumente a seleção ou reduza a quantidade.", p.Portals)
		}
	}
	keep := make([]bool, w*h)
	p.Tiles = make([]TileSpec, 0, w*h)
	for y := range h {
		for x := range w {
			pos := posAt(x0+x, y0+y, z)
			tile := TileSpec{Pos: pos, Ground: o.Floor}
			if (x == 0 || x == w-1) && (y == 0 || y == h-1) {
				// What was there shows beside the wall of an outer corner.
				if old := e.Map.Tile(pos); old != nil && roomFloor(e.itemType(old.Ground.ID)) {
					tile.Ground = old.Ground.ID
				}
			}
			if isWall(x, y) {
				id := o.WallItem
				if (roomPoint{x, y}) == entry {
					id = p.DoorID
				} else if o.Layout == "hall" && o.Pillar != 0 && x > 0 && y > 0 && x < w-1 && y < h-1 {
					id = o.Pillar
				} else if wall != nil {
					mask := 0
					for _, n := range wallNeighborOffsets {
						if isWall(x+n.dx, y+n.dy) {
							mask |= n.bit
						}
					}
					id = uint32(wall.roomPiece(mask))
					if !roomWall(e.itemType(id)) {
						return RoomPlan{}, errors.New("Parede incompleta neste cliente. Escolha outra parede ou um ID fixo.")
					}
				}
				tile.Items = []uint32{id}
			} else if o.Layout == "teleport" && portals.has(portals.teleports, x, y, w, h, p.Entrance) {
				tile.Items = []uint32{o.Teleport}
			} else if o.Layout == "teleport" && o.Lamp != 0 && portals.has(portals.lamps, x, y, w, h, p.Entrance) {
				tile.Items = []uint32{o.Lamp}
			} else if onRug(x, y) {
				mask := 0
				for _, n := range neighborOffsets8 {
					if onRug(x+n.dx, y+n.dy) {
						mask |= n.bit
					}
				}
				tile.Items = []uint32{uint32(carpet.parts[carpetPiece(mask)].ids[0])}
			} else if o.Decoration != 0 && (x == 1 || x == w-2) && (y == 1 || y == h-2) {
				tile.Items = []uint32{o.Decoration}
			}
			keep[y*w+x] = o.Layout == "teleport" && portals.front(x, y, w, h, p.Entrance)
			p.Tiles = append(p.Tiles, tile)
		}
	}
	e.scatterObjects(o, &p, w, h, keep)
	return p, nil
}

// GenerateRoom validates the entire plan before starting a single undo step.
func (e *Editor) GenerateRoom(o RoomOptions, replace bool) (int, error) {
	p, err := e.PlanRoom(o)
	if err != nil {
		return 0, err
	}
	if o.Layout == "borders" {
		tx := e.BeginCap("Fit area borders", 0, len(p.borderEdits))
		for _, edit := range p.borderEdits {
			tile := tx.Edit(edit.pos)
			tile.Items = edit.items
			tile.State &^= otmap.StateOptionalBorder
		}
		return tx.Commit(), nil
	}
	if p.Replaced > 0 && !replace {
		return 0, errors.New("Confirme a substituição dos objetos existentes.")
	}
	if o.Layout == "decorate" {
		if len(p.Additions) == 0 {
			return 0, errors.New("Nenhum espaço livre para os objetos escolhidos.")
		}
		tx := e.BeginCap("Decorate area", 0, len(p.Additions))
		for _, add := range p.Additions {
			e.addItem(tx.Edit(add.Pos), e.newItem(add.Items[0]))
		}
		return tx.Commit(), nil
	}
	tx := e.BeginCap("Generate room", 0, len(p.Tiles))
	for _, spec := range p.Tiles {
		t := tx.Edit(spec.Pos)
		t.Ground = e.newItem(spec.Ground)
		t.Items = nil
		t.State &^= otmap.StateOptionalBorder
		for _, id := range spec.Items {
			t.Items = append(t.Items, e.newItem(id))
		}
	}
	return tx.Commit(), nil
}

package mapedit

import "slices"

// A building is one floor plan split into rooms: neighbours share a wall one
// tile thick, and each wall that splits a space gets a door, so every room is
// reachable by construction.
const (
	minRoomSide   = 4
	minExtraDoor  = 10
	regionSide    = 8
	regionObjects = 4
)

type roomRect struct{ x0, y0, x1, y1 int }

func (r roomRect) width() int  { return r.x1 - r.x0 + 1 }
func (r roomRect) height() int { return r.y1 - r.y0 + 1 }

// rooms opens the rooms and returns the cells of the inner doors.
func (a *areaMask) rooms(scale int, entry roomPoint) []roomPoint {
	doors := []roomPoint{entry}
	leaves := a.split(roomRect{1, 1, a.w - 2, a.h - 2}, max(minRoomSide+1, scale), &doors)
	for _, r := range leaves {
		a.fill(r, true)
	}
	for _, d := range doors {
		a.open[d.y*a.w+d.x] = true
	}
	// Rooms nobody passes through may go: the outline stops being a box.
	a.rng.Shuffle(len(leaves), func(i, j int) { leaves[i], leaves[j] = leaves[j], leaves[i] })
	drop := len(leaves) / 4
	for _, r := range leaves {
		if drop == 0 {
			break
		}
		if a.dropRoom(r, entry, &doors) {
			drop--
		}
	}
	return doors[1:]
}

func (a *areaMask) fill(r roomRect, open bool) {
	for y := r.y0; y <= r.y1; y++ {
		for x := r.x0; x <= r.x1; x++ {
			a.open[y*a.w+x] = open
		}
	}
}

func (r roomRect) touches(p roomPoint) bool {
	return (p.x >= r.x0 && p.x <= r.x1 && (p.y == r.y0-1 || p.y == r.y1+1)) || (p.y >= r.y0 && p.y <= r.y1 && (p.x == r.x0-1 || p.x == r.x1+1))
}

func (a *areaMask) dropRoom(r roomRect, entry roomPoint, doors *[]roomPoint) bool {
	var own []roomPoint
	for _, d := range *doors {
		if r.touches(d) {
			own = append(own, d)
		}
	}
	if len(own) != 1 || own[0] == entry {
		return false
	}
	a.fill(r, false)
	a.open[own[0].y*a.w+own[0].x] = false
	*doors = slices.DeleteFunc(*doors, func(d roomPoint) bool { return d == own[0] })
	return true
}

func (a *areaMask) split(r roomRect, size int, doors *[]roomPoint) []roomRect {
	w, h := r.width(), r.height()
	vertical := w > h || (w == h && a.rng.IntN(2) == 0)
	length := h
	if vertical {
		length = w
	}
	if length <= size || length < 2*minRoomSide+1 {
		return []roomRect{r}
	}
	// A wall must not end at a door of the walls around, nor beside it.
	free := func(at int) bool {
		return !slices.ContainsFunc(*doors, func(d roomPoint) bool {
			if vertical {
				return absInt(d.x-at) <= 1 && (d.y == r.y0-1 || d.y == r.y1+1)
			}
			return absInt(d.y-at) <= 1 && (d.x == r.x0-1 || d.x == r.x1+1)
		})
	}
	from := r.y0
	if vertical {
		from = r.x0
	}
	var places []int
	for at := from + minRoomSide; at < from+length-minRoomSide; at++ {
		if free(at) {
			places = append(places, at)
		}
	}
	if len(places) == 0 {
		return []roomRect{r}
	}
	// Prefer the middle half, so rooms differ without becoming slivers.
	at := places[len(places)/4+a.rng.IntN(max(1, (len(places)+1)/2))]
	first, second := r, r
	side := w
	if vertical {
		first.x1, second.x0, side = at-1, at+1, h
	} else {
		first.y1, second.y0 = at-1, at+1
	}
	door := func(from, to int) {
		k := from + 1 + a.rng.IntN(to-from-1)
		if vertical {
			*doors = append(*doors, roomPoint{at, r.y0 + k})
		} else {
			*doors = append(*doors, roomPoint{r.x0 + k, at})
		}
	}
	if side >= minExtraDoor && a.rng.IntN(3) == 0 {
		door(0, side/2-1)
		door(side/2+1, side-1)
	} else {
		door(0, side-1)
	}
	return append(a.split(first, size, doors), a.split(second, size, doors)...)
}

// solidify removes rock too thin for its border pieces: every rock cell must
// be part of a 2 x 2 block, and blocks must not touch at a corner only. The
// outside of the selection continues its edge.
func (a *areaMask) solidify() {
	rock := func(x, y int) bool {
		x, y = min(a.w-1, max(0, x)), min(a.h-1, max(0, y))
		return !a.open[y*a.w+x]
	}
	block := func(x, y int) bool {
		for _, sx := range [2]int{-1, 1} {
			for _, sy := range [2]int{-1, 1} {
				if rock(x+sx, y) && rock(x, y+sy) && rock(x+sx, y+sy) {
					return true
				}
			}
		}
		return false
	}
	corner := func(x, y int) bool {
		for _, sx := range [2]int{-1, 1} {
			for _, sy := range [2]int{-1, 1} {
				if rock(x+sx, y+sy) && !rock(x+sx, y) && !rock(x, y+sy) {
					return true
				}
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for i := range a.open {
			x, y := i%a.w, i/a.w
			edge := x == 0 || y == 0 || x == a.w-1 || y == a.h-1
			if !a.open[i] && !edge && (!block(x, y) || corner(x, y)) {
				a.open[i], changed = true, true
			}
		}
	}
}

// spots marks blobs of a second ground, at least two tiles wide, away from
// the rock. share is the percentage of the open ground they cover.
func (a *areaMask) spots(share int) []bool {
	height := a.noise(max(3, min(a.w, a.h)/4))
	var levels []float64
	for i, open := range a.open {
		if open {
			levels = append(levels, height[i])
		}
	}
	marked := areaMask{w: a.w, h: a.h, open: make([]bool, len(a.open)), rng: a.rng}
	if len(levels) == 0 || share <= 0 {
		return marked.open
	}
	slices.Sort(levels)
	limit := levels[min(len(levels)-1, len(levels)*share/100)]
	// open means "keeps the first ground", so solidify thins the spots.
	for i := range marked.open {
		marked.open[i] = !a.open[i] || height[i] >= limit || a.nearSolid(i)
	}
	marked.solidify()
	for i := range marked.open {
		marked.open[i] = !marked.open[i]
	}
	return marked.open
}

func (a *areaMask) nearSolid(i int) bool {
	for _, d := range neighbors8 {
		x, y := i%a.w+d[0], i/a.w+d[1]
		if a.inside(x, y) && !a.open[y*a.w+x] {
			return true
		}
	}
	return false
}

// themes gives each part of an area a few objects of the palette, so a room
// or grove looks furnished on purpose and not like a random mix.
type themes struct {
	seed    uint32
	objects []uint32
}

func (t themes) at(x, y, roll int) uint32 {
	if len(t.objects) <= regionObjects {
		return t.objects[roll%len(t.objects)]
	}
	h := t.seed ^ uint32(x/regionSide)*73856093 ^ uint32(y/regionSide)*19349663
	h ^= h >> 13
	h *= 0x5bd1e995
	h ^= h >> 15
	return t.objects[(int(h%uint32(len(t.objects)))+(roll%regionObjects)*(len(t.objects)/regionObjects))%len(t.objects)]
}

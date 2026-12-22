package mapedit

import "slices"

// portalPlan holds the places of a teleport room in the coordinates of
// roomCoord: u along the wall with the entrance, v away from it.
type portalPlan struct{ teleports, lamps []roomPoint }

// planPortals puts the teleports in a row at the wall facing the entrance
// and, when that is full, along the side walls. Lamps stand between them.
func planPortals(width, depth, wanted int) portalPlan {
	var plan portalPlan
	back := depth - 2
	fits := (width - 2) / 2
	n := fits
	if wanted > 0 {
		n = min(fits, wanted)
	}
	// Centered; every second tile, so that nobody steps into the wrong one.
	start := (width - (2*n - 1)) / 2
	for k := range n {
		plan.teleports = append(plan.teleports, roomPoint{start + 2*k, back})
	}
	for u := start - 1; u <= start+2*n-1; u += 2 {
		if u >= 1 && u <= width-2 {
			plan.lamps = append(plan.lamps, roomPoint{u, back})
		}
	}
	for v := back - 2; v >= 3; v -= 2 {
		for _, u := range [2]int{1, width - 2} {
			if wanted > len(plan.teleports) {
				plan.teleports = append(plan.teleports, roomPoint{u, v})
			}
		}
	}
	return plan
}

func (portalPlan) has(places []roomPoint, x, y, w, h int, side string) bool {
	u, v, _, _ := roomCoord(x, y, w, h, side)
	return slices.Contains(places, roomPoint{u, v})
}

// front reports whether a tile leads to a teleport and must stay free.
func (p portalPlan) front(x, y, w, h int, side string) bool {
	u, v, _, _ := roomCoord(x, y, w, h, side)
	return slices.ContainsFunc(p.teleports, func(t roomPoint) bool { return absInt(t.x-u) <= 1 && absInt(t.y-v) <= 1 })
}

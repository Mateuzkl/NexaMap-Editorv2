package itemmatch

import (
	"cmp"
	"slices"
	"strings"

	"github.com/nekiro/ots-creator/internal/core/otitems"
)

type State string

const (
	// StateSame: the id is the same item in both servers.
	StateSame State = "same"
	// StateChanged: the same item has another id.
	StateChanged State = "changed"
	// StateCheck: something looks (nearly) identical, but it is not certain that it
	// is the same item.
	StateCheck State = "check"
	// StateSimilar: nothing looks identical, only alike.
	StateSimilar State = "similar"
	// StateMissing: nothing looks like it.
	StateMissing State = "missing"
)

// Sure tells whether the match needs no look by the user.
func (state State) Sure() bool { return state == StateSame || state == StateChanged }

// Match is the item found for an item of the other server.
type Match struct {
	State State
	// To is the found or suggested item (0: none).
	To uint32
	// Reason tells why the match is not certain.
	Reason string
	// Options are the best candidates, the suggested one first.
	Options []uint32
}

const maxOptions = 8

// maxDistance is the largest difference of the reduced pictures of two items
// that are still offered as alike; above it, other things show up. Up to
// nearDistance only a few pixels or the animation differ.
const (
	maxDistance  = 20
	nearDistance = 3
)

type shape struct {
	width, height uint8
	role          role
}

// Target is a server whose items are searched.
type Target struct {
	items   []Item
	byID    map[uint32]int
	byLook  map[hash][]int
	byShape map[shape][]int
}

func NewTarget(items []Item) *Target {
	target := &Target{items: items, byID: map[uint32]int{}, byLook: map[hash][]int{}, byShape: map[shape][]int{}}
	for i := range items {
		item := &items[i]
		target.byID[item.ID] = i
		if item.look.blank {
			continue
		}
		target.byLook[item.look.full] = append(target.byLook[item.look.full], i)
		key := shape{item.look.width, item.look.height, item.role}
		target.byShape[key] = append(target.byShape[key], i)
	}
	return target
}

// Match finds each of the items in the target.
func (target *Target) Match(items []Item) []Match {
	out := make([]Match, len(items))
	parallel(len(items), func(i int) { out[i] = target.match(&items[i]) })
	return out
}

func (target *Target) match(item *Item) Match {
	if item.look.blank {
		return target.matchBlank(item)
	}
	if identical := target.byLook[item.look.full]; len(identical) > 0 {
		return target.matchIdentical(item, identical)
	}
	return target.matchSimilar(item)
}

// matchBlank looks at items that draw nothing: only the same id, type and
// name tell that they are the same.
func (target *Target) matchBlank(item *Item) Match {
	index, ok := target.byID[item.ID]
	if !ok || !target.items[index].look.blank {
		return Match{State: StateMissing, Reason: "the item is invisible, so it cannot be compared"}
	}
	found := &target.items[index]
	match := Match{State: StateCheck, To: found.ID, Options: []uint32{found.ID}, Reason: "both items are invisible, so only the id tells they are the same"}
	if sameName(item, found) && difference(item, found) == "" {
		match.State, match.Reason = StateSame, ""
	}
	return match
}

func (target *Target) matchIdentical(item *Item, identical []int) Match {
	// Items that look the same are told apart by behavior, name and id, in
	// this order.
	rank := func(index int) int {
		found := &target.items[index]
		score := 0
		if difference(item, found) == "" {
			score += 8
		}
		if sameName(item, found) {
			score += 4
		}
		if item.flags == found.flags && item.kind == found.kind {
			score += 2
		}
		if item.ID == found.ID {
			score++
		}
		return score
	}
	order := slices.Clone(identical)
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(rank(b), rank(a)) })
	best := &target.items[order[0]]
	match := Match{State: StateChanged, To: best.ID, Options: target.ids(order)}
	if best.ID == item.ID {
		match.State = StateSame
	}
	if reason := difference(item, best); reason != "" {
		match.State, match.Reason = StateCheck, reason
		return match
	}
	// The own id, or the only one that fits, settles it. Among several, the
	// name must point to exactly one.
	fits := 0
	for _, index := range order {
		found := &target.items[index]
		if difference(item, found) == "" && (!sameName(item, best) || sameName(item, found)) {
			fits++
		}
	}
	if best.ID != item.ID && fits > 1 {
		match.State, match.Reason = StateCheck, "several items look exactly the same"
	}
	return match
}

func (target *Target) matchSimilar(item *Item) Match {
	type near struct {
		index, distance int
		// fits: it is nearly identical and behaves the same.
		fits bool
	}
	var found []near
	for _, index := range target.byShape[shape{item.look.width, item.look.height, item.role}] {
		other := &target.items[index]
		if away := distance(&item.look, &other.look); away <= maxDistance {
			found = append(found, near{index, away, away <= nearDistance && difference(item, other) == ""})
		}
	}
	if len(found) == 0 {
		return Match{State: StateMissing, Reason: "no item looks like it"}
	}
	slices.SortStableFunc(found, func(a, b near) int {
		if a.fits != b.fits {
			if a.fits {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.distance, b.distance)
	})
	order := make([]int, len(found))
	for i := range found {
		order[i] = found[i].index
	}
	options := target.ids(order)
	match := Match{State: StateSimilar, To: options[0], Options: options, Reason: "the picture is alike, not identical"}
	if found[0].distance <= nearDistance {
		match.State = StateCheck
		match.Reason = cmp.Or(difference(item, &target.items[order[0]]), "only a few pixels or the animation differ")
	}
	return match
}

func (target *Target) ids(order []int) []uint32 {
	out := make([]uint32, 0, maxOptions)
	for _, index := range order[:min(len(order), maxOptions)] {
		out = append(out, target.items[index].ID)
	}
	return out
}

func sameName(a, b *Item) bool { return a.Name != "" && strings.EqualFold(a.Name, b.Name) }

// difference tells why two items that look the same are not the same item
// ("": nothing speaks against it).
func difference(a, b *Item) string {
	changed := a.flags ^ b.flags
	switch {
	case a.role != b.role:
		return "it is another type of item"
	case a.kind != b.kind && a.kind != otitems.KindNone && b.kind != otitems.KindNone:
		return "one is a " + a.kind.String() + ", the other a " + b.kind.String()
	case changed&otitems.FlagUnpassable != 0:
		return "only one of them blocks the way"
	case changed&(otitems.FlagPickupable|otitems.FlagMoveable) != 0:
		return "only one of them can be moved or picked up"
	case changed&otitems.FlagFloorChange != 0:
		return "only one of them changes the floor"
	}
	return ""
}

// distance is the average difference (0..255) of two reduced pictures where at
// least one of them draws something: a small item is not like every other
// small one because both are mostly empty. It is above maxDistance as soon as
// it is certain to be more.
func distance(a, b *look) int {
	most := (maxDistance + 1) * 4 * (a.opacity + b.opacity) / 255
	total, visible := 0, 0
	for i := 0; i < len(a.grid); i += 4 {
		for channel := i; channel < i+4; channel++ {
			away := int(a.grid[channel]) - int(b.grid[channel])
			total += max(away, -away)
		}
		if total > most {
			return maxDistance + 1
		}
		visible += int(max(a.grid[i+3], b.grid[i+3]))
	}
	return total * 255 / max(visible*4, 1)
}

package itemmatch

import (
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
)

func testItem(id uint32, picture byte, name string, flags otitems.Flags) Item {
	item := Item{ID: id, Name: name, flags: flags, look: look{full: hash{picture}, blank: picture == 0, width: 1, height: 1}}
	for i := range item.look.grid {
		item.look.grid[i] = picture
		if i%4 == 3 && picture != 0 {
			item.look.grid[i] = 255
			item.look.opacity += 255
		}
	}
	return item
}

func TestMatch(t *testing.T) {
	chest := testItem(9, 90, "chest", 0)
	chest.kind = otitems.KindContainer
	stacked := testItem(10, 120, "", 0)
	stacked.role = 1 << 4
	target := NewTarget([]Item{
		testItem(1, 10, "grass", 0),
		testItem(2, 40, "stone", 0), testItem(3, 40, "rock", 0),
		testItem(4, 70, "wall", otitems.FlagUnpassable),
		testItem(5, 0, "nothing", 0), testItem(6, 0, "", 0),
		testItem(7, 200, "twin", 0), testItem(8, 200, "twin", 0),
		chest, stacked,
	})
	door := testItem(99, 90, "chest", 0)
	door.kind = otitems.KindDoor
	for _, test := range []struct {
		name  string
		item  Item
		state State
		to    uint32
	}{
		{"same id and picture", testItem(1, 10, "", 0), StateSame, 1},
		{"another id", testItem(50, 10, "", 0), StateChanged, 1},
		{"id taken by another picture", testItem(4, 10, "wall", 0), StateChanged, 1},
		{"the name tells twins apart", testItem(50, 40, "Rock", 0), StateChanged, 3},
		{"the id tells twins apart", testItem(8, 200, "twin", 0), StateSame, 8},
		{"nothing tells twins apart", testItem(50, 200, "twin", 0), StateCheck, 7},
		{"no name to tell twins apart", testItem(50, 40, "", 0), StateCheck, 2},
		{"a wall that can be walked through", testItem(4, 70, "wall", 0), StateCheck, 4},
		{"another kind", door, StateCheck, 9},
		{"identical but stackable", testItem(10, 120, "", 0), StateCheck, 10},
		{"nearly identical", testItem(1, 12, "grass", 0), StateCheck, 1},
		{"alike", testItem(1, 20, "grass", 0), StateSimilar, 1},
		{"nothing alike", testItem(1, 150, "grass", 0), StateMissing, 0},
		{"invisible with the name", testItem(5, 0, "nothing", 0), StateSame, 5},
		{"invisible without name", testItem(6, 0, "", 0), StateCheck, 6},
		{"invisible, visible there", testItem(1, 0, "grass", 0), StateMissing, 0},
	} {
		got := target.Match([]Item{test.item})[0]
		if got.State != test.state || got.To != test.to {
			t.Errorf("%s: %+v, want %s %d", test.name, got, test.state, test.to)
		}
		if got.State.Sure() == (got.Reason != "") {
			t.Errorf("%s: state %s with reason %q", test.name, got.State, got.Reason)
		}
	}
}

// Among nearly identical items the one that behaves the same comes first, and
// the reason names what differs.
func TestMatchNearlyIdenticalBehavior(t *testing.T) {
	wall := testItem(1, 41, "", otitems.FlagUnpassable)
	floor := testItem(2, 42, "", 0)
	item := testItem(50, 40, "", 0)
	got := NewTarget([]Item{wall, floor}).Match([]Item{item})[0]
	if got.State != StateCheck || got.To != 2 || len(got.Options) != 2 || got.Reason != "only a few pixels or the animation differ" {
		t.Errorf("with one that fits: %+v", got)
	}
	got = NewTarget([]Item{wall}).Match([]Item{item})[0]
	if got.State != StateCheck || got.To != 1 || got.Reason != "only one of them blocks the way" {
		t.Errorf("without one that fits: %+v", got)
	}
}

// Two small items on an empty tile are not alike because of the empty part.
func TestDistanceOfSmallItems(t *testing.T) {
	small := func(red, blue uint8) *look {
		out := &look{opacity: 2 * 255}
		for i := 0; i < 8; i += 4 {
			out.grid[i], out.grid[i+2], out.grid[i+3] = red, blue, 255
		}
		return out
	}
	if away := distance(small(255, 0), small(0, 255)); away <= maxDistance {
		t.Errorf("a red and a blue pebble are %d apart", away)
	}
	if away := distance(small(255, 0), small(250, 0)); away > nearDistance {
		t.Errorf("two red pebbles are %d apart", away)
	}
}

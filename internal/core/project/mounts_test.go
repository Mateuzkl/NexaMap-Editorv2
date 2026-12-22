package project

import (
	"slices"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/client"
	"github.com/nekiro/ots-creator/internal/core/thing"
)

func TestMountLists(t *testing.T) {
	project := New(v1098(), client.Features{})
	project.AddSprites([][]byte{solid(1, 2, 3)})
	add := func(patternX, patternY, patternZ uint8, sprite uint32) uint32 {
		t.Helper()
		id, err := project.AddThing(thing.CategoryOutfit)
		if err != nil {
			t.Fatal(err)
		}
		outfit, _ := project.Thing(thing.CategoryOutfit, id)
		outfit.FrameGroups[0].Resize(1, 1, 1, patternX, patternY, patternZ, 1, 300)
		outfit.FrameGroups[0].Sprites[0] = sprite
		if err := project.UpdateThing(outfit); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mount := add(4, 1, 1, 1)
	rider := add(4, 3, 2, 1)
	add(4, 3, 1, 1) // addons but no mounted pattern
	add(1, 1, 1, 1) // does not turn
	add(4, 1, 1, 0) // empty

	lists := project.MountLists()
	if !slices.Equal(lists.Mounts, []uint32{mount}) || !slices.Equal(lists.Riders, []uint32{rider}) {
		t.Fatalf("got %+v, want mount %d and rider %d", lists, mount, rider)
	}
}

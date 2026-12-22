package maprender

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/mapping/materials"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

type fakeOutfits map[uint32]*thing.Thing

func (source fakeOutfits) Thing(category thing.Category, id uint32) (*thing.Thing, error) {
	if found := source[id]; category == thing.CategoryOutfit && found != nil {
		return found, nil
	}
	return nil, errors.New("missing")
}

// outfitThing has 4 directions, addons rows and mounted patterns; sprites
// are numbered from first.
func outfitThing(first uint32, width, layers, addons, mounted uint8, offset int16) *thing.Thing {
	group := &thing.FrameGroup{Width: width, Height: 1, Layers: layers, PatternX: 4, PatternY: addons, PatternZ: mounted, Frames: 1}
	for i := range uint32(width) * uint32(layers) * 4 * uint32(addons) * uint32(mounted) {
		sprite := first + i
		if first == 0 {
			sprite = 0
		}
		group.Sprites = append(group.Sprites, sprite)
	}
	found := &thing.Thing{FrameGroups: []*thing.FrameGroup{group}}
	if offset != 0 {
		found.Props.HasOffset, found.Props.OffsetX, found.Props.OffsetY = true, offset, offset
	}
	return found
}

type drawnQuad struct {
	x, y   int16
	sprite uint32
}

func drawCreature(outfit materials.Outfit, creature otmap.Creature) ([]drawnQuad, *geometryBuilder) {
	scene := &Scene{
		Map: otmap.New(64, 64), Items: otitems.NewDB(otitems.ModeClient, nil), SpriteSize: 32,
		Things: fakeOutfits{
			10: outfitThing(100, 1, 1, 1, 1, 8), 11: outfitThing(200, 2, 2, 3, 2, 8),
			12: outfitThing(0, 1, 1, 1, 1, 0), 20: outfitThing(900, 1, 1, 1, 1, 5),
		},
		Outfit: func(string) materials.Outfit { return outfit },
	}
	builder := newGeometryBuilder(scene, GeometryOptions{})
	builder.creature(creature, tilePosition{}, 64, 64)
	quads := make([]drawnQuad, builder.quadCount)
	for i := range quads {
		quad := builder.quads[i*16:]
		quads[i] = drawnQuad{int16(binary.LittleEndian.Uint16(quad)), int16(binary.LittleEndian.Uint16(quad[2:])), binary.LittleEndian.Uint32(quad[4:])}
	}
	return quads, builder
}

func TestCreatureFallsBackToASquare(t *testing.T) {
	square := drawnQuad{72, 72, spriteRect | 16<<rectSizeBits | 16}
	for name, outfit := range map[string]materials.Outfit{
		"unknown creature":       {},
		"outfit not in client":   {LookType: 999},
		"outfit without sprites": {LookType: 12},
		"item not in client":     {LookItem: 999},
	} {
		if quads, _ := drawCreature(outfit, otmap.Creature{Name: "x"}); len(quads) != 1 || quads[0] != square {
			t.Errorf("%s: drew %+v, want the square", name, quads)
		}
	}
	if quads, _ := drawCreature(materials.Outfit{LookType: 10}, otmap.Creature{Name: "x"}); len(quads) != 1 || quads[0].sprite != 100 {
		t.Errorf("known outfit drew %+v", quads)
	}
}

func TestCreatureDirectionAndDisplacement(t *testing.T) {
	for direction := range uint8(4) {
		quads, _ := drawCreature(materials.Outfit{LookType: 10}, otmap.Creature{Direction: direction})
		if want := (drawnQuad{56, 56, 100 + uint32(direction)}); len(quads) != 1 || quads[0] != want {
			t.Errorf("direction %d drew %+v, want %+v", direction, quads, want)
		}
	}
}

func TestCreatureColorsAndAddons(t *testing.T) {
	// Two pieces wide: the body and addon 2 (not 1) of direction 2.
	quads, builder := drawCreature(materials.Outfit{LookType: 11, Head: 1, Body: 2, Legs: 3, Feet: 4, Addons: 2}, otmap.Creature{Direction: 2})
	if len(quads) != 4 || builder.composedCount != 4 {
		t.Fatalf("drew %d quads, %d colored, want 4 of each", len(quads), builder.composedCount)
	}
	const perPattern = 2 * 2 // width x layers
	for i, want := range []uint32{200 + 2*perPattern, 201 + 2*perPattern, 200 + (2*4+2)*perPattern, 201 + (2*4+2)*perPattern} {
		entry := builder.composed[i*16:]
		sprite, template := binary.LittleEndian.Uint32(entry[4:]), binary.LittleEndian.Uint32(entry[8:])
		if sprite != want || template != want+2 || [4]byte(entry[12:16]) != [4]byte{1, 2, 3, 4} {
			t.Errorf("piece %d = sprite %d template %d colors %v, want sprite %d", i, sprite, template, entry[12:16], want)
		}
	}
	if quads[0].x != 56 || quads[1].x != 24 {
		t.Errorf("pieces at x %d, %d, want 56, 24", quads[0].x, quads[1].x)
	}
}

func TestMountedCreature(t *testing.T) {
	quads, _ := drawCreature(materials.Outfit{LookType: 11, Mount: 20}, otmap.Creature{Direction: 1})
	if len(quads) != 3 || quads[0] != (drawnQuad{54, 54, 901}) {
		t.Fatalf("drew %+v, want the mount first, moved twice by its displacement", quads)
	}
	// The rider stands by the mount's displacement (5), not its own (8).
	if quads[1].x != 59 || quads[1].y != 59 {
		t.Fatalf("rider at %d, %d, want 59, 59", quads[1].x, quads[1].y)
	}
}

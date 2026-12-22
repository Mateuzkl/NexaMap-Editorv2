// Package itemmatch finds, for the items of one server, the same items of
// another one, whose ids differ. Items are compared by what they draw (every
// sprite of every layer, pattern and frame) and by how they behave; a name or
// a number alone never makes two items the same.
package itemmatch

import (
	"crypto/sha256"
	"image"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/core/project"
	"github.com/nekiro/ots-creator/internal/core/thing"
)

type hash [16]byte

// gridSize is the side of the reduced picture near matches are found with.
const gridSize = 16

type look struct {
	// full identifies everything the item draws.
	full hash
	// blank items draw nothing: their looks tell nothing about them.
	blank         bool
	width, height uint8
	grid          [gridSize * gridSize * 4]uint8
	// opacity is the sum of the alpha of the grid.
	opacity int
}

// Item is an item of one server with what is needed to find it in another.
type Item struct {
	ID       uint32
	ClientID uint32
	Name     string

	kind  otitems.Kind
	flags otitems.Flags
	role  role
	look  look
}

// Look identifies the picture of the item, to notice when an id was given
// another picture.
func (item *Item) Look() [16]byte { return item.look.full }

// role is what an item is for the client. Items of different roles draw in
// another order or store other data, so they never replace each other
// unasked.
type role uint16

func roleOf(props *thing.Properties) role {
	var out role
	for bit, on := range [...]bool{
		props.Ground, props.GroundBorder, props.OnBottom, props.OnTop, props.Stackable, props.FluidContainer,
		props.Fluid, props.Hangable, props.HookSouth, props.HookEast, props.Container,
	} {
		if on {
			out |= 1 << bit
		}
	}
	return out
}

// Describe reads the items ids of a server, all of them when ids is nil. Ids
// the server does not have, or whose client item is missing, are left out.
func Describe(client *project.Project, items *otitems.DB, ids []uint32) []Item {
	things := client.ItemsSnapshot()
	object := func(clientID uint32) *thing.Thing {
		minID := thing.CategoryItem.MinID()
		if clientID < minID || int(clientID-minID) >= len(things) {
			return nil
		}
		return things[clientID-minID]
	}
	var out []Item
	var objects []*thing.Thing
	add := func(itemType *otitems.Type) {
		if itemType == nil || itemType.Flags.Has(otitems.FlagMeta) {
			return
		}
		clientID := itemType.EffectiveClientID()
		found := object(clientID)
		if found == nil {
			return
		}
		out = append(out, Item{
			ID: itemType.EffectiveID(), ClientID: clientID, Name: itemType.Name,
			kind: itemType.Kind, flags: itemType.Flags, role: roleOf(&found.Props),
		})
		objects = append(objects, found)
	}
	if ids == nil {
		items.Each(add)
	} else {
		for _, id := range ids {
			add(items.Get32(id))
		}
	}
	sprites := hashSprites(client, objects)
	parallel(len(out), func(i int) { out[i].look = lookOf(client, objects[i], sprites) })
	return out
}

// hashSprites hashes each sprite the objects use once: items share many.
func hashSprites(client *project.Project, objects []*thing.Thing) []hash {
	var highest uint32
	for _, object := range objects {
		for _, group := range object.FrameGroups {
			for _, id := range group.Sprites {
				highest = max(highest, id)
			}
		}
	}
	used := make([]bool, highest+1)
	for _, object := range objects {
		for _, group := range object.FrameGroups {
			for _, id := range group.Sprites {
				used[id] = true
			}
		}
	}
	hashes := make([]hash, len(used))
	parallel(len(used), func(id int) {
		if id == 0 || !used[id] {
			return
		}
		pixels, err := client.SpritePixels(uint32(id))
		if err != nil {
			return // a missing sprite draws nothing
		}
		visible := false
		for i := 0; i+3 < len(pixels); i += 4 {
			if pixels[i+3] == 0 {
				pixels[i], pixels[i+1], pixels[i+2] = 0, 0, 0
			} else {
				visible = true
			}
		}
		if visible {
			sum := sha256.Sum256(pixels)
			copy(hashes[id][:], sum[:])
		}
	})
	return hashes
}

func lookOf(client *project.Project, object *thing.Thing, sprites []hash) look {
	out := look{blank: true}
	sum := sha256.New()
	for _, group := range object.FrameGroups {
		sum.Write([]byte{group.Width, group.Height, group.Layers, group.PatternX, group.PatternY, group.PatternZ, max(group.Frames, 1)})
		for _, id := range group.Sprites {
			sum.Write(sprites[id][:])
			out.blank = out.blank && sprites[id] == hash{}
		}
	}
	copy(out.full[:], sum.Sum(nil))
	if group := object.Group(thing.FrameGroupDefault); group != nil {
		out.width, out.height = group.Width, group.Height
	}
	if out.blank {
		return out
	}
	if texture, err := client.Render(thing.CategoryItem, object.ID, project.ThumbnailPos(object)); err == nil {
		out.grid = reduce(texture)
		for i := 3; i < len(out.grid); i += 4 {
			out.opacity += int(out.grid[i])
		}
	}
	return out
}

// reduce averages a picture into gridSize x gridSize cells; transparent
// pixels count as empty, whatever color they store.
func reduce(img *image.NRGBA) (grid [gridSize * gridSize * 4]uint8) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if width < gridSize || height < gridSize {
		return grid
	}
	var sums [len(grid)]uint32
	var counts [gridSize * gridSize]uint32
	for y := range height {
		row := img.Pix[y*img.Stride:]
		for x := range width {
			cell := y*gridSize/height*gridSize + x*gridSize/width
			counts[cell]++
			alpha := uint32(row[x*4+3])
			for channel := range 3 {
				sums[cell*4+channel] += uint32(row[x*4+channel]) * alpha / 255
			}
			sums[cell*4+3] += alpha
		}
	}
	for i := range grid {
		grid[i] = uint8(sums[i] / counts[i/4])
	}
	return grid
}

// parallel calls fn for 0..count-1 on every CPU, in runs of neighbors:
// neighboring sprites are often in the same sheet of an asset client.
func parallel(count int, fn func(i int)) {
	const run = 64
	var next atomic.Int64
	var wait sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), count/run+1) {
		wait.Go(func() {
			for {
				from := int(next.Add(run)) - run
				if from >= count {
					return
				}
				for i := from; i < min(from+run, count); i++ {
					fn(i)
				}
			}
		})
	}
	wait.Wait()
}

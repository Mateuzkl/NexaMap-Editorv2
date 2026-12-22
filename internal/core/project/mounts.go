package project

import "github.com/nekiro/ots-creator/internal/core/thing"

// MountLists splits the outfits with pixels for the mount window. The client
// has no mount flag, so Mounts holds every outfit that could be one.
type MountLists struct {
	// Riders have the second pattern Z, which clients draw while mounted.
	Riders []uint32 `json:"riders"`
	// Mounts turn (more than one direction) and have neither a mounted
	// pattern nor addons. Monsters look the same and are listed too.
	Mounts []uint32 `json:"mounts"`
}

func (p *Project) MountLists() MountLists {
	p.mu.RLock()
	defer p.mu.RUnlock()
	lists := MountLists{Riders: []uint32{}, Mounts: []uint32{}}
	for _, object := range p.things.Things[thing.CategoryOutfit] {
		if object == nil || len(object.FrameGroups) == 0 || !p.hasPixels(object) {
			continue
		}
		switch group := object.FrameGroups[0]; {
		case group.PatternZ > 1:
			lists.Riders = append(lists.Riders, object.ID)
		case group.PatternX > 1 && group.PatternY == 1:
			lists.Mounts = append(lists.Mounts, object.ID)
		}
	}
	return lists
}

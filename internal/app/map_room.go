package app

import (
	"encoding/base64"

	"github.com/nekiro/ots-creator/internal/core/imaging"
	"github.com/nekiro/ots-creator/internal/mapping/mapedit"
	"github.com/nekiro/ots-creator/internal/mapping/maprender"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

type RoomPreview struct {
	Image           string `json:"image"`
	Entrance        string `json:"entrance"`
	OutsideWalkable bool   `json:"outsideWalkable"`
	DoorID          uint32 `json:"doorId"`
	Portals         int    `json:"portals"`
	Replaced        int    `json:"replaced"`
	Objects         int    `json:"objects"`
	Borders         int    `json:"borders"`
}

func (ms *MapService) RoomMaterials(id int) (result mapedit.RoomMaterials, err error) {
	err = ms.withMapRead(id, func(opened *openMap, _ *mapData) error {
		result = opened.editor.RoomMaterials()
		return nil
	})
	return
}

// PreviewRoom renders a temporary map through the editor's sprite renderer.
// Neither the real map nor the clipboard is used as scratch space.
func (ms *MapService) PreviewRoom(id int, options mapedit.RoomOptions) (result RoomPreview, err error) {
	err = ms.withMapRead(id, func(opened *openMap, data *mapData) error {
		plan, err := opened.editor.PlanRoom(options)
		if err != nil {
			return err
		}
		from, to := options.Box.From, options.Box.To
		w, h := to.X-from.X+1, to.Y-from.Y+1
		scene := ms.scene(opened, data)
		scene.Map = otmap.New(w, h)
		for _, spec := range plan.Tiles {
			tile := &otmap.Tile{Ground: otmap.Item{ID: spec.Ground}}
			for _, item := range spec.Items {
				tile.Items = append(tile.Items, otmap.Item{ID: item})
			}
			scene.Map.SetTile(otmap.Position{X: spec.Pos.X - from.X, Y: spec.Pos.Y - from.Y}, tile)
		}
		img, _, err := renderTiledSpriteImage(scene, int(w), int(h), 0, maprender.GeometryOptions{}, 1024)
		if err != nil {
			return err
		}
		png, err := imaging.EncodePNG(img)
		if err != nil {
			return err
		}
		result = RoomPreview{
			Image:    "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
			Entrance: plan.Entrance, DoorID: plan.DoorID, Portals: plan.Portals, Replaced: plan.Replaced,
			OutsideWalkable: plan.OutsideWalkable, Objects: len(plan.Additions), Borders: plan.Borders,
		}
		return nil
	})
	return
}

func (ms *MapService) GenerateRoom(id int, options mapedit.RoomOptions, replace bool) (MapChange, error) {
	return ms.edit(id, func(editor *mapedit.Editor, _ *mapData) (int, error) {
		return editor.GenerateRoom(options, replace)
	})
}

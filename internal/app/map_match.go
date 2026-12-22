package app

// Pasting and importing between servers: the same number is another item
// there, so the items are matched by what they draw and how they behave (see
// itemmatch), the user looks at the result, and the map gets the ids of its
// own server. The clipboard keeps the ids it was copied with, and what is
// needed to match them after its client was closed.

import (
	"cmp"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/nekiro/ots-creator/internal/core/imaging"
	"github.com/nekiro/ots-creator/internal/core/otitems"
	"github.com/nekiro/ots-creator/internal/core/project"
	"github.com/nekiro/ots-creator/internal/core/thing"
	"github.com/nekiro/ots-creator/internal/mapping/itemmatch"
	"github.com/nekiro/ots-creator/internal/mapping/mapedit"
	"github.com/nekiro/ots-creator/internal/mapping/otmap"
)

var (
	errClipboardEmpty = errors.New("the clipboard is empty")
	errClipboardItems = errors.New("the clipboard was copied from another client or with a different item ID mode: match its items with this server first")
	errMatchGone      = errors.New("the clients changed meanwhile: match the items again")
)

// ClipboardState tells what pasting into a map needs.
type ClipboardState string

const (
	ClipboardEmpty ClipboardState = "empty"
	ClipboardReady ClipboardState = "ready"
	// ClipboardMatch: the items are of another server, see MatchClipboard.
	ClipboardMatch ClipboardState = "match"
)

// itemsKey tells which items the ids of a map mean.
type itemsKey struct {
	client string
	mode   otitems.Mode
	otb    string
}

func (key itemsKey) String() string { return key.client + "|" + string(key.mode) + "|" + key.otb }

func (data *mapData) key() itemsKey {
	key := itemsKey{client: profileKey(data.client), mode: data.items.Mode}
	if data.otbPath != "" {
		key.otb = profileKey(data.otbPath)
	}
	return key
}

// label names the server of the data for the user.
func (data *mapData) label() string {
	return data.client + " (" + modeName(data.items.Mode) + ")"
}

type readyClip struct {
	key  itemsKey
	clip *mapedit.Clip
}

// foreignItems are the items of a map or clipboard of another server.
type foreignItems struct {
	key    itemsKey
	label  string
	counts map[uint32]int
	items  []itemmatch.Item
	// images are their pictures as PNG.
	images map[uint32][]byte
}

func describeForeign(data *mapData, counts map[uint32]int) *foreignItems {
	foreign := &foreignItems{key: data.key(), label: data.label(), counts: counts, images: map[uint32][]byte{}}
	foreign.items = itemmatch.Describe(data.project, data.items, slices.Sorted(maps.Keys(counts)))
	for i := range foreign.items {
		item := &foreign.items[i]
		object, err := data.project.Thing(thing.CategoryItem, item.ClientID)
		if err != nil {
			continue
		}
		picture, err := data.project.Render(thing.CategoryItem, item.ClientID, project.ThumbnailPos(object))
		if err != nil {
			continue
		}
		if png, err := imaging.EncodePNG(imaging.CropToContent(picture)); err == nil {
			foreign.images[item.ID] = png
		}
	}
	return foreign
}

func (ms *MapService) setClipboardLocked(id int, clip *mapedit.Clip, data *mapData) {
	ms.clipboard, ms.clipboardMapID = clip, id
	ms.clipboardKey, ms.clipboardData = data.key(), data
	ms.clipboardItems, ms.clipboardReady = nil, nil
}

// releaseClipboardClient lets go of the client of the clipboard once it is
// closed, which would stay in memory otherwise, and keeps what its items are.
func (ms *MapService) releaseClipboardClient() {
	ms.mu.Lock()
	proj, _ := ms.session.Project()
	clip, data, items := ms.clipboard, ms.clipboardData, ms.clipboardItems
	ms.mu.Unlock()
	if data == nil || data.project == proj {
		return
	}
	// Without the lock: rendering many items takes long.
	if items == nil {
		items = describeForeign(data, clip.CountItems())
	}
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.clipboard == clip {
		ms.clipboardItems, ms.clipboardData = items, nil
	}
}

// clipboardForLocked returns the clipboard with the ids of data.
func (ms *MapService) clipboardForLocked(data *mapData) (*mapedit.Clip, error) {
	switch key := data.key(); {
	case ms.clipboard == nil:
		return nil, errClipboardEmpty
	case ms.clipboardKey == key:
		return ms.clipboard, nil
	case ms.clipboardReady != nil && ms.clipboardReady.key == key:
		return ms.clipboardReady.clip, nil
	}
	return nil, errClipboardItems
}

// ClipboardState tells whether the clipboard can be pasted into map id.
func (ms *MapService) ClipboardState(id int) (state ClipboardState, err error) {
	err = ms.withMap(id, func(_ *openMap, data *mapData) error {
		switch _, err := ms.clipboardForLocked(data); err {
		case nil:
			state = ClipboardReady
		case errClipboardEmpty:
			state = ClipboardEmpty
		default:
			state = ClipboardMatch
		}
		return nil
	})
	return state, err
}

// MatchItem is an item of the other server and the one found for it.
type MatchItem struct {
	ID       uint32 `json:"id"`
	ClientID uint32 `json:"clientId"`
	Name     string `json:"name"`
	// Count is how many of them there are.
	Count int `json:"count"`
	// Image is the picture as data URL ("": the item is unknown).
	Image string          `json:"image"`
	State itemmatch.State `json:"state"`
	// Reason tells why the match is not certain.
	Reason string `json:"reason"`
	// To is the found or suggested item (0: none).
	To      uint32   `json:"to"`
	Options []uint32 `json:"options"`
	// Remembered: To was chosen by the user before (0: leave it out).
	Remembered bool `json:"remembered"`
}

// MatchPlan is what the items of another server become in the map.
type MatchPlan struct {
	// Token names the plan when it is applied.
	Token  int         `json:"token"`
	Source string      `json:"source"`
	Target string      `json:"target"`
	Items  []MatchItem `json:"items"`
	// Warnings are the problems found when loading the map to import.
	Warnings []string `json:"warnings"`
}

// MatchChoice is the item the user chose for one of the other server (To 0:
// leave it out).
type MatchChoice struct {
	ID uint32 `json:"id"`
	To uint32 `json:"to"`
}

// itemMatch is a plan until it is applied.
type itemMatch struct {
	token int
	mapID int
	// project is the client of the target.
	project *project.Project
	target  itemsKey
	source  *foreignItems
	plan    []MatchItem
	// clip is the clipboard the plan is for, imported the map.
	clip     *mapedit.Clip
	imported *otmap.Map
}

func (match *itemMatch) servers() string {
	return match.source.key.String() + " > " + match.target.String()
}

// MatchClipboard matches the items of the clipboard with those of map id.
func (ms *MapService) MatchClipboard(id int) (MatchPlan, error) {
	match := &itemMatch{mapID: id}
	var source, target *mapData
	err := ms.withMap(id, func(_ *openMap, data *mapData) error {
		if ms.clipboard == nil {
			return errClipboardEmpty
		}
		match.clip, match.source = ms.clipboard, ms.clipboardItems
		source, target = ms.clipboardData, data
		return nil
	})
	if err != nil {
		return MatchPlan{}, err
	}
	// Without the lock: rendering many items takes long.
	if match.source == nil {
		match.source = describeForeign(source, match.clip.CountItems())
		ms.mu.Lock()
		if ms.clipboard == match.clip {
			ms.clipboardItems = match.source
		}
		ms.mu.Unlock()
	}
	return ms.startMatch(match, target)
}

// ImportSource tells the server a map to import belongs to.
type ImportSource struct {
	Client OpenRequest `json:"client"`
	// OTBPath is the items.otb the map was made with ("": client ids).
	OTBPath string `json:"otbPath"`
}

// MatchImport loads the map at path, of another server, and matches its items
// with those of map id.
func (ms *MapService) MatchImport(id int, path string, source ImportSource) (MatchPlan, error) {
	var target *mapData
	if err := ms.withMap(id, func(_ *openMap, data *mapData) error { target = data; return nil }); err != nil {
		return MatchPlan{}, err
	}
	// The other client and the map load without the lock: it can take long.
	proj, err := openProject(source.Client)
	if err != nil {
		return MatchPlan{}, fmt.Errorf("client of the map: %w", err)
	}
	foreign := &mapData{project: proj, client: clientKey(proj), otbPath: source.OTBPath}
	mode := otitems.ModeClient
	if source.OTBPath != "" {
		mode = otitems.ModeOTB
	}
	// The items.xml of a client is for the ids of its server.
	if source.OTBPath != "" || ms.session.rememberedOTB(foreign.client) == "" {
		config, _ := ms.store.Profile(foreign.client)
		foreign.config.XMLPath = config.XMLPath
	}
	if err := foreign.loadItems(mode); err != nil {
		return MatchPlan{}, err
	}
	imported, warnings, err := otmap.Load(path, foreign.items, ms.store.EditorSettings().Format())
	if err != nil {
		return MatchPlan{}, err
	}
	match := &itemMatch{mapID: id, imported: imported, source: describeForeign(foreign, mapedit.CountMapItems(imported))}
	plan, err := ms.startMatch(match, target)
	plan.Warnings = append(foreign.warnings, warnings...)
	return plan, err
}

func (ms *MapService) startMatch(match *itemMatch, target *mapData) (MatchPlan, error) {
	match.project, match.target = target.project, target.key()
	match.plan = planMatch(match.source, target, ms.store.ItemChoices(match.servers()))
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if proj, err := ms.session.Project(); err != nil || proj != target.project {
		return MatchPlan{}, errMatchGone
	}
	ms.lastMatch++
	match.token = ms.lastMatch
	ms.match = match
	return MatchPlan{Token: match.token, Source: match.source.label, Target: target.label(), Items: match.plan}, nil
}

// planMatch lists the items of source, those that need the user first and
// the most used ones before the others.
func planMatch(source *foreignItems, target *mapData, chosen map[uint32]ItemChoice) []MatchItem {
	found := itemmatch.NewTarget(itemmatch.Describe(target.project, target.items, nil)).Match(source.items)
	plan := make([]MatchItem, 0, len(source.counts))
	known := map[uint32]bool{}
	for i := range source.items {
		item, match := &source.items[i], found[i]
		known[item.ID] = true
		row := MatchItem{
			ID: item.ID, ClientID: item.ClientID, Name: item.Name, Count: source.counts[item.ID],
			State: match.State, Reason: match.Reason, To: match.To, Options: match.Options,
		}
		if png := source.images[item.ID]; png != nil {
			row.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		}
		if choice, ok := chosen[item.ID]; ok && choice.Look == lookText(item) && (choice.To == 0 || target.items.Get32(choice.To) != nil) {
			row.To, row.Remembered = choice.To, true
		}
		plan = append(plan, row)
	}
	for id, count := range source.counts {
		if !known[id] {
			plan = append(plan, MatchItem{ID: id, Count: count, State: itemmatch.StateMissing, Reason: "the other server does not know this item"})
		}
	}
	slices.SortFunc(plan, func(a, b MatchItem) int {
		if sureA, sureB := a.State.Sure(), b.State.Sure(); sureA != sureB {
			if sureB {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.ID, b.ID))
	})
	return plan
}

func lookText(item *itemmatch.Item) string {
	look := item.Look()
	return hex.EncodeToString(look[:])
}

// CancelMatch forgets a plan that is not applied: it may hold a whole map.
func (ms *MapService) CancelMatch(token int) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.match != nil && ms.match.token == token {
		ms.match = nil
	}
}

// takeMatchLocked returns the plan with the ids every item gets. Items that
// are not certain need a choice, so that nothing is replaced unseen.
func (ms *MapService) takeMatchLocked(id, token int, data *mapData, choices []MatchChoice) (*itemMatch, *mapedit.ItemMap, error) {
	match := ms.match
	if match == nil || match.token != token || match.mapID != id || match.target != data.key() {
		return nil, nil, errMatchGone
	}
	chosen := map[uint32]uint32{}
	for _, choice := range choices {
		if choice.To != 0 && data.items.Get32(choice.To) == nil {
			return nil, nil, fmt.Errorf("item %d does not exist in this server", choice.To)
		}
		chosen[choice.ID] = choice.To
	}
	ids := map[uint32]uint32{}
	open := 0
	for _, row := range match.plan {
		to, ok := chosen[row.ID]
		if !ok {
			to = row.To
			if !row.State.Sure() && !row.Remembered {
				open++
			}
		}
		ids[row.ID] = to
	}
	if open > 0 {
		return nil, nil, fmt.Errorf("%d items still need a choice", open)
	}
	return match, &mapedit.ItemMap{IDs: ids, Items: data.items}, nil
}

// finishMatchLocked closes a plan that was applied and remembers the choices
// for the next time.
func (ms *MapService) finishMatchLocked(match *itemMatch, ids *mapedit.ItemMap) (warning string) {
	ms.match = nil
	looks := map[uint32]string{}
	for i := range match.source.items {
		looks[match.source.items[i].ID] = lookText(&match.source.items[i])
	}
	choices := map[uint32]ItemChoice{}
	for _, row := range match.plan {
		look, known := looks[row.ID]
		if !known {
			continue
		}
		if to := ids.IDs[row.ID]; !row.State.Sure() || row.Remembered || to != row.To {
			choices[row.ID] = ItemChoice{To: to, Look: look}
		}
	}
	if len(choices) == 0 {
		return ""
	}
	if err := ms.store.SetItemChoices(match.servers(), choices); err != nil {
		return "The item choices could not be remembered: " + err.Error()
	}
	return ""
}

// ApplyClipboardMatch gives the clipboard the ids of map id: from then on it
// is pasted as if it was copied there.
func (ms *MapService) ApplyClipboardMatch(id, token int, choices []MatchChoice) (warning string, err error) {
	err = ms.withMap(id, func(_ *openMap, data *mapData) error {
		match, ids, err := ms.takeMatchLocked(id, token, data, choices)
		if err != nil {
			return err
		}
		if match.clip == nil || match.clip != ms.clipboard {
			return errMatchGone
		}
		clip := match.clip.Convert(ids)
		if len(clip.Tiles) == 0 {
			return errors.New("every item is left out: there is nothing to paste")
		}
		ms.clipboardReady = &readyClip{key: match.target, clip: clip}
		warning = ms.finishMatchLocked(match, ids)
		return nil
	})
	return warning, err
}

// ApplyImportMatch imports the map of the plan with the ids of map id.
func (ms *MapService) ApplyImportMatch(id, token int, choices []MatchChoice, options mapedit.ImportOptions) (MapChange, error) {
	var warnings []string
	change, err := ms.edit(id, func(editor *mapedit.Editor, data *mapData) (int, error) {
		match, ids, err := ms.takeMatchLocked(id, token, data, choices)
		if err != nil {
			return 0, err
		}
		if match.imported == nil {
			return 0, errMatchGone
		}
		count, err := editor.ImportItems(match.imported, options, ids)
		// The other tiles are in the map: importing again would double them.
		if errors.Is(err, mapedit.ErrTilesSkipped) {
			warnings, err = append(warnings, err.Error()), nil
		}
		if err != nil {
			return count, err
		}
		if warning := ms.finishMatchLocked(match, ids); warning != "" {
			warnings = append(warnings, warning)
		}
		return count, nil
	})
	change.All = true
	change.Warnings = append(change.Warnings, warnings...)
	return change, err
}

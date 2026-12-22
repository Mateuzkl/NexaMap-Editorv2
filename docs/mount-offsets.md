# Mount offsets

**Tools → Mount offsets…** shows a mount with an outfit on it as the game client draws them, and moves it live.

1. Choose the mount on the left. Clients do not mark mounts, so the list also has monsters; **Go to id** takes any outfit.
2. Drag the mount, use the arrow keys (Shift: 10 px) or type X and Y. The green tile is where the creature stands.
3. Check the four directions, **Walking**, and other outfits with **Random outfit** and **Shuffle**.
4. **Apply** changes the open client (one undo step). Compile the client to write the files.

## How clients place a mount

| | Mount moves by | Outfit moves by |
|---|---|---|
| AstraClient, X or Y of the mount negative | -offset | -offset of the outfit |
| AstraClient, only the outfit negative | -2 × offset of the mount | -offset of the outfit |
| AstraClient, neither negative | -2 × offset of the mount | -offset of the mount |
| Tibia 8.60 with the Baiak Black DLL, X or Y of either negative | -offset of the mount | -offset of the outfit |
| Tibia 8.60 with the Baiak Black DLL, neither negative | -offset of the mount | -offset of the mount |
| OTClient, OTCv8 | -2 × offset of the mount | -offset of the mount |

Negative offsets need a client with the `GameNegativeOffset` feature, or the DLL with signed offsets.

**Bones** are offsets by direction. They add *bones of the outfit − bones of the mount* to the place of the mount, plus 32 px for each tile of width between the two, and only work when both have them. The DLL ignores them. AstraClient and OTCv8 read them unsigned, so the window does not go below 0.

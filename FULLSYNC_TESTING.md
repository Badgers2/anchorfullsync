# FullSync experimental integration

This branch is a development fork, not a finished multiplayer release. Use both matching FullSync repositories:
- Server: https://github.com/Badgers2/anchorfullsync/tree/fullsync-dev
- Client: https://github.com/Badgers2/Shipwrightfullsync/tree/fullsync-dev

## Implemented in source (requires multiplayer validation)

- Server scene authority with team, seed, scene, room and build isolation, idle expiry, a five-second authority heartbeat timeout and monotonic epochs.
- Gohma, her eggs/larvae, King Dodongo and map-spawned Keese, Tektites, Deku Babas, Guays, Biri and Wolfos: snapshots, combat intents and owner-driven AI.
- Personal current hearts, recovery hearts and damage; shared maximum-health progression.
- Existing shared ammunition item grants with local consumption and preserved empty ammo counts when accepting a team snapshot.
- Multiplayer target selection for supported encounter actors.
- Existing persistent progression flags remain on the stock sync path. Transient switches/collectibles use live scene-scoped routing (room-scoped for switch 0x38–0x3F) and are never queued for offline replay. Native room-clear logic remains responsible for permanent clear flags.
- Common enemy snapshots include native phase, animation, health, joint-sphere and cylinder collision state. Wolfos has distinct guard, body and tail hit slots. Confirmed map enemy removals are retained within an encounter across owner handoff.

## Not implemented or not verified

The full build and in-game tests are not yet confirmed. All remaining bosses, dynamic enemy spawns, ordinary enemy types beyond the supported Keese, Tektite, Deku Baba, Guay, Biri and Wolfos adapters, world mechanisms, projectiles, fully synchronized drops, shared resource spending, cutscene orchestration, death/rejoin behavior, and reliable offline grant replay are incomplete. Unsupported actors retain original Shipwright behavior. Enemy-randomizer compatibility is not implemented. Ownership migration may lose encounter state; do not use an important save.

## Test configuration

1. Build the server from its FullSync branch (`go test -race ./...`, then `go run .`).
2. Build the client following Shipwright's `docs/BUILDING.md` or obtain its successful FullSync GitHub Actions artifact. Use the same exact client commit on every computer. A legally acquired supported game dump is required.
3. Back up saves. Start two separate fresh test saves with the same game mode, seed/settings, Anchor room and team. Connect to the custom server, default TCP port 43383. For two local processes use localhost and separate save directories; for LAN use the server's LAN address. Do not connect this experiment to the public upstream Anchor host.
4. In the Anchor menu turn on Sync Items & Flags and FullSync authority (experimental, custom server only). Disable PvP and enemy randomization. Confirm the same nonzero owner and epoch on both clients in the same game room.

## Manual integration matrix

| Scenario | Expected result |
| --- | --- |
| Gohma: alternate sword/slingshot hits between clients | One health/phase state, each valid remote hit processed once |
| Gohma: eggs hatch; either player hits a larva | Matching child slots, phase and death |
| Gohma: killing blow from replica | Both reach defeat sequence, warp/reward without duplication or softlock |
| King Dodongo: bomb from owner then replica | Both see swallow/explode and vulnerability; no consumed-but-rejected bomb under low latency |
| King Dodongo: alternate sword hits and avoid fire | Matching roll/fire/health; damage applies only to contacted player |
| Keese: several map-spawned bats; remote stun/hit | Correct actor identified, state/death synchronized; no duplicate drop generation |
| Red/blue Tektite: jump, land, flip, ice stun and remote killing blow | Matching movement, full ice timer, native defeat, one set of drops |
| Normal/large Deku Baba: stun, cut and prune to stick | Matching stem pose, native vulnerability, stick category no longer blocks enemy room-clear; stick pickup remains authority-local |
| Guay: defeat, wait for respawn, repeat to giant variant | Same visibility, health, respawn and variant on both clients; normal defeat does not permanently remove actor |
| Supported enemy outside owner's camera but visible to replica | Owner continues simulation; replica receives state and collision updates |
| Native enemy-clear door | Opens using normal game logic when the actual room enemy-clear condition is met |
| Temporary switch and collectible flags in same scene / other room / other scene | Correct live recipients only, no persistence after scene reload or reconnect; preserve original local exclusions |
| Connected but unresponsive authority | Active peer receives a new epoch after heartbeat timeout; old hits are discarded |
| Map-spawned Biri: nut, slingshot, sword, ice and contact shock | Native stun/recoil/electricity/defeat behavior; only contacting player takes damage |
| Normal/white Wolfos: body, tail, guard, shielded swipe and defeat | Correct distinct hitbox, native blocked hits and tail multiplier; switch progress retained |
| Ceiling Skulltula: front hit, rear hit, nut stun, contact by each player | Native armor and sway, shared defeat, contact damage only on touching client |
| Map-placed Stalchild: shield recoil, head loss, death, daytime despawn | Same phase and health; body-break allocations remain local; no duplicate drops |
| Ordinary Stalfos: shield, sword, ice stun, leap and defeat | 61-joint pose and upper animation layer, distinct guard/body hits, native sword collision and death |
| Ordinary Dodongo: armored front, vulnerable tail, fire, remote bomb | Native armor precedence, fire quad, shared swallowing/death phase; bomb remains live until matching sender/request confirmation |
| Late join in an encounter | Observe initial snapshot and ensure no duplicated boss/enemy |
| Authority disconnect and return | New owner/epoch, no frozen actors or old-owner control; record any state loss |
| Separate rooms / team / seed / build | No combat messages accepted outside scope |
| One player takes damage, picks up a recovery heart, triggers an ice trap | Other player's current hearts and recovery are unchanged |
| Both players at different ammo counts; one collects a refill and fires | Pickup grants both players ammo subject to capacity, only firing player spends it |
| Reconnect with zero ammo | Zero stays zero; no refill via peer's snapshot |
| FullSync toggle off; solo play | Original local AI and collision behavior, no FullSync-specific packet traffic |
| 50/100/200 ms simulated latency | Observe hit loss, phase drift, duplicate effects, disconnect behavior |

Record exact server/client commit IDs, platform, scene, steps, logs and outcome. A passing server unit test does not establish game correctness. Do not merge until builds and this matrix are verified.

Additional limitations: transient flags currently send live changes only, not a complete temporary-state snapshot to late joiners. Ordinary enemies are matched only by existing map actor index and scene layer; dynamic spawns and cross-age/layout matching are not complete. FullSync currently trusts teammates' reported attack intents and is intended for cooperative private servers.

Biri spawned by Bari are not synchronized yet. Wolfos uses the shared target distance/yaw but some advanced dodge decisions still inspect the authority player's local input. Exact hit source direction, cosmetic effects, and mixed-frame collision timing require validation.

Ceiling Skulltula is supported by a dedicated six-cylinder adapter; Gold Skulltula remains separate. The Stalchild adapter is restricted to stable map-spawn identities. Hyrule Field's dynamic spawner is not yet replicated.

Ordinary Stalfos types 0–3 are supported; paired/reviving types 4–5 remain on original local behavior. Ordinary Dodongo remote bomb confirmation now carries a sender and request ID. Simultaneous submissions, delayed confirmation, and the final death explosion require gameplay validation. The expanded snapshot format requires all players to run the same build.

## Cutscene synchronization

- Same-room, same-scene-layer, same-age, same-seed/build teammates receive live camera poses only. No camera traffic enters the persistent team queue. Native cutscene scripts, actor actions, dialogue, teleports and age changes are not replayed remotely.
- Players elsewhere keep gameplay control. The originating client stages existing item, progression flag, check status and dungeon-item messages and releases them after the native cutscene chain settles. The usual team queue remains responsible for offline replay.
- Test: trigger a song, fairy upgrade, medallion or story reward with one player in another room; verify no remote camera/control change, then verify one grant and unchanged current health after completion.
- Test: same room follow and press B to dismiss; test scene changes, lost camera traffic and a local cutscene already in progress. Verify no pointer/script payloads or remote warps.

Camera packets validate scene layer and player age against both sender and receiver state. Delayed progression still uses the existing Anchor team queue and is not a crash-safe transaction; simultaneous independent script triggers and pre-completion disconnects remain limitations.

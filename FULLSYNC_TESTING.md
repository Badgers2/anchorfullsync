# FullSync experimental integration

This branch is a development fork, not a finished multiplayer release. Use both matching FullSync repositories:
- Server: https://github.com/Badgers2/anchorfullsync/tree/fullsync-dev
- Client: https://github.com/Badgers2/Shipwrightfullsync/tree/fullsync-dev

## Implemented in source (requires multiplayer validation)

- Server scene authority with team, seed, scene, room and build isolation, idle expiry and monotonic epochs.
- Gohma, her eggs/larvae, King Dodongo and map-spawned Keese snapshots, combat intents and owner-driven AI.
- Personal current hearts, recovery hearts and damage; shared maximum-health progression.
- Existing shared ammunition item grants with local consumption and preserved empty ammo counts when accepting a team snapshot.
- Multiplayer target selection for supported encounter actors.

## Not implemented or not verified

The full build and in-game tests are not yet confirmed. All remaining bosses, dynamic enemy spawns, ordinary enemy types other than supported Keese, world mechanisms, projectiles, fully synchronized drops, shared resource spending, cutscene orchestration, death/rejoin behavior, and reliable offline grant replay are incomplete. Unsupported actors retain original Shipwright behavior. Enemy-randomizer compatibility is not implemented. Ownership migration may lose encounter state; do not use an important save.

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
| Late join in an encounter | Observe initial snapshot and ensure no duplicated boss/enemy |
| Authority disconnect and return | New owner/epoch, no frozen actors or old-owner control; record any state loss |
| Separate rooms / team / seed / build | No combat messages accepted outside scope |
| One player takes damage, picks up a recovery heart, triggers an ice trap | Other player's current hearts and recovery are unchanged |
| Both players at different ammo counts; one collects a refill and fires | Pickup grants both players ammo subject to capacity, only firing player spends it |
| Reconnect with zero ammo | Zero stays zero; no refill via peer's snapshot |
| FullSync toggle off; solo play | Original local AI and collision behavior, no FullSync-specific packet traffic |
| 50/100/200 ms simulated latency | Observe hit loss, phase drift, duplicate effects, disconnect behavior |

Record exact server/client commit IDs, platform, scene, steps, logs and outcome. A passing server unit test does not establish game correctness. Do not merge until builds and this matrix are verified.

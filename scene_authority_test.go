package main

import "testing"

func TestSceneAuthorityElection(t *testing.T) {
	var registry sceneRegistry
	key := sceneKey{seed: 1, scene: 2, room: 3}
	first := registry.elect(key, []uint64{8, 4})
	if first.Owner != 4 || first.Epoch == 0 {
		t.Fatalf("unexpected first lease: %+v", first)
	}
	if got := registry.elect(key, []uint64{2, 4, 8}); got != first {
		t.Fatalf("owner should remain stable: %+v", got)
	}
	next := registry.elect(key, []uint64{8, 2})
	if next.Owner != 2 || next.Epoch <= first.Epoch {
		t.Fatalf("migration must increase epoch: %+v", next)
	}
	if got := registry.elect(key, nil); got.Owner != 0 {
		t.Fatalf("empty scene must release authority: %+v", got)
	}
	if got := registry.elect(key, []uint64{4}); got.Epoch <= next.Epoch {
		t.Fatalf("recreated lease must not reuse epoch: %+v", got)
	}
}

func TestSceneIsolation(t *testing.T) {
	var registry sceneRegistry
	a := registry.elect(sceneKey{seed: 1, scene: 2, room: 3}, []uint64{4})
	b := registry.elect(sceneKey{seed: 1, scene: 2, room: 4}, []uint64{8})
	if a.Owner != 4 || b.Owner != 8 {
		t.Fatal("rooms must be independent")
	}
	if _, ok := sceneFromState(`{"isSaveLoaded":false,"sceneNum":2,"curRoomNum":0}`); ok {
		t.Fatal("unloaded saves must not participate")
	}
	if _, ok := sceneFromState(`{"isSaveLoaded":true,"sceneNum":2,"curRoomNum":-1}`); ok {
		t.Fatal("invalid rooms must not participate")
	}
}

func TestFullSyncPacketValidation(t *testing.T) {
	key := sceneKey{seed: 1, scene: 17, room: 3}
	lease := sceneLease{Owner: 4, Epoch: 7}
	state := `{"version":1,"scene":17,"room":3,"seed":1,"epoch":7,"state":{}}`
	if !validFullSyncPacket(state, "FULLSYNC_GOHMA_STATE", key, lease, 4) {
		t.Fatal("owner snapshot rejected")
	}
	if validFullSyncPacket(state, "FULLSYNC_GOHMA_STATE", key, lease, 8) {
		t.Fatal("non-owner snapshot accepted")
	}
	hit := `{"version":1,"scene":17,"room":3,"seed":1,"epoch":7,"flags":1,"damage":2}`
	if !validFullSyncPacket(hit, "FULLSYNC_GOHMA_HIT", key, lease, 8) ||
		validFullSyncPacket(hit, "FULLSYNC_GOHMA_HIT", key, lease, 4) ||
		validFullSyncPacket(hit, "FULLSYNC_GOHMA_HIT", key, sceneLease{4,8}, 8) ||
		validFullSyncPacket(hit, "FULLSYNC_GOHMA_HIT", sceneKey{seed: 1, scene: 17, room: 4}, lease, 8) {
		t.Fatal("hit scope validation failed")
	}
}

func TestLarvaPacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 17, room: 3}
	lease := sceneLease{Owner: 4, Epoch: 7}
	valid := `{"version":1,"scene":17,"room":3,"seed":1,"epoch":7,"child":2,"flags":1,"damage":0}`
	if !validFullSyncPacket(valid, "FULLSYNC_LARVA_HIT", key, lease, 8) {
		t.Fatal("valid child hit rejected")
	}
	invalid := `{"version":1,"scene":17,"room":3,"seed":1,"epoch":7,"child":3,"flags":1,"damage":0}`
	if validFullSyncPacket(invalid, "FULLSYNC_LARVA_HIT", key, lease, 8) {
		t.Fatal("invalid child index accepted")
	}
}

func TestDodongoPacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 18, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	bomb := `{"version":1,"scene":18,"room":0,"seed":1,"epoch":7,"position":[-890,-1523,-3304]}`
	if !validFullSyncPacket(bomb, "FULLSYNC_DODONGO_BOMB", key, lease, 8) ||
		validFullSyncPacket(bomb, "FULLSYNC_DODONGO_BOMB", key, lease, 4) {
		t.Fatal("bomb intent authority check failed")
	}
	bad := `{"version":1,"scene":18,"room":0,"seed":1,"epoch":7,"position":[-890,999999,-3304]}`
	if validFullSyncPacket(bad, "FULLSYNC_DODONGO_BOMB", key, lease, 8) {
		t.Fatal("out-of-bounds bomb accepted")
	}
	hit := `{"version":1,"scene":18,"room":0,"seed":1,"epoch":7,"limb":0,"flags":256,"damage":0}`
	if !validFullSyncPacket(hit, "FULLSYNC_DODONGO_HIT", key, lease, 8) {
		t.Fatal("valid sword hit rejected")
	}
}

package main

import (
	"testing"
	"time"
)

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

func TestSceneLeaseExpiry(t *testing.T) {
	var registry sceneRegistry
	key := sceneKey{seed: 1, scene: 17, room: 0, build: "a"}
	now := time.Unix(1000, 0)
	first := registry.electAt(key, []uint64{4}, now)
	renewed := registry.electAt(key, []uint64{4, 8}, now.Add(10*time.Second))
	if renewed != first {
		t.Fatal("active lease changed")
	}
	second := registry.electAt(key, []uint64{4}, now.Add(26*time.Second))
	if second.Owner != 4 || second.Epoch <= first.Epoch {
		t.Fatal("expired owner must receive a new epoch")
	}
	other := key
	other.build = "b"
	registry.electAt(other, []uint64{8}, now.Add(26*time.Second))
	registry.electAt(key, []uint64{4}, now.Add(60*time.Second))
	if _, ok := registry.leases[other]; ok {
		t.Fatal("inactive build-specific lease was not pruned")
	}
}

func TestFullSyncRejectMalformedNumbers(t *testing.T) {
	key := sceneKey{seed: 1, scene: 17, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	for _, packet := range []string{
		`{"version":1,"scene":17,"room":0,"seed":1,"epoch":7,"flags":1.5,"damage":0}`,
		`{"version":1,"scene":17,"room":0,"seed":1,"epoch":7,"flags":"1","damage":0}`,
		`{"version":1,"scene":17,"room":0,"seed":1,"epoch":7,"flags":1}`,
		`{"version":1,"scene":17,"room":0,"seed":1,"epoch":7.2,"flags":1,"damage":0}`,
		`{"version":1,"scene":17.5,"room":0,"seed":1,"epoch":7,"flags":1,"damage":0}`,
	} {
		if validFullSyncPacket(packet, "FULLSYNC_GOHMA_HIT", key, lease, 8) {
			t.Fatalf("malformed packet accepted: %s", packet)
		}
	}
}

func TestKeesePacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	state := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"state":{}}`
	hit := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"flags":256,"damage":0}`
	contact := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25}`
	if !validFullSyncPacket(state, "FULLSYNC_KEESE_STATE", key, lease, 4) ||
		validFullSyncPacket(state, "FULLSYNC_KEESE_STATE", key, lease, 8) ||
		!validFullSyncPacket(hit, "FULLSYNC_KEESE_HIT", key, lease, 8) ||
		!validFullSyncPacket(contact, "FULLSYNC_KEESE_CONTACT", key, lease, 8) ||
		validFullSyncPacket(contact, "FULLSYNC_KEESE_CONTACT", key, lease, 4) {
		t.Fatal("Keese ownership validation failed")
	}
	for _, malformed := range []string{
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":0,"state":{}}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":1.5,"state":{}}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":16777217,"state":{}}`,
	} {
		if validFullSyncPacket(malformed, "FULLSYNC_KEESE_STATE", key, lease, 4) {
			t.Fatal("invalid map actor identity accepted")
		}
	}
}

func TestGenericEnemyPacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	state := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":27,"state":{}}`
	hit := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":85,"flags":256,"damage":0,"element":6}`
	contact := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":27,"bounced":false}`
	if !validFullSyncPacket(state, "FULLSYNC_ENEMY_STATE", key, lease, 4) ||
		validFullSyncPacket(state, "FULLSYNC_ENEMY_STATE", key, lease, 8) ||
		!validFullSyncPacket(hit, "FULLSYNC_ENEMY_HIT", key, lease, 8) ||
		validFullSyncPacket(hit, "FULLSYNC_ENEMY_HIT", key, lease, 4) ||
		!validFullSyncPacket(contact, "FULLSYNC_ENEMY_CONTACT", key, lease, 8) {
		t.Fatal("generic enemy authority validation failed")
	}
	for _, invalid := range []string{
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":999,"state":{}}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":85,"flags":256,"damage":0,"element":32}`,
	} {
		if validFullSyncPacket(invalid, "FULLSYNC_ENEMY_STATE", key, lease, 4) ||
			validFullSyncPacket(invalid, "FULLSYNC_ENEMY_HIT", key, lease, 8) {
			t.Fatal("invalid enemy packet accepted")
		}
	}
}

func TestTransientFlagScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0, build: "a"}
	p := `{"version":1,"scene":5,"room":0,"seed":1,"flagKind":"switch","flag":56,"set":true}`
	if !validFullSyncTempFlag(p, key) {
		t.Fatal("valid room switch rejected")
	}
	for _, bad := range []string{
		`{"version":1,"scene":5,"room":0,"seed":1,"flagKind":"switch","flag":64,"set":true}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"flagKind":"clear","flag":32,"set":true}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"flagKind":"switch","flag":56,"set":1}`,
		`{"version":1,"scene":5,"room":1,"seed":1,"flagKind":"switch","flag":56,"set":true}`,
	} {
		if validFullSyncTempFlag(bad, key) {
			t.Fatal("malformed or out-of-scope transient flag accepted")
		}
	}
	other := key
	other.room = 1
	if sameTransientFlagScope(key, other, true) || !sameTransientFlagScope(key, other, false) {
		t.Fatal("room and scene lifetimes must remain distinct")
	}
	other.seed = 2
	if sameTransientFlagScope(key, other, false) {
		t.Fatal("different seed accepted")
	}
}

func TestGuayPacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	state := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":448,"state":{}}`
	if !validFullSyncPacket(state, "FULLSYNC_ENEMY_STATE", key, lease, 4) ||
		validFullSyncPacket(state, "FULLSYNC_ENEMY_STATE", key, lease, 8) {
		t.Fatal("Guay authority validation failed")
	}
	hit := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":448,"flags":256,"damage":0,"element":8}`
	if validFullSyncPacket(hit, "FULLSYNC_ENEMY_HIT", key, lease, 8) {
		t.Fatal("out-of-range collider element accepted")
	}
}

func TestFullSyncHeartbeat(t *testing.T) {
	now := time.Unix(100, 0)
	if freshFullSyncHeartbeat(time.Time{}, now) ||
		freshFullSyncHeartbeat(now.Add(-6*time.Second), now) ||
		freshFullSyncHeartbeat(now.Add(time.Second), now) ||
		!freshFullSyncHeartbeat(now.Add(-time.Second), now) {
		t.Fatal("incorrect authority heartbeat expiry")
	}
}

func TestCylinderEnemyHitSlots(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	biri := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":52,"flags":256,"damage":0,"element":0}`
	wolfTail := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":26,"actorType":431,"flags":256,"damage":0,"element":5}`
	wolfInvalid := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":26,"actorType":431,"flags":256,"damage":0,"element":6}`
	biriInvalid := `{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":52,"flags":256,"damage":0,"element":1}`
	if !validFullSyncPacket(biri, "FULLSYNC_ENEMY_HIT", key, lease, 8) ||
		!validFullSyncPacket(wolfTail, "FULLSYNC_ENEMY_HIT", key, lease, 8) ||
		validFullSyncPacket(wolfTail, "FULLSYNC_ENEMY_HIT", key, lease, 4) ||
		validFullSyncPacket(wolfInvalid, "FULLSYNC_ENEMY_HIT", key, lease, 8) ||
		validFullSyncPacket(biriInvalid, "FULLSYNC_ENEMY_HIT", key, lease, 8) {
		t.Fatal("cylinder hit-slot validation failed")
	}
}

func TestSkulltulaStalchildSlots(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	for _, tc := range []struct{ packet string; valid bool }{
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":55,"flags":256,"damage":0,"element":2}`, true},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":55,"flags":256,"damage":0,"element":3}`, false},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":26,"actorType":432,"flags":256,"damage":0,"element":1}`, true},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":26,"actorType":432,"flags":256,"damage":0,"element":2}`, false},
	} {
		if validFullSyncPacket(tc.packet, "FULLSYNC_ENEMY_HIT", key, lease, 8) != tc.valid {
			t.Fatalf("incorrect hit-slot decision: %s", tc.packet)
		}
	}
}

func TestPolygonEnemyPacketScope(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	for _, tc := range []struct{ packet, kind string; sender uint64; valid bool }{
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":2,"flags":256,"damage":0,"element":1}`, "FULLSYNC_ENEMY_HIT", 8, true},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":2,"flags":256,"damage":0,"element":2}`, "FULLSYNC_ENEMY_HIT", 8, false},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"flags":256,"damage":0,"element":8}`, "FULLSYNC_ENEMY_HIT", 8, true},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"flags":256,"damage":0,"element":9}`, "FULLSYNC_ENEMY_HIT", 8, false},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":123,"position":[10,20,30]}`, "FULLSYNC_ENEMY_BOMB", 8, true},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":123,"position":[10,20,30]}`, "FULLSYNC_ENEMY_BOMB", 4, false},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":2,"request":123,"position":[10,20,30]}`, "FULLSYNC_ENEMY_BOMB", 8, false},
		{`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":123,"position":[10,20,100001]}`, "FULLSYNC_ENEMY_BOMB", 8, false},
	} {
		if validFullSyncPacket(tc.packet, tc.kind, key, lease, tc.sender) != tc.valid {
			t.Fatalf("incorrect polygon or bomb intent decision: %s", tc.packet)
		}
	}
}

func TestEnemyBombRequestIdentity(t *testing.T) {
	key := sceneKey{seed: 1, scene: 5, room: 0}
	lease := sceneLease{Owner: 4, Epoch: 7}
	for _, bad := range []string{
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"position":[10,20,30]}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":0,"position":[10,20,30]}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":1.5,"position":[10,20,30]}`,
		`{"version":1,"scene":5,"room":0,"seed":1,"epoch":7,"actor":25,"actorType":18,"request":4294967296,"position":[10,20,30]}`,
	} {
		if validFullSyncPacket(bad, "FULLSYNC_ENEMY_BOMB", key, lease, 8) {
			t.Fatalf("invalid bomb request identity accepted: %s", bad)
		}
	}
}

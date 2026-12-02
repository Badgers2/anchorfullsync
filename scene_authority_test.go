package main

import "testing"

func TestSceneAuthorityElection(t *testing.T) {
	var registry sceneRegistry
	key := sceneKey{1, 2, 3}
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
	a := registry.elect(sceneKey{1, 2, 3}, []uint64{4})
	b := registry.elect(sceneKey{1, 2, 4}, []uint64{8})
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

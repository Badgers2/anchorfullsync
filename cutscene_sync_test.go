package main

import "testing"

func TestFullSyncCutsceneCamera(t *testing.T) {
	key := sceneKey{seed: 3, scene: 5, room: 2, build: "test"}
	valid := `{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":false,"eye":[0,20,30],"at":[0,0,0],"up":[0,1,0],"fov":60}`
	if !validFullSyncCutscene(valid, key) {
		t.Fatal("valid cutscene camera rejected")
	}
	for _, bad := range []string{
		`{"version":1,"seed":3,"scene":5,"room":3,"layer":0,"age":1,"serial":1,"ended":true}`,
		`{"version":1,"seed":4,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":true}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":2,"serial":1,"ended":true}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":0,"ended":true}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":1}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":false,"eye":[0,0,0],"at":[0,0,0],"up":[0,1,0],"fov":60}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":false,"eye":[0,0,0],"at":[0,1,0],"up":[0,1,0],"fov":60}`,
		`{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":false,"eye":[0,20,30],"at":[0,0,0],"up":[0,1,0],"fov":200}`,
	} {
		if validFullSyncCutscene(bad, key) {
			t.Fatalf("invalid camera accepted: %s", bad)
		}
	}
	end := `{"version":1,"seed":3,"scene":5,"room":2,"layer":0,"age":1,"serial":1,"ended":true}`
	if !validFullSyncCutscene(end, key) {
		t.Fatal("valid end rejected")
	}
	key.room = 1
	if validFullSyncCutscene(valid, key) || validFullSyncCutscene(end, key) {
		t.Fatal("cross-room camera accepted")
	}
}

func TestCutsceneLayoutScope(t *testing.T) {
	packet := `{"layer":2,"age":1}`
	if !cutsceneLayoutMatches(packet, `{"sceneLayer":2,"linkAge":1}`) {
		t.Fatal("matching layout rejected")
	}
	for _, state := range []string{
		`{"sceneLayer":2,"linkAge":0}`,
		`{"sceneLayer":3,"linkAge":1}`,
		`{"sceneLayer":2}`,
		`{"sceneLayer":2.5,"linkAge":1}`,
	} {
		if cutsceneLayoutMatches(packet, state) {
			t.Fatalf("mismatched layout accepted: %s", state)
		}
	}
}

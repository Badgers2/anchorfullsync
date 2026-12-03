package main

import (
	"math"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func cutsceneCameraVector(packet, field string, limit float64) ([3]float64, bool) {
	var result [3]float64
	v := gjson.Get(packet, field)
	if !v.IsArray() || len(v.Array()) != 3 {
		return result, false
	}
	for i, n := range v.Array() {
		if n.Type != gjson.Number || math.IsNaN(n.Float()) || math.IsInf(n.Float(), 0) || math.Abs(n.Float()) > limit {
			return result, false
		}
		result[i] = n.Float()
	}
	return result, true
}

// Camera packets are live presentation only. No lease is required: any
// teammate can initiate a native cutscene. The server never queues a camera
// packet or routes it to a different room, seed, team or game build.
func validFullSyncCutscene(packet string, key sceneKey) bool {
	if len(packet) > 2048 || !gjson.Valid(packet) ||
		!fullSyncInteger(gjson.Get(packet, "version"), 1, 1) ||
		!fullSyncInteger(gjson.Get(packet, "seed"), 0, 4294967295) ||
		!fullSyncInteger(gjson.Get(packet, "scene"), 0, 123) ||
		!fullSyncInteger(gjson.Get(packet, "room"), 0, 127) ||
		!fullSyncInteger(gjson.Get(packet, "layer"), 0, 255) ||
		!fullSyncInteger(gjson.Get(packet, "age"), 0, 1) ||
		!fullSyncInteger(gjson.Get(packet, "serial"), 1, 4294967295) ||
		gjson.Get(packet, "scene").Int() != key.scene ||
		gjson.Get(packet, "room").Int() != key.room ||
		gjson.Get(packet, "seed").Uint() != key.seed {
		return false
	}
	ended := gjson.Get(packet, "ended")
	if ended.Type != gjson.True && ended.Type != gjson.False {
		return false
	}
	if ended.Bool() {
		return true
	}
	eye, eyeOK := cutsceneCameraVector(packet, "eye", 100000)
	at, atOK := cutsceneCameraVector(packet, "at", 100000)
	up, upOK := cutsceneCameraVector(packet, "up", 2)
	fov := gjson.Get(packet, "fov")
	if !eyeOK || !atOK || !upOK || fov.Type != gjson.Number ||
		math.IsNaN(fov.Float()) || math.IsInf(fov.Float(), 0) || fov.Float() < 10 || fov.Float() > 120 {
		return false
	}
	var length, upLength, dot float64
	for i := range eye {
		diff := at[i] - eye[i]
		length += diff * diff
		upLength += up[i] * up[i]
		dot += diff * up[i]
	}
	return length > .01 && upLength > .01 && upLength < 4 && dot*dot < length*upLength*.9999
}

func cutsceneLayoutMatches(packet, state string) bool {
	layer, age := gjson.Get(state, "sceneLayer"), gjson.Get(state, "linkAge")
	return fullSyncInteger(layer, 0, 255) && fullSyncInteger(age, 0, 1) &&
		layer.Int() == gjson.Get(packet, "layer").Int() &&
		age.Int() == gjson.Get(packet, "age").Int()
}

func (c *Client) handleFullSyncCutscene(packet string) {
	c.mu.Lock()
	state := c.state
	c.mu.Unlock()
	if !cutsceneLayoutMatches(packet, state) {
		return
	}
	team, key, members, ok := c.fullSyncMembers()
	if !ok || team == nil || !validFullSyncCutscene(packet, key) {
		return
	}
	senderPresent := false
	for _, member := range members {
		if member.id == c.id {
			senderPresent = true
			break
		}
	}
	if !senderPresent {
		return
	}
	// Ignore all client-supplied target/queue metadata and stamp identity.
	packet, _ = sjson.Set(packet, "clientId", c.id)
	packet, _ = sjson.Delete(packet, "addToQueue")
	packet, _ = sjson.Delete(packet, "targetTeamId")
	packet, _ = sjson.Delete(packet, "targetClientId")
	for _, member := range members {
		if member.id == c.id {
			continue
		}
		member.mu.Lock()
		targetKey, valid := sceneFromState(member.state)
		matching := valid && targetKey == key && member.conn != nil &&
			member.team == team && gjson.Get(member.state, "fullSync").Bool() &&
			cutsceneLayoutMatches(packet, member.state)
		member.mu.Unlock()
		if matching {
			member.sendPacket(packet)
		}
	}
}

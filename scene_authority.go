package main

import (
	"encoding/json"
	"math"
	"time"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func sceneFromState(state string) (sceneKey, bool) {
	if !gjson.Get(state, "isSaveLoaded").Bool() {
		return sceneKey{}, false
	}
	scene := gjson.Get(state, "sceneNum")
	room := gjson.Get(state, "curRoomNum")
	if !fullSyncInteger(scene, 0, 123) || !fullSyncInteger(room, 0, 127) || !fullSyncInteger(gjson.Get(state, "seed"), 0, 4294967295) {
		return sceneKey{}, false
	}
	return sceneKey{gjson.Get(state, "seed").Uint(), scene.Int(), room.Int(), gjson.Get(state, "clientVersion").String()}, true
}

// FullSync packets are restricted to opted-in clients in the same team,
// seed, scene, room and build. Serialize membership decisions per team.
const fullSyncHeartbeatTimeout = 5 * time.Second

func freshFullSyncHeartbeat(last, now time.Time) bool {
	return !last.IsZero() && !last.After(now) && now.Sub(last) <= fullSyncHeartbeatTimeout
}

func (c *Client) fullSyncMembers() (*Team, sceneKey, []*Client, bool) {
	c.mu.Lock()
	team, state := c.team, c.state
	c.mu.Unlock()
	key, valid := sceneFromState(state)
	if team == nil || !valid || !gjson.Get(state, "fullSync").Bool() {
		return nil, sceneKey{}, nil, false
	}
	version := gjson.Get(state, "clientVersion").String()
	members := make([]*Client, 0)
	c.room.clients.Range(func(_, value interface{}) bool {
		other := value.(*Client)
		other.mu.Lock()
		otherKey, ok := sceneFromState(other.state)
		if other.conn != nil && other.team == team && ok && otherKey == key &&
			freshFullSyncHeartbeat(other.fullSyncHeartbeat, time.Now()) &&
			gjson.Get(other.state, "fullSync").Bool() &&
			gjson.Get(other.state, "clientVersion").String() == version {
			members = append(members, other)
		}
		other.mu.Unlock()
		return true
	})
	return team, key, members, true
}

func (c *Client) handleFullSync(packet string, kind string) {
	c.mu.Lock()
	if kind == "FULLSYNC_REQUEST_SCENE_AUTHORITY" {
		c.fullSyncHeartbeat = time.Now()
	}
	team := c.team
	c.mu.Unlock()
	if team == nil {
		return
	}
	team.scenes.routeMu.Lock()
	defer team.scenes.routeMu.Unlock()
	currentTeam, key, members, valid := c.fullSyncMembers()
	if !valid || currentTeam != team {
		return
	}
	ids := make([]uint64, 0, len(members))
	senderPresent := false
	for _, member := range members {
		ids = append(ids, member.id)
		senderPresent = senderPresent || member.id == c.id
	}
	if !senderPresent {
		return
	}
	lease := team.scenes.elect(key, ids)
	if kind == "FULLSYNC_REQUEST_SCENE_AUTHORITY" {
		data, err := json.Marshal(map[string]interface{}{
			"type": "FULLSYNC_SCENE_AUTHORITY", "version": 1,
			"seed": key.seed, "scene": key.scene, "room": key.room,
			"owner": lease.Owner, "epoch": lease.Epoch,
		})
		if err == nil {
			c.sendPacket(string(data))
		}
		return
	}
	if !validFullSyncPacket(packet, kind, key, lease, c.id) {
		return
	}
	// Stamp sender identity and route only to the encounter participants.
	// These ephemeral packets must never enter the persistent save queue.
	packet, _ = sjson.Set(packet, "clientId", c.id)
	for _, member := range members {
		if member.id == c.id {
			continue
		}
		if (kind == "FULLSYNC_GOHMA_HIT" || kind == "FULLSYNC_LARVA_HIT" ||
			kind == "FULLSYNC_DODONGO_HIT" || kind == "FULLSYNC_DODONGO_BOMB" ||
			kind == "FULLSYNC_KEESE_HIT" || kind == "FULLSYNC_KEESE_CONTACT" ||
			kind == "FULLSYNC_ENEMY_HIT" || kind == "FULLSYNC_ENEMY_CONTACT" ||
			kind == "FULLSYNC_ENEMY_BOMB") && member.id != lease.Owner {
			continue
		}
		member.sendPacket(packet)
	}
}

func fullSyncInteger(v gjson.Result, min, max float64) bool {
	return v.Type == gjson.Number && !math.IsNaN(v.Float()) && !math.IsInf(v.Float(), 0) &&
		v.Float() >= min && v.Float() <= max && v.Float() == math.Trunc(v.Float())
}

func validFullSyncPacket(packet string, kind string, key sceneKey, lease sceneLease, sender uint64) bool {
	if len(packet) > 8192 || !gjson.Valid(packet) || lease.Owner == 0 ||
		gjson.Get(packet, "epoch").Uint() != lease.Epoch ||
		!fullSyncInteger(gjson.Get(packet, "scene"), 0, 123) || !fullSyncInteger(gjson.Get(packet, "room"), 0, 127) ||
		!fullSyncInteger(gjson.Get(packet, "seed"), 0, 4294967295) || !fullSyncInteger(gjson.Get(packet, "version"), 1, 1) ||
		!fullSyncInteger(gjson.Get(packet, "epoch"), 1, 9007199254740991) ||
		gjson.Get(packet, "scene").Int() != key.scene ||
		gjson.Get(packet, "room").Int() != key.room ||
		gjson.Get(packet, "seed").Uint() != key.seed ||
		gjson.Get(packet, "version").Int() != 1 {
		return false
	}
	if kind == "FULLSYNC_KEESE_STATE" || kind == "FULLSYNC_KEESE_HIT" || kind == "FULLSYNC_KEESE_CONTACT" {
		if !fullSyncInteger(gjson.Get(packet, "actor"), 1, 16777216) {
			return false
		}
	}
	if kind == "FULLSYNC_ENEMY_STATE" || kind == "FULLSYNC_ENEMY_HIT" || kind == "FULLSYNC_ENEMY_CONTACT" || kind == "FULLSYNC_ENEMY_BOMB" {
		actorType := gjson.Get(packet, "actorType")
		if !fullSyncInteger(gjson.Get(packet, "actor"), 1, 16777216) ||
			!fullSyncInteger(actorType, 0, 511) {
			return false
		}
		// A new actor type must have a client-side native combat adapter.
		switch actorType.Int() {
		case 0x1B, 0x55, 0x1C0, 0x34, 0x1AF, 0x37, 0x1B0, 0x02, 0x12: // Supported native enemy adapters
		default:
			return false
		}
	}
	switch kind {
	case "FULLSYNC_GOHMA_STATE", "FULLSYNC_GOHMA_HIT", "FULLSYNC_LARVA_STATE", "FULLSYNC_LARVA_HIT":
		if key.scene != 0x11 {
			return false
		}
	case "FULLSYNC_DODONGO_STATE", "FULLSYNC_DODONGO_HIT", "FULLSYNC_DODONGO_BOMB":
		if key.scene != 0x12 {
			return false
		}
	}
	if kind == "FULLSYNC_LARVA_STATE" || kind == "FULLSYNC_LARVA_HIT" {
		child := gjson.Get(packet, "child")
		if child.Type != gjson.Number || child.Float() != float64(child.Int()) || child.Int() < 0 || child.Int() > 2 {
			return false
		}
	}
	switch kind {
	case "FULLSYNC_GOHMA_STATE", "FULLSYNC_LARVA_STATE", "FULLSYNC_DODONGO_STATE", "FULLSYNC_KEESE_STATE", "FULLSYNC_ENEMY_STATE":
		return sender == lease.Owner && gjson.Get(packet, "state").IsObject()
	case "FULLSYNC_DODONGO_BOMB", "FULLSYNC_ENEMY_BOMB":
		if kind == "FULLSYNC_ENEMY_BOMB" && (gjson.Get(packet, "actorType").Int() != 0x12 ||
			!fullSyncInteger(gjson.Get(packet, "request"), 1, 4294967295)) {
			return false
		}
		if sender == lease.Owner || !gjson.Get(packet, "position").IsArray() {
			return false
		}
		coords := gjson.Get(packet, "position").Array()
		if len(coords) != 3 {
			return false
		}
		for _, n := range coords {
			if n.Type != gjson.Number || math.IsNaN(n.Float()) || math.IsInf(n.Float(), 0) || n.Float() < -100000 || n.Float() > 100000 {
				return false
			}
		}
		return true
	case "FULLSYNC_KEESE_CONTACT":
		return sender != lease.Owner
	case "FULLSYNC_ENEMY_CONTACT":
		bounce := gjson.Get(packet, "bounced")
		return sender != lease.Owner && (bounce.Type == gjson.True || bounce.Type == gjson.False)
	case "FULLSYNC_GOHMA_HIT", "FULLSYNC_LARVA_HIT", "FULLSYNC_DODONGO_HIT", "FULLSYNC_KEESE_HIT", "FULLSYNC_ENEMY_HIT":
		if kind == "FULLSYNC_ENEMY_HIT" {
			maxElement := 0
			switch gjson.Get(packet, "actorType").Int() {
			case 0x55: // Deku Baba
				maxElement = 6
			case 0x1AF: // Wolfos: four spheres, body cylinder, tail cylinder
				maxElement = 5
			case 0x37: // Ceiling Skulltula: body, rear, front shield
				maxElement = 2
			case 0x1B0, 0x02: // Stalchild and Stalfos body/shield
				maxElement = 1
			case 0x12: // Ordinary Dodongo: six body spheres, three armor triangles
				maxElement = 8
			}
			if !fullSyncInteger(gjson.Get(packet, "element"), 0, float64(maxElement)) {
				return false
			}
		}
		if kind == "FULLSYNC_DODONGO_HIT" {
			limb := gjson.Get(packet, "limb")
			if limb.Type != gjson.Number || limb.Float() != float64(limb.Int()) || limb.Int() < 0 || limb.Int() > 18 {
				return false
			}
		}
		return sender != lease.Owner && fullSyncInteger(gjson.Get(packet, "flags"), 1, 4294967295) &&
			fullSyncInteger(gjson.Get(packet, "damage"), 0, 8)
	}
	return false
}

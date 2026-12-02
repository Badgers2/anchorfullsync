package main

import (
	"encoding/json"
	"sync"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Scene authority is scoped to a team, seed, scene and room. The server
// coordinates ownership; the owning game client will simulate actors.
type sceneKey struct {
	seed uint64
	scene int64
	room int64
	build string
}

type sceneLease struct {
	Owner uint64 `json:"owner"`
	Epoch uint64 `json:"epoch"`
}

type sceneRegistry struct {
	routeMu sync.Mutex
	mu sync.Mutex
	leases map[sceneKey]sceneLease
	nextEpoch uint64
}

func (r *sceneRegistry) elect(key sceneKey, members []uint64) sceneLease {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.leases == nil {
		r.leases = make(map[sceneKey]sceneLease)
	}
	old := r.leases[key]
	var owner uint64
	for _, id := range members {
		if id != 0 && (owner == 0 || id < owner) {
			owner = id
		}
		if old.Owner != 0 && id == old.Owner {
			return old
		}
	}
	if owner == 0 {
		delete(r.leases, key)
		return sceneLease{}
	}
	r.nextEpoch++
	lease := sceneLease{Owner: owner, Epoch: r.nextEpoch}
	r.leases[key] = lease
	return lease
}

func sceneFromState(state string) (sceneKey, bool) {
	if !gjson.Get(state, "isSaveLoaded").Bool() {
		return sceneKey{}, false
	}
	scene := gjson.Get(state, "sceneNum")
	room := gjson.Get(state, "curRoomNum")
	if !scene.Exists() || !room.Exists() || scene.Int() < 0 || scene.Int() >= 124 || room.Int() < 0 || room.Int() > 127 {
		return sceneKey{}, false
	}
	return sceneKey{gjson.Get(state, "seed").Uint(), scene.Int(), room.Int(), gjson.Get(state, "clientVersion").String()}, true
}

// FullSync packets are restricted to opted-in clients in the same team,
// seed, scene, room and build. Serialize membership decisions per team.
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
			kind == "FULLSYNC_DODONGO_HIT" || kind == "FULLSYNC_DODONGO_BOMB") && member.id != lease.Owner {
			continue
		}
		member.sendPacket(packet)
	}
}

func validFullSyncPacket(packet string, kind string, key sceneKey, lease sceneLease, sender uint64) bool {
	if len(packet) > 8192 || !gjson.Valid(packet) || lease.Owner == 0 ||
		gjson.Get(packet, "epoch").Uint() != lease.Epoch ||
		!gjson.Get(packet, "scene").Exists() || !gjson.Get(packet, "room").Exists() ||
		gjson.Get(packet, "scene").Int() != key.scene ||
		gjson.Get(packet, "room").Int() != key.room ||
		gjson.Get(packet, "seed").Uint() != key.seed ||
		gjson.Get(packet, "version").Int() != 1 {
		return false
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
	case "FULLSYNC_GOHMA_STATE", "FULLSYNC_LARVA_STATE", "FULLSYNC_DODONGO_STATE":
		return sender == lease.Owner && gjson.Get(packet, "state").IsObject()
	case "FULLSYNC_DODONGO_BOMB":
		if sender == lease.Owner || !gjson.Get(packet, "position").IsArray() {
			return false
		}
		coords := gjson.Get(packet, "position").Array()
		if len(coords) != 3 {
			return false
		}
		for _, n := range coords {
			if n.Type != gjson.Number || n.Float() < -100000 || n.Float() > 100000 {
				return false
			}
		}
		return true
	case "FULLSYNC_GOHMA_HIT", "FULLSYNC_LARVA_HIT", "FULLSYNC_DODONGO_HIT":
		if kind == "FULLSYNC_DODONGO_HIT" {
			limb := gjson.Get(packet, "limb")
			if limb.Type != gjson.Number || limb.Float() != float64(limb.Int()) || limb.Int() < 0 || limb.Int() > 18 {
				return false
			}
		}
		flags := gjson.Get(packet, "flags").Uint()
		damage := gjson.Get(packet, "damage").Int()
		return sender != lease.Owner && flags > 0 && flags <= 0xffffffff && damage >= 0 && damage <= 8
	}
	return false
}

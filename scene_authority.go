package main

import (
	"encoding/json"
	"sync"

	"github.com/tidwall/gjson"
)

// Scene authority is scoped to a team, seed, scene and room. The server
// coordinates ownership; the owning game client will simulate actors.
type sceneKey struct {
	seed uint64
	scene int64
	room int64
}

type sceneLease struct {
	Owner uint64 `json:"owner"`
	Epoch uint64 `json:"epoch"`
}

type sceneRegistry struct {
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
	return sceneKey{gjson.Get(state, "seed").Uint(), scene.Int(), room.Int()}, true
}

// Request-only protocol until clients implement actor replication. No world
// state mutation is accepted here.
func (c *Client) handleSceneAuthorityRequest() {
	c.mu.Lock()
	team, state := c.team, c.state
	c.mu.Unlock()
	key, valid := sceneFromState(state)
	if team == nil || !valid {
		return
	}
	members := make([]uint64, 0)
	c.room.clients.Range(func(_, value interface{}) bool {
		other := value.(*Client)
		other.mu.Lock()
		otherKey, ok := sceneFromState(other.state)
		if other.conn != nil && other.team == team && ok && otherKey == key {
			members = append(members, other.id)
		}
		other.mu.Unlock()
		return true
	})
	lease := team.scenes.elect(key, members)
	data, err := json.Marshal(map[string]interface{}{
		"type": "FULLSYNC_SCENE_AUTHORITY",
		"version": 1,
		"seed": key.seed,
		"scene": key.scene,
		"room": key.room,
		"owner": lease.Owner,
		"epoch": lease.Epoch,
	})
	if err == nil {
		c.sendPacket(string(data))
	}
}

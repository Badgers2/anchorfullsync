package main

import (
	"sync"
	"time"
)

// Scene ownership is scoped to one team, seed, scene, room and client build.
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

const sceneLeaseTTL = 15 * time.Second

type activeSceneLease struct {
	lease sceneLease
	lastSeen time.Time
}

type sceneRegistry struct {
	routeMu sync.Mutex
	mu sync.Mutex
	leases map[sceneKey]activeSceneLease
	nextEpoch uint64
	nextPrune time.Time
}

func (r *sceneRegistry) elect(key sceneKey, members []uint64) sceneLease {
	return r.electAt(key, members, time.Now())
}

func (r *sceneRegistry) electAt(key sceneKey, members []uint64, now time.Time) sceneLease {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.leases == nil {
		r.leases = make(map[sceneKey]activeSceneLease)
	}
	if !now.Before(r.nextPrune) {
		for k, entry := range r.leases {
			if now.Sub(entry.lastSeen) >= sceneLeaseTTL {
				delete(r.leases, k)
			}
		}
		r.nextPrune = now.Add(sceneLeaseTTL)
	}
	old, exists := r.leases[key]
	if exists && now.Sub(old.lastSeen) >= sceneLeaseTTL {
		delete(r.leases, key)
		old = activeSceneLease{}
	}
	var owner uint64
	for _, id := range members {
		if id != 0 && (owner == 0 || id < owner) {
			owner = id
		}
		if old.lease.Owner != 0 && id == old.lease.Owner {
			old.lastSeen = now
			r.leases[key] = old
			return old.lease
		}
	}
	if owner == 0 {
		delete(r.leases, key)
		return sceneLease{}
	}
	r.nextEpoch++
	lease := sceneLease{Owner: owner, Epoch: r.nextEpoch}
	r.leases[key] = activeSceneLease{lease: lease, lastSeen: now}
	return lease
}

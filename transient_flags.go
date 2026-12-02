package main

import (
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Temporary switches and collectibles belong to a loaded scene, not the
// saved team progression. Switches 0x38..0x3f reset on room unload.
func validFullSyncTempFlag(packet string, key sceneKey) bool {
	if len(packet) > 1024 || !gjson.Valid(packet) ||
		!fullSyncInteger(gjson.Get(packet, "version"), 1, 1) ||
		!fullSyncInteger(gjson.Get(packet, "seed"), 0, 4294967295) ||
		!fullSyncInteger(gjson.Get(packet, "scene"), 0, 123) ||
		!fullSyncInteger(gjson.Get(packet, "room"), 0, 127) ||
		!fullSyncInteger(gjson.Get(packet, "flag"), 32, 63) ||
		gjson.Get(packet, "seed").Uint() != key.seed ||
		gjson.Get(packet, "scene").Int() != key.scene ||
		gjson.Get(packet, "room").Int() != key.room {
		return false
	}
	kind, set := gjson.Get(packet, "flagKind"), gjson.Get(packet, "set")
	return kind.Type == gjson.String &&
		(kind.String() == "switch" || kind.String() == "collectible") &&
		(set.Type == gjson.True || set.Type == gjson.False)
}

func sameTransientFlagScope(source, target sceneKey, roomLocal bool) bool {
	return source.seed == target.seed && source.scene == target.scene &&
		source.build == target.build && (!roomLocal || source.room == target.room)
}

func (c *Client) handleFullSyncTempFlag(packet string) {
	c.mu.Lock()
	team, state, online := c.team, c.state, c.conn != nil
	c.mu.Unlock()
	key, ok := sceneFromState(state)
	if !online || team == nil || !ok || !gjson.Get(state, "fullSync").Bool() ||
		!validFullSyncTempFlag(packet, key) {
		return
	}
	roomLocal := gjson.Get(packet, "flagKind").String() == "switch" &&
		gjson.Get(packet, "flag").Int() >= 0x38
	packet, _ = sjson.Set(packet, "clientId", c.id)
	c.room.clients.Range(func(_, value interface{}) bool {
		other := value.(*Client)
		other.mu.Lock()
		target, loaded := sceneFromState(other.state)
		eligible := other != c && other.conn != nil && other.team == team &&
			loaded && gjson.Get(other.state, "fullSync").Bool() &&
			sameTransientFlagScope(key, target, roomLocal)
		other.mu.Unlock()
		if eligible {
			other.sendPacket(packet)
		}
		return true
	})
}

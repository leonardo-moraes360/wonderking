package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

// MissionInstanceMeta tracks ownership and lifecycle metadata for an active instanced [Mission Map].
type MissionInstanceMeta struct {
	InstanceKey string
	MapID       int
	PartyID     int
	OwnerCharID int
	CreatedAt   time.Time
}

// MissionMapManager coordinates isolated [Mission Map] instances per solo player or party,
// validating QuestIDCondition on entry and automatically cleaning up instances when empty.
type MissionMapManager struct {
	world     *World
	mu        sync.Mutex
	instances map[string]*MissionInstanceMeta
}

func (w *World) missionMaps() *MissionMapManager {
	raw := w.getOrInitExt("mission_maps", func() any {
		return &MissionMapManager{
			world:     w,
			instances: make(map[string]*MissionInstanceMeta),
		}
	})
	return raw.(*MissionMapManager)
}

// InstanceKeyForPlayer builds a deterministic isolation key:
// party members share a single instance per (mapID, partyID), while solo players get an isolated (mapID, charID) room.
func (m *MissionMapManager) InstanceKeyForPlayer(mapID, charID, partyID int) string {
	if partyID > 0 {
		return fmt.Sprintf("mission:%d:party:%d", mapID, partyID)
	}
	return fmt.Sprintf("mission:%d:char:%d", mapID, charID)
}

// ActiveInstanceCount returns the number of currently tracked active mission map instances.
func (m *MissionMapManager) ActiveInstanceCount() int {
	m.mu.Lock()
	n := len(m.instances)
	m.mu.Unlock()
	return n
}

// HasInstance reports whether an active mission map instance exists for instanceKey.
func (m *MissionMapManager) HasInstance(instanceKey string) bool {
	m.mu.Lock()
	_, ok := m.instances[instanceKey]
	m.mu.Unlock()
	if !ok {
		return false
	}
	_, alive := m.world.getInstanceRoom(instanceKey)
	return alive
}

// EnterMissionMap validates that targetMapID is a canonical [Mission Map], verifies QuestIDCondition (if > 0),
// creates or joins the isolated party/solo MapRoom (IsInstance=true, zero mob respawn, auto-destroy on empty),
// and transitions the player into it.
func (m *MissionMapManager) EnterMissionMap(sess *Session, seq int, targetMapID, questIDCondition int) (*MapRoom, error) {
	if sess == nil || m.world == nil {
		return nil, errors.New("sessão inválida")
	}
	if m.world.gameData == nil || !m.world.gameData.IsMissionMap(targetMapID) {
		return nil, fmt.Errorf("mapa %d não é um Mission Map", targetMapID)
	}
	if m.world.gameData.IsExcludedMap(targetMapID) {
		return nil, fmt.Errorf("mapa %d bloqueado pela política anti-P2W", targetMapID)
	}

	curRoom := m.world.sessionRoom(sess)
	if curRoom == nil {
		return nil, ErrPlayerNotInRoom
	}
	inGameID, _ := sess.InGameState()
	snap, ok := curRoom.PlayerSnapshot(inGameID)
	if !ok || snap.Char == nil {
		return nil, ErrPlayerNotInRoom
	}
	if snap.Dead || snap.Char.HP <= 0 {
		return nil, errors.New("personagem derrotado não pode entrar em Mission Map")
	}

	// Validate QuestIDCondition when present on the portal/entry.
	if questIDCondition > 0 {
		sq, has := snap.Char.Quests[questIDCondition]
		if !has || sq == nil || (sq.Status != "active" && sq.Status != "completed") {
			return nil, fmt.Errorf("quest obrigatória %d não está ativa ou concluída para entrar no Mission Map %d", questIDCondition, targetMapID)
		}
	}

	instKey := m.InstanceKeyForPlayer(targetMapID, snap.Char.CharID, snap.PartyID)
	instRoom, err := m.world.createInstanceRoom(targetMapID, instKey)
	if err != nil {
		return nil, err
	}

	// Ensure OnEmpty cleans up MissionMapManager metadata AND stops the MapRoom goroutine cleanly.
	m.mu.Lock()
	if _, tracked := m.instances[instKey]; !tracked {
		m.instances[instKey] = &MissionInstanceMeta{
			InstanceKey: instKey,
			MapID:       targetMapID,
			PartyID:     snap.PartyID,
			OwnerCharID: snap.Char.CharID,
			CreatedAt:   time.Now(),
		}
		instRoom.Do(func() {
			instRoom.OnEmpty = func(key string) {
				m.mu.Lock()
				delete(m.instances, key)
				m.mu.Unlock()
				m.world.destroyInstanceRoom(key)
			}
		})
	}
	m.mu.Unlock()

	if err := m.world.transitionPlayerToRoomWithSeq(sess, seq, instRoom, 0, 0); err != nil {
		// If the transition failed before anyone ever entered this freshly created room, avoid leaking it.
		var isEmpty bool
		instRoom.Do(func() {
			isEmpty = len(instRoom.players) == 0
		})
		if isEmpty {
			m.mu.Lock()
			delete(m.instances, instKey)
			m.mu.Unlock()
			m.world.destroyInstanceRoom(instKey)
		}
		return nil, err
	}

	return instRoom, nil
}

// handleMapChangeV2 handles portal-based map transitions with full QuestIDCondition validation
// and automatic [Mission Map] instancing (while staying 100% compatible with standard maps 300/301).
func (w *World) handleMapChangeV2(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil {
		return
	}
	inGameID, curMapID := sess.InGameState()
	if inGameID == 0 || curMapID == 0 {
		return
	}
	var req protocol.MapChangeReq
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}

	sendFail := func(errMsg string) {
		sess.Send(protocol.TypeMapChanged, seq, protocol.MapChangedResp{
			OK:        false,
			FromMapID: curMapID,
			MapID:     curMapID,
			Players:   []protocol.RemotePlayerState{},
			NPCs:      []protocol.NpcInstanceState{},
			Drops:     []protocol.DropState{},
			Error:     errMsg,
		})
	}

	if req.TargetMapID <= 0 || w.gameData.IsExcludedMap(req.TargetMapID) {
		sendFail(fmt.Sprintf("Portal inválido ou bloqueado para mapa %d.", req.TargetMapID))
		return
	}

	curRoom := w.sessionRoom(sess)
	if curRoom == nil {
		return
	}

	portal, hasPortal := cqFindPortalTo(curRoom.mapData, req.TargetMapID)
	if !hasPortal {
		// Allow clean exit from an instanced [Mission Map] back to its authoritative RespawnMapID.
		if curRoom.IsInstance {
			respawnID := w.ResolveRespawnMapID(curMapID)
			if req.TargetMapID == respawnID || req.TargetMapID == 300 {
				targetRoom, err := w.getOrCreateRoom(req.TargetMapID)
				if err != nil || targetRoom == nil {
					sendFail(fmt.Sprintf("Mapa destino %d indisponível.", req.TargetMapID))
					return
				}
				_ = w.transitionPlayerToRoomWithSeq(sess, seq, targetRoom, 0, 0)
				return
			}
		}
		sendFail(fmt.Sprintf("Portal inválido de mapa %d para %d.", curMapID, req.TargetMapID))
		return
	}

	// Mission Map entry via portal or canonical IsMissionMap flag.
	if portal.IsMissionMap || w.gameData.IsMissionMap(req.TargetMapID) {
		if _, err := w.missionMaps().EnterMissionMap(sess, seq, req.TargetMapID, portal.QuestCond); err != nil {
			sendFail(err.Error())
		}
		return
	}

	// Non-mission portal with QuestIDCondition.
	if portal.QuestCond > 0 {
		snap, ok := curRoom.PlayerSnapshot(inGameID)
		if !ok || snap.Char == nil {
			return
		}
		sq, has := snap.Char.Quests[portal.QuestCond]
		if !has || sq == nil || (sq.Status != "active" && sq.Status != "completed") {
			sendFail(fmt.Sprintf("Quest obrigatória %d necessária para atravessar este portal.", portal.QuestCond))
			return
		}
	}

	targetRoom, err := w.getOrCreateRoom(req.TargetMapID)
	if err != nil || targetRoom == nil {
		sendFail(fmt.Sprintf("Portal inválido de mapa %d para %d.", curMapID, req.TargetMapID))
		return
	}
	_ = w.transitionPlayerToRoomWithSeq(sess, seq, targetRoom, 0, 0)
}

func cqFindPortalTo(md *data.MapData, targetMapID int) (data.Portal, bool) {
	if md == nil {
		return data.Portal{}, false
	}
	for _, p := range md.Portals {
		if p.EndID == targetMapID {
			return p, true
		}
	}
	return data.Portal{}, false
}

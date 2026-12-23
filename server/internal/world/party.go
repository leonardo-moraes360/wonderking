package world

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
)

const (
	partyExtKey            = "social:party"
	defaultPartyMaxMembers = 4
	defaultPartyInviteTTL  = 60 * time.Second
	defaultPartyForumTTL   = 30 * time.Minute
	partyForumMaxTitleLen  = 80
)

type partyGroup struct {
	ID            int64
	ChannelKey    string
	LeaderCharID  int
	Members       []int // ordered charIDs, len <= maxMembers
	DropsMethod   int
	PaymentMethod int
	RoundRobinIdx int
}

type partyPendingInvite struct {
	PartyID       int64
	InviterCharID int
	InviterName   string
	TargetCharID  int
	ChannelKey    string
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

type partyForumEntry struct {
	ListingID    int64
	PartyID      int64
	ChannelKey   string
	LeaderCharID int
	LeaderName   string
	Title        string
	MapID        int
	MinLevel     int
	MaxLevel     int
	MemberCount  int
	MaxMembers   int
	ExpiresAt    time.Time
}

// PartyManager manages authoritative channel-scoped parties, pending invites,
// EXP split, drop loot distribution, and the Party Forum index.
// Locking rule: NEVER call MapRoom.Do / PlayerSnapshot while holding pm.mu!
type PartyManager struct {
	mu             sync.Mutex
	maxMembers     int
	inviteTTL      time.Duration
	forumTTL       time.Duration
	nextPartyID    atomic.Int64
	nextForumID    atomic.Int64
	parties        map[int64]*partyGroup
	charToParty    map[int]int64
	pendingInvites map[int]map[int]*partyPendingInvite // [targetCharID][inviterCharID]
	forumListings  map[int64]*partyForumEntry          // [listingID]
	forumByParty   map[int64]int64                     // [partyID] -> listingID
	forumByLeader  map[int]int64                       // [leaderCharID] -> listingID
	rng            *rand.Rand
}

func (w *World) partyManager() *PartyManager {
	return w.getOrInitExt(partyExtKey, func() any {
		maxMembers := defaultPartyMaxMembers
		inviteTTL := defaultPartyInviteTTL
		if w.gameData != nil {
			if sr := w.gameData.GetSocialRules(); sr != nil {
				if sr.Party.MaxMembers > 0 {
					maxMembers = sr.Party.MaxMembers
				}
				if sr.Party.InviteTTLSeconds > 0 {
					inviteTTL = time.Duration(sr.Party.InviteTTLSeconds) * time.Second
				}
			}
		}
		pm := &PartyManager{
			maxMembers:     maxMembers,
			inviteTTL:      inviteTTL,
			forumTTL:       defaultPartyForumTTL,
			parties:        make(map[int64]*partyGroup),
			charToParty:    make(map[int]int64),
			pendingInvites: make(map[int]map[int]*partyPendingInvite),
			forumListings:  make(map[int64]*partyForumEntry),
			forumByParty:   make(map[int64]int64),
			forumByLeader:  make(map[int]int64),
			rng:            rand.New(rand.NewSource(time.Now().UnixNano())),
		}
		w.registerDisconnectHook(w.onPartyDisconnect)
		w.registerMapChangeHook(w.onPartyMapChange)
		w.setPartyExpHook(w.partyExpSplitHook)
		w.setDropLootHook(w.partyDropLootHook)
		return pm
	}).(*PartyManager)
}

func sessionChannelKey(s *Session) string {
	if s == nil {
		return "0:0"
	}
	wid, cid := s.Channel()
	return fmt.Sprintf("%d:%d", wid, cid)
}

func (pm *PartyManager) pruneLocked(now time.Time) {
	for targetID, byInviter := range pm.pendingInvites {
		for inviterID, inv := range byInviter {
			if !now.Before(inv.ExpiresAt) {
				delete(byInviter, inviterID)
			}
		}
		if len(byInviter) == 0 {
			delete(pm.pendingInvites, targetID)
		}
	}
	for lid, entry := range pm.forumListings {
		if !now.Before(entry.ExpiresAt) {
			pm.deleteForumEntryLocked(lid)
		}
	}
}

func (pm *PartyManager) deleteForumEntryLocked(listingID int64) {
	entry, ok := pm.forumListings[listingID]
	if !ok {
		return
	}
	delete(pm.forumListings, listingID)
	if entry.PartyID > 0 && pm.forumByParty[entry.PartyID] == listingID {
		delete(pm.forumByParty, entry.PartyID)
	}
	if entry.LeaderCharID > 0 && pm.forumByLeader[entry.LeaderCharID] == listingID {
		delete(pm.forumByLeader, entry.LeaderCharID)
	}
}

func (pm *PartyManager) memberCharIDsForChar(charID int) ([]int, bool) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pid, ok := pm.charToParty[charID]
	if !ok {
		return nil, false
	}
	p, exists := pm.parties[pid]
	if !exists {
		return nil, false
	}
	cp := append([]int(nil), p.Members...)
	return cp, true
}

func (pm *PartyManager) snapshotPartyLocked(p *partyGroup) (partyID int64, leaderID, dropsMethod, paymentMethod int, members []int) {
	return p.ID, p.LeaderCharID, p.DropsMethod, p.PaymentMethod, append([]int(nil), p.Members...)
}

func (w *World) buildPartyMemberStates(memberIDs []int) []protocol.PartyMemberState {
	out := make([]protocol.PartyMemberState, 0, len(memberIDs))
	for _, cid := range memberIDs {
		ms := w.findSessionByCharID(cid)
		if ms != nil && ms.State() == StateInGame {
			inGameID, mapID := ms.InGameState()
			st := protocol.PartyMemberState{
				CharID:   cid,
				InGameID: inGameID,
				Name:     ms.CharName(),
				MapID:    mapID,
				Online:   true,
			}
			if room := w.sessionRoom(ms); room != nil {
				if snap, ok := room.PlayerSnapshot(inGameID); ok && snap.Char != nil {
					st.Name = snap.Char.Name
					st.ClassID = snap.Char.ClassID
					st.Level = snap.Char.Level
					st.MapID = snap.Char.MapID
					st.HP = snap.Char.HP
					st.MaxHP = snap.Char.MaxHP
					st.MP = snap.Char.MP
					st.MaxMP = snap.Char.MaxMP
				}
			}
			out = append(out, st)
			continue
		}
		if w.store != nil {
			if ch, ok := w.store.GetCharacter(cid); ok {
				out = append(out, protocol.PartyMemberState{
					CharID:  ch.CharID,
					Name:    ch.Name,
					ClassID: ch.ClassID,
					Level:   ch.Level,
					MapID:   ch.MapID,
					HP:      ch.HP,
					MaxHP:   ch.MaxHP,
					MP:      ch.MP,
					MaxMP:   ch.MaxMP,
					Online:  false,
				})
			}
		}
	}
	return out
}

func (w *World) broadcastPartyState(partyID int64, event string, actorSess *Session, actorSeq int) {
	pm := w.partyManager()
	pm.mu.Lock()
	p, ok := pm.parties[partyID]
	if !ok {
		pm.mu.Unlock()
		return
	}
	pid, leaderID, dropsMethod, paymentMethod, members := pm.snapshotPartyLocked(p)
	pm.mu.Unlock()

	memberStates := w.buildPartyMemberStates(members)
	resp := protocol.PartyStateResp{
		OK:            true,
		Event:         event,
		PartyID:       pid,
		LeaderCharID:  leaderID,
		DropsMethod:   dropsMethod,
		PaymentMethod: paymentMethod,
		Members:       memberStates,
	}
	rawZero, _ := protocol.MarshalEnvelope(protocol.TypePartyState, 0, resp)
	for _, cid := range members {
		ms := w.findSessionByCharID(cid)
		if ms == nil || ms.State() != StateInGame {
			continue
		}
		if ms == actorSess && actorSeq != 0 {
			ms.Send(protocol.TypePartyState, actorSeq, resp)
		} else if len(rawZero) > 0 {
			ms.SendRaw(rawZero)
		} else {
			ms.Send(protocol.TypePartyState, 0, resp)
		}
	}
}

func (w *World) syncPartyMemberMeta(charID int, partyID int64) {
	ms := w.findSessionByCharID(charID)
	if ms == nil || ms.State() != StateInGame {
		return
	}
	if room := w.sessionRoom(ms); room != nil {
		room.setPlayerParty(ms, int(partyID))
	}
}

// syncPartyMemberVitals pushes updated HP/MP/Level/MapID to all party members of sess.
// Call this outside of MapRoom goroutine (e.g. after damage/heal/map change).
func (w *World) syncPartyMemberVitals(sess *Session) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	pm := w.partyManager()
	pm.mu.Lock()
	pid, ok := pm.charToParty[sess.CharID()]
	pm.mu.Unlock()
	if !ok || pid == 0 {
		return
	}
	w.broadcastPartyState(pid, "vitals_updated", nil, 0)
}

func (w *World) onPartyMapChange(sess *Session, fromMapID, toMapID int) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	pm := w.partyManager()
	pm.mu.Lock()
	pid, ok := pm.charToParty[sess.CharID()]
	pm.mu.Unlock()
	if !ok || pid == 0 {
		return
	}
	w.syncPartyMemberMeta(sess.CharID(), pid)
	w.broadcastPartyState(pid, "member_map_changed", nil, 0)
}

func (w *World) onPartyDisconnect(sess *Session) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	pm := w.partyManager()
	pm.mu.Lock()
	// Remove any pending invites to or from this character.
	delete(pm.pendingInvites, charID)
	for targetID, byInviter := range pm.pendingInvites {
		delete(byInviter, charID)
		if len(byInviter) == 0 {
			delete(pm.pendingInvites, targetID)
		}
	}
	// Remove any solo forum listing owned by this character.
	if lid, hasSolo := pm.forumByLeader[charID]; hasSolo {
		if entry, ok := pm.forumListings[lid]; ok && entry.PartyID == 0 {
			pm.deleteForumEntryLocked(lid)
		}
	}
	pm.mu.Unlock()

	w.removePartyMember(charID, "member_disconnected", nil, 0, false)
}

// removePartyMember removes charID from its party without disbanding while >= 2 members remain,
// rotating leadership automatically if the leader leaves/disconnects. Disbands only when <= 1 remain.
func (w *World) removePartyMember(charID int, event string, actorSess *Session, actorSeq int, notifyRemoved bool) bool {
	pm := w.partyManager()
	now := time.Now()

	pm.mu.Lock()
	pm.pruneLocked(now)
	pid, ok := pm.charToParty[charID]
	if !ok {
		pm.mu.Unlock()
		return false
	}
	p, exists := pm.parties[pid]
	if !exists {
		delete(pm.charToParty, charID)
		pm.mu.Unlock()
		return false
	}

	newMembers := make([]int, 0, len(p.Members))
	for _, cid := range p.Members {
		if cid != charID {
			newMembers = append(newMembers, cid)
		}
	}
	delete(pm.charToParty, charID)

	var (
		disbanded         bool
		disbandedOthers   []int
		survivingPartyID  int64
		leaderRotated     bool
		newLeaderCharID   int
	)

	if len(newMembers) <= 1 {
		// Disband party when <= 1 member remains (docs/25 §5.2).
		disbanded = true
		disbandedOthers = append(disbandedOthers, newMembers...)
		for _, remID := range newMembers {
			delete(pm.charToParty, remID)
		}
		delete(pm.parties, pid)
		if lid, hasForum := pm.forumByParty[pid]; hasForum {
			pm.deleteForumEntryLocked(lid)
		}
	} else {
		p.Members = newMembers
		survivingPartyID = pid
		if p.LeaderCharID == charID {
			p.LeaderCharID = newMembers[0]
			leaderRotated = true
			newLeaderCharID = p.LeaderCharID
		}
		// Keep forum listing synced with updated member count & leader.
		if lid, hasForum := pm.forumByParty[pid]; hasForum {
			if entry, ok := pm.forumListings[lid]; ok {
				entry.MemberCount = len(p.Members)
				if leaderRotated {
					if pm.forumByLeader[charID] == lid {
						delete(pm.forumByLeader, charID)
					}
					entry.LeaderCharID = newLeaderCharID
					pm.forumByLeader[newLeaderCharID] = lid
					if ls := w.findSessionByCharID(newLeaderCharID); ls != nil {
						entry.LeaderName = ls.CharName()
					}
				}
			}
		}
	}
	pm.mu.Unlock()

	// Sync PlayerEntity.PartyID = 0 for removed player.
	w.syncPartyMemberMeta(charID, 0)
	if notifyRemoved {
		removedSess := w.findSessionByCharID(charID)
		if removedSess != nil && removedSess.State() == StateInGame {
			removedSeq := 0
			if removedSess == actorSess {
				removedSeq = actorSeq
			}
			removedSess.Send(protocol.TypePartyState, removedSeq, protocol.PartyStateResp{
				OK:      true,
				Event:   event,
				PartyID: 0,
				Members: []protocol.PartyMemberState{},
			})
		}
	}

	if disbanded {
		for _, remID := range disbandedOthers {
			w.syncPartyMemberMeta(remID, 0)
			if rs := w.findSessionByCharID(remID); rs != nil && rs.State() == StateInGame {
				remSeq := 0
				if rs == actorSess {
					remSeq = actorSeq
				}
				rs.Send(protocol.TypePartyState, remSeq, protocol.PartyStateResp{
					OK:      true,
					Event:   "disbanded",
					PartyID: 0,
					Members: []protocol.PartyMemberState{},
				})
			}
		}
		return true
	}

	bcastEvent := event
	if leaderRotated {
		bcastEvent = "leader_changed"
	}
	w.broadcastPartyState(survivingPartyID, bcastEvent, actorSess, actorSeq)
	return true
}

func (w *World) handlePartyInvite(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyInviteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Requisição de convite de party inválida.",
		})
		return
	}

	inviterCharID := sess.CharID()
	inviterName := sess.CharName()
	if inviterCharID <= 0 {
		return
	}

	var targetSess *Session
	if req.TargetInGameID > 0 {
		targetSess = w.findSessionByInGameID(req.TargetInGameID)
	} else if strings.TrimSpace(req.TargetName) != "" {
		targetSess = w.findSessionByCharName(req.TargetName)
	}
	if targetSess == nil || targetSess.State() != StateInGame {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Jogador alvo está offline ou não foi encontrado.",
		})
		return
	}

	targetCharID := targetSess.CharID()
	if targetCharID == inviterCharID {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você não pode convidar a si mesmo para uma party.",
		})
		return
	}

	if sessionChannelKey(sess) != sessionChannelKey(targetSess) {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "A party só pode incluir jogadores no mesmo canal.",
		})
		return
	}

	if w.store != nil {
		if blocked, err := w.store.IsBlocked(targetCharID, inviterCharID); err == nil && blocked {
			sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
				OK:      false,
				Members: []protocol.PartyMemberState{},
				Error:   "Não foi possível convidar este jogador (bloqueado).",
			})
			return
		}
	}
	if targetSess.Options().RefuseParty {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "O jogador alvo está recusando convites de grupo.",
		})
		return
	}

	pm := w.partyManager()
	now := time.Now()
	pm.mu.Lock()
	pm.pruneLocked(now)

	if _, targetInParty := pm.charToParty[targetCharID]; targetInParty {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "O jogador alvo já pertence a uma party.",
		})
		return
	}

	var partyID int64
	if existingPID, inParty := pm.charToParty[inviterCharID]; inParty {
		p := pm.parties[existingPID]
		if p == nil {
			delete(pm.charToParty, inviterCharID)
		} else {
			// Leader can invite new members up to maxMembers (fixes Handling.cs:1241).
			if p.LeaderCharID != inviterCharID {
				pm.mu.Unlock()
				sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
					OK:      false,
					Members: []protocol.PartyMemberState{},
					Error:   "Apenas o líder da party pode enviar convites.",
				})
				return
			}
			if len(p.Members) >= pm.maxMembers {
				pm.mu.Unlock()
				sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
					OK:      false,
					Members: []protocol.PartyMemberState{},
					Error:   fmt.Sprintf("Party já está cheia (máx. %d membros).", pm.maxMembers),
				})
				return
			}
			partyID = p.ID
		}
	}

	inv := &partyPendingInvite{
		PartyID:       partyID,
		InviterCharID: inviterCharID,
		InviterName:   inviterName,
		TargetCharID:  targetCharID,
		ChannelKey:    sessionChannelKey(sess),
		CreatedAt:     now,
		ExpiresAt:     now.Add(pm.inviteTTL),
	}
	if pm.pendingInvites[targetCharID] == nil {
		pm.pendingInvites[targetCharID] = make(map[int]*partyPendingInvite)
	}
	pm.pendingInvites[targetCharID][inviterCharID] = inv
	pm.mu.Unlock()

	inviteInfo := &protocol.PartyInviteInfo{
		PartyID:       partyID,
		InviterCharID: inviterCharID,
		InviterName:   inviterName,
	}
	targetSess.Send(protocol.TypePartyState, 0, protocol.PartyStateResp{
		OK:            true,
		Event:         "invited",
		PartyID:       partyID,
		Members:       []protocol.PartyMemberState{},
		PendingInvite: inviteInfo,
	})
	sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
		OK:            true,
		Event:         "invite_sent",
		PartyID:       partyID,
		Members:       []protocol.PartyMemberState{},
		PendingInvite: inviteInfo,
	})
}

func (w *World) handlePartyRespond(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyRespondReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Resposta de party inválida.",
		})
		return
	}

	targetCharID := sess.CharID()
	if targetCharID <= 0 {
		return
	}

	pm := w.partyManager()
	now := time.Now()
	pm.mu.Lock()
	pm.pruneLocked(now)

	byInviter := pm.pendingInvites[targetCharID]
	var matched *partyPendingInvite
	for _, inv := range byInviter {
		if req.InviterCharID > 0 && inv.InviterCharID != req.InviterCharID {
			continue
		}
		if req.PartyID > 0 && inv.PartyID != 0 && inv.PartyID != req.PartyID {
			continue
		}
		if matched == nil || inv.CreatedAt.After(matched.CreatedAt) {
			matched = inv
		}
	}
	if matched == nil {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Convite de party inexistente ou expirado.",
		})
		return
	}
	delete(byInviter, matched.InviterCharID)
	if len(byInviter) == 0 {
		delete(pm.pendingInvites, targetCharID)
	}

	if !req.Accept {
		inviterID := matched.InviterCharID
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      true,
			Event:   "declined",
			Members: []protocol.PartyMemberState{},
		})
		if is := w.findSessionByCharID(inviterID); is != nil && is.State() == StateInGame {
			is.Send(protocol.TypePartyState, 0, protocol.PartyStateResp{
				OK:      true,
				Event:   "invite_declined",
				Members: []protocol.PartyMemberState{},
			})
		}
		return
	}

	if _, alreadyInParty := pm.charToParty[targetCharID]; alreadyInParty {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você já pertence a uma party.",
		})
		return
	}

	inviterSess := w.findSessionByCharID(matched.InviterCharID)
	if inviterSess == nil || inviterSess.State() != StateInGame {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Quem enviou o convite não está mais online.",
		})
		return
	}
	if sessionChannelKey(inviterSess) != sessionChannelKey(sess) {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Vocês não estão mais no mesmo canal.",
		})
		return
	}

	var partyID int64
	var membersToSync []int

	if existingPID, invInParty := pm.charToParty[matched.InviterCharID]; invInParty {
		p := pm.parties[existingPID]
		if p == nil {
			delete(pm.charToParty, matched.InviterCharID)
		} else {
			if len(p.Members) >= pm.maxMembers {
				pm.mu.Unlock()
				sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
					OK:      false,
					Members: []protocol.PartyMemberState{},
					Error:   fmt.Sprintf("Party já está cheia (máx. %d membros).", pm.maxMembers),
				})
				return
			}
			p.Members = append(p.Members, targetCharID)
			pm.charToParty[targetCharID] = p.ID
			partyID = p.ID
			membersToSync = []int{targetCharID}

			// Sync or auto-remove forum listing when party reaches max members.
			if lid, hasForum := pm.forumByParty[p.ID]; hasForum {
				if len(p.Members) >= pm.maxMembers {
					pm.deleteForumEntryLocked(lid)
				} else if entry, ok := pm.forumListings[lid]; ok {
					entry.MemberCount = len(p.Members)
				}
			}
		}
	}

	if partyID == 0 {
		pid := pm.nextPartyID.Add(1)
		p := &partyGroup{
			ID:            pid,
			ChannelKey:    sessionChannelKey(inviterSess),
			LeaderCharID:  matched.InviterCharID,
			Members:       []int{matched.InviterCharID, targetCharID},
			DropsMethod:   protocol.LootModeFFA,
			PaymentMethod: protocol.PaymentModeSplit,
		}
		pm.parties[pid] = p
		pm.charToParty[matched.InviterCharID] = pid
		pm.charToParty[targetCharID] = pid
		partyID = pid
		membersToSync = []int{matched.InviterCharID, targetCharID}

		// Attach any solo forum listing of the inviter to the new party.
		if lid, hasSolo := pm.forumByLeader[matched.InviterCharID]; hasSolo {
			if entry, ok := pm.forumListings[lid]; ok {
				entry.PartyID = pid
				entry.MemberCount = len(p.Members)
				pm.forumByParty[pid] = lid
			}
		}
	}
	pm.mu.Unlock()

	for _, cid := range membersToSync {
		w.syncPartyMemberMeta(cid, partyID)
	}
	w.broadcastPartyState(partyID, "joined", sess, seq)
}

func (w *World) handlePartyLeave(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	if !w.removePartyMember(sess.CharID(), "left", sess, seq, true) {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você não está em uma party.",
		})
	}
}

func (w *World) handlePartyKick(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyKickReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Requisição de expulsão inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	if req.TargetCharID <= 0 || req.TargetCharID == callerCharID {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Alvo inválido para expulsão da party.",
		})
		return
	}

	pm := w.partyManager()
	pm.mu.Lock()
	pid, ok := pm.charToParty[callerCharID]
	if !ok {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você não está em uma party.",
		})
		return
	}
	p := pm.parties[pid]
	if p == nil || p.LeaderCharID != callerCharID {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Apenas o líder da party pode expulsar membros.",
		})
		return
	}
	if pm.charToParty[req.TargetCharID] != pid {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "O jogador informado não pertence à sua party.",
		})
		return
	}
	pm.mu.Unlock()

	w.removePartyMember(req.TargetCharID, "kicked", sess, seq, true)
}

func (w *World) handlePartyTransfer(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyTransferReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Requisição de transferência de liderança inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	if req.TargetCharID <= 0 || req.TargetCharID == callerCharID {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Selecione outro membro da party para receber a liderança.",
		})
		return
	}

	pm := w.partyManager()
	pm.mu.Lock()
	pid, ok := pm.charToParty[callerCharID]
	if !ok {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você não está em uma party.",
		})
		return
	}
	p := pm.parties[pid]
	if p == nil || p.LeaderCharID != callerCharID {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Apenas o líder pode transferir a liderança da party.",
		})
		return
	}
	if pm.charToParty[req.TargetCharID] != pid {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "O novo líder precisa estar na sua party.",
		})
		return
	}
	p.LeaderCharID = req.TargetCharID
	if lid, hasForum := pm.forumByParty[pid]; hasForum {
		if entry, exists := pm.forumListings[lid]; exists {
			if pm.forumByLeader[callerCharID] == lid {
				delete(pm.forumByLeader, callerCharID)
			}
			entry.LeaderCharID = req.TargetCharID
			pm.forumByLeader[req.TargetCharID] = lid
			if ls := w.findSessionByCharID(req.TargetCharID); ls != nil {
				entry.LeaderName = ls.CharName()
			}
		}
	}
	pm.mu.Unlock()

	w.broadcastPartyState(pid, "leader_transferred", sess, seq)
}

func (w *World) handlePartyLootMode(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyLootModeReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Requisição de modo de loot inválida.",
		})
		return
	}

	if req.DropsMethod < protocol.LootModeFFA || req.DropsMethod > protocol.LootModeLeaderOnly {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Modo de distribuição de itens inválido (use 0..3).",
		})
		return
	}
	if req.PaymentMethod < protocol.PaymentModeSplit || req.PaymentMethod > protocol.PaymentModePicker {
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Modo de divisão de Zed inválido (use 0..1).",
		})
		return
	}

	callerCharID := sess.CharID()
	pm := w.partyManager()
	pm.mu.Lock()
	pid, ok := pm.charToParty[callerCharID]
	if !ok {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Você não está em uma party.",
		})
		return
	}
	p := pm.parties[pid]
	if p == nil || p.LeaderCharID != callerCharID {
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyState, seq, protocol.PartyStateResp{
			OK:      false,
			Members: []protocol.PartyMemberState{},
			Error:   "Apenas o líder da party pode alterar as opções de loot.",
		})
		return
	}
	p.DropsMethod = req.DropsMethod
	p.PaymentMethod = req.PaymentMethod
	pm.mu.Unlock()

	w.broadcastPartyState(pid, "loot_mode_changed", sess, seq)
}

// partyExpSplitHook implements canonical 1x party EXP split inside MapRoom.killMobLocked.
// CRITICAL invariants:
//   - Runs inside room's goroutine (MUST NEVER call room.Do).
//   - Multi-map guard: ONLY alive party members present in `room.players` (same map) receive EXP!
//   - Uses data.CalcPartyMobExp with individual level delta per member + 20% bonus for killer.
//   - Applies applyExp + ACID SaveCharacter + unicast TypePlayerExp to each eligible member.
func (w *World) partyExpSplitHook(room *MapRoom, killer *PlayerEntity, mob *NPCInstance, now time.Time) bool {
	if room == nil || killer == nil || mob == nil || killer.PartyID == 0 {
		return false
	}

	pm := w.partyManager()
	pm.mu.Lock()
	p, exists := pm.parties[int64(killer.PartyID)]
	if !exists || len(p.Members) <= 1 {
		pm.mu.Unlock()
		return false
	}
	var memberBuf [8]int
	members := memberBuf[:0]
	members = append(members, p.Members...)
	pm.mu.Unlock()

	// Multi-map guard: collect ONLY alive party members currently inside THIS MapRoom.
	var eligibleBuf [8]*PlayerEntity
	eligible := eligibleBuf[:0]
	for _, pe := range room.players {
		if pe == nil || pe.Char == nil || pe.Dead || pe.Char.HP <= 0 {
			continue
		}
		if slices.Contains(members, pe.Char.CharID) {
			eligible = append(eligible, pe)
		}
	}

	// If no other alive party member is in the same map, fall back to standard 1x solo EXP.
	if len(eligible) <= 1 {
		return false
	}

	slices.SortFunc(eligible, func(a, b *PlayerEntity) int {
		return cmp.Compare(a.InGameID, b.InGameID)
	})

	killerLevel := killer.Char.Level
	for _, pe := range eligible {
		isKiller := pe.InGameID == killer.InGameID
		gained := data.CalcPartyMobExp(killerLevel, pe.Char.Level, mob.Level, mob.Exp, isKiller)
		leveledUp := applyExp(pe, gained)
		if room.store != nil {
			_ = room.store.SaveCharacter(pe.Char)
		}
		if pe.Session != nil {
			pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
				Gained:    gained,
				Exp:       pe.Char.Exp,
				MaxExp:    pe.Char.MaxExp,
				Level:     pe.Char.Level,
				LeveledUp: leveledUp,
				Zed:       pe.Char.Zed,
			})
		}
	}
	return true
}

// partyDropLootHook applies the party's DropsMethod (FFA, RoundRobin, Random, LeaderOnly)
// when spawning mob loot drops inside MapRoom.spawnMobDropLocked.
func (w *World) partyDropLootHook(room *MapRoom, killer *PlayerEntity, itemID, count int) (ownerInGameID, partyID, lootMode int) {
	if killer == nil {
		return 0, 0, protocol.LootModeFFA
	}
	if killer.PartyID == 0 || room == nil {
		return killer.InGameID, 0, protocol.LootModeFFA
	}

	// Map same-room players by charID without calling room.Do (we are already inside room's goroutine).
	sameRoomByChar := make(map[int]int, len(room.players))
	for _, pe := range room.players {
		if pe != nil && pe.Char != nil && !pe.Dead && pe.Char.HP > 0 {
			sameRoomByChar[pe.Char.CharID] = pe.InGameID
		}
	}

	pm := w.partyManager()
	pm.mu.Lock()
	defer pm.mu.Unlock()

	p, ok := pm.parties[int64(killer.PartyID)]
	if !ok {
		return killer.InGameID, 0, protocol.LootModeFFA
	}

	eligibleInGameIDs := make([]int, 0, len(p.Members))
	for _, cid := range p.Members {
		if igid, present := sameRoomByChar[cid]; present {
			eligibleInGameIDs = append(eligibleInGameIDs, igid)
		}
	}
	if len(eligibleInGameIDs) == 0 {
		eligibleInGameIDs = []int{killer.InGameID}
	}

	switch p.DropsMethod {
	case protocol.LootModeFFA:
		return 0, int(p.ID), protocol.LootModeFFA

	case protocol.LootModeRoundRobin:
		idx := p.RoundRobinIdx % len(eligibleInGameIDs)
		p.RoundRobinIdx++
		return eligibleInGameIDs[idx], int(p.ID), protocol.LootModeRoundRobin

	case protocol.LootModeRandom:
		idx := pm.rng.Intn(len(eligibleInGameIDs))
		return eligibleInGameIDs[idx], int(p.ID), protocol.LootModeRandom

	case protocol.LootModeLeaderOnly:
		if leaderIG, present := sameRoomByChar[p.LeaderCharID]; present {
			return leaderIG, int(p.ID), protocol.LootModeLeaderOnly
		}
		return killer.InGameID, int(p.ID), protocol.LootModeLeaderOnly

	default:
		return killer.InGameID, int(p.ID), protocol.LootModeFFA
	}
}

// --- Party Forum ---

func (w *World) handlePartyForumPost(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyForumPostReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
			OK:       false,
			Listings: []protocol.PartyForumListing{},
			Error:    "Requisição do Party Forum inválida.",
		})
		return
	}

	charID := sess.CharID()
	charName := sess.CharName()
	_, curMapID := sess.InGameState()
	chanKey := sessionChannelKey(sess)
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		action = "register"
	}

	pm := w.partyManager()
	now := time.Now()

	pm.mu.Lock()
	pm.pruneLocked(now)

	switch action {
	case "remove":
		if pid, inParty := pm.charToParty[charID]; inParty {
			p := pm.parties[pid]
			if p != nil && p.LeaderCharID != charID {
				pm.mu.Unlock()
				sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
					OK:       false,
					Listings: []protocol.PartyForumListing{},
					Error:    "Apenas o líder da party pode remover o anúncio.",
				})
				return
			}
			if lid, ok := pm.forumByParty[pid]; ok {
				pm.deleteForumEntryLocked(lid)
			}
		}
		if lid, ok := pm.forumByLeader[charID]; ok {
			pm.deleteForumEntryLocked(lid)
		}
		listings := pm.listForumLocked(chanKey, 0, 0, 0)
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
			OK:       true,
			Listings: listings,
		})
		return

	case "register":
		title := socialSanitizeChat(req.Title)
		if title == "" {
			pm.mu.Unlock()
			sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
				OK:       false,
				Listings: []protocol.PartyForumListing{},
				Error:    "Informe um título para o anúncio do Party Forum.",
			})
			return
		}
		if utf8.RuneCountInString(title) > partyForumMaxTitleLen {
			title = string([]rune(title)[:partyForumMaxTitleLen])
		}

		var (
			partyID     int64
			memberCount = 1
		)
		if pid, inParty := pm.charToParty[charID]; inParty {
			p := pm.parties[pid]
			if p != nil {
				if p.LeaderCharID != charID {
					pm.mu.Unlock()
					sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
						OK:       false,
						Listings: []protocol.PartyForumListing{},
						Error:    "Apenas o líder da party pode publicar no Party Forum.",
					})
					return
				}
				// Validate MemberCount < maxMembers BEFORE registering (fixes Handling.cs:4794-4803).
				if len(p.Members) >= pm.maxMembers {
					pm.mu.Unlock()
					sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
						OK:       false,
						Listings: []protocol.PartyForumListing{},
						Error:    fmt.Sprintf("Party já está cheia (máx. %d membros).", pm.maxMembers),
					})
					return
				}
				partyID = p.ID
				memberCount = len(p.Members)
			}
		}

		mapID := req.MapID
		if mapID <= 0 {
			mapID = curMapID
		}
		minLvl := req.MinLevel
		if minLvl <= 0 {
			minLvl = 1
		}
		maxLvl := req.MaxLevel
		if maxLvl <= 0 || maxLvl > data.MaxLevel {
			maxLvl = data.MaxLevel
		}
		if minLvl > maxLvl {
			minLvl, maxLvl = maxLvl, minLvl
		}

		// Replace any previous listing for this party or leader, preserving global monotonic ID on new posts.
		if partyID > 0 {
			if oldID, exists := pm.forumByParty[partyID]; exists {
				pm.deleteForumEntryLocked(oldID)
			}
		}
		if oldID, exists := pm.forumByLeader[charID]; exists {
			pm.deleteForumEntryLocked(oldID)
		}

		lid := pm.nextForumID.Add(1)
		entry := &partyForumEntry{
			ListingID:    lid,
			PartyID:      partyID,
			ChannelKey:   chanKey,
			LeaderCharID: charID,
			LeaderName:   charName,
			Title:        title,
			MapID:        mapID,
			MinLevel:     minLvl,
			MaxLevel:     maxLvl,
			MemberCount:  memberCount,
			MaxMembers:   pm.maxMembers,
			ExpiresAt:    now.Add(pm.forumTTL),
		}
		pm.forumListings[lid] = entry
		pm.forumByLeader[charID] = lid
		if partyID > 0 {
			pm.forumByParty[partyID] = lid
		}
		listings := pm.listForumLocked(chanKey, 0, 0, 0)
		pm.mu.Unlock()

		sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
			OK:       true,
			Listings: listings,
		})

	default:
		pm.mu.Unlock()
		sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
			OK:       false,
			Listings: []protocol.PartyForumListing{},
			Error:    fmt.Sprintf("Ação de Party Forum desconhecida: %q.", action),
		})
	}
}

func (w *World) handlePartyForumList(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.PartyForumListReq
	_ = json.Unmarshal(raw, &req)

	chanKey := sessionChannelKey(sess)
	pm := w.partyManager()
	now := time.Now()
	pm.mu.Lock()
	pm.pruneLocked(now)
	listings := pm.listForumLocked(chanKey, req.MapID, req.MinLevel, req.MaxLevel)
	pm.mu.Unlock()

	sess.Send(protocol.TypePartyForumState, seq, protocol.PartyForumStateResp{
		OK:       true,
		Listings: listings,
	})
}

func (pm *PartyManager) listForumLocked(chanKey string, mapID, minLevel, maxLevel int) []protocol.PartyForumListing {
	out := make([]protocol.PartyForumListing, 0, len(pm.forumListings))
	for _, e := range pm.forumListings {
		if chanKey != "" && e.ChannelKey != chanKey {
			continue
		}
		if mapID > 0 && e.MapID != mapID {
			continue
		}
		if minLevel > 0 && e.MaxLevel < minLevel {
			continue
		}
		if maxLevel > 0 && e.MinLevel > maxLevel {
			continue
		}
		out = append(out, protocol.PartyForumListing{
			ListingID:    e.ListingID,
			PartyID:      e.PartyID,
			LeaderCharID: e.LeaderCharID,
			LeaderName:   e.LeaderName,
			Title:        e.Title,
			MapID:        e.MapID,
			MinLevel:     e.MinLevel,
			MaxLevel:     e.MaxLevel,
			MemberCount:  e.MemberCount,
			MaxMembers:   e.MaxMembers,
		})
	}
	slices.SortFunc(out, func(a, b protocol.PartyForumListing) int {
		return cmp.Compare(a.ListingID, b.ListingID)
	})
	return out
}

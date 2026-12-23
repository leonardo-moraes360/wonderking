package world

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"wonder-world/server/internal/protocol"
)

const (
	friendsExtKey          = "social:friends"
	defaultMaxFriends      = 50
	defaultMaxBlocked      = 50
	defaultFriendInviteTTL = 60 * time.Second
)

type friendPendingInvite struct {
	FromCharID   int
	FromName     string
	TargetCharID int
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

// FriendManager manages cross-channel pending friend invites (TTL) and coordinates
// SQLite ACID mutual friendships, blocklists, and real-time online/offline notifications.
type FriendManager struct {
	mu             sync.Mutex
	maxFriends     int
	maxBlocked     int
	inviteTTL      time.Duration
	pendingInvites map[int]map[int]*friendPendingInvite // [targetCharID][fromCharID]
}

func (w *World) friendManager() *FriendManager {
	return w.getOrInitExt(friendsExtKey, func() any {
		maxFriends := defaultMaxFriends
		maxBlocked := defaultMaxBlocked
		inviteTTL := defaultFriendInviteTTL
		if w.gameData != nil {
			if sr := w.gameData.GetSocialRules(); sr != nil {
				if sr.Friends.MaxFriends > 0 {
					maxFriends = sr.Friends.MaxFriends
				}
				if sr.Friends.MaxBlocked > 0 {
					maxBlocked = sr.Friends.MaxBlocked
				}
				if sr.Friends.InviteTTLSeconds > 0 {
					inviteTTL = time.Duration(sr.Friends.InviteTTLSeconds) * time.Second
				}
			}
		}
		fm := &FriendManager{
			maxFriends:     maxFriends,
			maxBlocked:     maxBlocked,
			inviteTTL:      inviteTTL,
			pendingInvites: make(map[int]map[int]*friendPendingInvite),
		}
		w.registerPlayerEnterHook(w.onFriendPlayerEnter)
		w.registerDisconnectHook(w.onFriendDisconnect)
		w.registerMapChangeHook(w.onFriendMapChange)
		return fm
	}).(*FriendManager)
}

func (fm *FriendManager) pruneLocked(now time.Time) {
	for targetID, byFrom := range fm.pendingInvites {
		for fromID, inv := range byFrom {
			if !now.Before(inv.ExpiresAt) {
				delete(byFrom, fromID)
			}
		}
		if len(byFrom) == 0 {
			delete(fm.pendingInvites, targetID)
		}
	}
}

func (w *World) buildFriendEntry(charID, relationType int) (protocol.FriendEntry, bool) {
	entry := protocol.FriendEntry{
		CharID:       charID,
		RelationType: relationType,
	}

	if onlineSess := w.findSessionByCharID(charID); onlineSess != nil && onlineSess.State() == StateInGame {
		_, chanID := onlineSess.Channel()
		inGameID, mapID := onlineSess.InGameState()
		entry.Name = onlineSess.CharName()
		entry.Online = true
		entry.ChannelID = chanID
		entry.MapID = mapID
		if room := w.sessionRoom(onlineSess); room != nil {
			if snap, ok := room.PlayerSnapshot(inGameID); ok && snap.Char != nil {
				entry.Name = snap.Char.Name
				entry.ClassID = snap.Char.ClassID
				entry.Level = snap.Char.Level
				entry.MapID = snap.Char.MapID
			}
		}
		return entry, true
	}

	if w.store != nil {
		if ch, ok := w.store.GetCharacter(charID); ok && ch != nil {
			entry.Name = ch.Name
			entry.Online = false
			entry.ClassID = ch.ClassID
			entry.Level = ch.Level
			entry.MapID = ch.MapID
			return entry, true
		}
	}
	return entry, false
}

func (w *World) buildFriendState(charID int, event string) protocol.FriendStateResp {
	friends := make([]protocol.FriendEntry, 0)
	blocked := make([]protocol.FriendEntry, 0)
	if w.store != nil {
		if fids, err := w.store.ListFriends(charID); err == nil {
			for _, fid := range fids {
				if e, ok := w.buildFriendEntry(fid, protocol.FriendRelationFriend); ok {
					friends = append(friends, e)
				}
			}
		}
		if bids, err := w.store.ListBlocked(charID); err == nil {
			for _, bid := range bids {
				if e, ok := w.buildFriendEntry(bid, protocol.FriendRelationBlocked); ok {
					blocked = append(blocked, e)
				}
			}
		}
	}
	return protocol.FriendStateResp{
		OK:      true,
		Event:   event,
		Friends: friends,
		Blocked: blocked,
	}
}

func (w *World) notifyFriendsPresence(sess *Session, online bool) {
	if sess == nil || w.store == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	fids, err := w.store.ListFriends(charID)
	if err != nil || len(fids) == 0 {
		return
	}

	notify := protocol.FriendStatusNotify{
		CharID: charID,
		Name:   sess.CharName(),
		Online: online,
	}
	if online {
		_, chanID := sess.Channel()
		inGameID, mapID := sess.InGameState()
		notify.ChannelID = chanID
		notify.MapID = mapID
		if room := w.sessionRoom(sess); room != nil {
			if snap, ok := room.PlayerSnapshot(inGameID); ok && snap.Char != nil {
				notify.Name = snap.Char.Name
				notify.ClassID = snap.Char.ClassID
				notify.Level = snap.Char.Level
				notify.MapID = snap.Char.MapID
			}
		}
	}

	for _, fid := range fids {
		fs := w.findSessionByCharID(fid)
		if fs == nil || fs.State() != StateInGame || fs == sess {
			continue
		}
		fs.Send(protocol.TypeFriendStatus, 0, notify)
	}
}

func (w *World) onFriendPlayerEnter(sess *Session) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	// Send initial friend list with accurate online presence (fixes legacy inverted GetPlayer()==null).
	// Follow docs/21 §5.2 ("0 records -> 0 entry packets") for v1.0.0 backward compatibility;
	// explicit friend.list requests always return the full (even empty) list.
	state := w.buildFriendState(charID, "init")
	if len(state.Friends) > 0 || len(state.Blocked) > 0 {
		sess.Send(protocol.TypeFriendState, 0, state)
	}
	// Notify all online friends that this player came online.
	w.notifyFriendsPresence(sess, true)
}

func (w *World) onFriendMapChange(sess *Session, fromMapID, toMapID int) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	w.notifyFriendsPresence(sess, true)
}

func (w *World) onFriendDisconnect(sess *Session) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}

	fm := w.friendManager()
	fm.mu.Lock()
	delete(fm.pendingInvites, charID)
	for tid, byFrom := range fm.pendingInvites {
		delete(byFrom, charID)
		if len(byFrom) == 0 {
			delete(fm.pendingInvites, tid)
		}
	}
	fm.mu.Unlock()

	w.notifyFriendsPresence(sess, false)
}

func (w *World) resolveTargetCharID(targetCharID int, targetName string) (int, string, bool) {
	if targetCharID > 0 {
		if s := w.findSessionByCharID(targetCharID); s != nil {
			return targetCharID, s.CharName(), true
		}
		if w.store != nil {
			if ch, ok := w.store.GetCharacter(targetCharID); ok && ch != nil {
				return ch.CharID, ch.Name, true
			}
		}
		return 0, "", false
	}
	name := strings.TrimSpace(targetName)
	if name == "" {
		return 0, "", false
	}
	if s := w.findSessionByCharName(name); s != nil {
		return s.CharID(), s.CharName(), true
	}
	if w.store != nil {
		if ch, ok := w.store.GetCharacterByGlobalName(name); ok && ch != nil {
			return ch.CharID, ch.Name, true
		}
	}
	return 0, "", false
}

func (w *World) handleFriendInvite(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.FriendInviteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Requisição de convite de amizade inválida.",
		})
		return
	}

	fromCharID := sess.CharID()
	fromName := sess.CharName()
	targetName := strings.TrimSpace(req.TargetName)
	if targetName == "" {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Informe o nome do jogador para adicionar.",
		})
		return
	}

	targetSess := w.findSessionByCharName(targetName)
	if targetSess == nil || targetSess.State() != StateInGame {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   fmt.Sprintf("Jogador %q está offline ou não existe.", targetName),
		})
		return
	}

	targetCharID := targetSess.CharID()
	if targetCharID == fromCharID {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Você não pode adicionar a si mesmo como amigo.",
		})
		return
	}
	if targetSess.Options().RefuseFriend {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "O jogador alvo está recusando pedidos de amizade.",
		})
		return
	}

	fm := w.friendManager()
	if w.store != nil {
		if blocked, err := w.store.IsBlocked(targetCharID, fromCharID); err == nil && blocked {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   "Não foi possível enviar pedido de amizade (bloqueado).",
			})
			return
		}
		if blocked, err := w.store.IsBlocked(fromCharID, targetCharID); err == nil && blocked {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   "Desbloqueie este jogador antes de convidá-lo como amigo.",
			})
			return
		}
		if myFriends, err := w.store.ListFriends(fromCharID); err == nil {
			for _, fid := range myFriends {
				if fid == targetCharID {
					sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
						OK:      false,
						Friends: []protocol.FriendEntry{},
						Error:   "Este jogador já está na sua lista de amigos.",
					})
					return
				}
			}
			if len(myFriends) >= fm.maxFriends {
				sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
					OK:      false,
					Friends: []protocol.FriendEntry{},
					Error:   fmt.Sprintf("Sua lista de amigos atingiu o limite (%d).", fm.maxFriends),
				})
				return
			}
		}
		if targetFriends, err := w.store.ListFriends(targetCharID); err == nil && len(targetFriends) >= fm.maxFriends {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   "A lista de amigos do jogador alvo está cheia.",
			})
			return
		}
	}

	now := time.Now()
	fm.mu.Lock()
	fm.pruneLocked(now)
	if fm.pendingInvites[targetCharID] == nil {
		fm.pendingInvites[targetCharID] = make(map[int]*friendPendingInvite)
	}
	fm.pendingInvites[targetCharID][fromCharID] = &friendPendingInvite{
		FromCharID:   fromCharID,
		FromName:     fromName,
		TargetCharID: targetCharID,
		CreatedAt:    now,
		ExpiresAt:    now.Add(fm.inviteTTL),
	}
	fm.mu.Unlock()

	invInfo := &protocol.FriendInviteInfo{
		FromCharID: fromCharID,
		FromName:   fromName,
	}
	targetResp := w.buildFriendState(targetCharID, "invited")
	targetResp.PendingInvite = invInfo
	targetSess.Send(protocol.TypeFriendState, 0, targetResp)

	senderResp := w.buildFriendState(fromCharID, "invite_sent")
	senderResp.PendingInvite = invInfo
	sess.Send(protocol.TypeFriendState, seq, senderResp)
}

func (w *World) handleFriendRespond(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.FriendRespondReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Resposta de amizade inválida.",
		})
		return
	}

	charID := sess.CharID()
	fromNameFilter := strings.TrimSpace(req.FromName)

	fm := w.friendManager()
	now := time.Now()
	fm.mu.Lock()
	fm.pruneLocked(now)

	byFrom := fm.pendingInvites[charID]
	var matched *friendPendingInvite
	for _, inv := range byFrom {
		if req.FromCharID > 0 && inv.FromCharID != req.FromCharID {
			continue
		}
		if fromNameFilter != "" && !strings.EqualFold(inv.FromName, fromNameFilter) {
			continue
		}
		if matched == nil || inv.CreatedAt.After(matched.CreatedAt) {
			matched = inv
		}
	}
	if matched == nil {
		fm.mu.Unlock()
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Convite de amizade inexistente ou expirado.",
		})
		return
	}
	delete(byFrom, matched.FromCharID)
	if len(byFrom) == 0 {
		delete(fm.pendingInvites, charID)
	}
	fm.mu.Unlock()

	if !req.Accept {
		sess.Send(protocol.TypeFriendState, seq, w.buildFriendState(charID, "declined"))
		if inviterSess := w.findSessionByCharID(matched.FromCharID); inviterSess != nil && inviterSess.State() == StateInGame {
			inviterSess.Send(protocol.TypeFriendState, 0, w.buildFriendState(matched.FromCharID, "invite_declined"))
		}
		return
	}

	if w.store != nil {
		if blocked, err := w.store.IsBlocked(charID, matched.FromCharID); err == nil && blocked {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   "Não é possível aceitar amizade de um jogador bloqueado.",
			})
			return
		}
		if blocked, err := w.store.IsBlocked(matched.FromCharID, charID); err == nil && blocked {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   "Não é possível concluir a amizade (bloqueado).",
			})
			return
		}
		if err := w.store.AddFriendMutual(matched.FromCharID, charID); err != nil {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   fmt.Sprintf("Erro ao salvar amizade: %v", err),
			})
			return
		}
	}

	sess.Send(protocol.TypeFriendState, seq, w.buildFriendState(charID, "added"))
	if inviterSess := w.findSessionByCharID(matched.FromCharID); inviterSess != nil && inviterSess.State() == StateInGame {
		inviterSess.Send(protocol.TypeFriendState, 0, w.buildFriendState(matched.FromCharID, "added"))
	}
}

func (w *World) handleFriendRemove(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.FriendRemoveReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Requisição de remoção de amigo inválida.",
		})
		return
	}

	charID := sess.CharID()
	targetID, _, ok := w.resolveTargetCharID(req.TargetCharID, req.TargetName)
	if !ok || targetID <= 0 || targetID == charID {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Amigo alvo não encontrado.",
		})
		return
	}

	if w.store != nil {
		if err := w.store.RemoveFriendMutual(charID, targetID); err != nil {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   fmt.Sprintf("Erro ao remover amigo: %v", err),
			})
			return
		}
	}

	sess.Send(protocol.TypeFriendState, seq, w.buildFriendState(charID, "removed"))
	if targetSess := w.findSessionByCharID(targetID); targetSess != nil && targetSess.State() == StateInGame {
		targetSess.Send(protocol.TypeFriendState, 0, w.buildFriendState(targetID, "removed"))
	}
}

func (w *World) handleFriendBlock(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.FriendBlockReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Requisição de bloqueio inválida.",
		})
		return
	}

	charID := sess.CharID()
	targetID, _, ok := w.resolveTargetCharID(req.TargetCharID, req.TargetName)
	if !ok || targetID <= 0 {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Jogador alvo não encontrado.",
		})
		return
	}
	if targetID == charID {
		sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
			OK:      false,
			Friends: []protocol.FriendEntry{},
			Error:   "Você não pode bloquear a si mesmo.",
		})
		return
	}

	fm := w.friendManager()
	if req.Blocked && w.store != nil {
		if list, err := w.store.ListBlocked(charID); err == nil && len(list) >= fm.maxBlocked {
			already := false
			for _, id := range list {
				if id == targetID {
					already = true
					break
				}
			}
			if !already {
				sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
					OK:      false,
					Friends: []protocol.FriendEntry{},
					Error:   fmt.Sprintf("Lista de bloqueados atingiu o limite (%d).", fm.maxBlocked),
				})
				return
			}
		}
	}

	if w.store != nil {
		if err := w.store.SetBlocked(charID, targetID, req.Blocked); err != nil {
			sess.Send(protocol.TypeFriendState, seq, protocol.FriendStateResp{
				OK:      false,
				Friends: []protocol.FriendEntry{},
				Error:   fmt.Sprintf("Erro ao atualizar bloqueio: %v", err),
			})
			return
		}
	}

	if req.Blocked {
		fm.mu.Lock()
		if byFrom := fm.pendingInvites[charID]; byFrom != nil {
			delete(byFrom, targetID)
			if len(byFrom) == 0 {
				delete(fm.pendingInvites, charID)
			}
		}
		if byFrom := fm.pendingInvites[targetID]; byFrom != nil {
			delete(byFrom, charID)
			if len(byFrom) == 0 {
				delete(fm.pendingInvites, targetID)
			}
		}
		fm.mu.Unlock()
	}

	event := "unblocked"
	if req.Blocked {
		event = "blocked"
	}
	sess.Send(protocol.TypeFriendState, seq, w.buildFriendState(charID, event))
	if req.Blocked {
		if targetSess := w.findSessionByCharID(targetID); targetSess != nil && targetSess.State() == StateInGame {
			targetSess.Send(protocol.TypeFriendState, 0, w.buildFriendState(targetID, "updated"))
		}
	}
}

func (w *World) handleFriendList(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	sess.Send(protocol.TypeFriendState, seq, w.buildFriendState(charID, "list"))
}

package world

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	guildExtKey           = "social:guild"
	defaultGuildInviteTTL = 60 * time.Second
	defaultGuildMaxCap    = 100
	defaultGuildMaxNotice = 256
)

type guildPendingInvite struct {
	GuildID       int
	GuildName     string
	InviterCharID int
	InviterName   string
	TargetCharID  int
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

// GuildManager coordinates cross-channel guilds persisted in SQLite (`store.*Guild*`),
// pending guild invites, RBAC rank permissions, and live roster synchronization.
type GuildManager struct {
	mu             sync.Mutex
	inviteTTL      time.Duration
	maxMembersCap  int
	maxNoticeLen   int
	creationItemID int
	pendingInvites map[int]map[int]*guildPendingInvite // [targetCharID][guildID]
}

func (w *World) guildManager() *GuildManager {
	return w.getOrInitExt(guildExtKey, func() any {
		maxCap := defaultGuildMaxCap
		maxNotice := defaultGuildMaxNotice
		creationItem := protocol.ItemIDGuildUnionStone
		if w.gameData != nil {
			if sr := w.gameData.GetSocialRules(); sr != nil {
				if sr.Guild.MaxMembersCap > 0 {
					maxCap = sr.Guild.MaxMembersCap
				}
				if sr.Guild.MaxNoticeLength > 0 {
					maxNotice = sr.Guild.MaxNoticeLength
				}
				if sr.Guild.CreationItemID > 0 {
					creationItem = sr.Guild.CreationItemID
				}
			}
		}
		gm := &GuildManager{
			inviteTTL:      defaultGuildInviteTTL,
			maxMembersCap:  maxCap,
			maxNoticeLen:   maxNotice,
			creationItemID: creationItem,
			pendingInvites: make(map[int]map[int]*guildPendingInvite),
		}
		w.registerPlayerEnterHook(w.onGuildPlayerEnter)
		w.registerDisconnectHook(w.onGuildDisconnect)
		w.registerMapChangeHook(w.onGuildMapChange)
		return gm
	}).(*GuildManager)
}

func (gm *GuildManager) pruneLocked(now time.Time) {
	for tid, byGuild := range gm.pendingInvites {
		for gid, inv := range byGuild {
			if !now.Before(inv.ExpiresAt) {
				delete(byGuild, gid)
			}
		}
		if len(byGuild) == 0 {
			delete(gm.pendingInvites, tid)
		}
	}
}

func (w *World) guildHasPermission(rank int, perm string) bool {
	if w.gameData != nil {
		if rk, ok := w.gameData.GetGuildRank(rank); ok && rk != nil {
			return rk.HasPermission(perm)
		}
	}
	// Fallback canonical RBAC matrix (docs/25 §5.2).
	if rank == protocol.GuildRankMaster {
		return true
	}
	switch perm {
	case "chat", "view_roster", "leave":
		return rank >= protocol.GuildRankMember
	case "invite":
		return rank >= protocol.GuildRankElder
	case "expel_lower", "change_notice", "change_nickname", "gvg_manage":
		return rank >= protocol.GuildRankViceMaster
	default:
		return false
	}
}

func findGuildMember(g *store.Guild, charID int) (*store.GuildMember, bool) {
	if g == nil {
		return nil, false
	}
	for i := range g.Members {
		if g.Members[i].CharID == charID {
			return &g.Members[i], true
		}
	}
	return nil, false
}

func (w *World) buildGuildStateResp(g *store.Guild, event string) protocol.GuildStateResp {
	if g == nil {
		return protocol.GuildStateResp{
			OK:      true,
			Event:   event,
			Members: []protocol.GuildMemberState{},
		}
	}
	members := make([]protocol.GuildMemberState, 0, len(g.Members))
	for _, m := range g.Members {
		st := protocol.GuildMemberState{
			CharID:  m.CharID,
			Name:    m.CharName,
			Rank:    m.Rank,
			ClassID: m.ClassID,
			Level:   m.Level,
			Online:  false,
		}
		if ms := w.findSessionByCharID(m.CharID); ms != nil && ms.State() == StateInGame {
			_, chanID := ms.Channel()
			inGameID, mapID := ms.InGameState()
			st.Online = true
			st.ChannelID = chanID
			st.MapID = mapID
			if room := w.sessionRoom(ms); room != nil {
				if snap, ok := room.PlayerSnapshot(inGameID); ok && snap.Char != nil {
					st.Level = snap.Char.Level
					st.ClassID = snap.Char.ClassID
					st.MapID = snap.Char.MapID
				}
			}
		}
		members = append(members, st)
	}
	var emblem string
	if len(g.Emblem) > 0 {
		emblem = base64.StdEncoding.EncodeToString(g.Emblem)
	}
	return protocol.GuildStateResp{
		OK:           true,
		Event:        event,
		GuildID:      int64(g.ID),
		Name:         g.Name,
		LeaderCharID: g.LeaderCharID,
		Notice:       g.Notice,
		Emblem:       emblem,
		Members:      members,
	}
}

func (w *World) broadcastGuildState(g *store.Guild, event string, actorSess *Session, actorSeq int) {
	if g == nil {
		return
	}
	resp := w.buildGuildStateResp(g, event)
	for _, m := range g.Members {
		ms := w.findSessionByCharID(m.CharID)
		if ms == nil || ms.State() != StateInGame {
			continue
		}
		if ms == actorSess {
			ms.Send(protocol.TypeGuildState, actorSeq, resp)
		} else {
			ms.Send(protocol.TypeGuildState, 0, resp)
		}
	}
}

func (w *World) syncGuildPlayerMeta(sess *Session, guildID int, guildName string) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	if room := w.sessionRoom(sess); room != nil {
		room.setPlayerGuild(sess, guildID, guildName)
	}
}

func (w *World) onGuildPlayerEnter(sess *Session) {
	if sess == nil || sess.State() != StateInGame || w.store == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	g, ok, err := w.store.GetGuildByChar(charID)
	if err != nil || !ok || g == nil {
		return
	}
	w.syncGuildPlayerMeta(sess, g.ID, g.Name)
	w.broadcastGuildState(g, "member_online", nil, 0)
}

func (w *World) onGuildMapChange(sess *Session, fromMapID, toMapID int) {
	if sess == nil || sess.State() != StateInGame || w.store == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	g, ok, err := w.store.GetGuildByChar(charID)
	if err != nil || !ok || g == nil {
		return
	}
	w.syncGuildPlayerMeta(sess, g.ID, g.Name)
	w.broadcastGuildState(g, "member_updated", nil, 0)
}

func (w *World) onGuildDisconnect(sess *Session) {
	if sess == nil {
		return
	}
	charID := sess.CharID()
	if charID <= 0 {
		return
	}
	gm := w.guildManager()
	gm.mu.Lock()
	delete(gm.pendingInvites, charID)
	gm.mu.Unlock()

	if w.store == nil {
		return
	}
	g, ok, err := w.store.GetGuildByChar(charID)
	if err != nil || !ok || g == nil {
		return
	}
	// Build roster marking the disconnecting player offline (since detachFromWorld runs right after disconnect hooks).
	resp := w.buildGuildStateResp(g, "member_offline")
	for i := range resp.Members {
		if resp.Members[i].CharID == charID {
			resp.Members[i].Online = false
			resp.Members[i].ChannelID = 0
		}
	}
	for _, m := range g.Members {
		if m.CharID == charID {
			continue
		}
		if ms := w.findSessionByCharID(m.CharID); ms != nil && ms.State() == StateInGame {
			ms.Send(protocol.TypeGuildState, 0, resp)
		}
	}
}

// socialHasItemInCharLocked reports whether ch owns at least `need` units of itemID in Equip(2) or Etc(3).
func socialHasItemInCharLocked(ch *store.Character, itemID int, targetUID int64, need int) bool {
	if ch == nil || itemID <= 0 || need <= 0 {
		return false
	}
	if len(ch.Items) > 0 {
		total := 0
		for _, it := range ch.Items {
			if it.Container != store.ContainerEquip && it.Container != store.ContainerEtc {
				continue
			}
			if targetUID > 0 && it.UID != targetUID {
				continue
			}
			if it.ItemID == itemID && it.Count > 0 {
				total += it.Count
				if total >= need {
					return true
				}
			}
		}
		return false
	}
	total := 0
	for _, st := range ch.Inventory {
		if st.ItemID == itemID && st.Amount > 0 {
			total += st.Amount
			if total >= need {
				return true
			}
		}
	}
	return false
}

// socialConsumeItemLocked atomically decrements `need` units of itemID from ch's Equip/Etc containers,
// syncing legacy views. Returns true if consumed.
func socialConsumeItemLocked(ch *store.Character, itemID int, targetUID int64, need int) bool {
	if !socialHasItemInCharLocked(ch, itemID, targetUID, need) {
		return false
	}
	rem := need
	if len(ch.Items) > 0 {
		kept := ch.Items[:0]
		for _, it := range ch.Items {
			if rem > 0 &&
				(it.Container == store.ContainerEquip || it.Container == store.ContainerEtc) &&
				it.ItemID == itemID &&
				(targetUID == 0 || it.UID == targetUID) {
				if it.Count <= rem {
					rem -= it.Count
					continue
				}
				it.Count -= rem
				rem = 0
			}
			kept = append(kept, it)
		}
		ch.Items = kept
		ch.SyncLegacyViews()
		return rem == 0
	}

	keptInv := ch.Inventory[:0]
	for _, st := range ch.Inventory {
		if rem > 0 && st.ItemID == itemID {
			if st.Amount <= rem {
				rem -= st.Amount
				continue
			}
			st.Amount -= rem
			rem = 0
		}
		keptInv = append(keptInv, st)
	}
	ch.Inventory = keptInv
	return rem == 0
}

func (w *World) handleGuildCreate(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildCreateReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Requisição de criação de guilda inválida.",
		})
		return
	}

	charID := sess.CharID()
	name := strings.TrimSpace(req.Name)
	if !store.ValidateGuildName(name) {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Nome de guilda inválido (use 2 a 16 caracteres).",
		})
		return
	}

	gm := w.guildManager()
	notice := socialSanitizeChat(req.Notice)
	if utf8.RuneCountInString(notice) > gm.maxNoticeLen {
		notice = string([]rune(notice)[:gm.maxNoticeLen])
	}

	if existing, inGuild, _ := w.store.GetGuildByChar(charID); inGuild && existing != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você já pertence a uma guilda.",
		})
		return
	}

	room := w.sessionRoom(sess)
	if room == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Jogador não está em um mapa ativo.",
		})
		return
	}

	// 1. Pre-check item 1675 (Guild Union Stone) before hitting SQLite.
	hasStone := false
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		hasStone = socialHasItemInCharLocked(pe.Char, gm.creationItemID, 0, 1)
	})
	if !hasStone {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("É necessário possuir Guild Union Stone (item %d) para criar uma guilda.", gm.creationItemID),
		})
		return
	}

	// 2. Atomically create guild in SQLite (validating unique COLLATE NOCASE name and no existing guild).
	g, err := w.store.CreateGuild(name, charID, notice, nil)
	if err != nil {
		msg := fmt.Sprintf("Erro ao criar guilda: %v", err)
		switch {
		case errors.Is(err, store.ErrGuildNameTaken):
			msg = "Este nome de guilda já está em uso."
		case errors.Is(err, store.ErrAlreadyInGuild):
			msg = "Você já pertence a uma guilda."
		case errors.Is(err, store.ErrInvalidGuildName):
			msg = "Nome de guilda inválido (use 2 a 16 caracteres)."
		}
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   msg,
		})
		return
	}

	// 3. Consume item 1675 atomically in room & persist character; rollback guild if item vanished concurrently.
	var (
		consumed bool
		invResp  protocol.InventoryUpdateResp
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			return
		}
		if !socialConsumeItemLocked(pe.Char, gm.creationItemID, 0, 1) {
			return
		}
		if saveErr := r.store.SaveCharacter(pe.Char); saveErr != nil {
			return
		}
		consumed = true
		pe.GuildID = g.ID
		pe.GuildName = g.Name
		invResp = r.buildInventoryUpdate(pe.Char)
		invResp.Reason = "guild_create"
	})
	if !consumed {
		_ = w.store.DisbandGuild(g.ID)
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Falha ao consumir Guild Union Stone (item %d).", gm.creationItemID),
		})
		return
	}

	sess.Send(protocol.TypeInventoryUpdate, 0, invResp)
	sess.Send(protocol.TypeGuildState, seq, w.buildGuildStateResp(g, "created"))
}

func (w *World) handleGuildInvite(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildInviteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Requisição de convite de guilda inválida.",
		})
		return
	}

	inviterCharID := sess.CharID()
	inviterName := sess.CharName()
	g, ok, err := w.store.GetGuildByChar(inviterCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}

	callerMember, exists := findGuildMember(g, inviterCharID)
	if !exists || !w.guildHasPermission(callerMember.Rank, "invite") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Seu cargo na guilda não tem permissão para convidar membros.",
		})
		return
	}

	gm := w.guildManager()
	if len(g.Members) >= gm.maxMembersCap {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("A guilda atingiu o limite máximo de %d membros.", gm.maxMembersCap),
		})
		return
	}

	targetName := strings.TrimSpace(req.TargetName)
	targetSess := w.findSessionByCharName(targetName)
	if targetSess == nil || targetSess.State() != StateInGame {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Jogador %q está offline ou não foi encontrado.", targetName),
		})
		return
	}

	targetCharID := targetSess.CharID()
	if targetCharID == inviterCharID {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você já está na guilda.",
		})
		return
	}
	if blocked, bErr := w.store.IsBlocked(targetCharID, inviterCharID); bErr == nil && blocked {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Não foi possível convidar este jogador (bloqueado).",
		})
		return
	}
	if _, already, _ := w.store.GetGuildByChar(targetCharID); already {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "O jogador alvo já pertence a uma guilda.",
		})
		return
	}

	now := time.Now()
	gm.mu.Lock()
	gm.pruneLocked(now)
	if gm.pendingInvites[targetCharID] == nil {
		gm.pendingInvites[targetCharID] = make(map[int]*guildPendingInvite)
	}
	gm.pendingInvites[targetCharID][g.ID] = &guildPendingInvite{
		GuildID:       g.ID,
		GuildName:     g.Name,
		InviterCharID: inviterCharID,
		InviterName:   inviterName,
		TargetCharID:  targetCharID,
		CreatedAt:     now,
		ExpiresAt:     now.Add(gm.inviteTTL),
	}
	gm.mu.Unlock()

	invInfo := &protocol.GuildInviteInfo{
		GuildID:       int64(g.ID),
		GuildName:     g.Name,
		InviterCharID: inviterCharID,
		InviterName:   inviterName,
	}
	targetSess.Send(protocol.TypeGuildState, 0, protocol.GuildStateResp{
		OK:            true,
		Event:         "invited",
		GuildID:       int64(g.ID),
		Name:          g.Name,
		Members:       []protocol.GuildMemberState{},
		PendingInvite: invInfo,
	})
	resp := w.buildGuildStateResp(g, "invite_sent")
	resp.PendingInvite = invInfo
	sess.Send(protocol.TypeGuildState, seq, resp)
}

func (w *World) handleGuildRespond(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildRespondReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Resposta de convite de guilda inválida.",
		})
		return
	}

	charID := sess.CharID()
	gm := w.guildManager()
	now := time.Now()
	gm.mu.Lock()
	gm.pruneLocked(now)

	byGuild := gm.pendingInvites[charID]
	var matched *guildPendingInvite
	for _, inv := range byGuild {
		if req.GuildID > 0 && int64(inv.GuildID) != req.GuildID {
			continue
		}
		if matched == nil || inv.CreatedAt.After(matched.CreatedAt) {
			matched = inv
		}
	}
	if matched == nil {
		gm.mu.Unlock()
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Convite de guilda inexistente ou expirado.",
		})
		return
	}
	delete(byGuild, matched.GuildID)
	if len(byGuild) == 0 {
		delete(gm.pendingInvites, charID)
	}
	gm.mu.Unlock()

	if !req.Accept {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      true,
			Event:   "declined",
			Members: []protocol.GuildMemberState{},
		})
		if is := w.findSessionByCharID(matched.InviterCharID); is != nil && is.State() == StateInGame {
			is.Send(protocol.TypeGuildState, 0, protocol.GuildStateResp{
				OK:      true,
				Event:   "invite_declined",
				GuildID: int64(matched.GuildID),
				Name:    matched.GuildName,
				Members: []protocol.GuildMemberState{},
			})
		}
		return
	}

	g, ok, err := w.store.GetGuildByID(matched.GuildID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Esta guilda não existe mais.",
		})
		return
	}
	if len(g.Members) >= gm.maxMembersCap {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "A guilda está cheia.",
		})
		return
	}

	if err := w.store.AddGuildMember(g.ID, charID, protocol.GuildRankMember); err != nil {
		msg := fmt.Sprintf("Não foi possível entrar na guilda: %v", err)
		if errors.Is(err, store.ErrAlreadyInGuild) {
			msg = "Você já pertence a uma guilda."
		}
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   msg,
		})
		return
	}

	updated, ok, err := w.store.GetGuildByID(g.ID)
	if err != nil || !ok {
		return
	}
	w.syncGuildPlayerMeta(sess, updated.ID, updated.Name)
	w.broadcastGuildState(updated, "joined", sess, seq)
}

func (w *World) handleGuildLeave(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	charID := sess.CharID()
	g, ok, err := w.store.GetGuildByChar(charID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}
	member, exists := findGuildMember(g, charID)
	if !exists || !w.guildHasPermission(member.Rank, "leave") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Sem permissão para sair da guilda.",
		})
		return
	}
	if g.LeaderCharID == charID || member.Rank == protocol.GuildRankMaster {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "O Mestre da guilda deve transferir a liderança ou dissolver a guilda antes de sair.",
		})
		return
	}

	if err := w.store.RemoveGuildMember(g.ID, charID); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Erro ao sair da guilda: %v", err),
		})
		return
	}

	w.syncGuildPlayerMeta(sess, 0, "")
	sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
		OK:      true,
		Event:   "left",
		GuildID: 0,
		Members: []protocol.GuildMemberState{},
	})

	if updated, ok, err := w.store.GetGuildByID(g.ID); err == nil && ok && updated != nil {
		w.broadcastGuildState(updated, "member_left", nil, 0)
	}
}

func (w *World) handleGuildExpel(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildExpelReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Requisição de expulsão inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	g, ok, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}

	callerMember, exists := findGuildMember(g, callerCharID)
	if !exists || !w.guildHasPermission(callerMember.Rank, "expel_lower") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Seu cargo não tem permissão para expulsar membros da guilda.",
		})
		return
	}

	if req.TargetCharID <= 0 || req.TargetCharID == callerCharID {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Alvo inválido para expulsão.",
		})
		return
	}
	targetMember, targetExists := findGuildMember(g, req.TargetCharID)
	if !targetExists {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Membro alvo não pertence à sua guilda.",
		})
		return
	}
	if targetMember.Rank >= callerMember.Rank || targetMember.CharID == g.LeaderCharID {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você só pode expulsar membros de cargo inferior ao seu.",
		})
		return
	}

	if err := w.store.RemoveGuildMember(g.ID, req.TargetCharID); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Erro ao expulsar membro: %v", err),
		})
		return
	}

	if targetSess := w.findSessionByCharID(req.TargetCharID); targetSess != nil && targetSess.State() == StateInGame {
		w.syncGuildPlayerMeta(targetSess, 0, "")
		targetSess.Send(protocol.TypeGuildState, 0, protocol.GuildStateResp{
			OK:      true,
			Event:   "expelled",
			GuildID: 0,
			Members: []protocol.GuildMemberState{},
		})
	}

	if updated, ok, err := w.store.GetGuildByID(g.ID); err == nil && ok && updated != nil {
		w.broadcastGuildState(updated, "member_expelled", sess, seq)
	}
}

func (w *World) handleGuildPromote(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildPromoteReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Requisição de promoção inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	g, ok, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}

	callerMember, exists := findGuildMember(g, callerCharID)
	if !exists || !w.guildHasPermission(callerMember.Rank, "promote_demote") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Apenas o Mestre da guilda pode promover ou rebaixar cargos.",
		})
		return
	}

	if req.NewRank < protocol.GuildRankMember || req.NewRank >= protocol.GuildRankMaster {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Cargo alvo inválido (use 1..4; para Mestre use guild.transfer).",
		})
		return
	}
	if req.TargetCharID <= 0 || req.TargetCharID == callerCharID {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Alvo inválido para alteração de cargo.",
		})
		return
	}
	if _, targetExists := findGuildMember(g, req.TargetCharID); !targetExists {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Jogador alvo não pertence à sua guilda.",
		})
		return
	}

	if err := w.store.UpdateGuildMemberRank(g.ID, req.TargetCharID, req.NewRank); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Erro ao atualizar cargo: %v", err),
		})
		return
	}

	if updated, ok, err := w.store.GetGuildByID(g.ID); err == nil && ok && updated != nil {
		w.broadcastGuildState(updated, "promoted", sess, seq)
	}
}

func (w *World) handleGuildTransfer(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	var req protocol.GuildTransferReq
	if err := json.Unmarshal(raw, &req); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Requisição de transferência inválida.",
		})
		return
	}

	callerCharID := sess.CharID()
	g, ok, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}

	callerMember, exists := findGuildMember(g, callerCharID)
	if !exists || callerMember.Rank != protocol.GuildRankMaster || !w.guildHasPermission(callerMember.Rank, "transfer_leadership") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Apenas o Mestre da guilda pode transferir a liderança.",
		})
		return
	}

	if req.TargetCharID <= 0 || req.TargetCharID == callerCharID {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Selecione outro membro da guilda para ser o novo Mestre.",
		})
		return
	}
	if _, targetExists := findGuildMember(g, req.TargetCharID); !targetExists {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "O sucessor informado não pertence à sua guilda.",
		})
		return
	}

	if err := w.store.TransferGuildLeader(g.ID, callerCharID, req.TargetCharID); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Erro ao transferir liderança: %v", err),
		})
		return
	}

	if updated, ok, err := w.store.GetGuildByID(g.ID); err == nil && ok && updated != nil {
		w.broadcastGuildState(updated, "leadership_transferred", sess, seq)
	}
}

func (w *World) handleGuildDisband(sess *Session, seq int, raw json.RawMessage) {
	if sess == nil || sess.State() != StateInGame {
		return
	}
	callerCharID := sess.CharID()
	g, ok, err := w.store.GetGuildByChar(callerCharID)
	if err != nil || !ok || g == nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Você não pertence a uma guilda.",
		})
		return
	}

	callerMember, exists := findGuildMember(g, callerCharID)
	if !exists || callerMember.Rank != protocol.GuildRankMaster || !w.guildHasPermission(callerMember.Rank, "disband") {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   "Apenas o Mestre da guilda pode dissolvê-la.",
		})
		return
	}

	// Copy member list before permanent SQLite deletion.
	formerMembers := append([]store.GuildMember(nil), g.Members...)
	if err := w.store.DisbandGuild(g.ID); err != nil {
		sess.Send(protocol.TypeGuildState, seq, protocol.GuildStateResp{
			OK:      false,
			Members: []protocol.GuildMemberState{},
			Error:   fmt.Sprintf("Erro ao dissolver guilda: %v", err),
		})
		return
	}

	// Clear any pending invites for the disbanded guild.
	gm := w.guildManager()
	gm.mu.Lock()
	for tid, byGuild := range gm.pendingInvites {
		delete(byGuild, g.ID)
		if len(byGuild) == 0 {
			delete(gm.pendingInvites, tid)
		}
	}
	gm.mu.Unlock()

	disbandResp := protocol.GuildStateResp{
		OK:      true,
		Event:   "disbanded",
		GuildID: 0,
		Members: []protocol.GuildMemberState{},
	}
	for _, m := range formerMembers {
		ms := w.findSessionByCharID(m.CharID)
		if ms == nil || ms.State() != StateInGame {
			continue
		}
		w.syncGuildPlayerMeta(ms, 0, "")
		if ms == sess {
			ms.Send(protocol.TypeGuildState, seq, disbandResp)
		} else {
			ms.Send(protocol.TypeGuildState, 0, disbandResp)
		}
	}
}

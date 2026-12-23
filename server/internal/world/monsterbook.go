package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	// monsterBookExtKey is the World.ext registry key for the MonsterBook subsystem.
	monsterBookExtKey = "monsterbook"

	// DefaultMonsterBookTransformDuration matches the classic 30-minute Wonder King
	// monster transformation duration (PT-BR: "Transforme-se ... por 30 minutos!").
	DefaultMonsterBookTransformDuration = 30 * time.Minute

	// DefaultMonsterBookTransformCooldown prevents packet spam while keeping normal play responsive.
	DefaultMonsterBookTransformCooldown = 3 * time.Second

	// MonsterBookMasteryTier1Kills is the first mastery threshold (5 defeats/registrations).
	MonsterBookMasteryTier1Kills = 5

	// MonsterBookMasteryFullKills matches canonical required_count=30 in CollectionClientData.ccb.
	MonsterBookMasteryFullKills = 30
)

var (
	// ErrMonsterBookCashCardForbidden rejects legacy Cash Monster Cards under strict anti-P2W policy.
	ErrMonsterBookCashCardForbidden = errors.New("carta de chefe Cash bloqueada pela política anti-P2W")
	// ErrMonsterBookMobNotUnlocked is returned when transforming into an undiscovered mob.
	ErrMonsterBookMobNotUnlocked = errors.New("monstro ainda não desbloqueado no Livro de Monstros")
	// ErrMonsterBookMobInvalid is returned for unknown or non-monster IDs.
	ErrMonsterBookMobInvalid = errors.New("monstro inválido para o Livro de Monstros")
	// ErrMonsterBookTransformCooldown is returned when transforming again before cooldown expires.
	ErrMonsterBookTransformCooldown = errors.New("aguarde o tempo de recarga para se transformar novamente")
	// ErrMonsterBookPlayerDead is returned when attempting to transform while defeated.
	ErrMonsterBookPlayerDead = errors.New("personagem derrotado não pode se transformar")
)

// legacyCashCardItemIDs lists the 6 legacy Cash Boss Card items strictly excluded by anti-P2W policy.
var legacyCashCardItemIDs = map[int]struct{}{
	4506: {}, // Mark Card
	4507: {}, // Rambong Card
	4508: {}, // Lind Hawk Card
	4833: {}, // Hatchling Card
	4834: {}, // Turtle Monster Card
	4835: {}, // Skinny Cutlus Card
}

// canonicalCardSetMobIDs maps the 7 classic normal 3-card set names (from CollectionClientData.ccb)
// to their authoritative mob IDs in shared/data/npcs.json.
var canonicalCardSetMobIDs = map[string]int{
	"puma":      21,  // Yellow Puma
	"pony":      531, // Pony
	"bees":      115, // Bee
	"bee":       115, // Bee
	"hafen":     421, // Hafen
	"chups":     24,  // Chups
	"mad woman": 127, // Mad Woman
	"chubby":    106, // Chubby
}

// MonsterBookBonus represents deterministic, fair, non-P2W passive collection bonuses
// earned exclusively through defeating monsters and collecting classic Monster Cards.
type MonsterBookBonus struct {
	UnlockedCount int    `json:"unlocked_count"`
	MasteredCount int    `json:"mastered_count"`
	CompletedSets int    `json:"completed_sets"`
	MaxHP         int    `json:"max_hp"`
	MaxMP         int    `json:"max_mp"`
	PhysDef       int    `json:"phys_def"`
	ElemDef       int    `json:"elem_def"`
	Melee         int    `json:"melee"`
	MagicPower    int    `json:"magic_power"`
	Hit           int    `json:"hit"`
	Crit          int    `json:"crit"`
	TierNamePTBR  string `json:"tier_name_ptbr"`
}

func (b MonsterBookBonus) isZero() bool {
	return b.MaxHP == 0 && b.MaxMP == 0 && b.PhysDef == 0 && b.ElemDef == 0 &&
		b.Melee == 0 && b.MagicPower == 0 && b.Hit == 0 && b.Crit == 0
}

func (b MonsterBookBonus) toProtocolState() *protocol.MonsterBookPassiveBonusState {
	if b.isZero() {
		return nil
	}
	return &protocol.MonsterBookPassiveBonusState{
		MaxHP:   b.MaxHP,
		MaxMP:   b.MaxMP,
		MinAtk:  b.Melee,
		MaxAtk:  b.Melee,
		MinMAtk: b.MagicPower,
		MaxMAtk: b.MagicPower,
		Def:     b.PhysDef,
		MDef:    b.ElemDef,
		Hit:     b.Hit,
		Crit:    b.Crit,
	}
}

type monsterBookCharRuntime struct {
	transformedMobID int
	transformUntil   time.Time
	lastTransformAt  time.Time
	cardSlots        map[int]map[string]int // mobID -> slot ("A"|"B"|"C") -> count
}

type monsterBookManager struct {
	initOnce sync.Once

	mu                sync.Mutex
	transformCooldown time.Duration
	transformDuration time.Duration
	nowFn             func() time.Time
	byChar            map[int]*monsterBookCharRuntime
}

func newMonsterBookManager() *monsterBookManager {
	return &monsterBookManager{
		transformCooldown: DefaultMonsterBookTransformCooldown,
		transformDuration: DefaultMonsterBookTransformDuration,
		nowFn:             time.Now,
		byChar:            make(map[int]*monsterBookCharRuntime),
	}
}

func (w *World) monsterBook() *monsterBookManager {
	return w.getOrInitExt(monsterBookExtKey, func() any {
		return newMonsterBookManager()
	}).(*monsterBookManager)
}

func (m *monsterBookManager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *monsterBookManager) runtimeLocked(charID int) *monsterBookCharRuntime {
	rt, ok := m.byChar[charID]
	if !ok {
		rt = &monsterBookCharRuntime{
			cardSlots: make(map[int]map[string]int),
		}
		m.byChar[charID] = rt
	}
	return rt
}

// InitMonsterBook idempotently registers MonsterBook lifecycle hooks on World:
//   - Mob kill hook: unlocks/increments character_monsterbook on defeat and pushes monsterbook.state.
//   - Player enter hook: pushes the initial monsterbook.state snapshot on world entry.
//   - Disconnect hook: clears ephemeral cooldown/transform runtime state.
func (w *World) InitMonsterBook() {
	if w == nil {
		return
	}
	mb := w.monsterBook()
	mb.initOnce.Do(func() {
		w.addMobKillHook(w.onMobKilledForMonsterBook)
		w.registerPlayerEnterHook(w.sendMonsterBookSnapshot)
		w.registerDisconnectHook(w.onDisconnectMonsterBook)
	})
}

// initMonsterBook is an unexported alias matching initEconomyHooks/initCombatQuestHooks/initSocial.
func (w *World) initMonsterBook() {
	w.InitMonsterBook()
}

// SetMonsterBookTransformCooldown configures the transform cooldown duration (useful for deterministic tests).
func (w *World) SetMonsterBookTransformCooldown(d time.Duration) {
	if w == nil {
		return
	}
	mb := w.monsterBook()
	mb.mu.Lock()
	mb.transformCooldown = d
	mb.mu.Unlock()
}

// SetMonsterBookClock overrides the clock used for cooldown/expiry calculations (useful for tests).
func (w *World) SetMonsterBookClock(fn func() time.Time) {
	if w == nil {
		return
	}
	mb := w.monsterBook()
	mb.mu.Lock()
	if fn == nil {
		mb.nowFn = time.Now
	} else {
		mb.nowFn = fn
	}
	mb.mu.Unlock()
}

// IsLegacyCashMonsterCard reports whether itemID is one of the 6 banned legacy Cash Boss Cards.
func IsLegacyCashMonsterCard(itemID int) bool {
	_, ok := legacyCashCardItemIDs[itemID]
	return ok
}

// IsMonsterCardItem reports whether itemID is a valid classic (non-P2W) Monster Book card item
// or a banned legacy Cash card (so callers can reject banned cards cleanly instead of treating them as potions).
func (w *World) IsMonsterCardItem(itemID int) bool {
	if itemID <= 0 {
		return false
	}
	if IsLegacyCashMonsterCard(itemID) {
		return true
	}
	if w == nil || w.gameData == nil {
		return false
	}
	_, _, ok := w.gameData.GetMonsterBookSetByCardItem(itemID)
	return ok
}

// resolveCardSetMobID resolves a MonsterBookCardSet to its authoritative mobID in CanonicalNPCs.
func resolveCardSetMobID(gd *data.GameData, set *data.MonsterBookCardSet) int {
	if set == nil {
		return 0
	}
	if set.MobIDConfirmed != nil && *set.MobIDConfirmed > 0 {
		return *set.MobIDConfirmed
	}
	key := strings.ToLower(strings.TrimSpace(set.SetName))
	if id, ok := canonicalCardSetMobIDs[key]; ok {
		return id
	}
	if gd != nil && key != "" {
		// Deterministic scan sorted by NPC ID so lookup never depends on map iteration order.
		ids := make([]int, 0, len(gd.CanonicalNPCs))
		for id := range gd.CanonicalNPCs {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			npc := gd.CanonicalNPCs[id]
			if npc == nil || npc.HP <= 0 {
				continue
			}
			if strings.Contains(strings.ToLower(npc.Name), key) {
				return id
			}
		}
	}
	return 0
}

// HandleMonsterBookList handles `monsterbook.list`: returns all unlocked monsters persisted in
// character_monsterbook together with the active transformation mob ID.
func (w *World) HandleMonsterBookList(s *Session, seq int, _ json.RawMessage) {
	if s == nil {
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		s.Send(protocol.TypeMonsterBookState, seq, protocol.MonsterBookStateResp{
			OK:           false,
			UnlockedMobs: []protocol.MonsterBookEntry{},
			Error:        "Personagem não está no mundo.",
		})
		return
	}

	resp, err := w.buildMonsterBookStateResp(charID, "list", s)
	if err != nil {
		s.Send(protocol.TypeMonsterBookState, seq, protocol.MonsterBookStateResp{
			OK:           false,
			UnlockedMobs: []protocol.MonsterBookEntry{},
			Error:        err.Error(),
		})
		return
	}
	s.Send(protocol.TypeMonsterBookState, seq, resp)
}

// HandleMonsterBookTransform handles `monsterbook.transform`:
//   - mob_id == 0: reverts transformation immediately and broadcasts to the MapRoom.
//   - mob_id > 0: validates player alive, mob valid/non-P2W, mob unlocked in character_monsterbook,
//     and transform cooldown, then updates MapRoom and broadcasts to other players.
func (w *World) HandleMonsterBookTransform(s *Session, seq int, raw json.RawMessage) {
	if s == nil {
		return
	}
	var req protocol.MonsterBookTransformReq
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			w.sendMonsterBookError(s, seq, "Pedido de transformação inválido.")
			return
		}
	}

	charID := s.CharID()
	if charID <= 0 {
		w.sendMonsterBookError(s, seq, "Personagem não está no mundo.")
		return
	}

	room := w.sessionRoom(s)
	if room == nil {
		w.sendMonsterBookError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	// Revert transformation (mob_id == 0): always allowed with zero cooldown.
	if req.MobID <= 0 {
		mb := w.monsterBook()
		mb.mu.Lock()
		rt := mb.runtimeLocked(charID)
		rt.transformedMobID = 0
		rt.transformUntil = time.Time{}
		mb.mu.Unlock()

		room.SetPlayerTransformedMob(s, 0)

		resp, err := w.buildMonsterBookStateResp(charID, "reverted", s)
		if err != nil {
			w.sendMonsterBookError(s, seq, err.Error())
			return
		}
		resp.TransformedMobID = 0
		s.Send(protocol.TypeMonsterBookState, seq, resp)
		return
	}

	// Validate player is alive in the room.
	var (
		inRoom bool
		isDead bool
	)
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(s)
		if !ok || pe == nil || pe.Char == nil {
			return
		}
		inRoom = true
		isDead = pe.Dead || pe.Char.HP <= 0
	})
	if !inRoom {
		w.sendMonsterBookError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}
	if isDead {
		w.sendMonsterBookError(s, seq, ErrMonsterBookPlayerDead.Error())
		return
	}

	// Validate data-driven mob metadata (accepts any valid mob in CanonicalNPCs / MonsterBookRules).
	if w.gameData != nil {
		if _, ok := w.gameData.GetMonsterBookMob(req.MobID); !ok {
			w.sendMonsterBookError(s, seq, ErrMonsterBookMobInvalid.Error())
			return
		}
	}

	// Verify mob is unlocked in persistent SQL store.
	entries, err := w.store.MonsterBookList(charID)
	if err != nil {
		w.sendMonsterBookError(s, seq, fmt.Sprintf("Falha ao consultar Livro de Monstros: %v", err))
		return
	}
	unlocked := false
	for _, e := range entries {
		if e.MobID == req.MobID {
			unlocked = true
			break
		}
	}
	if !unlocked {
		w.sendMonsterBookError(s, seq, ErrMonsterBookMobNotUnlocked.Error())
		return
	}

	// Enforce anti-spam transform cooldown and set classic 30-minute transform duration.
	mb := w.monsterBook()
	mb.mu.Lock()
	now := mb.now()
	rt := mb.runtimeLocked(charID)
	if mb.transformCooldown > 0 && !rt.lastTransformAt.IsZero() && now.Sub(rt.lastTransformAt) < mb.transformCooldown {
		mb.mu.Unlock()
		w.sendMonsterBookError(s, seq, ErrMonsterBookTransformCooldown.Error())
		return
	}
	rt.transformedMobID = req.MobID
	rt.lastTransformAt = now
	if mb.transformDuration > 0 {
		rt.transformUntil = now.Add(mb.transformDuration)
	}
	mb.mu.Unlock()

	// Apply transformation on the MapRoom goroutine (broadcasts to other players on the map).
	if !room.SetPlayerTransformedMob(s, req.MobID) {
		mb.mu.Lock()
		rt := mb.runtimeLocked(charID)
		rt.transformedMobID = 0
		rt.transformUntil = time.Time{}
		mb.mu.Unlock()
		w.sendMonsterBookError(s, seq, ErrPlayerNotInRoom.Error())
		return
	}

	resp, err := w.buildMonsterBookStateRespWithEntries(charID, "transformed", entries, req.MobID)
	if err != nil {
		w.sendMonsterBookError(s, seq, err.Error())
		return
	}
	s.Send(protocol.TypeMonsterBookState, seq, resp)
}

// RegisterMonsterCard registers a classic Monster Card item (4480..4838) for an online session,
// persists progress in character_monsterbook and character_monsterbook_cards, recalculates derived stats,
// and pushes monsterbook.state + player.stats_update to the client.
// Returns (resp, isCardItem, err). When itemID is not a Monster Card, returns (nil, false, nil).
func (w *World) RegisterMonsterCard(s *Session, itemID int) (*protocol.MonsterBookStateResp, bool, error) {
	if w == nil || s == nil || itemID <= 0 {
		return nil, false, nil
	}
	if !w.IsMonsterCardItem(itemID) {
		return nil, false, nil
	}
	charID := s.CharID()
	if charID <= 0 {
		return nil, true, ErrPlayerNotInRoom
	}
	currentTransform := w.activeTransformedMobID(charID, s)
	resp, okCard, err := w.RegisterMonsterCardLocked(charID, itemID, currentTransform)
	if err != nil || !okCard {
		return nil, okCard, err
	}
	s.Send(protocol.TypeMonsterBookState, 0, *resp)
	if resp.Announcement != "" {
		msg := "Anúncio : " + resp.Announcement
		s.Send(protocol.TypeNotice, 0, protocol.Notice{
			Level:   "announcement",
			Lines:   []string{msg},
			Message: msg,
		})
	}
	if room := w.sessionRoom(s); room != nil {
		var (
			statsResp protocol.PlayerStatsUpdateResp
			hasStats  bool
		)
		room.runLocked(func(r *MapRoom) {
			if pe, ok := r.getPlayerBySession(s); ok && pe != nil {
				r.syncPlayerDerivedLocked(pe)
				statsResp = r.buildStatsUpdate(pe)
				hasStats = true
			}
		})
		if hasStats {
			s.Send(protocol.TypePlayerStatsUpdate, 0, statsResp)
		}
	}
	return resp, true, nil
}

// RegisterMonsterCardLocked registers a classic Monster Card item without invoking room.Do,
// making it safe to call directly from inside MapRoom.runLocked (e.g. handleInventoryUse).
// Persists both the mob unlock (character_monsterbook) and the specific A/B/C card (character_monsterbook_cards).
// Callers must send the returned *MonsterBookStateResp to the session AFTER leaving room.runLocked.
func (w *World) RegisterMonsterCardLocked(charID int, itemID int, currentTransformedMobID int) (*protocol.MonsterBookStateResp, bool, error) {
	if w == nil || itemID <= 0 {
		return nil, false, nil
	}
	if IsLegacyCashMonsterCard(itemID) {
		return nil, true, ErrMonsterBookCashCardForbidden
	}
	if w.gameData == nil {
		return nil, false, nil
	}
	if w.gameData.IsExcludedItem(itemID) {
		return nil, false, nil
	}
	set, slot, ok := w.gameData.GetMonsterBookSetByCardItem(itemID)
	if !ok || set == nil {
		return nil, false, nil
	}

	mobID := resolveCardSetMobID(w.gameData, set)
	if mobID <= 0 {
		return nil, true, ErrMonsterBookMobInvalid
	}

	if w.store == nil {
		return nil, true, errors.New("armazenamento indisponível")
	}
	if _, err := w.store.MonsterBookUnlock(charID, mobID, 1); err != nil {
		return nil, true, err
	}
	if _, err := w.store.MonsterBookRegisterCard(charID, mobID, itemID); err != nil {
		return nil, true, err
	}

	// Track per-slot ("A"|"B"|"C") card progress in runtime manager as well (persisted in SQLite above).
	normSlot := strings.ToUpper(strings.TrimSpace(slot))
	mb := w.monsterBook()
	mb.mu.Lock()
	rt := mb.runtimeLocked(charID)
	if rt.cardSlots[mobID] == nil {
		rt.cardSlots[mobID] = make(map[string]int, 3)
	}
	rt.cardSlots[mobID][normSlot]++
	mb.mu.Unlock()

	entries, err := w.store.MonsterBookList(charID)
	if err != nil {
		return nil, true, err
	}
	built, err := w.buildMonsterBookStateRespWithEntries(charID, "card_registered", entries, currentTransformedMobID)
	if err != nil {
		return nil, true, err
	}
	cardLabel, announcement := monsterBookCardLabelPTBR(set, normSlot)
	built.CardItemID = itemID
	built.CardSlot = normSlot
	built.CardLabel = cardLabel
	built.Announcement = announcement
	return &built, true, nil
}

// UnlockMonsterBookMob unlocks or increments kills for mobID in SQLite character_monsterbook.
func (w *World) UnlockMonsterBookMob(charID, mobID, killDelta int) (*store.MonsterBookEntry, error) {
	if w == nil || w.store == nil {
		return nil, errors.New("world store indisponível")
	}
	if w.gameData != nil {
		if _, ok := w.gameData.GetMonsterBookMob(mobID); !ok {
			return nil, ErrMonsterBookMobInvalid
		}
	}
	return w.store.MonsterBookUnlock(charID, mobID, killDelta)
}

// MonsterBookPassiveBonus calculates deterministic passive collection stats for charID
// from its persisted character_monsterbook and character_monsterbook_cards rows (strictly anti-P2W:
// earned via gameplay only and fully hydrated from SQLite across restarts).
func (w *World) MonsterBookPassiveBonus(charID int) MonsterBookBonus {
	if w == nil || w.store == nil || charID <= 0 {
		return MonsterBookBonus{TierNamePTBR: "Aprendiz de Bestiário"}
	}
	entries, err := w.store.MonsterBookList(charID)
	if err != nil {
		return MonsterBookBonus{TierNamePTBR: "Aprendiz de Bestiário"}
	}
	cards, _ := w.store.MonsterBookListCards(charID)
	return w.computeMonsterBookPassiveBonus(charID, entries, cards)
}

func (w *World) computeMonsterBookPassiveBonus(charID int, entries []store.MonsterBookEntry, cards []store.StoredMonsterBookCard) MonsterBookBonus {
	bonus := MonsterBookBonus{
		TierNamePTBR: "Aprendiz de Bestiário",
	}
	if len(entries) == 0 && len(cards) == 0 {
		return bonus
	}

	bonus.UnlockedCount = len(entries)
	for _, e := range entries {
		// Tutorial training dummy Scarecrow (20) and town prop Tiger Statue (510) are tracked
		// in the bestiary list but do not alter canonical tutorial combat stats (world_test.go).
		if e.MobID == 20 || e.MobID == 510 {
			continue
		}
		// Base discovery bonus per unique combat monster registered.
		bonus.MaxHP += 5
		bonus.MaxMP += 2
		bonus.PhysDef += 1

		// Mastery tier 1 (5 defeats/registrations).
		if e.Kills >= MonsterBookMasteryTier1Kills {
			bonus.Melee += 1
			bonus.MagicPower += 1
		}
		// Full mastery (30 defeats/registrations — matches .ccb required_count=30).
		if e.Kills >= MonsterBookMasteryFullKills {
			bonus.MasteredCount++
			bonus.MaxHP += 10
			bonus.PhysDef += 2
			bonus.ElemDef += 1
		}
	}

	// Count completed classic 3-card sets strictly from persisted SQLite cards (survives restarts!),
	// with runtime fallback if a card was registered in-memory without SQL rows.
	registeredCardIDs := make(map[int]struct{}, len(cards))
	for _, c := range cards {
		if c.CardItemID > 0 {
			registeredCardIDs[c.CardItemID] = struct{}{}
		}
	}
	if len(registeredCardIDs) > 0 {
		// Deterministic per-card bonus for every distinct classic Monster Card registered.
		bonus.MaxHP += len(registeredCardIDs) * 2
		bonus.MaxMP += len(registeredCardIDs) * 1
	}

	if w != nil && w.gameData != nil && len(registeredCardIDs) > 0 {
		rules := w.gameData.GetMonsterBookRules()
		for i := range rules.CardCatalog.Normal3CardSets {
			set := &rules.CardCatalog.Normal3CardSets[i]
			if len(set.CardItems) == 0 {
				continue
			}
			allOwned := true
			for _, ci := range set.CardItems {
				if _, has := registeredCardIDs[ci.ItemID]; !has {
					allOwned = false
					break
				}
			}
			if allOwned {
				bonus.CompletedSets++
			}
		}
	} else if w != nil {
		mb := w.monsterBook()
		mb.mu.Lock()
		if rt, ok := mb.byChar[charID]; ok {
			for _, slots := range rt.cardSlots {
				if slots["A"] > 0 && slots["B"] > 0 && slots["C"] > 0 {
					bonus.CompletedSets++
				}
			}
		}
		mb.mu.Unlock()
	}

	if bonus.CompletedSets > 0 {
		bonus.MaxHP += bonus.CompletedSets * 15
		bonus.MaxMP += bonus.CompletedSets * 5
		bonus.Melee += bonus.CompletedSets * 2
		bonus.MagicPower += bonus.CompletedSets * 2
		bonus.ElemDef += bonus.CompletedSets * 2
		bonus.Hit += bonus.CompletedSets * 2
		bonus.Crit += bonus.CompletedSets * 1
	}

	switch {
	case bonus.UnlockedCount >= 12 || bonus.MasteredCount >= 5:
		bonus.TierNamePTBR = "Mestre do Bestiário"
	case bonus.UnlockedCount >= 6 || bonus.MasteredCount >= 2:
		bonus.TierNamePTBR = "Estudioso de Elgale"
	case bonus.UnlockedCount >= 3:
		bonus.TierNamePTBR = "Caçador de Monstros"
	case bonus.UnlockedCount >= 1:
		bonus.TierNamePTBR = "Explorador Iniciante"
	}
	return bonus
}

// onMobKilledForMonsterBook is registered via World.addMobKillHook and invoked inside MapRoom.killMobLocked.
// It persists automatic bestiary progress for the killer, refreshes derived stats when a tier/unlock changes,
// and pushes an updated monsterbook.state (and player.stats_update when passive bonus changed).
func (w *World) onMobKilledForMonsterBook(room *MapRoom, killer *PlayerEntity, mob *NPCInstance) {
	if w == nil || w.store == nil || killer == nil || killer.Char == nil || mob == nil {
		return
	}
	mobID := mob.NpcID
	if mobID <= 0 {
		return
	}
	if w.gameData != nil {
		if _, ok := w.gameData.GetMonsterBookMob(mobID); !ok {
			return
		}
	}

	entry, err := w.store.MonsterBookUnlock(killer.Char.CharID, mobID, 1)
	if err != nil || entry == nil {
		return
	}

	entries, err := w.store.MonsterBookList(killer.Char.CharID)
	if err != nil {
		return
	}
	event := "updated"
	if entry.Kills == 1 {
		event = "unlocked"
	}
	bonusChanged := mobID != 20 && mobID != 510 &&
		(entry.Kills == 1 || entry.Kills == MonsterBookMasteryTier1Kills || entry.Kills == MonsterBookMasteryFullKills)
	if bonusChanged && room != nil {
		room.syncPlayerDerivedLocked(killer)
	}
	if killer.Session != nil {
		resp, err := w.buildMonsterBookStateRespWithEntries(killer.Char.CharID, event, entries, killer.TransformedMobID)
		if err == nil {
			killer.Session.Send(protocol.TypeMonsterBookState, 0, resp)
		}
		if bonusChanged && room != nil {
			killer.Session.Send(protocol.TypePlayerStatsUpdate, 0, room.buildStatsUpdate(killer))
		}
	}
}

// sendMonsterBookSnapshot pushes the character's persisted MonsterBook state upon entering the world
// only when non-empty (preserving v1.0.0 backward compatibility with zero unsolicited empty frames).
func (w *World) sendMonsterBookSnapshot(s *Session) {
	if w == nil || s == nil {
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		return
	}
	resp, err := w.buildMonsterBookStateResp(charID, "snapshot", s)
	if err != nil {
		return
	}
	if len(resp.UnlockedMobs) == 0 && resp.TransformedMobID == 0 {
		return
	}
	s.Send(protocol.TypeMonsterBookState, 0, resp)
}

func (w *World) onDisconnectMonsterBook(s *Session) {
	if w == nil || s == nil {
		return
	}
	charID := s.CharID()
	if charID <= 0 {
		return
	}
	mb := w.monsterBook()
	mb.mu.Lock()
	if rt, ok := mb.byChar[charID]; ok {
		rt.transformedMobID = 0
		rt.transformUntil = time.Time{}
	}
	mb.mu.Unlock()
}

func (w *World) activeTransformedMobID(charID int, s *Session) int {
	if w == nil || charID <= 0 {
		return 0
	}
	mb := w.monsterBook()
	mb.mu.Lock()
	rt, ok := mb.byChar[charID]
	if !ok || rt.transformedMobID <= 0 {
		mb.mu.Unlock()
		return 0
	}
	if !rt.transformUntil.IsZero() && mb.now().After(rt.transformUntil) {
		rt.transformedMobID = 0
		rt.transformUntil = time.Time{}
		mb.mu.Unlock()
		if s != nil {
			if room := w.sessionRoom(s); room != nil {
				room.SetPlayerTransformedMob(s, 0)
			}
		}
		return 0
	}
	mobID := rt.transformedMobID
	mb.mu.Unlock()
	return mobID
}

func (w *World) buildMonsterBookStateResp(charID int, event string, s *Session) (protocol.MonsterBookStateResp, error) {
	if w.store == nil {
		return protocol.MonsterBookStateResp{}, errors.New("store indisponível")
	}
	entries, err := w.store.MonsterBookList(charID)
	if err != nil {
		return protocol.MonsterBookStateResp{}, fmt.Errorf("consultar Livro de Monstros: %w", err)
	}
	return w.buildMonsterBookStateRespWithEntries(charID, event, entries, w.activeTransformedMobID(charID, s))
}

func (w *World) buildMonsterBookStateRespWithEntries(charID int, event string, entries []store.MonsterBookEntry, transformedMobID int) (protocol.MonsterBookStateResp, error) {
	var cards []store.StoredMonsterBookCard
	if w.store != nil && charID > 0 {
		if list, err := w.store.MonsterBookListCards(charID); err == nil {
			cards = list
		}
	}

	cardsByMob := make(map[int][]int)
	cardCountsByMob := make(map[int]map[string]int)
	var registeredCards []int
	if len(cards) > 0 {
		registeredCards = make([]int, 0, len(cards))
		for _, c := range cards {
			if c.CardItemID <= 0 {
				continue
			}
			cardsByMob[c.MobID] = append(cardsByMob[c.MobID], c.CardItemID)
			registeredCards = append(registeredCards, c.CardItemID)
			cnt := c.Count
			if cnt <= 0 {
				cnt = 1
			}
			if w.gameData != nil {
				if _, slot, ok := w.gameData.GetMonsterBookSetByCardItem(c.CardItemID); ok && slot != "" {
					if cardCountsByMob[c.MobID] == nil {
						cardCountsByMob[c.MobID] = make(map[string]int, 3)
					}
					cardCountsByMob[c.MobID][strings.ToUpper(strings.TrimSpace(slot))] = cnt
				}
			}
		}
		sort.Ints(registeredCards)
		for mobID := range cardsByMob {
			sort.Ints(cardsByMob[mobID])
		}
	}

	bonus := w.computeMonsterBookPassiveBonus(charID, entries, cards)
	return protocol.MonsterBookStateResp{
		OK:               true,
		Event:            event,
		UnlockedMobs:     w.toProtocolMonsterBookEntries(entries, cardsByMob, cardCountsByMob),
		TransformedMobID: transformedMobID,
		RegisteredCards:  registeredCards,
		PassiveBonus:     bonus.toProtocolState(),
	}, nil
}

var monsterBookSetNamePTBR = map[string]string{
	"puma":      "Puma",
	"pony":      "Pônei",
	"bees":      "Abelha",
	"bee":       "Abelha",
	"hafen":     "Hafen",
	"chups":     "Chups",
	"mad woman": "Mulher Louca",
	"chubby":    "Gorducho",
}

func monsterBookCardLabelPTBR(set *data.MonsterBookCardSet, slot string) (string, string) {
	mobName := ""
	if set != nil {
		key := strings.ToLower(strings.TrimSpace(set.SetName))
		if ptbr, ok := monsterBookSetNamePTBR[key]; ok {
			mobName = ptbr
		} else {
			mobName = strings.TrimSpace(set.SetName)
		}
	}
	if mobName == "" {
		mobName = "Monstro"
	}
	normSlot := strings.ToUpper(strings.TrimSpace(slot))
	if normSlot == "" {
		label := fmt.Sprintf("Carta %s", mobName)
		return label, fmt.Sprintf("%s adicionada.", label)
	}
	label := fmt.Sprintf("Carta %s %s", mobName, normSlot)
	return label, fmt.Sprintf("%s adicionada.", label)
}

func (w *World) resolveRequiredCardsForMob(mobID int) []int {
	if w == nil || w.gameData == nil || mobID <= 0 {
		return nil
	}
	if info, ok := w.gameData.GetMonsterBookMob(mobID); ok && info != nil && info.CardSet != nil && len(info.CardSet.CardItems) > 0 {
		req := make([]int, 0, len(info.CardSet.CardItems))
		for _, ci := range info.CardSet.CardItems {
			if ci.ItemID > 0 {
				req = append(req, ci.ItemID)
			}
		}
		if len(req) > 0 {
			return req
		}
	}
	rules := w.gameData.GetMonsterBookRules()
	for i := range rules.CardCatalog.Normal3CardSets {
		set := &rules.CardCatalog.Normal3CardSets[i]
		if resolveCardSetMobID(w.gameData, set) == mobID && len(set.CardItems) > 0 {
			req := make([]int, 0, len(set.CardItems))
			for _, ci := range set.CardItems {
				if ci.ItemID > 0 {
					req = append(req, ci.ItemID)
				}
			}
			return req
		}
	}
	return nil
}

func (w *World) toProtocolMonsterBookEntries(entries []store.MonsterBookEntry, cardsByMob map[int][]int, cardCountsByMob map[int]map[string]int) []protocol.MonsterBookEntry {
	out := make([]protocol.MonsterBookEntry, 0, len(entries))
	for _, e := range entries {
		name := ""
		if w.gameData != nil {
			if info, ok := w.gameData.GetMonsterBookMob(e.MobID); ok && info != nil {
				name = info.Name
			}
		}
		var unlockedUnix int64
		if !e.UnlockedAt.IsZero() {
			unlockedUnix = e.UnlockedAt.Unix()
		}
		var collected []int
		if cardsByMob != nil {
			if list := cardsByMob[e.MobID]; len(list) > 0 {
				collected = append([]int(nil), list...)
			}
		}
		var counts map[string]int
		if cardCountsByMob != nil && len(cardCountsByMob[e.MobID]) > 0 {
			counts = make(map[string]int, len(cardCountsByMob[e.MobID]))
			for k, v := range cardCountsByMob[e.MobID] {
				counts[k] = v
			}
		}
		out = append(out, protocol.MonsterBookEntry{
			MobID:          e.MobID,
			Name:           name,
			Kills:          e.Kills,
			UnlockedAt:     unlockedUnix,
			CardsCollected: collected,
			CardsRequired:  w.resolveRequiredCardsForMob(e.MobID),
			CardCounts:     counts,
		})
	}
	return out
}

func (w *World) sendMonsterBookError(s *Session, seq int, errMsg string) {
	if s == nil {
		return
	}
	s.Send(protocol.TypeMonsterBookState, seq, protocol.MonsterBookStateResp{
		OK:           false,
		UnlockedMobs: []protocol.MonsterBookEntry{},
		Error:        errMsg,
	})
}

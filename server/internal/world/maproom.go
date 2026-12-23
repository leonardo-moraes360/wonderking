package world

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

const (
	// DropTTRO is the owner-exclusive loot protection window (30s, docs/22 §2.1).
	DropTTRO = 30 * time.Second
	// DropTTL is the total lifetime of a ground drop before cleanup (90s).
	DropTTL = 90 * time.Second
	// DropPickupMaxDist is the maximum Euclidean distance (px) allowed to pick up a ground drop.
	DropPickupMaxDist = 160.0

	defaultTickInterval = 100 * time.Millisecond
	bonusStatsPerLevel  = 5
	skillPointsPerLevel = 2

	// Lightweight deterministic mob AI tuning (Item 3: field mobs only; Scarecrow 20 & static props excluded).
	mobAggroRangeX           = 260.0
	mobAggroRangeY           = 120.0
	mobLeashRangeX           = 420.0
	mobAttackRangeX          = 80.0
	mobAttackRangeY          = 64.0
	mobAttackCooldown         = 1500 * time.Millisecond
	mobMoveBroadcastInterval  = 250 * time.Millisecond
	mobPatrolBroadcastInterval = 2000 * time.Millisecond
)

var (
	ErrExcludedP2WItem  = errors.New("item bloqueado pela política anti-P2W")
	ErrDropNotFound     = errors.New("item no chão não encontrado")
	ErrDropOwnedByOther = errors.New("item reservado a outro jogador (TTRO ativo)")
	ErrDropTooFar       = errors.New("jogador muito distante para coletar o item")
	ErrPlayerNotInRoom  = errors.New("jogador não está no mapa")
	ErrPlayerNotDead    = errors.New("jogador não está morto")
	ErrInvalidDrop      = errors.New("drop inválido")
)

// ActiveBuff represents a timed buff or debuff active on a PlayerEntity.
type ActiveBuff struct {
	SkillID   int
	Level     int
	Name      string
	IsDebuff  bool
	Bonus     data.BuffBonus
	AppliedAt time.Time
	ExpiresAt time.Time // zero means persistent until explicitly removed / interrupted
}

// PlayerSnapshotInfo is a race-free read-only copy of an in-map player's authoritative state.
type PlayerSnapshotInfo struct {
	InGameID         int
	IsGM             bool
	Dead             bool
	State            string
	Char             *store.Character
	Derived          data.DerivedStats
	Buffs            []ActiveBuff
	GuildID          int
	GuildName        string
	PartyID          int
	ActivePet        *store.StoredPet
	TransformedMobID int
	MixerLevel       int
}

// PlayerEntity holds authoritative in-map player state owned exclusively by its MapRoom goroutine.
type PlayerEntity struct {
	InGameID         int
	IsGM             bool
	Char             *store.Character
	Session          *Session
	VX               float64
	VY               float64
	Facing           int
	State            string
	IsSit            bool
	Dead             bool
	HitCount         int
	Derived          data.DerivedStats
	Buffs            []ActiveBuff
	SkillCooldowns   map[int]time.Time
	GuildID          int
	GuildName        string
	PartyID          int
	ActivePet        *store.StoredPet
	TransformedMobID int
	MixerLevel       int
	Quickslots        []protocol.QuickslotEntry
	LastHPRegenAt     time.Time
	LastMPRegenAt     time.Time
	LastBasicAttackAt time.Time
	LastBasicHitAt    time.Time
	gameData          *data.GameData
	world             *World
}

func (pe *PlayerEntity) collectBuffBonuses() []data.BuffBonus {
	if len(pe.Buffs) == 0 {
		return nil
	}
	bonuses := make([]data.BuffBonus, 0, len(pe.Buffs))
	for _, b := range pe.Buffs {
		bonuses = append(bonuses, b.Bonus)
	}
	return bonuses
}

func (pe *PlayerEntity) hasBuff(skillID int) bool {
	for _, b := range pe.Buffs {
		if b.SkillID == skillID {
			return true
		}
	}
	return false
}

func (pe *PlayerEntity) removeBuffLocked(skillID int) bool {
	for i := range pe.Buffs {
		if pe.Buffs[i].SkillID == skillID {
			pe.Buffs = append(pe.Buffs[:i], pe.Buffs[i+1:]...)
			pe.Derived = normalizeCharacterDerivedWithEquip(pe.Char, collectEquipBonuses(pe.Char, pe.gameData), pe.collectBuffBonuses(), false)
			applyMonsterBookBonusToPlayer(pe, pe.world, false)
			if skillID == data.RestBuffSkillID {
				pe.IsSit = false
			}
			return true
		}
	}
	return false
}

func (pe *PlayerEntity) interruptRestLocked() {
	if pe.hasBuff(data.RestBuffSkillID) {
		pe.removeBuffLocked(data.RestBuffSkillID)
	}
	pe.IsSit = false
}

func effectiveJobID(ch *store.Character) int {
	if ch.Job3ID > 0 {
		return ch.Job3ID
	}
	if ch.Job2ID > 0 {
		return ch.Job2ID
	}
	return ch.ClassID
}

func storedPetToProtocol(p *store.StoredPet) *protocol.PetStateInfo {
	if p == nil {
		return nil
	}
	return &protocol.PetStateInfo{
		UID:        p.UID,
		PetItemID:  p.PetItemID,
		PetID:      p.PetID,
		Name:       p.Name,
		Level:      p.Level,
		Exp:        p.Exp,
		Satiety:    p.Satiety,
		MaxSatiety: 100,
		IsActive:   p.IsActive,
	}
}

func itemInstancesToProtocol(items []store.ItemInstance) []protocol.ItemInstanceState {
	if len(items) == 0 {
		return nil
	}
	out := make([]protocol.ItemInstanceState, 0, len(items))
	for _, it := range items {
		var opts []protocol.ItemOption
		if len(it.Options) > 0 {
			opts = make([]protocol.ItemOption, 0, len(it.Options))
			for _, o := range it.Options {
				opts = append(opts, protocol.ItemOption{Type: o.Type, Value: o.Value})
			}
		}
		out = append(out, protocol.ItemInstanceState{
			UID:          it.UID,
			ItemID:       it.ItemID,
			Container:    it.Container,
			Slot:         it.Slot,
			Count:        it.Count,
			EnchantLevel: it.EnchantLevel,
			RareType:     it.RareType,
			Options:      opts,
		})
	}
	return out
}

func activeBuffsToProtocol(buffs []ActiveBuff, now time.Time) []protocol.BuffState {
	if len(buffs) == 0 {
		return nil
	}
	out := make([]protocol.BuffState, 0, len(buffs))
	for _, b := range buffs {
		lvl := b.Level
		if lvl <= 0 {
			lvl = 1
		}
		var remMs, durMs int64
		if !b.ExpiresAt.IsZero() {
			rem := b.ExpiresAt.Sub(now)
			if rem > 0 {
				remMs = rem.Milliseconds()
			}
			if !b.AppliedAt.IsZero() && b.ExpiresAt.After(b.AppliedAt) {
				durMs = b.ExpiresAt.Sub(b.AppliedAt).Milliseconds()
			}
		}
		out = append(out, protocol.BuffState{
			SkillID:     b.SkillID,
			Level:       lvl,
			RemainingMs: remMs,
			DurationMs:  durMs,
		})
	}
	return out
}

func skillEntriesToProtocol(skills map[int]int, cooldowns map[int]time.Time, now time.Time) []protocol.SkillEntry {
	if len(skills) == 0 {
		return nil
	}
	ids := make([]int, 0, len(skills))
	for sid, lvl := range skills {
		if lvl > 0 {
			ids = append(ids, sid)
		}
	}
	sort.Ints(ids)
	out := make([]protocol.SkillEntry, 0, len(ids))
	for _, sid := range ids {
		var cdMs int64
		if cooldowns != nil {
			if until, ok := cooldowns[sid]; ok && until.After(now) {
				cdMs = until.Sub(now).Milliseconds()
			}
		}
		out = append(out, protocol.SkillEntry{
			SkillID:             sid,
			Level:               skills[sid],
			CooldownRemainingMs: cdMs,
		})
	}
	return out
}

var (
	emptyIntSlice  = []int{}
	roomDoneChPool = sync.Pool{
		New: func() any { return make(chan struct{}, 1) },
	}
)

func (pe *PlayerEntity) toSelfState() protocol.PlayerState {
	return pe.toSelfStateAt(time.Now())
}

func (pe *PlayerEntity) toSelfStateAt(now time.Time) protocol.PlayerState {
	var equipped []int
	if len(pe.Char.Equipped) == 0 {
		equipped = emptyIntSlice
	} else {
		equipped = make([]int, len(pe.Char.Equipped))
		copy(equipped, pe.Char.Equipped)
	}
	inv := append([]protocol.ItemStack(nil), pe.Char.Inventory...)
	if inv == nil {
		inv = []protocol.ItemStack{}
	}
	jobTier := pe.Char.JobTier
	if jobTier <= 0 {
		jobTier = 1
	}
	var quickslots []protocol.QuickslotEntry
	if len(pe.Quickslots) > 0 {
		quickslots = make([]protocol.QuickslotEntry, len(pe.Quickslots))
		copy(quickslots, pe.Quickslots)
	}
	return protocol.PlayerState{
		InGameID:         pe.InGameID,
		CharID:           pe.Char.CharID,
		Name:             pe.Char.Name,
		ClassID:          pe.Char.ClassID,
		ClassName:        pe.Char.ClassName,
		Gender:           pe.Char.Gender,
		Level:            pe.Char.Level,
		Exp:              pe.Char.Exp,
		MaxExp:           pe.Char.MaxExp,
		HP:               pe.Char.HP,
		MaxHP:            pe.Char.MaxHP,
		MP:               pe.Char.MP,
		MaxMP:            pe.Char.MaxMP,
		Zed:              pe.Char.Zed,
		X:                pe.Char.X,
		Y:                pe.Char.Y,
		VX:               pe.VX,
		VY:               pe.VY,
		Facing:           pe.Facing,
		Stats:            pe.Char.Stats,
		Equipped:         equipped,
		Appearance:       pe.Char.Appearance,
		Inventory:        inv,
		BonusStats:       pe.Char.BonusStats,
		SkillPoints:      pe.Char.SkillPoints,
		JobTier:          jobTier,
		JobID:            effectiveJobID(pe.Char),
		Skills:           skillEntriesToProtocol(pe.Char.Skills, pe.SkillCooldowns, now),
		Buffs:            activeBuffsToProtocol(pe.Buffs, now),
		Items:            itemInstancesToProtocol(pe.Char.Items),
		ActivePet:        storedPetToProtocol(pe.ActivePet),
		TransformedMobID: pe.TransformedMobID,
		Quickslots:       quickslots,
	}
}

func (pe *PlayerEntity) toRemoteState() protocol.RemotePlayerState {
	return pe.toRemoteStateAt(time.Now())
}

func (pe *PlayerEntity) toRemoteStateAt(now time.Time) protocol.RemotePlayerState {
	var equipped []int
	if len(pe.Char.Equipped) == 0 {
		equipped = emptyIntSlice
	} else {
		equipped = make([]int, len(pe.Char.Equipped))
		copy(equipped, pe.Char.Equipped)
	}
	return protocol.RemotePlayerState{
		InGameID:         pe.InGameID,
		CharID:           pe.Char.CharID,
		Name:             pe.Char.Name,
		ClassID:          pe.Char.ClassID,
		Gender:           pe.Char.Gender,
		Level:            pe.Char.Level,
		X:                pe.Char.X,
		Y:                pe.Char.Y,
		VX:               pe.VX,
		VY:               pe.VY,
		Facing:           pe.Facing,
		Equipped:         equipped,
		GuildID:          pe.GuildID,
		PvPLevel:         0,
		GuildName:        pe.GuildName,
		Buffs:            activeBuffsToProtocol(pe.Buffs, now),
		ActivePet:        storedPetToProtocol(pe.ActivePet),
		TransformedMobID: pe.TransformedMobID,
	}
}

// MobEntity is an alias for NPCInstance for domain handlers.
type MobEntity = NPCInstance

// NPCInstance represents an NPC or mob spawned on a MapRoom.
type NPCInstance struct {
	ObjectID            int
	NpcID               int
	Name                string
	Role                string
	IsHostile           bool
	Alive               bool
	Level               int
	HideLevel           bool
	IsMissionTarget     bool
	SpawnX              float64
	SpawnY              float64
	X                   float64
	Y                   float64
	HP                  int
	MaxHP               int
	Exp                 int
	RespawnSeconds      int
	RespawnAt           time.Time
	TargetInGameID      int
	FootholdLeft        float64
	FootholdRight       float64
	Sprite              string
	Portrait            string
	AIEnabled           bool
	MinAttack           int
	MaxAttack           int
	MoveSpeed           float64
	PatrolRange         float64
	Facing              int
	PatrolDir           int
	AIState             string
	AttackCount         int
	LastAITickAt        time.Time
	LastMoveBroadcastAt time.Time
	LastAttackAt        time.Time
}

func (n *NPCInstance) toState() protocol.NpcInstanceState {
	lvl := n.Level
	if n.HideLevel {
		lvl = 0
	}
	return protocol.NpcInstanceState{
		ObjectID:        n.ObjectID,
		NpcID:           n.NpcID,
		MobID:           n.NpcID,
		Name:            n.Name,
		Role:            n.Role,
		IsHostile:       n.IsHostile,
		Alive:           n.Alive,
		Level:           lvl,
		HideLevel:       n.HideLevel,
		IsMissionTarget: n.IsMissionTarget,
		X:               n.X,
		Y:               n.Y,
		HP:              n.HP,
		MaxHP:           n.MaxHP,
		FootholdLeft:    n.FootholdLeft,
		FootholdRight:   n.FootholdRight,
		Sprite:          n.Sprite,
		Portrait:        n.Portrait,
	}
}

// GroundDrop is an alias for DropInstance.
type GroundDrop = DropInstance

// DropInstance represents an item lying on the ground in a MapRoom with TTRO (30s) and TTL (90s).
type DropInstance struct {
	ObjectID          int
	ItemID            int
	Amount            int
	X                 float64
	Y                 float64
	OwnerInGameID     int
	PartyID           int
	LootMode          int
	RoundRobinOwnerID int
	DroppedAt         time.Time
	TTROUntil         time.Time
	ExpiresAt         time.Time
}

func (d *DropInstance) toState() protocol.DropState {
	var protMs int64
	if !d.TTROUntil.IsZero() {
		protMs = d.TTROUntil.UnixMilli()
	}
	return protocol.DropState{
		ObjectID:              d.ObjectID,
		ItemID:                d.ItemID,
		Amount:                d.Amount,
		X:                     d.X,
		Y:                     d.Y,
		OwnerInGameID:         d.OwnerInGameID,
		OwnerProtectedUntilMs: protMs,
	}
}

type roomCmd struct {
	fn     func()
	tickAt time.Time
	done   chan struct{}
}

// MapRoom runs a dedicated goroutine for a single map's simulation, players, NPCs/mobs, drops, and broadcasts.
type MapRoom struct {
	world           *World
	mapData         *data.MapData
	gameData        *data.GameData
	store           *store.Store
	respawnOverride time.Duration
	tickInterval    time.Duration
	isMissionMap    bool

	IsInstance   bool
	InstanceKey  string
	OnEmpty      func(instanceKey string)
	hasHadPlayer bool
	emptyFired   bool

	players      map[int]*PlayerEntity
	npcs         map[int]*NPCInstance
	drops        map[int]*DropInstance
	nextObjectID int
	hasAIMobs    bool

	cmdCh  chan roomCmd
	stopCh chan struct{}
	doneCh chan struct{}
}

func newMapRoom(md *data.MapData, gd *data.GameData, st *store.Store, respawnOverride, tickInterval time.Duration) *MapRoom {
	if tickInterval <= 0 {
		tickInterval = defaultTickInterval
	}
	r := &MapRoom{
		mapData:         md,
		gameData:        gd,
		store:           st,
		respawnOverride: respawnOverride,
		tickInterval:    tickInterval,
		isMissionMap:    gd != nil && md != nil && gd.IsMissionMap(md.MapID),
		players:         make(map[int]*PlayerEntity),
		npcs:            make(map[int]*NPCInstance),
		drops:           make(map[int]*DropInstance),
		nextObjectID:    1,
		cmdCh:           make(chan roomCmd, 256),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
	}
	r.initSpawns()
	go r.run()
	return r
}

// initSpawns populates NPCs/mobs from MopRejenData spawns snapped cleanly to real footholds.
// Never produces wk3r's X=0 / FootHold=(0,0) bug (docs/21 §8.6).
func (r *MapRoom) initSpawns() {
	for _, sp := range r.mapData.Spawns {
		def := r.gameData.NPCs[sp.ID]
		name := sp.Name
		role := "npc"
		level := 1
		maxHP := 0
		exp := 0
		respawnSec := sp.Unk
		sprite := ""
		portrait := ""
		isHostile := sp.IsHostile
		speed := 0.0
		minAtk := 0
		maxAtk := 0
		isStationaryProp := sp.ID == 20 || sp.ID == 510
		hideLevel := false
		isMissionTarget := false

		if def != nil {
			if def.NamePTBR != "" {
				name = def.NamePTBR
			}
			role = def.Role
			if def.Level > 0 {
				level = def.Level
			}
			maxHP = def.HP
			exp = def.Exp
			if def.Speed > 0 {
				speed = def.Speed
			}
			if def.RespawnSeconds > 0 {
				respawnSec = def.RespawnSeconds
			}
			if def.Sprite != "" {
				sprite = def.Sprite
			} else {
				sprite = def.SpriteIdle
			}
			portrait = def.Portrait
			if def.Role == "mob" {
				isHostile = true
			}
		}
		if r.gameData != nil {
			if cdef, ok := r.gameData.GetCanonicalNPC(sp.ID); ok && cdef != nil {
				if def == nil {
					if name == "" && cdef.Name != "" {
						name = cdef.Name
					}
					if cdef.Level > 0 {
						level = cdef.Level
					}
					if cdef.HP > 0 {
						maxHP = cdef.HP
					}
					if cdef.Exp > 0 {
						exp = cdef.Exp
					}
					if isHostile {
						role = "mob"
						if respawnSec <= 0 {
							respawnSec = 60
						}
					}
				}
				if cdef.KindOfType == 2 || cdef.MType == 9 {
					isStationaryProp = true
				}
				if cdef.Level <= 0 && cdef.HP > 0 {
					level = 0
					hideLevel = true
				}
				if r.isMissionMap && cdef.MType == 9 && cdef.HP > 0 {
					isMissionTarget = true
					isHostile = true
					role = "mob"
				}
				if cdef.Speed > 0 && speed <= 0 {
					speed = cdef.Speed
				}
				if cdef.MinAttack > 0 {
					minAtk = cdef.MinAttack
				}
				if cdef.MaxAttack > 0 {
					maxAtk = cdef.MaxAttack
				}
			}
		}
		// 2010 live parity for Leaf Puma (npc_id=74, Lv.3, HP=85): deals 20 dmg and respawns in ~5s.
		if sp.ID == 74 {
			if respawnSec <= 0 || respawnSec > 5 {
				respawnSec = 5
			}
			minAtk = 20
			maxAtk = 20
		}
		if isHostile && role == "npc" {
			role = "mob"
		}
		if isHostile && maxHP <= 0 {
			maxHP = 40
		}

		aiEnabled := isHostile && role == "mob" && !isStationaryProp && (speed > 0 || minAtk > 0 || maxAtk > 0)
		moveSpeedPx := 0.0
		patrolRange := 0.0
		if aiEnabled {
			if minAtk <= 0 {
				minAtk = max(4, level*3)
			}
			if maxAtk < minAtk {
				maxAtk = minAtk + max(2, level)
			}
			if speed <= 0 {
				speed = 1.3
			}
			moveSpeedPx = speed * 42.0
			if moveSpeedPx < 40.0 {
				moveSpeedPx = 40.0
			} else if moveSpeedPx > 120.0 {
				moveSpeedPx = 120.0
			}
			patrolRange = 140.0
			r.hasAIMobs = true
		}

		spawnX := sp.X
		if spawnX <= 0 {
			spawnX = r.mapData.DefaultSpawn.X
		}
		refY := sp.FootholdY
		if refY <= 0 {
			refY = sp.Y
		}
		snappedY, fhLeft, fhRight := data.SnapToFoothold(r.mapData, spawnX, refY)
		if sp.FootholdY > 0 {
			snappedY = sp.FootholdY
		}

		oid := r.nextObjectID
		r.nextObjectID++
		r.npcs[oid] = &NPCInstance{
			ObjectID:       oid,
			NpcID:          sp.ID,
			Name:           name,
			Role:           role,
			IsHostile:       isHostile,
			Alive:           true,
			Level:           level,
			HideLevel:       hideLevel,
			IsMissionTarget: isMissionTarget,
			SpawnX:          spawnX,
			SpawnY:         snappedY,
			X:              spawnX,
			Y:              snappedY,
			HP:             maxHP,
			MaxHP:          maxHP,
			Exp:            exp,
			RespawnSeconds: respawnSec,
			FootholdLeft:   fhLeft,
			FootholdRight:  fhRight,
			Sprite:         sprite,
			Portrait:       portrait,
			AIEnabled:      aiEnabled,
			MinAttack:      minAtk,
			MaxAttack:      maxAtk,
			MoveSpeed:      moveSpeedPx,
			PatrolRange:    patrolRange,
			Facing:         1,
			PatrolDir:      1,
			AIState:        "idle",
		}
	}
}

func (r *MapRoom) run() {
	defer close(r.doneCh)
	ticker := time.NewTicker(r.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case cmd := <-r.cmdCh:
			if cmd.fn != nil {
				r.safeExec("cmd", cmd.fn)
			} else {
				r.safeTick(cmd.tickAt)
			}
			if cmd.done != nil {
				cmd.done <- struct{}{}
			}
		case now := <-ticker.C:
			r.safeTick(now)
		case <-r.stopCh:
			return
		}
	}
}

// safeExec wraps every room command in recover() per docs/21 §8.6.
func (r *MapRoom) safeExec(kind string, fn func()) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[map %d] recovered panic in %s: %v", r.mapData.MapID, kind, rec)
		}
	}()
	fn()
}

// safeTick executes a room tick with panic recovery and zero closure allocation.
func (r *MapRoom) safeTick(now time.Time) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[map %d] recovered panic in tick: %v", r.mapData.MapID, rec)
		}
	}()
	r.tick(now)
}

func (r *MapRoom) Do(fn func()) {
	done := roomDoneChPool.Get().(chan struct{})
	select {
	case r.cmdCh <- roomCmd{fn: fn, done: done}:
	case <-r.stopCh:
		roomDoneChPool.Put(done)
		return
	}
	select {
	case <-done:
		roomDoneChPool.Put(done)
	case <-r.doneCh:
	}
}

func (r *MapRoom) Stop() {
	select {
	case <-r.stopCh:
	default:
		close(r.stopCh)
	}
	<-r.doneCh
}

// runLocked executes fn synchronously inside the MapRoom's serialized goroutine with panic recovery.
func (r *MapRoom) runLocked(fn func(r *MapRoom)) {
	r.Do(func() {
		fn(r)
	})
}

// getPlayerBySession looks up the session's PlayerEntity; must be called inside runLocked / r.Do.
func (r *MapRoom) getPlayerBySession(s *Session) (*PlayerEntity, bool) {
	if s == nil {
		return nil, false
	}
	inGameID, _ := s.InGameState()
	if inGameID <= 0 {
		return nil, false
	}
	pe, ok := r.players[inGameID]
	return pe, ok
}

// syncPlayerDerivedLocked recomputes canonical DerivedStats (equipped gear minus cosmetics + active buffs + MonsterBook passive bonus).
func (r *MapRoom) syncPlayerDerivedLocked(pe *PlayerEntity) {
	if pe == nil || pe.Char == nil {
		return
	}
	equipBonuses := collectEquipBonuses(pe.Char, r.gameData)
	pe.Derived = normalizeCharacterDerivedWithEquip(pe.Char, equipBonuses, pe.collectBuffBonuses(), false)
	applyMonsterBookBonusToPlayer(pe, r.world, false)
}

// applyMonsterBookBonusToPlayer folds persisted MonsterBook passive bonuses into pe.Derived and syncs MaxHP/MaxMP.
// No-op with zero allocations when w == nil or no MonsterBook entries are unlocked.
func applyMonsterBookBonusToPlayer(pe *PlayerEntity, w *World, restoreFull bool) {
	if pe == nil || pe.Char == nil || w == nil || w.store == nil || pe.Char.CharID <= 0 {
		return
	}
	bonus := w.MonsterBookPassiveBonus(pe.Char.CharID)
	if bonus.isZero() {
		return
	}
	pe.Derived.MaxHP += bonus.MaxHP
	pe.Derived.MaxMP += bonus.MaxMP
	pe.Derived.Melee += bonus.Melee
	pe.Derived.MinMelee += bonus.Melee
	pe.Derived.MaxMelee += bonus.Melee
	pe.Derived.Ranged += bonus.Melee
	pe.Derived.MinRanged += bonus.Melee
	pe.Derived.MaxRanged += bonus.Melee
	pe.Derived.MagicPower += bonus.MagicPower
	pe.Derived.PhysDef += bonus.PhysDef
	pe.Derived.ElemDef += bonus.ElemDef
	pe.Derived.Hit += bonus.Hit
	pe.Derived.Crit += bonus.Crit

	pe.Char.MaxHP = pe.Derived.MaxHP
	pe.Char.MaxMP = pe.Derived.MaxMP
	if restoreFull {
		pe.Char.HP = pe.Char.MaxHP
		pe.Char.MP = pe.Char.MaxMP
	} else {
		if pe.Char.HP > pe.Char.MaxHP {
			pe.Char.HP = pe.Char.MaxHP
		}
		if pe.Char.MP > pe.Char.MaxMP {
			pe.Char.MP = pe.Char.MaxMP
		}
	}
}

// buildStatsUpdate constructs a full PlayerStatsUpdateResp for pe (call inside runLocked / r.Do).
func (r *MapRoom) buildStatsUpdate(pe *PlayerEntity) protocol.PlayerStatsUpdateResp {
	now := time.Now()
	jobTier := pe.Char.JobTier
	if jobTier <= 0 {
		jobTier = 1
	}
	d := pe.Derived
	return protocol.PlayerStatsUpdateResp{
		OK:          true,
		InGameID:    pe.InGameID,
		Level:       pe.Char.Level,
		JobTier:     jobTier,
		JobID:       effectiveJobID(pe.Char),
		HP:          pe.Char.HP,
		MaxHP:       pe.Char.MaxHP,
		MP:          pe.Char.MP,
		MaxMP:       pe.Char.MaxMP,
		Stats:       pe.Char.Stats,
		BonusStats:  pe.Char.BonusStats,
		SkillPoints: pe.Char.SkillPoints,
		Derived: protocol.DerivedStatsState{
			EffectiveStats: d.EffectiveStats,
			Melee:          d.Melee,
			MinMelee:       d.MinMelee,
			MaxMelee:       d.MaxMelee,
			Ranged:         d.Ranged,
			MinRanged:      d.MinRanged,
			MaxRanged:      d.MaxRanged,
			Hit:            d.Hit,
			MagicPower:     d.MagicPower,
			Evasion:        d.Evasion,
			Crit:           d.Crit,
			PhysDef:        d.PhysDef,
			ElemDmg:        d.ElemDmg,
			ElemDef:        d.ElemDef,
			Speed:          d.Speed,
			Jump:           d.Jump,
			HPRegen:        d.HPRegen,
			MPRegen:        d.MPRegen,
		},
		Skills:    skillEntriesToProtocol(pe.Char.Skills, pe.SkillCooldowns, now),
		Buffs:     activeBuffsToProtocol(pe.Buffs, now),
		IsResting: pe.hasBuff(data.RestBuffSkillID),
	}
}

// buildInventoryUpdate constructs a full InventoryUpdateResp from ch's normalized items and legacy Equipped summary.
func (r *MapRoom) buildInventoryUpdate(ch *store.Character) protocol.InventoryUpdateResp {
	if ch == nil {
		return protocol.InventoryUpdateResp{OK: false, Equipped: []int{}, Items: []protocol.ItemInstanceState{}}
	}
	equipped := append([]int(nil), ch.Equipped...)
	if equipped == nil {
		equipped = []int{}
	}
	items := itemInstancesToProtocol(ch.Items)
	if items == nil {
		items = []protocol.ItemInstanceState{}
	}
	return protocol.InventoryUpdateResp{
		OK:       true,
		Zed:      int64(ch.Zed),
		Equipped: equipped,
		Items:    items,
	}
}

// updatePlayerSocialMeta updates social metadata on a player's in-room entity so player.appear/snapshots stay synced.
// Pass partyID < 0 or guildID < 0 to leave that field unchanged; pass guildName == "" with guildID < 0 to keep GuildName.
func (r *MapRoom) updatePlayerSocialMeta(s *Session, partyID, guildID int, guildName string, pet *store.StoredPet) {
	if s == nil {
		return
	}
	r.Do(func() {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			return
		}
		if partyID >= 0 {
			pe.PartyID = partyID
		}
		if guildID >= 0 {
			pe.GuildID = guildID
			pe.GuildName = guildName
		}
		if pet != nil {
			cp := *pet
			pe.ActivePet = &cp
		}
	})
}

func (r *MapRoom) setPlayerParty(s *Session, partyID int) {
	if s == nil {
		return
	}
	r.Do(func() {
		if pe, ok := r.getPlayerBySession(s); ok {
			pe.PartyID = partyID
		}
	})
}

func (r *MapRoom) setPlayerGuild(s *Session, guildID int, guildName string) {
	if s == nil {
		return
	}
	r.Do(func() {
		if pe, ok := r.getPlayerBySession(s); ok {
			pe.GuildID = guildID
			pe.GuildName = guildName
		}
	})
}

func (r *MapRoom) setPlayerActivePet(s *Session, pet *store.StoredPet) {
	if s == nil {
		return
	}
	r.Do(func() {
		if pe, ok := r.getPlayerBySession(s); ok {
			if pet == nil {
				pe.ActivePet = nil
			} else {
				cp := *pet
				pe.ActivePet = &cp
			}
		}
	})
}

// MapData returns the immutable MapData backing this MapRoom.
func (r *MapRoom) MapData() *data.MapData {
	if r == nil {
		return nil
	}
	return r.mapData
}

// SetPlayerTransformedMob updates a player's active MonsterBook transformation (0 = normal)
// inside the MapRoom goroutine and broadcasts the state change to other players in the room.
func (r *MapRoom) SetPlayerTransformedMob(s *Session, mobID int) bool {
	if s == nil {
		return false
	}
	if mobID < 0 {
		mobID = 0
	}
	var updated bool
	r.Do(func() {
		pe, ok := r.getPlayerBySession(s)
		if !ok {
			return
		}
		pe.TransformedMobID = mobID
		updated = true
		event := "transformed"
		if mobID == 0 {
			event = "reverted"
		}
		r.broadcastExcept(pe.InGameID, protocol.TypeMonsterBookState, protocol.MonsterBookStateResp{
			OK:               true,
			Event:            event,
			UnlockedMobs:     []protocol.MonsterBookEntry{},
			TransformedMobID: mobID,
		})
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerAppear, pe.toRemoteState())
	})
	return updated
}

// TickAt runs one deterministic simulation tick at timestamp `now` inside the room goroutine.
func (r *MapRoom) TickAt(now time.Time) {
	done := roomDoneChPool.Get().(chan struct{})
	select {
	case r.cmdCh <- roomCmd{tickAt: now, done: done}:
	case <-r.stopCh:
		roomDoneChPool.Put(done)
		return
	}
	select {
	case <-done:
		roomDoneChPool.Put(done)
	case <-r.doneCh:
	}
}

func (r *MapRoom) respawnMobSafe(inst *NPCInstance) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[map %d] recovered mob %d tick panic: %v", r.mapData.MapID, inst.ObjectID, rec)
		}
	}()
	spawnX := inst.SpawnX
	spawnY := inst.SpawnY
	if spawnX <= 0 {
		spawnX = r.mapData.DefaultSpawn.X
		spawnY, _, _ = data.SnapToFoothold(r.mapData, spawnX, r.mapData.DefaultSpawn.Y)
	}
	inst.Alive = true
	inst.HP = inst.MaxHP
	inst.X = spawnX
	inst.Y = spawnY
	inst.TargetInGameID = 0
	inst.RespawnAt = time.Time{}
	inst.AIState = "idle"
	inst.LastAttackAt = time.Time{}
	inst.LastMoveBroadcastAt = time.Time{}
	inst.LastAITickAt = time.Time{}
	r.broadcastAll(protocol.TypeMobRespawn, protocol.MobRespawn{
		ObjectID: inst.ObjectID,
		MobID:    inst.NpcID,
		Name:     inst.Name,
		Role:     inst.Role,
		X:        inst.X,
		Y:        inst.Y,
		HP:       inst.HP,
		MaxHP:    inst.MaxHP,
	})
}

func (r *MapRoom) tick(now time.Time) {
	// 1. Respawn dead hostile mobs on their real foothold coordinates, clearing Target (never X=0).
	if !r.isMissionMap {
		for _, inst := range r.npcs {
			if !inst.IsHostile || inst.Alive || inst.RespawnAt.IsZero() || now.Before(inst.RespawnAt) {
				continue
			}
			r.respawnMobSafe(inst)
		}
	}

	// 1b. Lightweight deterministic AI for active hostile field mobs (0 allocs when no AI mobs or no players).
	if r.hasAIMobs && len(r.players) > 0 {
		r.tickHostileMobsLocked(now)
	}

	// 2. Expire player buffs/debuffs and process canonical HP/MP regen (zero per-player goroutines).
	for _, pe := range r.players {
		r.tickPlayerLocked(pe, now)
	}

	// 3. Expire ground drops after TTL (90s).
	for oid, d := range r.drops {
		if !now.Before(d.ExpiresAt) {
			delete(r.drops, oid)
			r.broadcastAll(protocol.TypeDropDisappear, protocol.DropDisappear{
				ObjectID: oid,
				Reason:   "expired",
			})
		}
	}

	// 4. Auto-destroy empty instanced rooms (async to avoid self-deadlocking Stop() inside run()).
	if r.IsInstance && r.hasHadPlayer && len(r.players) == 0 && !r.emptyFired && r.OnEmpty != nil {
		r.emptyFired = true
		cb := r.OnEmpty
		key := r.InstanceKey
		go cb(key)
	}
}

func (r *MapRoom) tickPlayerLocked(pe *PlayerEntity, now time.Time) {
	// Auto-expire any active timed quests whose deadline has passed (e.g. timed delivery quests like Q77).
	r.expireTimedQuestsLocked(pe, now)

	// Expire buffs/debuffs whose TTL has elapsed, and detect active Rest buff in a single pass.
	resting := false
	if len(pe.Buffs) > 0 {
		kept := pe.Buffs[:0]
		expiredAny := false
		for _, b := range pe.Buffs {
			if !b.ExpiresAt.IsZero() && !now.Before(b.ExpiresAt) {
				expiredAny = true
				if b.SkillID == data.RestBuffSkillID {
					pe.IsSit = false
				}
				continue
			}
			if b.SkillID == data.RestBuffSkillID {
				resting = true
			}
			kept = append(kept, b)
		}
		pe.Buffs = kept
		if expiredAny {
			r.syncPlayerDerivedLocked(pe)
		}
	}

	// Dead players do not regenerate HP/MP.
	if pe.Dead || pe.Char.HP <= 0 {
		return
	}

	if pe.LastHPRegenAt.IsZero() {
		pe.LastHPRegenAt = now
	}
	if pe.LastMPRegenAt.IsZero() {
		pe.LastMPRegenAt = now
	}

	hpInterval := data.StandingHPRegenInterval
	mpInterval := data.StandingMPRegenInterval
	if resting {
		hpInterval = data.RestingHPRegenInterval
		mpInterval = data.RestingMPRegenInterval
	}

	hpDue := now.Sub(pe.LastHPRegenAt) >= hpInterval
	mpDue := now.Sub(pe.LastMPRegenAt) >= mpInterval
	if !hpDue && !mpDue {
		return
	}

	hpAmt, mpAmt, _, _ := data.CalcRegen(
		pe.Char.Level,
		pe.Derived.EffectiveStats.Vit,
		pe.Derived.EffectiveStats.Wis,
		resting,
	)
	if pe.Derived.HPRegen > hpAmt {
		hpAmt = pe.Derived.HPRegen
	}
	if pe.Derived.MPRegen > mpAmt {
		mpAmt = pe.Derived.MPRegen
	}

	prevHP := pe.Char.HP
	prevMP := pe.Char.MP
	if hpDue {
		pe.LastHPRegenAt = now
		if pe.Char.HP < pe.Char.MaxHP {
			pe.Char.HP += hpAmt
			if pe.Char.HP > pe.Char.MaxHP {
				pe.Char.HP = pe.Char.MaxHP
			}
		}
	}
	if mpDue {
		pe.LastMPRegenAt = now
		if pe.Char.MP < pe.Char.MaxMP {
			pe.Char.MP += mpAmt
			if pe.Char.MP > pe.Char.MaxMP {
				pe.Char.MP = pe.Char.MaxMP
			}
		}
	}
	if pe.Char.HP != prevHP || pe.Char.MP != prevMP {
		if pe.Session != nil {
			pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
			if pe.PartyID > 0 && r.world != nil {
				sess := pe.Session
				go r.world.syncPartyMemberVitals(sess)
			}
		}
	}
}

func (r *MapRoom) clearMobTargetsLocked(inGameID int) {
	for _, inst := range r.npcs {
		if inst.TargetInGameID == inGameID {
			inst.TargetInGameID = 0
		}
	}
}

// tickHostileMobsLocked runs lightweight deterministic patrol, aggro/chase, and melee attacks
// for real combat field mobs (AIEnabled == true; Scarecrow 20 and static props are never simulated).
// Anchored strictly to real footholds via data.SnapToFoothold (never X=0).
func (r *MapRoom) tickHostileMobsLocked(now time.Time) {
	for _, inst := range r.npcs {
		if !inst.AIEnabled || !inst.IsHostile || !inst.Alive {
			continue
		}
		dt := r.tickInterval.Seconds()
		if !inst.LastAITickAt.IsZero() {
			elapsed := now.Sub(inst.LastAITickAt).Seconds()
			if elapsed > 0 {
				dt = elapsed
			}
		}
		if dt < 0.01 {
			dt = 0.01
		} else if dt > 0.5 {
			dt = 0.5
		}
		inst.LastAITickAt = now

		// Resolve or validate current target.
		var target *PlayerEntity
		if inst.TargetInGameID > 0 {
			if cand, ok := r.players[inst.TargetInGameID]; ok && cand != nil && !cand.Dead && cand.Char != nil && cand.Char.HP > 0 {
				if math.Abs(cand.Char.X-inst.SpawnX) <= mobLeashRangeX && math.Abs(cand.Char.Y-inst.Y) <= mobAggroRangeY*1.5 {
					target = cand
				}
			}
			if target == nil {
				inst.TargetInGameID = 0
			}
		}

		// Acquire nearest alive player within aggro range (deterministic tie-break by lower InGameID).
		if target == nil {
			bestDist := math.MaxFloat64
			for _, cand := range r.players {
				if cand == nil || cand.Dead || cand.Char == nil || cand.Char.HP <= 0 {
					continue
				}
				dx := math.Abs(cand.Char.X - inst.X)
				dy := math.Abs(cand.Char.Y - inst.Y)
				if dx > mobAggroRangeX || dy > mobAggroRangeY {
					continue
				}
				if math.Abs(cand.Char.X-inst.SpawnX) > mobLeashRangeX {
					continue
				}
				dist := dx + dy
				if dist < bestDist || (dist == bestDist && target != nil && cand.InGameID < target.InGameID) {
					bestDist = dist
					target = cand
				}
			}
			if target != nil {
				inst.TargetInGameID = target.InGameID
			}
		}

		// Compute safe foothold bounds (never <= 0).
		minX := inst.FootholdLeft + 12.0
		maxX := inst.FootholdRight - 12.0
		if maxX <= minX {
			pr := inst.PatrolRange
			if pr <= 0 {
				pr = 120.0
			}
			minX = inst.SpawnX - pr
			maxX = inst.SpawnX + pr
			if minX < 32.0 {
				minX = 32.0
			}
			if r.mapData != nil && r.mapData.Width > 64 && maxX > float64(r.mapData.Width)-32.0 {
				maxX = float64(r.mapData.Width) - 32.0
			}
		}
		if minX < 16.0 {
			minX = 16.0
		}
		if maxX < minX {
			maxX = minX
		}

		prevX := inst.X
		prevState := inst.AIState
		prevFacing := inst.Facing
		newState := "idle"
		velX := 0.0

		if target != nil {
			dx := target.Char.X - inst.X
			dy := math.Abs(target.Char.Y - inst.Y)
			if dx < -2.0 {
				inst.Facing = -1
			} else if dx > 2.0 {
				inst.Facing = 1
			}
			if math.Abs(dx) <= mobAttackRangeX && dy <= mobAttackRangeY {
				newState = "attack"
				velX = 0
				if inst.LastAttackAt.IsZero() || now.Sub(inst.LastAttackAt) >= mobAttackCooldown {
					r.mobAttackPlayerLocked(inst, target, now)
				}
			} else {
				newState = "chase"
				chaseSpeed := inst.MoveSpeed * 1.15
				if chaseSpeed <= 0 {
					chaseSpeed = 60.0
				}
				step := chaseSpeed * dt
				if math.Abs(dx) < step {
					step = math.Abs(dx)
				}
				dir := 1.0
				if dx < 0 {
					dir = -1.0
				}
				nextX := inst.X + dir*step
				if nextX < minX {
					nextX = minX
				} else if nextX > maxX {
					nextX = maxX
				}
				inst.X = nextX
				snappedY, fhL, fhR := data.SnapToFoothold(r.mapData, inst.X, inst.Y)
				if snappedY > 0 {
					inst.Y = snappedY
				}
				if fhR > fhL {
					inst.FootholdLeft = fhL
					inst.FootholdRight = fhR
				}
				if inst.X != prevX {
					velX = dir * chaseSpeed
				}
			}
		} else {
			// Patrol around SpawnX within foothold bounds.
			patrolMin := inst.SpawnX - inst.PatrolRange
			patrolMax := inst.SpawnX + inst.PatrolRange
			if patrolMin < minX {
				patrolMin = minX
			}
			if patrolMax > maxX {
				patrolMax = maxX
			}
			if patrolMax > patrolMin+8.0 && inst.MoveSpeed > 0 {
				if inst.PatrolDir == 0 {
					inst.PatrolDir = 1
				}
				nextX := inst.X + float64(inst.PatrolDir)*inst.MoveSpeed*dt
				if nextX <= patrolMin {
					nextX = patrolMin
					inst.PatrolDir = 1
				} else if nextX >= patrolMax {
					nextX = patrolMax
					inst.PatrolDir = -1
				}
				inst.X = nextX
				snappedY, fhL, fhR := data.SnapToFoothold(r.mapData, inst.X, inst.Y)
				if snappedY > 0 {
					inst.Y = snappedY
				}
				if fhR > fhL {
					inst.FootholdLeft = fhL
					inst.FootholdRight = fhR
				}
				inst.Facing = inst.PatrolDir
				newState = "patrol"
				velX = float64(inst.PatrolDir) * inst.MoveSpeed
			}
		}

		inst.AIState = newState
		moved := math.Abs(inst.X-prevX) >= 0.5
		stateChanged := newState != prevState || inst.Facing != prevFacing
		broadcastCadence := mobMoveBroadcastInterval
		if newState == "patrol" {
			broadcastCadence = mobPatrolBroadcastInterval
		}
		if stateChanged || (moved && (inst.LastMoveBroadcastAt.IsZero() || now.Sub(inst.LastMoveBroadcastAt) >= broadcastCadence)) {
			inst.LastMoveBroadcastAt = now
			r.broadcastAll(protocol.TypeMobMove, protocol.MobMove{
				ObjectID: inst.ObjectID,
				X:        inst.X,
				Y:        inst.Y,
				VelX:     velX,
				Facing:   inst.Facing,
				State:    newState,
			})
		}
	}
}

func (r *MapRoom) mobAttackPlayerLocked(inst *NPCInstance, target *PlayerEntity, now time.Time) {
	if inst == nil || target == nil || target.Dead || target.Char == nil || target.Char.HP <= 0 {
		return
	}
	inst.LastAttackAt = now
	minAtk := inst.MinAttack
	maxAtk := inst.MaxAttack
	if minAtk <= 0 {
		minAtk = max(4, inst.Level*3)
	}
	if maxAtk < minAtk {
		maxAtk = minAtk
	}
	span := maxAtk - minAtk + 1
	base := minAtk
	if span > 1 {
		base = minAtk + (inst.AttackCount % span)
	}
	inst.AttackCount++

	dmg := base - target.Derived.PhysDef/2
	if dmg < 1 {
		dmg = 1
	}

	mobAtk := protocol.MobAttack{
		ObjectID:       inst.ObjectID,
		TargetInGameID: target.InGameID,
		Damage:         dmg,
	}
	r.applyPlayerDamageLocked(target, dmg, &mobAtk, now)
	if r.world != nil && target.PartyID > 0 && target.Session != nil {
		sess := target.Session
		go r.world.syncPartyMemberVitals(sess)
	}
}

func (r *MapRoom) broadcastAll(msgType string, payload any) {
	if len(r.players) == 0 {
		return
	}
	raw, err := protocol.MarshalEnvelope(msgType, 0, payload)
	if err != nil {
		log.Printf("[map %d] marshal broadcast %s error: %v", r.mapData.MapID, msgType, err)
		return
	}
	for _, p := range r.players {
		p.Session.SendRaw(raw)
	}
}

func (r *MapRoom) broadcastExcept(excludeInGameID int, msgType string, payload any) {
	n := len(r.players)
	if n == 0 {
		return
	}
	if n == 1 {
		if _, onlyExcluded := r.players[excludeInGameID]; onlyExcluded {
			return
		}
	}
	raw, err := protocol.MarshalEnvelope(msgType, 0, payload)
	if err != nil {
		log.Printf("[map %d] marshal broadcast %s error: %v", r.mapData.MapID, msgType, err)
		return
	}
	for id, p := range r.players {
		if id == excludeInGameID {
			continue
		}
		p.Session.SendRaw(raw)
	}
}

func (r *MapRoom) snapshotOthers(excludeInGameID int) []protocol.RemotePlayerState {
	now := time.Now()
	out := make([]protocol.RemotePlayerState, 0, len(r.players))
	for id, p := range r.players {
		if id == excludeInGameID {
			continue
		}
		out = append(out, p.toRemoteStateAt(now))
	}
	slices.SortFunc(out, func(a, b protocol.RemotePlayerState) int {
		return cmp.Compare(a.InGameID, b.InGameID)
	})
	return out
}

func (r *MapRoom) snapshotNPCs() []protocol.NpcInstanceState {
	out := make([]protocol.NpcInstanceState, 0, len(r.npcs))
	for _, n := range r.npcs {
		out = append(out, n.toState())
	}
	slices.SortFunc(out, func(a, b protocol.NpcInstanceState) int {
		return cmp.Compare(a.ObjectID, b.ObjectID)
	})
	return out
}

func (r *MapRoom) snapshotDrops() []protocol.DropState {
	out := make([]protocol.DropState, 0, len(r.drops))
	for _, d := range r.drops {
		out = append(out, d.toState())
	}
	slices.SortFunc(out, func(a, b protocol.DropState) int {
		return cmp.Compare(a.ObjectID, b.ObjectID)
	})
	return out
}

// DropsSnapshot returns a race-free snapshot of all ground drops currently in this MapRoom.
func (r *MapRoom) DropsSnapshot() []DropInstance {
	var out []DropInstance
	r.Do(func() {
		out = make([]DropInstance, 0, len(r.drops))
		for _, d := range r.drops {
			out = append(out, *d)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ObjectID < out[j].ObjectID })
	})
	return out
}

// NPCsSnapshot returns a race-free copy of all NPC/mob instances in this MapRoom.
func (r *MapRoom) NPCsSnapshot() []NPCInstance {
	var out []NPCInstance
	r.Do(func() {
		out = make([]NPCInstance, 0, len(r.npcs))
		for _, n := range r.npcs {
			out = append(out, *n)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ObjectID < out[j].ObjectID })
	})
	return out
}

// PlayerSnapshot returns a race-free copy of a player's current authoritative state in this MapRoom.
func (r *MapRoom) PlayerSnapshot(inGameID int) (PlayerSnapshotInfo, bool) {
	var (
		info PlayerSnapshotInfo
		ok   bool
	)
	r.Do(func() {
		pe, exists := r.players[inGameID]
		if !exists {
			return
		}
		buffsCopy := append([]ActiveBuff(nil), pe.Buffs...)
		var petCopy *store.StoredPet
		if pe.ActivePet != nil {
			cp := *pe.ActivePet
			petCopy = &cp
		}
		info = PlayerSnapshotInfo{
			InGameID:         pe.InGameID,
			IsGM:             pe.IsGM,
			Dead:             pe.Dead,
			State:            pe.State,
			Char:             pe.Char.Clone(),
			Derived:          pe.Derived,
			Buffs:            buffsCopy,
			GuildID:          pe.GuildID,
			GuildName:        pe.GuildName,
			PartyID:          pe.PartyID,
			ActivePet:        petCopy,
			TransformedMobID: pe.TransformedMobID,
			MixerLevel:       pe.MixerLevel,
		}
		ok = true
	})
	return info, ok
}

// ApplyBuff attaches or refreshes a timed buff/debuff on a player and immediately recalculates derived stats.
func (r *MapRoom) ApplyBuff(inGameID int, buff ActiveBuff) bool {
	var applied bool
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok || pe.Dead {
			return
		}
		if buff.AppliedAt.IsZero() {
			buff.AppliedAt = time.Now()
		}
		replaced := false
		for i := range pe.Buffs {
			if pe.Buffs[i].SkillID == buff.SkillID {
				pe.Buffs[i] = buff
				replaced = true
				break
			}
		}
		if !replaced {
			pe.Buffs = append(pe.Buffs, buff)
		}
		if buff.SkillID == data.RestBuffSkillID {
			pe.IsSit = true
		}
		r.syncPlayerDerivedLocked(pe)
		applied = true
	})
	return applied
}

// RemoveBuff removes a buff/debuff by SkillID and immediately recalculates derived stats.
func (r *MapRoom) RemoveBuff(inGameID, skillID int) bool {
	var removed bool
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		removed = pe.removeBuffLocked(skillID)
	})
	return removed
}

// GrantExp awards authoritative EXP to an in-map player via canonical EXPTable rules,
// persists ACID to SQLite WAL, and emits a unicast player.exp update.
func (r *MapRoom) GrantExp(inGameID, amount int) (leveledUp bool) {
	if amount <= 0 {
		return false
	}
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		leveledUp = applyExp(pe, amount)
		_ = r.store.SaveCharacter(pe.Char)
		pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
			Gained:    amount,
			Exp:       pe.Char.Exp,
			MaxExp:    pe.Char.MaxExp,
			Level:     pe.Char.Level,
			LeveledUp: leveledUp,
			Zed:       pe.Char.Zed,
		})
	})
	return leveledUp
}

// applyPlayerDamageLocked applies authoritative damage to pe on the MapRoom goroutine,
// interrupting Rest (broadcasting player.buff_update if cancelled), emitting mob.attack when
// triggered by a mob, handling death (HP->0, clearing mob targets, persisting ACID), and
// broadcasting player.death + notice.
func (r *MapRoom) applyPlayerDamageLocked(pe *PlayerEntity, damage int, mobAtk *protocol.MobAttack, now time.Time) (hpAfter int, died bool) {
	if pe == nil || pe.Char == nil || damage <= 0 {
		return 0, false
	}
	if pe.Dead || pe.Char.HP <= 0 {
		return pe.Char.HP, false
	}

	wasResting := pe.hasBuff(data.RestBuffSkillID)
	pe.interruptRestLocked()
	if wasResting {
		if pe.State == "sit" {
			pe.State = "idle"
		}
		bs := protocol.BuffState{
			SkillID: data.RestBuffSkillID,
			Level:   1,
		}
		buffs := activeBuffsToProtocol(pe.Buffs, now)
		if buffs == nil {
			buffs = []protocol.BuffState{}
		}
		r.broadcastAll(protocol.TypePlayerBuffUpdate, protocol.PlayerBuffUpdate{
			InGameID: pe.InGameID,
			Action:   "cancelled",
			Buff:     &bs,
			Buffs:    buffs,
		})
	}

	pe.Char.HP -= damage
	if pe.Char.HP <= 0 {
		pe.Char.HP = 0
		pe.Dead = true
		pe.State = "dead"
		pe.VX = 0
		pe.VY = 0
		r.clearMobTargetsLocked(pe.InGameID)
		if r.store != nil {
			_ = r.store.SaveCharacter(pe.Char)
		}
		died = true
	}

	if mobAtk != nil {
		mobAtk.TargetHP = pe.Char.HP
		mobAtk.TargetMaxHP = pe.Char.MaxHP
		mobAtk.Dead = died
		r.broadcastAll(protocol.TypeMobAttack, *mobAtk)
	}

	if died {
		respawnMapID := r.mapData.MapID
		if r.world != nil {
			respawnMapID = r.world.ResolveRespawnMapID(r.mapData.MapID)
		} else if r.mapData.RespawnMapID > 0 {
			respawnMapID = r.mapData.RespawnMapID
		}
		r.broadcastAll(protocol.TypePlayerDeath, protocol.PlayerDeath{
			InGameID:     pe.InGameID,
			RespawnMapID: respawnMapID,
		})
		msg := fmt.Sprintf("%s foi derrotado.", pe.Char.Name)
		r.broadcastAll(protocol.TypeNotice, protocol.Notice{
			Level:   "info",
			Lines:   []string{msg},
			Message: msg,
		})
	}
	return pe.Char.HP, died
}

// ApplyPlayerDamage applies authoritative damage to a player, interrupting Rest,
// handling death cleanly (clearing mob targets and persisting), and emitting a single death broadcast.
func (r *MapRoom) ApplyPlayerDamage(inGameID, damage int) (hpAfter int, died bool) {
	if damage <= 0 {
		return 0, false
	}
	var damagedSess *Session
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok || pe.Dead || pe.Char.HP <= 0 {
			if ok {
				hpAfter = pe.Char.HP
			}
			return
		}
		damagedSess = pe.Session
		hpAfter, died = r.applyPlayerDamageLocked(pe, damage, nil, time.Now())
	})
	if r.world != nil && damagedSess != nil {
		r.world.syncPartyMemberVitals(damagedSess)
	}
	return hpAfter, died
}

// SpawnDrop places a ground drop in the MapRoom with TTRO (30s) and TTL (90s),
// rejecting any item blocked by the anti-P2W exclusion list (anti_p2w_exclusions.json).
func (r *MapRoom) SpawnDrop(itemID, amount int, x, y float64, ownerInGameID int, now time.Time) (*DropInstance, error) {
	return r.SpawnDropWithParty(itemID, amount, x, y, ownerInGameID, 0, protocol.LootModeFFA, 0, now)
}

// SpawnDropWithParty places a ground drop with optional party loot ownership metadata.
func (r *MapRoom) SpawnDropWithParty(itemID, amount int, x, y float64, ownerInGameID, partyID, lootMode, rrOwnerID int, now time.Time) (*DropInstance, error) {
	if itemID <= 0 || amount <= 0 {
		return nil, ErrInvalidDrop
	}
	if r.gameData != nil && r.gameData.IsExcludedItem(itemID) {
		log.Printf("[map %d] anti-p2w: rejected drop spawn for excluded item %d", r.mapData.MapID, itemID)
		return nil, ErrExcludedP2WItem
	}
	if now.IsZero() {
		now = time.Now()
	}

	var created DropInstance
	r.Do(func() {
		created = r.spawnDropLocked(itemID, amount, x, y, ownerInGameID, partyID, lootMode, rrOwnerID, now, false)
	})
	return &created, nil
}

func (r *MapRoom) spawnDropLocked(itemID, amount int, x, y float64, ownerInGameID, partyID, lootMode, rrOwnerID int, now time.Time, broadcast bool) DropInstance {
	dropX := x
	dropY := y
	if dropX <= 0 {
		dropX = r.mapData.DefaultSpawn.X
	}
	if dropY <= 0 {
		dropY, _, _ = data.SnapToFoothold(r.mapData, dropX, r.mapData.DefaultSpawn.Y)
	}
	oid := r.nextObjectID
	r.nextObjectID++
	inst := &DropInstance{
		ObjectID:          oid,
		ItemID:            itemID,
		Amount:            amount,
		X:                 dropX,
		Y:                 dropY,
		OwnerInGameID:     ownerInGameID,
		PartyID:           partyID,
		LootMode:          lootMode,
		RoundRobinOwnerID: rrOwnerID,
		DroppedAt:         now,
		TTROUntil:         now.Add(DropTTRO),
		ExpiresAt:         now.Add(DropTTL),
	}
	r.drops[oid] = inst
	if broadcast {
		r.broadcastAll(protocol.TypeDropSpawn, protocol.DropSpawn{
			ObjectID:      inst.ObjectID,
			ItemID:        inst.ItemID,
			Amount:        inst.Amount,
			X:             inst.X,
			Y:             inst.Y,
			OwnerInGameID: inst.OwnerInGameID,
			PartyID:       int64(inst.PartyID),
			TTROSeconds:   int(DropTTRO.Seconds()),
			TTLSeconds:    int(DropTTL.Seconds()),
		})
	}
	return *inst
}

func (r *MapRoom) validateDropPickupLocked(pe *PlayerEntity, d *DropInstance, maxDist float64, now time.Time) error {
	if !now.Before(d.ExpiresAt) {
		delete(r.drops, d.ObjectID)
		return ErrDropNotFound
	}
	if r.gameData != nil && r.gameData.IsExcludedItem(d.ItemID) {
		delete(r.drops, d.ObjectID)
		log.Printf("[map %d] anti-p2w: purged excluded ground item %d on pickup attempt", r.mapData.MapID, d.ItemID)
		return ErrExcludedP2WItem
	}
	if now.Before(d.TTROUntil) {
		if d.PartyID != 0 {
			switch d.LootMode {
			case protocol.LootModeFFA:
				if pe.PartyID != d.PartyID {
					return ErrDropOwnedByOther
				}
			case protocol.LootModeRoundRobin:
				allowedOwner := d.RoundRobinOwnerID
				if allowedOwner == 0 {
					allowedOwner = d.OwnerInGameID
				}
				if allowedOwner != 0 && pe.InGameID != allowedOwner {
					return ErrDropOwnedByOther
				}
			default: // LootModeRandom, LootModeLeaderOnly
				if d.OwnerInGameID != 0 && pe.InGameID != d.OwnerInGameID {
					return ErrDropOwnedByOther
				}
			}
		} else if d.OwnerInGameID != 0 && d.OwnerInGameID != pe.InGameID {
			return ErrDropOwnedByOther
		}
	}
	if maxDist <= 0 {
		maxDist = DropPickupMaxDist
	}
	dist := math.Hypot(pe.Char.X-d.X, pe.Char.Y-d.Y)
	if dist > maxDist {
		return ErrDropTooFar
	}
	return nil
}

// PickupDropRaw validates anti-P2W, TTRO/Party loot ownership, and pickup distance,
// then atomically removes and returns the ground drop without mutating player inventory
// (for callers that handle Zed 435, stack merging, container rules, and ACID persistence).
func (r *MapRoom) PickupDropRaw(inGameID, dropObjectID int, maxDist float64, now time.Time) (*DropInstance, error) {
	if now.IsZero() {
		now = time.Now()
	}
	var (
		picked *DropInstance
		err    error
	)
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok || pe.Dead || pe.Char.HP <= 0 {
			err = ErrPlayerNotInRoom
			return
		}
		d, exists := r.drops[dropObjectID]
		if !exists {
			err = ErrDropNotFound
			return
		}
		if vErr := r.validateDropPickupLocked(pe, d, maxDist, now); vErr != nil {
			err = vErr
			return
		}
		delete(r.drops, dropObjectID)
		cp := *d
		picked = &cp
	})
	return picked, err
}

// PickupDrop atomically validates anti-P2W exclusion, TTRO/Party ownership window (30s),
// and Euclidean pickup distance, then transfers the item into the player's inventory and saves ACID.
func (r *MapRoom) PickupDrop(inGameID, dropObjectID int, now time.Time) (protocol.ItemStack, error) {
	if now.IsZero() {
		now = time.Now()
	}
	var (
		stack protocol.ItemStack
		err   error
	)
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			err = ErrPlayerNotInRoom
			return
		}
		if pe.Dead || pe.Char.HP <= 0 {
			err = ErrPlayerNotInRoom
			return
		}
		d, exists := r.drops[dropObjectID]
		if !exists {
			err = ErrDropNotFound
			return
		}
		if vErr := r.validateDropPickupLocked(pe, d, DropPickupMaxDist, now); vErr != nil {
			err = vErr
			return
		}

		delete(r.drops, dropObjectID)
		stack = protocol.ItemStack{ItemID: d.ItemID, Amount: d.Amount}
		if d.ItemID == protocol.ItemIDZed {
			if int64(pe.Char.Zed)+int64(d.Amount) <= store.MaxZed {
				pe.Char.Zed += d.Amount
			} else {
				pe.Char.Zed = int(store.MaxZed)
			}
		} else {
			addInventoryStack(pe.Char, stack)
		}
		_ = r.store.SaveCharacter(pe.Char)
	})
	return stack, err
}

// effectiveTutorialQuestProgress computes live quest progress for curated tutorial/Elgale quests
// (npcs_tutorial.json + npcs_elgale.json), dynamically counting inventory items for collect_item objectives.
func effectiveTutorialQuestProgress(qdef *data.QuestDef, sq *store.StoredQuest, ch *store.Character) int {
	if qdef == nil {
		if sq != nil {
			return sq.Progress
		}
		return 0
	}
	required := qdef.Objective.RequiredCount
	if required <= 0 {
		required = 1
	}
	if qdef.Objective.Type == "collect_item" && qdef.Objective.ItemID > 0 && ch != nil {
		have := cqCountCharItem(ch, qdef.Objective.ItemID)
		if have == 0 && len(ch.Items) == 0 {
			for _, st := range ch.Inventory {
				if st.ItemID == qdef.Objective.ItemID && st.Amount > 0 {
					have += st.Amount
				}
			}
		}
		if have > required {
			have = required
		}
		return have
	}
	if sq != nil {
		return sq.Progress
	}
	return 0
}

func (r *MapRoom) buildQuestProgressList(ch *store.Character) []protocol.QuestProgress {
	now := time.Now()
	out := make([]protocol.QuestProgress, 0, len(ch.Quests))
	for qid, sq := range ch.Quests {
		name := ""
		required := 1
		progress := sq.Progress
		var (
			objs         []protocol.QuestObjectiveProgress
			isDelivery   bool
			isMission    bool
			missionMapID int
			timeLimitSec int
			expiresAtMs  int64
			remainingSec int
		)
		if qdef, ok := r.gameData.Quests[qid]; ok {
			name = qdef.NamePTBR
			if qdef.Objective.RequiredCount > 0 {
				required = qdef.Objective.RequiredCount
			}
			if sq.Status == "active" {
				progress = effectiveTutorialQuestProgress(qdef, sq, ch)
			}
		} else if cq, ok := r.gameData.GetQuest(qid); ok && cq != nil {
			name = cq.Name
			isDelivery = cq.DeliveryQuest
			isMission = cq.PortalID > 0
			missionMapID = cq.PortalID
			timeLimitSec = cqTimeLimitSec(cq)
			var prog, reqTotal int
			objs, prog, reqTotal = cqBuildObjectivesSnapshot(r.gameData, cq, sq, ch)
			if reqTotal > 0 {
				required = reqTotal
			}
			if sq.Status == "active" {
				progress = prog
				if sq.ExpiresAtMs > 0 {
					expiresAtMs = sq.ExpiresAtMs
					remainingSec = cqRemainingSec(sq.ExpiresAtMs, now)
				}
			}
		}
		out = append(out, protocol.QuestProgress{
			QuestID:      qid,
			Name:         name,
			Status:       sq.Status,
			Progress:     progress,
			Required:     required,
			Objectives:   objs,
			IsDelivery:   isDelivery,
			IsMission:    isMission,
			MissionMapID: missionMapID,
			TimeLimitSec: timeLimitSec,
			ExpiresAtMs:  expiresAtMs,
			RemainingSec: remainingSec,
		})
	}
	slices.SortFunc(out, func(a, b protocol.QuestProgress) int {
		return cmp.Compare(a.QuestID, b.QuestID)
	})
	return out
}

// SpawnMobDrop spawns a mob loot drop in this MapRoom applying dropLootHook (Party DropsMethod),
// anti-P2W exclusion, TTRO (30s), TTL (90s), and broadcasting drop.spawn.
func (r *MapRoom) SpawnMobDrop(killerInGameID, itemID, count int, x, y float64, now time.Time) (*DropInstance, error) {
	if now.IsZero() {
		now = time.Now()
	}
	var (
		created *DropInstance
		err     error
	)
	r.Do(func() {
		var killer *PlayerEntity
		if killerInGameID > 0 {
			killer = r.players[killerInGameID]
		}
		created, err = r.spawnMobDropLocked(killer, itemID, count, x, y, now)
	})
	return created, err
}

// spawnMobDropLocked spawns a mob loot drop respecting dropLootHook (Party DropsMethod) and anti-P2W exclusions.
func (r *MapRoom) spawnMobDropLocked(killer *PlayerEntity, itemID, count int, x, y float64, now time.Time) (*DropInstance, error) {
	if itemID <= 0 || count <= 0 {
		return nil, ErrInvalidDrop
	}
	if r.gameData != nil && r.gameData.IsExcludedItem(itemID) {
		return nil, ErrExcludedP2WItem
	}
	ownerInGameID, partyID, lootMode, rrOwnerID := 0, 0, protocol.LootModeFFA, 0
	if killer != nil {
		ownerInGameID = killer.InGameID
		partyID = killer.PartyID
	}
	if r.world != nil {
		r.world.hooksMu.RLock()
		hook := r.world.dropLootHook
		r.world.hooksMu.RUnlock()
		if hook != nil {
			ownerInGameID, partyID, lootMode = hook(r, killer, itemID, count)
			if lootMode == protocol.LootModeRoundRobin {
				rrOwnerID = ownerInGameID
			}
		}
	}
	created := r.spawnDropLocked(itemID, count, x, y, ownerInGameID, partyID, lootMode, rrOwnerID, now, true)
	return &created, nil
}

// Enter adds a player to the room, broadcasts player.appear to existing players,
// and returns the snapshot lists (other players, npcs, drops, quests).
func (r *MapRoom) Enter(pe *PlayerEntity) (
	players []protocol.RemotePlayerState,
	npcs []protocol.NpcInstanceState,
	drops []protocol.DropState,
	quests []protocol.QuestProgress,
) {
	r.Do(func() {
		now := time.Now()
		pe.gameData = r.gameData
		pe.world = r.world
		if pe.SkillCooldowns == nil {
			pe.SkillCooldowns = make(map[int]time.Time)
		}
		if pe.LastHPRegenAt.IsZero() {
			pe.LastHPRegenAt = now
		}
		if pe.LastMPRegenAt.IsZero() {
			pe.LastMPRegenAt = now
		}
		r.syncPlayerDerivedLocked(pe)
		r.expireTimedQuestsLocked(pe, now)

		players = r.snapshotOthers(pe.InGameID)
		npcs = r.snapshotNPCs()
		drops = r.snapshotDrops()
		quests = r.buildQuestProgressList(pe.Char)

		r.players[pe.InGameID] = pe
		r.hasHadPlayer = true
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerAppear, pe.toRemoteState())
	})
	return players, npcs, drops, quests
}

// Leave removes a player from the room, clears any mob targets pointing to them,
// broadcasts player.leave to remaining players, and returns the detached PlayerEntity.
// If this is an instanced room and becomes empty, OnEmpty is invoked outside the room goroutine.
func (r *MapRoom) Leave(inGameID int) *PlayerEntity {
	var (
		removed      *PlayerEntity
		fireOnEmpty  func(string)
		emptyInstKey string
	)
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		delete(r.players, inGameID)
		r.clearMobTargetsLocked(inGameID)
		removed = pe
		r.broadcastAll(protocol.TypePlayerLeave, protocol.PlayerLeave{InGameID: inGameID})

		if r.IsInstance && r.hasHadPlayer && len(r.players) == 0 && !r.emptyFired && r.OnEmpty != nil {
			r.emptyFired = true
			fireOnEmpty = r.OnEmpty
			emptyInstKey = r.InstanceKey
		}
	})
	if fireOnEmpty != nil {
		fireOnEmpty(emptyInstKey)
	}
	return removed
}

func (r *MapRoom) HasPortalTo(targetMapID int) bool {
	for _, p := range r.mapData.Portals {
		if p.EndID == targetMapID {
			return true
		}
	}
	return false
}

func (r *MapRoom) HandleMove(inGameID int, req protocol.PlayerMove) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		if req.InGameID != 0 && req.InGameID != pe.InGameID {
			log.Printf("[map %d] anti-spoof: dropped player.move from inGameID=%d claiming inGameID=%d",
				r.mapData.MapID, pe.InGameID, req.InGameID)
			return
		}
		if !req.IsSit && (req.X != pe.Char.X || req.Y != pe.Char.Y || req.VX != 0 || req.VY != 0) {
			pe.interruptRestLocked()
		}
		pe.Char.X = req.X
		pe.Char.Y = req.Y
		pe.VX = req.VX
		pe.VY = req.VY
		if req.Facing != 0 {
			pe.Facing = req.Facing
		}
		if req.State != "" {
			pe.State = req.State
		}
		pe.IsSit = req.IsSit

		out := req
		out.InGameID = pe.InGameID
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerMove, out)
	})
}

func (r *MapRoom) HandleJump(inGameID int, req protocol.PlayerJump) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		if req.InGameID != 0 && req.InGameID != pe.InGameID {
			log.Printf("[map %d] anti-spoof: dropped player.jump from inGameID=%d claiming inGameID=%d",
				r.mapData.MapID, pe.InGameID, req.InGameID)
			return
		}
		pe.interruptRestLocked()
		pe.Char.X = req.X
		pe.Char.Y = req.Y
		if req.Facing != 0 {
			pe.Facing = req.Facing
		}
		out := req
		out.InGameID = pe.InGameID
		switch {
		case out.DropDown || out.JumpFlag == protocol.JumpFlagDropDown:
			out.DropDown = true
			out.DoubleJump = false
			out.JumpFlag = protocol.JumpFlagDropDown
		case out.DoubleJump || out.JumpFlag == protocol.JumpFlagDoubleJump:
			out.DoubleJump = true
			out.DropDown = false
			out.JumpFlag = protocol.JumpFlagDoubleJump
		default:
			out.DoubleJump = false
			out.DropDown = false
			out.JumpFlag = protocol.JumpFlagNormal
		}
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerJump, out)
	})
}

// HandleDash updates authoritative X/Y and emits BOTH player.dash AND player.move broadcasts (docs/21 §5.4).
func (r *MapRoom) HandleDash(inGameID int, req protocol.PlayerDash) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		if req.InGameID != 0 && req.InGameID != pe.InGameID {
			log.Printf("[map %d] anti-spoof: dropped player.dash from inGameID=%d claiming inGameID=%d",
				r.mapData.MapID, pe.InGameID, req.InGameID)
			return
		}
		pe.interruptRestLocked()
		pe.Char.X = req.X
		pe.Char.Y = req.Y
		if req.Direction != 0 {
			pe.Facing = req.Direction
		}
		dashMsg := req
		dashMsg.InGameID = pe.InGameID
		moveMsg := protocol.PlayerMove{
			InGameID: pe.InGameID,
			X:        pe.Char.X,
			Y:        pe.Char.Y,
			VX:       0,
			VY:       0,
			Facing:   pe.Facing,
			State:    "idle",
			IsSit:    false,
		}
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerDash, dashMsg)
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerMove, moveMsg)
	})
}

func (r *MapRoom) HandleAttack(inGameID int, req protocol.PlayerAttack) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		if req.InGameID != 0 && req.InGameID != pe.InGameID {
			log.Printf("[map %d] anti-spoof: dropped player.attack from inGameID=%d claiming inGameID=%d",
				r.mapData.MapID, pe.InGameID, req.InGameID)
			return
		}
		now := time.Now()
		if r.world != nil && r.world.opts.EnforceAttackCadence {
			cad := data.BasicAttackCadenceForClass(pe.Char.ClassID)
			minGap := cad.Interval - cad.JitterGrace
			if minGap < 0 {
				minGap = 0
			}
			if !pe.LastBasicAttackAt.IsZero() && now.Sub(pe.LastBasicAttackAt) < minGap {
				return
			}
		}
		pe.LastBasicAttackAt = now
		pe.interruptRestLocked()
		if req.Facing != 0 {
			pe.Facing = req.Facing
		}
		out := req
		out.InGameID = pe.InGameID
		if out.AttackType == "" {
			out.AttackType = "melee"
		}
		r.broadcastExcept(pe.InGameID, protocol.TypePlayerAttack, out)
	})
}

// HandleNpcTalk responds strictly UNICAST (never broadcasts, docs/21 §5.3).
func (r *MapRoom) HandleNpcTalk(inGameID, seq int, req protocol.NpcTalkReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		var inst *NPCInstance
		if req.ObjectID > 0 {
			if candidate, exists := r.npcs[req.ObjectID]; exists && (req.NpcID == 0 || candidate.NpcID == req.NpcID) {
				inst = candidate
			}
		}
		if inst == nil && req.NpcID > 0 {
			for _, candidate := range r.npcs {
				if candidate.NpcID == req.NpcID {
					inst = candidate
					break
				}
			}
		}
		if inst == nil || inst.IsHostile {
			return
		}

		def := r.gameData.NPCs[inst.NpcID]
		greeting := ""
		lines := []string{}
		portrait := inst.Portrait
		npcName := inst.Name
		var questIDs []int
		if def != nil {
			greeting = def.GreetingPTBR
			lines = append([]string(nil), def.DialoguesPTBR...)
			portrait = def.Portrait
			if def.NamePTBR != "" {
				npcName = def.NamePTBR
			}
			questIDs = def.QuestIDs
		}

		offers := make([]protocol.NpcQuestOffer, 0, len(questIDs)+1)
		seenQuest := make(map[int]bool, len(questIDs)+2)

		appendCuratedOffer := func(qdef *data.QuestDef) {
			if qdef == nil || seenQuest[qdef.QuestID] {
				return
			}
			seenQuest[qdef.QuestID] = true
			required := qdef.Objective.RequiredCount
			if required <= 0 {
				required = 1
			}
			status := "available"
			progress := 0
			canAccept := qdef.GiverNpcID == 0 || qdef.GiverNpcID == inst.NpcID
			canComplete := false
			dialog := append([]string(nil), qdef.DialogOfferPTBR...)

			if sq, has := pe.Char.Quests[qdef.QuestID]; has {
				status = sq.Status
				progress = effectiveTutorialQuestProgress(qdef, sq, pe.Char)
				canAccept = false
				if sq.Status == "active" {
					isTurnin := qdef.TurninNpcID == 0 || qdef.TurninNpcID == inst.NpcID
					ready := qdef.Objective.Type == "talk" || qdef.Objective.Type == "tutorial_confirm" || progress >= required
					if isTurnin && ready {
						canComplete = true
						dialog = append([]string(nil), qdef.DialogCompletePTBR...)
					} else {
						dialog = append([]string(nil), qdef.DialogProgressPTBR...)
					}
				} else if sq.Status == "completed" {
					progress = required
					dialog = append([]string(nil), qdef.DialogCompletePTBR...)
				}
			}

			var fixedRewards []protocol.QuestRewardItem
			for _, it := range qdef.Rewards.Items {
				if r.gameData != nil && r.gameData.IsExcludedItem(it.ItemID) {
					continue
				}
				if it.ItemID > 0 && it.Amount > 0 {
					itemName := it.NamePTBR
					if itemName == "" {
						itemName = cqResolveObjectiveName(r.gameData, "item", it.ItemID)
					}
					fixedRewards = append(fixedRewards, protocol.QuestRewardItem{
						ItemID: it.ItemID,
						Name:   itemName,
						Amount: it.Amount,
					})
				}
			}

			offers = append(offers, protocol.NpcQuestOffer{
				QuestID:      qdef.QuestID,
				Name:         qdef.NamePTBR,
				Status:       status,
				CanAccept:    canAccept,
				CanComplete:  canComplete,
				Summary:      qdef.SummaryPTBR,
				Dialog:       dialog,
				Progress:     progress,
				Required:     required,
				RewardZed:    qdef.Rewards.Zed,
				RewardExp:    qdef.Rewards.Exp,
				FixedRewards: fixedRewards,
			})
		}

		appendCanonicalOffer := func(cq *data.CanonicalQuestDef) {
			if cq == nil || seenQuest[cq.ID] {
				return
			}
			sq := pe.Char.Quests[cq.ID]
			// Only surface turn-in-only quests if the player already has them active.
			if cq.FromNPCID != inst.NpcID && (sq == nil || sq.Status != "active") {
				return
			}
			seenQuest[cq.ID] = true
			objs, prog, reqTotal := cqBuildObjectivesSnapshot(r.gameData, cq, sq, pe.Char)
			if reqTotal <= 0 {
				reqTotal = 1
			}
			status := "available"
			canAccept := (cq.FromNPCID == 0 || cq.FromNPCID == inst.NpcID) &&
				(cq.AvailableLevel <= 0 || pe.Char.Level >= cq.AvailableLevel)
			if canAccept && cq.QuestIDCondition > 0 {
				prereq, has := pe.Char.Quests[cq.QuestIDCondition]
				if !has || prereq.Status != "completed" {
					canAccept = false
				}
			}
			canComplete := false
			if sq != nil {
				status = sq.Status
				canAccept = false
				if sq.Status == "active" && (cq.ToNPCID == 0 || cq.ToNPCID == inst.NpcID) && prog >= reqTotal {
					canComplete = true
				}
			}
			summary := ""
			if len(cq.SummaryLines) > 0 {
				summary = strings.Join(cq.SummaryLines, " ")
			}
			rewardZed, rewardExp, fixedStacks, chooseStacks := cqResolveQuestRewards(r.gameData, cq)
			var fixedRewards []protocol.QuestRewardItem
			for _, st := range fixedStacks {
				if st.ItemID > 0 && st.Amount > 0 {
					fixedRewards = append(fixedRewards, protocol.QuestRewardItem{
						ItemID: st.ItemID,
						Name:   cqResolveObjectiveName(r.gameData, "item", st.ItemID),
						Amount: st.Amount,
					})
				}
			}
			var choiceRewards []protocol.QuestRewardItem
			for _, st := range chooseStacks {
				if st.ItemID > 0 && st.Amount > 0 {
					choiceRewards = append(choiceRewards, protocol.QuestRewardItem{
						ItemID: st.ItemID,
						Name:   cqResolveObjectiveName(r.gameData, "item", st.ItemID),
						Amount: st.Amount,
					})
				}
			}
			var (
				expiresAtMs  int64
				remainingSec int
			)
			if sq != nil && sq.Status == "active" && sq.ExpiresAtMs > 0 {
				expiresAtMs = sq.ExpiresAtMs
				remainingSec = cqRemainingSec(sq.ExpiresAtMs, time.Now())
			}
			offers = append(offers, protocol.NpcQuestOffer{
				QuestID:       cq.ID,
				Name:          cq.Name,
				Status:        status,
				CanAccept:     canAccept,
				CanComplete:   canComplete,
				Summary:       summary,
				Dialog:        append([]string(nil), cq.Dialogues...),
				Progress:      prog,
				Required:      reqTotal,
				Objectives:    objs,
				RewardZed:     rewardZed,
				RewardExp:     rewardExp,
				FixedRewards:  fixedRewards,
				ChoiceRewards: choiceRewards,
				IsDelivery:    cq.DeliveryQuest,
				IsMission:     cq.PortalID > 0,
				MissionMapID:  cq.PortalID,
				TimeLimitSec:  cqTimeLimitSec(cq),
				ExpiresAtMs:   expiresAtMs,
				RemainingSec:  remainingSec,
			})
		}

		for _, qid := range questIDs {
			if qdef, exists := r.gameData.Quests[qid]; exists {
				appendCuratedOffer(qdef)
				continue
			}
			if cq, exists := r.gameData.GetQuest(qid); exists && cq != nil {
				appendCanonicalOffer(cq)
			}
		}

		// Also include any canonical quests from quests_subsct.json bound to this NPC (e.g. Fay 555 on Map 304 for Q5 & Q7).
		if r.gameData != nil {
			for _, cq := range r.gameData.QuestsForNPC(inst.NpcID) {
				if cq == nil || seenQuest[cq.ID] {
					continue
				}
				if _, isCurated := r.gameData.Quests[cq.ID]; isCurated {
					continue
				}
				appendCanonicalOffer(cq)
			}
		}

		// Also include any active quest whose turn-in NPC is this NPC (e.g. Quest #8: Draff 13 -> Dozer 537).
		if len(pe.Char.Quests) > 0 {
			turninIDs := make([]int, 0, len(pe.Char.Quests))
			for qid, sq := range pe.Char.Quests {
				if sq == nil || sq.Status != "active" || seenQuest[qid] {
					continue
				}
				if qdef, ok := r.gameData.Quests[qid]; ok && qdef != nil && qdef.TurninNpcID == inst.NpcID {
					turninIDs = append(turninIDs, qid)
				}
			}
			sort.Ints(turninIDs)
			for _, qid := range turninIDs {
				appendCuratedOffer(r.gameData.Quests[qid])
			}
		}

		var warperRoutes []protocol.WarperRouteOption
		if r.gameData != nil {
			if warper, ok := r.gameData.GetWarper(inst.NpcID); ok && warper != nil && len(warper.Routes) > 0 {
				warperRoutes = make([]protocol.WarperRouteOption, 0, len(warper.Routes))
				for _, rt := range warper.Routes {
					if r.gameData.IsExcludedMap(rt.DestMapID) {
						continue
					}
					warperRoutes = append(warperRoutes, protocol.WarperRouteOption{
						RouteIndex:    rt.RouteIndex,
						DestMapID:     rt.DestMapID,
						DestMapName:   rt.DestMapName,
						CostZed:       int64(rt.CostZed),
						RequiredLevel: rt.MinLevel,
						MinLevel:      rt.MinLevel,
					})
				}
			}
		}

		// UNICAST ONLY to requesting player.
		pe.Session.Send(protocol.TypeNpcDialog, seq, protocol.NpcDialogResp{
			NpcID:        inst.NpcID,
			ObjectID:     inst.ObjectID,
			NpcName:      npcName,
			Portrait:     portrait,
			Greeting:     greeting,
			Lines:        lines,
			Quests:       offers,
			WarperRoutes: warperRoutes,
		})
	})
}

func (r *MapRoom) HandleQuestAccept(inGameID, seq int, req protocol.QuestAcceptReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		qdef, exists := r.gameData.Quests[req.QuestID]
		if !exists {
			return
		}
		if req.NpcID > 0 && qdef.GiverNpcID != req.NpcID {
			return
		}
		if !r.hasNPC(qdef.GiverNpcID) {
			return
		}
		required := qdef.Objective.RequiredCount
		if required <= 0 {
			required = 1
		}
		if sq, already := pe.Char.Quests[req.QuestID]; already {
			prog := effectiveTutorialQuestProgress(qdef, sq, pe.Char)
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        qdef.QuestID,
				Name:           qdef.NamePTBR,
				Status:         sq.Status,
				Progress:       prog,
				Required:       required,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
			return
		}

		initProgress := 0
		if qdef.Objective.Type == "talk" || qdef.Objective.Type == "tutorial_confirm" {
			initProgress = required
		} else if qdef.Objective.Type == "collect_item" {
			initProgress = effectiveTutorialQuestProgress(qdef, nil, pe.Char)
		}
		pe.Char.Quests[req.QuestID] = &store.StoredQuest{
			QuestID:  req.QuestID,
			Status:   "active",
			Progress: initProgress,
		}
		_ = r.store.SaveCharacter(pe.Char)

		pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
			QuestID:        qdef.QuestID,
			Name:           qdef.NamePTBR,
			Status:         "active",
			Progress:       initProgress,
			Required:       required,
			Objectives:     buildCuratedQuestObjectives(r.gameData, qdef, initProgress, required),
			RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
		})
	})
}

func (r *MapRoom) HandleQuestComplete(inGameID, seq int, req protocol.QuestCompleteReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		qdef, exists := r.gameData.Quests[req.QuestID]
		if !exists {
			return
		}
		if req.NpcID > 0 && qdef.TurninNpcID != req.NpcID {
			return
		}
		if !r.hasNPC(qdef.TurninNpcID) {
			return
		}
		sq, has := pe.Char.Quests[req.QuestID]
		if !has || sq.Status != "active" {
			return
		}
		required := qdef.Objective.RequiredCount
		if required <= 0 {
			required = 1
		}
		curProgress := effectiveTutorialQuestProgress(qdef, sq, pe.Char)
		if qdef.Objective.Type != "talk" && qdef.Objective.Type != "tutorial_confirm" && curProgress < required {
			pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
				QuestID:        qdef.QuestID,
				Name:           qdef.NamePTBR,
				Status:         sq.Status,
				Progress:       curProgress,
				Required:       required,
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
			return
		}

		sq.Status = "completed"
		sq.Progress = required

		grantedItems := make([]protocol.ItemStack, 0, len(qdef.Rewards.Items))
		for _, it := range qdef.Rewards.Items {
			if r.gameData != nil && r.gameData.IsExcludedItem(it.ItemID) {
				log.Printf("[map %d] anti-p2w: skipped excluded reward item %d in quest %d", r.mapData.MapID, it.ItemID, qdef.QuestID)
				continue
			}
			stack := protocol.ItemStack{ItemID: it.ItemID, Amount: it.Amount}
			addInventoryStack(pe.Char, stack)
			grantedItems = append(grantedItems, stack)
		}
		pe.Char.Zed += qdef.Rewards.Zed
		leveledUp := applyExp(pe, qdef.Rewards.Exp)

		_ = r.store.SaveCharacter(pe.Char)

		pe.Session.Send(protocol.TypeQuestState, seq, protocol.QuestStateResp{
			QuestID:  qdef.QuestID,
			Name:     qdef.NamePTBR,
			Status:   "completed",
			Progress: required,
			Required: required,
			RewardsGranted: protocol.RewardsGranted{
				Zed:   qdef.Rewards.Zed,
				Exp:   qdef.Rewards.Exp,
				Items: grantedItems,
			},
		})
		if qdef.Rewards.Exp > 0 || qdef.Rewards.Zed > 0 {
			pe.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
				Gained:    qdef.Rewards.Exp,
				Exp:       pe.Char.Exp,
				MaxExp:    pe.Char.MaxExp,
				Level:     pe.Char.Level,
				LeveledUp: leveledUp,
				Zed:       pe.Char.Zed,
			})
		}
		if leveledUp {
			pe.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(pe))
		}
	})
}

func (r *MapRoom) hasNPC(npcID int) bool {
	for _, n := range r.npcs {
		if n.NpcID == npcID && !n.IsHostile {
			return true
		}
	}
	return false
}

// HandleMobDamage applies authoritative player->mob damage, tracks mob Target, handles death,
// classic 1x EXP unicast by level delta, quest kill progress, and schedules foothold-snapped respawn.
func (r *MapRoom) HandleMobDamage(inGameID, seq int, req protocol.MobDamageReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok || pe.Dead || pe.Char.HP <= 0 {
			return
		}
		inst, exists := r.npcs[req.ObjectID]
		if !exists || !inst.IsHostile || !inst.Alive {
			return
		}
		now := time.Now()
		if req.SkillID == 0 && r.world != nil && r.world.opts.EnforceAttackCadence {
			cad := data.BasicAttackCadenceForClass(pe.Char.ClassID)
			minGap := cad.Interval - cad.JitterGrace
			if minGap < 0 {
				minGap = 0
			}
			if !pe.LastBasicHitAt.IsZero() && now.Sub(pe.LastBasicHitAt) < minGap {
				return
			}
			pe.LastBasicHitAt = now
		}

		pe.interruptRestLocked()
		pe.HitCount++
		dmg, isCrit := calcDamage(pe)
		inst.HP -= dmg
		if inst.HP < 0 {
			inst.HP = 0
		}
		if inst.HP > 0 {
			inst.TargetInGameID = pe.InGameID
		}

		damaged := protocol.MobDamaged{
			ObjectID:         inst.ObjectID,
			MobID:            inst.NpcID,
			AttackerInGameID: pe.InGameID,
			Damage:           dmg,
			HP:               inst.HP,
			MaxHP:            inst.MaxHP,
			IsCrit:           isCrit,
		}
		pe.Session.Send(protocol.TypeMobDamaged, seq, damaged)
		r.broadcastExcept(pe.InGameID, protocol.TypeMobDamaged, damaged)

		if inst.HP == 0 {
			r.killMobLocked(inst, pe)
		}
	})
}

func (r *MapRoom) killMobLocked(inst *NPCInstance, killer *PlayerEntity) {
	inst.Alive = false
	inst.HP = 0
	inst.TargetInGameID = 0

	if r.gameData == nil || !r.gameData.IsMissionMap(r.mapData.MapID) {
		respawnDur := time.Duration(inst.RespawnSeconds) * time.Second
		if respawnDur <= 0 {
			respawnDur = 10 * time.Second
		}
		if r.respawnOverride > 0 {
			respawnDur = r.respawnOverride
		}
		inst.RespawnAt = time.Now().Add(respawnDur)
	} else {
		inst.RespawnAt = time.Time{}
	}

	killerID := 0
	if killer != nil {
		killerID = killer.InGameID
	}
	r.broadcastAll(protocol.TypeMobDie, protocol.MobDie{
		ObjectID:       inst.ObjectID,
		MobID:          inst.NpcID,
		KillerInGameID: killerID,
	})

	if killer == nil {
		return
	}

	now := time.Now()
	handledPartyExp := false
	var (
		partyExpFn  func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance, now time.Time) bool
		questKillFn func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)
		mobKillFns  []func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)
	)
	if r.world != nil {
		r.world.hooksMu.RLock()
		partyExpFn = r.world.partyExpHook
		questKillFn = r.world.questKillHook
		if len(r.world.mobKillHooks) > 0 {
			mobKillFns = append([]func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance){}, r.world.mobKillHooks...)
		}
		r.world.hooksMu.RUnlock()
	}

	if partyExpFn != nil {
		handledPartyExp = partyExpFn(r, killer, inst, now)
	}

	var (
		gained    int
		leveledUp bool
	)
	if !handledPartyExp {
		// Canonical 1x solo EXP scaled by (killerLevel - mobLevel), strictly no x4 multiplier.
		gained = data.CalcSoloMobExp(killer.Char.Level, inst.Level, inst.Exp)
		leveledUp = applyExp(killer, gained)
	}

	// Update any active kill_mob quests targeting this mob.
	var updatedQuests []protocol.QuestStateResp
	for qid, sq := range killer.Char.Quests {
		if sq.Status != "active" {
			continue
		}
		qdef, ok := r.gameData.Quests[qid]
		if !ok || qdef.Objective.Type != "kill_mob" || qdef.Objective.MobID != inst.NpcID {
			continue
		}
		req := qdef.Objective.RequiredCount
		if req <= 0 {
			req = 1
		}
		if sq.Progress < req {
			sq.Progress++
			updatedQuests = append(updatedQuests, protocol.QuestStateResp{
				QuestID:        qdef.QuestID,
				Name:           qdef.NamePTBR,
				Status:         sq.Status,
				Progress:       sq.Progress,
				Required:       req,
				Objectives:     buildCuratedQuestObjectives(r.gameData, qdef, sq.Progress, req),
				RewardsGranted: protocol.RewardsGranted{Items: []protocol.ItemStack{}},
			})
		}
	}
	if questKillFn != nil {
		questKillFn(r, killer, inst)
	}
	for _, fn := range mobKillFns {
		func(cb func(room *MapRoom, killer *PlayerEntity, mob *NPCInstance)) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[map %d] recovered panic in mob kill hook: %v", r.mapData.MapID, rec)
				}
			}()
			cb(r, killer, inst)
		}(fn)
	}

	if !handledPartyExp {
		_ = r.store.SaveCharacter(killer.Char)

		// Unicast EXP exclusively to the killer (docs/21 §8.1).
		killer.Session.Send(protocol.TypePlayerExp, 0, protocol.PlayerExp{
			Gained:    gained,
			Exp:       killer.Char.Exp,
			MaxExp:    killer.Char.MaxExp,
			Level:     killer.Char.Level,
			LeveledUp: leveledUp,
			Zed:       killer.Char.Zed,
		})
		if leveledUp {
			killer.Session.Send(protocol.TypePlayerStatsUpdate, 0, r.buildStatsUpdate(killer))
		}
	}
	for _, qs := range updatedQuests {
		killer.Session.Send(protocol.TypeQuestState, 0, qs)
	}

	// Roll canonical mob drops (Zed 435 + item drop table) via spawnMobDropLocked (respecting Party DropsMethod + anti-P2W).
	// Tutorial training dummy Scarecrow (ID 20) is excluded per classic Handling.cs:3897.
	if r.gameData != nil && inst.NpcID != 20 {
		type pendingDrop struct {
			itemID int
			amount int
		}
		var rolled []pendingDrop

		if dt, ok := r.gameData.DropTables[inst.NpcID]; ok && dt != nil && !dt.TutorialDummyNoDrop {
			if dt.Zed.Max > 0 && dt.Zed.ChancePct > 0 && rand.Intn(100) < dt.Zed.ChancePct {
				amt := dt.Zed.Min
				if dt.Zed.Max > dt.Zed.Min {
					amt = dt.Zed.Min + rand.Intn(dt.Zed.Max-dt.Zed.Min+1)
				}
				if amt > 0 {
					rolled = append(rolled, pendingDrop{itemID: protocol.ItemIDZed, amount: amt})
				}
			}
			for _, d := range dt.Drops {
				if d.ItemID <= 0 || d.ChancePct <= 0 {
					continue
				}
				if rand.Intn(100) < d.ChancePct {
					minQ := d.MinQty
					if minQ <= 0 {
						minQ = 1
					}
					maxQ := d.MaxQty
					if maxQ < minQ {
						maxQ = minQ
					}
					qty := minQ
					if maxQ > minQ {
						qty = minQ + rand.Intn(maxQ-minQ+1)
					}
					rolled = append(rolled, pendingDrop{itemID: d.ItemID, amount: qty})
				}
			}
			// Guarantee at least a small Zed drop on field mobs that have a Zed range so kills reliably reward loot.
			if len(rolled) == 0 && dt.Zed.Max > 0 {
				amt := dt.Zed.Min
				if amt <= 0 {
					amt = 1
				}
				rolled = append(rolled, pendingDrop{itemID: protocol.ItemIDZed, amount: amt})
			}
		} else if cdef, ok := r.gameData.GetCanonicalNPC(inst.NpcID); ok && cdef != nil {
			if cdef.Money.DropChance > 0 && cdef.Money.Max > 0 && rand.Intn(100) < cdef.Money.DropChance {
				amt := cdef.Money.Min
				if cdef.Money.Max > cdef.Money.Min {
					amt = cdef.Money.Min + rand.Intn(cdef.Money.Max-cdef.Money.Min+1)
				}
				if amt > 0 {
					rolled = append(rolled, pendingDrop{itemID: protocol.ItemIDZed, amount: amt})
				}
			}
			for _, d := range cdef.Drops {
				if d.ItemID <= 0 || d.Chance <= 0 || d.Amount <= 0 {
					continue
				}
				if rand.Intn(100) < d.Chance {
					rolled = append(rolled, pendingDrop{itemID: d.ItemID, amount: d.Amount})
				}
			}
		}

		if len(rolled) > 0 {
			dropY := inst.Y - 4
			minX := inst.FootholdLeft + 16
			maxX := inst.FootholdRight - 16
			hasBounds := maxX > minX
			n := len(rolled)
			for idx, pd := range rolled {
				offset := (float64(idx) - float64(n-1)*0.5) * 24.0
				dropX := inst.X + offset
				if hasBounds {
					if dropX < minX {
						dropX = minX
					} else if dropX > maxX {
						dropX = maxX
					}
				}
				_, _ = r.spawnMobDropLocked(killer, pd.itemID, pd.amount, dropX, dropY, now)
			}
		}
	}
}

// HandleChat enforces the verified " : " separator rule, strict nick anti-spoofing,
// and GM command RBAC (docs/21 §5.1).
func (r *MapRoom) HandleChat(inGameID, seq int, req protocol.ChatSendReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		idx := strings.Index(req.Text, " : ")
		if idx < 0 {
			// Text without exact " : " separator is silently discarded.
			return
		}
		prefix := strings.TrimSpace(req.Text[:idx])
		if !strings.EqualFold(prefix, pe.Char.Name) {
			log.Printf("[map %d] anti-spoof: dropped chat.send from %q (inGameID=%d) forging prefix %q",
				r.mapData.MapID, pe.Char.Name, pe.InGameID, prefix)
			return
		}
		body := strings.TrimSpace(req.Text[idx+3:])
		if body == "" {
			// Empty text after " : " is silently discarded.
			return
		}

		if strings.HasPrefix(body, "/") {
			fields := strings.Fields(body)
			cmd := strings.ToLower(fields[0])
			switch cmd {
			case "/ents", "/spawn", "/killall", "/drop", "/kill", "/mobatk", "/mobj":
				// Known commands are ALWAYS suppressed from chat broadcast.
				if !pe.IsGM {
					pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{
						Level:   "warn",
						Lines:   []string{"Permissão negada: comando restrito a GM."},
						Message: "Permissão negada: comando restrito a GM.",
					})
					return
				}
				r.execGMCommandLocked(pe, seq, cmd, fields[1:])
				return
			}
			// Unknown slash command: NOT suppressed — falls through to normal chat broadcast.
		}

		r.broadcastAll(protocol.TypeChatMessage, protocol.ChatMessage{
			SenderInGameID: pe.InGameID,
			SenderName:     pe.Char.Name,
			Text:           req.Text,
		})
	})
}

func (r *MapRoom) execGMCommandLocked(pe *PlayerEntity, seq int, cmd string, args []string) {
	switch cmd {
	case "/ents":
		lines := []string{"Players:"}
		pids := make([]int, 0, len(r.players))
		for id := range r.players {
			pids = append(pids, id)
		}
		sort.Ints(pids)
		for _, id := range pids {
			p := r.players[id]
			lines = append(lines, fmt.Sprintf("%s (%.0f, %.0f) - %d", p.Char.Name, p.Char.X, p.Char.Y, p.InGameID))
		}
		lines = append(lines, "NPCs:")
		nids := make([]int, 0, len(r.npcs))
		for oid := range r.npcs {
			nids = append(nids, oid)
		}
		sort.Ints(nids)
		for _, oid := range nids {
			n := r.npcs[oid]
			if !n.Alive {
				continue
			}
			lines = append(lines, fmt.Sprintf("%s (%.0f, %.0f) - oid=%d id=%d hp=%d/%d",
				n.Name, n.X, n.Y, n.ObjectID, n.NpcID, n.HP, n.MaxHP))
		}
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "gm",
			Lines:   lines,
			Message: strings.Join(lines, "\n"),
		})

	case "/spawn":
		mobID := 20
		count := 1
		if len(args) >= 1 {
			if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
				mobID = v
			}
		}
		if len(args) >= 2 {
			if v, err := strconv.Atoi(args[1]); err == nil && v > 0 {
				count = v
			}
		}
		if count > 10 {
			count = 10
		}

		spawnX := pe.Char.X
		spawnY := pe.Char.Y
		if spawnX <= 0 {
			spawnX = r.mapData.DefaultSpawn.X
		}
		snappedY, fhLeft, fhRight := data.SnapToFoothold(r.mapData, spawnX, spawnY)

		def := r.gameData.NPCs[mobID]
		name := fmt.Sprintf("Mob %d", mobID)
		level := 1
		maxHP := 40
		exp := 10
		respawnSec := 10
		sprite := ""
		speed := 0.0
		minAtk := 0
		maxAtk := 0
		isStationaryProp := mobID == 20 || mobID == 510
		if def != nil {
			if def.NamePTBR != "" {
				name = def.NamePTBR
			}
			if def.Level > 0 {
				level = def.Level
			}
			if def.HP > 0 {
				maxHP = def.HP
			}
			exp = def.Exp
			if def.Speed > 0 {
				speed = def.Speed
			}
			if def.RespawnSeconds > 0 {
				respawnSec = def.RespawnSeconds
			}
			sprite = def.Sprite
		}
		hideLevel := false
		isMissionTarget := false
		if r.gameData != nil {
			if cdef, ok := r.gameData.GetCanonicalNPC(mobID); ok && cdef != nil {
				if def == nil {
					if cdef.Name != "" {
						name = cdef.Name
					}
					if cdef.Level > 0 {
						level = cdef.Level
					}
					if cdef.HP > 0 {
						maxHP = cdef.HP
					}
					exp = cdef.Exp
				}
				if cdef.KindOfType == 2 || cdef.MType == 9 {
					isStationaryProp = true
				}
				if cdef.Level <= 0 && cdef.HP > 0 {
					level = 0
					hideLevel = true
				}
				if r.isMissionMap && cdef.MType == 9 && cdef.HP > 0 {
					isMissionTarget = true
				}
				if cdef.Speed > 0 && speed <= 0 {
					speed = cdef.Speed
				}
				if cdef.MinAttack > 0 {
					minAtk = cdef.MinAttack
				}
				if cdef.MaxAttack > 0 {
					maxAtk = cdef.MaxAttack
				}
			}
		}
		// 2010 live parity for Leaf Puma (npc_id=74, Lv.3, HP=85): deals 20 dmg and respawns in ~5s.
		if mobID == 74 {
			if respawnSec <= 0 || respawnSec > 5 {
				respawnSec = 5
			}
			minAtk = 20
			maxAtk = 20
		}

		aiEnabled := !isStationaryProp && (speed > 0 || minAtk > 0 || maxAtk > 0)
		moveSpeedPx := 0.0
		patrolRange := 0.0
		if aiEnabled {
			if minAtk <= 0 {
				minAtk = max(4, level*3)
			}
			if maxAtk < minAtk {
				maxAtk = minAtk + max(2, level)
			}
			if speed <= 0 {
				speed = 1.3
			}
			moveSpeedPx = speed * 42.0
			if moveSpeedPx < 40.0 {
				moveSpeedPx = 40.0
			} else if moveSpeedPx > 120.0 {
				moveSpeedPx = 120.0
			}
			patrolRange = 140.0
			r.hasAIMobs = true
		}

		for i := 0; i < count; i++ {
			oid := r.nextObjectID
			r.nextObjectID++
			inst := &NPCInstance{
				ObjectID:        oid,
				NpcID:           mobID,
				Name:            name,
				Role:            "mob",
				IsHostile:       true,
				Alive:           true,
				Level:           level,
				HideLevel:       hideLevel,
				IsMissionTarget: isMissionTarget,
				SpawnX:          spawnX,
				SpawnY:         snappedY,
				X:              spawnX,
				Y:              snappedY,
				HP:             maxHP,
				MaxHP:          maxHP,
				Exp:            exp,
				RespawnSeconds: respawnSec,
				FootholdLeft:   fhLeft,
				FootholdRight:  fhRight,
				Sprite:         sprite,
				AIEnabled:      aiEnabled,
				MinAttack:      minAtk,
				MaxAttack:      maxAtk,
				MoveSpeed:      moveSpeedPx,
				PatrolRange:    patrolRange,
				Facing:         1,
				PatrolDir:      1,
				AIState:        "idle",
			}
			r.npcs[oid] = inst
			r.broadcastAll(protocol.TypeMobRespawn, protocol.MobRespawn{
				ObjectID: inst.ObjectID,
				MobID:    inst.NpcID,
				Name:     inst.Name,
				Role:     inst.Role,
				X:        inst.X,
				Y:        inst.Y,
				HP:       inst.HP,
				MaxHP:    inst.MaxHP,
			})
		}
		msg := fmt.Sprintf("Spawned %d× %s em (%.0f, %.0f).", count, name, spawnX, snappedY)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "gm",
			Lines:   []string{msg},
			Message: msg,
		})

	case "/killall":
		killed := 0
		for _, n := range r.npcs {
			if n.IsHostile && n.Alive {
				r.killMobLocked(n, nil)
				killed++
			}
		}
		msg := fmt.Sprintf("Eliminados %d monstros no mapa %d.", killed, r.mapData.MapID)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{
			Level:   "gm",
			Lines:   []string{msg},
			Message: msg,
		})

	case "/drop":
		if len(args) < 1 {
			msg := "Uso: /drop <itemID> [count]"
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		itemID, err := strconv.Atoi(args[0])
		if err != nil || itemID <= 0 {
			msg := "ItemID inválido para /drop."
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		if r.gameData != nil && r.gameData.IsExcludedItem(itemID) {
			msg := fmt.Sprintf("Item %d bloqueado pela política anti-P2W.", itemID)
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "warn", Lines: []string{msg}, Message: msg})
			return
		}
		count := 1
		if len(args) >= 2 {
			if v, err := strconv.Atoi(args[1]); err == nil && v > 0 {
				count = v
			}
		}
		dropY := pe.Char.Y - 4
		created := r.spawnDropLocked(itemID, count, pe.Char.X, dropY, pe.InGameID, pe.PartyID, protocol.LootModeFFA, 0, time.Now(), true)
		msg := fmt.Sprintf("Drop criado: oid=%d item=%d x%d em (%.0f, %.0f).", created.ObjectID, created.ItemID, created.Amount, created.X, created.Y)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})

	case "/kill":
		if len(args) < 1 {
			msg := "Uso: /kill <objectID>"
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		oid, err := strconv.Atoi(args[0])
		if err != nil {
			msg := "ObjectID inválido para /kill."
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		inst, exists := r.npcs[oid]
		if !exists || !inst.IsHostile || !inst.Alive {
			msg := fmt.Sprintf("Monstro oid=%d não encontrado ou já morto.", oid)
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		r.killMobLocked(inst, nil)
		msg := fmt.Sprintf("Monstro %s (oid=%d) eliminado.", inst.Name, inst.ObjectID)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})

	case "/mobatk":
		if len(args) < 1 {
			msg := "Uso: /mobatk <objectID>"
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		oid, err := strconv.Atoi(args[0])
		inst, exists := r.npcs[oid]
		if err != nil || !exists || !inst.IsHostile || !inst.Alive {
			msg := fmt.Sprintf("Monstro oid=%d indisponível para /mobatk.", oid)
			pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
			return
		}
		inst.TargetInGameID = pe.InGameID
		msg := fmt.Sprintf("Monstro %s (oid=%d) atacou %s.", inst.Name, inst.ObjectID, pe.Char.Name)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})

	case "/mobj":
		count := 0
		if len(args) >= 1 {
			if oid, err := strconv.Atoi(args[0]); err == nil {
				if inst, ok := r.npcs[oid]; ok && inst.IsHostile && inst.Alive {
					count = 1
				}
			}
		} else {
			for _, n := range r.npcs {
				if n.IsHostile && n.Alive {
					count++
				}
			}
		}
		msg := fmt.Sprintf("Pulando %d monstro(s) no mapa %d.", count, r.mapData.MapID)
		pe.Session.Send(protocol.TypeNotice, seq, protocol.Notice{Level: "gm", Lines: []string{msg}, Message: msg})
	}
}

func (r *MapRoom) HandleTutorialProgress(inGameID, seq int, req protocol.TutorialProgressReq) {
	r.Do(func() {
		pe, ok := r.players[inGameID]
		if !ok {
			return
		}
		total := r.gameData.TotalSteps
		if total <= 0 {
			total = 7
		}
		if req.Step >= 1 && req.Step <= total {
			if req.Step >= pe.Char.TutorialStep {
				pe.Char.TutorialStep = req.Step + 1
				if pe.Char.TutorialStep > total+1 {
					pe.Char.TutorialStep = total + 1
				}
				_ = r.store.SaveCharacter(pe.Char)
			}
		}

		completed := pe.Char.TutorialStep > total
		text := ""
		if !completed {
			if stepDef, exists := r.gameData.TutorialSteps[pe.Char.TutorialStep]; exists {
				text = stepDef.TextPTBR
			}
		}
		pe.Session.Send(protocol.TypeTutorialState, seq, protocol.TutorialState{
			CurrentStep: pe.Char.TutorialStep,
			Completed:   completed,
			TextPTBR:    text,
		})
	})
}

// collectEquipBonuses extracts stat contributions strictly from ContainerEquipped (0).
// ContainerCosmeticWardrobe (1), ContainerCashForbidden (4), and IsCosmetic items are strictly ignored (anti-P2W).
func collectEquipBonuses(ch *store.Character, gd *data.GameData) []data.EquipBonus {
	if ch == nil || gd == nil || len(ch.Items) == 0 {
		return nil
	}
	var bonuses []data.EquipBonus
	for _, it := range ch.Items {
		if it.Container != store.ContainerEquipped {
			continue
		}
		def, ok := gd.GetItem(it.ItemID)
		if !ok || def == nil || def.IsCosmetic {
			continue
		}
		var opts []data.ItemOption
		if len(it.Options) > 0 {
			opts = make([]data.ItemOption, 0, len(it.Options))
			for _, o := range it.Options {
				opts = append(opts, data.ItemOption{OptionID: o.Type, Value: o.Value})
			}
		}
		bonuses = append(bonuses, def.ToEquipBonus(it.Container, it.EnchantLevel, opts))
	}
	return bonuses
}

// normalizeCharacterDerived computes canonical derived stats via data.CalculateDerivedStats
// and EXPTable MaxExp via data.ExpForNextLevel, syncing ch.MaxHP/MaxMP/MaxExp and clamping HP/MP.
func normalizeCharacterDerived(ch *store.Character, buffBonuses []data.BuffBonus, restoreFull bool) data.DerivedStats {
	return normalizeCharacterDerivedWithEquip(ch, nil, buffBonuses, restoreFull)
}

func normalizeCharacterDerivedWithEquip(ch *store.Character, equipBonuses []data.EquipBonus, buffBonuses []data.BuffBonus, restoreFull bool) data.DerivedStats {
	if ch.Level < 1 {
		ch.Level = 1
	}
	if ch.Level > data.MaxLevel {
		ch.Level = data.MaxLevel
	}
	if ch.Stats == (protocol.Stats{}) {
		ch.Stats = data.BaseStatsForClass(ch.ClassID)
	}
	derived := data.CalculateDerivedStats(ch.ClassID, ch.Level, ch.Stats, equipBonuses, buffBonuses)
	ch.MaxHP = derived.MaxHP
	ch.MaxMP = derived.MaxMP
	ch.MaxExp = int(data.ExpForNextLevel(ch.Level))

	if restoreFull {
		ch.HP = ch.MaxHP
		ch.MP = ch.MaxMP
	} else {
		if ch.HP > ch.MaxHP {
			ch.HP = ch.MaxHP
		}
		if ch.HP < 0 {
			ch.HP = 0
		}
		if ch.MP > ch.MaxMP {
			ch.MP = ch.MaxMP
		}
		if ch.MP < 0 {
			ch.MP = 0
		}
	}
	return derived
}

func calcDamage(pe *PlayerEntity) (int, bool) {
	derived := pe.Derived
	if derived.MaxHP == 0 {
		derived = data.CalculateDerivedStats(pe.Char.ClassID, pe.Char.Level, pe.Char.Stats, nil, pe.collectBuffBonuses())
		pe.Derived = derived
	}
	var offense int
	switch data.ResolveJob1(pe.Char.ClassID) {
	case 2: // Mago
		offense = derived.MagicPower
	case 4: // Batedor
		offense = derived.Ranged
	default: // Espadachim, Ladino
		offense = derived.Melee
	}
	dmg := 10 + offense
	if dmg < 1 {
		dmg = 1
	}
	isCrit := pe.HitCount%5 == 0
	if isCrit {
		dmg = (dmg * 3) / 2
	}
	return dmg, isCrit
}

// applyExp applies EXP using the canonical 141-level EXPTable (data.ExpForNextLevel).
// On each level-up: grants +5 BonusStats and +2 SkillPoints, recalculates MaxHP/MaxMP
// via data.CalculateDerivedStats, and restores HP/MP to 100%.
func applyExp(pe *PlayerEntity, gained int) bool {
	ch := pe.Char
	if ch.Level < 1 {
		ch.Level = 1
	}
	if ch.Level >= data.MaxLevel {
		ch.Level = data.MaxLevel
		ch.Exp = 0
		ch.MaxExp = 0
		pe.Derived = normalizeCharacterDerivedWithEquip(ch, collectEquipBonuses(ch, pe.gameData), pe.collectBuffBonuses(), false)
		applyMonsterBookBonusToPlayer(pe, pe.world, false)
		return false
	}
	if gained <= 0 {
		pe.Derived = normalizeCharacterDerivedWithEquip(ch, collectEquipBonuses(ch, pe.gameData), pe.collectBuffBonuses(), false)
		applyMonsterBookBonusToPlayer(pe, pe.world, false)
		return false
	}

	ch.Exp += gained
	leveledUp := false
	for ch.Level < data.MaxLevel {
		needed := int(data.ExpForNextLevel(ch.Level))
		if needed <= 0 || ch.Exp < needed {
			break
		}
		ch.Exp -= needed
		ch.Level++
		ch.BonusStats += bonusStatsPerLevel
		ch.SkillPoints += skillPointsPerLevel
		leveledUp = true
	}

	if ch.Level >= data.MaxLevel {
		ch.Level = data.MaxLevel
		ch.Exp = 0
	}
	pe.Derived = normalizeCharacterDerivedWithEquip(ch, collectEquipBonuses(ch, pe.gameData), pe.collectBuffBonuses(), leveledUp)
	applyMonsterBookBonusToPlayer(pe, pe.world, leveledUp)
	return leveledUp
}

func addInventoryStack(ch *store.Character, stack protocol.ItemStack) {
	if stack.ItemID <= 0 || stack.Amount <= 0 {
		return
	}
	for i := range ch.Inventory {
		if ch.Inventory[i].ItemID == stack.ItemID {
			ch.Inventory[i].Amount += stack.Amount
			return
		}
	}
	ch.Inventory = append(ch.Inventory, stack)
}

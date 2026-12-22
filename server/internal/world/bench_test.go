package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

var (
	benchWorldBytesSink []byte
)

func loadBenchGameData(b *testing.B) *data.GameData {
	b.Helper()
	gd, err := data.Load(filepath.Join("..", "..", "..", "shared", "data"))
	if err != nil {
		b.Fatalf("data.Load failed: %v", err)
	}
	return gd
}

func newBenchSession(id int64, inGameID, charID int, charName string, mapID int) *Session {
	s := newSession(id, nil)
	s.sendCh = make(chan []byte, 1024)
	s.SetState(StateInGame)
	s.SetChannel(1, 1)
	s.SetCharIdentity(charID, charName)
	s.SetInGameState(inGameID, mapID)
	return s
}

func drainBenchSessions(sessions []*Session) {
	for _, s := range sessions {
		for len(s.sendCh) > 0 {
			<-s.sendCh
		}
	}
}

func makeBenchPlayerEntity(gd *data.GameData, idx int, mapID int, now time.Time) (*PlayerEntity, *Session) {
	inGameID := 500 + idx
	charID := 1000 + idx
	name := fmt.Sprintf("BenchP%03d", idx)
	sess := newBenchSession(int64(idx+1), inGameID, charID, name, mapID)

	ch := &store.Character{
		CharID:      charID,
		AccountID:   1,
		Slot:        0,
		Name:        name,
		ClassID:     (idx % 4) + 1,
		ClassName:   "Espadachim",
		Gender:      1,
		JobTier:     1,
		Level:       25 + (idx % 20),
		Exp:         1500,
		MaxExp:      int(data.ExpForNextLevel(25 + (idx % 20))),
		HP:          600,
		MaxHP:       1200,
		MP:          180,
		MaxMP:       400,
		Zed:         2500,
		MapID:       mapID,
		X:           150 + float64((idx*27)%800),
		Y:           500,
		Stats:       data.BaseStatsForClass((idx % 4) + 1),
		BonusStats:  5,
		SkillPoints: 4,
		Equipped:    []int{75, 101, 102, 201, 202},
		Inventory: []protocol.ItemStack{
			{ItemID: 380, Amount: 20},
			{ItemID: 381, Amount: 10},
		},
		Items: []store.ItemInstance{
			{UID: int64(idx*10 + 1), ItemID: 75, Container: store.ContainerEquipped, Slot: 0, Count: 1, EnchantLevel: 5, RareType: 2, Options: []store.ItemOption{{Type: 1, Value: 20}}},
			{UID: int64(idx*10 + 2), ItemID: 380, Container: store.ContainerEtc, Slot: 0, Count: 20},
		},
		Quests: map[int]*store.StoredQuest{
			1: {QuestID: 1, Status: "active", Progress: 1},
			4: {QuestID: 4, Status: "completed", Progress: 1},
		},
		Skills: map[int]int{
			1:  3,
			2:  2,
			41: 1,
		},
	}

	pe := &PlayerEntity{
		InGameID:       inGameID,
		IsGM:           false,
		Char:           ch,
		Session:        sess,
		Facing:         1,
		State:          "idle",
		SkillCooldowns: map[int]time.Time{1: now.Add(5 * time.Second)},
		LastHPRegenAt:  now,
		LastMPRegenAt:  now,
		gameData:       gd,
		GuildID:        10,
		GuildName:      "ElgaleGuard",
	}

	// Attach realistic active buffs (half resting, half combat buffed) with long TTL for steady-state ticks.
	if idx%2 == 0 {
		pe.Buffs = append(pe.Buffs, ActiveBuff{
			SkillID:   data.RestBuffSkillID,
			Level:     1,
			Name:      "Rest",
			Bonus:     data.BuffBonus{HPRegenPct: 50, MPRegenPct: 50},
			AppliedAt: now,
		})
		pe.IsSit = true
	} else {
		pe.Buffs = append(pe.Buffs, ActiveBuff{
			SkillID:   100,
			Level:     3,
			Name:      "Valor",
			Bonus:     data.BuffBonus{Str: 10, Melee: 15, Speed: 0.2},
			AppliedAt: now,
			ExpiresAt: now.Add(24 * time.Hour),
		})
	}
	pe.Derived = normalizeCharacterDerivedWithEquip(ch, collectEquipBonuses(ch, gd), pe.collectBuffBonuses(), false)
	// Keep HP/MP slightly below max so regen exercises arithmetic without hitting cap immediately.
	ch.HP = ch.MaxHP / 2
	ch.MP = ch.MaxMP / 2
	return pe, sess
}

func populateBenchRoom(b *testing.B, gd *data.GameData, numPlayers, numMobs, numDrops int, now time.Time) (*MapRoom, []*Session) {
	b.Helper()
	md := gd.Maps[300]
	if md == nil {
		b.Fatalf("map 300 missing")
	}
	// Disable background auto-tick via large TickInterval so TickAt is 100% deterministic.
	room := newMapRoom(md, gd, nil, 0, time.Hour)
	b.Cleanup(func() { room.Stop() })

	sessions := make([]*Session, 0, numPlayers)
	room.Do(func() {
		room.players = make(map[int]*PlayerEntity, numPlayers)
		room.npcs = make(map[int]*NPCInstance, numMobs)
		room.drops = make(map[int]*DropInstance, numDrops)

		for i := 0; i < numPlayers; i++ {
			pe, sess := makeBenchPlayerEntity(gd, i, md.MapID, now)
			room.players[pe.InGameID] = pe
			sessions = append(sessions, sess)
		}
		for i := 0; i < numMobs; i++ {
			oid := room.nextObjectID
			room.nextObjectID++
			alive := i%5 != 0
			var respawnAt time.Time
			if !alive {
				respawnAt = now.Add(24 * time.Hour)
			}
			room.npcs[oid] = &NPCInstance{
				ObjectID:       oid,
				NpcID:          22,
				Name:           "Slime",
				Role:           "mob",
				IsHostile:      true,
				Alive:          alive,
				Level:          5 + (i % 10),
				SpawnX:         200 + float64((i*31)%800),
				SpawnY:         500,
				X:              200 + float64((i*31)%800),
				Y:              500,
				HP:             120,
				MaxHP:          120,
				Exp:            45,
				RespawnSeconds: 10,
				RespawnAt:      respawnAt,
				FootholdLeft:   100,
				FootholdRight:  1200,
			}
		}
		for i := 0; i < numDrops; i++ {
			oid := room.nextObjectID
			room.nextObjectID++
			room.drops[oid] = &DropInstance{
				ObjectID:      oid,
				ItemID:        380,
				Amount:        1,
				X:             200 + float64((i*23)%700),
				Y:             496,
				OwnerInGameID: 500 + (i % max(1, numPlayers)),
				DroppedAt:     now,
				TTROUntil:     now.Add(DropTTRO),
				ExpiresAt:     now.Add(24 * time.Hour),
			}
		}
	})
	return room, sessions
}

func BenchmarkMapRoomTick_20Players_40Mobs_20Drops(b *testing.B) {
	gd := loadBenchGameData(b)
	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	room, sessions := populateBenchRoom(b, gd, 20, 40, 20, baseTime)
	defer func() {
		for _, s := range sessions {
			s.Close()
		}
	}()

	now := baseTime
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(100 * time.Millisecond)
		room.TickAt(now)
	}
}

func BenchmarkMapRoomTick_100Players_100Mobs(b *testing.B) {
	gd := loadBenchGameData(b)
	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	room, sessions := populateBenchRoom(b, gd, 100, 100, 50, baseTime)
	defer func() {
		for _, s := range sessions {
			s.Close()
		}
	}()

	now := baseTime
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(100 * time.Millisecond)
		room.TickAt(now)
	}
}

func BenchmarkMapRoomBroadcastFanout_50Players(b *testing.B) {
	gd := loadBenchGameData(b)
	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	room, sessions := populateBenchRoom(b, gd, 50, 20, 10, baseTime)
	defer func() {
		for _, s := range sessions {
			s.Close()
		}
	}()

	actorID := 500
	moveReq := protocol.PlayerMove{
		InGameID: actorID,
		X:        320.5,
		Y:        500.0,
		VX:       140.0,
		VY:       0,
		Facing:   1,
		State:    "walk",
	}
	attackReq := protocol.PlayerAttack{
		InGameID:   actorID,
		Facing:     1,
		AttackType: "melee",
	}
	chatReq := protocol.ChatSendReq{
		Text: "BenchP000 : Ola pessoal da Floresta de Elgale!",
	}

	b.Run("Move", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			moveReq.X = 200.0 + float64(i%400)
			room.HandleMove(actorID, moveReq)
			drainBenchSessions(sessions)
		}
	})

	b.Run("Attack", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			room.HandleAttack(actorID, attackReq)
			drainBenchSessions(sessions)
		}
	})

	b.Run("Chat", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			room.HandleChat(actorID, i+1, chatReq)
			drainBenchSessions(sessions)
		}
	})
}

func BenchmarkDispatchPlayerMove_50Players(b *testing.B) {
	gd := loadBenchGameData(b)
	st, err := store.Open(filepath.Join(b.TempDir(), "dispatch.db"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	w := New(gd, st, Options{TickInterval: time.Hour})
	room := w.Room(300)
	if room == nil {
		w.Close()
		b.Fatalf("room 300 missing")
	}

	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	sessions := make([]*Session, 0, 50)
	room.Do(func() {
		for i := 0; i < 50; i++ {
			pe, sess := makeBenchPlayerEntity(gd, i, 300, baseTime)
			room.players[pe.InGameID] = pe
			sessions = append(sessions, sess)
		}
	})
	defer func() {
		room.Do(func() { clear(room.players) })
		w.Close()
	}()
	w.mu.Lock()
	for _, s := range sessions {
		igid, _ := s.InGameState()
		w.sessions[s.id] = s
		w.sessionsByInGameID[igid] = s
		w.sessionsByCharID[s.CharID()] = s
	}
	w.mu.Unlock()

	actorSess := sessions[0]
	payloadBytes, err := json.Marshal(protocol.PlayerMove{
		InGameID: 500,
		X:        345.25,
		Y:        500.0,
		VX:       150.0,
		VY:       0,
		Facing:   1,
		State:    "walk",
	})
	if err != nil {
		b.Fatalf("marshal move payload: %v", err)
	}
	env := protocol.Envelope{
		Type:    protocol.TypePlayerMove,
		Seq:     1,
		Payload: payloadBytes,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.dispatch(actorSess, env)
		drainBenchSessions(sessions)
	}
}

func BenchmarkBuildSnapshot_50Players_50Mobs(b *testing.B) {
	gd := loadBenchGameData(b)
	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	room, sessions := populateBenchRoom(b, gd, 50, 50, 20, baseTime)
	defer func() {
		for _, s := range sessions {
			s.Close()
		}
	}()

	actorID := 500
	b.ReportAllocs()
	b.ResetTimer()
	var raw []byte
	for i := 0; i < b.N; i++ {
		var (
			selfState protocol.PlayerState
			players   []protocol.RemotePlayerState
			npcs      []protocol.NpcInstanceState
			drops     []protocol.DropState
			quests    []protocol.QuestProgress
		)
		room.Do(func() {
			pe := room.players[actorID]
			selfState = pe.toSelfState()
			players = room.snapshotOthers(actorID)
			npcs = room.snapshotNPCs()
			drops = room.snapshotDrops()
			quests = room.buildQuestProgressList(pe.Char)
		})
		var err error
		raw, err = protocol.MarshalEnvelope(protocol.TypeWorldSnapshot, i+1, protocol.WorldSnapshot{
			MapID:        room.mapData.MapID,
			MapName:      room.mapData.Name,
			Self:         selfState,
			Players:      players,
			NPCs:         npcs,
			Drops:        drops,
			TutorialStep: 1,
			Quests:       quests,
			Notice:       welcomeNotice,
		})
		if err != nil {
			b.Fatalf("MarshalEnvelope snapshot: %v", err)
		}
	}
	benchWorldBytesSink = raw
}

func BenchmarkPartyExpSplit_4Players(b *testing.B) {
	gd := loadBenchGameData(b)
	st, err := store.Open(filepath.Join(b.TempDir(), "party_exp.db"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	w := New(gd, st, Options{TickInterval: time.Hour})
	defer w.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	room := w.Room(300)
	if room == nil {
		b.Fatalf("room 300 missing")
	}

	type seedSpec struct {
		acc  *store.Account
		slot int
		name string
	}
	specs := []seedSpec{
		{dummy, 0, "PartyHero1"},
		{dummy, 1, "PartyHero2"},
		{wk3r, 0, "PartyHero3"},
		{wk3r, 1, "PartyHero4"},
	}

	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	sessions := make([]*Session, 0, 4)
	entities := make([]*PlayerEntity, 0, 4)
	memberCharIDs := make([]int, 0, 4)

	const partyID int64 = 1
	for i, sp := range specs {
		ch, err := st.CreateCharacter(sp.acc, protocol.CharCreateReq{
			Slot:    sp.slot,
			Name:    sp.name,
			ClassID: (i % 4) + 1,
			Gender:  1,
		}, gd)
		if err != nil {
			b.Fatalf("CreateCharacter %s: %v", sp.name, err)
		}
		ch.Level = 15 + i
		ch.Exp = 0
		ch.MaxExp = int(data.ExpForNextLevel(ch.Level))
		ch.HP = 500
		ch.MaxHP = 500
		ch.MP = 200
		ch.MaxMP = 200
		if err := st.SaveCharacter(ch); err != nil {
			b.Fatalf("SaveCharacter %s: %v", sp.name, err)
		}
		igid := 500 + i
		sess := newBenchSession(int64(i+1), igid, ch.CharID, ch.Name, 300)
		pe := &PlayerEntity{
			InGameID:       igid,
			Char:           ch,
			Session:        sess,
			Facing:         1,
			State:          "idle",
			PartyID:        int(partyID),
			SkillCooldowns: make(map[int]time.Time),
			LastHPRegenAt:  now,
			LastMPRegenAt:  now,
			gameData:       gd,
		}
		pe.Derived = normalizeCharacterDerived(ch, nil, true)
		sessions = append(sessions, sess)
		entities = append(entities, pe)
		memberCharIDs = append(memberCharIDs, ch.CharID)
	}

	// Wire sessions & party directly so every mob kill triggers the real partyExpSplitHook.
	w.mu.Lock()
	for _, s := range sessions {
		igid, _ := s.InGameState()
		w.sessions[s.id] = s
		w.sessionsByInGameID[igid] = s
		w.sessionsByCharID[s.CharID()] = s
	}
	w.mu.Unlock()

	pm := w.partyManager()
	pm.mu.Lock()
	pm.parties[partyID] = &partyGroup{
		ID:            partyID,
		ChannelKey:    "1:1",
		LeaderCharID:  memberCharIDs[0],
		Members:       memberCharIDs,
		DropsMethod:   protocol.LootModeRoundRobin,
		PaymentMethod: protocol.PaymentModeSplit,
	}
	for _, cid := range memberCharIDs {
		pm.charToParty[cid] = partyID
	}
	pm.mu.Unlock()

	var targetMob *NPCInstance
	room.Do(func() {
		room.players = make(map[int]*PlayerEntity, 4)
		for _, pe := range entities {
			room.players[pe.InGameID] = pe
		}
		oid := room.nextObjectID
		room.nextObjectID++
		targetMob = &NPCInstance{
			ObjectID:       oid,
			NpcID:          22,
			Name:           "Slime",
			Role:           "mob",
			IsHostile:      true,
			Alive:          true,
			Level:          16,
			SpawnX:         300,
			SpawnY:         500,
			X:              300,
			Y:              500,
			HP:             100,
			MaxHP:          100,
			Exp:            120,
			RespawnSeconds: 10,
		}
		room.npcs[oid] = targetMob
	})

	killer := entities[0]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		room.Do(func() {
			// Keep levels steady so every iteration exercises identical EXP math and DB saves.
			if i%50 == 0 {
				for idx, pe := range entities {
					pe.Char.Level = 15 + idx
					pe.Char.Exp = 0
					pe.Char.MaxExp = int(data.ExpForNextLevel(pe.Char.Level))
				}
				// Prevent unbounded drop accumulation across iterations.
				clear(room.drops)
			}
			targetMob.Alive = true
			targetMob.HP = targetMob.MaxHP
			room.killMobLocked(targetMob, killer)
		})
		drainBenchSessions(sessions)
	}
}

func BenchmarkWorldPvPHit_Arena989(b *testing.B) {
	gd := loadBenchGameData(b)
	st, err := store.Open(filepath.Join(b.TempDir(), "pvp_hit.db"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	w := New(gd, st, Options{TickInterval: time.Hour})
	w.initWave3PvPExtrasHooks()
	defer w.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	wk3r, _, _ := st.Authenticate("wk3r", "wk3r")

	type spec struct {
		acc  *store.Account
		slot int
		name string
	}
	specs := []spec{
		{dummy, 0, "PvPHero1"},
		{dummy, 1, "PvPHero2"},
		{wk3r, 0, "PvPHero3"},
		{wk3r, 1, "PvPHero4"},
	}

	room300 := w.Room(300)
	if room300 == nil {
		b.Fatalf("room 300 missing")
	}

	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	sessions := make([]*Session, 0, len(specs))
	entities := make([]*PlayerEntity, 0, len(specs))
	for i, sp := range specs {
		ch, err := st.CreateCharacter(sp.acc, protocol.CharCreateReq{
			Slot:    sp.slot,
			Name:    sp.name,
			ClassID: (i % 4) + 1,
			Gender:  1,
		}, gd)
		if err != nil {
			b.Fatalf("CreateCharacter %s: %v", sp.name, err)
		}
		ch.Level = 35
		ch.HP = 500000
		ch.MaxHP = 500000
		ch.MP = 2000
		ch.MaxMP = 2000
		ch.Skills[1] = 5
		if err := st.SaveCharacter(ch); err != nil {
			b.Fatalf("SaveCharacter %s: %v", sp.name, err)
		}
		igid := 700 + i
		sess := newBenchSession(int64(i+1), igid, ch.CharID, ch.Name, 300)
		pe := &PlayerEntity{
			InGameID:       igid,
			Char:           ch,
			Session:        sess,
			Facing:         1,
			State:          "idle",
			SkillCooldowns: make(map[int]time.Time),
			LastHPRegenAt:  now,
			LastMPRegenAt:  now,
			gameData:       gd,
		}
		pe.Derived = normalizeCharacterDerived(ch, nil, false)
		ch.HP = 500000
		ch.MaxHP = 500000
		sessions = append(sessions, sess)
		entities = append(entities, pe)
	}

	w.mu.Lock()
	for _, s := range sessions {
		igid, _ := s.InGameState()
		w.sessions[s.id] = s
		w.sessionsByInGameID[igid] = s
		w.sessionsByCharID[s.CharID()] = s
	}
	w.mu.Unlock()

	room300.Do(func() {
		for _, pe := range entities {
			room300.players[pe.InGameID] = pe
		}
	})

	mustRaw := func(v any) json.RawMessage {
		raw, err := json.Marshal(v)
		if err != nil {
			b.Fatalf("marshal: %v", err)
		}
		return raw
	}

	// Create 4-player team match in arena 989 (sessions[0], sessions[2] team 1 vs sessions[1], sessions[3] team 2).
	w.handlePvPCreate(sessions[0], 1, mustRaw(protocol.PvPCreateReq{
		Title:      "Arena 989 Bench",
		MaxPlayers: 4,
		Mode:       protocol.PvPModeTeam,
	}))
	pm := w.pvpManager()
	pm.mu.Lock()
	var pvpRoomID int64
	for rid := range pm.rooms {
		pvpRoomID = rid
		break
	}
	pm.mu.Unlock()
	if pvpRoomID <= 0 {
		b.Fatalf("expected pvp room created")
	}

	for i := 1; i < len(sessions); i++ {
		w.handlePvPJoin(sessions[i], i+1, mustRaw(protocol.PvPJoinReq{RoomID: pvpRoomID}))
	}
	for i, s := range sessions {
		w.handlePvPReady(s, 10+i, mustRaw(protocol.PvPReadyReq{Ready: true}))
	}
	w.handlePvPStart(sessions[0], 20, mustRaw(protocol.PvPStartReq{}))
	drainBenchSessions(sessions)

	// Keep target HP high so hits stay in-progress without ending the match.
	pm.mu.Lock()
	r := pm.rooms[pvpRoomID]
	if r == nil || r.Status != protocol.PvPStatusInProgress {
		pm.mu.Unlock()
		b.Fatalf("expected PvP room in_progress, got %+v", r)
	}
	instKey := r.InstanceKey
	pm.mu.Unlock()

	arenaRoom, ok := w.getInstanceRoom(instKey)
	if !ok || arenaRoom == nil {
		b.Fatalf("arena 989 instance %s missing", instKey)
	}
	targetInGameID, _ := sessions[1].InGameState()
	resetTargetHP := func() {
		arenaRoom.Do(func() {
			if tgt, exists := arenaRoom.players[targetInGameID]; exists && tgt.Char != nil {
				tgt.Char.MaxHP = 500000
				tgt.Char.HP = 500000
				tgt.Dead = false
			}
		})
	}
	resetTargetHP()

	hitPayload := mustRaw(protocol.PvPHitReq{
		TargetInGameID: targetInGameID,
		SkillID:        1,
	})
	attackerSess := sessions[0]

	// Preflight check: ensure PvP hit applies damage and broadcasts to all 4 participants.
	w.handlePvPHit(attackerSess, 99, hitPayload)
	if len(sessions[1].sendCh) == 0 {
		b.Fatalf("preflight handlePvPHit did not deliver PvP state to target")
	}
	drainBenchSessions(sessions)
	resetTargetHP()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 && i%5000 == 0 {
			b.StopTimer()
			resetTargetHP()
			b.StartTimer()
		}
		w.handlePvPHit(attackerSess, i+1, hitPayload)
		drainBenchSessions(sessions)
	}
}

func BenchmarkWorldAuctionList(b *testing.B) {
	gd := loadBenchGameData(b)
	st, err := store.Open(filepath.Join(b.TempDir(), "world_auction_list.db"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	w := New(gd, st, Options{TickInterval: time.Hour})
	w.initWave3CommerceHooks()
	defer w.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	seller, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "WorldAucSeller", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter seller: %v", err)
	}

	expiresAt := time.Now().UTC().Add(72 * time.Hour)
	itemIDs := []int{380, 381, 1284, 75}
	for idx, itemID := range itemIDs {
		uid, err := st.UpsertItem(seller.CharID, store.ItemInstance{
			ItemID: itemID, Container: store.ContainerEtc, Slot: 20 + idx, Count: 60,
		})
		if err != nil {
			b.Fatalf("UpsertItem %d: %v", itemID, err)
		}
		for k := 0; k < 50; k++ {
			if _, err := st.AuctionCreate(seller.CharID, uid, 1, int64(500+(k*25)), 0, expiresAt); err != nil {
				b.Fatalf("AuctionCreate %d/%d: %v", idx, k, err)
			}
		}
	}

	sess := newBenchSession(1, 800, seller.CharID, seller.Name, 300)
	defer sess.Close()

	payload, err := json.Marshal(protocol.AuctionListReq{
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		b.Fatalf("marshal AuctionListReq: %v", err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.handleAuctionList(sess, i+1, payload)
		for len(sess.sendCh) > 0 {
			<-sess.sendCh
		}
	}
}

func BenchmarkWorldMemoryStoneUse(b *testing.B) {
	gd := loadBenchGameData(b)
	st, err := store.Open(filepath.Join(b.TempDir(), "world_memstone.db"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	w := New(gd, st, Options{TickInterval: time.Hour})
	w.initWave3PvPExtrasHooks()
	defer w.Close()

	dummy, _, _ := st.Authenticate("dummy", "dummy")
	ch, err := st.CreateCharacter(dummy, protocol.CharCreateReq{
		Slot: 0, Name: "MemStoneHero", ClassID: 1, Gender: 1,
	}, gd)
	if err != nil {
		b.Fatalf("CreateCharacter: %v", err)
	}
	ch.Zed = 1000000000
	ch.HP = ch.MaxHP
	if err := st.SaveCharacter(ch); err != nil {
		b.Fatalf("SaveCharacter: %v", err)
	}

	if _, err := st.MemoryStoneBind(ch.CharID, 0, 303, 420, 500, "Elgaill Town"); err != nil {
		b.Fatalf("MemoryStoneBind slot 0: %v", err)
	}
	if _, err := st.MemoryStoneBind(ch.CharID, 1, 39, 420, 500, "Francis Town"); err != nil {
		b.Fatalf("MemoryStoneBind slot 1: %v", err)
	}

	sess := newBenchSession(1, 900, ch.CharID, ch.Name, 303)
	defer sess.Close()
	room303, err := w.getOrCreateRoom(303)
	if err != nil || room303 == nil {
		b.Fatalf("room 303 missing: %v", err)
	}
	if _, err := w.getOrCreateRoom(39); err != nil {
		b.Fatalf("room 39 missing: %v", err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	pe := &PlayerEntity{
		InGameID:       900,
		Char:           ch,
		Session:        sess,
		Facing:         1,
		State:          "idle",
		SkillCooldowns: make(map[int]time.Time),
		LastHPRegenAt:  now,
		LastMPRegenAt:  now,
		gameData:       gd,
	}
	pe.Derived = normalizeCharacterDerived(ch, nil, false)
	room303.Do(func() {
		room303.players[pe.InGameID] = pe
	})

	w.mu.Lock()
	w.sessions[sess.id] = sess
	w.sessionsByInGameID[900] = sess
	w.sessionsByCharID[ch.CharID] = sess
	w.mu.Unlock()

	req0, _ := json.Marshal(protocol.MemoryStoneUseReq{Slot: 0})
	req1, _ := json.Marshal(protocol.MemoryStoneUseReq{Slot: 1})

	// Preflight check: verify MemoryStoneUse actually teleports from 303 -> 39 -> 303.
	w.handleMemoryStoneUse(sess, 1, req1)
	if _, mapID := sess.InGameState(); mapID != 39 {
		b.Fatalf("preflight MemoryStoneUse slot 1 did not teleport to map 39 (mapID=%d)", mapID)
	}
	w.handleMemoryStoneUse(sess, 2, req0)
	if _, mapID := sess.InGameState(); mapID != 303 {
		b.Fatalf("preflight MemoryStoneUse slot 0 did not teleport to map 303 (mapID=%d)", mapID)
	}
	for len(sess.sendCh) > 0 {
		<-sess.sendCh
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 && i%50000 == 0 {
			b.StopTimer()
			if cur := w.sessionRoom(sess); cur != nil {
				cur.Do(func() {
					if p, ok := cur.players[900]; ok && p.Char != nil {
						p.Char.Zed = 1000000000
					}
				})
			}
			b.StartTimer()
		}
		if i%2 == 0 {
			w.handleMemoryStoneUse(sess, i+1, req1)
		} else {
			w.handleMemoryStoneUse(sess, i+1, req0)
		}
		for len(sess.sendCh) > 0 {
			<-sess.sendCh
		}
	}
}

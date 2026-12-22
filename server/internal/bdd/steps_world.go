package bdd

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/world"
)

func registerWorldAndCombatSteps(r *Registry) {
	// --- Map change & NPC & Quests ---
	r.Step(`o cliente "([^"]+)" muda para o mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		targetMap, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: targetMap}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](env)
		if err != nil {
			return err
		}
		if !mc.OK || mc.MapID != targetMap {
			return fmt.Errorf("map.change to %d failed for %q: %+v", targetMap, args[0], mc)
		}
		ctx.mapChanged[args[0]] = mc
		return nil
	})

	r.Step(`o cliente "([^"]+)" aceita e completa a quest (\d+) com o NPC (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		qid, _ := strconv.Atoi(args[1])
		npcID, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: qid, NpcID: npcID}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: qid, NpcID: npcID}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeQuestState, defaultRecvTimeout); err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout)
		return err
	})

	r.Step(`todos os (\d+) NPCs do mapa (\d+) possuem coordenadas X e Y positivas`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantCount, _ := strconv.Atoi(args[0])
		mapID, _ := strconv.Atoi(args[1])
		npcs := ctx.w.Room(mapID).NPCsSnapshot()
		if len(npcs) != wantCount {
			return fmt.Errorf("expected %d NPCs on map %d, got %d", wantCount, mapID, len(npcs))
		}
		for _, n := range npcs {
			if n.X <= 0 || n.Y <= 0 {
				return fmt.Errorf("invalid spawn coords (X=0 bug!) on map %d: %+v", mapID, n)
			}
		}
		return nil
	})

	// --- Movement, Dash, Presence, Broadcast ---
	r.Step(`o cliente "([^"]+)" move(?: legitimamente)? para a posicao X (\d+) e Y (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		x, _ := strconv.ParseFloat(args[1], 64)
		y, _ := strconv.ParseFloat(args[2], 64)
		igid := ctx.snapshots[args[0]].Self.InGameID
		if _, err := cl.Send(protocol.TypePlayerMove, protocol.PlayerMove{
			InGameID: igid, X: x, Y: y, VX: 120, VY: 0, Facing: 1, State: "walk",
		}); err != nil {
			return err
		}
		// Give MapRoom goroutine a short sync beat when no other observer drains the broadcast.
		time.Sleep(30 * time.Millisecond)
		return nil
	})

	r.Step(`o cliente "([^"]+)" faz dash para a posicao X (\d+) e Y (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		x, _ := strconv.ParseFloat(args[1], 64)
		y, _ := strconv.ParseFloat(args[2], 64)
		igid := ctx.snapshots[args[0]].Self.InGameID
		_, err = cl.Send(protocol.TypePlayerDash, protocol.PlayerDash{
			InGameID: igid, Direction: 1, X: x, Y: y, Flag: 1,
		})
		return err
	})

	r.Step(`o cliente "([^"]+)" (?:recebe|consome) player\.appear de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerAppear, defaultRecvTimeout)
		if err != nil {
			return err
		}
		app, err := decodePayload[protocol.PlayerAppear](env)
		if err != nil {
			return err
		}
		if app.Name != args[1] {
			return fmt.Errorf("expected player.appear for %q, got %+v", args[1], app)
		}
		return nil
	})

	r.Step(`o snapshot de "([^"]+)" lista "([^"]+)" presente no mapa`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap := ctx.snapshots[args[0]]
		for _, p := range snap.Players {
			if p.Name == args[1] {
				return nil
			}
		}
		return fmt.Errorf("expected %q in snapshot.players of %q, got %+v", args[1], args[0], snap.Players)
	})

	r.Step(`o cliente "([^"]+)" recebe player\.move de "([^"]+)" na posicao X (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerMove, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mv, err := decodePayload[protocol.PlayerMove](env)
		if err != nil {
			return err
		}
		wantIGID := ctx.snapshots[args[1]].Self.InGameID
		wantX, _ := strconv.ParseFloat(args[2], 64)
		if mv.InGameID != wantIGID || mv.X != wantX {
			return fmt.Errorf("expected player.move igid=%d x=%.0f, got %+v", wantIGID, wantX, mv)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe player\.dash seguido de player\.move na posicao X (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		wantX, _ := strconv.ParseFloat(args[1], 64)
		env1, ok1 := cl.Recv(defaultRecvTimeout)
		env2, ok2 := cl.Recv(defaultRecvTimeout)
		if !ok1 || !ok2 || env1.Type != protocol.TypePlayerDash || env2.Type != protocol.TypePlayerMove {
			return fmt.Errorf("expected player.dash followed by player.move, got (%v %s) then (%v %s)", ok1, env1.Type, ok2, env2.Type)
		}
		d, err := decodePayload[protocol.PlayerDash](env1)
		if err != nil {
			return err
		}
		m, err := decodePayload[protocol.PlayerMove](env2)
		if err != nil {
			return err
		}
		if d.X != wantX || m.X != wantX {
			return fmt.Errorf("expected dash+move at X=%.0f, got dash=%.0f move=%.0f", wantX, d.X, m.X)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe player\.leave de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerLeave, defaultRecvTimeout)
		if err != nil {
			return err
		}
		lv, err := decodePayload[protocol.PlayerLeave](env)
		if err != nil {
			return err
		}
		wantIGID := ctx.snapshots[args[1]].Self.InGameID
		if lv.InGameID != wantIGID {
			return fmt.Errorf("expected player.leave igid=%d, got %+v", wantIGID, lv)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" conversa com o NPC (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		npcID, _ := strconv.Atoi(args[1])
		if _, err := cl.Send(protocol.TypeNpcTalk, protocol.NpcTalkReq{NpcID: npcID}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeNpcDialog, defaultRecvTimeout)
		if err != nil {
			return err
		}
		dlg, err := decodePayload[protocol.NpcDialogResp](env)
		if err != nil {
			return err
		}
		ctx.lastDialog[args[0]] = dlg
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe dialogo do NPC (\d+) chamado "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		dlg, ok := ctx.lastDialog[args[0]]
		if !ok {
			return fmt.Errorf("no npc.dialog recorded for %q", args[0])
		}
		wantID, _ := strconv.Atoi(args[1])
		if dlg.NpcID != wantID || dlg.NpcName != args[2] {
			return fmt.Errorf("expected NPC %d (%q), got %+v", wantID, args[2], dlg)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" nao recebe nenhuma mensagem em (\d+)ms`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		ms, _ := strconv.Atoi(args[1])
		return cl.AssertNoMessage(time.Duration(ms) * time.Millisecond)
	})

	// --- Anti-spoofing ---
	r.Step(`o cliente "([^"]+)" envia acoes forjando o InGameID de "([^"]+)":`, func(ctx *ScenarioContext, args []string, table *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		spoofID := ctx.snapshots[args[1]].Self.InGameID
		for _, act := range table.Column("acao") {
			var payload any
			switch act {
			case protocol.TypePlayerMove:
				payload = protocol.PlayerMove{InGameID: spoofID, X: 999, Y: 606, VX: 120, Facing: 1, State: "walk"}
			case protocol.TypePlayerJump:
				payload = protocol.PlayerJump{InGameID: spoofID, X: 999, Y: 550, Facing: 1}
			case protocol.TypePlayerDash:
				payload = protocol.PlayerDash{InGameID: spoofID, Direction: 1, X: 999, Y: 606, Flag: 1}
			case protocol.TypePlayerAttack:
				payload = protocol.PlayerAttack{InGameID: spoofID, X: 999, Y: 606, Facing: 1, AttackType: "melee"}
			default:
				return fmt.Errorf("unknown spoof action %q", act)
			}
			if _, err := cl.Send(act, payload); err != nil {
				return err
			}
		}
		return nil
	})

	r.Step(`a posicao autoritativa de "([^"]+)" no mapa (\d+) permanece inalterada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		orig := ctx.savedPos[args[0]]
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player %q not in map %d", args[0], mapID)
		}
		if info.Char.X != orig[0] || info.Char.Y != orig[1] {
			return fmt.Errorf("expected unchanged coords (%.0f,%.0f), got (%.0f,%.0f)", orig[0], orig[1], info.Char.X, info.Char.Y)
		}
		return nil
	})

	// --- Chat & GM commands ---
	r.Step(`o cliente "([^"]+)" envia chat "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		_, err = cl.Send(protocol.TypeChatSend, protocol.ChatSendReq{Text: args[1]})
		return err
	})

	r.Step(`os clientes "([^"]+)" e "([^"]+)" recebem chat de "([^"]+)" com texto "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		for _, cname := range []string{args[0], args[1]} {
			cl, err := ctx.Client(cname)
			if err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeChatMessage, defaultRecvTimeout)
			if err != nil {
				return err
			}
			msg, err := decodePayload[protocol.ChatMessage](env)
			if err != nil {
				return err
			}
			if msg.SenderName != args[2] || msg.Text != args[3] {
				return fmt.Errorf("client %q expected chat sender=%q text=%q, got %+v", cname, args[2], args[3], msg)
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe (\d+) eventos mob\.respawn com X (\d+) e Y positivo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		count, _ := strconv.Atoi(args[1])
		wantX, _ := strconv.ParseFloat(args[2], 64)
		for i := 0; i < count; i++ {
			env, err := cl.ExpectType(protocol.TypeMobRespawn, defaultRecvTimeout)
			if err != nil {
				return err
			}
			sp, err := decodePayload[protocol.MobRespawn](env)
			if err != nil {
				return err
			}
			if sp.X != wantX || sp.Y <= 0 {
				return fmt.Errorf("mob.respawn[%d] invalid coords (wk3r X=0 bug?): %+v", i, sp)
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe (\d+) eventos mob\.die`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		count, _ := strconv.Atoi(args[1])
		for i := 0; i < count; i++ {
			if _, err := cl.ExpectType(protocol.TypeMobDie, defaultRecvTimeout); err != nil {
				return err
			}
		}
		return nil
	})

	// --- Canonical Formulas, Level Up & EXP 1x Delta Curve ---
	r.Step(`a criacao das classes canonicas inicializa stats, MaxHP, MaxMP e MaxExp exatos:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		cl, err := ctx.Client("heroi")
		if err != nil {
			return err
		}
		for _, row := range table.Maps() {
			slot, _ := strconv.Atoi(row["slot"])
			name := row["nome"]
			classID, _ := strconv.Atoi(row["classe"])
			if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{
				Slot: slot, Name: name, ClassID: classID, Gender: 1,
			}); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
			if err != nil {
				return err
			}
			res, err := decodePayload[protocol.CharCreatedResp](env)
			if err != nil || !res.OK || res.Character == nil {
				return fmt.Errorf("create class %d (%s) failed: %+v err=%v", classID, name, res, err)
			}
			wantStats := data.BaseStatsForClass(classID)
			wantDerived := data.CalculateDerivedStats(classID, 1, wantStats, nil, nil)
			wantMaxExp := int(data.ExpForNextLevel(1))
			ch := res.Character
			if ch.Stats != wantStats || ch.MaxHP != wantDerived.MaxHP || ch.MaxMP != wantDerived.MaxMP || ch.MaxExp != wantMaxExp {
				return fmt.Errorf("class %d canonical mismatch: got stats=%+v hp=%d mp=%d maxExp=%d; want stats=%+v hp=%d mp=%d maxExp=%d",
					classID, ch.Stats, ch.MaxHP, ch.MaxMP, ch.MaxExp, wantStats, wantDerived.MaxHP, wantDerived.MaxMP, wantMaxExp)
			}
		}
		return nil
	})

	r.Step(`o personagem "([^"]+)" sofre (\d+) de dano no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		dmg, _ := strconv.Atoi(args[1])
		mapID, _ := strconv.Atoi(args[2])
		igid := ctx.snapshots[args[0]].Self.InGameID
		ctx.w.Room(mapID).ApplyPlayerDamage(igid, dmg)
		ctx.w.Room(mapID).Do(func() {})
		return nil
	})

	r.Step(`o personagem "([^"]+)" recebe (\d+) de EXP autoritativo no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		expAmt, _ := strconv.Atoi(args[1])
		mapID, _ := strconv.Atoi(args[2])
		igid := ctx.snapshots[args[0]].Self.InGameID
		ctx.w.Room(mapID).GrantExp(igid, expAmt)
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout)
		if err != nil {
			return err
		}
		pe, err := decodePayload[protocol.PlayerExp](env)
		if err != nil {
			return err
		}
		ctx.lastExp[args[0]] = pe
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe player\.exp no nivel (\d+) com exp (\d+), max_exp (\d+) e leveled_up (verdadeiro|falso)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		pe, ok := ctx.lastExp[args[0]]
		if !ok {
			return fmt.Errorf("no player.exp recorded for %q", args[0])
		}
		wantLv, _ := strconv.Atoi(args[1])
		wantExp, _ := strconv.Atoi(args[2])
		wantMax, _ := strconv.Atoi(args[3])
		wantUp := args[4] == "verdadeiro"
		if pe.Level != wantLv || pe.Exp != wantExp || pe.MaxExp != wantMax || pe.LeveledUp != wantUp {
			return fmt.Errorf("player.exp mismatch: got %+v, want lv=%d exp=%d/%d up=%v", pe, wantLv, wantExp, wantMax, wantUp)
		}
		return nil
	})

	r.Step(`o personagem "([^"]+)" no mapa (\d+) possui (\d+) bonus_stats, (\d+) skill_points e HP e MP em 100%`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		wantBonus, _ := strconv.Atoi(args[2])
		wantSP, _ := strconv.Atoi(args[3])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player %q not in map %d", args[0], mapID)
		}
		if info.Char.BonusStats != wantBonus || info.Char.SkillPoints != wantSP ||
			info.Char.HP != info.Char.MaxHP || info.Char.MP != info.Char.MaxMP {
			return fmt.Errorf("state mismatch: bonus=%d sp=%d hp=%d/%d mp=%d/%d",
				info.Char.BonusStats, info.Char.SkillPoints, info.Char.HP, info.Char.MaxHP, info.Char.MP, info.Char.MaxMP)
		}
		return nil
	})

	r.Step(`ao matar Espantalho Lv 1 a curva EXP 1x por delta entrega exatamente:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		cl, err := ctx.Client("heroi")
		if err != nil {
			return err
		}
		room301 := ctx.w.Room(301)
		igid := ctx.snapshots["heroi"].Self.InGameID

		findAliveScarecrow := func() (int, error) {
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				for _, n := range room301.NPCsSnapshot() {
					if n.NpcID == 20 && n.IsHostile && n.Alive {
						return n.ObjectID, nil
					}
				}
				time.Sleep(25 * time.Millisecond)
			}
			return 0, fmt.Errorf("no alive Scarecrow found on map 301")
		}

		for _, row := range table.Maps() {
			targetLv, _ := strconv.Atoi(row["nivel_jogador"])
			wantExp, _ := strconv.Atoi(row["exp_esperada"])

			curInfo, ok := room301.PlayerSnapshot(igid)
			if !ok {
				return fmt.Errorf("player snapshot missing on map 301")
			}
			if curInfo.Char.Level < targetLv {
				need := int(data.ExpRequiredForLevel(targetLv) - (data.ExpRequiredForLevel(curInfo.Char.Level) + int64(curInfo.Char.Exp)))
				room301.GrantExp(igid, need)
				if _, err := cl.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout); err != nil {
					return err
				}
			}

			oid, err := findAliveScarecrow()
			if err != nil {
				return err
			}
			for hit := 0; hit < 6; hit++ {
				if _, err := cl.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: oid}); err != nil {
					return err
				}
				dmgEnv, err := cl.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
				if err != nil {
					return err
				}
				dmg, err := decodePayload[protocol.MobDamaged](dmgEnv)
				if err != nil {
					return err
				}
				if dmg.HP == 0 {
					break
				}
			}
			if _, err := cl.ExpectType(protocol.TypeMobDie, defaultRecvTimeout); err != nil {
				return err
			}
			expEnv, err := cl.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout)
			if err != nil {
				return err
			}
			pe, err := decodePayload[protocol.PlayerExp](expEnv)
			if err != nil {
				return err
			}
			if pe.Gained != wantExp {
				return fmt.Errorf("at player Lv %d vs Lv 1 mob: expected %d EXP, got %d", targetLv, wantExp, pe.Gained)
			}
		}
		return nil
	})

	// --- Regen & Buff TTL ---
	r.Step(`registro o relogio base e o HP inicial de "([^"]+)" no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player %q not in map %d", args[0], mapID)
		}
		ctx.baseTime = time.Now()
		ctx.baseHP = info.Char.HP
		ctx.baseMaxHP = info.Char.MaxHP
		hpAmt, _, standHPInt, standMPInt := data.CalcRegen(info.Char.Level, info.Derived.EffectiveStats.Vit, info.Derived.EffectiveStats.Wis, false)
		_, _, restHPInt, restMPInt := data.CalcRegen(info.Char.Level, info.Derived.EffectiveStats.Vit, info.Derived.EffectiveStats.Wis, true)
		if standHPInt != 25*time.Second || standMPInt != 30*time.Second || restHPInt != 5*time.Second || restMPInt != 8*time.Second {
			return fmt.Errorf("unexpected canonical regen intervals: stand=%v/%v rest=%v/%v", standHPInt, standMPInt, restHPInt, restMPInt)
		}
		ctx.hpRegenAmt = hpAmt
		return nil
	})

	r.Step(`avanco o tick deterministico do mapa (\d+) em (\d+)s`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		sec, _ := strconv.Atoi(args[1])
		ctx.w.Room(mapID).TickAt(ctx.baseTime.Add(time.Duration(sec) * time.Second))
		return nil
	})

	r.Step(`o HP de "([^"]+)" no mapa (\d+) continua igual ao HP inicial`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		if info.Char.HP != ctx.baseHP {
			return fmt.Errorf("expected HP unchanged at %d, got %d", ctx.baseHP, info.Char.HP)
		}
		return nil
	})

	r.Step(`o HP de "([^"]+)" no mapa (\d+) aumentou exatamente um tick de regen`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		want := ctx.baseHP + ctx.hpRegenAmt
		if want > info.Char.MaxHP {
			want = info.Char.MaxHP
		}
		if info.Char.HP != want {
			return fmt.Errorf("expected HP=%d after standing regen (+%d), got %d", want, ctx.hpRegenAmt, info.Char.HP)
		}
		ctx.hpAfter1 = info.Char.HP
		return nil
	})

	r.Step(`aplico o buff Rest SID 41 em "([^"]+)" no mapa (\d+) em (\d+)s`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		sec, _ := strconv.Atoi(args[2])
		igid := ctx.snapshots[args[0]].Self.InGameID
		if !ctx.w.Room(mapID).ApplyBuff(igid, world.ActiveBuff{
			SkillID:   data.RestBuffSkillID,
			Name:      "Rest",
			AppliedAt: ctx.baseTime.Add(time.Duration(sec) * time.Second),
		}) {
			return fmt.Errorf("failed to apply Rest buff")
		}
		return nil
	})

	r.Step(`o HP de "([^"]+)" no mapa (\d+) aumentou mais um tick de regen acelerado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		want := ctx.hpAfter1 + ctx.hpRegenAmt
		if want > info.Char.MaxHP {
			want = info.Char.MaxHP
		}
		if info.Char.HP != want {
			return fmt.Errorf("expected resting HP=%d, got %d", want, info.Char.HP)
		}
		return nil
	})

	r.Step(`o buff Rest SID 41 de "([^"]+)" no mapa (\d+) foi interrompido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		for _, b := range info.Buffs {
			if b.SkillID == data.RestBuffSkillID {
				return fmt.Errorf("expected Rest buff interrupted, still active: %+v", info.Buffs)
			}
		}
		return nil
	})

	r.Step(`aplico um buff temporario VitalityBoost de (\d+) MaxHP por (\d+)ms em "([^"]+)" no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		bonusHP, _ := strconv.Atoi(args[0])
		ttlMs, _ := strconv.Atoi(args[1])
		mapID, _ := strconv.Atoi(args[3])
		igid := ctx.snapshots[args[2]].Self.InGameID
		infoBefore, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		ctx.baseMaxHP = infoBefore.Char.MaxHP
		ctx.buffBaseT = time.Now()
		if !ctx.w.Room(mapID).ApplyBuff(igid, world.ActiveBuff{
			SkillID:   999,
			Name:      "VitalityBoost",
			Bonus:     data.BuffBonus{MaxHP: bonusHP},
			AppliedAt: ctx.buffBaseT,
			ExpiresAt: ctx.buffBaseT.Add(time.Duration(ttlMs) * time.Millisecond),
		}) {
			return fmt.Errorf("failed to apply VitalityBoost")
		}
		return nil
	})

	r.Step(`o MaxHP de "([^"]+)" no mapa (\d+) aumentou em (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		delta, _ := strconv.Atoi(args[2])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		if info.Char.MaxHP != ctx.baseMaxHP+delta {
			return fmt.Errorf("expected MaxHP=%d, got %d", ctx.baseMaxHP+delta, info.Char.MaxHP)
		}
		return nil
	})

	r.Step(`avanco o tick deterministico do mapa (\d+) em (\d+)ms apos o buff temporario`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		ms, _ := strconv.Atoi(args[1])
		ctx.w.Room(mapID).TickAt(ctx.buffBaseT.Add(time.Duration(ms) * time.Millisecond))
		return nil
	})

	r.Step(`o buff temporario de "([^"]+)" no mapa (\d+) expirou e o MaxHP voltou ao valor base`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		info, ok := ctx.w.Room(mapID).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player missing")
		}
		if info.Char.MaxHP != ctx.baseMaxHP || len(info.Buffs) != 0 {
			return fmt.Errorf("expected buff expired & MaxHP=%d, got MaxHP=%d buffs=%+v", ctx.baseMaxHP, info.Char.MaxHP, info.Buffs)
		}
		return nil
	})

	// --- Death, Revive & Mob Target Reset ---
	r.Step(`tentar reviver "([^"]+)" enquanto vivo falha com ErrPlayerNotDead`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		igid := ctx.snapshots[args[0]].Self.InGameID
		_, _, _, err := ctx.w.RevivePlayer(igid)
		if !errors.Is(err, world.ErrPlayerNotDead) {
			return fmt.Errorf("expected ErrPlayerNotDead, got %v", err)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe um aviso de morte`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout)
		return err
	})

	r.Step(`o servidor executa RevivePlayer para "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		igid := ctx.snapshots[args[0]].Self.InGameID
		m, x, y, err := ctx.w.RevivePlayer(igid)
		if err != nil {
			return fmt.Errorf("RevivePlayer failed: %w", err)
		}
		ctx.lastRevMap, ctx.lastRevX, ctx.lastRevY = m, x, y
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		return err
	})

	r.Step(`"([^"]+)" revive no mapa (\d+) com HP e MP em 100% e coordenadas positivas`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantMap, _ := strconv.Atoi(args[1])
		igid := ctx.snapshots[args[0]].Self.InGameID
		if ctx.lastRevMap != wantMap || ctx.lastRevX <= 0 || ctx.lastRevY <= 0 {
			return fmt.Errorf("expected revive on map %d with positive coords, got map=%d (%.0f,%.0f)",
				wantMap, ctx.lastRevMap, ctx.lastRevX, ctx.lastRevY)
		}
		info, ok := ctx.w.Room(wantMap).PlayerSnapshot(igid)
		if !ok || info.Dead || info.Char.HP != info.Char.MaxHP || info.Char.MP != info.Char.MaxMP {
			return fmt.Errorf("expected alive 100%% HP/MP after revive, got ok=%v dead=%v hp=%d/%d mp=%d/%d",
				ok, info.Dead, info.Char.HP, info.Char.MaxHP, info.Char.MP, info.Char.MaxMP)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" ataca um Espantalho no mapa (\d+) uma vez`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		mapID, _ := strconv.Atoi(args[1])
		oid := 0
		for _, n := range ctx.w.Room(mapID).NPCsSnapshot() {
			if n.NpcID == 20 && n.IsHostile && n.Alive {
				oid = n.ObjectID
				break
			}
		}
		if oid == 0 {
			return fmt.Errorf("no alive Scarecrow found on map %d", mapID)
		}
		ctx.mobOID = oid
		if _, err := cl.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: oid}); err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
		return err
	})

	r.Step(`o Espantalho atacado tem "([^"]+)" como Target`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantIGID := ctx.snapshots[args[0]].Self.InGameID
		for _, n := range ctx.w.Room(301).NPCsSnapshot() {
			if n.ObjectID == ctx.mobOID {
				if n.TargetInGameID != wantIGID {
					return fmt.Errorf("expected Scarecrow oid=%d Target=%d, got %d", ctx.mobOID, wantIGID, n.TargetInGameID)
				}
				return nil
			}
		}
		return fmt.Errorf("Scarecrow oid=%d not found", ctx.mobOID)
	})

	r.Step(`o Target do Espantalho atacado foi limpo para 0`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		for _, n := range ctx.w.Room(301).NPCsSnapshot() {
			if n.ObjectID == ctx.mobOID {
				if n.TargetInGameID != 0 {
					return fmt.Errorf("expected Scarecrow Target cleared to 0, got %d", n.TargetInGameID)
				}
				return nil
			}
		}
		return fmt.Errorf("Scarecrow oid=%d not found", ctx.mobOID)
	})

	r.Step(`o cliente "([^"]+)" mata o Espantalho atacado e aguarda respawn`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		for hit := 0; hit < 6; hit++ {
			if _, err := cl.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: ctx.mobOID}); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
			if err != nil {
				return err
			}
			dmg, err := decodePayload[protocol.MobDamaged](env)
			if err != nil {
				return err
			}
			if dmg.HP == 0 {
				break
			}
		}
		if _, err := cl.ExpectType(protocol.TypeMobDie, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout); err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypeMobRespawn, defaultRecvTimeout)
		return err
	})

	r.Step(`o Espantalho renasce ancorado em foothold com X positivo, Y (\d+) e Target 0`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantY, _ := strconv.ParseFloat(args[0], 64)
		for _, n := range ctx.w.Room(301).NPCsSnapshot() {
			if n.ObjectID == ctx.mobOID {
				if !n.Alive || n.X <= 0 || n.Y != wantY || n.X != n.SpawnX || n.Y != n.SpawnY || n.TargetInGameID != 0 {
					return fmt.Errorf("invalid respawned Scarecrow state: %+v", n)
				}
				return nil
			}
		}
		return fmt.Errorf("Scarecrow oid=%d not found", ctx.mobOID)
	})

	// --- Ground Drops TTRO / Distance / Atomic / TTL ---
	r.Step(`o servidor spawna drop do item (\d+) quantidade (\d+) em X (\d+) e Y (\d+) pertencente a "([^"]+)" no instante t0`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		itemID, _ := strconv.Atoi(args[0])
		amount, _ := strconv.Atoi(args[1])
		x, _ := strconv.ParseFloat(args[2], 64)
		y, _ := strconv.ParseFloat(args[3], 64)
		ownerID := ctx.snapshots[args[4]].Self.InGameID
		if ctx.baseTime.IsZero() {
			ctx.baseTime = time.Now()
		}
		d, err := ctx.w.Room(300).SpawnDrop(itemID, amount, x, y, ownerID, ctx.baseTime)
		if err != nil {
			return fmt.Errorf("SpawnDrop failed: %w", err)
		}
		if d.TTROUntil.Sub(d.DroppedAt) != world.DropTTRO || d.ExpiresAt.Sub(d.DroppedAt) != world.DropTTL {
			return fmt.Errorf("unexpected drop TTRO/TTL: %+v", d)
		}
		ctx.lastDrop = d
		return nil
	})

	r.Step(`"([^"]+)" nao pode coletar o drop em t0\+(\d+)s por (ErrDropOwnedByOther|ErrDropTooFar|ErrDropNotFound)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		igid := ctx.snapshots[args[0]].Self.InGameID
		sec, _ := strconv.Atoi(args[1])
		_, err := ctx.w.Room(300).PickupDrop(igid, ctx.lastDrop.ObjectID, ctx.baseTime.Add(time.Duration(sec)*time.Second))
		var want error
		switch args[2] {
		case "ErrDropOwnedByOther":
			want = world.ErrDropOwnedByOther
		case "ErrDropTooFar":
			want = world.ErrDropTooFar
		case "ErrDropNotFound":
			want = world.ErrDropNotFound
		}
		if !errors.Is(err, want) {
			return fmt.Errorf("expected %v, got %v", want, err)
		}
		return nil
	})

	r.Step(`"([^"]+)" coleta o drop em t0\+(\d+)s`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		igid := ctx.snapshots[args[0]].Self.InGameID
		sec, _ := strconv.Atoi(args[1])
		stack, err := ctx.w.Room(300).PickupDrop(igid, ctx.lastDrop.ObjectID, ctx.baseTime.Add(time.Duration(sec)*time.Second))
		if err != nil {
			return fmt.Errorf("PickupDrop failed: %w", err)
		}
		ctx.lastPickup = stack
		return nil
	})

	r.Step(`a coleta retorna item (\d+) quantidade (\d+) e o inventario de "([^"]+)" contem item (\d+) quantidade (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantID, _ := strconv.Atoi(args[0])
		wantAmt, _ := strconv.Atoi(args[1])
		invID, _ := strconv.Atoi(args[3])
		invAmt, _ := strconv.Atoi(args[4])
		if ctx.lastPickup.ItemID != wantID || ctx.lastPickup.Amount != wantAmt {
			return fmt.Errorf("pickup stack mismatch: got %+v, want %d x%d", ctx.lastPickup, wantID, wantAmt)
		}
		igid := ctx.snapshots[args[2]].Self.InGameID
		info, ok := ctx.w.Room(300).PlayerSnapshot(igid)
		if !ok {
			return fmt.Errorf("player %q missing", args[2])
		}
		for _, it := range info.Char.Inventory {
			if it.ItemID == invID && it.Amount == invAmt {
				return nil
			}
		}
		return fmt.Errorf("expected item %d x%d in inventory of %q, got %+v", invID, invAmt, args[2], info.Char.Inventory)
	})

	r.Step(`tentar coletar o mesmo drop novamente em t0\+(\d+)s falha com ErrDropNotFound`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		sec, _ := strconv.Atoi(args[0])
		igid := ctx.snapshots["outro"].Self.InGameID
		_, err := ctx.w.Room(300).PickupDrop(igid, ctx.lastDrop.ObjectID, ctx.baseTime.Add(time.Duration(sec)*time.Second))
		if !errors.Is(err, world.ErrDropNotFound) {
			return fmt.Errorf("expected ErrDropNotFound on duplicate pickup, got %v", err)
		}
		return nil
	})

	r.Step(`avanco o tick deterministico do mapa (\d+) para t0\+(\d+)s`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		sec, _ := strconv.Atoi(args[1])
		ctx.w.Room(mapID).TickAt(ctx.baseTime.Add(time.Duration(sec) * time.Second))
		return nil
	})

	r.Step(`o mapa (\d+) (?:ainda )?possui (\d+) drops? no chao`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[0])
		want, _ := strconv.Atoi(args[1])
		got := len(ctx.w.Room(mapID).DropsSnapshot())
		if got != want {
			return fmt.Errorf("expected %d drops on map %d, got %d", want, mapID, got)
		}
		return nil
	})
}

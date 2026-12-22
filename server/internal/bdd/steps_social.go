package bdd

import (
	"fmt"
	"time"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func registerSocialSteps(r *Registry) {
	// --- Scenario 06.1: Whisper cross-channel + offline error + blocklist ---
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao online em mapas diferentes`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "alice", "AliceSocial", 1, 300, nil); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "bob", "BobSocial", 2, 301, nil); err != nil {
			return err
		}
		return nil
	})

	r.Step(`"([^"]+)" envia chat\.whisper para "([^"]+)" com texto "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		targetChar := ctx.snapshots[args[1]].Self.Name
		if _, err := clA.Send(protocol.TypeChatWhisper, protocol.ChatWhisper{
			ToName:  targetChar,
			Message: args[2],
		}); err != nil {
			return err
		}
		aEnv, err := clA.ExpectType(protocol.TypeChatWhisper, defaultRecvTimeout)
		if err != nil {
			return err
		}
		aResp, _ := decodePayload[protocol.ChatWhisper](aEnv)
		ctx.lastWhisper[args[0]] = aResp

		bEnv, err := clB.ExpectType(protocol.TypeChatWhisper, defaultRecvTimeout)
		if err != nil {
			return err
		}
		bResp, _ := decodePayload[protocol.ChatWhisper](bEnv)
		ctx.lastWhisper[args[1]] = bResp
		return nil
	})

	r.Step(`"([^"]+)" recebe a mensagem privada com remetente "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		got := ctx.lastWhisper[args[0]]
		wantFrom := ctx.snapshots[args[1]].Self.Name
		if got.FromName != wantFrom || got.Message == "" {
			return fmt.Errorf("expected whisper from %q, got %+v", wantFrom, got)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia chat\.whisper para "([^"]+)"$`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		targetName := args[1]
		if snap, ok := ctx.snapshots[args[1]]; ok {
			targetName = snap.Self.Name
		}
		if _, err := clA.Send(protocol.TypeChatWhisper, protocol.ChatWhisper{
			ToName:  targetName,
			Message: "Alo teste",
		}); err != nil {
			return err
		}
		aEnv, err := clA.ExpectType(protocol.TypeChatWhisper, defaultRecvTimeout)
		if err != nil {
			return err
		}
		aResp, _ := decodePayload[protocol.ChatWhisper](aEnv)
		ctx.lastWhisper[args[0]] = aResp
		return nil
	})

	r.Step(`"([^"]+)" recebe erro real informando que o destinatario esta offline`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		got := ctx.lastWhisper[args[0]]
		if got.OK == nil || *got.OK || got.Error == "" {
			return fmt.Errorf("expected explicit offline whisper error, got %+v", got)
		}
		return nil
	})

	r.Step(`"([^"]+)" bloqueia "([^"]+)" via friend\.block`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clB, _ := ctx.Client(args[0])
		targetCharID := ctx.snapshots[args[1]].Self.CharID
		if _, err := clB.Send(protocol.TypeFriendBlock, protocol.FriendBlockReq{
			TargetCharID: targetCharID,
			Blocked:      true,
		}); err != nil {
			return err
		}
		env, err := clB.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stResp, _ := decodePayload[protocol.FriendStateResp](env)
		if !stResp.OK {
			return fmt.Errorf("friend.block failed: %+v", stResp)
		}
		return nil
	})

	r.Step(`"([^"]+)" nao recebe a mensagem bloqueada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		gotA := ctx.lastWhisper["alice"]
		if gotA.OK == nil || *gotA.OK || gotA.Error == "" {
			return fmt.Errorf("expected blocked whisper error to sender, got %+v", gotA)
		}
		clB, _ := ctx.Client(args[0])
		return clB.AssertNoType(protocol.TypeChatWhisper, 120*time.Millisecond)
	})

	// --- Scenario 06.2: Party max 4, leader rotation on leave, HP/MP sync ---
	r.Step(`existem 5 clientes online no mesmo canal`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		names := []struct{ alias, user, char string }{
			{"p1", "alice", "PartyOne"},
			{"p2", "bob", "PartyTwo"},
			{"p3", "carol", "PartyThree"},
			{"p4", "dave", "PartyFour"},
			{"p5", "eve", "PartyFive"},
		}
		for _, n := range names {
			if err := ctx.loginSeededAndEnter(n.alias, n.user, n.char, 1, 300, nil); err != nil {
				return err
			}
		}
		for _, n := range names {
			cl, _ := ctx.Client(n.alias)
			cl.Drain()
		}
		return nil
	})

	r.Step(`o lider convida e forma uma party com 4 membros`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		for _, target := range []string{"p2", "p3", "p4"} {
			clT, _ := ctx.Client(target)
			targetName := ctx.snapshots[target].Self.Name
			if _, err := cl1.Send(protocol.TypePartyInvite, protocol.PartyInviteReq{TargetName: targetName}); err != nil {
				return err
			}
			if _, err := cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout); err != nil {
				return err
			}
			invEnv, err := clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			if err != nil {
				return err
			}
			inv, _ := decodePayload[protocol.PartyStateResp](invEnv)
			if !inv.OK || inv.PendingInvite == nil {
				return fmt.Errorf("expected party invite for %s, got %+v", target, inv)
			}
			if _, err := clT.Send(protocol.TypePartyRespond, protocol.PartyRespondReq{
				PartyID:       inv.PendingInvite.PartyID,
				InviterCharID: inv.PendingInvite.InviterCharID,
				Accept:        true,
			}); err != nil {
				return err
			}
			joinEnv, err := clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			if err != nil {
				return err
			}
			joined, _ := decodePayload[protocol.PartyStateResp](joinEnv)
			if !joined.OK || joined.PartyID <= 0 {
				return fmt.Errorf("join party failed for %s: %+v", target, joined)
			}
			ctx.lastPartyState["party"] = joined
		}
		if len(ctx.lastPartyState["party"].Members) != 4 {
			return fmt.Errorf("expected 4 members, got %d", len(ctx.lastPartyState["party"].Members))
		}
		for _, a := range []string{"p1", "p2", "p3", "p4", "p5"} {
			cl, _ := ctx.Client(a)
			cl.Drain()
		}
		return nil
	})

	r.Step(`tenta convidar o 5o jogador via party\.invite`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		if _, err := cl1.Send(protocol.TypePartyInvite, protocol.PartyInviteReq{TargetName: ctx.snapshots["p5"].Self.Name}); err != nil {
			return err
		}
		env, err := cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.PartyStateResp](env)
		ctx.lastPartyState["p1_5th"] = resp
		return nil
	})

	r.Step(`o servidor rejeita porque a party atingiu o limite maximo de 4 membros`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastPartyState["p1_5th"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected 5th party invite rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`o lider sai da party via party\.leave`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		cl2, _ := ctx.Client("p2")
		cl2.Drain()
		if _, err := cl1.Send(protocol.TypePartyLeave, protocol.PartyLeaveReq{}); err != nil {
			return err
		}
		l1Env, err := cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		l1, _ := decodePayload[protocol.PartyStateResp](l1Env)
		ctx.lastPartyState["p1_left"] = l1

		l2Env, err := cl2.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		l2, _ := decodePayload[protocol.PartyStateResp](l2Env)
		ctx.lastPartyState["p2_after_leave"] = l2
		return nil
	})

	r.Step(`a party nao e dissolvida e a lideranca rotaciona para o proximo membro`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		l1 := ctx.lastPartyState["p1_left"]
		l2 := ctx.lastPartyState["p2_after_leave"]
		if !l1.OK || l1.PartyID != 0 {
			return fmt.Errorf("expected leader left cleanly, got %+v", l1)
		}
		if !l2.OK || l2.PartyID <= 0 || len(l2.Members) != 3 || l2.LeaderCharID != ctx.snapshots["p2"].Self.CharID {
			return fmt.Errorf("expected 3-member party with leader rotated to p2 (%d), got %+v", ctx.snapshots["p2"].Self.CharID, l2)
		}
		return nil
	})

	r.Step(`um membro sofre dano`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl3, _ := ctx.Client("p3")
		cl3.Drain()
		p2IGID := ctx.snapshots["p2"].Self.InGameID
		hpAfter, _ := ctx.w.Room(300).ApplyPlayerDamage(p2IGID, 25)
		ctx.savedInt["p2_hp_after_dmg"] = hpAfter
		env, err := cl3.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		st, _ := decodePayload[protocol.PartyStateResp](env)
		ctx.lastPartyState["p3_vitals"] = st
		return nil
	})

	r.Step(`os colegas de party recebem atualizacao sincronizada de HP e MP em party\.state`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		st := ctx.lastPartyState["p3_vitals"]
		p2CharID := ctx.snapshots["p2"].Self.CharID
		wantHP := ctx.savedInt["p2_hp_after_dmg"]
		for _, m := range st.Members {
			if m.CharID == p2CharID {
				if m.HP != wantHP {
					return fmt.Errorf("expected synced p2 HP=%d in party.state, got %d", wantHP, m.HP)
				}
				return nil
			}
		}
		return fmt.Errorf("p2 not found in party.state members: %+v", st.Members)
	})

	// --- Scenario 06.3: Party EXP split 1x by individual delta + multi-map guard + DropsMethod ---
	r.Step(`uma party de 2 jogadores esta no mapa 301 e um 3o colega esta no mapa 300`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		// p1 (Lv 1, map 301), p2 (Lv 10, map 301), p3 (Lv 1, map 300).
		if err := ctx.loginSeededAndEnter("p1", "alice", "SplitLeader", 1, 301, func(ch *store.Character) {
			ch.Level = 1
			ch.Exp = 0
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter("p2", "bob", "SplitHighLv", 2, 301, func(ch *store.Character) {
			ch.Level = 10
			ch.Exp = 0
		}); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter("p3", "carol", "SplitOtherMap", 3, 300, func(ch *store.Character) {
			ch.Level = 1
			ch.Exp = 0
		}); err != nil {
			return err
		}

		// Form 3-member party (p1 leader + p2 + p3).
		cl1, _ := ctx.Client("p1")
		for _, target := range []string{"p2", "p3"} {
			clT, _ := ctx.Client(target)
			_, _ = cl1.Send(protocol.TypePartyInvite, protocol.PartyInviteReq{TargetName: ctx.snapshots[target].Self.Name})
			_, _ = cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			invEnv, err := clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			if err != nil {
				return err
			}
			inv, _ := decodePayload[protocol.PartyStateResp](invEnv)
			_, _ = clT.Send(protocol.TypePartyRespond, protocol.PartyRespondReq{
				PartyID: inv.PendingInvite.PartyID, InviterCharID: inv.PendingInvite.InviterCharID, Accept: true,
			})
			_, _ = clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		}
		for _, a := range []string{"p1", "p2", "p3"} {
			cl, _ := ctx.Client(a)
			cl.Drain()
		}
		return nil
	})

	r.Step(`o lider mata um mob no mapa 301 com DropsMethod configurado como RoundRobin`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		cl2, _ := ctx.Client("p2")
		cl3, _ := ctx.Client("p3")
		if _, err := cl1.Send(protocol.TypePartyLootMode, protocol.PartyLootModeReq{
			DropsMethod:   protocol.LootModeRoundRobin,
			PaymentMethod: protocol.PaymentModeSplit,
		}); err != nil {
			return err
		}
		if _, err := cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl2.ExpectType(protocol.TypePartyState, defaultRecvTimeout); err != nil {
			return err
		}
		cl1.Drain()
		cl2.Drain()
		cl3.Drain()

		// Find an alive Scarecrow (Lv 1, base Exp 10) on Map 301 and kill it via real WS mob.damage!
		room301 := ctx.w.Room(301)
		oid := 0
		for _, n := range room301.NPCsSnapshot() {
			if n.NpcID == 20 && n.IsHostile && n.Alive {
				oid = n.ObjectID
				break
			}
		}
		if oid == 0 {
			return fmt.Errorf("no alive Scarecrow found on map 301")
		}
		for hit := 0; hit < 6; hit++ {
			if _, err := cl1.Send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: oid}); err != nil {
				return err
			}
			dmgEnv, err := cl1.ExpectType(protocol.TypeMobDamaged, defaultRecvTimeout)
			if err != nil {
				return err
			}
			dmg, _ := decodePayload[protocol.MobDamaged](dmgEnv)
			if dmg.HP == 0 {
				break
			}
		}
		if _, err := cl1.ExpectType(protocol.TypeMobDie, defaultRecvTimeout); err != nil {
			return err
		}
		exp1Env, err := cl1.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout)
		if err != nil {
			return err
		}
		exp2Env, err := cl2.ExpectType(protocol.TypePlayerExp, defaultRecvTimeout)
		if err != nil {
			return err
		}
		e1, _ := decodePayload[protocol.PlayerExp](exp1Env)
		e2, _ := decodePayload[protocol.PlayerExp](exp2Env)
		ctx.lastExp["p1"] = e1
		ctx.lastExp["p2"] = e2
		return nil
	})

	r.Step(`apenas os membros vivos no mapa 301 recebem EXP 1x calculado pelo delta individual`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		// Scarecrow: Lv 1, base Exp 10.
		// p1 (killer, Lv 1 vs Lv 1, delta=0): 100% + 20% = 12 EXP.
		// p2 (member, Lv 10 vs Lv 1, delta=+9 in [5..9]): 40% = 4 EXP.
		want1 := data.CalcPartyMobExp(1, 1, 1, 10, true)
		want2 := data.CalcPartyMobExp(1, 10, 1, 10, false)
		if ctx.lastExp["p1"].Gained != want1 {
			return fmt.Errorf("expected leader EXP=%d, got %d", want1, ctx.lastExp["p1"].Gained)
		}
		if ctx.lastExp["p2"].Gained != want2 {
			return fmt.Errorf("expected teammate individual-delta EXP=%d, got %d", want2, ctx.lastExp["p2"].Gained)
		}
		return nil
	})

	r.Step(`o colega no mapa 300 nao recebe EXP nem provoca erro`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl3, _ := ctx.Client("p3")
		if err := cl3.AssertNoType(protocol.TypePlayerExp, 120*time.Millisecond); err != nil {
			return err
		}
		info3, ok := ctx.w.Room(300).PlayerSnapshot(ctx.snapshots["p3"].Self.InGameID)
		if !ok || info3.Char.Exp != 0 {
			return fmt.Errorf("expected p3 on map 300 to stay at 0 EXP, got ok=%v exp=%d", ok, info3.Char.Exp)
		}
		return nil
	})

	r.Step(`o TTRO do drop respeita a regra DropsMethod da party`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		room301 := ctx.w.Room(301)
		p1ID := ctx.snapshots["p1"].Self.InGameID
		p2ID := ctx.snapshots["p2"].Self.InGameID
		// Move p1 and p2 close to drop coords (200, 671).
		cl1, _ := ctx.Client("p1")
		cl2, _ := ctx.Client("p2")
		_, _ = cl1.Send(protocol.TypePlayerMove, protocol.PlayerMove{InGameID: p1ID, X: 200, Y: 671})
		_, _ = cl2.Send(protocol.TypePlayerMove, protocol.PlayerMove{InGameID: p2ID, X: 205, Y: 671})
		time.Sleep(40 * time.Millisecond)

		now := time.Now()
		d1, err := room301.SpawnMobDrop(p1ID, 380, 1, 200, 671, now)
		if err != nil {
			return fmt.Errorf("SpawnMobDrop d1: %w", err)
		}
		d2, err := room301.SpawnMobDrop(p1ID, 380, 1, 200, 671, now)
		if err != nil {
			return fmt.Errorf("SpawnMobDrop d2: %w", err)
		}
		if d1.LootMode != protocol.LootModeRoundRobin || d1.OwnerInGameID == d2.OwnerInGameID {
			return fmt.Errorf("expected RoundRobin to rotate drop ownership between p1/p2, got d1=%+v d2=%+v", d1, d2)
		}
		// Non-owner MUST fail drop.pickup during TTRO; owner MUST succeed!
		nonOwnerClient := cl2
		ownerClient := cl1
		if d1.OwnerInGameID == p2ID {
			nonOwnerClient = cl1
			ownerClient = cl2
		}
		if _, err := nonOwnerClient.Send(protocol.TypeDropPickup, protocol.DropPickupReq{ObjectID: d1.ObjectID}); err != nil {
			return err
		}
		denyEnv, err := nonOwnerClient.ExpectType(protocol.TypeDropPickup, defaultRecvTimeout)
		if err != nil {
			return err
		}
		deny, _ := decodePayload[protocol.DropPickupResp](denyEnv)
		if deny.OK {
			return fmt.Errorf("expected non-owner RoundRobin pickup denied during TTRO, got %+v", deny)
		}
		if _, err := ownerClient.Send(protocol.TypeDropPickup, protocol.DropPickupReq{ObjectID: d1.ObjectID}); err != nil {
			return err
		}
		okEnv, err := ownerClient.ExpectType(protocol.TypeDropPickup, defaultRecvTimeout)
		if err != nil {
			return err
		}
		okPick, _ := decodePayload[protocol.DropPickupResp](okEnv)
		if !okPick.OK {
			return fmt.Errorf("expected assigned RoundRobin owner pickup OK, got %+v", okPick)
		}
		return nil
	})

	// --- Scenario 06.4: Party Forum monotonic ID + auto-expire ---
	r.Step(`um lider de party com 2 membros publica um anuncio via party\.forum_post`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		for _, p := range []struct{ alias, user, char string }{
			{"p1", "alice", "ForumLeader"},
			{"p2", "bob", "ForumMember2"},
			{"p3", "carol", "ForumMember3"},
			{"p4", "dave", "ForumMember4"},
		} {
			if err := ctx.loginSeededAndEnter(p.alias, p.user, p.char, 1, 300, nil); err != nil {
				return err
			}
		}
		cl1, _ := ctx.Client("p1")
		cl2, _ := ctx.Client("p2")
		_, _ = cl1.Send(protocol.TypePartyInvite, protocol.PartyInviteReq{TargetName: ctx.snapshots["p2"].Self.Name})
		_, _ = cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		invEnv, _ := cl2.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		inv, _ := decodePayload[protocol.PartyStateResp](invEnv)
		_, _ = cl2.Send(protocol.TypePartyRespond, protocol.PartyRespondReq{
			PartyID: inv.PendingInvite.PartyID, InviterCharID: inv.PendingInvite.InviterCharID, Accept: true,
		})
		_, _ = cl2.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		cl1.Drain()

		if _, err := cl1.Send(protocol.TypePartyForumPost, protocol.PartyForumPostReq{
			Action: "register", Title: "Grupo Elgale", MapID: 301, MinLevel: 1, MaxLevel: 20,
		}); err != nil {
			return err
		}
		env, err := cl1.ExpectType(protocol.TypePartyForumState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.PartyForumStateResp](env)
		ctx.lastForumState["p1"] = resp
		return nil
	})

	r.Step(`o anuncio recebe um ID monotonico positivo visivel em party\.forum_list`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		posted := ctx.lastForumState["p1"]
		if !posted.OK || len(posted.Listings) != 1 || posted.Listings[0].ListingID <= 0 {
			return fmt.Errorf("expected positive monotonic listing ID, got %+v", posted)
		}
		cl3, _ := ctx.Client("p3")
		if _, err := cl3.Send(protocol.TypePartyForumList, protocol.PartyForumListReq{MapID: 301}); err != nil {
			return err
		}
		listEnv, err := cl3.ExpectType(protocol.TypePartyForumState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		listed, _ := decodePayload[protocol.PartyForumStateResp](listEnv)
		if !listed.OK || len(listed.Listings) != 1 || listed.Listings[0].ListingID != posted.Listings[0].ListingID {
			return fmt.Errorf("expected listing visible in party.forum_list, got %+v", listed)
		}
		return nil
	})

	r.Step(`a party atinge 4 membros ou o lider desconecta`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		for _, target := range []string{"p3", "p4"} {
			clT, _ := ctx.Client(target)
			_, _ = cl1.Send(protocol.TypePartyInvite, protocol.PartyInviteReq{TargetName: ctx.snapshots[target].Self.Name})
			_, _ = cl1.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			invEnv, _ := clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
			inv, _ := decodePayload[protocol.PartyStateResp](invEnv)
			_, _ = clT.Send(protocol.TypePartyRespond, protocol.PartyRespondReq{
				PartyID: inv.PendingInvite.PartyID, InviterCharID: inv.PendingInvite.InviterCharID, Accept: true,
			})
			_, _ = clT.ExpectType(protocol.TypePartyState, defaultRecvTimeout)
		}
		return nil
	})

	r.Step(`o anuncio e removido automaticamente do Party Forum`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl1, _ := ctx.Client("p1")
		cl1.Drain()
		if _, err := cl1.Send(protocol.TypePartyForumList, protocol.PartyForumListReq{}); err != nil {
			return err
		}
		env, err := cl1.ExpectType(protocol.TypePartyForumState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.PartyForumStateResp](env)
		if !resp.OK || len(resp.Listings) != 0 {
			return fmt.Errorf("expected Party Forum listing auto-removed at 4 members, got %+v", resp)
		}
		return nil
	})

	// --- Scenario 06.5: Friends SQL mutual + online/offline sync ---
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao online$`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "alice", "FriendAlice", 1, 300, nil); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "bob", "FriendBob", 2, 300, nil); err != nil {
			return err
		}
		clA, _ := ctx.Client(args[0])
		clA.Drain()
		return nil
	})

	r.Step(`"([^"]+)" envia friend\.invite para "([^"]+)" e "([^"]+)" aceita via friend\.respond`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		if _, err := clA.Send(protocol.TypeFriendInvite, protocol.FriendInviteReq{TargetName: ctx.snapshots[args[1]].Self.Name}); err != nil {
			return err
		}
		_, _ = clA.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		invEnv, err := clB.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		inv, _ := decodePayload[protocol.FriendStateResp](invEnv)
		if !inv.OK || inv.PendingInvite == nil {
			return fmt.Errorf("expected friend invite on %s, got %+v", args[1], inv)
		}
		if _, err := clB.Send(protocol.TypeFriendRespond, protocol.FriendRespondReq{
			FromCharID: inv.PendingInvite.FromCharID,
			Accept:     true,
		}); err != nil {
			return err
		}
		bEnv, err := clB.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		aEnv, err := clA.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		bSt, _ := decodePayload[protocol.FriendStateResp](bEnv)
		aSt, _ := decodePayload[protocol.FriendStateResp](aEnv)
		ctx.lastFriendState[args[0]] = aSt
		ctx.lastFriendState[args[1]] = bSt
		return nil
	})

	r.Step(`a amizade bidirecional e persistida em character_friends`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		idA := ctx.snapshots["alice"].Self.CharID
		idB := ctx.snapshots["bob"].Self.CharID
		fA, err := ctx.st.ListFriends(idA)
		if err != nil {
			return err
		}
		fB, err := ctx.st.ListFriends(idB)
		if err != nil {
			return err
		}
		if len(fA) != 1 || fA[0] != idB || len(fB) != 1 || fB[0] != idA {
			return fmt.Errorf("expected mutual SQL friendship (%d<->%d), got fA=%v fB=%v", idA, idB, fA, fB)
		}
		return nil
	})

	r.Step(`"([^"]+)" desconecta e reconecta`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client("alice")
		ctx.DisconnectClient(args[0])
		offEnv, err := clA.ExpectType(protocol.TypeFriendStatus, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("alice did not receive offline friend.status: %w", err)
		}
		offNotif, _ := decodePayload[protocol.FriendStatusNotify](offEnv)

		// Reconnect Bob.
		if _, err := ctx.LoginCreateAndEnterOnChannel(args[0], "bob", "bob", ctx.snapshots[args[0]].Self.Name, 0, 2, 1); err != nil {
			return err
		}
		onEnv, err := clA.ExpectType(protocol.TypeFriendStatus, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("alice did not receive online friend.status: %w", err)
		}
		onNotif, _ := decodePayload[protocol.FriendStatusNotify](onEnv)
		ctx.lastFriendStatus["alice"] = []protocol.FriendStatusNotify{offNotif, onNotif}
		return nil
	})

	r.Step(`"([^"]+)" recebe notificacoes friend\.status de offline e online para "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		notifs := ctx.lastFriendStatus[args[0]]
		wantID := ctx.snapshots[args[1]].Self.CharID
		if len(notifs) != 2 || notifs[0].CharID != wantID || notifs[0].Online || notifs[1].CharID != wantID || !notifs[1].Online {
			return fmt.Errorf("expected offline then online friend.status for %d, got %+v", wantID, notifs)
		}
		return nil
	})

	r.Step(`"([^"]+)" remove "([^"]+)" via friend\.remove`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clB, _ := ctx.Client(args[1])
		clA.Drain()
		clB.Drain()
		if _, err := clA.Send(protocol.TypeFriendRemove, protocol.FriendRemoveReq{
			TargetCharID: ctx.snapshots[args[1]].Self.CharID,
		}); err != nil {
			return err
		}
		aEnv, err := clA.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		bEnv, err := clB.ExpectType(protocol.TypeFriendState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		aSt, _ := decodePayload[protocol.FriendStateResp](aEnv)
		bSt, _ := decodePayload[protocol.FriendStateResp](bEnv)
		ctx.lastFriendState[args[0]] = aSt
		ctx.lastFriendState[args[1]] = bSt
		return nil
	})

	r.Step(`ambos os lados da amizade sao removidos atomicamente do banco`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		idA := ctx.snapshots["alice"].Self.CharID
		idB := ctx.snapshots["bob"].Self.CharID
		fA, _ := ctx.st.ListFriends(idA)
		fB, _ := ctx.st.ListFriends(idB)
		if len(fA) != 0 || len(fB) != 0 || len(ctx.lastFriendState["alice"].Friends) != 0 || len(ctx.lastFriendState["bob"].Friends) != 0 {
			return fmt.Errorf("expected both sides removed from SQL & state, got fA=%v fB=%v", fA, fB)
		}
		return nil
	})

	// --- Scenario 06.6: Guild cross-channel + item 1675 + unique name + RBAC + disband ---
	r.Step(`o cliente "([^"]+)" possui o item 1675 \(Guild Union Stone\) e envia guild\.create "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "alice", "GuildFounder", 1, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    protocol.ItemIDGuildUnionStone,
				Container: store.ContainerEtc,
				Slot:      10,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypeGuildCreate, protocol.GuildCreateReq{
			Name: args[1], Notice: "Ordem classica!",
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.GuildStateResp](env)
		ctx.lastGuildState[args[0]] = resp
		return nil
	})

	r.Step(`o item 1675 e consumido, a guilda "([^"]+)" e persistida e "([^"]+)" recebe rank 5 \(Master\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		resp := ctx.lastGuildState[args[1]]
		if !resp.OK || resp.GuildID <= 0 || resp.Name != args[0] || len(resp.Members) != 1 || resp.Members[0].Rank != protocol.GuildRankMaster {
			return fmt.Errorf("guild.create mismatch: %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots[args[1]].Self.CharID)
		for _, it := range ch.Items {
			if it.ItemID == protocol.ItemIDGuildUnionStone {
				return fmt.Errorf("item 1675 was not consumed on guild.create!")
			}
		}
		ctx.savedInt64["guild_id"] = resp.GuildID
		return nil
	})

	r.Step(`outro jogador tenta criar guilda com nome "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter("membro", "bob", "GuildMemberB", 2, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    protocol.ItemIDGuildUnionStone,
				Container: store.ContainerEtc,
				Slot:      10,
				Count:     1,
			})
		}); err != nil {
			return err
		}
		clB, _ := ctx.Client("membro")
		if _, err := clB.Send(protocol.TypeGuildCreate, protocol.GuildCreateReq{Name: args[0]}); err != nil {
			return err
		}
		env, err := clB.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.GuildStateResp](env)
		ctx.lastGuildState["dup"] = resp
		return nil
	})

	r.Step(`o servidor rejeita por unicidade case-insensitive`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastGuildState["dup"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected duplicate case-insensitive guild name rejected, got %+v", resp)
		}
		return nil
	})

	r.Step(`um membro rank 1 tenta expulsar outro membro ou dissolver a guilda`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		clA, _ := ctx.Client("fundador")
		clB, _ := ctx.Client("membro")
		clA.Drain()
		clB.Drain()
		// Invite and join "membro" as rank 1 (Member).
		_, _ = clA.Send(protocol.TypeGuildInvite, protocol.GuildInviteReq{TargetName: ctx.snapshots["membro"].Self.Name})
		_, _ = clA.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		invEnv, err := clB.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		inv, _ := decodePayload[protocol.GuildStateResp](invEnv)
		_, _ = clB.Send(protocol.TypeGuildRespond, protocol.GuildRespondReq{GuildID: inv.PendingInvite.GuildID, Accept: true})
		_, _ = clB.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		_, _ = clA.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)

		// Rank 1 attempts expel AND disband -> both must fail RBAC!
		_, _ = clB.Send(protocol.TypeGuildExpel, protocol.GuildExpelReq{TargetCharID: ctx.snapshots["fundador"].Self.CharID})
		expEnv, err := clB.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		expResp, _ := decodePayload[protocol.GuildStateResp](expEnv)
		ctx.lastGuildState["rbac_expel"] = expResp

		_, _ = clB.Send(protocol.TypeGuildDisband, protocol.GuildDisbandReq{})
		disEnv, err := clB.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		disResp, _ := decodePayload[protocol.GuildStateResp](disEnv)
		ctx.lastGuildState["rbac_disband"] = disResp
		return nil
	})

	r.Step(`o servidor rejeita por falta de permissao RBAC`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if ctx.lastGuildState["rbac_expel"].OK || ctx.lastGuildState["rbac_disband"].OK {
			return fmt.Errorf("expected RBAC rejection for rank 1 expel/disband, got expel=%+v disband=%+v",
				ctx.lastGuildState["rbac_expel"], ctx.lastGuildState["rbac_disband"])
		}
		return nil
	})

	r.Step(`"([^"]+)" envia guild\.disband`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client(args[0])
		clA.Drain()
		if _, err := clA.Send(protocol.TypeGuildDisband, protocol.GuildDisbandReq{}); err != nil {
			return err
		}
		env, err := clA.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, _ := decodePayload[protocol.GuildStateResp](env)
		ctx.lastGuildState["disband"] = resp
		return nil
	})

	r.Step(`a guilda e removida da memoria e do SQL e nenhum membro retorna a ela apos relogin`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastGuildState["disband"]
		if !resp.OK || resp.Event != "disbanded" || resp.GuildID != 0 {
			return fmt.Errorf("expected guild disbanded, got %+v", resp)
		}
		if _, exists, _ := ctx.st.GetGuildByID(int(ctx.savedInt64["guild_id"])); exists {
			return fmt.Errorf("guild still exists in SQL after disband!")
		}
		// Relogin founder and confirm no guild membership returns.
		if err := ctx.seedCharacterAndReenter("fundador", nil); err != nil {
			return err
		}
		if _, has, _ := ctx.st.GetGuildByChar(ctx.snapshots["fundador"].Self.CharID); has {
			return fmt.Errorf("founder still attached to disbanded guild after relogin!")
		}
		return nil
	})

	// --- Scenario 06.7: Pets non-P2W ActivePet + auto-loot + satiety feed 3934 vs 4479 ---
	r.Step(`o cliente "([^"]+)" possui um pet valido de pets\.json e o item 3934 \(Pet Food\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter("obs_pet", "bob", "PetWatcher", 2, 300, nil); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[0], "alice", "PetTrainer", 1, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    protocol.ItemIDPetFood,
				Container: store.ContainerEtc,
				Slot:      10,
				Count:     2,
			})
		}); err != nil {
			return err
		}
		obs, _ := ctx.Client("obs_pet")
		_, _ = obs.ExpectType(protocol.TypePlayerAppear, defaultRecvTimeout)

		petUID, err := ctx.st.UpsertPet(store.StoredPet{
			CharID:    ctx.snapshots[args[0]].Self.CharID,
			PetItemID: 3933,
			PetID:     10,
			Name:      "Black Draco",
			Level:     5,
			Exp:       0,
			Satiety:   50,
			IsActive:  false,
		})
		if err != nil {
			return err
		}
		ctx.savedInt64["pet_uid"] = petUID
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia pet\.summon`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		obs, _ := ctx.Client("obs_pet")
		cl.Drain()
		obs.Drain()
		if _, err := cl.Send(protocol.TypePetSummon, protocol.PetSummonReq{PetUID: ctx.savedInt64["pet_uid"]}); err != nil {
			return err
		}
		var aSt protocol.PetStateResp
		deadline := time.Now().Add(defaultRecvTimeout)
		for time.Now().Before(deadline) {
			aEnv, err := cl.ExpectType(protocol.TypePetState, time.Until(deadline))
			if err != nil {
				return err
			}
			aSt, _ = decodePayload[protocol.PetStateResp](aEnv)
			if aSt.Event == "summoned" || !aSt.OK {
				break
			}
		}
		bEnv, err := obs.ExpectType(protocol.TypePetState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		bSt, _ := decodePayload[protocol.PetStateResp](bEnv)
		ctx.lastPetState[args[0]] = aSt
		ctx.lastPetState["obs_pet"] = bSt
		return nil
	})

	r.Step(`o estado ActivePet e replicado aos jogadores no mapa via pet\.state`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		a := ctx.lastPetState["treinador"]
		b := ctx.lastPetState["obs_pet"]
		if !a.OK || a.ActivePet == nil || a.ActivePet.PetID != 10 || b.ActivePet == nil || b.ActivePet.PetID != 10 {
			return fmt.Errorf("ActivePet not replicated via pet.state: a=%+v b=%+v", a, b)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia pet\.loot para um drop dentro do alcance e TTRO permitido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap := ctx.snapshots[args[0]]
		d, err := ctx.w.Room(snap.MapID).SpawnDrop(380, 3, snap.Self.X+10, snap.Self.Y, snap.Self.InGameID, time.Now())
		if err != nil {
			return err
		}
		cl, _ := ctx.Client(args[0])
		if _, err := cl.Send(protocol.TypePetLoot, protocol.PetLootReq{DropObjectID: d.ObjectID}); err != nil {
			return err
		}
		pEnv, err := cl.ExpectType(protocol.TypeDropPickup, defaultRecvTimeout)
		if err != nil {
			return err
		}
		pResp, _ := decodePayload[protocol.DropPickupResp](pEnv)
		ctx.lastDropPickup = pResp
		_, _ = cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		return nil
	})

	r.Step(`o pet coleta o item para o inventario de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if !ctx.lastDropPickup.OK || ctx.lastDropPickup.ItemID != 380 || ctx.lastDropPickup.Amount != 3 {
			return fmt.Errorf("expected pet.loot OK for item 380 x3, got %+v", ctx.lastDropPickup)
		}
		return nil
	})

	r.Step(`a saciedade do pet decai e "([^"]+)" envia pet\.feed com item 3934`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, _ := ctx.Client(args[0])
		petUID := ctx.savedInt64["pet_uid"]
		// 1. Verify banned 4479 Super Pet Food is rejected!
		if _, err := cl.Send(protocol.TypePetFeed, protocol.PetFeedReq{PetUID: petUID, FoodItemID: 4479}); err != nil {
			return err
		}
		badEnv, err := cl.ExpectType(protocol.TypePetState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		badResp, _ := decodePayload[protocol.PetStateResp](badEnv)
		ctx.lastPetState["feed_p2w"] = badResp

		// 2. Tick satiety decay (+5 minutes -> -5 satiety: 50 -> 45).
		ctx.w.TickPetSatiety(time.Now().Add(5 * time.Minute))
		decEnv, err := cl.ExpectType(protocol.TypePetState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		decResp, _ := decodePayload[protocol.PetStateResp](decEnv)
		ctx.savedInt["satiety_after_decay"] = decResp.ActivePet.Satiety

		// 3. Feed fair item 3934 Pet Food -> +20 satiety!
		if _, err := cl.Send(protocol.TypePetFeed, protocol.PetFeedReq{PetUID: petUID, FoodItemID: protocol.ItemIDPetFood}); err != nil {
			return err
		}
		_, _ = cl.ExpectType(protocol.TypeInventoryUpdate, defaultRecvTimeout)
		fedEnv, err := cl.ExpectType(protocol.TypePetState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		fedResp, _ := decodePayload[protocol.PetStateResp](fedEnv)
		ctx.lastPetState["feed_fair"] = fedResp
		return nil
	})

	r.Step(`a saciedade aumenta em 20 ate o cap 100 sem aceitar item excluido 4479`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		p2w := ctx.lastPetState["feed_p2w"]
		if p2w.OK || p2w.Error == "" {
			return fmt.Errorf("expected banned 4479 Super Pet Food rejected, got %+v", p2w)
		}
		fed := ctx.lastPetState["feed_fair"]
		wantSat := ctx.savedInt["satiety_after_decay"] + 20
		if wantSat > 100 {
			wantSat = 100
		}
		if !fed.OK || fed.ActivePet == nil || fed.ActivePet.Satiety != wantSat {
			return fmt.Errorf("expected satiety=%d after fair feed 3934, got %+v", wantSat, fed)
		}
		return nil
	})
}

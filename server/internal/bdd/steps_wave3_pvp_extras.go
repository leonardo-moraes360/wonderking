package bdd

import (
	"fmt"
	"strconv"
	"strings"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func setupReadyPvPPair(ctx *ScenarioContext, aliasA, aliasB string) error {
	if err := ctx.loginSeededAndEnter(aliasA, "w3_pvp_a_"+aliasA, "PvP"+aliasA, 1, protocol.MapIDPvPLobby, func(ch *store.Character) {
		ch.Level = 15
	}); err != nil {
		return err
	}
	if err := ctx.loginSeededAndEnter(aliasB, "w3_pvp_b_"+aliasB, "PvP"+aliasB, 2, protocol.MapIDPvPLobby, func(ch *store.Character) {
		ch.Level = 5
	}); err != nil {
		return err
	}
	clA, _ := ctx.Client(aliasA)
	clB, _ := ctx.Client(aliasB)
	clA.Drain()
	clB.Drain()

	if _, err := clA.Send(protocol.TypePvPCreate, protocol.PvPCreateReq{
		Title: "Duelo BDD", MaxPlayers: 2, Mode: protocol.PvPModeDuel,
	}); err != nil {
		return err
	}
	cEnv, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
	if err != nil {
		return err
	}
	cResp, err := decodePayload[protocol.PvPStateResp](cEnv)
	if err != nil || !cResp.OK || cResp.Room == nil {
		return fmt.Errorf("pvp.create failed: %+v err=%v", cResp, err)
	}
	roomID := cResp.Room.RoomID
	ctx.savedInt64["w3_pvp_room_id"] = roomID

	if _, err := clB.Send(protocol.TypePvPJoin, protocol.PvPJoinReq{RoomID: roomID}); err != nil {
		return err
	}
	if _, err := clB.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}

	if _, err := clA.Send(protocol.TypePvPReady, protocol.PvPReadyReq{Ready: true}); err != nil {
		return err
	}
	if _, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := clB.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := clB.Send(protocol.TypePvPReady, protocol.PvPReadyReq{Ready: true}); err != nil {
		return err
	}
	if _, err := clB.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}
	if _, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
		return err
	}
	return nil
}

func registerWave3PvPExtrasSteps(r *Registry) {
	// =========================================================================
	// Scenario 09.1: PvP Room WS (sem UDP 11050), senha, lotacao, ready por jogador
	// =========================================================================
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao online no lobby PvP`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "w3_pvp_host", "PvPHost", 1, protocol.MapIDPvPLobby, nil); err != nil {
			return err
		}
		if err := ctx.loginSeededAndEnter(args[1], "w3_pvp_chal", "PvPChal", 2, protocol.MapIDPvPLobby, nil); err != nil {
			return err
		}
		return nil
	})

	r.Step(`"([^"]+)" cria uma sala PvP protegida por senha "([^"]+)" via pvp\.create`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		hostAlias, pass := args[0], args[1]
		cl, err := ctx.Client(hostAlias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePvPCreate, protocol.PvPCreateReq{
			Title:      "Sala Protegida",
			Password:   pass,
			MaxPlayers: 2,
			Mode:       protocol.PvPModeDuel,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PvPStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastPvPState[hostAlias] = resp
		if resp.Room != nil {
			ctx.savedInt64["w3_pvp_room_id"] = resp.Room.RoomID
		}
		return nil
	})

	r.Step(`a sala e registrada no canal via WebSocket com status "([^"]+)" sem uso de UDP 11050`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantStatus := args[0]
		resp := ctx.lastPvPState["host"]
		if !resp.OK || resp.Room == nil || resp.Status != wantStatus || !resp.Room.HasPassword {
			return fmt.Errorf("unexpected pvp.create state: %+v", resp)
		}
		if rules := ctx.gd.GetPvPRules(); rules == nil || rules.Transport != "authoritative_websocket_only" {
			return fmt.Errorf("expected authoritative_websocket_only PvP transport (no UDP 11050), got %+v", rules)
		}
		if ctx.w.ActivePvPRoomCount() != 1 {
			return fmt.Errorf("expected 1 active PvP room, got %d", ctx.w.ActivePvPRoomCount())
		}
		return nil
	})

	r.Step(`"([^"]+)" tenta entrar na sala via pvp\.join com senha incorreta "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, badPass := args[0], args[1]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypePvPJoin, protocol.PvPJoinReq{
			RoomID:   ctx.savedInt64["w3_pvp_room_id"],
			Password: badPass,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PvPStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastPvPState[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a entrada por senha invalida`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastPvPState["desafiante"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected wrong password rejection, got %+v", resp)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia pvp\.join com senha "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, pass := args[0], args[1]
		cl, _ := ctx.Client(alias)
		clHost, _ := ctx.Client("host")
		cl.Drain()
		clHost.Drain()

		if _, err := cl.Send(protocol.TypePvPJoin, protocol.PvPJoinReq{
			RoomID:   ctx.savedInt64["w3_pvp_room_id"],
			Password: pass,
		}); err != nil {
			return err
		}
		jEnv, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		jResp, err := decodePayload[protocol.PvPStateResp](jEnv)
		if err != nil {
			return err
		}
		hEnv, err := clHost.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		hResp, err := decodePayload[protocol.PvPStateResp](hEnv)
		if err != nil {
			return err
		}
		ctx.lastPvPState[alias] = jResp
		ctx.lastPvPState["host"] = hResp
		return nil
	})

	r.Step(`"([^"]+)" ingressa na sala PvP e ambos os clientes recebem pvp\.state atualizado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		jResp := ctx.lastPvPState[args[0]]
		hResp := ctx.lastPvPState["host"]
		if !jResp.OK || jResp.Room == nil || len(jResp.Room.Players) != 2 {
			return fmt.Errorf("joiner did not see 2 players in room: %+v", jResp)
		}
		if !hResp.OK || hResp.Room == nil || len(hResp.Room.Players) != 2 {
			return fmt.Errorf("host did not see 2 players in room: %+v", hResp)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia pvp\.ready verdadeiro repetidamente sozinho`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		clOther, _ := ctx.Client("desafiante")
		for i := 0; i < 3; i++ {
			cl.Drain()
			clOther.Drain()
			if _, err := cl.Send(protocol.TypePvPReady, protocol.PvPReadyReq{Ready: true}); err != nil {
				return err
			}
			if _, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
				return err
			}
		}
		// Attempt to start while desafiante is NOT ready yet.
		cl.Drain()
		if _, err := cl.Send(protocol.TypePvPStart, protocol.PvPStartReq{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.PvPStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastPvPState["start_premature"] = resp
		return nil
	})

	r.Step(`a partida nao inicia antes de "([^"]+)" tambem confirmar pvp\.ready verdadeiro`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		prem := ctx.lastPvPState["start_premature"]
		if prem.OK || prem.Error == "" {
			return fmt.Errorf("expected premature pvp.start to fail when %q is not ready, got %+v", args[0], prem)
		}
		clOther, _ := ctx.Client(args[0])
		clHost, _ := ctx.Client("host")
		clOther.Drain()
		clHost.Drain()
		if _, err := clOther.Send(protocol.TypePvPReady, protocol.PvPReadyReq{Ready: true}); err != nil {
			return err
		}
		if _, err := clOther.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clHost.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clHost.Send(protocol.TypePvPStart, protocol.PvPStartReq{}); err != nil {
			return err
		}
		sEnv, err := clHost.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		sResp, err := decodePayload[protocol.PvPStateResp](sEnv)
		if err != nil || !sResp.OK || sResp.Status != protocol.PvPStatusInProgress {
			return fmt.Errorf("expected pvp.start to succeed once both ready, got %+v err=%v", sResp, err)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.2: PvP arena instanciada + pvp.hit + pvp_rankings + PvPLevel
	// =========================================================================
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao prontos na mesma sala PvP`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		return setupReadyPvPPair(ctx, args[0], args[1])
	})

	r.Step(`"([^"]+)" inicia a partida via pvp\.start`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		clA, _ := ctx.Client(alias)
		clB, _ := ctx.Client("lutadorB")
		clA.Drain()
		clB.Drain()
		if _, err := clA.Send(protocol.TypePvPStart, protocol.PvPStartReq{}); err != nil {
			return err
		}
		mcA, err := clA.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mcADec, err := decodePayload[protocol.MapChangedResp](mcA)
		if err != nil {
			return err
		}
		ctx.mapChanged[alias] = mcADec

		sA, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		sADec, err := decodePayload[protocol.PvPStateResp](sA)
		if err != nil {
			return err
		}
		ctx.lastPvPState[alias] = sADec

		mcB, err := clB.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mcBDec, err := decodePayload[protocol.MapChangedResp](mcB)
		if err != nil {
			return err
		}
		ctx.mapChanged["lutadorB"] = mcBDec

		sB, err := clB.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		sBDec, err := decodePayload[protocol.PvPStateResp](sB)
		if err != nil {
			return err
		}
		ctx.lastPvPState["lutadorB"] = sBDec
		return nil
	})

	r.Step(`ambos entram em uma arena PvP instanciada com placar zerado em pvp\.state`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		if ctx.mapChanged["lutadorA"].MapID != protocol.MapIDPvPArena || ctx.mapChanged["lutadorB"].MapID != protocol.MapIDPvPArena {
			return fmt.Errorf("expected both players in arena %d, got A=%d B=%d",
				protocol.MapIDPvPArena, ctx.mapChanged["lutadorA"].MapID, ctx.mapChanged["lutadorB"].MapID)
		}
		st := ctx.lastPvPState["lutadorA"]
		if !st.OK || st.Event != "started" || st.Status != protocol.PvPStatusInProgress || len(st.Scores) != 2 {
			return fmt.Errorf("expected started PvP state with 2 zeroed scores, got %+v", st)
		}
		for _, sc := range st.Scores {
			if sc.Kills != 0 || sc.Deaths != 0 || sc.Damage != 0 {
				return fmt.Errorf("expected zeroed initial scores, got %+v", st.Scores)
			}
		}
		return nil
	})

	r.Step(`"([^"]+)" acerta golpes autoritativos em "([^"]+)" via pvp\.hit ate encerrar a partida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		atkAlias, tgtAlias := args[0], args[1]
		clA, _ := ctx.Client(atkAlias)
		tgtIGID := ctx.snapshots[tgtAlias].Self.InGameID

		var finalState protocol.PvPStateResp
		ended := false
		for i := 0; i < 120; i++ {
			clA.Drain()
			if _, err := clA.Send(protocol.TypePvPHit, protocol.PvPHitReq{TargetInGameID: tgtIGID}); err != nil {
				return err
			}
			env, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
			if err != nil {
				return err
			}
			resp, err := decodePayload[protocol.PvPStateResp](env)
			if err != nil {
				return err
			}
			if !resp.OK {
				return fmt.Errorf("pvp.hit failed at step %d: %+v", i, resp)
			}
			finalState = resp
			if resp.Event == "ended" || resp.Status == protocol.PvPStatusEnded {
				ended = true
				break
			}
		}
		if !ended {
			return fmt.Errorf("PvP match did not end within 120 hits; last state=%+v", finalState)
		}
		ctx.lastPvPState[atkAlias] = finalState
		return nil
	})

	r.Step(`o servidor declara "([^"]+)" vencedor em pvp\.state e encerra a arena instanciada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		winnerAlias := args[0]
		st := ctx.lastPvPState[winnerAlias]
		wantIGID := ctx.snapshots[winnerAlias].Self.InGameID
		if !st.OK || st.Status != protocol.PvPStatusEnded || st.WinnerInGameID != wantIGID {
			return fmt.Errorf("expected winner InGameID=%d in ended state, got %+v", wantIGID, st)
		}
		if ctx.w.ActivePvPRoomCount() != 0 {
			return fmt.Errorf("expected 0 active PvP rooms after match end, got %d", ctx.w.ActivePvPRoomCount())
		}
		return nil
	})

	r.Step(`o ranking em pvp_rankings e a patente PvPLevel de "([^"]+)" e "([^"]+)" sao persistidos e retornados em pvp\.rank`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		winAlias, loseAlias := args[0], args[1]
		winCharID := ctx.snapshots[winAlias].Self.CharID
		loseCharID := ctx.snapshots[loseAlias].Self.CharID

		// Check WebSocket pvp.rank response for winner.
		clW, _ := ctx.Client(winAlias)
		clW.Drain()
		if _, err := clW.Send(protocol.TypePvPRank, protocol.PvPRankReq{Limit: 10}); err != nil {
			return err
		}
		env, err := clW.ExpectType(protocol.TypePvPRank, defaultRecvTimeout)
		if err != nil {
			return err
		}
		rkResp, err := decodePayload[protocol.PvPRankResp](env)
		if err != nil || !rkResp.OK || rkResp.Wins != 1 || rkResp.Points <= 0 || rkResp.RankLevel < 1 || rkResp.RankName == "" {
			return fmt.Errorf("unexpected winner pvp.rank response: %+v err=%v", rkResp, err)
		}
		// Verify SQLite pvp_rankings rows for both winner and loser.
		wRow, err := ctx.st.PvPGetRanking(winCharID)
		if err != nil || wRow.Wins != 1 || wRow.RankLevel < 1 {
			return fmt.Errorf("unexpected winner SQL pvp_rankings row: %+v err=%v", wRow, err)
		}
		lRow, err := ctx.st.PvPGetRanking(loseCharID)
		if err != nil || lRow.Losses != 1 || lRow.RankLevel < 1 {
			return fmt.Errorf("unexpected loser SQL pvp_rankings row: %+v err=%v", lRow, err)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.3: PvP disconnect cleanup
	// =========================================================================
	r.Step(`os clientes "([^"]+)" e "([^"]+)" estao em partida PvP ativa`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		aAlias, bAlias := args[0], args[1]
		if err := setupReadyPvPPair(ctx, aAlias, bAlias); err != nil {
			return err
		}
		clA, _ := ctx.Client(aAlias)
		clB, _ := ctx.Client(bAlias)
		clA.Drain()
		clB.Drain()
		if _, err := clA.Send(protocol.TypePvPStart, protocol.PvPStartReq{}); err != nil {
			return err
		}
		if _, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clB.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
			return err
		}
		return nil
	})

	r.Step(`"([^"]+)" desconecta abruptamente durante a partida`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		clA, _ := ctx.Client("lutadorA")
		clA.Drain()
		ctx.DisconnectClient(args[0])
		env, err := clA.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("remaining fighter did not receive pvp.state ended on opponent disconnect: %w", err)
		}
		resp, err := decodePayload[protocol.PvPStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastPvPState["lutadorA"] = resp
		return nil
	})

	r.Step(`o servidor encerra a partida PvP, limpa a sala e libera "([^"]+)" sem estado orfao`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		st := ctx.lastPvPState[alias]
		if !st.OK || st.Status != protocol.PvPStatusEnded || st.WinnerInGameID != ctx.snapshots[alias].Self.InGameID {
			return fmt.Errorf("expected forfeit win for %q, got %+v", alias, st)
		}
		if ctx.w.ActivePvPRoomCount() != 0 {
			return fmt.Errorf("expected 0 active PvP rooms after disconnect cleanup, got %d", ctx.w.ActivePvPRoomCount())
		}
		// Prove lutadorA is unlocked and can create a fresh PvP room immediately.
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypePvPCreate, protocol.PvPCreateReq{Title: "PosCleanup", MaxPlayers: 2}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypePvPState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		re, err := decodePayload[protocol.PvPStateResp](env)
		if err != nil || !re.OK {
			return fmt.Errorf("expected %q free to create new PvP room after cleanup, got %+v err=%v", alias, re, err)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.4: GvG authoritative WebSocket + gvg_records persistence
	// =========================================================================
	r.Step(`existem duas guildas "([^"]+)" e "([^"]+)" com seus lideres online`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		guildAName, guildBName := args[0], args[1]
		createGuildLeader := func(alias, user, charName, guildName string, lvl int) (int, error) {
			if err := ctx.loginSeededAndEnter(alias, user, charName, 1, 300, func(ch *store.Character) {
				ch.Level = lvl
				ch.Items = append(ch.Items, store.ItemInstance{
					ItemID:    1675, // Guild Union Stone
					Container: store.ContainerEtc,
					Slot:      10,
					Count:     1,
				})
			}); err != nil {
				return 0, err
			}
			cl, _ := ctx.Client(alias)
			cl.Drain()
			if _, err := cl.Send(protocol.TypeGuildCreate, protocol.GuildCreateReq{Name: guildName}); err != nil {
				return 0, err
			}
			env, err := cl.ExpectType(protocol.TypeGuildState, defaultRecvTimeout)
			if err != nil {
				return 0, err
			}
			gResp, err := decodePayload[protocol.GuildStateResp](env)
			if err != nil || !gResp.OK || gResp.GuildID <= 0 {
				return 0, fmt.Errorf("guild.create %q failed: %+v err=%v", guildName, gResp, err)
			}
			return int(gResp.GuildID), nil
		}

		idA, err := createGuildLeader("leaderA", "w3_gvg_a", "GvGLeaderA", guildAName, 20)
		if err != nil {
			return err
		}
		idB, err := createGuildLeader("leaderB", "w3_gvg_b", "GvGLeaderB", guildBName, 5)
		if err != nil {
			return err
		}
		ctx.savedInt["gvg_guild_"+guildAName] = idA
		ctx.savedInt["gvg_guild_"+guildBName] = idB
		return nil
	})

	r.Step(`o lider de "([^"]+)" envia gvg\.challenge para "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		targetGuildID := ctx.savedInt["gvg_guild_"+args[1]]
		clA, _ := ctx.Client("leaderA")
		clB, _ := ctx.Client("leaderB")
		clA.Drain()
		clB.Drain()
		if _, err := clA.Send(protocol.TypeGvGChallenge, protocol.GvGChallengeReq{TargetGuildID: int64(targetGuildID)}); err != nil {
			return err
		}
		envA, err := clA.ExpectType(protocol.TypeGvGState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stA, err := decodePayload[protocol.GvGStateResp](envA)
		if err != nil || !stA.OK || stA.Event != "challenged" {
			return fmt.Errorf("gvg.challenge failed: %+v err=%v", stA, err)
		}
		if _, err := clB.ExpectType(protocol.TypeGvGState, defaultRecvTimeout); err != nil {
			return err
		}
		ctx.savedInt64["w3_gvg_match_id"] = stA.MatchID
		return nil
	})

	r.Step(`o lider de "([^"]+)" aceita via gvg\.respond`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		clA, _ := ctx.Client("leaderA")
		clB, _ := ctx.Client("leaderB")
		clA.Drain()
		clB.Drain()
		if _, err := clB.Send(protocol.TypeGvGRespond, protocol.GvGRespondReq{
			MatchID: ctx.savedInt64["w3_gvg_match_id"],
			Accept:  true,
		}); err != nil {
			return err
		}
		envB, err := clB.ExpectType(protocol.TypeGvGState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stB, err := decodePayload[protocol.GvGStateResp](envB)
		if err != nil {
			return err
		}
		envA, err := clA.ExpectType(protocol.TypeGvGState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		stA, err := decodePayload[protocol.GvGStateResp](envA)
		if err != nil {
			return err
		}
		ctx.lastGvGState["leaderA"] = stA
		ctx.lastGvGState["leaderB"] = stB
		return nil
	})

	r.Step(`a partida GvG inicia autoritativamente via WebSocket com status ativo em gvg\.state`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		stA := ctx.lastGvGState["leaderA"]
		if !stA.OK || stA.Event != "started" || stA.Status != protocol.GvGStatusInProgress {
			return fmt.Errorf("expected GvG in_progress state, got %+v", stA)
		}
		if ctx.w.ActiveGvGMatchCount() != 1 {
			return fmt.Errorf("expected 1 active GvG match, got %d", ctx.w.ActiveGvGMatchCount())
		}
		return nil
	})

	r.Step(`"([^"]+)" pontua sobre "([^"]+)" ate a conclusao da partida GvG`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		clA, _ := ctx.Client("leaderA")
		targetIGID := ctx.snapshots["leaderB"].Self.InGameID
		var finalSt protocol.GvGStateResp
		ended := false
		for i := 0; i < 120; i++ {
			clA.Drain()
			if _, err := clA.Send(protocol.TypePvPHit, protocol.PvPHitReq{TargetInGameID: targetIGID}); err != nil {
				return err
			}
			env, err := clA.ExpectType(protocol.TypeGvGState, defaultRecvTimeout)
			if err != nil {
				return err
			}
			resp, err := decodePayload[protocol.GvGStateResp](env)
			if err != nil {
				return err
			}
			if !resp.OK {
				return fmt.Errorf("GvG hit failed at step %d: %+v", i, resp)
			}
			finalSt = resp
			if resp.Event == "ended" || resp.Status == protocol.GvGStatusEnded {
				ended = true
				break
			}
		}
		if !ended {
			return fmt.Errorf("GvG did not end within 120 hits; last=%+v", finalSt)
		}
		ctx.lastGvGState["final"] = finalSt
		return nil
	})

	r.Step(`o servidor declara "([^"]+)" vencedora em gvg\.state e persiste o historico em gvg_records`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantGuildID := ctx.savedInt["gvg_guild_"+args[0]]
		st := ctx.lastGvGState["final"]
		if !st.OK || st.Status != protocol.GvGStatusEnded || int(st.WinnerGuildID) != wantGuildID || st.ScoreA < 1 {
			return fmt.Errorf("expected guild %d winner with ScoreA>=1, got %+v", wantGuildID, st)
		}
		if ctx.w.ActiveGvGMatchCount() != 0 {
			return fmt.Errorf("expected 0 active GvG matches after finish, got %d", ctx.w.ActiveGvGMatchCount())
		}
		recs, err := ctx.st.GvGListRecords(wantGuildID, 10)
		if err != nil || len(recs) == 0 || recs[0].WinnerGuildID != wantGuildID {
			return fmt.Errorf("expected persisted gvg_records row for winner guild %d, got %+v err=%v", wantGuildID, recs, err)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.5: MonsterBook & Transform data-driven (!= Yellow Puma 21)
	// =========================================================================
	r.Step(`o cliente "([^"]+)" esta online no mundo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ctx.w.SetMonsterBookTransformCooldown(0)
		// Seed Pony Card A (4500 -> Pony mob 531, distinct from Yellow Puma 21) so registration happens via real WebSocket inventory.use!
		return ctx.loginSeededAndEnter(args[0], "w3_mb_user", "BestiarioHero", 1, 300, func(ch *store.Character) {
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    4500, // Pony Card A -> Pony (mobID 531 != 21)
				Container: store.ContainerEtc,
				Slot:      12,
				Count:     1,
			})
		})
	})

	r.Step(`"([^"]+)" tenta transformar em um mob nao desbloqueado via monsterbook\.transform`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		// Pony mobID 531 is valid in catalog (!= Yellow Puma 21) and not unlocked yet.
		if _, err := cl.Send(protocol.TypeMonsterBookTransform, protocol.MonsterBookTransformReq{MobID: 531}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMonsterBook[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a transformacao por mob nao desbloqueado no MonsterBook`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMonsterBook["colecionador"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected transform into locked mob to fail, got %+v", resp)
		}
		return nil
	})

	r.Step(`"([^"]+)" desbloqueia um mob do catalogo diferente do Yellow Puma 21 ao abate-lo ou registra-lo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		// Register Pony Card A (item 4500 -> mob 531, != Yellow Puma 21) through real inventory.use!
		cardUID := findItemUIDByItemID(ctx.snapshots[alias].Self.Items, 4500)
		if cardUID <= 0 {
			return fmt.Errorf("Pony Card A (4500) UID not found in snapshot")
		}
		if _, err := cl.Send(protocol.TypeInventoryUse, protocol.InventoryUseReq{
			UID:       cardUID,
			Container: store.ContainerEtc,
			Slot:      12,
			ItemID:    4500,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil || !resp.OK {
			return fmt.Errorf("expected Pony Card A registration ok, got %+v err=%v", resp, err)
		}
		ctx.savedInt["w3_mb_mob_id"] = 531
		return nil
	})

	r.Step(`consulta monsterbook\.list`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		cl, _ := ctx.Client("colecionador")
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMonsterBookList, protocol.MonsterBookListReq{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMonsterBook["colecionador"] = resp
		return nil
	})

	r.Step(`o mob aparece na lista de desbloqueados de "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		resp := ctx.lastMonsterBook[args[0]]
		wantMobID := ctx.savedInt["w3_mb_mob_id"]
		if !resp.OK || wantMobID == 21 {
			return fmt.Errorf("unexpected monsterbook.list state (wantMobID=%d): %+v", wantMobID, resp)
		}
		for _, e := range resp.UnlockedMobs {
			if e.MobID == wantMobID && e.Kills >= 1 {
				return nil
			}
		}
		return fmt.Errorf("mob %d not found in unlocked list: %+v", wantMobID, resp.UnlockedMobs)
	})

	r.Step(`"([^"]+)" envia monsterbook\.transform para o mob desbloqueado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMonsterBookTransform, protocol.MonsterBookTransformReq{
			MobID: ctx.savedInt["w3_mb_mob_id"],
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMonsterBook[alias] = resp
		return nil
	})

	r.Step(`o servidor aplica a transformacao em monsterbook\.state validando o catalogo real`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMonsterBook["colecionador"]
		wantMobID := ctx.savedInt["w3_mb_mob_id"]
		if !resp.OK || resp.Event != "transformed" || resp.TransformedMobID != wantMobID {
			return fmt.Errorf("expected transformed into mob %d, got %+v", wantMobID, resp)
		}
		// Also verify bogus mob ID outside catalog is rejected.
		cl, _ := ctx.Client("colecionador")
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMonsterBookTransform, protocol.MonsterBookTransformReq{MobID: 999999}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		bad, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil || bad.OK {
			return fmt.Errorf("expected invalid catalog mob 999999 rejected, got %+v err=%v", bad, err)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia monsterbook\.transform com mob_id 0`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMonsterBookTransform, protocol.MonsterBookTransformReq{MobID: 0}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMonsterBookState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MonsterBookStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMonsterBook[alias] = resp
		return nil
	})

	r.Step(`a transformacao e revertida ao estado normal em monsterbook\.state`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastMonsterBook["colecionador"]
		if !resp.OK || resp.Event != "reverted" || resp.TransformedMobID != 0 {
			return fmt.Errorf("expected reverted transform (mob_id=0), got %+v", resp)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.6: WonderPuzzle server-side validation + 1x anti-farm reward
	// =========================================================================
	r.Step(`o cliente "([^"]+)" esta online para resolver um WonderPuzzle`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if err := ctx.loginSeededAndEnter(args[0], "w3_puzzle_u", "PuzzleHero", 2, 300, func(ch *store.Character) {
			ch.Zed = 100
		}); err != nil {
			return err
		}
		ctx.savedInt["w3_puzzle_start_zed"] = 100
		return nil
	})

	r.Step(`"([^"]+)" envia wonderpuzzle\.submit com indices de resposta invalidos`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWonderPuzzleSubmit, protocol.WonderPuzzleSubmitReq{
			PuzzleID:      1,
			AnswerIndices: []int{9, 9, 9, 9},
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeWonderPuzzleState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.WonderPuzzleStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastWonderPuzzle[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a resposta em wonderpuzzle\.state sem conceder recompensa`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastWonderPuzzle["jogador"]
		if resp.OK || resp.Solved || resp.Error == "" || resp.RewardZed != 0 || resp.RewardItemID != 0 {
			return fmt.Errorf("expected invalid puzzle answer rejected with zero reward, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots["jogador"].Self.CharID)
		if ch.Zed != ctx.savedInt["w3_puzzle_start_zed"] {
			return fmt.Errorf("expected Zed unchanged after wrong puzzle answer, got %d", ch.Zed)
		}
		return nil
	})

	r.Step(`"([^"]+)" envia wonderpuzzle\.submit com a solucao valida do puzzle`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		sol, ok := ctx.w.GetWonderPuzzleSolution(1)
		if !ok {
			return fmt.Errorf("puzzle 1 solution not found on server")
		}
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWonderPuzzleSubmit, protocol.WonderPuzzleSubmitReq{
			PuzzleID:      1,
			AnswerIndices: sol,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeWonderPuzzleState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.WonderPuzzleStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastWonderPuzzle[alias] = resp
		return nil
	})

	r.Step(`o servidor marca o puzzle como resolvido e entrega a recompensa canonica uma unica vez`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastWonderPuzzle["jogador"]
		if !resp.OK || !resp.Solved || resp.RewardZed <= 0 || resp.RewardItemID <= 0 {
			return fmt.Errorf("expected solved puzzle with reward, got %+v", resp)
		}
		charID := ctx.snapshots["jogador"].Self.CharID
		ch, _ := ctx.st.GetCharacter(charID)
		if ch.Zed != ctx.savedInt["w3_puzzle_start_zed"]+int(resp.RewardZed) {
			return fmt.Errorf("expected Zed increased by %d, got %d", resp.RewardZed, ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, charID, resp.RewardItemID); cnt != 1 {
			return fmt.Errorf("expected 1x reward item %d, got %d", resp.RewardItemID, cnt)
		}
		ctx.savedInt["w3_puzzle_after_zed"] = ch.Zed
		ctx.savedInt["w3_puzzle_reward_item"] = resp.RewardItemID
		return nil
	})

	r.Step(`"([^"]+)" reenvia wonderpuzzle\.submit para o mesmo puzzle ja resolvido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		sol, _ := ctx.w.GetWonderPuzzleSolution(1)
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWonderPuzzleSubmit, protocol.WonderPuzzleSubmitReq{
			PuzzleID:      1,
			AnswerIndices: sol,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeWonderPuzzleState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.WonderPuzzleStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastWonderPuzzle[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita o resgate duplicado impedindo farm infinito`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		resp := ctx.lastWonderPuzzle["jogador"]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected duplicate puzzle claim rejected, got %+v", resp)
		}
		charID := ctx.snapshots["jogador"].Self.CharID
		ch, _ := ctx.st.GetCharacter(charID)
		if ch.Zed != ctx.savedInt["w3_puzzle_after_zed"] {
			return fmt.Errorf("Zed farmed on duplicate puzzle submit: want %d got %d", ctx.savedInt["w3_puzzle_after_zed"], ch.Zed)
		}
		if cnt := countItemIDInStore(ctx.st, charID, ctx.savedInt["w3_puzzle_reward_item"]); cnt != 1 {
			return fmt.Errorf("reward item farmed on duplicate puzzle submit: got count=%d", cnt)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.7: WonderGate active gate validation -> Bonus Map 903
	// =========================================================================
	r.Step(`o cliente "([^"]+)" esta online no mapa (\d+) sem nenhum WonderGate ativo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		mapID, _ := strconv.Atoi(args[1])
		ctx.w.SetWonderGateActive(1, false)
		return ctx.loginSeededAndEnter(args[0], "w3_wgate_u", "GateHero", 1, mapID, nil)
	})

	r.Step(`"([^"]+)" envia wondergate\.enter para um gate inativo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWonderGateEnter, protocol.WonderGateEnterReq{GateID: 1}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeWonderGateState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.WonderGateStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastWonderGate[alias] = resp
		return nil
	})

	r.Step(`o servidor rejeita a entrada em wondergate\.state e "([^"]+)" permanece no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wantMap, _ := strconv.Atoi(args[1])
		resp := ctx.lastWonderGate[alias]
		if resp.OK || resp.Error == "" {
			return fmt.Errorf("expected inactive WonderGate rejected, got %+v", resp)
		}
		ch, _ := ctx.st.GetCharacter(ctx.snapshots[alias].Self.CharID)
		if ch.MapID != wantMap {
			return fmt.Errorf("expected player to remain in map %d, got %d", wantMap, ch.MapID)
		}
		return nil
	})

	r.Step(`um WonderGate e ativado no canal para o mapa (\d+)`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ctx.w.SetWonderGateActive(1, true)
		if len(ctx.w.ActiveWonderGates()) == 0 {
			return fmt.Errorf("expected at least 1 active WonderGate after activation")
		}
		return nil
	})

	r.Step(`"([^"]+)" envia wondergate\.enter para o gate ativo`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeWonderGateEnter, protocol.WonderGateEnterReq{GateID: 1}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil {
			return err
		}
		ctx.mapChanged[alias] = mc

		wgEnv, err := cl.ExpectType(protocol.TypeWonderGateState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		wgResp, err := decodePayload[protocol.WonderGateStateResp](wgEnv)
		if err != nil {
			return err
		}
		ctx.lastWonderGate[alias] = wgResp
		return nil
	})

	r.Step(`o servidor transporta "([^"]+)" para o mapa bonus configurado em wondergate\.state`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wg := ctx.lastWonderGate[alias]
		mc := ctx.mapChanged[alias]
		if !wg.OK || wg.Event != "entered" || wg.CurrentGateID != 1 {
			return fmt.Errorf("expected WonderGate entered, got %+v", wg)
		}
		if !mc.OK || mc.MapID != protocol.MapIDWonderGateBonusI {
			return fmt.Errorf("expected transition to Bonus Map %d, got %+v", protocol.MapIDWonderGateBonusI, mc)
		}
		return nil
	})

	// =========================================================================
	// Scenario 09.8: MemoryStone whitelist IsMemoryStoneAllowedMap (303 vs 10/999/989)
	// =========================================================================
	r.Step(`o cliente "([^"]+)" possui o item classico 4125 \(Teleport Stone \[M\]\) no mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		return ctx.loginSeededAndEnter(alias, "w3_mstone_u", "StoneHero", 1, mapID, func(ch *store.Character) {
			ch.Zed = 500
			ch.Items = append(ch.Items, store.ItemInstance{
				ItemID:    protocol.ItemIDMemoryStone, // 4125 Teleport Stone [M]
				Container: store.ContainerEtc,
				Slot:      8,
				Count:     2,
			})
		})
	})

	r.Step(`"([^"]+)" envia memorystone\.bind no slot (\d+) estando no mapa (\d+) \(Elgaill Town\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		slot, _ := strconv.Atoi(args[1])
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMemoryStoneBind, protocol.MemoryStoneBindReq{
			Slot:  slot,
			Label: "Elgaill Town",
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeMemoryStoneState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		resp, err := decodePayload[protocol.MemoryStoneStateResp](env)
		if err != nil {
			return err
		}
		ctx.lastMemoryStone[alias] = resp
		return nil
	})

	r.Step(`o servidor persiste o ponto salvo no slot (\d+) e retorna ok em memorystone\.state`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		slot, _ := strconv.Atoi(args[0])
		resp := ctx.lastMemoryStone["viajante"]
		if !resp.OK || resp.Event != "bound" {
			return fmt.Errorf("expected memorystone.bind ok, got %+v", resp)
		}
		found := false
		for _, s := range resp.Slots {
			if s.Slot == slot && s.MapID == 303 {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("slot %d -> map 303 not found in memorystone.state: %+v", slot, resp.Slots)
		}
		rows, err := ctx.st.MemoryStoneList(ctx.snapshots["viajante"].Self.CharID)
		if err != nil || len(rows) == 0 || rows[0].MapID != 303 {
			return fmt.Errorf("expected persisted character_memory_stones row for map 303, got %+v err=%v", rows, err)
		}
		return nil
	})

	r.Step(`"([^"]+)" muda para o mapa (\d+) e envia memorystone\.use para o slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		destMap, _ := strconv.Atoi(args[1])
		slot, _ := strconv.Atoi(args[2])
		if err := ctx.seedCharacterAndReenter(alias, func(ch *store.Character) {
			ch.MapID = destMap
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMemoryStoneUse, protocol.MemoryStoneUseReq{Slot: slot}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil {
			return err
		}
		ctx.mapChanged[alias] = mc

		msEnv, err := cl.ExpectType(protocol.TypeMemoryStoneState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		msResp, err := decodePayload[protocol.MemoryStoneStateResp](msEnv)
		if err != nil {
			return err
		}
		ctx.lastMemoryStone[alias] = msResp
		return nil
	})

	r.Step(`o servidor consome o uso autorizado e transporta "([^"]+)" de volta ao mapa (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wantMap, _ := strconv.Atoi(args[1])
		ms := ctx.lastMemoryStone[alias]
		mc := ctx.mapChanged[alias]
		if !ms.OK || ms.Event != "teleported" {
			return fmt.Errorf("expected memorystone teleported, got %+v", ms)
		}
		if !mc.OK || mc.MapID != wantMap {
			return fmt.Errorf("expected map.changed to %d, got %+v", wantMap, mc)
		}
		// Started with 2x item 4125; must now have 1x left.
		if cnt := countItemIDInStore(ctx.st, ctx.snapshots[alias].Self.CharID, protocol.ItemIDMemoryStone); cnt != 1 {
			return fmt.Errorf("expected 1x item 4125 remaining after use, got %d", cnt)
		}
		return nil
	})

	r.Step(`"([^"]+)" tenta memorystone\.bind em mapas fora da whitelist \(Mission Map 10, Item Mall 999 e arena PvP 989\)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		// 1) Verify GameData whitelist denies 10, 999, 989 and allows 303.
		if !ctx.gd.IsMemoryStoneAllowedMap(303) {
			return fmt.Errorf("expected map 303 allowed in IsMemoryStoneAllowedMap")
		}
		for _, deniedID := range []int{10, 999, 989} {
			if ctx.gd.IsMemoryStoneAllowedMap(deniedID) {
				return fmt.Errorf("expected map %d denied in IsMemoryStoneAllowedMap", deniedID)
			}
		}

		// 2) Test live WS memorystone.bind inside Mission Map 10 (entered via portal 109 -> 10 with quest 247).
		if err := ctx.seedCharacterAndReenter(alias, func(ch *store.Character) {
			ch.MapID = 109
			if ch.Quests == nil {
				ch.Quests = make(map[int]*store.StoredQuest)
			}
			ch.Quests[247] = &store.StoredQuest{QuestID: 247, Status: "active"}
		}); err != nil {
			return err
		}
		cl, _ := ctx.Client(alias)
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 10}); err != nil {
			return err
		}
		mcEnv, err := cl.ExpectType(protocol.TypeMapChanged, defaultRecvTimeout)
		if err != nil {
			return err
		}
		mc, err := decodePayload[protocol.MapChangedResp](mcEnv)
		if err != nil || !mc.OK || mc.MapID != 10 {
			return fmt.Errorf("failed to enter Mission Map 10 for bind test: %+v err=%v", mc, err)
		}
		if _, err := cl.Send(protocol.TypeMemoryStoneBind, protocol.MemoryStoneBindReq{Slot: 1, Label: "Mission10"}); err != nil {
			return err
		}
		msEnv, err := cl.ExpectType(protocol.TypeMemoryStoneState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		msMission, err := decodePayload[protocol.MemoryStoneStateResp](msEnv)
		if err != nil {
			return err
		}
		ctx.lastMemoryStone["denied_mission_10"] = msMission

		// 3) Test live WS memorystone.bind inside PvP Arena 989.
		if err := setupReadyPvPPair(ctx, "ms_pvp_a", "ms_pvp_b"); err != nil {
			return err
		}
		clPA, _ := ctx.Client("ms_pvp_a")
		clPA.Drain()
		if _, err := clPA.Send(protocol.TypePvPStart, protocol.PvPStartReq{}); err != nil {
			return err
		}
		if _, err := clPA.ExpectType(protocol.TypePvPState, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := clPA.Send(protocol.TypeMemoryStoneBind, protocol.MemoryStoneBindReq{Slot: 2, Label: "Arena989"}); err != nil {
			return err
		}
		arenaEnv, err := clPA.ExpectType(protocol.TypeMemoryStoneState, defaultRecvTimeout)
		if err != nil {
			return err
		}
		msArena, err := decodePayload[protocol.MemoryStoneStateResp](arenaEnv)
		if err != nil {
			return err
		}
		ctx.lastMemoryStone["denied_pvp_989"] = msArena

		// 4) Verify Store SQL guard rejects excluded map 999 (Item Mall).
		_, err999 := ctx.st.MemoryStoneBind(ctx.snapshots[alias].Self.CharID, 3, 999, 100, 100, "ItemMall")
		if err999 == nil {
			ctx.savedStr["denied_999_ok"] = "unexpected_allow"
		} else {
			ctx.savedStr["denied_999_ok"] = strings.TrimSpace(err999.Error())
		}
		return nil
	})

	r.Step(`o servidor rejeita o bind em todos os mapas proibidos pela whitelist IsMemoryStoneAllowedMap`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		m10 := ctx.lastMemoryStone["denied_mission_10"]
		if m10.OK || m10.Error == "" {
			return fmt.Errorf("expected Mission Map 10 bind rejected, got %+v", m10)
		}
		p989 := ctx.lastMemoryStone["denied_pvp_989"]
		if p989.OK || p989.Error == "" {
			return fmt.Errorf("expected PvP Arena 989 bind rejected, got %+v", p989)
		}
		if ctx.savedStr["denied_999_ok"] == "" || ctx.savedStr["denied_999_ok"] == "unexpected_allow" {
			return fmt.Errorf("expected Item Mall 999 bind rejected in store, got %q", ctx.savedStr["denied_999_ok"])
		}
		return nil
	})
}

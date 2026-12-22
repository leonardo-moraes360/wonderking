package world

import (
	"encoding/json"
	"testing"
	"time"

	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

func setupWave3World(t *testing.T) (*World, *store.Store, func(username, charName string, classID, channelID int) (*socialTestClient, *Session, protocol.WorldSnapshot)) {
	t.Helper()
	srv, w, st := setupSocialWorld(t)
	w.initWave3PvPExtrasHooks()
	login := func(username, charName string, classID, channelID int) (*socialTestClient, *Session, protocol.WorldSnapshot) {
		return loginSocialPlayer(t, srv, w, username, charName, classID, channelID)
	}
	return w, st, login
}

func drainClientEnvelopes(c *socialTestClient) {
	for {
		select {
		case <-c.recvCh:
		default:
			return
		}
	}
}

func giveTestItemToPlayer(t *testing.T, w *World, sess *Session, itemID, count int) {
	t.Helper()
	room := w.sessionRoom(sess)
	if room == nil {
		t.Fatalf("player %s not in room", sess.CharName())
	}
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			t.Fatalf("player entity missing")
		}
		if _, err := addItemToCharacter(pe.Char, r.gameData, store.ItemInstance{
			ItemID: itemID,
			Count:  count,
		}); err != nil {
			t.Fatalf("addItemToCharacter(%d): %v", itemID, err)
		}
		pe.Char.SyncLegacyViews()
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
	})
}

func setTestPlayerZed(t *testing.T, w *World, sess *Session, zed int) {
	t.Helper()
	room := w.sessionRoom(sess)
	if room == nil {
		t.Fatalf("player %s not in room", sess.CharName())
	}
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok || pe.Char == nil {
			t.Fatalf("player entity missing")
		}
		pe.Char.Zed = zed
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
	})
}

func TestWave3_PvPRoom_FullMatch_Password_Rankings(t *testing.T) {
	w, st, login := setupWave3World(t)

	aliceClient, aliceSess, aliceSnap := login("alice", "AlicePvP", 1, 1)
	bobClient, bobSess, bobSnap := login("bob", "BobPvP", 2, 1)
	carolClient, carolSess, _ := login("carol", "CarolPvP", 3, 1)
	drainClientEnvelopes(aliceClient)
	drainClientEnvelopes(bobClient)
	drainClientEnvelopes(carolClient)

	// 1. Alice creates a password-protected duel room (max_players=2).
	w.handlePvPCreate(aliceSess, 1, mustRawJSON(t, protocol.PvPCreateReq{
		Title:      "Duelo Clássico",
		Password:   "wk2010",
		MaxPlayers: 2,
		Mode:       protocol.PvPModeDuel,
	}))
	createResp := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !createResp.OK || createResp.Room == nil || !createResp.Room.HasPassword || createResp.Room.Status != protocol.PvPStatusWaiting {
		t.Fatalf("unexpected create resp: %+v", createResp)
	}
	roomID := createResp.Room.RoomID

	// 2. Bob tries wrong password -> strictly rejected.
	w.handlePvPJoin(bobSess, 2, mustRawJSON(t, protocol.PvPJoinReq{
		RoomID:   roomID,
		Password: "wrongpassword",
	}))
	badJoin := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if badJoin.OK {
		t.Fatalf("expected join with wrong password to fail, got: %+v", badJoin)
	}

	// 3. Bob joins with valid password.
	w.handlePvPJoin(bobSess, 3, mustRawJSON(t, protocol.PvPJoinReq{
		RoomID:   roomID,
		Password: "wk2010",
	}))
	bobJoin := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !bobJoin.OK || bobJoin.Room == nil || len(bobJoin.Room.Players) != 2 {
		t.Fatalf("expected Bob to join, got: %+v", bobJoin)
	}
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)

	// 4. Carol tries joining full room -> rejected.
	w.handlePvPJoin(carolSess, 4, mustRawJSON(t, protocol.PvPJoinReq{
		RoomID:   roomID,
		Password: "wk2010",
	}))
	fullJoin := socialDecode[protocol.PvPStateResp](t, carolClient.expectType(protocol.TypePvPState, 2*time.Second))
	if fullJoin.OK {
		t.Fatalf("expected Carol join on full room to fail, got: %+v", fullJoin)
	}

	// 5. Non-host start -> rejected; host start before ready -> rejected.
	w.handlePvPStart(bobSess, 5, mustRawJSON(t, protocol.PvPStartReq{}))
	if r := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second)); r.OK {
		t.Fatalf("expected non-host start to fail")
	}
	w.handlePvPStart(aliceSess, 6, mustRawJSON(t, protocol.PvPStartReq{}))
	if r := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second)); r.OK {
		t.Fatalf("expected start before ready to fail")
	}

	// 6. Both ready up, then Alice starts the match -> arena 989 instanced.
	w.handlePvPReady(aliceSess, 7, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)

	w.handlePvPReady(bobSess, 8, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)

	w.handlePvPStart(aliceSess, 9, mustRawJSON(t, protocol.PvPStartReq{}))
	startAlice := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second))
	startBob := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !startAlice.OK || startAlice.Status != protocol.PvPStatusInProgress || !startBob.OK {
		t.Fatalf("expected match started, alice=%+v bob=%+v", startAlice, startBob)
	}

	// Verify both players moved into dedicated PvP arena map 989.
	_, aliceMap, aliceInst := aliceSess.InGameLocation()
	_, bobMap, bobInst := bobSess.InGameLocation()
	if aliceMap != protocol.MapIDPvPArena || bobMap != protocol.MapIDPvPArena || aliceInst == "" || aliceInst != bobInst {
		t.Fatalf("expected both players in shared arena 989 instance; alice=(%d,%q) bob=(%d,%q)", aliceMap, aliceInst, bobMap, bobInst)
	}

	// 7. Anti-spoofing: Carol (outsider) cannot hit; Alice cannot self-hit.
	w.handlePvPHit(carolSess, 10, mustRawJSON(t, protocol.PvPHitReq{TargetInGameID: bobSnap.Self.InGameID}))
	if r := socialDecode[protocol.PvPStateResp](t, carolClient.expectType(protocol.TypePvPState, 2*time.Second)); r.OK {
		t.Fatalf("expected outsider pvp.hit to fail")
	}
	w.handlePvPHit(aliceSess, 11, mustRawJSON(t, protocol.PvPHitReq{TargetInGameID: aliceSnap.Self.InGameID}))
	if r := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second)); r.OK {
		t.Fatalf("expected self pvp.hit to fail")
	}

	// 8. Authoritative combat via pvp.hit until Bob is eliminated and match ends.
	ended := false
	for hit := 0; hit < 60 && !ended; hit++ {
		w.handlePvPHit(aliceSess, 100+hit, mustRawJSON(t, protocol.PvPHitReq{TargetInGameID: bobSnap.Self.InGameID}))
		resp := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second))
		_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
		if !resp.OK {
			t.Fatalf("unexpected hit error at iter %d: %+v", hit, resp)
		}
		if resp.Status == protocol.PvPStatusEnded {
			ended = true
			if resp.WinnerInGameID != aliceSnap.Self.InGameID {
				t.Fatalf("expected winner %d, got %d", aliceSnap.Self.InGameID, resp.WinnerInGameID)
			}
		}
	}
	if !ended {
		t.Fatalf("match did not conclude after 60 authoritative hits")
	}

	// 9. Verify arena destroyed (zero goroutine leak) and players restored to safe map with full HP.
	if _, stillAlive := w.getInstanceRoom(aliceInst); stillAlive {
		t.Fatalf("expected PvP arena instance %q to be destroyed after match end", aliceInst)
	}
	if w.ActivePvPRoomCount() != 0 {
		t.Fatalf("expected 0 active PvP rooms, got %d", w.ActivePvPRoomCount())
	}
	_, aliceAfterMap, _ := aliceSess.InGameLocation()
	_, bobAfterMap, _ := bobSess.InGameLocation()
	if aliceAfterMap == protocol.MapIDPvPArena || bobAfterMap == protocol.MapIDPvPArena {
		t.Fatalf("expected players restored out of arena 989, got alice=%d bob=%d", aliceAfterMap, bobAfterMap)
	}
	bobRoom := w.sessionRoom(bobSess)
	if snap, ok := bobRoom.PlayerSnapshot(bobSnap.Self.InGameID); !ok || snap.Dead || snap.Char.HP != snap.Char.MaxHP {
		t.Fatalf("expected Bob restored to full HP after match, got dead=%v hp=%d/%d", snap.Dead, snap.Char.HP, snap.Char.MaxHP)
	}

	// 10. Verify PvP ranking persistence & pvp.rank response (24 ranks).
	w.handlePvPRank(aliceSess, 200, mustRawJSON(t, protocol.PvPRankReq{Limit: 10}))
	rankResp := socialDecode[protocol.PvPRankResp](t, aliceClient.expectType(protocol.TypePvPRank, 2*time.Second))
	if !rankResp.OK || rankResp.Wins != 1 || rankResp.Losses != 0 || rankResp.Points != pvpDefaultPointsDelta || rankResp.RankLevel != 1 || rankResp.RankName != "Dualer" {
		t.Fatalf("unexpected pvp.rank resp: %+v", rankResp)
	}
	if len(rankResp.Leaderboard) < 1 || rankResp.Leaderboard[0].CharID != aliceSnap.Self.CharID {
		t.Fatalf("expected Alice #1 on leaderboard, got: %+v", rankResp.Leaderboard)
	}
	bobRk, err := st.PvPGetRanking(bobSnap.Self.CharID)
	if err != nil || bobRk.Losses != 1 {
		t.Fatalf("expected Bob loss persisted, got rk=%+v err=%v", bobRk, err)
	}
}

func TestWave3_PvP_DisconnectMidMatch_CleansUpArenaAndAwardsForfeit(t *testing.T) {
	w, st, login := setupWave3World(t)

	aliceClient, aliceSess, aliceSnap := login("alice", "AliceDC", 1, 1)
	bobClient, bobSess, _ := login("bob", "BobDC", 1, 1)
	drainClientEnvelopes(aliceClient)
	drainClientEnvelopes(bobClient)

	w.handlePvPCreate(aliceSess, 1, mustRawJSON(t, protocol.PvPCreateReq{Title: "DC Test", MaxPlayers: 2, Mode: protocol.PvPModeDuel}))
	roomID := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second)).Room.RoomID

	w.handlePvPJoin(bobSess, 2, mustRawJSON(t, protocol.PvPJoinReq{RoomID: roomID}))
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)

	w.handlePvPReady(aliceSess, 3, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	w.handlePvPReady(bobSess, 4, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)

	w.handlePvPStart(aliceSess, 5, mustRawJSON(t, protocol.PvPStartReq{}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	_, _, instKey := aliceSess.InGameLocation()

	// Bob disconnects abruptly mid-match.
	bobClient.closeNow()

	endResp := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !endResp.OK || endResp.Status != protocol.PvPStatusEnded || endResp.WinnerInGameID != aliceSnap.Self.InGameID {
		t.Fatalf("expected Alice forfeit win on Bob disconnect, got: %+v", endResp)
	}

	// Wait briefly for server readLoop defer detachFromWorld to complete instance teardown.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, alive := w.getInstanceRoom(instKey); !alive {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, alive := w.getInstanceRoom(instKey); alive {
		t.Fatalf("arena instance %q leaked after disconnect!", instKey)
	}
	if w.ActivePvPRoomCount() != 0 {
		t.Fatalf("expected 0 active PvP rooms after disconnect, got %d", w.ActivePvPRoomCount())
	}
	rk, err := st.PvPGetRanking(aliceSnap.Self.CharID)
	if err != nil || rk.Wins != 1 {
		t.Fatalf("expected Alice win persisted after opponent disconnect, got %+v err=%v", rk, err)
	}
}

func TestWave3_GvG_Challenge_Respond_Arena991_And_Record(t *testing.T) {
	w, st, login := setupWave3World(t)

	aliceClient, aliceSess, _ := login("alice", "AliceGM", 1, 1)
	bobClient, bobSess, bobSnap := login("bob", "BobGM", 2, 1)
	carolClient, carolSess, carolSnap := login("carol", "CarolMem", 3, 1)

	// Create Guild Alpha (Alice) and Guild Beta (Bob + Carol as Member).
	giveTestItemToPlayer(t, w, aliceSess, protocol.ItemIDGuildUnionStone, 1)
	giveTestItemToPlayer(t, w, bobSess, protocol.ItemIDGuildUnionStone, 1)
	drainClientEnvelopes(aliceClient)
	drainClientEnvelopes(bobClient)
	drainClientEnvelopes(carolClient)

	w.handleGuildCreate(aliceSess, 1, mustRawJSON(t, protocol.GuildCreateReq{Name: "AlphaGvG"}))
	gAlpha := socialDecode[protocol.GuildStateResp](t, aliceClient.expectType(protocol.TypeGuildState, 2*time.Second))
	if !gAlpha.OK || gAlpha.GuildID <= 0 {
		t.Fatalf("failed creating AlphaGvG: %+v", gAlpha)
	}

	w.handleGuildCreate(bobSess, 2, mustRawJSON(t, protocol.GuildCreateReq{Name: "BetaGvG"}))
	gBeta := socialDecode[protocol.GuildStateResp](t, bobClient.expectType(protocol.TypeGuildState, 2*time.Second))
	if !gBeta.OK || gBeta.GuildID <= 0 {
		t.Fatalf("failed creating BetaGvG: %+v", gBeta)
	}

	// Add Carol as regular Member (rank 1) to BetaGvG.
	if err := st.AddGuildMember(int(gBeta.GuildID), carolSnap.Self.CharID, protocol.GuildRankMember); err != nil {
		t.Fatalf("AddGuildMember Carol: %v", err)
	}

	// 1. RBAC: Carol (Member rank 1) cannot issue gvg.challenge.
	w.handleGvGChallenge(carolSess, 3, mustRawJSON(t, protocol.GvGChallengeReq{TargetGuildID: gAlpha.GuildID}))
	if r := socialDecode[protocol.GvGStateResp](t, carolClient.expectType(protocol.TypeGvGState, 2*time.Second)); r.OK {
		t.Fatalf("expected rank 1 member gvg.challenge to fail")
	}

	// 2. Alice cannot challenge own guild.
	w.handleGvGChallenge(aliceSess, 4, mustRawJSON(t, protocol.GvGChallengeReq{TargetGuildID: gAlpha.GuildID}))
	if r := socialDecode[protocol.GvGStateResp](t, aliceClient.expectType(protocol.TypeGvGState, 2*time.Second)); r.OK {
		t.Fatalf("expected self-guild gvg.challenge to fail")
	}

	// 3. Alice challenges BetaGvG -> Bob declines -> cancelled cleanly.
	w.handleGvGChallenge(aliceSess, 5, mustRawJSON(t, protocol.GvGChallengeReq{TargetGuildID: gBeta.GuildID}))
	chalA := socialDecode[protocol.GvGStateResp](t, aliceClient.expectType(protocol.TypeGvGState, 2*time.Second))
	chalB := socialDecode[protocol.GvGStateResp](t, bobClient.expectType(protocol.TypeGvGState, 2*time.Second))
	if !chalA.OK || chalA.Status != protocol.GvGStatusConsideringChallenge || chalB.MatchID != chalA.MatchID {
		t.Fatalf("unexpected challenge states: A=%+v B=%+v", chalA, chalB)
	}

	// Carol (rank 1) cannot respond to GvG.
	w.handleGvGRespond(carolSess, 6, mustRawJSON(t, protocol.GvGRespondReq{MatchID: chalA.MatchID, Accept: true}))
	if r := socialDecode[protocol.GvGStateResp](t, carolClient.expectType(protocol.TypeGvGState, 2*time.Second)); r.OK {
		t.Fatalf("expected rank 1 member gvg.respond to fail")
	}

	w.handleGvGRespond(bobSess, 7, mustRawJSON(t, protocol.GvGRespondReq{MatchID: chalA.MatchID, Accept: false}))
	declB := socialDecode[protocol.GvGStateResp](t, bobClient.expectType(protocol.TypeGvGState, 2*time.Second))
	_ = aliceClient.expectType(protocol.TypeGvGState, 2*time.Second)
	if !declB.OK || declB.Status != protocol.GvGStatusCancelled {
		t.Fatalf("expected declined status cancelled, got %+v", declB)
	}
	drainClientEnvelopes(carolClient)

	// 4. Alice challenges BetaGvG again -> Bob accepts -> arena 991 instantiated.
	w.handleGvGChallenge(aliceSess, 8, mustRawJSON(t, protocol.GvGChallengeReq{TargetGuildID: gBeta.GuildID}))
	chal2 := socialDecode[protocol.GvGStateResp](t, aliceClient.expectType(protocol.TypeGvGState, 2*time.Second))
	_ = bobClient.expectType(protocol.TypeGvGState, 2*time.Second)

	w.handleGvGRespond(bobSess, 9, mustRawJSON(t, protocol.GvGRespondReq{MatchID: chal2.MatchID, Accept: true}))
	startA := socialDecode[protocol.GvGStateResp](t, aliceClient.expectType(protocol.TypeGvGState, 2*time.Second))
	startB := socialDecode[protocol.GvGStateResp](t, bobClient.expectType(protocol.TypeGvGState, 2*time.Second))
	_ = carolClient.expectType(protocol.TypeGvGState, 2*time.Second)
	if !startA.OK || startA.Status != protocol.GvGStatusInProgress || !startB.OK {
		t.Fatalf("expected GvG in_progress, A=%+v B=%+v", startA, startB)
	}

	_, mapA, instA := aliceSess.InGameLocation()
	_, mapB, instB := bobSess.InGameLocation()
	_, mapC, instC := carolSess.InGameLocation()
	if mapA != protocol.MapIDGvGArena || mapB != protocol.MapIDGvGArena || mapC != protocol.MapIDGvGArena || instA == "" || instA != instB || instA != instC {
		t.Fatalf("expected all GvG members in shared arena 991; A=(%d,%q) B=(%d,%q) C=(%d,%q)", mapA, instA, mapB, instB, mapC, instC)
	}

	// 5. Friendly fire rejected (Bob hitting Carol in same guild).
	w.handlePvPHit(bobSess, 10, mustRawJSON(t, protocol.PvPHitReq{TargetInGameID: carolSnap.Self.InGameID}))
	if r := socialDecode[protocol.GvGStateResp](t, bobClient.expectType(protocol.TypeGvGState, 2*time.Second)); r.OK {
		t.Fatalf("expected friendly fire in GvG to be rejected")
	}

	// 6. Alice eliminates Bob and Carol via pvp.hit -> AlphaGvG wins (ScoreA=2, ScoreB=0) and persisted!
	ended := false
	targets := []int{bobSnap.Self.InGameID, carolSnap.Self.InGameID}
	tIdx := 0
	for i := 0; i < 120 && !ended; i++ {
		w.handlePvPHit(aliceSess, 200+i, mustRawJSON(t, protocol.PvPHitReq{TargetInGameID: targets[tIdx]}))
		resp := socialDecode[protocol.GvGStateResp](t, aliceClient.expectType(protocol.TypeGvGState, 2*time.Second))
		_ = bobClient.expectType(protocol.TypeGvGState, 2*time.Second)
		_ = carolClient.expectType(protocol.TypeGvGState, 2*time.Second)
		if !resp.OK {
			t.Fatalf("unexpected GvG hit error: %+v", resp)
		}
		if resp.Status == protocol.GvGStatusEnded {
			ended = true
			if resp.WinnerGuildID != gAlpha.GuildID || resp.ScoreA != 2 || resp.ScoreB != 0 {
				t.Fatalf("unexpected GvG end resp: %+v", resp)
			}
		} else if resp.ScoreA > tIdx && tIdx+1 < len(targets) {
			tIdx++
		}
	}
	if !ended {
		t.Fatalf("GvG match did not finish")
	}
	if _, alive := w.getInstanceRoom(instA); alive {
		t.Fatalf("expected GvG arena %q destroyed after match end", instA)
	}
	recs, err := st.GvGListRecords(int(gAlpha.GuildID), 5)
	if err != nil || len(recs) != 1 || recs[0].WinnerGuildID != int(gAlpha.GuildID) || recs[0].ScoreA != 2 {
		t.Fatalf("expected persisted GvG record for AlphaGvG, got recs=%+v err=%v", recs, err)
	}
}

func TestWave3_PvP_LeaveWaitingAndActive(t *testing.T) {
	w, st, login := setupWave3World(t)

	aliceClient, aliceSess, _ := login("alice", "AliceLv", 1, 1)
	bobClient, bobSess, bobSnap := login("bob", "BobLv", 1, 1)
	drainClientEnvelopes(aliceClient)
	drainClientEnvelopes(bobClient)

	// 1. Waiting room: host leaves -> host rotates to Bob; Bob leaves -> room closes.
	w.handlePvPCreate(aliceSess, 1, mustRawJSON(t, protocol.PvPCreateReq{Title: "Leave Test", MaxPlayers: 2}))
	roomID := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second)).Room.RoomID

	w.handlePvPJoin(bobSess, 2, mustRawJSON(t, protocol.PvPJoinReq{RoomID: roomID}))
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)

	w.handlePvPLeave(aliceSess, 3, mustRawJSON(t, protocol.PvPLeaveReq{}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	bobAfterLeave := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !bobAfterLeave.OK || bobAfterLeave.Room == nil || bobAfterLeave.Room.HostCharID != bobSnap.Self.CharID {
		t.Fatalf("expected host rotation to Bob (%d), got: %+v", bobSnap.Self.CharID, bobAfterLeave)
	}

	w.handlePvPLeave(bobSess, 4, mustRawJSON(t, protocol.PvPLeaveReq{}))
	closed := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !closed.OK || closed.Status != protocol.PvPStatusClosed || w.ActivePvPRoomCount() != 0 {
		t.Fatalf("expected room closed when last player leaves, got: %+v (active=%d)", closed, w.ActivePvPRoomCount())
	}

	// 2. Active match: Alice leaves -> Bob wins by forfeit, arena cleaned up.
	w.handlePvPCreate(aliceSess, 10, mustRawJSON(t, protocol.PvPCreateReq{Title: "Forfeit Test", MaxPlayers: 2}))
	roomID2 := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second)).Room.RoomID
	w.handlePvPJoin(bobSess, 11, mustRawJSON(t, protocol.PvPJoinReq{RoomID: roomID2}))
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	w.handlePvPReady(aliceSess, 12, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	w.handlePvPReady(bobSess, 13, mustRawJSON(t, protocol.PvPReadyReq{Ready: true}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	w.handlePvPStart(aliceSess, 14, mustRawJSON(t, protocol.PvPStartReq{}))
	_ = aliceClient.expectType(protocol.TypePvPState, 2*time.Second)
	_ = bobClient.expectType(protocol.TypePvPState, 2*time.Second)
	_, _, instKey := aliceSess.InGameLocation()

	w.handlePvPLeave(aliceSess, 15, mustRawJSON(t, protocol.PvPLeaveReq{}))
	endA := socialDecode[protocol.PvPStateResp](t, aliceClient.expectType(protocol.TypePvPState, 2*time.Second))
	endB := socialDecode[protocol.PvPStateResp](t, bobClient.expectType(protocol.TypePvPState, 2*time.Second))
	if !endA.OK || endA.Status != protocol.PvPStatusEnded || endB.WinnerInGameID != bobSnap.Self.InGameID {
		t.Fatalf("expected Bob forfeit win, A=%+v B=%+v", endA, endB)
	}
	if _, alive := w.getInstanceRoom(instKey); alive {
		t.Fatalf("expected arena %q destroyed after active leave", instKey)
	}
	if rk, err := st.PvPGetRanking(bobSnap.Self.CharID); err != nil || rk.Wins != 1 {
		t.Fatalf("expected Bob win persisted, got rk=%+v err=%v", rk, err)
	}
}

func TestWave3_MonsterBook_DataDrivenUnlockAndTransform(t *testing.T) {
	w, st, login := setupWave3World(t)
	w.SetMonsterBookTransformCooldown(0)

	aliceClient, aliceSess, aliceSnap := login("alice", "AliceMB", 1, 1)
	bobClient, bobSess, _ := login("bob", "BobMB", 2, 1)

	// Move Alice and Bob to Map 301 (Training Field with Scarecrow mob 20).
	room301 := w.Room(301)
	if room301 == nil {
		t.Fatalf("expected map 301 room")
	}
	if err := w.transitionPlayerToRoom(aliceSess, room301, 200, 500); err != nil {
		t.Fatalf("transition Alice to 301: %v", err)
	}
	if err := w.transitionPlayerToRoom(bobSess, room301, 240, 500); err != nil {
		t.Fatalf("transition Bob to 301: %v", err)
	}
	drainClientEnvelopes(aliceClient)
	drainClientEnvelopes(bobClient)

	// 1. Kill a real Scarecrow (mob 20, NOT Yellow Puma 21!) in Map 301 via HandleMobDamage -> hook unlocks it!
	npcs := room301.NPCsSnapshot()
	var scarecrowObjID, scarecrowMobID int
	for _, n := range npcs {
		if n.IsHostile && n.Alive {
			scarecrowObjID = n.ObjectID
			scarecrowMobID = n.NpcID
			break
		}
	}
	if scarecrowObjID == 0 {
		t.Fatalf("expected a hostile mob in map 301")
	}
	for i := 0; i < 20; i++ {
		room301.HandleMobDamage(aliceSnap.Self.InGameID, 10+i, protocol.MobDamageReq{ObjectID: scarecrowObjID})
		cur := room301.NPCsSnapshot()
		alive := false
		for _, n := range cur {
			if n.ObjectID == scarecrowObjID && n.Alive {
				alive = true
			}
		}
		if !alive {
			break
		}
	}

	// 2. Verify monsterbook.list contains the killed mob (data-driven, not limited to 21).
	drainClientEnvelopes(aliceClient)
	w.handleMonsterBookList(aliceSess, 50, json.RawMessage(`{}`))
	listResp := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if !listResp.OK || len(listResp.UnlockedMobs) == 0 || listResp.UnlockedMobs[0].MobID != scarecrowMobID || listResp.UnlockedMobs[0].Kills < 1 {
		t.Fatalf("expected mob %d unlocked via mob kill hook, got: %+v", scarecrowMobID, listResp)
	}

	// 3. Attempting to transform into a cataloged mob NOT yet unlocked (e.g. Yellow Puma 21) -> rejected!
	w.handleMonsterBookTransform(aliceSess, 51, mustRawJSON(t, protocol.MonsterBookTransformReq{MobID: 21}))
	deniedUnowned := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if deniedUnowned.OK {
		t.Fatalf("expected transform into locked mob 21 to fail, got: %+v", deniedUnowned)
	}

	// 4. Attempting to transform into nonexistent mob 999999 -> rejected!
	w.handleMonsterBookTransform(aliceSess, 52, mustRawJSON(t, protocol.MonsterBookTransformReq{MobID: 999999}))
	deniedMissing := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if deniedMissing.OK {
		t.Fatalf("expected transform into nonexistent mob 999999 to fail")
	}

	// 5. Transform into unlocked mob (scarecrowMobID != 21) -> succeeds + updates snapshot + broadcasts to Bob!
	drainClientEnvelopes(bobClient)
	w.handleMonsterBookTransform(aliceSess, 53, mustRawJSON(t, protocol.MonsterBookTransformReq{MobID: scarecrowMobID}))
	trOK := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if !trOK.OK || trOK.TransformedMobID != scarecrowMobID {
		t.Fatalf("expected transform into mob %d to succeed, got: %+v", scarecrowMobID, trOK)
	}
	bobSaw := socialDecode[protocol.MonsterBookStateResp](t, bobClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if bobSaw.TransformedMobID != scarecrowMobID {
		t.Fatalf("expected Bob to see broadcast transform mob %d, got: %+v", scarecrowMobID, bobSaw)
	}
	if snap, ok := room301.PlayerSnapshot(aliceSnap.Self.InGameID); !ok || snap.TransformedMobID != scarecrowMobID {
		t.Fatalf("expected room PlayerSnapshot TransformedMobID=%d, got %d", scarecrowMobID, snap.TransformedMobID)
	}

	// 6. Unlock another arbitrary canonical mob (e.g. 21 Yellow Puma) and transform + revert (mob_id=0).
	if _, err := st.MonsterBookUnlock(aliceSnap.Self.CharID, 21, 1); err != nil {
		t.Fatalf("MonsterBookUnlock(21): %v", err)
	}
	w.handleMonsterBookTransform(aliceSess, 54, mustRawJSON(t, protocol.MonsterBookTransformReq{MobID: 21}))
	if r := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second)); !r.OK || r.TransformedMobID != 21 {
		t.Fatalf("expected transform into 21 to succeed, got %+v", r)
	}
	w.handleMonsterBookTransform(aliceSess, 55, mustRawJSON(t, protocol.MonsterBookTransformReq{MobID: 0}))
	rev := socialDecode[protocol.MonsterBookStateResp](t, aliceClient.expectType(protocol.TypeMonsterBookState, 2*time.Second))
	if !rev.OK || rev.TransformedMobID != 0 {
		t.Fatalf("expected revert transform to 0, got: %+v", rev)
	}
}

func TestWave3_WonderPuzzle_ServerSideValidationAndAntiDupe(t *testing.T) {
	w, _, login := setupWave3World(t)

	aliceClient, aliceSess, aliceSnap := login("alice", "AlicePuz", 1, 1)
	drainClientEnvelopes(aliceClient)

	// 1. Out-of-table puzzle ID (legacy exploit 3999 + round - 1) -> rejected!
	w.handleWonderPuzzleSubmit(aliceSess, 1, mustRawJSON(t, protocol.WonderPuzzleSubmitReq{
		PuzzleID:      99,
		AnswerIndices: []int{0, 1, 2, 3},
	}))
	if r := socialDecode[protocol.WonderPuzzleStateResp](t, aliceClient.expectType(protocol.TypeWonderPuzzleState, 2*time.Second)); r.OK || r.Solved {
		t.Fatalf("expected out-of-range puzzle ID to fail, got %+v", r)
	}

	// 2. Wrong answer indices -> rejected, zero rewards.
	w.handleWonderPuzzleSubmit(aliceSess, 2, mustRawJSON(t, protocol.WonderPuzzleSubmitReq{
		PuzzleID:      1,
		AnswerIndices: []int{3, 2, 1, 0},
	}))
	if r := socialDecode[protocol.WonderPuzzleStateResp](t, aliceClient.expectType(protocol.TypeWonderPuzzleState, 2*time.Second)); r.OK || r.Solved {
		t.Fatalf("expected wrong answer to fail, got %+v", r)
	}

	// 3. Valid answer from server solution -> succeeds, grants closed-table item 3999 + 500 Zed!
	sol, ok := w.GetWonderPuzzleSolution(1)
	if !ok {
		t.Fatalf("expected puzzle 1 solution")
	}
	w.handleWonderPuzzleSubmit(aliceSess, 3, mustRawJSON(t, protocol.WonderPuzzleSubmitReq{
		PuzzleID:      1,
		AnswerIndices: sol,
	}))
	invUpd := socialDecode[protocol.InventoryUpdateResp](t, aliceClient.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	puzOK := socialDecode[protocol.WonderPuzzleStateResp](t, aliceClient.expectType(protocol.TypeWonderPuzzleState, 2*time.Second))
	if !puzOK.OK || !puzOK.Solved || puzOK.RewardItemID != 3999 || puzOK.RewardZed != 500 {
		t.Fatalf("unexpected puzzle solved resp: %+v", puzOK)
	}
	foundRewardItem := false
	for _, it := range invUpd.Items {
		if it.ItemID == 3999 && it.Count == 1 {
			foundRewardItem = true
		}
	}
	if !foundRewardItem {
		t.Fatalf("expected reward item 3999 in inventory.update, got: %+v", invUpd.Items)
	}
	zedAfterFirst := invUpd.Zed

	// 4. Anti-dupe: resubmitting same puzzle 1 MUST be rejected with zero extra reward!
	w.handleWonderPuzzleSubmit(aliceSess, 4, mustRawJSON(t, protocol.WonderPuzzleSubmitReq{
		PuzzleID:      1,
		AnswerIndices: sol,
	}))
	dupResp := socialDecode[protocol.WonderPuzzleStateResp](t, aliceClient.expectType(protocol.TypeWonderPuzzleState, 2*time.Second))
	if dupResp.OK {
		t.Fatalf("expected duplicate puzzle 1 claim to be rejected, got: %+v", dupResp)
	}
	room := w.sessionRoom(aliceSess)
	snap, _ := room.PlayerSnapshot(aliceSnap.Self.InGameID)
	if int64(snap.Char.Zed) != zedAfterFirst {
		t.Fatalf("expected Zed unchanged after duplicate submit (%d vs %d)", snap.Char.Zed, zedAfterFirst)
	}
}

func TestWave3_WonderGate_ActiveValidationAndBonusMapEntry(t *testing.T) {
	w, _, login := setupWave3World(t)

	aliceClient, aliceSess, _ := login("alice", "AliceWG", 1, 1)
	drainClientEnvelopes(aliceClient)

	// 1. Gate 1 is inactive by default -> rejected!
	w.handleWonderGateEnter(aliceSess, 1, mustRawJSON(t, protocol.WonderGateEnterReq{GateID: 1}))
	denied := socialDecode[protocol.WonderGateStateResp](t, aliceClient.expectType(protocol.TypeWonderGateState, 2*time.Second))
	if denied.OK {
		t.Fatalf("expected inactive WonderGate 1 to be rejected, got: %+v", denied)
	}

	// 2. Activate Gate 1 (Bonus Map I = 903) -> ActiveWonderGates lists it and enter succeeds!
	w.SetWonderGateActive(1, true)
	active := w.ActiveWonderGates()
	if len(active) != 1 || active[0].GateID != 1 || active[0].DestMapID != protocol.MapIDWonderGateBonusI {
		t.Fatalf("unexpected ActiveWonderGates: %+v", active)
	}

	w.handleWonderGateEnter(aliceSess, 2, mustRawJSON(t, protocol.WonderGateEnterReq{GateID: 1}))
	_ = aliceClient.expectType(protocol.TypeMapChanged, 2*time.Second)
	entered := socialDecode[protocol.WonderGateStateResp](t, aliceClient.expectType(protocol.TypeWonderGateState, 2*time.Second))
	if !entered.OK || entered.CurrentGateID != 1 {
		t.Fatalf("expected WonderGate 1 enter OK, got: %+v", entered)
	}
	_, curMap, _ := aliceSess.InGameLocation()
	if curMap != protocol.MapIDWonderGateBonusI {
		t.Fatalf("expected player in Bonus Map I (%d), got %d", protocol.MapIDWonderGateBonusI, curMap)
	}

	// 3. Deactivate Gate 1 -> entering again is rejected!
	w.SetWonderGateActive(1, false)
	w.handleWonderGateEnter(aliceSess, 3, mustRawJSON(t, protocol.WonderGateEnterReq{GateID: 1}))
	denied2 := socialDecode[protocol.WonderGateStateResp](t, aliceClient.expectType(protocol.TypeWonderGateState, 2*time.Second))
	if denied2.OK {
		t.Fatalf("expected deactivated WonderGate 1 to fail")
	}
}

func TestWave3_MemoryStone_WhitelistBind_Item4125AndZedFallback(t *testing.T) {
	w, _, login := setupWave3World(t)

	aliceClient, aliceSess, aliceSnap := login("alice", "AliceMS", 1, 1)
	drainClientEnvelopes(aliceClient)

	// 1. Map 300 (Tutorial) is NOT in MemoryStone whitelist -> bind must be rejected!
	w.handleMemoryStoneBind(aliceSess, 1, mustRawJSON(t, protocol.MemoryStoneBindReq{Slot: 0, Label: "Tutorial"}))
	if r := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second)); r.OK {
		t.Fatalf("expected MemoryStone bind on Tutorial map 300 to fail")
	}

	// Verify map 989 (PvP), 991 (GvG), 999 (Item Mall) are all rejected by whitelist.
	for _, bannedMap := range []int{protocol.MapIDPvPArena, protocol.MapIDGvGArena, 999} {
		if w.gameData.IsMemoryStoneAllowedMap(bannedMap) {
			t.Fatalf("expected map %d to be banned from MemoryStone whitelist", bannedMap)
		}
	}

	// 2. Move Alice to whitelisted map 39 (Francis Town) -> bind slot 0 succeeds!
	const francisTownMapID = 39
	if !w.gameData.IsMemoryStoneAllowedMap(francisTownMapID) {
		t.Fatalf("expected map %d to be allowed in MemoryStone whitelist", francisTownMapID)
	}
	room39, err := w.getOrCreateRoom(francisTownMapID)
	if err != nil {
		t.Fatalf("getOrCreateRoom(39): %v", err)
	}
	if err := w.transitionPlayerToRoom(aliceSess, room39, 420, 500); err != nil {
		t.Fatalf("transition to 39: %v", err)
	}
	drainClientEnvelopes(aliceClient)

	// Invalid slot index -> rejected.
	w.handleMemoryStoneBind(aliceSess, 2, mustRawJSON(t, protocol.MemoryStoneBindReq{Slot: 10, Label: "BadSlot"}))
	if r := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second)); r.OK {
		t.Fatalf("expected invalid slot 10 to fail")
	}

	// Valid slot 0 on map 39 -> succeeds!
	w.handleMemoryStoneBind(aliceSess, 3, mustRawJSON(t, protocol.MemoryStoneBindReq{Slot: 0, Label: "Francis"}))
	bound := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second))
	if !bound.OK || len(bound.Slots) != 1 || bound.Slots[0].MapID != francisTownMapID || bound.Slots[0].Slot != 0 {
		t.Fatalf("expected slot 0 bound to map 39, got: %+v", bound)
	}

	// 3. Move back to map 300 with 0 Zed and no item 4125 -> memorystone.use rejected!
	room300 := w.Room(300)
	if err := w.transitionPlayerToRoom(aliceSess, room300, 150, 500); err != nil {
		t.Fatalf("transition to 300: %v", err)
	}
	setTestPlayerZed(t, w, aliceSess, 0)
	drainClientEnvelopes(aliceClient)

	w.handleMemoryStoneUse(aliceSess, 4, mustRawJSON(t, protocol.MemoryStoneUseReq{Slot: 0}))
	noPay := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second))
	if noPay.OK {
		t.Fatalf("expected MemoryStone use without item 4125 or Zed to fail, got: %+v", noPay)
	}

	// 4. Give 1x item 4125 (Teleport Stone [M]) -> consumed and teleports to map 39!
	giveTestItemToPlayer(t, w, aliceSess, protocol.ItemIDMemoryStone, 1)
	drainClientEnvelopes(aliceClient)
	w.handleMemoryStoneUse(aliceSess, 5, mustRawJSON(t, protocol.MemoryStoneUseReq{Slot: 0}))
	_ = aliceClient.expectType(protocol.TypeMapChanged, 2*time.Second)
	inv1 := socialDecode[protocol.InventoryUpdateResp](t, aliceClient.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	use1 := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second))
	if !use1.OK || inv1.Reason != "memorystone_use_item" {
		t.Fatalf("expected MemoryStone use via item 4125 to succeed, use=%+v inv=%+v", use1, inv1)
	}
	for _, it := range inv1.Items {
		if it.ItemID == protocol.ItemIDMemoryStone {
			t.Fatalf("expected item 4125 to be consumed, still present: %+v", it)
		}
	}
	_, mapAfter1, _ := aliceSess.InGameLocation()
	if mapAfter1 != francisTownMapID {
		t.Fatalf("expected teleport to map %d, got %d", francisTownMapID, mapAfter1)
	}

	// 5. Move back to map 300 with 1500 Zed (no item 4125) -> deducts 1000 Zed classic fee and teleports!
	if err := w.transitionPlayerToRoom(aliceSess, room300, 150, 500); err != nil {
		t.Fatalf("transition to 300: %v", err)
	}
	setTestPlayerZed(t, w, aliceSess, 1500)
	drainClientEnvelopes(aliceClient)
	w.handleMemoryStoneUse(aliceSess, 6, mustRawJSON(t, protocol.MemoryStoneUseReq{Slot: 0}))
	_ = aliceClient.expectType(protocol.TypeMapChanged, 2*time.Second)
	inv2 := socialDecode[protocol.InventoryUpdateResp](t, aliceClient.expectType(protocol.TypeInventoryUpdate, 2*time.Second))
	use2 := socialDecode[protocol.MemoryStoneStateResp](t, aliceClient.expectType(protocol.TypeMemoryStoneState, 2*time.Second))
	if !use2.OK || inv2.Reason != "memorystone_use_zed" || inv2.Zed != 500 {
		t.Fatalf("expected MemoryStone use via 1000 Zed fee leaving 500 Zed, use=%+v inv=%+v", use2, inv2)
	}
	snap, ok := w.sessionRoom(aliceSess).PlayerSnapshot(aliceSnap.Self.InGameID)
	if !ok || snap.Char.MapID != francisTownMapID || snap.Char.Zed != 500 {
		t.Fatalf("expected persisted map=%d zed=500, got map=%d zed=%d", francisTownMapID, snap.Char.MapID, snap.Char.Zed)
	}
}

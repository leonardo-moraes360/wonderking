package world

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
)

type socialTestClient struct {
	t      *testing.T
	conn   *websocket.Conn
	seq    int
	recvCh chan protocol.Envelope
	closed chan struct{}
}

func dialSocialClient(t *testing.T, srv *httptest.Server) *socialTestClient {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	tc := &socialTestClient{
		t:      t,
		conn:   conn,
		recvCh: make(chan protocol.Envelope, 256),
		closed: make(chan struct{}),
	}
	go func() {
		defer close(tc.closed)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env protocol.Envelope
			if err := json.Unmarshal(raw, &env); err == nil {
				tc.recvCh <- env
			}
		}
	}()
	t.Cleanup(func() {
		_ = conn.Close()
		<-tc.closed
	})
	return tc
}

func (c *socialTestClient) send(msgType string, payload any) int {
	c.t.Helper()
	c.seq++
	raw, err := protocol.MarshalEnvelope(msgType, c.seq, payload)
	if err != nil {
		c.t.Fatalf("marshal %s: %v", msgType, err)
	}
	if err := c.conn.WriteMessage(websocket.TextMessage, raw); err != nil {
		c.t.Fatalf("write %s: %v", msgType, err)
	}
	return c.seq
}

func (c *socialTestClient) recv(timeout time.Duration) (protocol.Envelope, bool) {
	c.t.Helper()
	select {
	case env := <-c.recvCh:
		return env, true
	case <-time.After(timeout):
		return protocol.Envelope{}, false
	}
}

func (c *socialTestClient) expectType(expected string, timeout time.Duration) protocol.Envelope {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		env, ok := c.recv(time.Until(deadline))
		if !ok {
			c.t.Fatalf("timed out waiting for %s", expected)
		}
		if env.Type == expected {
			return env
		}
	}
	c.t.Fatalf("timed out waiting for %s", expected)
	return protocol.Envelope{}
}

func (c *socialTestClient) expectNoType(forbidden string, wait time.Duration) {
	c.t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		env, ok := c.recv(time.Until(deadline))
		if !ok {
			return
		}
		if env.Type == forbidden {
			c.t.Fatalf("did not expect %s, but got: %s", forbidden, string(env.Payload))
		}
	}
}

func (c *socialTestClient) closeNow() {
	_ = c.conn.Close()
	<-c.closed
}

func socialDecode[T any](t *testing.T, env protocol.Envelope) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(env.Payload, &out); err != nil {
		t.Fatalf("unmarshal %s: %v (raw=%s)", env.Type, err, string(env.Payload))
	}
	return out
}

func mustRawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return b
}

func setupSocialWorld(t *testing.T) (*httptest.Server, *World, *store.Store) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	dbPath := filepath.Join(t.TempDir(), "social.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	// Seed extra accounts for multi-player (up to 5 players) social tests.
	seedDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open seed: %v", err)
	}
	for _, uname := range []string{"alice", "bob", "carol", "dave", "eve"} {
		salt, err := auth.GenerateSalt()
		if err != nil {
			t.Fatalf("GenerateSalt: %v", err)
		}
		hash := auth.HashPassword(uname, salt)
		if _, err := seedDB.Exec(
			`INSERT INTO accounts (username, password_hash, salt, is_gm) VALUES (?, ?, ?, 0)`,
			uname, hash, salt,
		); err != nil {
			t.Fatalf("seed account %s: %v", uname, err)
		}
	}
	_ = seedDB.Close()

	w := New(gd, st, Options{RespawnOverride: 200 * time.Millisecond})
	w.initSocial()
	srv := httptest.NewServer(w.Handler())
	t.Cleanup(func() {
		w.Close()
		srv.Close()
		_ = st.Close()
	})
	return srv, w, st
}

func loginSocialPlayer(t *testing.T, srv *httptest.Server, w *World, username, charName string, classID, channelID int) (*socialTestClient, *Session, protocol.WorldSnapshot) {
	t.Helper()
	c := dialSocialClient(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: username, Password: username})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)

	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: channelID})
	chSel := socialDecode[protocol.ChannelSelectedResp](t, c.expectType(protocol.TypeChannelSelected, 2*time.Second))

	exists := false
	for _, ch := range chSel.Characters {
		if strings.EqualFold(ch.Name, charName) {
			exists = true
			break
		}
	}
	if !exists {
		c.send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: 0, Name: charName, ClassID: classID, Gender: 1,
		})
		res := socialDecode[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
		if !res.OK {
			t.Fatalf("create char %s failed: %s", charName, res.Error)
		}
	}

	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: charName})
	sel := socialDecode[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second))
	if !sel.OK {
		t.Fatalf("select char %s failed: %s", charName, sel.Error)
	}

	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: charName})
	snap := socialDecode[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	sess := w.findSessionByCharID(snap.Self.CharID)
	if sess == nil {
		t.Fatalf("session not indexed for char %s (id=%d)", charName, snap.Self.CharID)
	}
	return c, sess, snap
}

func givePlayerItem(t *testing.T, w *World, sess *Session, itemID, count int) store.ItemInstance {
	t.Helper()
	room := w.sessionRoom(sess)
	if room == nil {
		t.Fatalf("no active room for %s", sess.CharName())
	}
	var added store.ItemInstance
	room.runLocked(func(r *MapRoom) {
		pe, ok := r.getPlayerBySession(sess)
		if !ok {
			t.Fatalf("player not in room")
		}
		added = socialAddItemToCharLocked(pe.Char, r.gameData, itemID, count)
		if err := r.store.SaveCharacter(pe.Char); err != nil {
			t.Fatalf("SaveCharacter: %v", err)
		}
		// Reload persisted UID.
		if reloaded, ok := r.store.GetCharacter(pe.Char.CharID); ok {
			pe.Char.Items = reloaded.Items
			pe.Char.SyncLegacyViews()
			for _, it := range pe.Char.Items {
				if it.ItemID == itemID && it.Slot == added.Slot && it.Container == added.Container {
					added = it
					break
				}
			}
		}
	})
	return added
}

func TestSocialChatWhisperPartyAndGuild(t *testing.T) {
	srv, w, st := setupSocialWorld(t)

	cAlice, sAlice, snapAlice := loginSocialPlayer(t, srv, w, "alice", "AliceHero", 1, 1)
	cBob, _, snapBob := loginSocialPlayer(t, srv, w, "bob", "BobMage", 2, 2) // different channel!

	// 1. Whisper offline target -> explicit error (fixes legacy silent echo bug).
	w.handleChatWhisper(sAlice, 10, mustRawJSON(t, protocol.ChatWhisper{
		ToName:   "NobodyOffline",
		FromName: "ForgedGM",
		Message:  "Alo?",
	}))
	offResp := socialDecode[protocol.ChatWhisper](t, cAlice.expectType(protocol.TypeChatWhisper, 2*time.Second))
	if offResp.OK == nil || *offResp.OK || offResp.Error == "" {
		t.Fatalf("expected explicit offline whisper error, got %+v", offResp)
	}
	if offResp.FromName != "AliceHero" {
		t.Fatalf("expected server-stamped FromName AliceHero, got %q", offResp.FromName)
	}

	// 2. Whisper cross-channel case-insensitive + anti-spoofing.
	w.handleChatWhisper(sAlice, 11, mustRawJSON(t, protocol.ChatWhisper{
		ToName:       "bobmage",
		FromName:     "Haxx0rSpoof",
		FromInGameID: 9999,
		Message:      "Oi Bob!",
	}))
	aliceEcho := socialDecode[protocol.ChatWhisper](t, cAlice.expectType(protocol.TypeChatWhisper, 2*time.Second))
	bobRecv := socialDecode[protocol.ChatWhisper](t, cBob.expectType(protocol.TypeChatWhisper, 2*time.Second))
	if aliceEcho.OK == nil || !*aliceEcho.OK || aliceEcho.FromName != "AliceHero" || aliceEcho.FromInGameID != snapAlice.Self.InGameID {
		t.Fatalf("unexpected whisper echo: %+v", aliceEcho)
	}
	if bobRecv.FromName != "AliceHero" || bobRecv.ToName != "BobMage" || bobRecv.Message != "Oi Bob!" {
		t.Fatalf("unexpected whisper delivery: %+v", bobRecv)
	}

	// 3. Blocklist prevents whisper delivery.
	if err := st.SetBlocked(snapBob.Self.CharID, snapAlice.Self.CharID, true); err != nil {
		t.Fatalf("SetBlocked: %v", err)
	}
	w.handleChatWhisper(sAlice, 12, mustRawJSON(t, protocol.ChatWhisper{
		ToName:  "BobMage",
		Message: "Spam bloqueado",
	}))
	blkResp := socialDecode[protocol.ChatWhisper](t, cAlice.expectType(protocol.TypeChatWhisper, 2*time.Second))
	if blkResp.OK == nil || *blkResp.OK || blkResp.Error == "" {
		t.Fatalf("expected blocked whisper rejection, got %+v", blkResp)
	}
	cBob.expectNoType(protocol.TypeChatWhisper, 100*time.Millisecond)

	// 4. Party chat rejected when not in party.
	w.handleChatParty(sAlice, 13, mustRawJSON(t, protocol.ChatParty{Message: "Sem party"}))
	noPartyResp := socialDecode[protocol.ChatParty](t, cAlice.expectType(protocol.TypeChatParty, 2*time.Second))
	if noPartyResp.Error == "" {
		t.Fatalf("expected error when not in party, got %+v", noPartyResp)
	}

	// 5. Guild chat rejected when not in guild, then succeeds cross-channel when in guild.
	w.handleChatGuild(sAlice, 14, mustRawJSON(t, protocol.ChatGuild{Message: "Sem guilda"}))
	noGuildResp := socialDecode[protocol.ChatGuild](t, cAlice.expectType(protocol.TypeChatGuild, 2*time.Second))
	if noGuildResp.Error == "" {
		t.Fatalf("expected error when not in guild, got %+v", noGuildResp)
	}

	g, err := st.CreateGuild("GuildaChat", snapAlice.Self.CharID, "Notice", nil)
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	if err := st.AddGuildMember(g.ID, snapBob.Self.CharID, protocol.GuildRankMember); err != nil {
		t.Fatalf("AddGuildMember: %v", err)
	}
	w.handleChatGuild(sAlice, 15, mustRawJSON(t, protocol.ChatGuild{
		SenderName: "ForgedName",
		Message:    "Ola guilda cross-channel!",
	}))
	aGuild := socialDecode[protocol.ChatGuild](t, cAlice.expectType(protocol.TypeChatGuild, 2*time.Second))
	bGuild := socialDecode[protocol.ChatGuild](t, cBob.expectType(protocol.TypeChatGuild, 2*time.Second))
	if aGuild.SenderName != "AliceHero" || aGuild.GuildID != int64(g.ID) || bGuild.Message != "Ola guilda cross-channel!" {
		t.Fatalf("unexpected guild chat: alice=%+v bob=%+v", aGuild, bGuild)
	}
}

func TestSocialPartyLifecycleExpSplitDropsAndForum(t *testing.T) {
	srv, w, _ := setupSocialWorld(t)

	cA, sA, snapA := loginSocialPlayer(t, srv, w, "alice", "PartyAlice", 1, 1)
	cB, sB, snapB := loginSocialPlayer(t, srv, w, "bob", "PartyBob", 2, 1)
	cC, sC, snapC := loginSocialPlayer(t, srv, w, "carol", "PartyCarol", 3, 1)
	cD, sD, snapD := loginSocialPlayer(t, srv, w, "dave", "PartyDave", 4, 1)
	_, sE, snapE := loginSocialPlayer(t, srv, w, "eve", "PartyEve", 1, 1)
	_ = snapE

	// 1. Invite TTL expiry test.
	pm := w.partyManager()
	pm.mu.Lock()
	pm.inviteTTL = 30 * time.Millisecond
	pm.mu.Unlock()

	w.handlePartyInvite(sA, 1, mustRawJSON(t, protocol.PartyInviteReq{TargetName: "PartyBob"}))
	cA.expectType(protocol.TypePartyState, 2*time.Second)
	cB.expectType(protocol.TypePartyState, 2*time.Second)
	time.Sleep(50 * time.Millisecond)

	w.handlePartyRespond(sB, 2, mustRawJSON(t, protocol.PartyRespondReq{InviterCharID: snapA.Self.CharID, Accept: true}))
	expResp := socialDecode[protocol.PartyStateResp](t, cB.expectType(protocol.TypePartyState, 2*time.Second))
	if expResp.OK || expResp.Error == "" {
		t.Fatalf("expected expired invite rejection, got %+v", expResp)
	}

	// Restore normal TTL and form a 4-member party (testing leader inviting 2nd, 3rd, 4th member).
	pm.mu.Lock()
	pm.inviteTTL = 60 * time.Second
	pm.mu.Unlock()

	inviteAndAccept := func(inviter *Session, ic *socialTestClient, target *Session, tc *socialTestClient, targetName string) protocol.PartyStateResp {
		t.Helper()
		w.handlePartyInvite(inviter, 10, mustRawJSON(t, protocol.PartyInviteReq{TargetName: targetName}))
		ic.expectType(protocol.TypePartyState, 2*time.Second)
		invEnv := socialDecode[protocol.PartyStateResp](t, tc.expectType(protocol.TypePartyState, 2*time.Second))
		if !invEnv.OK || invEnv.PendingInvite == nil {
			t.Fatalf("expected pending invite for %s, got %+v", targetName, invEnv)
		}
		w.handlePartyRespond(target, 11, mustRawJSON(t, protocol.PartyRespondReq{
			PartyID:       invEnv.PendingInvite.PartyID,
			InviterCharID: invEnv.PendingInvite.InviterCharID,
			Accept:        true,
		}))
		joined := socialDecode[protocol.PartyStateResp](t, tc.expectType(protocol.TypePartyState, 2*time.Second))
		if !joined.OK || joined.PartyID <= 0 {
			t.Fatalf("expected join OK for %s, got %+v", targetName, joined)
		}
		return joined
	}

	st2 := inviteAndAccept(sA, cA, sB, cB, "PartyBob")
	if len(st2.Members) != 2 || st2.LeaderCharID != snapA.Self.CharID {
		t.Fatalf("expected 2 members with Alice leader, got %+v", st2)
	}

	// Party chat works across party members.
	w.handleChatParty(sA, 12, mustRawJSON(t, protocol.ChatParty{Message: "Bora upar!"}))
	pcB := socialDecode[protocol.ChatParty](t, cB.expectType(protocol.TypeChatParty, 2*time.Second))
	if pcB.SenderName != "PartyAlice" || pcB.Message != "Bora upar!" {
		t.Fatalf("unexpected party chat: %+v", pcB)
	}

	// Party Forum: post listing while party has 2 members (monotonic global ID).
	w.handlePartyForumPost(sA, 13, mustRawJSON(t, protocol.PartyForumPostReq{
		Action: "register", Title: "Grupo Elgale", MapID: 301, MinLevel: 1, MaxLevel: 10,
	}))
	f1 := socialDecode[protocol.PartyForumStateResp](t, cA.expectType(protocol.TypePartyForumState, 2*time.Second))
	if !f1.OK || len(f1.Listings) != 1 || f1.Listings[0].ListingID <= 0 {
		t.Fatalf("expected forum listing 1, got %+v", f1)
	}
	firstListingID := f1.Listings[0].ListingID

	// Filter forum by map & level.
	w.handlePartyForumList(sE, 14, mustRawJSON(t, protocol.PartyForumListReq{MapID: 301, MinLevel: 1, MaxLevel: 5}))
	// Drain Alice/Bob/Carol/Dave states later; Eve checks filtered listing via cE? Use sC to verify list.
	w.handlePartyForumList(sC, 15, mustRawJSON(t, protocol.PartyForumListReq{MapID: 301, MinLevel: 1, MaxLevel: 5}))
	fList := socialDecode[protocol.PartyForumStateResp](t, cC.expectType(protocol.TypePartyForumState, 2*time.Second))
	if !fList.OK || len(fList.Listings) != 1 || fList.Listings[0].Title != "Grupo Elgale" {
		t.Fatalf("expected matching filtered listing, got %+v", fList)
	}

	// Invite 3rd & 4th member; reaching 4 auto-removes forum listing and blocks 5th invite!
	inviteAndAccept(sA, cA, sC, cC, "PartyCarol")
	st4 := inviteAndAccept(sA, cA, sD, cD, "PartyDave")
	if len(st4.Members) != 4 {
		t.Fatalf("expected 4 members, got %+v", st4)
	}

	// Forum listing auto-removed when party reached 4 members.
	w.handlePartyForumList(sA, 16, mustRawJSON(t, protocol.PartyForumListReq{}))
	fEmpty := socialDecode[protocol.PartyForumStateResp](t, cA.expectType(protocol.TypePartyForumState, 2*time.Second))
	if len(fEmpty.Listings) != 0 {
		t.Fatalf("expected forum listing auto-removed at 4 members, got %+v", fEmpty.Listings)
	}

	// 5th invite rejected!
	w.handlePartyInvite(sA, 17, mustRawJSON(t, protocol.PartyInviteReq{TargetName: "PartyEve"}))
	fullErr := socialDecode[protocol.PartyStateResp](t, cA.expectType(protocol.TypePartyState, 2*time.Second))
	if fullErr.OK || fullErr.Error == "" {
		t.Fatalf("expected full party error on 5th invite, got %+v", fullErr)
	}

	// 2. Leader leaves with 4 members -> party MUST NOT disband; rotates leader to Bob!
	w.handlePartyLeave(sA, 18, mustRawJSON(t, protocol.PartyLeaveReq{}))
	aLeft := socialDecode[protocol.PartyStateResp](t, cA.expectType(protocol.TypePartyState, 2*time.Second))
	if !aLeft.OK || aLeft.PartyID != 0 {
		t.Fatalf("expected Alice left cleanly, got %+v", aLeft)
	}
	// Verify Bob became leader with 3 members (Bob, Carol, Dave).
	pm.mu.Lock()
	pid := pm.charToParty[snapB.Self.CharID]
	p := pm.parties[pid]
	if p == nil || len(p.Members) != 3 || p.LeaderCharID != snapB.Self.CharID {
		pm.mu.Unlock()
		t.Fatalf("expected 3-member party rotated to Bob, got %+v", p)
	}
	pm.mu.Unlock()

	// Post new forum listing as Bob -> monotonic ID > firstListingID.
	w.handlePartyForumPost(sB, 19, mustRawJSON(t, protocol.PartyForumPostReq{
		Action: "register", Title: "Vaga 4o membro", MapID: 301,
	}))
	f2 := socialDecode[protocol.PartyForumStateResp](t, cB.expectType(protocol.TypePartyForumState, 2*time.Second))
	if !f2.OK || len(f2.Listings) != 1 || f2.Listings[0].ListingID <= firstListingID {
		t.Fatalf("expected monotonic listing ID > %d, got %+v", firstListingID, f2)
	}

	// 3. Move Bob & Carol to map 301, keep Dave on map 300 (multi-map EXP guard!).
	cB.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	cB.expectType(protocol.TypeMapChanged, 2*time.Second)
	cC.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	cC.expectType(protocol.TypeMapChanged, 2*time.Second)

	// Give Carol a higher level (Lv 10) vs Bob (Lv 1) so individual level deltas differ!
	room301 := w.Room(301)
	room301.runLocked(func(r *MapRoom) {
		if peC, ok := r.players[snapC.Self.InGameID]; ok {
			peC.Char.Level = 10
			peC.Char.Exp = 0
		}
		if peB, ok := r.players[snapB.Self.InGameID]; ok {
			peB.Char.Level = 1
			peB.Char.Exp = 0
		}
	})

	// Spawn a Lv 2 mob (100 base EXP) on map 301 and let Bob kill it.
	var mobOID int
	room301.runLocked(func(r *MapRoom) {
		oid := r.nextObjectID
		r.nextObjectID++
		mobOID = oid
		r.npcs[oid] = &NPCInstance{
			ObjectID: oid, NpcID: 21, Name: "Puma Teste", Role: "mob",
			IsHostile: true, Alive: true, Level: 2, HP: 1, MaxHP: 1, Exp: 100,
			X: 200, Y: 671, SpawnX: 200, SpawnY: 671,
		}
	})
	room301.HandleMobDamage(snapB.Self.InGameID, 20, protocol.MobDamageReq{ObjectID: mobOID})

	// Verify Bob (killer Lv1 vs mob Lv2 -> 100% + 20% = 120 EXP) & Carol (member Lv10 vs mob Lv2 -> delta=+8 -> 40% = 40 EXP).
	wantBobExp := data.CalcPartyMobExp(1, 1, 2, 100, true)    // 120
	wantCarolExp := data.CalcPartyMobExp(1, 10, 2, 100, false) // 40
	if wantBobExp != 120 || wantCarolExp != 40 {
		t.Fatalf("unexpected expected party exp constants: bob=%d carol=%d", wantBobExp, wantCarolExp)
	}

	bExp := socialDecode[protocol.PlayerExp](t, cB.expectType(protocol.TypePlayerExp, 2*time.Second))
	cExp := socialDecode[protocol.PlayerExp](t, cC.expectType(protocol.TypePlayerExp, 2*time.Second))
	if bExp.Gained != wantBobExp {
		t.Fatalf("expected Bob killer EXP=%d, got %d", wantBobExp, bExp.Gained)
	}
	if cExp.Gained != wantCarolExp {
		t.Fatalf("expected Carol individual-delta EXP=%d, got %d", wantCarolExp, cExp.Gained)
	}
	// Multi-map guard: Dave is on map 300 -> MUST receive 0 EXP!
	cD.expectNoType(protocol.TypePlayerExp, 150*time.Millisecond)
	snapDInfo, _ := w.Room(300).PlayerSnapshot(snapD.Self.InGameID)
	if snapDInfo.Char.Exp != 0 {
		t.Fatalf("expected Dave on another map to gain 0 EXP, got %d", snapDInfo.Char.Exp)
	}

	// 4. DropsMethod: RoundRobin rotates ownership between Bob & Carol on map 301!
	w.handlePartyLootMode(sB, 21, mustRawJSON(t, protocol.PartyLootModeReq{
		DropsMethod: protocol.LootModeRoundRobin, PaymentMethod: protocol.PaymentModeSplit,
	}))
	time.Sleep(30 * time.Millisecond)

	now := time.Now()
	var d1, d2 *DropInstance
	room301.runLocked(func(r *MapRoom) {
		peB := r.players[snapB.Self.InGameID]
		peC := r.players[snapC.Self.InGameID]
		peB.Char.X, peB.Char.Y = 200, 671
		peC.Char.X, peC.Char.Y = 205, 671
		var err error
		d1, err = r.spawnMobDropLocked(peB, 380, 1, 200, 671, now)
		if err != nil {
			t.Fatalf("spawnMobDropLocked d1: %v", err)
		}
		d2, err = r.spawnMobDropLocked(peB, 380, 1, 200, 671, now)
		if err != nil {
			t.Fatalf("spawnMobDropLocked d2: %v", err)
		}
	})
	if d1.OwnerInGameID == d2.OwnerInGameID || d1.LootMode != protocol.LootModeRoundRobin {
		t.Fatalf("expected RoundRobin to rotate drop owners, got d1=%+v d2=%+v", d1, d2)
	}
	// Non-owner cannot pick up d1 during TTRO.
	otherID := snapC.Self.InGameID
	if d1.OwnerInGameID == snapC.Self.InGameID {
		otherID = snapB.Self.InGameID
	}
	if _, err := room301.PickupDropRaw(otherID, d1.ObjectID, DropPickupMaxDist, now.Add(5*time.Second)); !errors.Is(err, ErrDropOwnedByOther) {
		t.Fatalf("expected ErrDropOwnedByOther in RoundRobin TTRO, got %v", err)
	}
	// Assigned owner CAN pick up d1 during TTRO.
	if _, err := room301.PickupDropRaw(d1.OwnerInGameID, d1.ObjectID, DropPickupMaxDist, now.Add(5*time.Second)); err != nil {
		t.Fatalf("expected assigned RoundRobin owner pickup to succeed, got %v", err)
	}

	// LeaderOnly mode assigns drops strictly to leader (Bob).
	w.handlePartyLootMode(sB, 22, mustRawJSON(t, protocol.PartyLootModeReq{
		DropsMethod: protocol.LootModeLeaderOnly, PaymentMethod: protocol.PaymentModePicker,
	}))
	var dLeader *DropInstance
	room301.runLocked(func(r *MapRoom) {
		peC := r.players[snapC.Self.InGameID]
		var err error
		dLeader, err = r.spawnMobDropLocked(peC, 380, 1, 200, 671, now)
		if err != nil {
			t.Fatalf("spawnMobDropLocked LeaderOnly: %v", err)
		}
	})
	if dLeader.OwnerInGameID != snapB.Self.InGameID {
		t.Fatalf("expected LeaderOnly drop owned by Bob (%d), got %d", snapB.Self.InGameID, dLeader.OwnerInGameID)
	}

	// 5. Disconnect cleanup: Dave disconnects -> 2 members left (Bob+Carol); Carol leaves -> party disbands & forum expires!
	cD.closeNow()
	time.Sleep(60 * time.Millisecond)
	w.handlePartyLeave(sC, 23, mustRawJSON(t, protocol.PartyLeaveReq{}))
	cB.expectType(protocol.TypePartyState, 2*time.Second)

	pm.mu.Lock()
	remainingParties := len(pm.parties)
	remainingForum := len(pm.forumListings)
	pm.mu.Unlock()
	if remainingParties != 0 || remainingForum != 0 {
		t.Fatalf("expected party disbanded and forum cleared, got parties=%d forum=%d", remainingParties, remainingForum)
	}
}

func TestSocialFriendsSQLAndPresence(t *testing.T) {
	srv, w, st := setupSocialWorld(t)

	cA, sA, snapA := loginSocialPlayer(t, srv, w, "alice", "FriendAlice", 1, 1)
	cB, sB, snapB := loginSocialPlayer(t, srv, w, "bob", "FriendBob", 2, 2)

	// With 0 friends and 0 blocked, world.enter emits no unsolicited friend.state (v1.0.0 compat);
	// explicit friend.list always returns the empty list cleanly.
	cA.expectNoType(protocol.TypeFriendState, 80*time.Millisecond)
	w.handleFriendList(sA, 100, mustRawJSON(t, protocol.FriendListReq{}))
	listA := socialDecode[protocol.FriendStateResp](t, cA.expectType(protocol.TypeFriendState, 2*time.Second))
	if !listA.OK || listA.Event != "list" || len(listA.Friends) != 0 {
		t.Fatalf("unexpected explicit friend.list for Alice: %+v", listA)
	}

	// Invite -> accept mutual friendship.
	w.handleFriendInvite(sA, 1, mustRawJSON(t, protocol.FriendInviteReq{TargetName: "FriendBob"}))
	cA.expectType(protocol.TypeFriendState, 2*time.Second)
	bInv := socialDecode[protocol.FriendStateResp](t, cB.expectType(protocol.TypeFriendState, 2*time.Second))
	if !bInv.OK || bInv.PendingInvite == nil || bInv.PendingInvite.FromCharID != snapA.Self.CharID {
		t.Fatalf("expected friend invite on Bob, got %+v", bInv)
	}

	w.handleFriendRespond(sB, 2, mustRawJSON(t, protocol.FriendRespondReq{FromCharID: snapA.Self.CharID, Accept: true}))
	bAdded := socialDecode[protocol.FriendStateResp](t, cB.expectType(protocol.TypeFriendState, 2*time.Second))
	aAdded := socialDecode[protocol.FriendStateResp](t, cA.expectType(protocol.TypeFriendState, 2*time.Second))
	if len(bAdded.Friends) != 1 || !bAdded.Friends[0].Online || bAdded.Friends[0].Name != "FriendAlice" {
		t.Fatalf("expected Bob friend list with online Alice, got %+v", bAdded)
	}
	if len(aAdded.Friends) != 1 || !aAdded.Friends[0].Online || aAdded.Friends[0].Name != "FriendBob" {
		t.Fatalf("expected Alice friend list with online Bob, got %+v", aAdded)
	}

	// Verify persisted bidirectionally in SQLite.
	fA, _ := st.ListFriends(snapA.Self.CharID)
	fB, _ := st.ListFriends(snapB.Self.CharID)
	if len(fA) != 1 || fA[0] != snapB.Self.CharID || len(fB) != 1 || fB[0] != snapA.Self.CharID {
		t.Fatalf("expected mutual SQL friends, got fA=%v fB=%v", fA, fB)
	}

	// Bob disconnects -> Alice receives friend.status online=false!
	cB.closeNow()
	offNotify := socialDecode[protocol.FriendStatusNotify](t, cA.expectType(protocol.TypeFriendStatus, 2*time.Second))
	if offNotify.CharID != snapB.Self.CharID || offNotify.Online {
		t.Fatalf("expected friend.status offline for Bob, got %+v", offNotify)
	}

	// Bob reconnects -> receives initial friend.state with Alice online=true, and Alice gets friend.status online=true!
	cB2, _, _ := loginSocialPlayer(t, srv, w, "bob", "FriendBob", 2, 2)
	bInit2 := socialDecode[protocol.FriendStateResp](t, cB2.expectType(protocol.TypeFriendState, 2*time.Second))
	if len(bInit2.Friends) != 1 || !bInit2.Friends[0].Online {
		t.Fatalf("expected Bob re-login friend.state with Alice online=true, got %+v", bInit2)
	}
	onNotify := socialDecode[protocol.FriendStatusNotify](t, cA.expectType(protocol.TypeFriendStatus, 2*time.Second))
	if onNotify.CharID != snapB.Self.CharID || !onNotify.Online {
		t.Fatalf("expected friend.status online=true for Bob, got %+v", onNotify)
	}

	// Mutual remove.
	w.handleFriendRemove(sA, 3, mustRawJSON(t, protocol.FriendRemoveReq{TargetCharID: snapB.Self.CharID}))
	aRem := socialDecode[protocol.FriendStateResp](t, cA.expectType(protocol.TypeFriendState, 2*time.Second))
	bRem := socialDecode[protocol.FriendStateResp](t, cB2.expectType(protocol.TypeFriendState, 2*time.Second))
	if len(aRem.Friends) != 0 || len(bRem.Friends) != 0 {
		t.Fatalf("expected mutual remove to clear both lists, got a=%+v b=%+v", aRem, bRem)
	}
}

func TestSocialGuildRBACCreateStoneAndCrossChannel(t *testing.T) {
	srv, w, st := setupSocialWorld(t)

	cA, sA, snapA := loginSocialPlayer(t, srv, w, "alice", "GuildMasterA", 1, 1)
	cB, sB, snapB := loginSocialPlayer(t, srv, w, "bob", "GuildMemberB", 2, 2) // cross-channel!
	cC, sC, snapC := loginSocialPlayer(t, srv, w, "carol", "GuildMemberC", 3, 1)

	// 1. Creating guild WITHOUT item 1675 (GuildUnionStone) MUST fail!
	w.handleGuildCreate(sA, 1, mustRawJSON(t, protocol.GuildCreateReq{Name: "OrdemElgale", Notice: "Bem-vindos!"}))
	noStone := socialDecode[protocol.GuildStateResp](t, cA.expectType(protocol.TypeGuildState, 2*time.Second))
	if noStone.OK || noStone.Error == "" {
		t.Fatalf("expected guild.create without item 1675 to fail, got %+v", noStone)
	}

	// 2. Grant item 1675, create guild -> consumes 1675 atomically and sets PlayerEntity.GuildID/GuildName!
	givePlayerItem(t, w, sA, protocol.ItemIDGuildUnionStone, 1)
	w.handleGuildCreate(sA, 2, mustRawJSON(t, protocol.GuildCreateReq{Name: "OrdemElgale", Notice: "Unidos por Elgale!"}))
	created := socialDecode[protocol.GuildStateResp](t, cA.expectType(protocol.TypeGuildState, 2*time.Second))
	if !created.OK || created.GuildID <= 0 || created.LeaderCharID != snapA.Self.CharID || len(created.Members) != 1 || created.Members[0].Rank != protocol.GuildRankMaster {
		t.Fatalf("unexpected guild.create result: %+v", created)
	}
	snapInfoA, _ := w.Room(300).PlayerSnapshot(snapA.Self.InGameID)
	if snapInfoA.GuildID != int(created.GuildID) || snapInfoA.GuildName != "OrdemElgale" {
		t.Fatalf("expected PlayerEntity GuildID/GuildName synced, got id=%d name=%q", snapInfoA.GuildID, snapInfoA.GuildName)
	}
	if socialHasItemInCharLocked(snapInfoA.Char, protocol.ItemIDGuildUnionStone, 0, 1) {
		t.Fatalf("expected item 1675 consumed after guild creation")
	}

	// Duplicate case-insensitive guild name MUST fail without consuming Bob's stone!
	givePlayerItem(t, w, sB, protocol.ItemIDGuildUnionStone, 1)
	w.handleGuildCreate(sB, 3, mustRawJSON(t, protocol.GuildCreateReq{Name: "ordemelgale"}))
	dupResp := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	if dupResp.OK || dupResp.Error == "" {
		t.Fatalf("expected duplicate guild name failure, got %+v", dupResp)
	}
	snapInfoB, _ := w.Room(300).PlayerSnapshot(snapB.Self.InGameID)
	if !socialHasItemInCharLocked(snapInfoB.Char, protocol.ItemIDGuildUnionStone, 0, 1) {
		t.Fatalf("expected Bob's item 1675 NOT consumed on failed duplicate guild creation")
	}

	// 3. Invite Bob (cross-channel) -> Bob accepts -> Member (rank 1) cannot invite Carol!
	w.handleGuildInvite(sA, 4, mustRawJSON(t, protocol.GuildInviteReq{TargetName: "GuildMemberB"}))
	cA.expectType(protocol.TypeGuildState, 2*time.Second)
	bInv := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	if !bInv.OK || bInv.PendingInvite == nil {
		t.Fatalf("expected guild invite on Bob, got %+v", bInv)
	}
	w.handleGuildRespond(sB, 5, mustRawJSON(t, protocol.GuildRespondReq{GuildID: created.GuildID, Accept: true}))
	bJoined := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	cA.expectType(protocol.TypeGuildState, 2*time.Second)
	if !bJoined.OK || len(bJoined.Members) != 2 {
		t.Fatalf("expected 2 members after Bob joined, got %+v", bJoined)
	}

	// RBAC: Rank 1 Member cannot invite.
	w.handleGuildInvite(sB, 6, mustRawJSON(t, protocol.GuildInviteReq{TargetName: "GuildMemberC"}))
	rbacErr := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	if rbacErr.OK || rbacErr.Error == "" {
		t.Fatalf("expected RBAC rejection for rank 1 invite, got %+v", rbacErr)
	}

	// Master promotes Bob to ViceMaster (rank 4) -> Bob CAN invite Carol and expel Carol, but CANNOT disband!
	w.handleGuildPromote(sA, 7, mustRawJSON(t, protocol.GuildPromoteReq{TargetCharID: snapB.Self.CharID, NewRank: protocol.GuildRankViceMaster}))
	cA.expectType(protocol.TypeGuildState, 2*time.Second)
	cB.expectType(protocol.TypeGuildState, 2*time.Second)

	w.handleGuildDisband(sB, 8, mustRawJSON(t, protocol.GuildDisbandReq{}))
	disbandDenied := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	if disbandDenied.OK || disbandDenied.Error == "" {
		t.Fatalf("expected ViceMaster disband rejected by RBAC, got %+v", disbandDenied)
	}

	w.handleGuildInvite(sB, 9, mustRawJSON(t, protocol.GuildInviteReq{TargetName: "GuildMemberC"}))
	cB.expectType(protocol.TypeGuildState, 2*time.Second)
	cC.expectType(protocol.TypeGuildState, 2*time.Second)
	w.handleGuildRespond(sC, 10, mustRawJSON(t, protocol.GuildRespondReq{GuildID: created.GuildID, Accept: true}))
	cJoined := socialDecode[protocol.GuildStateResp](t, cC.expectType(protocol.TypeGuildState, 2*time.Second))
	cA.expectType(protocol.TypeGuildState, 2*time.Second)
	cB.expectType(protocol.TypeGuildState, 2*time.Second)
	if !cJoined.OK || len(cJoined.Members) != 3 {
		t.Fatalf("expected 3 members after Carol joined, got %+v", cJoined)
	}

	// ViceMaster expels Carol (rank 1 < 4).
	w.handleGuildExpel(sB, 11, mustRawJSON(t, protocol.GuildExpelReq{TargetCharID: snapC.Self.CharID}))
	cExpelled := socialDecode[protocol.GuildStateResp](t, cC.expectType(protocol.TypeGuildState, 2*time.Second))
	cB.expectType(protocol.TypeGuildState, 2*time.Second)
	cA.expectType(protocol.TypeGuildState, 2*time.Second)
	if !cExpelled.OK || cExpelled.Event != "expelled" || cExpelled.GuildID != 0 {
		t.Fatalf("expected Carol expelled cleanly, got %+v", cExpelled)
	}

	// Transfer leadership Alice -> Bob, then Alice leaves, then Bob disbands!
	w.handleGuildTransfer(sA, 12, mustRawJSON(t, protocol.GuildTransferReq{TargetCharID: snapB.Self.CharID}))
	trResp := socialDecode[protocol.GuildStateResp](t, cA.expectType(protocol.TypeGuildState, 2*time.Second))
	cB.expectType(protocol.TypeGuildState, 2*time.Second)
	if !trResp.OK || trResp.LeaderCharID != snapB.Self.CharID {
		t.Fatalf("expected leadership transferred to Bob, got %+v", trResp)
	}

	w.handleGuildLeave(sA, 13, mustRawJSON(t, protocol.GuildLeaveReq{}))
	aLeft := socialDecode[protocol.GuildStateResp](t, cA.expectType(protocol.TypeGuildState, 2*time.Second))
	cB.expectType(protocol.TypeGuildState, 2*time.Second)
	if !aLeft.OK || aLeft.GuildID != 0 {
		t.Fatalf("expected Alice left guild after transfer, got %+v", aLeft)
	}

	w.handleGuildDisband(sB, 14, mustRawJSON(t, protocol.GuildDisbandReq{}))
	bDisband := socialDecode[protocol.GuildStateResp](t, cB.expectType(protocol.TypeGuildState, 2*time.Second))
	if !bDisband.OK || bDisband.Event != "disbanded" || bDisband.GuildID != 0 {
		t.Fatalf("expected guild disbanded, got %+v", bDisband)
	}
	if _, exists, _ := st.GetGuildByID(int(created.GuildID)); exists {
		t.Fatalf("expected guild removed from SQLite after disband")
	}
}

func TestSocialPetsSummonFeedEvolveAntiP2WLootAndDecay(t *testing.T) {
	srv, w, st := setupSocialWorld(t)

	cA, sA, snapA := loginSocialPlayer(t, srv, w, "alice", "PetOwnerA", 1, 1)
	cB, _, snapB := loginSocialPlayer(t, srv, w, "bob", "PetWatcherB", 2, 1)
	cA.expectType(protocol.TypePlayerAppear, 2*time.Second)

	// Insert a non-P2W Black Draco pet (pet_id=10, item=3933) at Lv 9, Exp 75, Satiety 2.
	petUID, err := st.UpsertPet(store.StoredPet{
		CharID:    snapA.Self.CharID,
		PetItemID: 3933,
		PetID:     10,
		Name:      "Black Draco",
		Level:     9,
		Exp:       75,
		Satiety:   2,
		IsActive:  false,
	})
	if err != nil {
		t.Fatalf("UpsertPet: %v", err)
	}

	// 1. Pet loot without summoned pet MUST fail!
	room := w.Room(300)
	now := time.Now()
	dNear, err := room.SpawnDrop(380, 3, snapA.Self.X+10, snapA.Self.Y, snapA.Self.InGameID, now)
	if err != nil {
		t.Fatalf("SpawnDrop near: %v", err)
	}
	w.handlePetLoot(sA, 1, mustRawJSON(t, protocol.PetLootReq{DropObjectID: dNear.ObjectID}))
	noPetLoot := socialDecode[protocol.DropPickupResp](t, cA.expectType(protocol.TypeDropPickup, 2*time.Second))
	if noPetLoot.OK || noPetLoot.Error == "" {
		t.Fatalf("expected pet.loot without active pet to fail, got %+v", noPetLoot)
	}

	// 2. Summon pet -> replicates ActivePet to PlayerEntity & broadcasts to Bob!
	w.handlePetSummon(sA, 2, mustRawJSON(t, protocol.PetSummonReq{PetUID: petUID}))
	sumA := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	sumB := socialDecode[protocol.PetStateResp](t, cB.expectType(protocol.TypePetState, 2*time.Second))
	if !sumA.OK || sumA.ActivePet == nil || sumA.ActivePet.PetID != 10 || sumB.ActivePet == nil {
		t.Fatalf("unexpected summon state: a=%+v b=%+v", sumA, sumB)
	}
	snapInfoA, _ := room.PlayerSnapshot(snapA.Self.InGameID)
	if snapInfoA.ActivePet == nil || snapInfoA.ActivePet.UID != petUID {
		t.Fatalf("expected ActivePet replicated on PlayerEntity, got %+v", snapInfoA.ActivePet)
	}

	// 3. Anti-P2W: 4479 Super Pet Food MUST be strictly rejected!
	w.handlePetFeed(sA, 3, mustRawJSON(t, protocol.PetFeedReq{PetUID: petUID, FoodItemID: 4479}))
	p2wFeed := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if p2wFeed.OK || p2wFeed.Error == "" {
		t.Fatalf("expected anti-P2W rejection for item 4479 Super Pet Food, got %+v", p2wFeed)
	}

	// 4. Fair Pet Food (3934): restores +20 satiety, levels 9->10, and evolves 10 Black Draco -> 11 Black Dracan!
	givePlayerItem(t, w, sA, protocol.ItemIDPetFood, 2)
	w.handlePetFeed(sA, 4, mustRawJSON(t, protocol.PetFeedReq{PetUID: petUID, FoodItemID: protocol.ItemIDPetFood}))
	cA.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	fed := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if !fed.OK || fed.Event != "evolved" || fed.ActivePet == nil || fed.ActivePet.Level != 10 || fed.ActivePet.PetID != 11 || fed.ActivePet.Satiety != 22 {
		t.Fatalf("expected fed+evolved pet (Lv10, PetID=11, Satiety=22), got %+v", fed)
	}

	// 5. Pet auto-loot respects distance (<=160px) and TTRO ownership!
	dFar, _ := room.SpawnDrop(380, 1, snapA.Self.X+500, snapA.Self.Y, snapA.Self.InGameID, now)
	w.handlePetLoot(sA, 5, mustRawJSON(t, protocol.PetLootReq{DropObjectID: dFar.ObjectID}))
	farResp := socialDecode[protocol.DropPickupResp](t, cA.expectType(protocol.TypeDropPickup, 2*time.Second))
	if farResp.OK || farResp.Error == "" {
		t.Fatalf("expected pet.loot distant drop rejected, got %+v", farResp)
	}

	dOthers, _ := room.SpawnDrop(380, 1, snapA.Self.X+5, snapA.Self.Y, snapB.Self.InGameID, now)
	w.handlePetLoot(sA, 6, mustRawJSON(t, protocol.PetLootReq{DropObjectID: dOthers.ObjectID}))
	ttroResp := socialDecode[protocol.DropPickupResp](t, cA.expectType(protocol.TypeDropPickup, 2*time.Second))
	if ttroResp.OK || ttroResp.Error == "" {
		t.Fatalf("expected pet.loot TTRO drop owned by Bob rejected, got %+v", ttroResp)
	}

	// Valid nearby drop owned by Alice succeeds!
	w.handlePetLoot(sA, 7, mustRawJSON(t, protocol.PetLootReq{DropObjectID: dNear.ObjectID}))
	okLoot := socialDecode[protocol.DropPickupResp](t, cA.expectType(protocol.TypeDropPickup, 2*time.Second))
	cA.expectType(protocol.TypeInventoryUpdate, 2*time.Second)
	cB.expectType(protocol.TypeDropDisappear, 2*time.Second)
	if !okLoot.OK || okLoot.ItemID != 380 || okLoot.Amount != 3 {
		t.Fatalf("expected pet.loot valid drop OK, got %+v", okLoot)
	}

	// 6. Satiety decay tick: advancing 22 minutes decays satiety 22 -> 0 and auto-dismisses!
	pm := w.petManager()
	pm.mu.Lock()
	baseTime := pm.lastDecayAt[snapA.Self.CharID]
	pm.mu.Unlock()

	w.TickPetSatiety(baseTime.Add(5 * time.Minute))
	decayed := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if !decayed.OK || decayed.ActivePet == nil || decayed.ActivePet.Satiety != 17 {
		t.Fatalf("expected satiety decayed from 22 to 17, got %+v", decayed)
	}

	w.TickPetSatiety(baseTime.Add(22 * time.Minute))
	autoDismiss := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if !autoDismiss.OK || autoDismiss.Event != "hungry_dismissed" || autoDismiss.ActivePet != nil {
		t.Fatalf("expected hungry_dismissed at satiety 0, got %+v", autoDismiss)
	}

	// Summoning hungry pet (satiety == 0) MUST be rejected!
	w.handlePetSummon(sA, 8, mustRawJSON(t, protocol.PetSummonReq{PetUID: petUID}))
	hungryErr := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if hungryErr.OK || hungryErr.Error == "" {
		t.Fatalf("expected summon rejected at satiety 0, got %+v", hungryErr)
	}

	// Dismiss handler sanity check.
	w.handlePetDismiss(sA, 9, mustRawJSON(t, protocol.PetDismissReq{}))
	dism := socialDecode[protocol.PetStateResp](t, cA.expectType(protocol.TypePetState, 2*time.Second))
	if !dism.OK || dism.Event != "dismissed" {
		t.Fatalf("expected dismiss OK, got %+v", dism)
	}
	_ = fmt.Sprintf("verified pet uid=%d", petUID)
}

package world_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"wonder-world/server/internal/data"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/store"
	"wonder-world/server/internal/world"
)

type testClient struct {
	t      *testing.T
	conn   *websocket.Conn
	seq    int
	recvCh chan protocol.Envelope
	closed chan struct{}
}

func dialTestClient(t *testing.T, srv *httptest.Server) *testClient {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial %s failed: %v", wsURL, err)
	}
	tc := &testClient{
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

func (c *testClient) send(msgType string, payload any) int {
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

func (c *testClient) recv(timeout time.Duration) (protocol.Envelope, bool) {
	c.t.Helper()
	select {
	case env := <-c.recvCh:
		return env, true
	case <-time.After(timeout):
		return protocol.Envelope{}, false
	}
}

func (c *testClient) expectType(expected string, timeout time.Duration) protocol.Envelope {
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

func (c *testClient) assertNoMessage(wait time.Duration) {
	c.t.Helper()
	if env, ok := c.recv(wait); ok {
		c.t.Fatalf("expected NO message, but got %s: %s", env.Type, string(env.Payload))
	}
}

func decodePayload[T any](t *testing.T, env protocol.Envelope) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(env.Payload, &v); err != nil {
		t.Fatalf("decode payload for %s: %v (raw: %s)", env.Type, err, string(env.Payload))
	}
	return v
}

func setupTestServer(t *testing.T, dbPath string, opts world.Options) (*httptest.Server, *world.World) {
	t.Helper()
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := world.New(gd, st, opts)
	srv := httptest.NewServer(w.Handler())
	t.Cleanup(func() {
		w.Close()
		srv.Close()
		_ = st.Close()
	})
	return srv, w
}

func TestHealthEndpoint(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "health.json")
	srv, _ := setupTestServer(t, dbPath, world.Options{})

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status=ok, got %+v", body)
	}
}

func TestAuthChannelAndAllFourClassesCreation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "auth_chars.json")
	srv, _ := setupTestServer(t, dbPath, world.Options{})
	c := dialTestClient(t, srv)

	// 1. Login: account_not_exist (code=1)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "naoexiste", Password: "123"})
	errEnv := c.expectType(protocol.TypeAuthError, 2*time.Second)
	authErr := decodePayload[protocol.AuthError](t, errEnv)
	if authErr.Code != protocol.AuthCodeAccountNotExist || authErr.Reason != "account_not_exist" {
		t.Fatalf("expected code 1 account_not_exist, got %+v", authErr)
	}

	// 2. Login: wrong_password (code=2)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "wrong"})
	errEnv = c.expectType(protocol.TypeAuthError, 2*time.Second)
	authErr = decodePayload[protocol.AuthError](t, errEnv)
	if authErr.Code != protocol.AuthCodeWrongPassword || authErr.Reason != "wrong_password" {
		t.Fatalf("expected code 2 wrong_password, got %+v", authErr)
	}

	// 3. Login: ok (dummy)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	okEnv := c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	loginOK := decodePayload[protocol.AuthLoginOK](t, okEnv)
	if loginOK.Code != 0 || loginOK.Username != "dummy" || loginOK.IsGM || len(loginOK.Servers) < 2 {
		t.Fatalf("unexpected login_ok: %+v", loginOK)
	}

	// 4. Channel list & select
	c.send(protocol.TypeChannelList, map[string]any{})
	chList := decodePayload[protocol.ChannelListResp](t, c.expectType(protocol.TypeChannelList, 2*time.Second))
	if len(chList.Servers) < 2 || chList.Servers[0].Name != "Windus" {
		t.Fatalf("unexpected channel.list: %+v", chList)
	}

	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	chSel := decodePayload[protocol.ChannelSelectedResp](t, c.expectType(protocol.TypeChannelSelected, 2*time.Second))
	if chSel.WorldName != "Windus" || chSel.ChannelLabel != "CH.A - 01" || chSel.MaxSlots != 3 {
		t.Fatalf("unexpected channel.selected: %+v", chSel)
	}

	// 5. Name check & create all 4 classes (3 on dummy + 1 on wk3r)
	c.send(protocol.TypeCharCheckName, protocol.CharCheckNameReq{Name: "EspadaUm"})
	chk := decodePayload[protocol.CharCheckNameResult](t, c.expectType(protocol.TypeCharCheckNameResult, 2*time.Second))
	if !chk.Available || chk.Code != 0 {
		t.Fatalf("expected EspadaUm available, got %+v", chk)
	}

	dummyClasses := []struct {
		slot     int
		name     string
		classID  int
		wantName string
		gender   int
	}{
		{0, "EspadaUm", 1, "Espadachim", 1},
		{1, "MagaDois", 2, "Mago", 2},
		{2, "LadinoTres", 3, "Ladino", 1},
	}
	for _, tc := range dummyClasses {
		c.send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: tc.slot, Name: tc.name, ClassID: tc.classID, Gender: tc.gender,
		})
		res := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
		if !res.OK || res.Character == nil || res.Character.ClassName != tc.wantName || res.Character.MapID != 300 {
			t.Fatalf("create %s failed: %+v", tc.name, res)
		}
	}

	// 6. Reject duplicate name (case-insensitive) on another account (wk3r) and create class 4 (Batedor)
	cGM := dialTestClient(t, srv)
	cGM.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "wk3r", Password: "wk3r"})
	gmOK := decodePayload[protocol.AuthLoginOK](t, cGM.expectType(protocol.TypeAuthLoginOK, 2*time.Second))
	if !gmOK.IsGM {
		t.Fatalf("expected wk3r is_gm=true")
	}
	cGM.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	cGM.expectType(protocol.TypeChannelSelected, 2*time.Second)

	// Duplicate check
	cGM.send(protocol.TypeCharCheckName, protocol.CharCheckNameReq{Name: "espadaum"})
	dupChk := decodePayload[protocol.CharCheckNameResult](t, cGM.expectType(protocol.TypeCharCheckNameResult, 2*time.Second))
	if dupChk.Available || dupChk.Code != protocol.NameCodeTaken {
		t.Fatalf("expected duplicate name rejected, got %+v", dupChk)
	}

	// Duplicate create rejected
	cGM.send(protocol.TypeCharCreate, protocol.CharCreateReq{
		Slot: 0, Name: "ESPADAUM", ClassID: 4, Gender: 2,
	})
	dupCreate := decodePayload[protocol.CharCreatedResp](t, cGM.expectType(protocol.TypeCharCreated, 2*time.Second))
	if dupCreate.OK {
		t.Fatalf("expected duplicate create to fail, got %+v", dupCreate)
	}

	// Valid class 4 (Batedor) on wk3r
	cGM.send(protocol.TypeCharCreate, protocol.CharCreateReq{
		Slot: 0, Name: "BatedorGM", ClassID: 4, Gender: 2,
	})
	bRes := decodePayload[protocol.CharCreatedResp](t, cGM.expectType(protocol.TypeCharCreated, 2*time.Second))
	if !bRes.OK || bRes.Character == nil || bRes.Character.ClassName != "Batedor" {
		t.Fatalf("create Batedor failed: %+v", bRes)
	}

	// 7. Select & delete test on slot 2 of dummy
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "EspadaUm"})
	sel := decodePayload[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second))
	if !sel.OK || sel.MapID != 300 || sel.Name != "EspadaUm" {
		t.Fatalf("char.select failed: %+v", sel)
	}

	c.send(protocol.TypeCharDelete, protocol.CharDeleteReq{Slot: 2, Name: "LadinoTres"})
	del := decodePayload[protocol.CharDeletedResp](t, c.expectType(protocol.TypeCharDeleted, 2*time.Second))
	if !del.OK || del.Slot != 2 {
		t.Fatalf("char.delete failed: %+v", del)
	}

	// Enter Map 300
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "EspadaUm"})
	snap := decodePayload[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	if snap.MapID != 300 || snap.Self.InGameID < 500 || snap.TutorialStep != 1 {
		t.Fatalf("unexpected world.snapshot: %+v", snap)
	}
}

func TestTwoClientsBroadcastDashChatNpcUnicastCombatAndPersistence(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "e2e_world.json")
	srv, _ := setupTestServer(t, dbPath, world.Options{RespawnOverride: 300 * time.Millisecond})

	// Helper to login, select channel, create char, enter Map 300.
	enter := func(user, pass, charName string, classID int) (*testClient, protocol.WorldSnapshot) {
		c := dialTestClient(t, srv)
		c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: user, Password: pass})
		c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
		c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
		c.expectType(protocol.TypeChannelSelected, 2*time.Second)
		c.send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: 0, Name: charName, ClassID: classID, Gender: 1,
		})
		cr := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
		if !cr.OK {
			t.Fatalf("create %s failed: %+v", charName, cr)
		}
		c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: charName})
		c.expectType(protocol.TypeCharSelected, 2*time.Second)
		c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: charName})
		snap := decodePayload[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
		return c, snap
	}

	// Client A (GM wk3r) enters Map 300 first.
	clientA, snapA := enter("wk3r", "wk3r", "GmObserver", 1)
	// Client B (dummy) enters Map 300 second -> A must receive player.appear, B sees A in snapshot.players.
	clientB, snapB := enter("dummy", "dummy", "DummyHero", 1)
	if len(snapB.Players) != 1 || snapB.Players[0].InGameID != snapA.Self.InGameID {
		t.Fatalf("expected B to see A in snapshot.players, got %+v", snapB.Players)
	}
	appear := decodePayload[protocol.PlayerAppear](t, clientA.expectType(protocol.TypePlayerAppear, 2*time.Second))
	if appear.InGameID != snapB.Self.InGameID || appear.Name != "DummyHero" {
		t.Fatalf("unexpected player.appear on A: %+v", appear)
	}

	// 1. Move broadcast: B moves -> A receives player.move, B gets NO echo.
	clientB.send(protocol.TypePlayerMove, protocol.PlayerMove{
		X: 350, Y: 606, VX: 140, VY: 0, Facing: 1, State: "walk",
	})
	mv := decodePayload[protocol.PlayerMove](t, clientA.expectType(protocol.TypePlayerMove, 2*time.Second))
	if mv.InGameID != snapB.Self.InGameID || mv.X != 350 {
		t.Fatalf("unexpected player.move broadcast: %+v", mv)
	}
	clientB.assertNoMessage(100 * time.Millisecond)

	// 2. Dash double-broadcast (docs/21 §5.4): B dashes -> A receives player.dash FOLLOWED BY player.move!
	clientB.send(protocol.TypePlayerDash, protocol.PlayerDash{
		Direction: 1, X: 520, Y: 606, Flag: 1,
	})
	env1, ok1 := clientA.recv(2 * time.Second)
	env2, ok2 := clientA.recv(2 * time.Second)
	if !ok1 || !ok2 || env1.Type != protocol.TypePlayerDash || env2.Type != protocol.TypePlayerMove {
		t.Fatalf("expected dash followed by move on A, got (%v %s) then (%v %s)", ok1, env1.Type, ok2, env2.Type)
	}
	dashP := decodePayload[protocol.PlayerDash](t, env1)
	dashMv := decodePayload[protocol.PlayerMove](t, env2)
	if dashP.X != 520 || dashMv.X != 520 {
		t.Fatalf("expected dash+move at X=520, got dash=%+v move=%+v", dashP, dashMv)
	}

	// 3. Chat rules (docs/21 §5.1):
	// 3a. Without " : " -> SILENT discard.
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "Mensagem sem separador"})
	clientA.assertNoMessage(150 * time.Millisecond)
	clientB.assertNoMessage(100 * time.Millisecond)

	// 3b. Trailing ":" without space -> SILENT discard.
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "DummyHero :"})
	clientA.assertNoMessage(150 * time.Millisecond)

	// 3c. With exact " : " -> broadcast chat.message to both.
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "DummyHero : Olá Elgale!"})
	chatA := decodePayload[protocol.ChatMessage](t, clientA.expectType(protocol.TypeChatMessage, 2*time.Second))
	chatB := decodePayload[protocol.ChatMessage](t, clientB.expectType(protocol.TypeChatMessage, 2*time.Second))
	if chatA.Text != "DummyHero : Olá Elgale!" || chatB.SenderInGameID != snapB.Self.InGameID {
		t.Fatalf("unexpected chat.message: A=%+v B=%+v", chatA, chatB)
	}

	// 3d. Unknown slash command after " : " -> broadcast as normal chat!
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "DummyHero : /desconhecido"})
	unkChat := decodePayload[protocol.ChatMessage](t, clientA.expectType(protocol.TypeChatMessage, 2*time.Second))
	clientB.expectType(protocol.TypeChatMessage, 2*time.Second)
	if unkChat.Text != "DummyHero : /desconhecido" {
		t.Fatalf("expected unknown command to broadcast as chat, got %+v", unkChat)
	}

	// 3e. Known GM command (/ents) on GM client A -> SUPPRESSED from chat, unicast notice to A only!
	clientA.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "GmObserver : /ents"})
	gmNotice := decodePayload[protocol.Notice](t, clientA.expectType(protocol.TypeNotice, 2*time.Second))
	if gmNotice.Level != "gm" || !strings.Contains(gmNotice.Message, "DummyHero") {
		t.Fatalf("unexpected /ents notice: %+v", gmNotice)
	}
	clientB.assertNoMessage(150 * time.Millisecond)

	// 4. Tutorial step progress on Map 300
	clientB.send(protocol.TypeTutorialProgress, protocol.TutorialProgressReq{Step: 2})
	tut := decodePayload[protocol.TutorialState](t, clientB.expectType(protocol.TypeTutorialState, 2*time.Second))
	if tut.CurrentStep != 3 || tut.Completed {
		t.Fatalf("unexpected tutorial.state: %+v", tut)
	}

	// 5. Portal validation: invalid map 300 -> 300 rejected cleanly, session stays alive!
	clientB.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 300})
	badMap := decodePayload[protocol.MapChangedResp](t, clientB.expectType(protocol.TypeMapChanged, 2*time.Second))
	if badMap.OK || badMap.MapID != 300 {
		t.Fatalf("expected invalid map.change 300->300 to fail cleanly, got %+v", badMap)
	}

	// 6. Valid portal 300 -> 301 for both A and B!
	clientA.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	mapA := decodePayload[protocol.MapChangedResp](t, clientA.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !mapA.OK || mapA.MapID != 301 || len(mapA.NPCs) != 9 {
		t.Fatalf("expected A on map 301 with 9 NPCs/mobs, got %+v", mapA)
	}
	// Verify NO mob/NPC spawned at X=0 (wk3r bug absent!)
	for _, n := range mapA.NPCs {
		if n.X <= 0 || n.Y <= 0 {
			t.Fatalf("invalid spawn coordinates (wk3r X=0 bug!): %+v", n)
		}
	}
	// B received player.leave for A on Map 300.
	leaveA := decodePayload[protocol.PlayerLeave](t, clientB.expectType(protocol.TypePlayerLeave, 2*time.Second))
	if leaveA.InGameID != snapA.Self.InGameID {
		t.Fatalf("expected player.leave for A on B, got %+v", leaveA)
	}

	clientB.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	mapB := decodePayload[protocol.MapChangedResp](t, clientB.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !mapB.OK || mapB.MapID != 301 || mapB.TutorialStep != 7 || mapB.X != 114 {
		t.Fatalf("unexpected map.changed 300->301 for B: %+v", mapB)
	}
	// A sees B appear on Map 301.
	clientA.expectType(protocol.TypePlayerAppear, 2*time.Second)

	// 7. NPC talk UNICAST check (docs/21 §5.3): B talks to Mooke (16) -> B gets npc.dialog, A gets NOTHING!
	clientB.send(protocol.TypeNpcTalk, protocol.NpcTalkReq{NpcID: 16})
	dlg := decodePayload[protocol.NpcDialogResp](t, clientB.expectType(protocol.TypeNpcDialog, 2*time.Second))
	if dlg.NpcID != 16 || dlg.NpcName != "Mooke" || len(dlg.Quests) < 2 {
		t.Fatalf("unexpected Mooke dialog: %+v", dlg)
	}
	clientA.assertNoMessage(150 * time.Millisecond)

	// 8. Accept & complete Tutorial Quest #4 ("Confirmação de Loa" -> item 4414 + EXP)
	clientB.send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 4, NpcID: 16})
	qsAcc := decodePayload[protocol.QuestStateResp](t, clientB.expectType(protocol.TypeQuestState, 2*time.Second))
	if qsAcc.Status != "active" || qsAcc.QuestID != 4 {
		t.Fatalf("expected quest 4 active, got %+v", qsAcc)
	}
	clientB.send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 4, NpcID: 16})
	qsComp := decodePayload[protocol.QuestStateResp](t, clientB.expectType(protocol.TypeQuestState, 2*time.Second))
	if qsComp.Status != "completed" || len(qsComp.RewardsGranted.Items) != 1 || qsComp.RewardsGranted.Items[0].ItemID != 4414 {
		t.Fatalf("expected quest 4 completed with item 4414, got %+v", qsComp)
	}
	qExp := decodePayload[protocol.PlayerExp](t, clientB.expectType(protocol.TypePlayerExp, 2*time.Second))
	if qExp.Gained != 15 || qExp.Zed != 100 {
		t.Fatalf("unexpected quest 4 exp/zed: %+v", qExp)
	}

	// 9. Talk to Eddie (17) and accept Quest #2 ("Derrote os espantalhos!")
	clientB.send(protocol.TypeNpcTalk, protocol.NpcTalkReq{NpcID: 17})
	eddieDlg := decodePayload[protocol.NpcDialogResp](t, clientB.expectType(protocol.TypeNpcDialog, 2*time.Second))
	if eddieDlg.NpcID != 17 || eddieDlg.NpcName != "Eddie" {
		t.Fatalf("unexpected Eddie dialog: %+v", eddieDlg)
	}
	clientB.send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 2, NpcID: 17})
	clientB.expectType(protocol.TypeQuestState, 2*time.Second)

	// 10. Attack & kill a Scarecrow (ID 20) -> mob.damaged, mob.die, player.exp (unicast!), quest progress, respawn!
	var scarecrowOID int
	for _, n := range mapB.NPCs {
		if n.MobID == 20 && n.IsHostile {
			scarecrowOID = n.ObjectID
			break
		}
	}
	if scarecrowOID == 0 {
		t.Fatalf("no Scarecrow found on Map 301")
	}

	killed := false
	for hit := 0; hit < 6 && !killed; hit++ {
		clientB.send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: scarecrowOID, SkillID: 0})
		dmgEnv := clientB.expectType(protocol.TypeMobDamaged, 2*time.Second)
		dmg := decodePayload[protocol.MobDamaged](t, dmgEnv)
		// Observer A also receives mob.damaged.
		clientA.expectType(protocol.TypeMobDamaged, 2*time.Second)
		if dmg.HP == 0 {
			killed = true
		}
	}
	if !killed {
		t.Fatalf("expected Scarecrow oid=%d to die within 6 hits", scarecrowOID)
	}

	// Both B and A receive mob.die.
	dieB := decodePayload[protocol.MobDie](t, clientB.expectType(protocol.TypeMobDie, 2*time.Second))
	dieA := decodePayload[protocol.MobDie](t, clientA.expectType(protocol.TypeMobDie, 2*time.Second))
	if dieB.ObjectID != scarecrowOID || dieA.KillerInGameID != snapB.Self.InGameID {
		t.Fatalf("unexpected mob.die: B=%+v A=%+v", dieB, dieA)
	}

	// Killer B receives player.exp (unicast) and quest #2 progress=1/3; Observer A does NOT receive player.exp!
	mobExp := decodePayload[protocol.PlayerExp](t, clientB.expectType(protocol.TypePlayerExp, 2*time.Second))
	if mobExp.Gained != 10 {
		t.Fatalf("expected 10 exp from Scarecrow, got %+v", mobExp)
	}
	q2Prog := decodePayload[protocol.QuestStateResp](t, clientB.expectType(protocol.TypeQuestState, 2*time.Second))
	if q2Prog.QuestID != 2 || q2Prog.Progress != 1 || q2Prog.Required != 3 {
		t.Fatalf("expected quest 2 progress 1/3, got %+v", q2Prog)
	}

	// Wait for Scarecrow respawn (300ms override) -> both receive mob.respawn with real X>0, Y=671!
	respB := decodePayload[protocol.MobRespawn](t, clientB.expectType(protocol.TypeMobRespawn, 2*time.Second))
	respA := decodePayload[protocol.MobRespawn](t, clientA.expectType(protocol.TypeMobRespawn, 2*time.Second))
	if respB.ObjectID != scarecrowOID || respB.HP != 40 || respB.X <= 0 || respB.Y != 671 || respA.ObjectID != scarecrowOID {
		t.Fatalf("unexpected mob.respawn: B=%+v A=%+v", respB, respA)
	}

	// 11. Move B to a known position on Map 301, disconnect cleanly, and verify persistence on reconnect!
	clientB.send(protocol.TypePlayerMove, protocol.PlayerMove{
		X: 1950, Y: 671, VX: 0, VY: 0, Facing: 1, State: "idle",
	})
	clientA.expectType(protocol.TypePlayerMove, 2*time.Second)

	_ = clientB.conn.Close()
	// A receives player.leave on B's disconnect.
	leaveB := decodePayload[protocol.PlayerLeave](t, clientA.expectType(protocol.TypePlayerLeave, 2*time.Second))
	if leaveB.InGameID != snapB.Self.InGameID {
		t.Fatalf("expected player.leave for B on disconnect, got %+v", leaveB)
	}

	// Give save-on-close a brief moment, then reconnect B with a brand-new WebSocket session!
	time.Sleep(100 * time.Millisecond)
	clientB2 := dialTestClient(t, srv)
	clientB2.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	clientB2.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	clientB2.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	chSel2 := decodePayload[protocol.ChannelSelectedResp](t, clientB2.expectType(protocol.TypeChannelSelected, 2*time.Second))
	if len(chSel2.Characters) != 1 || chSel2.Characters[0].MapID != 301 || chSel2.Characters[0].X != 1950 {
		t.Fatalf("expected persisted map 301 x=1950 on reconnect, got %+v", chSel2.Characters)
	}

	clientB2.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "DummyHero"})
	clientB2.expectType(protocol.TypeCharSelected, 2*time.Second)
	clientB2.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "DummyHero"})
	snapB2 := decodePayload[protocol.WorldSnapshot](t, clientB2.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	// Canonical EXPTable (docs/23 §4.3): Quest #4 (15 EXP) + Scarecrow (10 EXP) = 25 total EXP
	// -> Lv 1->2 consumes 6 EXP, Lv 2->3 consumes 15 EXP -> Lv 3 with Exp=4, MaxExp=30, MaxHP=157, MaxMP=41.
	if snapB2.MapID != 301 || snapB2.Self.X != 1950 || snapB2.Self.Y != 671 ||
		snapB2.Self.Level != 3 || snapB2.Self.Exp != 4 || snapB2.Self.MaxExp != 30 ||
		snapB2.Self.MaxHP != 157 || snapB2.Self.MaxMP != 41 || snapB2.Self.Zed != 100 {
		t.Fatalf("persisted world.snapshot mismatch: %+v", snapB2.Self)
	}
	has4414 := false
	for _, it := range snapB2.Self.Inventory {
		if it.ItemID == 4414 && it.Amount == 1 {
			has4414 = true
		}
	}
	if !has4414 {
		t.Fatalf("expected persisted item 4414 (Confirmação de Loa) in inventory, got %+v", snapB2.Self.Inventory)
	}
}

func TestGMCommandsSpawnNoZeroBugAndKillall(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "gm_cmds.json")
	srv, _ := setupTestServer(t, dbPath, world.Options{})

	c := dialTestClient(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "wk3r", Password: "wk3r"})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.expectType(protocol.TypeChannelSelected, 2*time.Second)
	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: "GmTester", ClassID: 1, Gender: 1})
	c.expectType(protocol.TypeCharCreated, 2*time.Second)
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "GmTester"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "GmTester"})
	c.expectType(protocol.TypeWorldSnapshot, 2*time.Second)

	// Move to X=400 on Map 300 and run /spawn 20 2
	c.send(protocol.TypePlayerMove, protocol.PlayerMove{X: 400, Y: 550, Facing: 1, State: "idle"})
	c.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "GmTester : /spawn 20 2"})

	spawn1 := decodePayload[protocol.MobRespawn](t, c.expectType(protocol.TypeMobRespawn, 2*time.Second))
	spawn2 := decodePayload[protocol.MobRespawn](t, c.expectType(protocol.TypeMobRespawn, 2*time.Second))
	if spawn1.X != 400 || spawn1.Y <= 0 || spawn2.X != 400 || spawn2.Y <= 0 {
		t.Fatalf("GM /spawn produced invalid coords (wk3r X=0 bug!): s1=%+v s2=%+v", spawn1, spawn2)
	}
	notice := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if notice.Level != "gm" {
		t.Fatalf("expected gm notice for /spawn, got %+v", notice)
	}

	// Run /killall -> both spawned mobs die cleanly.
	c.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "GmTester : /killall"})
	c.expectType(protocol.TypeMobDie, 2*time.Second)
	c.expectType(protocol.TypeMobDie, 2*time.Second)
	killNotice := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if killNotice.Level != "gm" || !strings.Contains(killNotice.Message, "2") {
		t.Fatalf("unexpected /killall notice: %+v", killNotice)
	}

	// Ping / pong check.
	c.send(protocol.TypePing, protocol.PingPong{TimestampMs: 123456789})
	pong := decodePayload[protocol.PingPong](t, c.expectType(protocol.TypePong, 2*time.Second))
	if pong.TimestampMs != 123456789 {
		t.Fatalf("unexpected pong: %+v", pong)
	}
}

func loginAndEnterTestChar(t *testing.T, srv *httptest.Server, user, pass, charName string, classID int) (*testClient, protocol.WorldSnapshot) {
	t.Helper()
	c := dialTestClient(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: user, Password: pass})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.expectType(protocol.TypeChannelSelected, 2*time.Second)
	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{
		Slot: 0, Name: charName, ClassID: classID, Gender: 1,
	})
	cr := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
	if !cr.OK {
		t.Fatalf("create %s failed: %+v", charName, cr)
	}
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: charName})
	sel := decodePayload[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second))
	if !sel.OK {
		t.Fatalf("select %s failed: %+v", charName, sel)
	}
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: charName})
	snap := decodePayload[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	return c, snap
}

func TestSessionFSMOutOfStateRejectionAndCaseInsensitiveUniqueness(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "fsm_unique.db")
	srv, _ := setupTestServer(t, dbPath, world.Options{})

	// Put an observer (wk3r) in Map 300 so we can confirm out-of-state messages produce zero broadcasts.
	observer, _ := loginAndEnterTestChar(t, srv, "wk3r", "wk3r", "ObsGM", 1)

	// 1. Unauthenticated client (StateUnauth) cannot use lobby or in-game messages.
	c := dialTestClient(t, srv)

	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: "NoAuth", ClassID: 1, Gender: 1})
	cr := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
	if cr.OK {
		t.Fatalf("expected char.create rejected in StateUnauth, got %+v", cr)
	}

	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "NoAuth"})
	cs := decodePayload[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second))
	if cs.OK {
		t.Fatalf("expected char.select rejected in StateUnauth, got %+v", cs)
	}

	c.send(protocol.TypeChannelList, map[string]any{})
	ae := decodePayload[protocol.AuthError](t, c.expectType(protocol.TypeAuthError, 2*time.Second))
	if ae.Reason != "not_authenticated" {
		t.Fatalf("expected not_authenticated for channel.list in StateUnauth, got %+v", ae)
	}

	for _, msg := range []struct {
		typ string
		pl  any
	}{
		{protocol.TypePlayerMove, protocol.PlayerMove{X: 300, Y: 606}},
		{protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: 1}},
		{protocol.TypeChatSend, protocol.ChatSendReq{Text: "NoAuth : oi"}},
		{protocol.TypeNpcTalk, protocol.NpcTalkReq{NpcID: 16}},
		{protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 1}},
		{protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301}},
	} {
		c.send(msg.typ, msg.pl)
		nt := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
		if nt.Level != "warn" {
			t.Fatalf("expected warn notice for %s in StateUnauth, got %+v", msg.typ, nt)
		}
	}
	observer.assertNoMessage(120 * time.Millisecond)

	// 2. Authenticate as "dummy" -> transitions to StateLobby.
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)

	// Re-login in StateLobby must be rejected.
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	reAuth := decodePayload[protocol.AuthError](t, c.expectType(protocol.TypeAuthError, 2*time.Second))
	if reAuth.Reason != "already_authenticated" {
		t.Fatalf("expected already_authenticated in StateLobby, got %+v", reAuth)
	}

	// In-game messages in StateLobby must be rejected and produce zero broadcasts.
	for _, msg := range []struct {
		typ string
		pl  any
	}{
		{protocol.TypePlayerMove, protocol.PlayerMove{X: 310, Y: 606}},
		{protocol.TypePlayerAttack, protocol.PlayerAttack{X: 310, Y: 606}},
		{protocol.TypeChatSend, protocol.ChatSendReq{Text: "Dummy : oi"}},
		{protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301}},
	} {
		c.send(msg.typ, msg.pl)
		nt := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
		if nt.Level != "warn" {
			t.Fatalf("expected warn notice for %s in StateLobby, got %+v", msg.typ, nt)
		}
	}
	observer.assertNoMessage(120 * time.Millisecond)

	// 3. Case-insensitive active session uniqueness: "DUMMY" cannot log in while "dummy" is active.
	c2 := dialTestClient(t, srv)
	c2.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "DUMMY", Password: "dummy"})
	dupErr := decodePayload[protocol.AuthError](t, c2.expectType(protocol.TypeAuthError, 2*time.Second))
	if dupErr.Reason != "already_logged_in" {
		t.Fatalf("expected already_logged_in for DUMMY while dummy active, got %+v", dupErr)
	}

	// Disconnect first session -> cleanup frees "dummy" so "DUMMY" can log in cleanly.
	_ = c.conn.Close()
	<-c.closed
	time.Sleep(80 * time.Millisecond)

	c2.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "DUMMY", Password: "dummy"})
	ok2 := decodePayload[protocol.AuthLoginOK](t, c2.expectType(protocol.TypeAuthLoginOK, 2*time.Second))
	if ok2.Code != protocol.AuthCodeOK {
		t.Fatalf("expected login after first session disconnect, got %+v", ok2)
	}
}

func TestSessionTicketSingleUseAndTTLExpiration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tickets.db")
	srv, w := setupTestServer(t, dbPath, world.Options{TicketTTL: 80 * time.Millisecond})

	c := dialTestClient(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.expectType(protocol.TypeChannelSelected, 2*time.Second)

	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: "HeroAlpha", ClassID: 1, Gender: 1})
	c.expectType(protocol.TypeCharCreated, 2*time.Second)
	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 1, Name: "HeroBeta", ClassID: 2, Gender: 2})
	c.expectType(protocol.TypeCharCreated, 2*time.Second)

	// 1. world.enter without prior char.select -> rejected!
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroAlpha"})
	noSel := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if noSel.Level != "warn" {
		t.Fatalf("expected warn notice when entering without char.select, got %+v", noSel)
	}

	// 2. Select HeroAlpha -> ticket issued; try entering HeroBeta -> consumed & rejected;
	//    reusing without re-selecting HeroAlpha must also fail (single-use!).
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "HeroAlpha"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	if w.TicketStore().Len() != 1 {
		t.Fatalf("expected 1 active ticket after char.select, got %d", w.TicketStore().Len())
	}

	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroBeta"})
	mismatch := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if mismatch.Level != "warn" {
		t.Fatalf("expected mismatch warn notice, got %+v", mismatch)
	}
	if w.TicketStore().Len() != 0 {
		t.Fatalf("expected single-use ticket consumed on mismatch, got %d", w.TicketStore().Len())
	}

	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroAlpha"})
	reuse := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if reuse.Level != "warn" {
		t.Fatalf("expected reuse rejection after consumed ticket, got %+v", reuse)
	}

	// 3. Expired ticket (TTL=80ms): select, sleep 130ms, world.enter must fail!
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "HeroAlpha"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	time.Sleep(130 * time.Millisecond)

	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroAlpha"})
	expired := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if expired.Level != "warn" {
		t.Fatalf("expected expired ticket rejection, got %+v", expired)
	}

	// 4. Fresh char.select -> immediate world.enter succeeds and consumes ticket.
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "HeroAlpha"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroAlpha"})
	snap := decodePayload[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	if snap.Self.Name != "HeroAlpha" {
		t.Fatalf("expected HeroAlpha snapshot, got %+v", snap.Self)
	}
	if w.TicketStore().Len() != 0 {
		t.Fatalf("expected 0 active tickets after world.enter, got %d", w.TicketStore().Len())
	}

	// 5. Second world.enter while already StateInGame is rejected by FSM.
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "HeroAlpha"})
	inGameReEnter := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if inGameReEnter.Level != "warn" {
		t.Fatalf("expected warn notice on world.enter in StateInGame, got %+v", inGameReEnter)
	}
}

func TestAntiSpoofingInGameIDAndChatNick(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "antispoof.db")
	srv, w := setupTestServer(t, dbPath, world.Options{})

	clientA, snapA := loginAndEnterTestChar(t, srv, "wk3r", "wk3r", "RealGM", 1)
	clientB, snapB := loginAndEnterTestChar(t, srv, "dummy", "dummy", "PlayerB", 3)
	// Drain B's appear on A.
	clientA.expectType(protocol.TypePlayerAppear, 2*time.Second)

	origX, origY := snapB.Self.X, snapB.Self.Y

	// 1. Spoofed InGameID (claiming A's InGameID) on move, jump, dash, attack -> MUST drop without mutating or broadcasting!
	clientB.send(protocol.TypePlayerMove, protocol.PlayerMove{
		InGameID: snapA.Self.InGameID, X: 999, Y: 606, VX: 120, Facing: 1, State: "walk",
	})
	clientB.send(protocol.TypePlayerJump, protocol.PlayerJump{
		InGameID: snapA.Self.InGameID, X: 999, Y: 550, Facing: 1,
	})
	clientB.send(protocol.TypePlayerDash, protocol.PlayerDash{
		InGameID: snapA.Self.InGameID, Direction: 1, X: 999, Y: 606, Flag: 1,
	})
	clientB.send(protocol.TypePlayerAttack, protocol.PlayerAttack{
		InGameID: snapA.Self.InGameID, X: 999, Y: 606, Facing: 1, AttackType: "melee",
	})

	clientA.assertNoMessage(150 * time.Millisecond)
	clientB.assertNoMessage(100 * time.Millisecond)

	// Confirm B's authoritative coordinates were NOT mutated by spoofed packets.
	infoB, ok := w.Room(300).PlayerSnapshot(snapB.Self.InGameID)
	if !ok || infoB.Char.X != origX || infoB.Char.Y != origY {
		t.Fatalf("expected PlayerB coords unchanged at (%.0f, %.0f), got ok=%v (%.0f, %.0f)", origX, origY, ok, infoB.Char.X, infoB.Char.Y)
	}

	// 2. Session survives and accepts legitimate move with matching InGameID.
	clientB.send(protocol.TypePlayerMove, protocol.PlayerMove{
		InGameID: snapB.Self.InGameID, X: 420, Y: 606, VX: 80, Facing: 1, State: "walk",
	})
	mv := decodePayload[protocol.PlayerMove](t, clientA.expectType(protocol.TypePlayerMove, 2*time.Second))
	if mv.InGameID != snapB.Self.InGameID || mv.X != 420 {
		t.Fatalf("expected legitimate move broadcast at X=420, got %+v", mv)
	}

	// 3. Spoofed chat nick ("RealGM : sou GM" sent by PlayerB) -> dropped with zero broadcast!
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "RealGM : eu sou o GM!"})
	clientA.assertNoMessage(150 * time.Millisecond)
	clientB.assertNoMessage(100 * time.Millisecond)

	// 4. Case-insensitive own nick ("playerb : oi") -> allowed and broadcast!
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "playerb : Olá mundo!"})
	chatA := decodePayload[protocol.ChatMessage](t, clientA.expectType(protocol.TypeChatMessage, 2*time.Second))
	clientB.expectType(protocol.TypeChatMessage, 2*time.Second)
	if chatA.SenderName != "PlayerB" || chatA.SenderInGameID != snapB.Self.InGameID {
		t.Fatalf("unexpected chat message: %+v", chatA)
	}

	// 5. Non-GM running known GM command (/ents) -> suppressed from chat, warn notice unicast to B only!
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "PlayerB : /ents"})
	deny := decodePayload[protocol.Notice](t, clientB.expectType(protocol.TypeNotice, 2*time.Second))
	if deny.Level != "warn" {
		t.Fatalf("expected warn notice denying non-GM /ents, got %+v", deny)
	}
	clientA.assertNoMessage(150 * time.Millisecond)

	// 6. Unknown slash command -> broadcast as normal chat!
	clientB.send(protocol.TypeChatSend, protocol.ChatSendReq{Text: "PlayerB : /emote_desconhecido"})
	unk := decodePayload[protocol.ChatMessage](t, clientA.expectType(protocol.TypeChatMessage, 2*time.Second))
	clientB.expectType(protocol.TypeChatMessage, 2*time.Second)
	if unk.Text != "PlayerB : /emote_desconhecido" {
		t.Fatalf("expected unknown slash command broadcast as chat, got %+v", unk)
	}
}

func TestCanonicalFormulasExpTableLevelUpAndDeltaCurve(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "formulas.db")
	srv, w := setupTestServer(t, dbPath, world.Options{RespawnOverride: 80 * time.Millisecond})

	// 1. Verify all 4 classes initialize with canonical BaseStats, Derived MaxHP/MaxMP, and EXPTable MaxExp=6.
	c := dialTestClient(t, srv)
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	c.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c.expectType(protocol.TypeChannelSelected, 2*time.Second)

	for i, classID := range []int{1, 2, 3} {
		name := []string{"SwordCan", "MageCan", "ThiefCan"}[i]
		c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: i, Name: name, ClassID: classID, Gender: 1})
		res := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second))
		if !res.OK || res.Character == nil {
			t.Fatalf("create class %d failed: %+v", classID, res)
		}
		wantStats := data.BaseStatsForClass(classID)
		wantDerived := data.CalculateDerivedStats(classID, 1, wantStats, nil, nil)
		wantMaxExp := int(data.ExpForNextLevel(1)) // 6
		ch := res.Character
		if ch.Stats != wantStats || ch.MaxHP != wantDerived.MaxHP || ch.MaxMP != wantDerived.MaxMP || ch.MaxExp != wantMaxExp {
			t.Fatalf("class %d canonical mismatch: got stats=%+v hp=%d mp=%d maxExp=%d; want stats=%+v hp=%d mp=%d maxExp=%d",
				classID, ch.Stats, ch.MaxHP, ch.MaxMP, ch.MaxExp, wantStats, wantDerived.MaxHP, wantDerived.MaxMP, wantMaxExp)
		}
	}

	// Enter SwordCan and move to Map 301 to test level-up (+5 BonusStats / +2 SP / HP+MP restore) and delta EXP curve.
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "SwordCan"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "SwordCan"})
	snap := decodePayload[protocol.WorldSnapshot](t, c.expectType(protocol.TypeWorldSnapshot, 2*time.Second))
	c.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	mapResp := decodePayload[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))

	room301 := w.Room(301)
	igid := snap.Self.InGameID

	// Injure player before level-up to verify 100% HP restore on level-up.
	hpAfter, died := room301.ApplyPlayerDamage(igid, 40)
	if died || hpAfter != snap.Self.MaxHP-40 {
		t.Fatalf("expected injured HP=%d, got hp=%d died=%v", snap.Self.MaxHP-40, hpAfter, died)
	}

	// Grant 21 EXP (Lv 1->2 = 6, Lv 2->3 = 15) -> exactly Lv 3, Exp=0, MaxExp=30, +10 BonusStats, +4 SkillPoints.
	leveled := room301.GrantExp(igid, 21)
	if !leveled {
		t.Fatalf("expected level up on 21 EXP")
	}
	expMsg := decodePayload[protocol.PlayerExp](t, c.expectType(protocol.TypePlayerExp, 2*time.Second))
	if expMsg.Level != 3 || expMsg.Exp != 0 || expMsg.MaxExp != 30 || !expMsg.LeveledUp {
		t.Fatalf("unexpected level-up PlayerExp: %+v", expMsg)
	}

	info, ok := room301.PlayerSnapshot(igid)
	if !ok {
		t.Fatalf("player snapshot missing")
	}
	wantLv3 := data.CalculateDerivedStats(1, 3, info.Char.Stats, nil, nil)
	if info.Char.BonusStats != 10 || info.Char.SkillPoints != 4 ||
		info.Char.MaxHP != wantLv3.MaxHP || info.Char.HP != wantLv3.MaxHP ||
		info.Char.MaxMP != wantLv3.MaxMP || info.Char.MP != wantLv3.MaxMP {
		t.Fatalf("Lv 3 canonical state mismatch: char=%+v wantMaxHP=%d wantMaxMP=%d", info.Char, wantLv3.MaxHP, wantLv3.MaxMP)
	}

	// Helper to find an alive Scarecrow (Lv 1, base Exp=10) and kill it.
	killScarecrow := func() protocol.PlayerExp {
		t.Helper()
		var oid int
		for _, n := range room301.NPCsSnapshot() {
			if n.NpcID == 20 && n.IsHostile && n.Alive {
				oid = n.ObjectID
				break
			}
		}
		if oid == 0 {
			for _, n := range mapResp.NPCs {
				if n.MobID == 20 && n.IsHostile {
					oid = n.ObjectID
					break
				}
			}
		}
		for hit := 0; hit < 6; hit++ {
			c.send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: oid})
			dmg := decodePayload[protocol.MobDamaged](t, c.expectType(protocol.TypeMobDamaged, 2*time.Second))
			if dmg.HP == 0 {
				break
			}
		}
		c.expectType(protocol.TypeMobDie, 2*time.Second)
		return decodePayload[protocol.PlayerExp](t, c.expectType(protocol.TypePlayerExp, 2*time.Second))
	}

	// At Lv 3 vs Lv 1 mob (delta=2 in [-14..4]): 100% -> 10 EXP (1x classic, NOT 40).
	expDelta2 := killScarecrow()
	if expDelta2.Gained != 10 {
		t.Fatalf("expected 10 EXP at delta=2 (100%%), got %d", expDelta2.Gained)
	}

	// Advance player to Lv 10 (delta=9 in [5..9] -> 80% -> 8 EXP).
	curInfo, _ := room301.PlayerSnapshot(igid)
	needForLv10 := int(data.ExpRequiredForLevel(10) - (data.ExpRequiredForLevel(curInfo.Char.Level) + int64(curInfo.Char.Exp)))
	room301.GrantExp(igid, needForLv10)
	c.expectType(protocol.TypePlayerExp, 2*time.Second)
	expDelta9 := killScarecrow()
	if expDelta9.Gained != 8 {
		t.Fatalf("expected 8 EXP at Lv 10 vs Lv 1 (delta=9, 80%%), got %d", expDelta9.Gained)
	}

	// Advance player to Lv 12 (delta=11 in [10..14] -> 50% -> 5 EXP).
	curInfo, _ = room301.PlayerSnapshot(igid)
	needForLv12 := int(data.ExpRequiredForLevel(12) - (data.ExpRequiredForLevel(curInfo.Char.Level) + int64(curInfo.Char.Exp)))
	room301.GrantExp(igid, needForLv12)
	c.expectType(protocol.TypePlayerExp, 2*time.Second)
	expDelta11 := killScarecrow()
	if expDelta11.Gained != 5 {
		t.Fatalf("expected 5 EXP at Lv 12 vs Lv 1 (delta=11, 50%%), got %d", expDelta11.Gained)
	}

	// Advance player to Lv 20 (delta=19 >= 15 -> 20% -> 2 EXP).
	curInfo, _ = room301.PlayerSnapshot(igid)
	needForLv20 := int(data.ExpRequiredForLevel(20) - (data.ExpRequiredForLevel(curInfo.Char.Level) + int64(curInfo.Char.Exp)))
	room301.GrantExp(igid, needForLv20)
	c.expectType(protocol.TypePlayerExp, 2*time.Second)
	expDelta19 := killScarecrow()
	if expDelta19.Gained != 2 {
		t.Fatalf("expected 2 EXP at Lv 20 vs Lv 1 (delta=19, 20%%), got %d", expDelta19.Gained)
	}
}

func TestRegenBuffExpirationAndZeroGoroutineLeak(t *testing.T) {
	// Stabilize goroutine baseline before creating World.
	runtime.GC()
	time.Sleep(30 * time.Millisecond)
	baseGoroutines := runtime.NumGoroutine()

	dbPath := filepath.Join(t.TempDir(), "regen_buffs.db")
	dataDir := filepath.Join("..", "..", "..", "shared", "data")
	gd, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load: %v", err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	w := world.New(gd, st, world.Options{TickInterval: 25 * time.Millisecond})
	srv := httptest.NewServer(w.Handler())

	c, snap := loginAndEnterTestChar(t, srv, "dummy", "dummy", "RegenHero", 1)
	room := w.Room(300)
	igid := snap.Self.InGameID

	// 1. Injure HP and reduce MP via a helper damage + check standing regen intervals (25s HP / 30s MP).
	room.ApplyPlayerDamage(igid, 60)
	room.Do(func() {}) // sync
	info0, _ := room.PlayerSnapshot(igid)
	hpStart := info0.Char.HP
	wantHPRegen, _, standHPInt, _ := data.CalcRegen(info0.Char.Level, info0.Derived.EffectiveStats.Vit, info0.Derived.EffectiveStats.Wis, false)
	if standHPInt != 25*time.Second {
		t.Fatalf("unexpected standing HP interval: %v", standHPInt)
	}

	now := time.Now()
	// At +20s (< 25s): NO standing HP regen yet.
	room.TickAt(now.Add(20 * time.Second))
	info20, _ := room.PlayerSnapshot(igid)
	if info20.Char.HP != hpStart {
		t.Fatalf("expected no standing HP regen at +20s, got %d (start %d)", info20.Char.HP, hpStart)
	}

	// At +26s (>= 25s): standing HP regen ticks once!
	room.TickAt(now.Add(26 * time.Second))
	info26, _ := room.PlayerSnapshot(igid)
	if info26.Char.HP != hpStart+wantHPRegen {
		t.Fatalf("expected standing HP regen +%d -> %d, got %d", wantHPRegen, hpStart+wantHPRegen, info26.Char.HP)
	}

	// 2. Apply Rest buff (SID 41): resting HP regen ticks every 5s!
	if !room.ApplyBuff(igid, world.ActiveBuff{
		SkillID:   data.RestBuffSkillID,
		Name:      "Rest",
		AppliedAt: now.Add(26 * time.Second),
	}) {
		t.Fatalf("failed to apply Rest buff")
	}
	hpBeforeRest := info26.Char.HP
	room.TickAt(now.Add(31 * time.Second)) // +5s since last HP regen at +26s
	infoRest, _ := room.PlayerSnapshot(igid)
	expectedRestHP := hpBeforeRest + wantHPRegen
	if expectedRestHP > infoRest.Char.MaxHP {
		expectedRestHP = infoRest.Char.MaxHP
	}
	if infoRest.Char.HP != expectedRestHP {
		t.Fatalf("expected resting HP regen at +5s -> %d, got %d", expectedRestHP, infoRest.Char.HP)
	}

	// Moving interrupts Rest buff (SID 41).
	c.send(protocol.TypePlayerMove, protocol.PlayerMove{
		InGameID: igid, X: 220, Y: 606, VX: 60, Facing: 1, State: "walk", IsSit: false,
	})
	time.Sleep(40 * time.Millisecond)
	infoMoved, _ := room.PlayerSnapshot(igid)
	for _, b := range infoMoved.Buffs {
		if b.SkillID == data.RestBuffSkillID {
			t.Fatalf("expected Rest buff interrupted on move, still active: %+v", infoMoved.Buffs)
		}
	}

	// 3. Timed buff with real-time TTL (100ms): increases MaxHP, then expires naturally on MapRoom ticker!
	baseMaxHP := infoMoved.Char.MaxHP
	room.ApplyBuff(igid, world.ActiveBuff{
		SkillID:   999,
		Name:      "VitalityBoost",
		Bonus:     data.BuffBonus{MaxHP: 50},
		AppliedAt: time.Now(),
		ExpiresAt: time.Now().Add(100 * time.Millisecond),
	})
	infoBuffed, _ := room.PlayerSnapshot(igid)
	if infoBuffed.Char.MaxHP != baseMaxHP+50 {
		t.Fatalf("expected buffed MaxHP=%d, got %d", baseMaxHP+50, infoBuffed.Char.MaxHP)
	}

	time.Sleep(180 * time.Millisecond)
	infoExpired, _ := room.PlayerSnapshot(igid)
	if infoExpired.Char.MaxHP != baseMaxHP || len(infoExpired.Buffs) != 0 {
		t.Fatalf("expected timed buff expired and MaxHP restored to %d, got MaxHP=%d buffs=%+v",
			baseMaxHP, infoExpired.Char.MaxHP, infoExpired.Buffs)
	}

	// 4. Close client, World, HTTP server, and Store -> verify zero goroutine leak!
	_ = c.conn.Close()
	<-c.closed
	w.Close()
	srv.Close()
	_ = st.Close()

	time.Sleep(60 * time.Millisecond)
	runtime.GC()
	afterGoroutines := runtime.NumGoroutine()
	if afterGoroutines > baseGoroutines+2 {
		t.Fatalf("possible goroutine leak after World.Close(): before=%d after=%d", baseGoroutines, afterGoroutines)
	}
}

func TestAuthoritativeDeathReviveAndMobTargetReset(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "death_revive.db")
	srv, w := setupTestServer(t, dbPath, world.Options{RespawnOverride: 80 * time.Millisecond})

	c, snap := loginAndEnterTestChar(t, srv, "dummy", "dummy", "MortalHero", 1)
	igid := snap.Self.InGameID

	// 1. Revive rejected while alive.
	if _, _, _, err := w.RevivePlayer(igid); !errors.Is(err, world.ErrPlayerNotDead) {
		t.Fatalf("expected ErrPlayerNotDead while alive, got %v", err)
	}

	// 2. Test Map 300 (RespawnMapID == 0 -> fallback to current map 300).
	if respID := w.ResolveRespawnMapID(300); respID != 300 {
		t.Fatalf("expected fallback respawn map 300 when RespawnMapID==0, got %d", respID)
	}
	hpAfter, died := w.Room(300).ApplyPlayerDamage(igid, 9999)
	if !died || hpAfter != 0 {
		t.Fatalf("expected death on Map 300, got hp=%d died=%v", hpAfter, died)
	}
	c.expectType(protocol.TypeNotice, 2*time.Second)

	destMap, destX, destY, err := w.RevivePlayer(igid)
	if err != nil || destMap != 300 || destX <= 0 || destY <= 0 {
		t.Fatalf("revive on Map 300 failed: map=%d (%.0f,%.0f) err=%v", destMap, destX, destY, err)
	}
	revMsg := decodePayload[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	if !revMsg.OK || revMsg.MapID != 300 {
		t.Fatalf("unexpected revive map.changed: %+v", revMsg)
	}
	infoAlive, _ := w.Room(300).PlayerSnapshot(igid)
	if infoAlive.Dead || infoAlive.Char.HP != infoAlive.Char.MaxHP || infoAlive.Char.MP != infoAlive.Char.MaxMP {
		t.Fatalf("expected 100%% HP/MP restored after revive, got %+v", infoAlive.Char)
	}

	// 3. Move to Map 301 (RespawnMapID == 301), aggro a Scarecrow, then die -> mob Target must clear!
	c.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	map301Resp := decodePayload[protocol.MapChangedResp](t, c.expectType(protocol.TypeMapChanged, 2*time.Second))
	room301 := w.Room(301)

	var scarecrowOID int
	for _, n := range map301Resp.NPCs {
		if n.MobID == 20 && n.IsHostile {
			scarecrowOID = n.ObjectID
			break
		}
	}
	// Hit Scarecrow once (15 dmg of 40 HP -> mob survives and targets player).
	c.send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: scarecrowOID})
	c.expectType(protocol.TypeMobDamaged, 2*time.Second)

	foundTarget := false
	for _, n := range room301.NPCsSnapshot() {
		if n.ObjectID == scarecrowOID && n.TargetInGameID == igid {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("expected Scarecrow oid=%d to target player %d after hit", scarecrowOID, igid)
	}

	// Kill player -> Scarecrow Target MUST be cleared to 0!
	_, died = room301.ApplyPlayerDamage(igid, 9999)
	if !died {
		t.Fatalf("expected player death on Map 301")
	}
	c.expectType(protocol.TypeNotice, 2*time.Second)

	for _, n := range room301.NPCsSnapshot() {
		if n.ObjectID == scarecrowOID && n.TargetInGameID != 0 {
			t.Fatalf("expected Scarecrow target cleared on player death, got %d", n.TargetInGameID)
		}
	}

	// Revive on Map 301 -> uses MapData.RespawnMapID (301), never arbitrary map!
	destMap, _, _, err = w.RevivePlayer(igid)
	if err != nil || destMap != 301 {
		t.Fatalf("expected authoritative revive to Map 301, got map=%d err=%v", destMap, err)
	}
	c.expectType(protocol.TypeMapChanged, 2*time.Second)

	// Kill Scarecrow and wait for respawn -> verify Target==0 and real foothold SpawnX>0, SpawnY==671!
	for hit := 0; hit < 5; hit++ {
		c.send(protocol.TypeMobDamage, protocol.MobDamageReq{ObjectID: scarecrowOID})
		dmg := decodePayload[protocol.MobDamaged](t, c.expectType(protocol.TypeMobDamaged, 2*time.Second))
		if dmg.HP == 0 {
			break
		}
	}
	c.expectType(protocol.TypeMobDie, 2*time.Second)
	c.expectType(protocol.TypePlayerExp, 2*time.Second)
	resp := decodePayload[protocol.MobRespawn](t, c.expectType(protocol.TypeMobRespawn, 2*time.Second))
	if resp.X <= 0 || resp.Y != 671 {
		t.Fatalf("expected foothold-snapped respawn (X>0, Y=671), got %+v", resp)
	}
	for _, n := range room301.NPCsSnapshot() {
		if n.ObjectID == scarecrowOID {
			if n.TargetInGameID != 0 || n.X != n.SpawnX || n.Y != n.SpawnY {
				t.Fatalf("respawned mob state invalid: %+v", n)
			}
		}
	}
}

func TestGroundDropsTTRODistanceExpirationAndAntiP2W(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "drops.db")
	srv, w := setupTestServer(t, dbPath, world.Options{})

	clientA, snapA := loginAndEnterTestChar(t, srv, "wk3r", "wk3r", "LootOwner", 1)
	clientB, snapB := loginAndEnterTestChar(t, srv, "dummy", "dummy", "LootOther", 3)
	clientA.expectType(protocol.TypePlayerAppear, 2*time.Second)

	room := w.Room(300)
	t0 := time.Now()

	// 1. Anti-P2W guard: excluded items from anti_p2w_exclusions.json MUST be rejected!
	for _, bannedID := range []int{4357, 5457, 4479, 3702, 842} {
		if _, err := room.SpawnDrop(bannedID, 1, 200, 606, snapA.Self.InGameID, t0); !errors.Is(err, world.ErrExcludedP2WItem) {
			t.Fatalf("expected ErrExcludedP2WItem for item %d, got %v", bannedID, err)
		}
	}

	// 2. Valid ground drop (380 = Poção de PV (P)) owned by A at (200, 606).
	drop, err := room.SpawnDrop(380, 5, 200, 606, snapA.Self.InGameID, t0)
	if err != nil {
		t.Fatalf("SpawnDrop valid item 380 failed: %v", err)
	}
	if drop.OwnerInGameID != snapA.Self.InGameID ||
		drop.TTROUntil.Sub(drop.DroppedAt) != world.DropTTRO ||
		drop.ExpiresAt.Sub(drop.DroppedAt) != world.DropTTL {
		t.Fatalf("unexpected drop timers/owner: %+v", drop)
	}

	// Move B right next to the drop (205, 606) and move A far away (1200, 606).
	clientB.send(protocol.TypePlayerMove, protocol.PlayerMove{InGameID: snapB.Self.InGameID, X: 205, Y: 606})
	clientA.expectType(protocol.TypePlayerMove, 2*time.Second)
	clientA.send(protocol.TypePlayerMove, protocol.PlayerMove{InGameID: snapA.Self.InGameID, X: 1200, Y: 606})
	clientB.expectType(protocol.TypePlayerMove, 2*time.Second)

	// 3. Within TTRO (t0 + 10s): B cannot steal A's drop!
	if _, err := room.PickupDrop(snapB.Self.InGameID, drop.ObjectID, t0.Add(10*time.Second)); !errors.Is(err, world.ErrDropOwnedByOther) {
		t.Fatalf("expected ErrDropOwnedByOther during TTRO, got %v", err)
	}

	// 4. Distance check: Owner A is too far away (1000px > 160px) -> rejected!
	if _, err := room.PickupDrop(snapA.Self.InGameID, drop.ObjectID, t0.Add(10*time.Second)); !errors.Is(err, world.ErrDropTooFar) {
		t.Fatalf("expected ErrDropTooFar for distant owner, got %v", err)
	}

	// 5. After TTRO expires (t0 + 31s): B (nearby) can pick it up atomically!
	stack, err := room.PickupDrop(snapB.Self.InGameID, drop.ObjectID, t0.Add(31*time.Second))
	if err != nil || stack.ItemID != 380 || stack.Amount != 5 {
		t.Fatalf("expected B pickup after TTRO, got stack=%+v err=%v", stack, err)
	}

	// Second pickup attempt must fail (atomic removal, zero dupe!).
	if _, err := room.PickupDrop(snapB.Self.InGameID, drop.ObjectID, t0.Add(32*time.Second)); !errors.Is(err, world.ErrDropNotFound) {
		t.Fatalf("expected ErrDropNotFound on duplicate pickup, got %v", err)
	}

	// Verify item 380 is in B's inventory.
	infoB, _ := room.PlayerSnapshot(snapB.Self.InGameID)
	found380 := false
	for _, it := range infoB.Char.Inventory {
		if it.ItemID == 380 && it.Amount == 5 {
			found380 = true
		}
	}
	if !found380 {
		t.Fatalf("expected picked-up item 380 x5 in B inventory, got %+v", infoB.Char.Inventory)
	}

	// 6. Drop TTL expiration (90s) inside MapRoom tick.
	drop2, err := room.SpawnDrop(381, 3, 200, 606, snapA.Self.InGameID, t0)
	if err != nil {
		t.Fatalf("SpawnDrop 381 failed: %v", err)
	}
	room.TickAt(t0.Add(89 * time.Second))
	if len(room.DropsSnapshot()) != 1 {
		t.Fatalf("expected drop2 still present at 89s, got %+v", room.DropsSnapshot())
	}
	room.TickAt(t0.Add(91 * time.Second))
	if len(room.DropsSnapshot()) != 0 {
		t.Fatalf("expected drop2 expired at 91s, got %+v", room.DropsSnapshot())
	}
	if _, err := room.PickupDrop(snapB.Self.InGameID, drop2.ObjectID, t0.Add(91*time.Second)); !errors.Is(err, world.ErrDropNotFound) {
		t.Fatalf("expected ErrDropNotFound after TTL expiry, got %v", err)
	}
}

func TestSQLiteWALPersistenceAcrossServerRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "restart_wal.db")
	dataDir := filepath.Join("..", "..", "..", "shared", "data")

	// --- Server Instance #1 ---
	gd1, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load #1: %v", err)
	}
	st1, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open #1: %v", err)
	}
	w1 := world.New(gd1, st1, world.Options{})
	srv1 := httptest.NewServer(w1.Handler())

	c1, snap1 := loginAndEnterTestChar(t, srv1, "dummy", "dummy", "WalHero", 1)
	c1.send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: 301})
	c1.expectType(protocol.TypeMapChanged, 2*time.Second)

	// Complete Quest #4 (+15 EXP, +100 Zed, item 4414) -> levels up to Lv 2 (+5 BonusStats, +2 SkillPoints).
	c1.send(protocol.TypeQuestAccept, protocol.QuestAcceptReq{QuestID: 4, NpcID: 16})
	c1.expectType(protocol.TypeQuestState, 2*time.Second)
	c1.send(protocol.TypeQuestComplete, protocol.QuestCompleteReq{QuestID: 4, NpcID: 16})
	c1.expectType(protocol.TypeQuestState, 2*time.Second)
	c1.expectType(protocol.TypePlayerExp, 2*time.Second)

	// Move to a known coordinate, then shut down Server #1 completely (save-on-close ACID into SQLite WAL).
	c1.send(protocol.TypePlayerMove, protocol.PlayerMove{
		InGameID: snap1.Self.InGameID, X: 1888, Y: 671, Facing: 1, State: "idle",
	})
	time.Sleep(50 * time.Millisecond)

	_ = c1.conn.Close()
	<-c1.closed
	w1.Close()
	srv1.Close()
	if err := st1.Close(); err != nil {
		t.Fatalf("st1.Close: %v", err)
	}

	// --- Server Instance #2 (fresh Store + World on the same SQLite WAL .db file) ---
	gd2, err := data.Load(dataDir)
	if err != nil {
		t.Fatalf("data.Load #2: %v", err)
	}
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open #2: %v", err)
	}
	w2 := world.New(gd2, st2, world.Options{})
	srv2 := httptest.NewServer(w2.Handler())
	t.Cleanup(func() {
		w2.Close()
		srv2.Close()
		_ = st2.Close()
	})

	c2 := dialTestClient(t, srv2)
	c2.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	c2.expectType(protocol.TypeAuthLoginOK, 2*time.Second)
	c2.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	c2.expectType(protocol.TypeChannelSelected, 2*time.Second)
	c2.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "WalHero"})
	c2.expectType(protocol.TypeCharSelected, 2*time.Second)
	c2.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "WalHero"})
	snap2 := decodePayload[protocol.WorldSnapshot](t, c2.expectType(protocol.TypeWorldSnapshot, 2*time.Second))

	if snap2.MapID != 301 || snap2.Self.X != 1888 || snap2.Self.Y != 671 ||
		snap2.Self.Level != 2 || snap2.Self.Exp != 9 || snap2.Self.MaxExp != 15 || snap2.Self.Zed != 100 {
		t.Fatalf("post-restart SQLite WAL snapshot mismatch: %+v", snap2.Self)
	}

	info2, ok := w2.Room(301).PlayerSnapshot(snap2.Self.InGameID)
	if !ok || info2.Char.BonusStats != 5 || info2.Char.SkillPoints != 2 {
		t.Fatalf("expected persisted BonusStats=5 SkillPoints=2 after restart, got ok=%v bonus=%d sp=%d",
			ok, info2.Char.BonusStats, info2.Char.SkillPoints)
	}
	has4414 := false
	for _, it := range snap2.Self.Inventory {
		if it.ItemID == 4414 && it.Amount == 1 {
			has4414 = true
		}
	}
	if !has4414 {
		t.Fatalf("expected item 4414 persisted across restart, got %+v", snap2.Self.Inventory)
	}
	if q4, exists := info2.Char.Quests[4]; !exists || q4.Status != "completed" {
		t.Fatalf("expected quest 4 completed across restart, got %+v", info2.Char.Quests)
	}
}

func TestChannelLabelsAndLeaveLifecycle(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "channel_leave.db")
	srv, w := setupTestServer(t, dbPath, world.Options{})

	findLoad := func(servers []protocol.ServerInfo, worldID, chanID int) (string, int) {
		for _, s := range servers {
			if s.WorldID != worldID {
				continue
			}
			for _, ch := range s.Channels {
				if ch.ChannelID == chanID {
					return ch.Label, ch.Load
				}
			}
		}
		t.Fatalf("channel %d:%d not found in %+v", worldID, chanID, servers)
		return "", 0
	}

	// 1. Unauthenticated channel.leave must be rejected with auth.error (not_authenticated).
	c := dialTestClient(t, srv)
	c.send(protocol.TypeChannelLeave, protocol.ChannelLeaveReq{})
	unauthErr := decodePayload[protocol.AuthError](t, c.expectType(protocol.TypeAuthError, 2*time.Second))
	if unauthErr.Reason != "not_authenticated" {
		t.Fatalf("expected not_authenticated for unauth channel.leave, got %+v", unauthErr)
	}

	// 2. Authenticate and verify 2010 spaced channel labels across all Windus (15) & Kadopan (5) slots.
	c.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "dummy", Password: "dummy"})
	loginOK := decodePayload[protocol.AuthLoginOK](t, c.expectType(protocol.TypeAuthLoginOK, 2*time.Second))

	wantWindus := []string{
		"CH.A - 01", "CH.A - 02", "CH.A - 03", "CH.A - 04", "CH.A - 05",
		"CH.B - 01", "CH.B - 02", "CH.B - 03", "CH.B - 04", "CH.B - 05",
		"CH.C - 01", "CH.C - 02", "CH.C - 03", "CH.C - 04", "CH.C - 05",
	}
	if len(loginOK.Servers) < 2 || len(loginOK.Servers[0].Channels) != len(wantWindus) {
		t.Fatalf("unexpected Windus channels: %+v", loginOK.Servers)
	}
	for i, want := range wantWindus {
		if got := loginOK.Servers[0].Channels[i].Label; got != want {
			t.Fatalf("Windus channel[%d] label=%q, want %q", i, got, want)
		}
	}
	wantKadopan := []string{"CH.A - 01", "CH.A - 02", "CH.A - 03", "CH.A - 04", "CH.A - 05"}
	if len(loginOK.Servers[1].Channels) != len(wantKadopan) {
		t.Fatalf("unexpected Kadopan channels: %+v", loginOK.Servers[1].Channels)
	}
	for i, want := range wantKadopan {
		if got := loginOK.Servers[1].Channels[i].Label; got != want {
			t.Fatalf("Kadopan channel[%d] label=%q, want %q", i, got, want)
		}
	}

	// 3. Idempotent channel.leave BEFORE selecting any channel (stays authenticated, load remains 0, echoes seq).
	seq := c.send(protocol.TypeChannelLeave, protocol.ChannelLeaveReq{})
	env := c.expectType(protocol.TypeChannelList, 2*time.Second)
	if env.Seq != seq {
		t.Fatalf("expected channel.list reply seq=%d, got %d", seq, env.Seq)
	}
	chList := decodePayload[protocol.ChannelListResp](t, env)
	if lbl, load := findLoad(chList.Servers, 1, 1); lbl != "CH.A - 01" || load != 0 {
		t.Fatalf("expected Windus 1:1 label=CH.A - 01 load=0, got %q load=%d", lbl, load)
	}

	// 4. Select channel 1:1 -> load becomes 1 (verified by both c and a second client observer).
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1})
	chSel := decodePayload[protocol.ChannelSelectedResp](t, c.expectType(protocol.TypeChannelSelected, 2*time.Second))
	if chSel.ChannelLabel != "CH.A - 01" {
		t.Fatalf("expected channel_label %q, got %q", "CH.A - 01", chSel.ChannelLabel)
	}

	cObs := dialTestClient(t, srv)
	cObs.send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: "wk3r", Password: "wk3r"})
	obsLogin := decodePayload[protocol.AuthLoginOK](t, cObs.expectType(protocol.TypeAuthLoginOK, 2*time.Second))
	if _, load := findLoad(obsLogin.Servers, 1, 1); load != 1 {
		t.Fatalf("expected observer to see load=1 on 1:1, got %d", load)
	}

	// Also create + select a character to verify channel.leave revokes any pending ticket.
	c.send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: "LeaveHero", ClassID: 1, Gender: 1})
	if cr := decodePayload[protocol.CharCreatedResp](t, c.expectType(protocol.TypeCharCreated, 2*time.Second)); !cr.OK {
		t.Fatalf("create LeaveHero failed: %+v", cr)
	}
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "LeaveHero"})
	if cs := decodePayload[protocol.CharSelectedResp](t, c.expectType(protocol.TypeCharSelected, 2*time.Second)); !cs.OK {
		t.Fatalf("select LeaveHero failed: %+v", cs)
	}
	if active := w.TicketStore().Len(); active != 1 {
		t.Fatalf("expected 1 active ticket after char.select, got %d", active)
	}

	// 5. Leave channel -> load decrements 1 -> 0, pending ticket revoked, session stays authenticated on same WS.
	leaveSeq := c.send(protocol.TypeChannelLeave, protocol.ChannelLeaveReq{})
	leaveEnv := c.expectType(protocol.TypeChannelList, 2*time.Second)
	if leaveEnv.Seq != leaveSeq {
		t.Fatalf("expected channel.list reply seq=%d, got %d", leaveSeq, leaveEnv.Seq)
	}
	afterLeave := decodePayload[protocol.ChannelListResp](t, leaveEnv)
	if _, load := findLoad(afterLeave.Servers, 1, 1); load != 0 {
		t.Fatalf("expected load=0 on 1:1 after channel.leave, got %d", load)
	}
	if active := w.TicketStore().Len(); active != 0 {
		t.Fatalf("expected pending ticket revoked after channel.leave, got %d", active)
	}

	// 6. Calling channel.leave a second time is strictly idempotent (load stays 0, no underflow).
	leaveSeq2 := c.send(protocol.TypeChannelLeave, protocol.ChannelLeaveReq{})
	leaveEnv2 := c.expectType(protocol.TypeChannelList, 2*time.Second)
	if leaveEnv2.Seq != leaveSeq2 {
		t.Fatalf("expected second channel.list reply seq=%d, got %d", leaveSeq2, leaveEnv2.Seq)
	}
	afterLeave2 := decodePayload[protocol.ChannelListResp](t, leaveEnv2)
	if _, load := findLoad(afterLeave2.Servers, 1, 1); load != 0 {
		t.Fatalf("expected load=0 on 1:1 after duplicate channel.leave, got %d", load)
	}

	// 7. Re-select a different channel (1:2 = CH.A - 02) on the SAME WS connection without re-logging in.
	c.send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 2})
	chSel2 := decodePayload[protocol.ChannelSelectedResp](t, c.expectType(protocol.TypeChannelSelected, 2*time.Second))
	if chSel2.ChannelLabel != "CH.A - 02" {
		t.Fatalf("expected channel_label %q, got %q", "CH.A - 02", chSel2.ChannelLabel)
	}
	cObs.send(protocol.TypeChannelList, map[string]any{})
	obsList := decodePayload[protocol.ChannelListResp](t, cObs.expectType(protocol.TypeChannelList, 2*time.Second))
	if _, l1 := findLoad(obsList.Servers, 1, 1); l1 != 0 {
		t.Fatalf("expected 1:1 load=0, got %d", l1)
	}
	if _, l2 := findLoad(obsList.Servers, 1, 2); l2 != 1 {
		t.Fatalf("expected 1:2 load=1, got %d", l2)
	}

	// 8. Enter world -> channel.leave in StateInGame must be rejected with warn notice without decrementing load.
	c.send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: 0, Name: "LeaveHero"})
	c.expectType(protocol.TypeCharSelected, 2*time.Second)
	c.send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: "LeaveHero"})
	c.expectType(protocol.TypeWorldSnapshot, 2*time.Second)

	c.send(protocol.TypeChannelLeave, protocol.ChannelLeaveReq{})
	warnNotice := decodePayload[protocol.Notice](t, c.expectType(protocol.TypeNotice, 2*time.Second))
	if warnNotice.Level != "warn" {
		t.Fatalf("expected warn notice for channel.leave in StateInGame, got %+v", warnNotice)
	}
	cObs.send(protocol.TypeChannelList, map[string]any{})
	obsListInGame := decodePayload[protocol.ChannelListResp](t, cObs.expectType(protocol.TypeChannelList, 2*time.Second))
	if _, l2 := findLoad(obsListInGame.Servers, 1, 2); l2 != 1 {
		t.Fatalf("expected 1:2 load still 1 after rejected in-game channel.leave, got %d", l2)
	}

	// 9. Disconnect cleans up 1:2 load cleanly (1 -> 0).
	_ = c.conn.Close()
	<-c.closed
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cObs.send(protocol.TypeChannelList, map[string]any{})
		lst := decodePayload[protocol.ChannelListResp](t, cObs.expectType(protocol.TypeChannelList, 2*time.Second))
		if _, l2 := findLoad(lst.Servers, 1, 2); l2 == 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected 1:2 load to return to 0 after disconnect")
}



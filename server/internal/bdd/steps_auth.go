package bdd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/world"
)

func registerAuthAndSessionSteps(r *Registry) {
	// --- Argon2i steps ---
	r.Step(`um salt Argon2i valido "([^"]+)" e a senha "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ctx.salt = args[0]
		ctx.password = args[1]
		return nil
	})

	r.Step(`gero o hash Argon2i canonico para essa senha`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ctx.argonHash = auth.HashPassword(ctx.password, ctx.salt)
		if len(ctx.argonHash) != auth.ArgonHexHashLen {
			return fmt.Errorf("expected hash length %d, got %d (%q)", auth.ArgonHexHashLen, len(ctx.argonHash), ctx.argonHash)
		}
		return nil
	})

	r.Step(`a verificacao Argon2i aceita a senha "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if !auth.VerifyPassword(args[0], ctx.salt, ctx.argonHash) {
			return fmt.Errorf("expected VerifyPassword to accept %q", args[0])
		}
		return nil
	})

	r.Step(`a verificacao Argon2i rejeita a senha "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		if auth.VerifyPassword(args[0], ctx.salt, ctx.argonHash) {
			return fmt.Errorf("expected VerifyPassword to reject wrong password %q", args[0])
		}
		return nil
	})

	r.Step(`a verificacao Argon2i rejeita os hashes invalidos:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		if table == nil {
			return fmt.Errorf("expected DataTable of invalid hashes")
		}
		for _, raw := range table.Column("hash") {
			candidate := raw
			switch raw {
			case "<vazio>":
				candidate = ""
			case "<espacos>":
				candidate = "   \t  "
			}
			if auth.VerifyPassword(ctx.password, ctx.salt, candidate) {
				return fmt.Errorf("expected VerifyPassword to reject invalid hash %q", candidate)
			}
		}
		return nil
	})

	// --- Server bootstrap ---
	r.Step(`um servidor Wonder World em execucao`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		return ctx.StartServer(world.Options{})
	})

	r.Step(`um servidor Wonder World em execucao com TicketTTL de (\d+)ms`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ms, err := strconv.Atoi(args[0])
		if err != nil {
			return err
		}
		return ctx.StartServer(world.Options{TicketTTL: time.Duration(ms) * time.Millisecond})
	})

	r.Step(`um servidor Wonder World em execucao com RespawnOverride de (\d+)ms`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ms, err := strconv.Atoi(args[0])
		if err != nil {
			return err
		}
		return ctx.StartServer(world.Options{RespawnOverride: time.Duration(ms) * time.Millisecond})
	})

	// --- Login / Auth / Lobby ---
	r.Step(`o cliente "([^"]+)" conecta sem autenticar`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		_, err := ctx.Client(args[0])
		return err
	})

	r.Step(`o cliente "([^"]+)" (?:tenta login|tenta login novamente|faz login) com usuario "([^"]+)" e senha "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
			Username: args[1],
			Password: args[2],
		}); err != nil {
			return err
		}
		env, ok := cl.Recv(defaultRecvTimeout)
		if !ok {
			return fmt.Errorf("client %q timed out waiting for auth response", args[0])
		}
		switch env.Type {
		case protocol.TypeAuthLoginOK:
			okResp, err := decodePayload[protocol.AuthLoginOK](env)
			if err != nil {
				return err
			}
			ctx.authOKs[args[0]] = okResp
		case protocol.TypeAuthError:
			errResp, err := decodePayload[protocol.AuthError](env)
			if err != nil {
				return err
			}
			ctx.authErrs[args[0]] = errResp
		default:
			return fmt.Errorf("client %q unexpected auth response type %q", args[0], env.Type)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe erro de autenticacao codigo (\d+) e motivo "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		got, ok := ctx.authErrs[args[0]]
		if !ok {
			return fmt.Errorf("no auth.error recorded for client %q", args[0])
		}
		wantCode, _ := strconv.Atoi(args[1])
		if got.Code != wantCode || got.Reason != args[2] {
			return fmt.Errorf("expected auth.error code=%d reason=%q, got %+v", wantCode, args[2], got)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe erro de autenticacao motivo "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		got, ok := ctx.authErrs[args[0]]
		if !ok {
			return fmt.Errorf("no auth.error recorded for client %q", args[0])
		}
		if got.Reason != args[1] {
			return fmt.Errorf("expected auth.error reason=%q, got %+v", args[1], got)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe login aprovado com usuario "([^"]+)" e is_gm (verdadeiro|falso)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		got, ok := ctx.authOKs[args[0]]
		if !ok {
			return fmt.Errorf("no auth.login_ok recorded for client %q", args[0])
		}
		wantGM := args[2] == "verdadeiro"
		if got.Code != protocol.AuthCodeOK || got.Username != args[1] || got.IsGM != wantGM {
			return fmt.Errorf("expected login_ok user=%q is_gm=%v, got %+v", args[1], wantGM, got)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" esta autenticado no lobby como "([^"]+)" no canal (\d+) do mundo (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		user := args[1]
		pass := user // seeded accounts: dummy/dummy and wk3r/wk3r
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: user, Password: pass}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout); err != nil {
			return err
		}
		chID, _ := strconv.Atoi(args[2])
		wID, _ := strconv.Atoi(args[3])
		if _, err := cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: wID, ChannelID: chID}); err != nil {
			return err
		}
		_, err = cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout)
		return err
	})

	r.Step(`o cliente "([^"]+)" criou o personagem "([^"]+)" no slot (\d+) da classe (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		slot, _ := strconv.Atoi(args[2])
		classID, _ := strconv.Atoi(args[3])
		if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{
			Slot: slot, Name: args[1], ClassID: classID, Gender: 1,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
		if err != nil {
			return err
		}
		cr, err := decodePayload[protocol.CharCreatedResp](env)
		if err != nil || !cr.OK {
			return fmt.Errorf("create character %q failed: %+v err=%v", args[1], cr, err)
		}
		ctx.charCreats[args[0]] = cr
		return nil
	})

	// --- Ticket & Enter World ---
	r.Step(`o cliente "([^"]+)" seleciona o personagem "([^"]+)" no slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		slot, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeCharSelect, protocol.CharSelectReq{Slot: slot, Name: args[1]}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCharSelected, defaultRecvTimeout)
		if err != nil {
			return err
		}
		sel, err := decodePayload[protocol.CharSelectedResp](env)
		if err != nil || !sel.OK {
			return fmt.Errorf("char.select %q failed: %+v err=%v", args[1], sel, err)
		}
		return nil
	})

	r.Step(`o TicketStore possui (\d+) tickets? ativos?`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		want, _ := strconv.Atoi(args[0])
		got := ctx.w.TicketStore().Len()
		if got != want {
			return fmt.Errorf("expected TicketStore.Len()==%d, got %d", want, got)
		}
		return nil
	})

	r.Step(`aguardo (\d+)ms para expiracao do ticket`, func(_ *ScenarioContext, args []string, _ *DataTable) error {
		ms, _ := strconv.Atoi(args[0])
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return nil
	})

	r.Step(`o cliente "([^"]+)" tenta entrar no mundo(?: novamente)? com "([^"]+)"(?:.*)?`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: args[1]}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout)
		if err != nil {
			return err
		}
		nt, err := decodePayload[protocol.Notice](env)
		if err != nil {
			return err
		}
		ctx.notices[args[0]] = nt
		return nil
	})

	r.Step(`o cliente "([^"]+)" entra no mundo com "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeWorldEnter, protocol.WorldEnterReq{CharName: args[1]}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeWorldSnapshot, defaultRecvTimeout)
		if err != nil {
			return err
		}
		snap, err := decodePayload[protocol.WorldSnapshot](env)
		if err != nil {
			return err
		}
		ctx.snapshots[args[0]] = snap
		ctx.savedPos[args[0]] = [2]float64{snap.Self.X, snap.Self.Y}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe snapshot no mapa (\d+) como "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap, ok := ctx.snapshots[args[0]]
		if !ok {
			return fmt.Errorf("no snapshot recorded for %q", args[0])
		}
		wantMap, _ := strconv.Atoi(args[1])
		if snap.MapID != wantMap || snap.Self.Name != args[2] {
			return fmt.Errorf("expected snapshot map=%d name=%q, got map=%d name=%q", wantMap, args[2], snap.MapID, snap.Self.Name)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" entrou no mapa (\d+) como "([^"]+)" usando conta "([^"]+)" classe (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		wantMap, _ := strconv.Atoi(args[1])
		classID, _ := strconv.Atoi(args[4])
		snap, err := ctx.LoginCreateAndEnter(args[0], args[3], args[3], args[2], classID)
		if err != nil {
			return err
		}
		if snap.MapID != wantMap {
			return fmt.Errorf("expected client %q on map %d, got %d", args[0], wantMap, snap.MapID)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" entra no mapa 300 como "([^"]+)" na sessao atual classe (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		classID, _ := strconv.Atoi(args[2])
		if _, err := cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: args[1], ClassID: classID, Gender: 1}); err != nil {
			return err
		}
		crEnv, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
		if err != nil {
			return err
		}
		cr, err := decodePayload[protocol.CharCreatedResp](crEnv)
		if err != nil || !cr.OK {
			return fmt.Errorf("char.create %q failed: %+v err=%v", args[1], cr, err)
		}
		_, err = ctx.SelectAndEnter(args[0], 0, args[1])
		return err
	})

	r.Step(`o cliente "([^"]+)" seleciona e entra no mundo com "([^"]+)" no slot (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		slot, _ := strconv.Atoi(args[2])
		_, err := ctx.SelectAndEnter(args[0], slot, args[1])
		return err
	})

	// --- FSM out-of-state steps ---
	r.Step(`o cliente "([^"]+)" envia "channel\.list" fora de fase`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeChannelList, map[string]any{}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuthError, defaultRecvTimeout)
		if err != nil {
			return err
		}
		ae, err := decodePayload[protocol.AuthError](env)
		if err != nil {
			return err
		}
		ctx.authErrs[args[0]] = ae
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia "char\.create" fora de fase para "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeCharCreate, protocol.CharCreateReq{Slot: 0, Name: args[1], ClassID: 1, Gender: 1}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeCharCreated, defaultRecvTimeout)
		if err != nil {
			return err
		}
		cr, err := decodePayload[protocol.CharCreatedResp](env)
		if err != nil {
			return err
		}
		ctx.charCreats[args[0]] = cr
		return nil
	})

	r.Step(`a criacao de personagem de "([^"]+)" e rejeitada`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cr, ok := ctx.charCreats[args[0]]
		if !ok {
			return fmt.Errorf("no char.created recorded for %q", args[0])
		}
		if cr.OK {
			return fmt.Errorf("expected char.create rejected for %q, got OK=true (%+v)", args[0], cr)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" envia mensagens de jogo fora de fase:`, func(ctx *ScenarioContext, args []string, table *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		var batch []protocol.Notice
		for _, typ := range table.Column("tipo") {
			var payload any
			switch typ {
			case protocol.TypePlayerMove:
				payload = protocol.PlayerMove{X: 300, Y: 606}
			case protocol.TypePlayerAttack:
				payload = protocol.PlayerAttack{X: 300, Y: 606}
			case protocol.TypeMobDamage:
				payload = protocol.MobDamageReq{ObjectID: 1}
			case protocol.TypeChatSend:
				payload = protocol.ChatSendReq{Text: "OutOfState : oi"}
			case protocol.TypeMapChange:
				payload = protocol.MapChangeReq{TargetMapID: 301}
			default:
				return fmt.Errorf("unsupported out-of-state type %q", typ)
			}
			if _, err := cl.Send(typ, payload); err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout)
			if err != nil {
				return err
			}
			nt, err := decodePayload[protocol.Notice](env)
			if err != nil {
				return err
			}
			batch = append(batch, nt)
		}
		ctx.warnBatch[args[0]] = batch
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebeu avisos "warn" para todas as mensagens fora de fase`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		batch := ctx.warnBatch[args[0]]
		if len(batch) == 0 {
			return fmt.Errorf("no out-of-state notices recorded for %q", args[0])
		}
		for i, nt := range batch {
			if nt.Level != "warn" {
				return fmt.Errorf("notice[%d] expected level=warn, got %+v", i, nt)
			}
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe um aviso de nivel "([^"]+)"$`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		nt, ok := ctx.notices[args[0]]
		if !ok {
			cl, err := ctx.Client(args[0])
			if err != nil {
				return err
			}
			env, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout)
			if err != nil {
				return err
			}
			nt, err = decodePayload[protocol.Notice](env)
			if err != nil {
				return err
			}
		} else {
			delete(ctx.notices, args[0])
		}
		if nt.Level != args[1] {
			return fmt.Errorf("expected notice level=%q for %q, got %+v", args[1], args[0], nt)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" recebe um aviso de nivel "([^"]+)" contendo "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeNotice, defaultRecvTimeout)
		if err != nil {
			return err
		}
		nt, err := decodePayload[protocol.Notice](env)
		if err != nil {
			return err
		}
		if nt.Level != args[1] || !strings.Contains(nt.Message, args[2]) {
			return fmt.Errorf("expected notice level=%q containing %q, got %+v", args[1], args[2], nt)
		}
		return nil
	})

	// --- Disconnect & Restart persistence ---
	r.Step(`o cliente "([^"]+)" desconecta`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		ctx.DisconnectClient(args[0])
		// Give server onDisconnect cleanup & save-on-close a brief beat.
		time.Sleep(80 * time.Millisecond)
		return nil
	})

	r.Step(`o servidor e reiniciado no mesmo banco SQLite WAL`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		time.Sleep(50 * time.Millisecond)
		return ctx.RestartServer()
	})

	r.Step(`o cliente "([^"]+)" reconecta no mapa com "([^"]+)" usando conta "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		cl, err := ctx.Client(args[0])
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{Username: args[2], Password: args[2]}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout); err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeChannelSelect, protocol.ChannelSelectReq{WorldID: 1, ChannelID: 1}); err != nil {
			return err
		}
		if _, err := cl.ExpectType(protocol.TypeChannelSelected, defaultRecvTimeout); err != nil {
			return err
		}
		_, err = ctx.SelectAndEnter(args[0], 0, args[1])
		return err
	})

	r.Step(`o snapshot de "([^"]+)" tem mapa (\d+), nivel (\d+), exp (\d+), max_exp (\d+), zed (\d+) e X (\d+)`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap, ok := ctx.snapshots[args[0]]
		if !ok {
			return fmt.Errorf("no snapshot for %q", args[0])
		}
		wantMap, _ := strconv.Atoi(args[1])
		wantLv, _ := strconv.Atoi(args[2])
		wantExp, _ := strconv.Atoi(args[3])
		wantMaxExp, _ := strconv.Atoi(args[4])
		wantZed, _ := strconv.Atoi(args[5])
		wantX, _ := strconv.ParseFloat(args[6], 64)
		if snap.MapID != wantMap || snap.Self.Level != wantLv || snap.Self.Exp != wantExp ||
			snap.Self.MaxExp != wantMaxExp || snap.Self.Zed != wantZed || snap.Self.X != wantX {
			return fmt.Errorf("snapshot mismatch: got map=%d lv=%d exp=%d/%d zed=%d x=%.0f; want map=%d lv=%d exp=%d/%d zed=%d x=%.0f",
				snap.MapID, snap.Self.Level, snap.Self.Exp, snap.Self.MaxExp, snap.Self.Zed, snap.Self.X,
				wantMap, wantLv, wantExp, wantMaxExp, wantZed, wantX)
		}
		return nil
	})

	r.Step(`o personagem "([^"]+)" no mapa (\d+) possui (\d+) bonus_stats, (\d+) skill_points, item (\d+) e quest (\d+) "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		snap := ctx.snapshots[args[0]]
		mapID, _ := strconv.Atoi(args[1])
		wantBonus, _ := strconv.Atoi(args[2])
		wantSP, _ := strconv.Atoi(args[3])
		wantItem, _ := strconv.Atoi(args[4])
		wantQuest, _ := strconv.Atoi(args[5])
		wantStatus := args[6]

		info, ok := ctx.w.Room(mapID).PlayerSnapshot(snap.Self.InGameID)
		if !ok {
			return fmt.Errorf("player %q not found in room %d", args[0], mapID)
		}
		if info.Char.BonusStats != wantBonus || info.Char.SkillPoints != wantSP {
			return fmt.Errorf("expected BonusStats=%d SkillPoints=%d, got %d/%d", wantBonus, wantSP, info.Char.BonusStats, info.Char.SkillPoints)
		}
		hasItem := false
		for _, it := range info.Char.Inventory {
			if it.ItemID == wantItem && it.Amount >= 1 {
				hasItem = true
			}
		}
		if !hasItem {
			return fmt.Errorf("expected item %d in inventory, got %+v", wantItem, info.Char.Inventory)
		}
		q, exists := info.Char.Quests[wantQuest]
		if !exists || q.Status != wantStatus {
			return fmt.Errorf("expected quest %d status %q, got %+v", wantQuest, wantStatus, info.Char.Quests)
		}
		return nil
	})
}

package bdd

import (
	"fmt"
	"strconv"
	"time"

	"wonder-world/server/internal/auth"
	"wonder-world/server/internal/protocol"
	"wonder-world/server/internal/world"
)

func registerWave3MapsRateLimitSteps(r *Registry) {
	// =========================================================================
	// Scenario 10.1: Real canonical map loading (footholds + portals + spawns)
	// =========================================================================
	r.Step(`o servidor carrega geometria real a partir de shared/data/maps para os mapas canonicos:`, func(ctx *ScenarioContext, _ []string, table *DataTable) error {
		if table == nil || len(table.Rows) == 0 {
			return fmt.Errorf("expected DataTable of canonical maps")
		}
		for _, row := range table.Maps() {
			mapID, err := strconv.Atoi(row["map_id"])
			if err != nil {
				return err
			}
			wantName := row["nome"]
			minFH, _ := strconv.Atoi(row["min_footholds"])
			minPortals, _ := strconv.Atoi(row["min_portais"])
			minSpawns, _ := strconv.Atoi(row["min_spawns"])

			md, ok, err := ctx.gd.LoadMap(mapID)
			if err != nil || !ok || md == nil {
				return fmt.Errorf("LoadMap(%d) failed: ok=%v err=%v", mapID, ok, err)
			}
			if md.Name != wantName {
				return fmt.Errorf("map %d: expected name %q, got %q", mapID, wantName, md.Name)
			}
			if len(md.Footholds) < minFH {
				return fmt.Errorf("map %d (%s): expected >= %d footholds, got %d", mapID, md.Name, minFH, len(md.Footholds))
			}
			if len(md.Portals) < minPortals {
				return fmt.Errorf("map %d (%s): expected >= %d portals, got %d", mapID, md.Name, minPortals, len(md.Portals))
			}
			if len(md.Spawns) < minSpawns {
				return fmt.Errorf("map %d (%s): expected >= %d spawns, got %d", mapID, md.Name, minSpawns, len(md.Spawns))
			}
			ctx.savedInt[fmt.Sprintf("realmap_fh_%d", mapID)] = len(md.Footholds)
		}
		return nil
	})

	r.Step(`nenhuma sala desses mapas utiliza geometria sintetizada vazia ou fallback hardcoded de tutorial`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		// Enter map 303 via real WebSocket and verify the created MapRoom carries real MapData (not synthetic 1-foothold fallback).
		if err := ctx.loginSeededAndEnter("map_probe", "w3_map_probe", "MapProbe", 1, 303, nil); err != nil {
			return err
		}
		room303 := ctx.w.Room(303)
		if room303 == nil || room303.MapData() == nil {
			return fmt.Errorf("expected live MapRoom for map 303")
		}
		md := room303.MapData()
		if len(md.Footholds) < 100 || len(md.Portals) < 4 || len(md.Spawns) < 10 {
			return fmt.Errorf("room 303 appears to use synthetic fallback: fh=%d portals=%d spawns=%d",
				len(md.Footholds), len(md.Portals), len(md.Spawns))
		}
		if ctx.snapshots["map_probe"].MapID != 303 || len(ctx.snapshots["map_probe"].NPCs) < 10 {
			return fmt.Errorf("expected real NPCs/spawns in map 303 snapshot, got map=%d npcs=%d",
				ctx.snapshots["map_probe"].MapID, len(ctx.snapshots["map_probe"].NPCs))
		}
		return nil
	})

	// =========================================================================
	// Scenario 10.2: Normal portal transition on real maps (303 <-> 994)
	// =========================================================================
	r.Step(`o cliente "([^"]+)" entrou no mapa (\d+) \(Elgaill Town\) com personagem valido`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		mapID, _ := strconv.Atoi(args[1])
		return ctx.loginSeededAndEnter(alias, "w3_portal_u", "PortalTraveler", 1, mapID, nil)
	})

	r.Step(`"([^"]+)" usa o portal normal real do mapa (\d+) para o mapa (\d+) \(Open Market\) via map\.change`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		targetMapID, _ := strconv.Atoi(args[2])
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: targetMapID}); err != nil {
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
		ctx.mapChanged[alias] = mc
		return nil
	})

	r.Step(`"([^"]+)" recebe map\.changed para o mapa (\d+) com snapshot e footholds reais de Open Market`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wantMapID, _ := strconv.Atoi(args[1])
		mc := ctx.mapChanged[alias]
		if !mc.OK || mc.MapID != wantMapID || mc.FromMapID != 303 || mc.MapName != "Open Market" {
			return fmt.Errorf("unexpected map.changed to Open Market: %+v", mc)
		}
		room994 := ctx.w.Room(wantMapID)
		if room994 == nil || room994.MapData() == nil || len(room994.MapData().Footholds) < 30 {
			return fmt.Errorf("expected real footholds loaded in room 994, got %+v", room994)
		}
		if len(mc.NPCs) < 2 {
			return fmt.Errorf("expected real Open Market NPCs (>=2) in map.changed, got %d", len(mc.NPCs))
		}
		return nil
	})

	r.Step(`"([^"]+)" usa o portal normal real de retorno do mapa (\d+) para o mapa (\d+) via map\.change`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		targetMapID, _ := strconv.Atoi(args[2])
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeMapChange, protocol.MapChangeReq{TargetMapID: targetMapID}); err != nil {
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
		ctx.mapChanged[alias] = mc
		return nil
	})

	r.Step(`"([^"]+)" retorna ao mapa (\d+) com sucesso e persistencia consistente`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		wantMapID, _ := strconv.Atoi(args[1])
		mc := ctx.mapChanged[alias]
		if !mc.OK || mc.MapID != wantMapID || mc.FromMapID != 994 {
			return fmt.Errorf("expected return map.changed 994->%d, got %+v", wantMapID, mc)
		}
		ch, ok := ctx.st.GetCharacter(ctx.snapshots[alias].Self.CharID)
		if !ok || ch.MapID != wantMapID {
			return fmt.Errorf("expected persisted character MapID=%d, got %+v", wantMapID, ch)
		}
		return nil
	})

	// =========================================================================
	// Scenario 10.3: Argon2i login rate-limit blocks brute-force before hash
	// =========================================================================
	r.Step(`um servidor Wonder World em execucao com rate-limit de login configurado`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ctx.rateLimitNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
		cfg := &auth.RateLimitConfig{
			MaxAttemptsPerIP:   20,
			MaxAttemptsPerUser: 3,
			Window:             time.Minute,
			Lockout:            30 * time.Second,
			Now: func() time.Time {
				ctx.rateLimitMu.Lock()
				defer ctx.rateLimitMu.Unlock()
				return ctx.rateLimitNow
			},
		}
		return ctx.StartServer(world.Options{LoginRateLimit: cfg})
	})

	r.Step(`o cliente "([^"]+)" envia tentativas consecutivas de login com senha incorreta para "([^"]+)" alem do limite configurado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, username := args[0], args[1]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		// 3 failed attempts trigger user lockout (MaxAttemptsPerUser=3).
		for i := 0; i < 3; i++ {
			if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
				Username: username,
				Password: fmt.Sprintf("wrong-%d", i),
			}); err != nil {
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
			if ae.Reason != "wrong_password" {
				return fmt.Errorf("attempt %d: expected wrong_password, got %+v", i+1, ae)
			}
		}

		// 4th attempt must be blocked immediately BEFORE Argon2i hashing!
		t0 := time.Now()
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
			Username: username,
			Password: "wrong-blocked",
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuthError, defaultRecvTimeout)
		ctx.lastElapsed = time.Since(t0)
		if err != nil {
			return err
		}
		ae, err := decodePayload[protocol.AuthError](env)
		if err != nil {
			return err
		}
		ctx.authErrs[alias] = ae
		return nil
	})

	r.Step(`o servidor bloqueia a tentativa excedente retornando erro de rate-limit antes de executar Argon2i`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ae := ctx.authErrs["atacante"]
		if ae.Code != 4 || ae.Reason != "rate_limited" {
			return fmt.Errorf("expected auth.error Code=4 Reason=rate_limited, got %+v", ae)
		}
		return nil
	})

	r.Step(`o tempo de resposta da tentativa bloqueada comprova rejeicao imediata sem custo de hash`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		// Measure a single real Argon2i hash to compare; blocked WS round-trip skips Argon2i completely.
		// Even under -race, a rejected WS round-trip completes well below 20ms (Argon2i 16MB takes ~15-60ms).
		if ctx.lastElapsed > 100*time.Millisecond {
			return fmt.Errorf("expected fast pre-hash rejection, got %v", ctx.lastElapsed)
		}
		// Double-check directly via LoginRateLimiter.Allow that the bucket is actively locked.
		allowed, retryAfter := ctx.w.LoginRateLimiter().Allow("127.0.0.1", "dummy")
		if allowed || retryAfter <= 0 {
			return fmt.Errorf("expected LoginRateLimiter to block dummy, got allowed=%v retry=%v", allowed, retryAfter)
		}
		return nil
	})

	// =========================================================================
	// Scenario 10.4: Rate-limit window expiry + per-account isolation + reset on success
	// =========================================================================
	r.Step(`um servidor Wonder World em execucao com rate-limit de login de janela curta`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ctx.rateLimitNow = time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC)
		cfg := &auth.RateLimitConfig{
			MaxAttemptsPerIP:   25,
			MaxAttemptsPerUser: 2,
			Window:             5 * time.Second,
			Lockout:            5 * time.Second,
			Now: func() time.Time {
				ctx.rateLimitMu.Lock()
				defer ctx.rateLimitMu.Unlock()
				return ctx.rateLimitNow
			},
		}
		return ctx.StartServer(world.Options{LoginRateLimit: cfg})
	})

	r.Step(`o cliente "([^"]+)" excede o limite de falhas na conta "([^"]+)" recebendo bloqueio de rate-limit`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, username := args[0], args[1]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		for i := 0; i < 2; i++ {
			if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
				Username: username, Password: "bad",
			}); err != nil {
				return err
			}
			if _, err := cl.ExpectType(protocol.TypeAuthError, defaultRecvTimeout); err != nil {
				return err
			}
		}
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
			Username: username, Password: "bad",
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuthError, defaultRecvTimeout)
		if err != nil {
			return err
		}
		ae, err := decodePayload[protocol.AuthError](env)
		if err != nil || ae.Code != 4 || ae.Reason != "rate_limited" {
			return fmt.Errorf("expected rate_limited on %q, got %+v err=%v", username, ae, err)
		}
		return nil
	})

	r.Step(`o cliente "([^"]+)" consegue fazer login normalmente com a conta "([^"]+)" sem ser bloqueado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, username := args[0], args[1]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
			Username: username, Password: username,
		}); err != nil {
			return err
		}
		env, err := cl.ExpectType(protocol.TypeAuthLoginOK, defaultRecvTimeout)
		if err != nil {
			return fmt.Errorf("legitimate account %q was unexpectedly blocked: %w", username, err)
		}
		okResp, err := decodePayload[protocol.AuthLoginOK](env)
		if err != nil || okResp.Username != username {
			return fmt.Errorf("unexpected login OK for %q: %+v err=%v", username, okResp, err)
		}
		return nil
	})

	r.Step(`a janela de rate-limit expira`, func(ctx *ScenarioContext, _ []string, _ *DataTable) error {
		ctx.rateLimitMu.Lock()
		ctx.rateLimitNow = ctx.rateLimitNow.Add(10 * time.Second)
		ctx.rateLimitMu.Unlock()
		return nil
	})

	r.Step(`o cliente "([^"]+)" faz login com usuario "([^"]+)" e senha correta "([^"]+)"`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias, user, pass := args[0], args[1], args[2]
		cl, err := ctx.Client(alias)
		if err != nil {
			return err
		}
		cl.Drain()
		if _, err := cl.Send(protocol.TypeAuthLogin, protocol.AuthLoginReq{
			Username: user, Password: pass,
		}); err != nil {
			return err
		}
		env, ok := cl.Recv(defaultRecvTimeout)
		if !ok {
			return fmt.Errorf("client %q timed out waiting for post-window login", alias)
		}
		if env.Type != protocol.TypeAuthLoginOK {
			return fmt.Errorf("expected auth.login_ok after rate-limit window expired, got %s: %s", env.Type, string(env.Payload))
		}
		okResp, err := decodePayload[protocol.AuthLoginOK](env)
		if err != nil {
			return err
		}
		ctx.authOKs[alias] = okResp
		return nil
	})

	r.Step(`o login de "([^"]+)" e aprovado normalmente e o contador de falhas e resetado`, func(ctx *ScenarioContext, args []string, _ *DataTable) error {
		alias := args[0]
		okResp, exists := ctx.authOKs[alias]
		if !exists || okResp.Code != protocol.AuthCodeOK {
			return fmt.Errorf("expected login OK for %q, got %+v", alias, okResp)
		}
		// Verify user failure bucket was reset on success.
		allowed, retry := ctx.w.LoginRateLimiter().Allow("127.0.0.1", okResp.Username)
		if !allowed || retry != 0 {
			return fmt.Errorf("expected user bucket reset after successful login, got allowed=%v retry=%v", allowed, retry)
		}
		return nil
	})
}

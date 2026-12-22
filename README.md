# Wonder King — Godot 4 + Go Reimplementation

> Faithful reimplementation of classic **Wonder King Online** (2007–2011) with **PT-BR** localization, covering the full flow from **Phase 0 (Login) → Phase 1 (Server & Channel) → Phase 2 (Character Select) → Phase 3 (Character Creation) → Phase 4 (Loading) → Phase 5 (Elgale Tutorial — Maps 300–303 + canonical loader for ~400 maps)**.
>
> Strict **anti-P2W / anti-idle** policy (no `CashItemRecall`, `Renew`, `AttractivePoint`, Job 4, or auto-battle).

---

## 1. Directory Structure

```text
wonderking/
├── shared/
│   ├── data/                    # Canonical JSON datasets & map definitions
│   │   ├── map_300.json         # Elgale Forest (2468×825, 19 footholds, portal -> 301)
│   │   ├── map_301.json         # Mooke's House (3280×900, 5 footholds, Mooke/Eddie/7× Scarecrow)
│   │   ├── map_302.json         # Training Field II
│   │   ├── map_303.json         # Elgale Town
│   │   ├── maps/                # Canonical map definitions (map_<id>.json, ~400 maps)
│   │   ├── npcs_tutorial.json   # NPCs 16/17, Mob 20 + PT-BR dialogues + Quests #1, #2, and #4 (item 4414)
│   │   ├── starter_items.json   # 4 canonical classes (1..4), base stats, appearance, and 76 starter items
│   │   ├── tutorial_steps.json  # 7 exact PT-BR tutorial steps
│   │   └── server_rules_*.json  # Authoritative combat, economy, social, warper, and anti-P2W rule tables
│   └── protocol/
│       ├── protocol.md          # WebSocket JSON protocol specification v1.2.1 (100% backwards-compatible with v1.0.0/v1.1.0/v1.2.0, ZERO UDP 11050)
│       └── messages.json        # Machine-readable schema (162 message types: 42 v1.0.0 + 78 v1.1.0 + 38 v1.2.0 + 4 v1.2.1)
├── server/                      # Authoritative Go server (WebSocket :8081, SQLite WAL ACID 22 tables)
│   ├── cmd/wkserver/            # HTTP (/health) + WebSocket (/ws) entrypoint + graceful shutdown
│   ├── internal/                # auth (Argon2i + 64-shard RateLimiter), bdd (Gherkin 74/74), data (O(1) catalogs + real ~400-map loader), protocol (v1.2.1), store (SQLite WAL 22 tables), world (Waves 1+2+3 + E2E v1.2.1 wiring)
│   └── perf/                    # Wave 1–2 and Wave 3 benchmark reports (-count=5) and pprof profiles (CPU/mem/mutex)
├── client/                      # Godot 4.7.2 client (1024×768, GL Compatibility, Nearest pixel art)
│   ├── project.godot
│   ├── assets/                  # Pixel-art sprites, 2× HD UI kits, audio, fonts, SpriteFrames (.tres), and manifest.json
│   ├── autoload/                # GameState, NetworkClient, SceneRouter, AudioManager, CursorManager, DevInspector, HotReloader
│   ├── scenes/                  # ui/ (Login..HUD), world/ (TutorialWorld), entities/ (Player/NPC/Mob)
│   └── scripts/                 # Screen controllers, side-scrolling physics, networking, and verify_client.gd
└── tools/
    ├── dev_run.sh               # Dev launcher (Go server + Godot client with DevInspector & HMR)
    ├── dev_capture_cli.py       # DevInspector CLI for live state, screenshots, audio/video capture, and HMR reload
    ├── export_data.py           # Deterministic exporter: value/*.dat (XOR 0xC5) + reference JSON -> shared/data/
    └── export_paprika_assets.py # Reproducible exporter: PNGs + SpriteFrames .tres -> client/assets/
```

---

## 2. Prerequisites

- **Go 1.25+** (pure-Go `modernc.org/sqlite`, zero CGO required)
- **Godot 4.7.2+** (`godot`)
- **Python 3.10+** (only required if re-running the asset/data export scripts under `tools/`)

---

## 3. Quickstart

### Step 1 — Start the Go Server (`:8081`)

```bash
cd server
go run ./cmd/wkserver \
  --addr :8081 \
  --data-dir ../shared/data \
  --db ./data/wonderworld.db
```

> **SQLite WAL ACID Persistence (Waves 1+2+3 + v1.2.1 Wiring):** The default database uses SQLite in WAL mode (`--db ./data/wonderworld.db`, pure-Go via `modernc.org/sqlite`, **22 normalized tables** with anti-P2W constraints, composite `INDEXED BY` indexes, split `db`/`readDB` pools, and prepared statements). Maps beyond `300`/`301` are lazily loaded via `GameData.LoadMap` from `shared/data/maps/map_<id>.json` (with `map_meta` delivered in `map.changed`), and Argon2i login is protected pre-hash by `LoginRateLimiter` (64 `RWMutex` shards).

Verify the server is up:

```bash
curl -s http://127.0.0.1:8081/health
# {"maps":[300,301,302,303],"protocol_version":"1.2.1","status":"ok"}
```

### Step 2 — Launch the Godot 4.7.2 Client

```bash
godot --path ./client
```

Or start both server and client together in dev mode (with DevInspector and Hot Module Reload):

```bash
./tools/dev_run.sh
```

> **Custom Endpoint:** By default, the client connects to `ws://127.0.0.1:8081/ws`. To point it to a different host/port, export `WK_SERVER_URL=ws://<host>:<port>/ws`.

---

## 4. Pre-seeded Accounts

| Username | Password | Role | Notes |
|---|---|---|---|
| `dummy` | `dummy` | Regular player (`is_gm=false`) | Ideal for testing normal character creation and progression |
| `wk3r` | `wk3r` | GM (`is_gm=true`) | Enables GM chat commands (`/ents`, `/spawn 20`, `/killall`) and the visual GM outfit |

> Passwords are verified server-side with **Argon2i** (`t=2, m=16384, p=2, len=16`) using `subtle.ConstantTimeCompare`, pre-hash rate limiting (`LoginRateLimiter` with 64 `RWMutex` shards, 30/IP and 10/username per minute, 30s lockout), and single-use CSPRNG session handoff via `TicketStore` (30s TTL).

---

## 5. Keyboard Controls (Phase 5 — Tutorial)

| Action | Keys |
|---|---|
| Move left / right | `←` / `→` or `A` / `D` |
| Jump / Double jump | `↑` / `Space` / `Alt` (press twice mid-air to double jump) |
| Drop through *one-way* platform / Crouch | `↓` / `S` (press `↓` + jump on Elgale platforms) |
| Enter portal (`300 → 301`) | `↑` while standing on the glowing portal |
| Attack (Scarecrows on Map 301) | `Ctrl` / `Z` / `J` |
| Dash | `Shift` / `X` |
| Interact with NPC (Mooke / Eddie) | Double-click the NPC or press `E` / `Enter` |
| Chat | Click the chat input on the bottom bar (the client automatically formats `"<Nick> : <message>"`) |

---

## 6. Testing & Verification

### Go Server Tests (vet + Gherkin BDD 74/74 + unit/E2E WebSocket + `-race` + build)

```bash
cd server
go vet ./...
BDD_STRICT=1 go test -v -count=1 -race ./internal/bdd/...
go test -count=1 -race -cover ./internal/...
go build -o /dev/null ./cmd/wkserver && go build ./...
```

> **Validated Waves 1+2+3 + v1.2.1 E2E Wiring:** 6/6 packages (`internal/auth`, `internal/bdd` **11 features / 74/74 Gherkin scenarios**, `internal/data` with the real ~400-map loader, `internal/protocol` **162 v1.2.1 contracts** with zero P2W/UDP `11050`, `internal/store` **22 SQLite WAL ACID tables**, `internal/world`) passing with `-race`, plus Godot 4.7.2 headless verification (**20/20 scenes**, `errors=0`).

### Benchmarks & Profiling (`pprof`)

```bash
cd server
go test -run=^$ -bench=. -benchmem -count=5 ./internal/auth ./internal/data ./internal/store ./internal/world
```

> - **Waves 1+2 (`perf/{baseline,after}.txt`):** `Move` fan-out **8.61×** (`-98%` allocs), `MapRoom.tick` **0 allocs/op**, `SaveCharacterProgress` **9.21×**, `ConcurrentReadsAndWrites` **5.18×**, `PartyExpSplit` **6.31×**, and `DataLoadWarm` **38.41×**.
> - **Wave 3 (`perf/wave3_{baseline,after}.txt`):** `LoginRateLimiter_Parallel` **-95.2%** (`20.8×`, 0 allocs), `GetMonsterBookMob` **-94.0%** (`16.6×`, 0 allocs), `StoreAuctionListPaginated` **-80.0%** (`5.01×`), `WorldAuctionList` **-75.8%** (`4.14×`), `LoadMap_RealMapCold` **-59.1%** (`2.44×`), `StorePlayerStoreBuy` **-43.3%**, `StoreMailSendAndClaim` **-39.7%**, `WorldPvPHit_Arena989` **-35.8%**, with **0 regressions** across the 16 Wave 1+2 benchmarks.

### Headless Godot 4.7.2 Client Verification

```bash
godot --headless --path ./client --quit
godot --headless --path ./client --script res://scripts/verify_client.gd
```

### Re-exporting Canonical Data & Assets (requires research archive at `../wonder-king` or `WK_RESEARCH_ROOT`)

```bash
python3 tools/export_data.py
python3 tools/export_paprika_assets.py
```

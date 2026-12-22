# Wonder King — Reimplementação Godot 4 + Go

> Reimplementação fiel em **PT-BR** do **Wonder King Online** clássico (2007–2011), cobrindo o fluxo completo **Fase 0 (Login) → Fase 1 (Servidor & Canal) → Fase 2 (Seleção de Personagem) → Fase 3 (Criação de Personagem) → Fase 4 (Loading) → Fase 5 (Tutorial em Elgale — Mapas 300..303 + loader canônico de ~400 mapas)**.
>
> Política estrita **anti-P2W / anti-idle** (sem CashItemRecall, Renew, AttractivePoint, Job 4 ou auto-battle).

---

## 1. Estrutura de Diretórios

```text
wonderking/
├── shared/
│   ├── data/                  # JSONs canônicos gerados por tools/export_data.py
│   │   ├── map_300.json       # Floresta de Elgale (2468×825, 19 footholds, portal -> 301)
│   │   ├── map_301.json       # Casa de Mooke (3280×900, 5 footholds, Mooke/Eddie/7× Espantalho)
│   │   ├── npcs_tutorial.json # NPCs 16/17, Mob 20 + diálogos PT-BR + Quests #1, #2 e #4 (item 4414)
│   │   ├── starter_items.json # 4 classes canônicas (1..4), stats base, aparência e 76 itens iniciais
│   │   └── tutorial_steps.json# 7 etapas exatas PT-BR (docs/glossario-ptbr.md)
│   └── protocol/
│       ├── protocol.md        # Especificação do protocolo WebSocket JSON v1.2.1 (100% retrocompatível v1.0.0/v1.1.0/v1.2.0, ZERO UDP 11050)
│       └── messages.json      # Schema legível por máquina (162 tipos: 42 v1.0.0 + 78 v1.1.0 + 38 v1.2.0 + 4 v1.2.1)
├── server/                    # Servidor autoritativo em Go 1.26 (WebSocket :8081, SQLite WAL ACID 22 tabelas)
│   ├── cmd/wkserver/          # Entrypoint HTTP (/health) + WebSocket (/ws) + shutdown ordenado
│   ├── internal/              # auth (Argon2i + RateLimiter 64 shards), bdd (Gherkin 74/74), data (catálogos O(1) + loader real ~400 mapas), protocol (v1.2.1), store (SQLite WAL 22 tabelas), world (Ondas 1+2+3 + Wiring E2E v1.2.1)
│   └── perf/                  # Baseline/after Ondas 1-2 e Onda 3 (-count=5) e perfis pprof (CPU/mem/mutex)
├── client/                    # Client Godot 4.7.2 (1024×768, GL Compatibility, Nearest pixel art)
│   ├── project.godot
│   ├── assets/                # 130 PNGs + 22 SpriteFrames (.tres) exportados do Paprika + manifest.json
│   ├── autoload/              # GameState, NetworkClient, SceneRouter
│   ├── scenes/                # ui/ (Login..HUD), world/ (TutorialWorld), entities/ (Player/NPC/Mob)
│   └── scripts/               # Lógica de telas, física side-scrolling, rede e verify_client.gd
└── tools/
    ├── export_data.py         # Exportador determinístico value/*.dat (XOR 0xC5) + wk3r JSON -> shared/data/
    └── export_paprika_assets.py # Exportador reproduzível de PNGs + SpriteFrames .tres -> client/assets/
```

---

## 2. Pré-requisitos

- **Go 1.26+** (requerido por `modernc.org/sqlite`, zero CGO)
- **Godot 4.7.2+** (`godot`)
- **Python 3.10+** (apenas para reexecutar os scripts de exportação em `tools/`)

---

## 3. Como Rodar (Quickstart)

### Passo 1 — Iniciar o servidor Go (`:8081`)

```bash
cd server
go run ./cmd/wkserver \
  --addr :8081 \
  --data-dir ../shared/data \
  --db ./data/wonderworld.db
```

> **Persistência SQLite WAL ACID (Ondas 1+2+3 + Wiring v1.2.1):** o banco padrão é SQLite em modo WAL (`--db ./data/wonderworld.db`, pure-Go via `modernc.org/sqlite`, **22 tabelas normalizadas** com constraints anti-P2W, índices compostos `INDEXED BY`, pool separado `db`/`readDB` e statements preparados). Mapas além de `300`/`301` são carregados sob demanda via `GameData.LoadMap` de `shared/data/maps/map_<id>.json` (com `map_meta` enviado no `map.changed`), e o login Argon2i é protegido pré-hash por `LoginRateLimiter` (64 shards `RWMutex`).

Verifique se o servidor está de pé:

```bash
curl -s http://127.0.0.1:8081/health
# {"maps":[300,301],"protocol_version":"1.2.1","status":"ok"}
```

### Passo 2 — Abrir o client Godot 4.7.2

```bash
godot --path ./client
```

Ou rode servidor + cliente em modo dev (com DevInspector e HMR) usando:

```bash
./tools/dev_run.sh
```

> **Endpoint customizado:** por padrão o client conecta em `ws://127.0.0.1:8081/ws`. Para apontar para outro host/porta, exporte `WK_SERVER_URL=ws://<host>:<porta>/ws`.

---

## 4. Contas Pré-cadastradas

| Usuário | Senha | Papel | Observação |
|---|---|---|---|
| `dummy` | `dummy` | Jogador comum (`is_gm=false`) | Ideal para testar progressão e criação de personagem normal |
| `wk3r` | `wk3r` | GM (`is_gm=true`) | Habilita comandos GM no chat (`/ents`, `/spawn 20`, `/killall`) e kit visual GM |

> Senhas são verificadas no servidor via **Argon2i** (`t=2, m=16384, p=2, len=16`) com `subtle.ConstantTimeCompare`, rate-limit pré-hash (`LoginRateLimiter` 64 shards `RWMutex`, 30/IP e 10/usuário em 1 min, lockout 30s) e handoff de sessão via `TicketStore` CSPRNG single-use (TTL 30s).

---

## 5. Controles do Teclado (Fase 5 — Tutorial)

| Ação | Teclas |
|---|---|
| Mover esquerda / direita | `←` / `→` ou `A` / `D` |
| Pular / Pulo duplo | `↑` / `Espaço` / `Alt` (pressione 2× no ar para pulo duplo) |
| Descer plataforma *one-way* / Agachar | `↓` / `S` (pressione `↓` + pular sobre a plataforma de Elgale) |
| Usar portal (`300 → 301`) | `↑` sobre o portal luminoso |
| Atacar (Espantalhos no Mapa 301) | `Ctrl` / `Z` / `J` |
| Dash | `Shift` / `X` |
| Interagir com NPC (Mooke / Eddie) | Duplo clique no NPC ou tecla `E` / `Enter` |
| Chat | Clique na caixa de chat na barra inferior (o client envia automaticamente `"<Nick> : <mensagem>"`) |

---

## 6. Testes e Verificação

### Testes do servidor Go (vet + BDD Gherkin 74/74 + unit/E2E WebSocket + `-race` + build)

```bash
cd server
go vet ./...
BDD_STRICT=1 go test -v -count=1 -race ./internal/bdd/...
go test -count=1 -race -cover ./internal/...
go build -o /dev/null ./cmd/wkserver && go build ./...
```

> **Ondas 1+2+3 + Wiring E2E v1.2.1 validados:** 6/6 pacotes (`internal/auth`, `internal/bdd` **11 features / 74/74 cenários Gherkin**, `internal/data` com loader real dos ~400 mapas, `internal/protocol` **162 contratos v1.2.1** sem P2W/UDP `11050`, `internal/store` **22 tabelas SQLite WAL ACID**, `internal/world`) passando com `-race` e Godot 4.7.2 (**19/19** `verify_client.gd` `errors=0`).

### Benchmarks e Profiling (`pprof`)

```bash
cd server
go test -run=^$ -bench=. -benchmem -count=5 ./internal/auth ./internal/data ./internal/store ./internal/world
```

> - **Ondas 1+2 (`perf/{baseline,after}.txt`):** fan-out `Move` **8.61×** (`-98%` allocs), `MapRoom.tick` **0 allocs/op**, `SaveCharacterProgress` **9.21×**, `ConcurrentReadsAndWrites` **5.18×**, `PartyExpSplit` **6.31×** e `DataLoadWarm` **38.41×**.
> - **Onda 3 (`perf/wave3_{baseline,after}.txt`):** `LoginRateLimiter_Parallel` **-95,2%** (`20.8×`, 0 allocs), `GetMonsterBookMob` **-94,0%** (`16.6×`, 0 allocs), `StoreAuctionListPaginated` **-80,0%** (`5.01×`), `WorldAuctionList` **-75,8%** (`4.14×`), `LoadMap_RealMapCold` **-59,1%** (`2.44×`), `StorePlayerStoreBuy` **-43,3%**, `StoreMailSendAndClaim` **-39,7%**, `WorldPvPHit_Arena989` **-35,8%**, com **0 regressão** nos 16 benchmarks das Ondas 1+2.

### Verificação headless do client Godot 4.7.2

```bash
godot --headless --path ./client --quit
godot --headless --path ./client --script res://scripts/verify_client.gd
```

### Reexportar dados canônicos e assets (requer acervo de pesquisa em `../wonder-king` ou `WK_RESEARCH_ROOT`)

```bash
python3 tools/export_data.py
python3 tools/export_paprika_assets.py
```

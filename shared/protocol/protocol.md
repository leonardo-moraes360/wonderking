# Contrato de Protocolo WebSocket — Wonder World (v1.2.1)

> **Versão:** `1.2.1` (**100% aditiva e retrocompatível** com `v1.0.0`, `v1.1.0` e `v1.2.0` — 42 `v1.0.0` + 78 `v1.1.0` + 38 `v1.2.0` + 4 `v1.2.1` = **162 mensagens canônicas**)
> **Schema legível por máquina:** [`messages.json`](messages.json)
> **Implementação Go:** [`wonder-world/server/internal/protocol/messages.go`](../server/internal/protocol/messages.go)
> **Referências empíricas e canônicas:** `docs/17-fluxo-tutorial.md`, `docs/18-arquitetura-godot-go.md`, `docs/20-headless-canais.md`, `docs/21-comportamentos-servidor.md`, `docs/22-auditoria-servidor-antigo.md`, `docs/23-regras-combate-progressao-quests.md`, `docs/24-regras-itens-economia.md`, `docs/25-regras-social-mundo-infra.md`, `docs/26-onda1-server-go.md`, `docs/27-comportamentos-bdd-performance.md`

---

## 1. Transporte e Envelope

- **Transporte:** WebSocket (`ws://<host>:8081/ws`) em frames de texto UTF-8 JSON (**UDP `11050` legado abolido**).
- **Health check HTTP:** `GET /health` → `200 OK` JSON `{"status":"ok","protocol_version":"1.2.1",...}`.
- **Envelope obrigatório** para toda mensagem (client → server e server → client):

```json
{
  "type": "namespace.action",
  "seq": 1,
  "payload": {}
}
```

| Campo | Tipo | Regra |
|---|---|---|
| `type` | `string` | Nome canônico da mensagem em `messages.json` (ex.: `auth.login`, `player.move`, `inventory.equip`). |
| `seq` | `int` | Contador monotônico do cliente (`>= 1`). Em respostas diretas, o servidor ecoa o `seq` da requisição; em eventos assíncronos/broadcasts, usa `0`. |
| `payload` | `object` | Objeto JSON tipado (nunca `null`; usar `{}` quando vazio). |

---

## 2. Identificadores Canônicos Compartilhados

Alinhados 1:1 com `wonder-world/shared/data/starter_items.json`, `shared/data/server_rules_combat.json`, `Job.cs` e `baseitemdata.dat`:

| `class_id` | Chave | Nome PT-BR | Stats Base (`Str/Dex/Int/Vit/Luck/Wis`) | Arma Inicial |
|---|---|---|---|---|
| `1` | `swordsman` | **Espadachim** | `13 / 9 / 3 / 17 / 5 / 5` | `70` (Clava de Madeira) |
| `2` | `mage` | **Mago** | `6 / 6 / 14 / 15 / 3 / 11` | `150` (Cajado Gasto) |
| `3` | `thief` | **Ladino** | `7 / 11 / 5 / 15 / 9 / 6` | `218` (Adaga Enferrujada) |
| `4` | `scout` | **Batedor** | `6 / 13 / 8 / 15 / 6 / 7` | `299` (Arco Gasto) + `305 × 1000` (Flecha) |

- **Gênero (`gender`):** `1 = Masculino`, `2 = Feminino`.
- **Aparência (`hair_index`, `face_index`, `shirt_index`, `bottom_index`):** índices `0..2` resolvidos pelo servidor usando `starter_items.json`:
  - `hair_id = (class_id - 1) * 6 + (gender - 1) * 3 + hair_index + 1` (IDs `1..24`)
  - `face_id = (class_id - 1) * 6 + (gender - 1) * 3 + face_index + 25` (IDs `25..48`)
  - `shirt_id = (gender - 1) * 3 + shirt_index + 49` (M: `49..51`, F: `52..54`)
  - `bottom_id = 58 + bottom_index` (Masculino: `58..60` Short de Algodão) ou `55 + bottom_index` (Feminino: `55..57` Saia Curta)
  - Conta GM (`is_gm = true`) recebe adicionalmente o kit visual GM (`763, 764, 766, 767`), sem alterar nenhum fluxo funcional (confirmado em `docs/20` §8).
- **Índices de Stat (`stat_index`, v1.1.0):** `0 = STR`, `1 = DEX`, `2 = INT`, `3 = VIT`, `4 = LUK`, `5 = WIS`.
- **Containers de Inventário (`container`, v1.1.0):** `0 = Equipped`, `1 = CosmeticWardrobe` (**0 combat stats**, anti-P2W), `2 = Equip`, `3 = Etc`, `5 = Warehouse` (conta), `6 = GiftBox`. **Container `4` (Cash) é banido.**
- **Modos de Party (v1.1.0):** `drops_method` (`0 = FFA`, `1 = RoundRobin`, `2 = Random`, `3 = LeaderOnly`); `payment_method` (`0 = Split`, `1 = Picker`).
- **Ranks de Guilda (v1.1.0):** `1 = Member`, `2 = Senior`, `3 = Elder`, `4 = ViceMaster`, `5 = Master`.
- **Relação de Amigos (v1.1.0):** `1 = Friend`, `2 = Blocked`.
- **Status de Leilão (v1.2.0):** `active`, `sold`, `cancelled`, `expired` (taxa canônica **7%**, expiração padrão **72h**).
- **PlayerStore (v1.2.0):** restrito ao mapa **`994`** (`Open Market`, taxa **0%**, `open | closed`).
- **PvP & GvG WebSocket (v1.2.0):** **0 UDP `11050`**; modos PvP (`duel | ffa | team`), status PvP (`waiting | countdown | in_progress | ended | closed`), **24 patentes** (`1=Dualer .. 24=WonderKing`), status GvG (`challengable | considering_challenge | standby | in_progress | ended | cancelled`), arenas `989` (PvP) e `991` (GvG).
- **MemoryStone (v1.2.0):** item `4125` (*Teleport Stone [M]*, craft/Zed), máx. **10 slots** (`0..9`), whitelist estrita de mapas seguros (bloqueia `[Mission Map]`, `999`, PvP/GvG e Bonus).

---

## 3. Fluxo Completo Fases 0–5 (v1.0.0 — Intacto)

```text
FASE 0 (Login)        C -> auth.login
                      S -> auth.login_ok (+ channel.list)   |  auth.error (code 1 ou 2)

FASE 1 (Canal)        C -> channel.select {world_id, channel_id}
                      S -> channel.selected {..., max_slots: 3, characters: [...]}

FASE 2 (Slots)        C -> char.list {}                     -> S -> char.list
                      C -> char.delete {slot, name}         -> S -> char.deleted
                      C -> char.select {slot, name}         -> S -> char.selected

FASE 3 (Criação)      C -> char.check_name {name}           -> S -> char.check_name_result
                      C -> char.create {slot, name, ...}    -> S -> char.created

FASE 4 (Loading)      C -> world.enter {char_name}
                      S -> world.snapshot (self, players, npcs, drops, tutorial_step, quests, notice)
                      S -> (broadcast aos outros no mapa) player.appear

FASE 5 (Tutorial)     Map 300 (Floresta de Elgale):
                        player.move / player.jump / player.dash / tutorial.progress (1..6)
                        Portal (2244, 529) -> C: map.change {target_map_id: 301}
                                           -> S: player.leave (map 300) + map.changed (unicast) + player.appear (map 301)
                      Map 301 (Casa de Mooke):
                        npc.talk {npc_id: 16|17} -> S: npc.dialog (UNICAST!)
                        quest.accept / quest.complete -> S: quest.state (+ player.exp)
                        player.attack + mob.damage -> S: mob.damaged -> mob.die + player.exp (unicast) -> mob.respawn
                        chat.send -> S: chat.message (regra " : ") ou notice (comandos GM)
```

---

## 4. Mensagens Detalhadas — Núcleo v1.0.0 (42 Tipos Congelados)

### 4.1 Autenticação (Fase 0)

- **`auth.login`** *(C→S, ref. opcode 11)*
  `{"username": "dummy", "password": "dummy"}`
  - Senha enviada em claro sobre a sessão; servidor valida com **Argon2i** (`t=2, m=16384, p=2, len=16`, comparação `ConstantTimeCompare`, rejeitando hash vazio/malformado).
  - Contas pré-cadastradas: `wk3r` / `wk3r` (`is_gm: true`) e `dummy` / `dummy` (`is_gm: false`).
- **`auth.login_ok`** *(S→C, ref. opcode 12)*
  `{"code": 0, "account_id": 2, "username": "dummy", "is_gm": false, "servers": [...]}`
- **`auth.error`** *(S→C, ref. opcode 12)*
  `{"code": 1|2, "reason": "account_not_exist"|"wrong_password"|"already_logged_in", "message": "..."}`

### 4.2 Servidores e Canais (Fase 1)

- **`channel.list`** *(C→S `{}` / S→C `{"servers": [...]}`)*
- **`channel.select`** *(C→S, ref. opcode 13)*: `{"world_id": 1, "channel_id": 1}`
- **`channel.selected`** *(S→C, ref. opcode 13)*: `{"world_id": 1, "world_name": "Windus", "channel_id": 1, "channel_label": "CH.A-01", "max_slots": 3, "characters": [...]}`

### 4.3 Personagens (Fases 2 e 3)

- **`char.list`** *(C→S `{}` / S→C `{"max_slots": 3, "characters": [...]}`)*
- **`char.check_name`** *(C→S, ref. opcode 14)*: `{"name": "Aventureiro"}`
- **`char.check_name_result`** *(S→C, ref. opcode 14)*: `{"name": "Aventureiro", "available": true, "code": 0, "message": "Nome disponível!"}`
- **`char.create`** *(C→S, ref. opcode 15)*: `{"slot": 0, "name": "Aventureiro", "class_id": 1, "gender": 1, "hair_index": 0, "face_index": 0, "shirt_index": 0, "bottom_index": 0}`
- **`char.created`** *(S→C, ref. opcode 15)*: `{"ok": true, "character": {...}}`
- **`char.delete`** *(C→S, ref. opcode 16)*: `{"slot": 0, "name": "Aventureiro"}`
- **`char.deleted`** *(S→C, ref. opcode 16)*: `{"ok": true, "slot": 0, "name": "Aventureiro"}`
- **`char.select`** *(C→S, ref. opcode 17)*: `{"slot": 0, "name": "Aventureiro"}`
- **`char.selected`** *(S→C, ref. opcode 17)*: `{"ok": true, "char_id": 1, "name": "Aventureiro", "map_id": 300}`

### 4.4 Entrada no Mundo e Presença (Fases 4 e 5)

- **`world.enter`** *(C→S, ref. opcode 25)*: `{"char_name": "Aventureiro"}`
- **`world.snapshot`** *(S→C unicast, ref. opcode 25)*: `{"map_id", "map_name", "self", "players", "npcs", "drops", "tutorial_step", "quests", "notice"}`. Em `v1.1.0`, `self` pode incluir campos opcionais `bonus_stats`, `skill_points`, `job_tier`, `job_id`, `skills`, `buffs`, `items`, `active_pet` (`omitempty`, ignorados por clients `v1.0.0`).
- **`player.appear`** *(S→C broadcast, ref. opcode 40)*: snapshot de terceiro (+ campos opcionais `guild_name`, `buffs`, `active_pet` em `v1.1.0`).
- **`player.leave`** *(S→C broadcast, ref. opcode 41)*: `{"in_game_id": 501}`.

### 4.5 Movimento, Ações e Portais (Fase 5)

- **`player.move`** *(C→S / S→C broadcast aos outros, ref. opcode 26)*
- **`player.jump`** *(C→S / S→C broadcast aos outros, ref. opcode 29)*
- **`player.dash`** *(C→S / S→C **broadcast duplo** `player.dash` + `player.move`, ref. opcode 187 + 26)*
- **`player.attack`** *(C→S / S→C broadcast aos outros, ref. opcode 28)*
- **`map.change`** *(C→S, ref. opcode 60)*: valida portal `end_id == target_map_id`, `quest_id_condition` e bloqueia mapas excluídos (`999`).
- **`map.changed`** *(S→C unicast, ref. opcode 60)*

### 4.6 NPCs, Missões e Combate contra Monstros

- **`npc.talk`** *(C→S, ref. opcode 84)* → **`npc.dialog`** *(S→C **UNICAST OBRIGATÓRIO**)*
- **`quest.accept`** *(C→S, ref. opcode 91)* → **`quest.state`** *(S→C unicast)*
- **`quest.complete`** *(C→S, ref. opcode 92)*: `{"quest_id": 1, "npc_id": 16, "choice_index": 0}` (`choice_index` é opcional e retrocompatível com `v1.0.0`, selecionando índice em `choose_items` de `mission_gifts.json`). Servidor valida `status == "active"` e espaço de inventário atomicamente antes de entregar recompensas.
- **`mob.damage`** *(C→S, ref. opcode 46)* → **`mob.damaged`** *(broadcast)* → **`mob.die`** *(broadcast)* + **`player.exp`** *(unicast)* + **`drop.spawn`** *(broadcast)* → **`mob.respawn`** *(broadcast, foothold real, suprimido em `[Mission Map]`)*.

### 4.7 Chat Local e Comandos GM (`docs/21` §5.1)

- **`chat.send`** *(C→S, ref. opcode 61)*: exige separador exato `" : "` e prefixo coerente com `player.Name` (anti-spoofing). Comandos GM (`/ents`, `/spawn`, `/killall`) exigem `IsGM == true` e são suprimidos do chat.
- **`chat.message`** *(S→C broadcast, ref. opcode 61)*

### 4.8 Tutorial, Keep-Alive e Avisos

- **`tutorial.progress`** *(C→S)* → **`tutorial.state`** *(S→C unicast)*
- **`ping` / `pong`** *(bidirectional, ref. opcode 106)*
- **`notice`** *(S→C unicast ou broadcast, ref. opcode 199)*

---

## 5. Extensões v1.1.0 (78 Novos Tipos — Onda 1 + Onda 2)

Todas as mensagens abaixo exigem sessão autenticada em `StateInGame` e seguem rigorosamente o envelope `{type, seq, payload}`.

### 5.1 Stats, Skills, Rest & Revive (9 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `player.alloc_stat` | C→S | `67` | `{"stat_index": 0..5, "amount": 1}` — valida `stat_index ∈ [0,5]` e `bonus_stats >= amount` **antes** de decrementar; responde `player.stats_update`. |
| `player.alloc_skill` | C→S | `72` | `{"skill_id": 585}` — valida `skill_id` em `skills.json`, pré-requisitos, `max_level` e `skill_points >= sp_cost` **antes** de mutar; responde `player.stats_update`. |
| `player.skill` | Bidirecional | `30` / `71` | `{"in_game_id", "skill_id", "skill_level", "facing", "x", "y", ...}` — valida skill aprendida (`skill_id` + `skill_level`), anti-spoofing, MP suficiente e cooldown server-side; aplica buffs/cura quando aplicável e faz broadcast com `hp/max_hp/mp/max_mp`. |
| `player.rest` | C→S | `71` / `99` | `{"resting": true|false}` — ativa/cancela buff `Rest` (SID `41`), acelerando regen de `25s/30s` para `5s/8s`. Interrompido automaticamente ao mover, atacar ou sofrer dano. |
| `player.revive` | C→S | `52` | `{}` — **não aceita `map_id` do cliente**. Exige `hp == 0`; servidor resolve destino exclusivamente via `RespawnMapID` e restaura 100% HP/MP. |
| `player.stats_update` | S→C unicast | `58` / `59` | Snapshot autoritativo: `ok`, `in_game_id`, `level`, `job_tier`, `job_id`, `hp/max_hp`, `mp/max_mp`, `stats`, `bonus_stats`, `skill_points`, `derived` (`DerivedStatsState`), `skills`, `buffs`, `is_resting`, `error`. |
| `player.buff_update` | S→C broadcast | `71` / `99` | `{"in_game_id", "action": "applied"|"refreshed"|"expired"|"cancelled", "buff", "buffs"}`. |
| `player.death` | S→C broadcast | `51` | Emitido **uma única vez** quando `hp == 0`: `{"in_game_id", "killer_object_id", "killer_in_game_id", "respawn_map_id"}`. Limpa `Target` de todos os mobs. |
| `player.revived` | S→C unicast/broadcast | `52` | `{"ok", "in_game_id", "map_id", "x", "y", "hp", "max_hp", "mp", "max_mp", "error"}`. |

### 5.2 Inventário, Drops, Lojas & Warper (12 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `drop.spawn` | S→C broadcast | `44` | `{"object_id", "item_id", "amount", "x", "y", "owner_in_game_id", "party_id", "ttro_seconds", "ttl_seconds"}`. Veta itens de `anti_p2w_exclusions.json`. |
| `drop.pickup` | Bidirecional | `49` | C→S `{"object_id"}` → valida distância `<= 160px`, TTRO (`30s`), `DropsMethod` da party e espaço; S→C `{"ok", "object_id", "picker_in_game_id", "item_id", "amount", "is_zed", "zed", "item", "error"}`. |
| `drop.disappear` | S→C broadcast | `45` | `{"object_id", "reason": "expired"|"picked_up"}`. |
| `inventory.equip` | C→S | `53` | `{"uid", "from_container", "from_slot", "target_slot", "cosmetic"}` — valida `class_req` (Job1..3), `sex`, `level_req`, `slot_no/slot_no2`. `cosmetic=true` equipa em container `1` (`CosmeticWardrobe`, 0 stats). Rejeita container `4`. |
| `inventory.unequip` | C→S | `54` | `{"uid", "from_container", "from_slot", "target_slot"}`. |
| `inventory.move` | C→S | `55` | `{"container", "from_slot", "to_slot"}` — swap ou merge de stacks respeitando `max_stack >= 1`. Rejeita container `4`. |
| `inventory.use` | C→S | `63` / `184` | `{"uid", "container", "slot", "item_id"}` — valida posse no slot (corrige exploit `op 184`) e aplica sanitização anti-P2W nas caixas `Event_Gift` (`5026..5028`), bloqueando caixas excluídas (`842, 5141..5143, 5768`). |
| `inventory.drop` | C→S | `56` | `{"uid", "container", "slot", "amount", "zed_amount"}` — suporta stack parcial (`0 < amount <= count`) e drop de Zed (`435`, validando saldo). |
| `inventory.update` | S→C unicast | `53..66` | `{"ok", "reason", "zed", "equipped", "items": ItemInstanceState[], "granted_items", "error"}`. |
| `shop.buy` | C→S | `65` | `{"npc_id", "shop_index", "quantity"}` — exige mercador NPC (29 lojas em `shops.json`; rejeita os 8 Warpers `Wapi`) no mapa atual; preço e lote resolvidos exclusivamente no servidor em transação ACID. |
| `shop.sell` | C→S | `66` | `{"npc_id", "uid", "container", "slot", "quantity"}` — `Etc = 20 Zed/un`; `Equip = Round((lvl*(lvl-1)+30)/10)*10`. |
| `warper.use` | C→S | `252` | `{"npc_id", "route_index"}` — valida um dos 8 NPCs `Wapi` presentes no mapa; servidor resolve `dest_map_id` e `cost_zed` exclusivamente de `warper_routes.json`, debita Zed ACID e emite `map.changed`. |

### 5.3 Quests, Job Change, Mission Maps & PT Missions (6 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `quest.abandon` | C→S | `88` | `{"quest_id"}` — abandona missão com `status == "active"`, retornando `quest.state`. |
| `job.change` | C→S | `143` | `{"target_tier": 2|3, "target_job_id": 5..20, "npc_id"}` — valida nível (`Job2 Lv30`, `Job3 Lv60`), quest concluída e árvore clássica (`11=Archer→20=Ranger`, `12=Gunner→19=Gunslinger`). **Rejeita estritamente `target_tier >= 4` ou `target_job_id >= 21` (`Job4`).** |
| `job.changed` | S→C unicast/broadcast | `142` / `143` | `{"ok", "in_game_id", "class_id", "job_tier", "job_id", "job_name", "error"}`. |
| `pt_mission.accept` | C→S | `178` | `{"mission_id", "npc_id"}` — aceita Part-Time Mission de `pt_missions.json` (`SubSct3+4`). |
| `pt_mission.complete` | C→S | `180` | `{"mission_id", "npc_id"}` — consome itens requeridos atomicamente antes de entregar Zed/EXP/itens. |
| `pt_mission.update` | S→C unicast | `179` / `181` | `{"ok", "mission", "missions", "rewards_granted", "error"}`. |

### 5.4 Economia P2P, Warehouse, Enchant, Craft & Mining (17 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `trade.request` | C→S | `79` | `{"target_in_game_id"}` — inicia FSM `requested` (TTL 30s) no mesmo mapa. |
| `trade.respond` | C→S | `79` | `{"trade_id", "from_in_game_id", "accept"}` — aceita (`open`) ou recusa (`cancelled`). |
| `trade.offer` | C→S | `80` | `{"trade_id", "add_item_uid", "add_count", "remove_item_uid", "zed"}` — reserva itens em escrow por `UID`; alterar oferta em `locked_one` volta ambos para `open`. |
| `trade.lock` | C→S | `81` | `{"trade_id"}` — avança `open → locked_one → locked_both`. |
| `trade.confirm` | C→S | `82` | `{"trade_id"}` — após `locked_both`, simula espaço e executa `CommitTrade` em transação SQLite ACID única (locks ordenados por `CharID`). |
| `trade.cancel` | C→S | `81` | `{"trade_id"}` — cancela e libera escrow (também automático em disconnect/morte/troca de mapa). |
| `trade.state` | S→C unicast | `79..82` | `{"ok", "trade_id", "status", "initiator": TradeSideState, "partner": TradeSideState, "reason", "error"}`. |
| `warehouse.list` | C→S | `101` | `{"npc_id"}` — consulta baú compartilhado por `AccountID`. |
| `warehouse.deposit` | C→S | `102` / `242` | `{"npc_id", "item_uid", "count", "target_slot", "zed"}` — ACID com lock por `AccountID`. |
| `warehouse.withdraw` | C→S | `103` / `242` | `{"npc_id", "item_uid", "count", "target_slot", "zed"}` — ACID com lock por `AccountID`. |
| `warehouse.state` | S→C unicast | `101..103` | `{"ok", "account_id", "max_slots", "warehouse_zed", "player_zed", "items", "error"}`. |
| `item.enchant` | C→S | `154` | `{"target_item_uid", "stone_item_uid"}` — proíbe item em `Equipped(0)`, exige pedra tipo `50`/`51`, anti-underflow em `+0/+1`, quebra `20%` apenas em `+5..+9`, cap `+10`. |
| `item.enchant_result` | S→C unicast | `154` | `{"ok", "target_item_uid", "item_id", "outcome": "success"|"fail"|"broken", "old_level", "new_level", "destroyed", "item", "error"}`. |
| `craft.make` | C→S | `138` / `161` | `{"mode": "craft"|"cook", "recipe_item_id", "npc_id"}` — consome materiais (soma de todos os stacks) + Zed (`10.000` craft / `0` cook) em transação ACID. |
| `craft.result` | S→C unicast | `138` / `158` | `{"ok", "mode", "recipe_item_id", "result_item", "zed_spent", "zed", "mixer_level", "error"}`. |
| `mining.gather` | C→S | `343..345` | `{"action": "gather"|"start"|"stop", "node_id"}` — exige mapa `890` (`[Mining Site]`) e picareta clássica `436`; exclui `4351/4475` e `4352 Wonder Stone`. |
| `mining.result` | S→C unicast | `345` | `{"ok", "active", "gathered": ItemStack[], "error"}`. |

### 5.5 Social — Chat Estendido, Party, Party Forum, Amigos, Guilda & Pets (34 tipos)

- **Chat Estendido (3 tipos):**
  - **`chat.whisper`** *(bidirectional, op `139`)*: `{"to_name", "from_name", "from_in_game_id", "message", "ok", "error"}` — cross-channel, respeita blocklist e reporta erro real quando offline.
  - **`chat.party`** *(bidirectional, op `174` `#`)*: `{"sender_in_game_id", "sender_name", "message", "error"}` — broadcast aos membros da party.
  - **`chat.guild`** *(bidirectional, op `224` `@`)*: `{"guild_id", "sender_char_id", "sender_name", "message", "error"}` — broadcast cross-channel à guilda.
- **Party & Party Forum (10 tipos):**
  - **`party.invite`** (`125`), **`party.respond`** (`126`), **`party.leave`** (`127`), **`party.kick`** (`127`), **`party.transfer`** (`240`), **`party.loot_mode`** (`128`/`377`), **`party.state`** (`175` — sync real de HP/MP/mapa/nível, máx. 4 membros, rotação de líder sem dissolver grupo com `>= 2` membros).
  - **`party.forum_post`** (`368`), **`party.forum_list`** (`368`), **`party.forum_state`** (`368` — ID monotônico global `atomic.Int64`, associação por `CharID`, expiração automática).
- **Amigos & Blocklist (7 tipos):**
  - **`friend.invite`** (`166`), **`friend.respond`** (`166`), **`friend.remove`** (`169`), **`friend.block`** (`169`), **`friend.list`** (`167`), **`friend.state`** (`167`/`168` — `online: true` quando conectado), **`friend.status`** (`170`/`171` — push de presença cross-channel). Persistência bidirecional ACID em `character_friends`.
- **Guilda Cross-Channel (9 tipos):**
  - **`guild.create`** (`205` — exige e consome item `1675` *Guild Union Stone*, nome `UNIQUE COLLATE NOCASE` 2..16 chars), **`guild.invite`** (`207`), **`guild.respond`** (`208`), **`guild.leave`** (`210`), **`guild.expel`** (`211`), **`guild.promote`** (`216`, ranks `1..4`), **`guild.transfer`** (`218`/`219`), **`guild.disband`** (`213`), **`guild.state`** (`223` — roster online + offline, notice, emblem, RBAC por rank).
- **Pets Não-P2W (5 tipos):**
  - **`pet.summon`** (`116` — exige `satiety > 0`), **`pet.dismiss`** (`117`), **`pet.feed`** (`122` — **apenas** `3934 Pet Food` `+20` saciedade; `4479 Super Pet Food` banido), **`pet.loot`** (`118` — valida pet ativo, distância e TTRO), **`pet.state`** (`116..124` — replica `active_pet` em `world.snapshot` e `player.appear`).

---

## 6. Extensões v1.2.0 (38 Novos Tipos — Onda 3)

Todas as mensagens abaixo são **100% aditivas** sobre `v1.0.0` + `v1.1.0`, exigem sessão autenticada em `StateInGame`, trafegam **exclusivamente sobre WebSocket** (zero UDP `11050`) e obedecem estritamente à política anti-P2W.

### 6.1 AuctionHouse Cross-Channel (5 tipos — Taxa 7%)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `auction.list` | C→S | `327` | `{"page", "page_size", "item_id", "query"}` — paginação real de anúncios ativos cross-channel. |
| `auction.create` | C→S | `328` | `{"item_uid", "count", "price_zed", "duration_hours"}` — move `ItemInstance.UID` real para escrow ACID (padrão 72h, rejeita P2W/container 4). |
| `auction.buy` | C→S | `329` | `{"listing_id"}` — compra ACID anti-race (`status='active'`, `expires_at > now`, `buyer != seller`); preço lido do servidor; taxa **7%** no repasse ao vendedor. |
| `auction.cancel` | C→S | `330` | `{"listing_id"}` — valida `seller_char_id == requester` e devolve item ao vendedor em transação ACID. |
| `auction.state` | S→C unicast | `327` | `{"ok", "event", "listings": AuctionListingState[], "page", "page_size", "total", "fee_rate_pct": 7, "error"}`. |

### 6.2 Mail Offline + Anexos ACID (6 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `mail.list` | C→S | `361` | `{"page", "page_size"}` (ou `{}`) — lista caixa de entrada persistida com entregas offline. |
| `mail.send` | C→S | `362` | `{"to_name", "subject", "body", "zed_amount", "item_uid", "item_count"}` — entrega para destinatário online ou offline; debita Zed/remove item anexo do remetente atomicamente. |
| `mail.read` | C→S | `363` | `{"mail_id"}` — marca mensagem do destinatário como lida. |
| `mail.claim` | C→S | `364` | `{"mail_id"}` — resgate ACID **1×** (`is_claimed 0 -> 1`, anti-dupe) de Zed e/ou item anexo. |
| `mail.delete` | C→S | `365` | `{"mail_id"}` — exclui mensagem do destinatário (**recusa** se houver anexo não resgatado). |
| `mail.state` | S→C unicast | `361` | `{"ok", "event", "messages": MailMessageState[], "unread_count", "error"}`. |

### 6.3 PlayerStore Mapa 994 (6 tipos — Taxa 0%)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `pstore.open` | C→S | `189` | `{"title", "items": [{"item_uid", "count", "price_zed"}]}` — exige **mapa `994` (`Open Market`)**, posse real de cada `item_uid` e move quantidades para escrow ACID (nunca aceita item forjado pelo cliente). |
| `pstore.close` | C→S | `190` | `{}` — fecha loja e devolve escrow ao dono ACID (também automático em disconnect/saída do mapa 994). |
| `pstore.list` | C→S | `191` | `{}` — lista lojas pessoais abertas no mapa 994. |
| `pstore.view` | C→S | `192` | `{"store_id"}` — inspeciona itens e preços de uma loja aberta. |
| `pstore.buy` | C→S | `193` | `{"store_id", "store_item_id", "count"}` — compra ACID **taxa 0%**, debita comprador, credita dono, transfere item real e fecha loja ao esvaziar. |
| `pstore.state` | S→C | `194` | `{"ok", "event", "store": PStoreStateInfo, "stores": PStoreStateInfo[], "error"}`. |

### 6.4 PvP Rooms & GvG sobre WebSocket (11 tipos — ZERO UDP `11050`)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `pvp.create` | C→S | `382` | `{"title", "password", "max_players", "mode"}` — cria sala PvP sobre WebSocket com senha opcional validada e sem sala falsa `TestChar`. |
| `pvp.join` | C→S | `383` | `{"room_id", "password"}` — valida senha e lotação máxima. |
| `pvp.leave` | C→S | `389` | `{}` — sai da sala/arena com cleanup determinístico (também no disconnect). |
| `pvp.ready` | C→S | `390` | `{"ready"}` — controla prontidão individual por `CharID`. |
| `pvp.start` | C→S | `391` | `{}` — inicia partida quando todos prontos, instanciando arena `989`. |
| `pvp.hit` | C→S | `null` | `{"target_in_game_id", "skill_id"}` — combate PvP 100% autoritativo sobre WebSocket (substitui integralmente UDP `11050`). |
| `pvp.state` | S→C | `419` | `{"ok", "event", "room", "rooms", "scores", "status", "winner_in_game_id", "error"}`. |
| `pvp.rank` | Bidirecional | `420` | C→S `{"char_id", "limit"}` → S→C `{"ok", "points", "wins", "losses", "draws", "rank_level", "rank_name", "leaderboard", "error"}` (24 patentes `1..24`). |
| `gvg.challenge` | C→S | `302` | `{"target_guild_id"}` — desafia guilda alvo (exige rank `>= 4`). |
| `gvg.respond` | C→S | `303` | `{"match_id", "accept"}` — aceita/recusa desafio (exige rank `>= 4`); coordena arena `991` cross-channel. |
| `gvg.state` | S→C | `310` | `{"ok", "event", "match_id", "guild_a_id", "guild_b_id", "score_a", "score_b", "status", "winner_guild_id", "error"}` — resultado persistido em `gvg_records`. |

### 6.5 Conteúdo Clássico Extra (10 tipos)

| Tipo | Direção | Opcode Legado | Payload / Regras Autoritativas |
|---|---|---:|---|
| `monsterbook.list` | C→S | `358` | `{}` — lista mobs desbloqueados (`character_monsterbook`) e transformação ativa. |
| `monsterbook.transform` | C→S | `359` | `{"mob_id"}` — transforma em qualquer mob desbloqueado no catálogo data-driven (`mob_id=0` reverte). |
| `monsterbook.state` | S→C | `358` | `{"ok", "event", "unlocked_mobs": MonsterBookEntry[], "transformed_mob_id", "error"}`. |
| `wonderpuzzle.submit` | C→S | `288` | `{"puzzle_id", "answer_indices"}` — validação estritamente server-side e tabela fechada de recompensas. |
| `wonderpuzzle.state` | S→C | `289` | `{"ok", "event", "puzzle_id", "solved", "reward_zed", "reward_item_id", "error"}`. |
| `wondergate.enter` | C→S | `351` | `{"gate_id"}` — valida gate ativo no canal antes de transportar para Bonus Map `903/904`. |
| `wondergate.state` | S→C | `349` | `{"ok", "event", "active_gates": WonderGateInfo[], "current_gate_id", "error"}`. |
| `memorystone.bind` | C→S | `324` | `{"slot", "label"}` — grava coordenadas em slot `0..9` validando whitelist de mapas seguros (proíbe `[Mission Map]`, `999`, PvP, GvG, Bonus). |
| `memorystone.use` | C→S | `325` | `{"slot"}` — consome item `4125` (*Teleport Stone [M]*) e teleporta para o slot após revalidar whitelist. |
| `memorystone.state` | S→C | `324` | `{"ok", "event", "slots": MemoryStoneSlot[], "error"}`. |

---

## 7. Extensões v1.2.1 (4 Novos Tipos + Campos Aditivos — Wiring E2E)

Todas as adições da `v1.2.1` são **100% aditivas e retrocompatíveis** com clients `v1.0.0`, `v1.1.0` e `v1.2.0` (todos os novos campos em mensagens existentes usam `omitempty`).

### 7.1 Novos Tipos de Mensagem (4 tipos)

| Tipo | Direção | Payload / Regras Autoritativas |
|---|---|---|
| `player.set_quickslot` | C→S | `{"slot": 0..3, "kind": ""\|"item"\|"skill", "id": int}` — associa (ou limpa quando `kind == ""` ou `id <= 0`) um atalho rápido A/S/D/F persistido em `character_quickslots`. |
| `player.quickslots_update` | S→C unicast | `{"ok": bool, "quickslots": QuickslotEntry[], "error": string}` — retorna estado autoritativo dos atalhos A/S/D/F persistidos (`QuickslotEntry{slot, kind, id}`). |
| `mob.move` | S→C broadcast | `{"object_id", "x", "y", "vel_x", "facing", "state"}` — movimento autoritativo de IA de monstros no mapa (`idle \| patrol \| chase \| attack \| return`). |
| `mob.attack` | S→C broadcast | `{"object_id", "target_in_game_id", "damage", "target_hp", "target_max_hp", "dead"}` — ataque autoritativo de monstro contra jogador no mapa. |

### 7.2 Campos Aditivos em Contratos Existentes (`omitempty`)

- **`PlayerState` (em `world.snapshot`):** adiciona `quickslots?: QuickslotEntry[]` (atalhos A/S/D/F carregados de `character_quickslots`).
- **`MonsterBookEntry` / `MonsterBookStateResp` (`monsterbook.state`):**
  - `MonsterBookEntry` adiciona `cards_collected?: int[]` e `cards_required?: int[]`.
  - `MonsterBookStateResp` adiciona `registered_cards?: int[]` (persistidos em `character_monsterbook_cards`) e `passive_bonus?: MonsterBookPassiveBonusState` (`max_hp`, `max_mp`, `min_atk`, `max_atk`, `min_matk`, `max_matk`, `def`, `mdef`, `str`, `dex`, `con`, `int`, `luk`, `wis`, `hit`, `crit`).
- **`NpcDialogResp` (`npc.dialog`):** adiciona `warper_routes?: WarperRouteOption[]` (`route_index`, `dest_map_id`, `dest_map_name`, `cost_zed`, `required_level`) para NPCs Warper `Wapi` (ex.: `442`).
- **`MapChangedResp` (`map.changed`):** adiciona `map_meta?: MapChangedMeta` (`map_id`, `name`, `width`, `height`, `respawn_map_id`, `is_mission_map`, `footholds: MapFootholdMeta[]`, `portals: MapPortalMeta[]`, `npcs: MapNPCMeta[]`).

---

## 8. Política Inegociável (Anti-P2W / Anti-Idle / Anti-UDP)

Este contrato **proíbe explicitamente** qualquer mensagem, campo ou mecânica de:
- Cash Shop (`Cash_BuyItem`, `Cash_GiftItem`, `Cash_Inventory`, container `4`, mapa `999 Item Mall`);
- `Job4` / `fourthjob` (IDs `21..28`, `target_tier >= 4`);
- Gacha / Raffle / Wonderstone (`4352`), Bozer Exchange, Megaphones (`Server_Mic`), Attendance, Attraction/Fame;
- Auto-battle, auto-quest, `CashItemRecall`, `Renew` ou `4479 Super Pet Food`;
- Stats de combate em cosméticos (`ContainerCosmeticWardrobe = 1` tem **estritamente 0 stats**);
- Teleporte arbitrário pelo cliente (`player.revive`, `warper.use` e `memorystone.*` impõem validação/whitelist server-side; `3702 Teleport Stone` global permanece excluído);
- **Transporte UDP `11050` legado** (opcodes `386, 387, 388, 405, 406, 407` abolidos em favor de WebSocket autoritativo).

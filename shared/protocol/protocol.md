# WebSocket Protocol Contract — Wonder King (v1.2.2)

> **Version:** `1.2.2` (**100% additive and backwards-compatible** with `v1.0.0`, `v1.1.0`, `v1.2.0`, and `v1.2.1` — 42 `v1.0.0` + 78 `v1.1.0` + 38 `v1.2.0` + 4 `v1.2.1` + 1 `v1.2.2` = **163 canonical messages**)
> **Machine-readable schema:** [`messages.json`](messages.json)
> **Go implementation:** [`server/internal/protocol/messages.go`](../../server/internal/protocol/messages.go)

---

## 1. Transport & Envelope

- **Transport:** WebSocket (`ws://<host>:8081/ws`) using UTF-8 JSON text frames (**legacy UDP `11050` is abolished**).
- **HTTP health check:** `GET /health` → `200 OK` JSON `{"status":"ok","protocol_version":"1.2.2",...}`.
- **Required envelope** for every message (client → server and server → client):

```json
{
  "type": "namespace.action",
  "seq": 1,
  "payload": {}
}
```

| Field | Type | Rule |
|---|---|---|
| `type` | `string` | Canonical message name from `messages.json` (e.g., `auth.login`, `player.move`, `inventory.equip`). |
| `seq` | `int` | Monotonic client counter (`>= 1`). For direct replies, the server echoes the request `seq`; for async events/broadcasts, it uses `0`. |
| `payload` | `object` | Typed JSON object (never `null`; use `{}` when empty). |

---

## 2. Shared Canonical Identifiers

Aligned 1:1 with `shared/data/starter_items.json`, `shared/data/server_rules_combat.json`, classic `Job` definitions, and `baseitemdata.dat`:

| `class_id` | Key | PT-BR In-Game Name | Base Stats (`Str/Dex/Int/Vit/Luck/Wis`) | Starter Weapon |
|---|---|---|---|---|
| `1` | `swordsman` | **Espadachim** | `13 / 9 / 3 / 17 / 5 / 5` | `70` (Wooden Club / *Clava de Madeira*) |
| `2` | `mage` | **Mago** | `6 / 6 / 14 / 15 / 3 / 11` | `150` (Shabby Staff / *Cajado Gasto*) |
| `3` | `thief` | **Ladino** | `7 / 11 / 5 / 15 / 9 / 6` | `218` (Rusty Dagger / *Adaga Enferrujada*) |
| `4` | `scout` | **Batedor** | `6 / 13 / 8 / 15 / 6 / 7` | `299` (Shabby Bow / *Arco Gasto*) + `305 × 1000` (Arrows) |

- **Gender (`gender`):** `1 = Male`, `2 = Female`.
- **Appearance (`hair_index`, `face_index`, `shirt_index`, `bottom_index`):** `0..2` indices resolved server-side using `starter_items.json`:
  - `hair_id = (class_id - 1) * 6 + (gender - 1) * 3 + hair_index + 1` (IDs `1..24`)
  - `face_id = (class_id - 1) * 6 + (gender - 1) * 3 + face_index + 25` (IDs `25..48`)
  - `shirt_id = (gender - 1) * 3 + shirt_index + 49` (M: `49..51`, F: `52..54`)
  - `bottom_id = 58 + bottom_index` (Male: `58..60` Cotton Shorts) or `55 + bottom_index` (Female: `55..57` Short Skirt)
  - GM accounts (`is_gm = true`) additionally receive the visual GM outfit (`763, 764, 766, 767`) without altering any functional flow.
- **Stat Indices (`stat_index`, v1.1.0):** `0 = STR`, `1 = DEX`, `2 = INT`, `3 = VIT`, `4 = LUK`, `5 = WIS`.
- **Inventory Containers (`container`, v1.1.0):** `0 = Equipped`, `1 = CosmeticWardrobe` (**0 combat stats**, anti-P2W), `2 = Equip`, `3 = Etc`, `5 = Warehouse` (account-wide), `6 = GiftBox`. **Container `4` (Cash) is banned.**
- **Party Modes (v1.1.0):** `drops_method` (`0 = FFA`, `1 = RoundRobin`, `2 = Random`, `3 = LeaderOnly`); `payment_method` (`0 = Split`, `1 = Picker`).
- **Guild Ranks (v1.1.0):** `1 = Member`, `2 = Senior`, `3 = Elder`, `4 = ViceMaster`, `5 = Master`.
- **Friend Relation (v1.1.0):** `1 = Friend`, `2 = Blocked`.
- **Auction Status (v1.2.0):** `active`, `sold`, `cancelled`, `expired` (canonical **7%** fee, default **72h** expiration).
- **PlayerStore (v1.2.0):** restricted to map **`994`** (`Open Market`, **0%** fee, `open | closed`).
- **WebSocket PvP & GvG (v1.2.0):** **0 UDP `11050`**; PvP modes (`duel | ffa | team`), PvP statuses (`waiting | countdown | in_progress | ended | closed`), **24 ranks** (`1=Dualer .. 24=WonderKing`), GvG statuses (`challengable | considering_challenge | standby | in_progress | ended | cancelled`), arenas `989` (PvP) and `991` (GvG).
- **MemoryStone (v1.2.0):** item `4125` (*Teleport Stone [M]*, craft/Zed), max **10 slots** (`0..9`), strict safe-map whitelist (blocks `[Mission Map]`, `999`, PvP/GvG, and Bonus maps).

---

## 3. Full Phases 0–5 Flow (v1.0.0 — Unchanged)

```text
PHASE 0 (Login)       C -> auth.login
                      S -> auth.login_ok (+ channel.list)   |  auth.error (code 1 or 2)

PHASE 1 (Channel)     C -> channel.select {world_id, channel_id}
                      S -> channel.selected {..., max_slots: 3, characters: [...]}

PHASE 2 (Slots)       C -> char.list {}                     -> S -> char.list
                      C -> char.delete {slot, name}         -> S -> char.deleted
                      C -> char.select {slot, name}         -> S -> char.selected

PHASE 3 (Creation)    C -> char.check_name {name}           -> S -> char.check_name_result
                      C -> char.create {slot, name, ...}    -> S -> char.created

PHASE 4 (Loading)     C -> world.enter {char_name}
                      S -> world.snapshot (self, players, npcs, drops, tutorial_step, quests, notice)
                      S -> (broadcast to others on map) player.appear

PHASE 5 (Tutorial)    Map 300 (Elgale Forest):
                        player.move / player.jump / player.dash / tutorial.progress (1..6)
                        Portal (2244, 529) -> C: map.change {target_map_id: 301}
                                           -> S: player.leave (map 300) + map.changed (unicast) + player.appear (map 301)
                      Map 301 (Mooke's House):
                        npc.talk {npc_id: 16|17} -> S: npc.dialog (UNICAST!)
                        quest.accept / quest.complete -> S: quest.state (+ player.exp)
                        player.attack + mob.damage -> S: mob.damaged -> mob.die + player.exp (unicast) -> mob.respawn
                        chat.send -> S: chat.message (" : " rule) or notice (GM commands)
```

---

## 4. Detailed Messages — v1.0.0 Core (42 Frozen Types)

### 4.1 Authentication (Phase 0)

- **`auth.login`** *(C→S, ref. opcode 11)*
  `{"username": "dummy", "password": "dummy"}`
  - Password sent in the session payload; server validates with **Argon2i** (`t=2, m=16384, p=2, len=16`, `ConstantTimeCompare`, rejecting empty/malformed hashes).
  - Pre-seeded accounts: `wk3r` / `wk3r` (`is_gm: true`) and `dummy` / `dummy` (`is_gm: false`).
- **`auth.login_ok`** *(S→C, ref. opcode 12)*
  `{"code": 0, "account_id": 2, "username": "dummy", "is_gm": false, "servers": [...]}`
- **`auth.error`** *(S→C, ref. opcode 12)*
  `{"code": 1|2, "reason": "account_not_exist"|"wrong_password"|"already_logged_in", "message": "..."}`

### 4.2 Servers & Channels (Phase 1)

- **`channel.list`** *(C→S `{}` / S→C `{"servers": [...]}`)*
- **`channel.select`** *(C→S, ref. opcode 13)*: `{"world_id": 1, "channel_id": 1}`
- **`channel.selected`** *(S→C, ref. opcode 13)*: `{"world_id": 1, "world_name": "Windus", "channel_id": 1, "channel_label": "CH.A - 01", "max_slots": 3, "characters": [...]}`
- **`channel.leave`** *(C→S `{}`, v1.2.2)*: leaves the currently selected channel while keeping the WebSocket authenticated in `StateLobby`, decrements that channel's load counter (idempotent if no channel is selected), clears pending character selection/ticket, and replies with an updated **`channel.list`** (echoing `seq`).

### 4.3 Characters (Phases 2 & 3)

- **`char.list`** *(C→S `{}` / S→C `{"max_slots": 3, "characters": [...]}`)*
- **`char.check_name`** *(C→S, ref. opcode 14)*: `{"name": "Aventureiro"}`
- **`char.check_name_result`** *(S→C, ref. opcode 14)*: `{"name": "Aventureiro", "available": true, "code": 0, "message": "Nome disponível!"}`
- **`char.create`** *(C→S, ref. opcode 15)*: `{"slot": 0, "name": "Aventureiro", "class_id": 1, "gender": 1, "hair_index": 0, "face_index": 0, "shirt_index": 0, "bottom_index": 0}`
- **`char.created`** *(S→C, ref. opcode 15)*: `{"ok": true, "character": {...}}`
- **`char.delete`** *(C→S, ref. opcode 16)*: `{"slot": 0, "name": "Aventureiro"}`
- **`char.deleted`** *(S→C, ref. opcode 16)*: `{"ok": true, "slot": 0, "name": "Aventureiro"}`
- **`char.select`** *(C→S, ref. opcode 17)*: `{"slot": 0, "name": "Aventureiro"}`
- **`char.selected`** *(S→C, ref. opcode 17)*: `{"ok": true, "char_id": 1, "name": "Aventureiro", "map_id": 300}`

### 4.4 World Entry & Presence (Phases 4 & 5)

- **`world.enter`** *(C→S, ref. opcode 25)*: `{"char_name": "Aventureiro"}`
- **`world.snapshot`** *(S→C unicast, ref. opcode 25)*: `{"map_id", "map_name", "self", "players", "npcs", "drops", "tutorial_step", "quests", "notice"}`. In `v1.1.0`, `self` may include optional fields `bonus_stats`, `skill_points`, `job_tier`, `job_id`, `skills`, `buffs`, `items`, `active_pet` (`omitempty`, safely ignored by `v1.0.0` clients).
- **`player.appear`** *(S→C broadcast, ref. opcode 40)*: third-party player snapshot (+ optional fields `guild_name`, `buffs`, `active_pet` in `v1.1.0`).
- **`player.leave`** *(S→C broadcast, ref. opcode 41)*: `{"in_game_id": 501}`.

### 4.5 Movement, Actions & Portals (Phase 5)

- **`player.move`** *(C→S / S→C broadcast to others, ref. opcode 26)*
- **`player.jump`** *(C→S / S→C broadcast to others, ref. opcode 29)*
- **`player.dash`** *(C→S / S→C **dual broadcast** `player.dash` + `player.move`, ref. opcode 187 + 26)*
- **`player.attack`** *(C→S / S→C broadcast to others, ref. opcode 28)*
- **`map.change`** *(C→S, ref. opcode 60)*: validates portal `end_id == target_map_id`, `quest_id_condition`, and blocks excluded maps (`999`).
- **`map.changed`** *(S→C unicast, ref. opcode 60)*

### 4.6 NPCs, Quests & Monster Combat

- **`npc.talk`** *(C→S, ref. opcode 84)* → **`npc.dialog`** *(S→C **MANDATORY UNICAST**)*
- **`quest.accept`** *(C→S, ref. opcode 91)* → **`quest.state`** *(S→C unicast; additive `is_delivery?`, `is_mission?`, `mission_map_id?`, `time_limit_sec?`, `expires_at_ms?`, `remaining_sec?`, `expired?` for timed delivery & `[Mapa de Missão]` quests; `NpcInstanceState` adds `level?`, `hide_level?`, `is_mission_target?` for destructible mission targets such as `276 Black Magic Stone`)*
- **`quest.complete`** *(C→S, ref. opcode 92)*: `{"quest_id": 1, "npc_id": 16, "choice_index": 0}` (`choice_index` is optional and backwards-compatible with `v1.0.0`, selecting an index in `choose_items` from `mission_gifts.json`). The server validates `status == "active"` and inventory space atomically before granting rewards.
- **`mob.damage`** *(C→S, ref. opcode 46)* → **`mob.damaged`** *(broadcast)* → **`mob.die`** *(broadcast)* + **`player.exp`** *(unicast)* + **`drop.spawn`** *(broadcast)* → **`mob.respawn`** *(broadcast, real foothold, suppressed inside `[Mission Map]`)*.

### 4.7 Local Chat & GM Commands

- **`chat.send`** *(C→S, ref. opcode 61)*: requires exact `" : "` separator and a prefix matching `player.Name` (anti-spoofing). GM commands (`/ents`, `/spawn`, `/killall`) require `IsGM == true` and are suppressed from public chat.
- **`chat.message`** *(S→C broadcast, ref. opcode 61)*

### 4.8 Tutorial, Keep-Alive & Notices

- **`tutorial.progress`** *(C→S)* → **`tutorial.state`** *(S→C unicast)*
- **`ping` / `pong`** *(bidirectional, ref. opcode 106)*
- **`notice`** *(S→C unicast or broadcast, ref. opcode 199)*

---

## 5. v1.1.0 Extensions (78 New Types — Wave 1 + Wave 2)

All messages below require an authenticated session in `StateInGame` and strictly follow the `{type, seq, payload}` envelope.

### 5.1 Stats, Skills, Rest & Revive (9 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `player.alloc_stat` | C→S | `67` | `{"stat_index": 0..5, "amount": 1}` — validates `stat_index ∈ [0,5]` and `bonus_stats >= amount` **before** decrementing; replies with `player.stats_update`. |
| `player.alloc_skill` | C→S | `72` | `{"skill_id": 585}` — validates `skill_id` in `skills.json`, prerequisites, `max_level`, and `skill_points >= sp_cost` **before** mutating; replies with `player.stats_update`. |
| `player.skill` | Bidirectional | `30` / `71` | `{"in_game_id", "skill_id", "skill_level", "facing", "x", "y", ...}` — validates learned skill (`skill_id` + `skill_level`), anti-spoofing, sufficient MP, and server-side cooldown; applies buffs/heals when applicable and broadcasts `hp/max_hp/mp/max_mp`. |
| `player.rest` | C→S | `71` / `99` | `{"resting": true\|false}` — toggles `Rest` buff (SID `41`), accelerating regen from `25s/30s` to `5s/8s`. Automatically interrupted on movement, attack, or incoming damage. |
| `player.revive` | C→S | `52` | `{}` — **never accepts `map_id` from the client**. Requires `hp == 0`; server resolves destination strictly via `RespawnMapID` and restores 100% HP/MP. |
| `player.stats_update` | S→C unicast | `58` / `59` | Authoritative snapshot: `ok`, `in_game_id`, `level`, `job_tier`, `job_id`, `hp/max_hp`, `mp/max_mp`, `stats`, `bonus_stats`, `skill_points`, `derived` (`DerivedStatsState`), `skills`, `buffs`, `is_resting`, `error`. |
| `player.buff_update` | S→C broadcast | `71` / `99` | `{"in_game_id", "action": "applied"\|"refreshed"\|"expired"\|"cancelled", "buff", "buffs"}`. |
| `player.death` | S→C broadcast | `51` | Emitted **exactly once** when `hp == 0`: `{"in_game_id", "killer_object_id", "killer_in_game_id", "respawn_map_id"}`. Clears `Target` on all mobs. |
| `player.revived` | S→C unicast/broadcast | `52` | `{"ok", "in_game_id", "map_id", "x", "y", "hp", "max_hp", "mp", "max_mp", "error"}`. |

### 5.2 Inventory, Drops, Shops & Warper (12 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `drop.spawn` | S→C broadcast | `44` | `{"object_id", "item_id", "amount", "x", "y", "owner_in_game_id", "party_id", "ttro_seconds", "ttl_seconds"}`. Rejects items listed in `anti_p2w_exclusions.json`. |
| `drop.pickup` | Bidirectional | `49` | C→S `{"object_id"}` → validates distance `<= 160px`, TTRO (`30s`), party `DropsMethod`, and free space; S→C `{"ok", "object_id", "picker_in_game_id", "item_id", "amount", "is_zed", "zed", "item", "error"}`. |
| `drop.disappear` | S→C broadcast | `45` | `{"object_id", "reason": "expired"\|"picked_up"}`. |
| `inventory.equip` | C→S | `53` | `{"uid", "from_container", "from_slot", "target_slot", "cosmetic"}` — validates `class_req` (Job 1..3), `sex`, `level_req`, `slot_no/slot_no2`. `cosmetic=true` equips into container `1` (`CosmeticWardrobe`, 0 stats). Rejects container `4`. |
| `inventory.unequip` | C→S | `54` | `{"uid", "from_container", "from_slot", "target_slot"}`. |
| `inventory.move` | C→S | `55` | `{"container", "from_slot", "to_slot"}` — swaps or merges stacks respecting `max_stack >= 1`. Rejects container `4`. |
| `inventory.use` | C→S | `63` / `184` | `{"uid", "container", "slot", "item_id"}` — validates slot ownership (fixes legacy `op 184` exploit), supports Town Scroll `432` (`Pergaminho da Cidade` — consumes 1 scroll ACID and teleports to `respawn_map_id` with `map.changed` `reason: "town_scroll"`, `vfx: "town_scroll"`, zero fake death/EXP loss), registers classic Monster Book cards (all 7 non-P2W 3-card sets, pushing `monsterbook.state` + `player.stats_update`, rejecting Cash Boss Cards `4506..4508`/`4833..4835`), and applies anti-P2W sanitization to `Event_Gift` boxes (`5026..5028`), blocking excluded boxes (`842, 5141..5143, 5768`). |
| `inventory.drop` | C→S | `56` | `{"uid", "container", "slot", "amount", "zed_amount"}` — supports partial stacks (`0 < amount <= count`) and Zed drops (`435`, validating balance). |
| `inventory.update` | S→C unicast | `53..66` | `{"ok", "reason", "zed", "equipped", "items": ItemInstanceState[], "granted_items", "error"}`. |
| `shop.buy` | C→S | `65` | `{"npc_id", "shop_index", "quantity"}` — requires a merchant NPC (29 shops in `shops.json`; rejects the 8 `Wapi` Warpers) on the current map; price and bundle size are resolved strictly server-side in an ACID transaction. |
| `shop.sell` | C→S | `66` | `{"npc_id", "uid", "container", "slot", "quantity"}` — `Etc = 20 Zed/unit`; `Equip = Round((lvl*(lvl-1)+30)/10)*10`. |
| `warper.use` | C→S | `252` | `{"npc_id", "route_index"}` — validates one of the 8 `Wapi` NPCs on the current map; server resolves `dest_map_id`, `cost_zed`, and `min_level` (`char.Level >= route.MinLevel`) exclusively from `warper_routes.json`, deducts Zed ACID-safely, and emits `map.changed`. |

### 5.3 Quests, Job Change, Mission Maps & PT Missions (6 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `quest.abandon` | C→S | `88` | `{"quest_id"}` — abandons a quest with `status == "active"` (removing any undelivered `deliver_item_id` and persisting ACID), returning `quest.state`. Timed quests also auto-expire on server tick (`status: "abandoned"`, `expired: true`). |
| `job.change` | C→S | `143` | `{"target_tier": 2\|3, "target_job_id": 5..20, "npc_id"}` — validates level (`Job2 Lv30`, `Job3 Lv60`), completed quest, and classic job tree (`11=Archer→20=Ranger`, `12=Gunner→19=Gunslinger`). **Strictly rejects `target_tier >= 4` or `target_job_id >= 21` (`Job4`).** |
| `job.changed` | S→C unicast/broadcast | `142` / `143` | `{"ok", "in_game_id", "class_id", "job_tier", "job_id", "job_name", "error"}`. |
| `pt_mission.accept` | C→S | `178` | `{"mission_id", "npc_id"}` — accepts a Part-Time Mission from `pt_missions.json` (`SubSct3+4`). |
| `pt_mission.complete` | C→S | `180` | `{"mission_id", "npc_id"}` — atomically consumes required items before granting Zed/EXP/items. |
| `pt_mission.update` | S→C unicast | `179` / `181` | `{"ok", "mission", "missions", "rewards_granted", "error"}`. |

### 5.4 P2P Economy, Warehouse, Enchant, Craft & Mining (17 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `trade.request` | C→S | `79` | `{"target_in_game_id"}` — starts FSM in `requested` state (30s TTL) on the same map. |
| `trade.respond` | C→S | `79` | `{"trade_id", "from_in_game_id", "accept"}` — accepts (`open`) or declines (`cancelled`). |
| `trade.offer` | C→S | `80` | `{"trade_id", "add_item_uid", "add_count", "remove_item_uid", "zed"}` — reserves items in escrow by `UID`; modifying an offer in `locked_one` reverts both sides to `open`. |
| `trade.lock` | C→S | `81` | `{"trade_id"}` — transitions `open → locked_one → locked_both`. |
| `trade.confirm` | C→S | `82` | `{"trade_id"}` — after `locked_both`, simulates inventory capacity and runs `CommitTrade` in a single SQLite ACID transaction (locks ordered by `CharID`). |
| `trade.cancel` | C→S | `81` | `{"trade_id"}` — cancels and releases escrow (also triggered automatically on disconnect/death/map change). |
| `trade.state` | S→C unicast | `79..82` | `{"ok", "trade_id", "status", "initiator": TradeSideState, "partner": TradeSideState, "reason", "error"}`. |
| `warehouse.list` | C→S | `101` | `{"npc_id"}` — queries the account-shared warehouse by `AccountID`. |
| `warehouse.deposit` | C→S | `102` / `242` | `{"npc_id", "item_uid", "count", "target_slot", "zed"}` — ACID transaction with per-`AccountID` lock. |
| `warehouse.withdraw` | C→S | `103` / `242` | `{"npc_id", "item_uid", "count", "target_slot", "zed"}` — ACID transaction with per-`AccountID` lock. |
| `warehouse.state` | S→C unicast | `101..103` | `{"ok", "account_id", "max_slots", "warehouse_zed", "player_zed", "items", "error"}`. |
| `item.enchant` | C→S | `154` | `{"target_item_uid", "stone_item_uid"}` — forbids items in `Equipped(0)`, requires stone type `50`/`51`, anti-underflow at `+0/+1`, `20%` break chance only at `+5..+9`, cap `+10`. |
| `item.enchant_result` | S→C unicast | `154` | `{"ok", "target_item_uid", "item_id", "outcome": "success"\|"fail"\|"broken", "old_level", "new_level", "destroyed", "item", "error"}`. |
| `craft.make` | C→S | `138` / `161` | `{"mode": "craft"\|"cook", "recipe_item_id", "npc_id"}` — consumes materials (across stacks) + Zed (`10,000` craft / `0` cook) in an ACID transaction. |
| `craft.result` | S→C unicast | `138` / `158` | `{"ok", "mode", "recipe_item_id", "result_item", "zed_spent", "zed", "mixer_level", "error"}`. |
| `mining.gather` | C→S | `343..345` | `{"action": "gather"\|"start"\|"stop", "node_id"}` — requires map `890` (`[Mina]`) and classic pickaxe `436`; excludes `4351/4475` and `4352 Wonder Stone`. |
| `mining.result` | S→C unicast | `345` | `{"ok", "active", "gathered": ItemStack[], "message"?, "messages"?, "error"}` — formatted PT-BR feedback (`Mineração> <Item> obtido`, `Picareta necessária`) plus unicast `notice` on gather. |

### 5.5 Social — Extended Chat, Party, Party Forum, Friends, Guild & Pets (34 types)

- **Extended Chat (3 types):**
  - **`chat.whisper`** *(bidirectional, op `139`)*: `{"to_name", "from_name", "from_in_game_id", "message", "ok", "error"}` — cross-channel, enforces blocklist, and reports real errors when offline.
  - **`chat.party`** *(bidirectional, op `174` `#`)*: `{"sender_in_game_id", "sender_name", "message", "error"}` — broadcasts to party members.
  - **`chat.guild`** *(bidirectional, op `224` `@`)*: `{"guild_id", "sender_char_id", "sender_name", "message", "error"}` — cross-channel broadcast to guild members.
- **Party & Party Forum (10 types):**
  - **`party.invite`** (`125`), **`party.respond`** (`126`), **`party.leave`** (`127`), **`party.kick`** (`127`), **`party.transfer`** (`240`), **`party.loot_mode`** (`128`/`377`), **`party.state`** (`175` — live HP/MP/map/level sync, max 4 members, leader rotation without disbanding when `>= 2` members remain).
  - **`party.forum_post`** (`368`), **`party.forum_list`** (`368`), **`party.forum_state`** (`368` — global monotonic `atomic.Int64` ID, keyed by `CharID`, automatic expiration).
- **Friends & Blocklist (7 types):**
  - **`friend.invite`** (`166`), **`friend.respond`** (`166`), **`friend.remove`** (`169`), **`friend.block`** (`169`), **`friend.list`** (`167`), **`friend.state`** (`167`/`168` — `online: true` when connected), **`friend.status`** (`170`/`171` — cross-channel presence push). Bidirectional ACID persistence in `character_friends`.
- **Cross-Channel Guild (9 types):**
  - **`guild.create`** (`205` — requires and consumes item `1675` *Guild Union Stone*, name `UNIQUE COLLATE NOCASE` 2..16 chars), **`guild.invite`** (`207`), **`guild.respond`** (`208`), **`guild.leave`** (`210`), **`guild.expel`** (`211`), **`guild.promote`** (`216`, ranks `1..4`), **`guild.transfer`** (`218`/`219`), **`guild.disband`** (`213`), **`guild.state`** (`223` — online + offline roster, notice, emblem, rank-based RBAC).
- **Non-P2W Pets (5 types):**
  - **`pet.summon`** (`116` — requires `satiety > 0`), **`pet.dismiss`** (`117`), **`pet.feed`** (`122` — **only** `3934 Pet Food` `+20` satiety; `4479 Super Pet Food` is banned), **`pet.loot`** (`118` — validates active pet, distance, and TTRO), **`pet.state`** (`116..124` — replicates `active_pet` in `world.snapshot` and `player.appear`).

---

## 6. v1.2.0 Extensions (38 New Types — Wave 3)

All messages below are **100% additive** on top of `v1.0.0` + `v1.1.0`, require an authenticated session in `StateInGame`, run **exclusively over WebSocket** (zero UDP `11050`), and strictly obey the anti-P2W policy.

### 6.1 Cross-Channel Auction House (5 types — 7% Fee)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `auction.list` | C→S | `327` | `{"page", "page_size", "item_id", "query"}` — paginated query over active cross-channel listings. |
| `auction.create` | C→S | `328` | `{"item_uid", "count", "price_zed", "duration_hours"}` — moves real `ItemInstance.UID` into ACID escrow (72h default, rejects P2W/container 4). |
| `auction.buy` | C→S | `329` | `{"listing_id"}` — anti-race ACID purchase (`status='active'`, `expires_at > now`, `buyer != seller`); price read server-side; **7%** fee deducted on seller payout. |
| `auction.cancel` | C→S | `330` | `{"listing_id"}` — validates `seller_char_id == requester` and returns the item in an ACID transaction. |
| `auction.state` | S→C unicast | `327` | `{"ok", "event", "listings": AuctionListingState[], "page", "page_size", "total", "fee_rate_pct": 7, "error"}`. |

### 6.2 Offline Mail + ACID Attachments (6 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `mail.list` | C→S | `361` | `{"page", "page_size"}` (or `{}`) — lists persisted inbox including offline deliveries. |
| `mail.send` | C→S | `362` | `{"to_name", "subject", "body", "zed_amount", "item_uid", "item_count"}` — delivers to online or offline recipient; atomically deducts Zed and removes attached item from sender. |
| `mail.read` | C→S | `363` | `{"mail_id"}` — marks the recipient's message as read. |
| `mail.claim` | C→S | `364` | `{"mail_id"}` — single-claim ACID redemption (`is_claimed 0 -> 1`, anti-dupe) of attached Zed and/or item. |
| `mail.delete` | C→S | `365` | `{"mail_id"}` — deletes recipient's message (**refuses** if an unclaimed attachment exists). |
| `mail.state` | S→C unicast | `361` | `{"ok", "event", "messages": MailMessageState[], "unread_count", "error"}`. |

### 6.3 PlayerStore Map 994 (6 types — 0% Fee)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `pstore.open` | C→S | `189` | `{"title", "items": [{"item_uid", "count", "price_zed"}]}` — requires **map `994` (`Open Market`)**, real ownership of each `item_uid`, and moves quantities into ACID escrow (never accepts client-forged items). |
| `pstore.close` | C→S | `190` | `{}` — closes store and returns escrowed items ACID-safely (also triggered automatically on disconnect or leaving map 994). |
| `pstore.list` | C→S | `191` | `{}` — lists open personal stores on map 994. |
| `pstore.view` | C→S | `192` | `{"store_id"}` — inspects items and prices of an open store. |
| `pstore.buy` | C→S | `193` | `{"store_id", "store_item_id", "count"}` — **0% fee** ACID purchase; debits buyer, credits owner, transfers real item, and auto-closes store when emptied. |
| `pstore.state` | S→C | `194` | `{"ok", "event", "store": PStoreStateInfo, "stores": PStoreStateInfo[], "error"}`. |

### 6.4 PvP Rooms & GvG over WebSocket (11 types — ZERO UDP `11050`)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `pvp.create` | C→S | `382` | `{"title", "password", "max_players", "mode"}` — creates a WebSocket PvP room with validated optional password and no dummy `TestChar` room. |
| `pvp.join` | C→S | `383` | `{"room_id", "password"}` — validates password and room capacity. |
| `pvp.leave` | C→S | `389` | `{}` — leaves room/arena with deterministic cleanup (also on disconnect). |
| `pvp.ready` | C→S | `390` | `{"ready"}` — tracks individual readiness per `CharID`. |
| `pvp.start` | C→S | `391` | `{}` — starts match once everyone is ready, instantiating arena `989`. |
| `pvp.hit` | C→S | `null` | `{"target_in_game_id", "skill_id"}` — 100% authoritative PvP combat over WebSocket (completely replaces UDP `11050`). |
| `pvp.state` | S→C | `419` | `{"ok", "event", "room", "rooms", "scores", "status", "winner_in_game_id", "error"}`. |
| `pvp.rank` | Bidirectional | `420` | C→S `{"char_id", "limit"}` → S→C `{"ok", "points", "wins", "losses", "draws", "rank_level", "rank_name", "leaderboard", "error"}` (24 ranks `1..24`). |
| `gvg.challenge` | C→S | `302` | `{"target_guild_id"}` — challenges target guild (requires rank `>= 4`). |
| `gvg.respond` | C→S | `303` | `{"match_id", "accept"}` — accepts/declines challenge (requires rank `>= 4`); coordinates cross-channel arena `991`. |
| `gvg.state` | S→C | `310` | `{"ok", "event", "match_id", "guild_a_id", "guild_b_id", "score_a", "score_b", "status", "winner_guild_id", "error"}` — outcome persisted in `gvg_records`. |

### 6.5 Classic Extra Content (10 types)

| Type | Direction | Legacy Opcode | Payload / Authoritative Rules |
|---|---|---:|---|
| `monsterbook.list` | C→S | `358` | `{}` — lists unlocked mobs (`character_monsterbook`) and active transformation. |
| `monsterbook.transform` | C→S | `359` | `{"mob_id"}` — transforms into any unlocked mob in the data-driven catalog (`mob_id=0` reverts). |
| `monsterbook.state` | S→C | `358` | `{"ok", "event", "unlocked_mobs": MonsterBookEntry[], "transformed_mob_id", "error"}`. |
| `wonderpuzzle.submit` | C→S | `288` | `{"puzzle_id", "answer_indices"}` — strictly server-side validation and closed reward table. |
| `wonderpuzzle.state` | S→C | `289` | `{"ok", "event", "puzzle_id", "solved", "reward_zed", "reward_item_id", "error"}`. |
| `wondergate.enter` | C→S | `351` | `{"gate_id"}` — validates active gate on the channel before transporting to Bonus Map `903/904`. |
| `wondergate.state` | S→C | `349` | `{"ok", "event", "active_gates": WonderGateInfo[], "current_gate_id", "error"}`. |
| `memorystone.bind` | C→S | `324` | `{"slot", "label"}` — saves coordinates in slot `0..9` validating the safe-map whitelist (blocks `[Mission Map]`, `999`, PvP, GvG, Bonus). |
| `memorystone.use` | C→S | `325` | `{"slot"}` — consumes item `4125` (*Teleport Stone [M]*) and teleports to the slot after re-validating the whitelist. |
| `memorystone.state` | S→C | `324` | `{"ok", "event", "slots": MemoryStoneSlot[], "error"}`. |

---

## 7. v1.2.1 Extensions (4 New Types + Additive Fields — E2E Wiring)

All `v1.2.1` additions are **100% additive and backwards-compatible** with `v1.0.0`, `v1.1.0`, and `v1.2.0` clients (all new fields on existing messages use `omitempty`).

### 7.1 New Message Types (4 types)

| Type | Direction | Payload / Authoritative Rules |
|---|---|---|
| `player.set_quickslot` | C→S | `{"slot": 0..3, "kind": ""\|"item"\|"skill", "id": int}` — binds (or clears when `kind == ""` or `id <= 0`) a quickslot A/S/D/F persisted in `character_quickslots`. |
| `player.quickslots_update` | S→C unicast | `{"ok": bool, "quickslots": QuickslotEntry[], "error": string}` — returns authoritative state of persisted A/S/D/F quickslots (`QuickslotEntry{slot, kind, id}`). |
| `mob.move` | S→C broadcast | `{"object_id", "x", "y", "vel_x", "facing", "state"}` — authoritative monster AI movement on the map (`idle \| patrol \| chase \| attack \| return`). |
| `mob.attack` | S→C broadcast | `{"object_id", "target_in_game_id", "damage", "target_hp", "target_max_hp", "dead"}` — authoritative monster attack against a player on the map. |

### 7.2 Additive Fields on Existing Contracts (`omitempty`)

- **`PlayerState` (in `world.snapshot`):** adds `quickslots?: QuickslotEntry[]` (A/S/D/F shortcuts loaded from `character_quickslots`).
- **`MonsterBookEntry` / `MonsterBookStateResp` (`monsterbook.state`):**
  - `MonsterBookEntry` adds `cards_collected?: int[]`, `cards_required?: int[]`, and `card_counts?: map<string,int>` (`{"A": 1, "B": 1, "C": 1}`, persisted in `character_monsterbook_cards.count`).
  - `MonsterBookStateResp` adds `registered_cards?: int[]`, `passive_bonus?: MonsterBookPassiveBonusState`, and card-registration announcement fields (`card_item_id?`, `card_slot?`, `card_label?`, `announcement?` e.g. `"Carta Puma A adicionada."`, mirrored via unicast `notice` `level: "announcement"` `"Anúncio : Carta Puma A adicionada."`).
- **`NpcDialogResp` (`npc.dialog`):** adds `warper_routes?: WarperRouteOption[]` (`route_index`, `dest_map_id`, `dest_map_name`, `cost_zed`, `required_level`, `min_level?`) for `Wapi` Warper NPCs (e.g., `442` / `553`).
- **`MapChangedResp` (`map.changed`):** adds `map_meta?: MapChangedMeta` (`map_id`, `name`, `width`, `height`, `respawn_map_id`, `is_mission_map`, `footholds: MapFootholdMeta[]`, `portals: MapPortalMeta[]`, `npcs: MapNPCMeta[]`), plus additive `reason?` & `vfx?` (e.g. `"town_scroll"`).

---

## 7.5. v1.2.2 Extensions (3 New Types — Lobby, Game Options & Restart Parity)

All `v1.2.2` additions are **100% additive and backwards-compatible** with `v1.0.0`, `v1.1.0`, `v1.2.0`, and `v1.2.1` clients.

| Type | Direction | Payload / Authoritative Rules |
|---|---|---|
| `channel.leave` | C→S | `{}` — valid in `StateLobby` (rejected with `auth.error` in `StateUnauth` and `notice` warn in `StateInGame`). Atomically clears the session's selected `(world_id, channel_id)`, decrements the channel's load counter if one was selected (idempotent, never underflows), clears any pending character selection/ticket, keeps the session authenticated on the same WebSocket connection, and replies with an updated `channel.list` (`{"servers": [...]}`) echoing `seq`. |
| `player.options` | Bidirectional (`74`) | `{"bgm_level": 0..5, "sfx_level": 0..5, "refuse_whisper", "refuse_party", "refuse_friend", "refuse_trade", "refuse_quest_alert", "refuse_mail", "refuse_pvp", "ok"?, "error"?}` — valid in `StateInGame`. Clamps audio steps to `0..5`, stores the 7 classic social-refusal flags on the session, enforces `refuse_whisper`, `refuse_party`, `refuse_friend`, `refuse_trade`, and `refuse_mail` live, and echoes normalized options with `ok: true`. |
| `player.restart` | C→S (`73`) | `{"target"?: "char_select"\|"channel"}` — valid in `StateInGame`. Runs cleanup hooks (cancels active trade/escrow, party/PvP/monsterbook runtime), saves character ACID, leaves `MapRoom` (broadcasting `player.leave`), transitions session cleanly `StateInGame → StateLobby` on the same WebSocket, and replies with `char.list` (for `"char_select"`, default) or decrements channel load & replies with `channel.list` (for `"channel"`). |

- **Channel label formatting (2010 parity):** channel labels in `auth.login_ok`, `channel.list`, and `channel.selected` use `CH.<group> - <nn>` (`CH.A - 01` .. `CH.C - 05`).
- **Additive `v1.2.2` fields (`omitempty`, 100% backwards-compatible):**
  - **`PlayerJump` (`player.jump`):** adds `drop_down?: bool` and `jump_flag?: int` (`1 = normal`, `10001 = drop_down` one-way platform drop, `30001 = double_jump`). Server normalizes either representation (`drop_down: true` ↔ `jump_flag: 10001`, `double_jump: true` ↔ `jump_flag: 30001`, default `jump_flag: 1`) before broadcasting.
  - **`QuestObjectiveProgress` & `NpcQuestOffer`:** `QuestObjectiveProgress` adds `target_name?: string` (localized PT-BR mob/item/NPC label); `NpcQuestOffer` adds `objectives?: QuestObjectiveProgress[]`, `reward_zed?: int`, `reward_exp?: int`, `fixed_rewards?: QuestRewardItem[]`, and `choice_rewards?: QuestRewardItem[]` (for selectable reward pickers like Quest 7 at Chief Draff `13`); `world.snapshot` (`QuestProgress.objectives`) populates multi-objective arrays (e.g. Quest 7 `Para Elgale`: `5× Puma Vermelho` + `5× Puma Azul`).
  - **`QuestCompleteReq` (`quest.complete`):** adds backwards-compatible `reward_index?: int` alias alongside `choice_index?: int` (takes precedence when present; validated against `0 <= idx < len(choice_rewards)`).
  - **Equipment swap live broadcast (`inventory.equip` / `inventory.unequip`):** swapping gear between equipped slot and bag slot atomically recalculates derived stats, pushes `player.stats_update` to the player, and broadcasts updated `Equipped` via `player.appear` to other players on the same map.

---

## 8. Non-Negotiable Policy (Anti-P2W / Anti-Idle / Anti-UDP)

This contract **explicitly forbids** any message, field, or mechanic related to:
- Cash Shop (`Cash_BuyItem`, `Cash_GiftItem`, `Cash_Inventory`, container `4`, map `999 Item Mall`);
- `Job4` / `fourthjob` (IDs `21..28`, `target_tier >= 4`);
- Gacha / Raffle / Wonderstone (`4352`), Bozer Exchange, Megaphones (`Server_Mic`), Attendance, Attraction/Fame;
- Auto-battle, auto-quest, `CashItemRecall`, `Renew`, or `4479 Super Pet Food`;
- Combat stats on cosmetics (`ContainerCosmeticWardrobe = 1` has **strictly 0 stats**);
- Client-chosen arbitrary teleportation (`player.revive`, `warper.use`, and `memorystone.*` enforce server-side validation/whitelists; global `3702 Teleport Stone` remains excluded);
- **Legacy UDP `11050` transport** (opcodes `386, 387, 388, 405, 406, 407` abolished in favor of authoritative WebSocket).

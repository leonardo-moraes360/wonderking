extends Node

## Estado global do cliente Wonder World + carregador dos JSONs canônicos em shared/data/.

signal state_updated
signal tutorial_updated(step: int, text_ptbr: String, completed: bool)
signal quests_updated
signal chat_appended(line: String)
signal notice_appended(level: String, message: String)
signal inventory_updated
signal stats_updated
signal skills_updated
signal buffs_updated(in_game_id: int, buffs: Array)
signal drops_updated
signal monsterbook_updated
signal quickslots_updated
signal rest_state_changed(resting: bool)
signal death_state_changed(dead: bool)

const PREFS_PATH := "user://wk_prefs.cfg"

const QUICKSLOT_KEYS: Array[String] = ["A", "S", "D", "F"]
const QUICKSLOT_INDEX_BY_KEY := {
	"A": 0,
	"S": 1,
	"D": 2,
	"F": 3,
}
const SKILL_ID_REST := 41

const CONTAINER_EQUIPPED := 0
const CONTAINER_COSMETIC := 1
const CONTAINER_EQUIP := 2
const CONTAINER_ETC := 3
const CONTAINER_WAREHOUSE := 5
const CONTAINER_GIFTBOX := 6
const ITEM_ID_ZED := 435

# Dados canônicos carregados de wonder-world/shared/data/
var shared_data_dir: String = ""
var starter_items_data: Dictionary = {}
var classes_by_id: Dictionary = {}
var stat_labels_ptbr: Dictionary = {
	"str": "Força",
	"dex": "Agilidade",
	"int": "Inteligência",
	"vit": "Vitalidade",
	"luck": "Sorte",
	"wis": "Espírito",
}
var clothing_by_gender: Dictionary = {}
var npcs_data: Dictionary = {}
var npcs_by_id: Dictionary = {}
var quests_by_id: Dictionary = {}
var tutorial_steps: Array = []
var mappic_atlases: Dictionary = {}
var _map_cache: Dictionary = {}
var _dynamic_map_meta_cache: Dictionary = {} # map_id (int) -> Dictionary (MapMeta v1.2.1)
var current_map_meta: Dictionary = {}

# Catálogos opcionais v1.1/v1.2 carregados sob demanda (sem quebrar se ainda não exportados)
var items_catalog: Dictionary = {}       # item_id (int) -> Dictionary
var skills_catalog: Dictionary = {}      # skill_id (int) -> Dictionary
var monsterbook_catalog: Dictionary = {} # mob_id (int) -> Dictionary
var shops_by_npc: Dictionary = {}        # npc_id (int) -> Dictionary {npc_id, name_ptbr, items: Array}

# Sessão autenticada (Fases 0-3)
var account_id: int = 0
var username: String = ""
var is_gm: bool = false
var saved_username: String = ""
var save_id_enabled: bool = true

var servers: Array = []
var selected_world_id: int = 1
var selected_world_name: String = "Windus"
var selected_channel_id: int = 1
var selected_channel_label: String = "CH.A - 01"

var max_slots: int = 3
var characters: Array = []
var selected_slot: int = 0
var pending_create_slot: int = 0

# Estado ativo no mundo (Fases 4-5)
var active_char_id: int = 0
var active_char_name: String = ""
var pending_map_id: int = 300
var current_map_id: int = 300
var current_map_name: String = "Floresta de Elgale (Tutorial)"

var self_player: Dictionary = {}
var remote_players: Dictionary = {} # in_game_id (int) -> Dictionary
var npcs_on_map: Dictionary = {}    # object_id (int) -> Dictionary
var drops_on_map: Dictionary = {}   # object_id (int) -> Dictionary

var tutorial_step: int = 1
var tutorial_completed: bool = false
var tutorial_text_ptbr: String = ""

var quests_state: Dictionary = {}   # quest_id (int) -> Dictionary
var chat_history: Array[String] = []
var last_notice: String = ""

# Estado v1.1/v1.2: Inventário, Stats Derivados, Skills, Buffs, Livro de Monstros & Quickslots
var inventory_items: Array = []          # Array[Dictionary] (ItemInstanceState)
var equipped_ids: Array = []             # Array[int] (resumo de IDs equipados)
var bonus_stats: int = 0
var skill_points: int = 0
var derived_stats: Dictionary = {}       # DerivedStatsState
var is_resting: bool = false
var is_dead: bool = false
var learned_skills: Dictionary = {}      # skill_id (int) -> Dictionary {skill_id, level, cooldown_remaining_ms, cooldown_until_msec}
var active_buffs: Array = []             # Array[Dictionary] (BuffState do jogador local)
var remote_buffs: Dictionary = {}        # in_game_id (int) -> Array[Dictionary]
var monsterbook_unlocked: Dictionary = {} # mob_id (int) -> Dictionary (MonsterBookEntry + cards_collected/cards_required)
var monsterbook_registered_cards: Array = [] # Array[int] (card_item_id A/B/C registrados)
var monsterbook_passive_bonus: Dictionary = {} # {max_hp, max_mp, min_atk, max_atk, min_matk, max_matk, def, mdef, str, dex, con, int, luk, wis, hit, crit}
var monsterbook_transformed_mob_id: int = 0
var monsterbook_state: Dictionary = {}   # último payload completo de monsterbook.state
var quickslots: Dictionary = {
	"A": {},
	"S": {},
	"D": {},
	"F": {},
}


func _ready() -> void:
	shared_data_dir = _resolve_shared_data_dir()
	_load_prefs()
	_load_canonical_data()


func _resolve_shared_data_dir() -> String:
	var env_dir := OS.get_environment("WK_DATA_DIR").strip_edges()
	if not env_dir.is_empty() and DirAccess.dir_exists_absolute(env_dir):
		return env_dir

	var project_root := ProjectSettings.globalize_path("res://").rstrip("/")
	var candidates: Array[String] = [
		project_root.get_base_dir().path_join("shared/data"),
		ProjectSettings.globalize_path("res://../shared/data"),
		OS.get_executable_path().get_base_dir().path_join("../shared/data"),
	]
	for path in candidates:
		var cleaned := path.simplify_path()
		if DirAccess.dir_exists_absolute(cleaned):
			return cleaned
	return project_root.get_base_dir().path_join("shared/data")


func _load_json_file(abs_or_res_path: String, warn_missing: bool = true) -> Variant:
	if not FileAccess.file_exists(abs_or_res_path):
		if warn_missing:
			push_warning("GameState: arquivo JSON não encontrado: %s" % abs_or_res_path)
		return null
	var file := FileAccess.open(abs_or_res_path, FileAccess.READ)
	if file == null:
		push_warning("GameState: falha ao abrir JSON: %s" % abs_or_res_path)
		return null
	var text := file.get_as_text()
	file.close()
	var parsed: Variant = JSON.parse_string(text)
	if parsed == null:
		push_warning("GameState: JSON inválido em %s" % abs_or_res_path)
	return parsed


func _load_canonical_data() -> void:
	# 1. starter_items.json
	var si: Variant = _load_json_file(shared_data_dir.path_join("starter_items.json"))
	if si is Dictionary:
		starter_items_data = si
		if si.has("stat_labels_ptbr") and si["stat_labels_ptbr"] is Dictionary:
			stat_labels_ptbr = si["stat_labels_ptbr"]
		if si.has("clothing_by_gender") and si["clothing_by_gender"] is Dictionary:
			clothing_by_gender = si["clothing_by_gender"]
		classes_by_id.clear()
		for cls in si.get("classes", []):
			if cls is Dictionary and cls.has("id"):
				classes_by_id[int(cls["id"])] = cls

	# 2. npcs_tutorial.json
	var nd: Variant = _load_json_file(shared_data_dir.path_join("npcs_tutorial.json"))
	if nd is Dictionary:
		npcs_data = nd
		npcs_by_id.clear()
		for npc in nd.get("npcs", []):
			if npc is Dictionary and npc.has("id"):
				npcs_by_id[int(npc["id"])] = npc
		quests_by_id.clear()
		for q in nd.get("quests", []):
			if q is Dictionary and q.has("quest_id"):
				quests_by_id[int(q["quest_id"])] = q

	# 3. tutorial_steps.json
	var ts: Variant = _load_json_file(shared_data_dir.path_join("tutorial_steps.json"))
	if ts is Dictionary and ts.has("steps") and ts["steps"] is Array:
		tutorial_steps = ts["steps"]

	# 4. assets/manifest.json (mappic_atlases)
	var manifest: Variant = _load_json_file("res://assets/manifest.json")
	if manifest is Dictionary and manifest.has("mappic_atlases") and manifest["mappic_atlases"] is Dictionary:
		mappic_atlases = manifest["mappic_atlases"]

	# 5. Catálogos opcionais das 5 frentes (items, skills, monsterbook, npcs_elgale, shops)
	reload_optional_catalogs()


func reload_catalogs() -> void:
	_map_cache.clear()
	_load_canonical_data()
	state_updated.emit()
	inventory_updated.emit()
	skills_updated.emit()
	monsterbook_updated.emit()
	quickslots_updated.emit()


func reload_optional_catalogs() -> void:
	# 5a. npcs_elgale.json (mescla não-destrutiva preservando npcs_tutorial.json)
	var ne: Variant = _load_json_file(shared_data_dir.path_join("npcs_elgale.json"), false)
	if ne is Dictionary:
		for npc in ne.get("npcs", []):
			if npc is Dictionary and npc.has("id"):
				var nid := int(npc["id"])
				if not npcs_by_id.has(nid):
					npcs_by_id[nid] = npc
				if npc.has("shop") and npc["shop"] is Dictionary:
					shops_by_npc[nid] = npc["shop"]
				elif npc.has("shop_items") and npc["shop_items"] is Array:
					shops_by_npc[nid] = {
						"npc_id": nid,
						"name_ptbr": str(npc.get("name_ptbr", "Loja")),
						"items": npc["shop_items"],
					}
		for q in ne.get("quests", []):
			if q is Dictionary and q.has("quest_id"):
				var qid := int(q["quest_id"])
				if not quests_by_id.has(qid):
					quests_by_id[qid] = q
		var shops_var: Variant = ne.get("shops", null)
		if shops_var is Array:
			for sh in shops_var:
				if sh is Dictionary and sh.has("npc_id"):
					shops_by_npc[int(sh["npc_id"])] = sh
		elif shops_var is Dictionary:
			for k in shops_var:
				if shops_var[k] is Dictionary:
					shops_by_npc[int(k)] = shops_var[k]

	# 5b. shops.json (catálogo canônico do servidor como fallback)
	var sh_canon: Variant = _load_json_file(shared_data_dir.path_join("shops.json"), false)
	if sh_canon is Dictionary:
		var list_var: Variant = sh_canon.get("shops", sh_canon)
		if list_var is Array:
			for sh in list_var:
				if sh is Dictionary and sh.has("npc_id"):
					var nid := int(sh["npc_id"])
					if not shops_by_npc.has(nid):
						shops_by_npc[nid] = sh
		elif list_var is Dictionary:
			for k in list_var:
				if str(k).is_valid_int() and list_var[k] is Dictionary:
					var nid := int(k)
					if not shops_by_npc.has(nid):
						shops_by_npc[nid] = list_var[k]

	# 5c. items_catalog.json
	var ic: Variant = _load_json_file(shared_data_dir.path_join("items_catalog.json"), false)
	if ic is Dictionary:
		items_catalog.clear()
		var items_var: Variant = ic.get("items", ic)
		if items_var is Array:
			for it in items_var:
				if it is Dictionary and it.has("id"):
					items_catalog[int(it["id"])] = it
		elif items_var is Dictionary:
			for k in items_var:
				if str(k).is_valid_int() and items_var[k] is Dictionary:
					items_catalog[int(k)] = items_var[k]

	# 5d. skills_catalog.json
	var sc: Variant = _load_json_file(shared_data_dir.path_join("skills_catalog.json"), false)
	if sc is Dictionary:
		skills_catalog.clear()
		var sk_var: Variant = sc.get("skills", sc)
		if sk_var is Array:
			for sk in sk_var:
				if sk is Dictionary and sk.has("skill_id"):
					skills_catalog[int(sk["skill_id"])] = sk
		elif sk_var is Dictionary:
			for k in sk_var:
				if str(k).is_valid_int() and sk_var[k] is Dictionary:
					skills_catalog[int(k)] = sk_var[k]

	# 5e. monsterbook_catalog.json
	var mb: Variant = _load_json_file(shared_data_dir.path_join("monsterbook_catalog.json"), false)
	if mb is Dictionary:
		monsterbook_catalog.clear()
		var mb_var: Variant = mb.get("monsters", mb.get("mobs", mb.get("entries", mb)))
		if mb_var is Array:
			for m in mb_var:
				if m is Dictionary and m.has("mob_id"):
					monsterbook_catalog[int(m["mob_id"])] = m
		elif mb_var is Dictionary:
			for k in mb_var:
				if str(k).is_valid_int() and mb_var[k] is Dictionary:
					monsterbook_catalog[int(k)] = mb_var[k]


func load_map_data(map_id: int) -> Dictionary:
	if _map_cache.has(map_id):
		return _map_cache[map_id]
	var map_path := shared_data_dir.path_join("map_%d.json" % map_id)
	var parsed: Variant = _load_json_file(map_path, false)
	if parsed is Dictionary:
		_map_cache[map_id] = parsed
		return parsed
	if _dynamic_map_meta_cache.has(map_id):
		return _build_map_data_from_meta(_dynamic_map_meta_cache[map_id])
	return {}


func get_map_meta(map_id: int) -> Dictionary:
	if _dynamic_map_meta_cache.has(map_id):
		return _dynamic_map_meta_cache[map_id]
	if int(current_map_meta.get("map_id", 0)) == map_id:
		return current_map_meta
	return {}


func has_local_map_json(map_id: int) -> bool:
	if _map_cache.has(map_id):
		return true
	return FileAccess.file_exists(shared_data_dir.path_join("map_%d.json" % map_id))


func _store_map_meta(meta_var: Variant, fallback_map_id: int) -> void:
	if not (meta_var is Dictionary) or (meta_var as Dictionary).is_empty():
		return
	var meta: Dictionary = (meta_var as Dictionary).duplicate(true)
	var mid := int(meta.get("map_id", fallback_map_id))
	if mid > 0:
		meta["map_id"] = mid
		_dynamic_map_meta_cache[mid] = meta
		current_map_meta = meta


func _build_map_data_from_meta(meta: Dictionary) -> Dictionary:
	var mid := int(meta.get("map_id", current_map_id))
	var w := float(meta.get("width", 2048))
	var h := float(meta.get("height", 825))
	if w <= 0.0:
		w = 2048.0
	if h <= 0.0:
		h = 825.0

	var normalized_fhs: Array = []
	var min_floor_x := w
	var default_y := h - 140.0
	for fh in meta.get("footholds", []):
		if not (fh is Dictionary):
			continue
		var x1 := float(fh.get("x1", 0))
		var y1 := float(fh.get("y1", default_y))
		var x2 := float(fh.get("x2", w))
		var y2 := float(fh.get("y2", default_y))
		var kind := str(fh.get("kind", "floor")).to_lower()
		var is_one_way := bool(fh.get("is_one_way", kind == "platform" or kind == "one_way"))
		normalized_fhs.append({
			"x1": x1,
			"y1": y1,
			"x2": x2,
			"y2": y2,
			"kind": kind,
			"is_one_way": is_one_way,
		})
		if kind != "wall" and minf(x1, x2) < min_floor_x:
			min_floor_x = minf(x1, x2)
			default_y = y1

	if normalized_fhs.is_empty():
		normalized_fhs.append({
			"x1": 0.0,
			"y1": default_y,
			"x2": w,
			"y2": default_y,
			"kind": "floor",
			"is_one_way": false,
		})

	var normalized_portals: Array = []
	for p in meta.get("portals", []):
		if not (p is Dictionary):
			continue
		var end_id := int(p.get("dest_map_id", p.get("end_id", 0)))
		var pname := str(p.get("name", p.get("target_name", "Mapa %d" % end_id)))
		normalized_portals.append({
			"id": int(p.get("id", 0)),
			"x": float(p.get("x", 120.0)) - 42.0,
			"y": float(p.get("y", default_y)) - 110.0,
			"w": float(p.get("w", 84.0)),
			"h": float(p.get("h", 110.0)),
			"end_id": end_id,
			"dest_x": float(p.get("dest_x", 0.0)),
			"dest_y": float(p.get("dest_y", 0.0)),
			"quest_cond": int(p.get("quest_cond", 0)),
			"is_mission_map": bool(p.get("is_mission_map", false)),
			"target_name": pname,
		})

	var normalized_spawns: Array = []
	for n in meta.get("npcs", []):
		if not (n is Dictionary):
			continue
		var kind := str(n.get("kind", "npc")).to_lower()
		var is_mob := (kind == "mob" or kind == "monster" or bool(n.get("is_hostile", false)))
		normalized_spawns.append({
			"id": int(n.get("npc_id", n.get("mob_id", n.get("id", 0)))),
			"name": str(n.get("name", "")),
			"x": float(n.get("x", 240.0)),
			"y": float(n.get("y", default_y)),
			"foothold_y": float(n.get("y", default_y)),
			"is_hostile": is_mob,
			"role": "mob" if is_mob else "npc",
		})

	return {
		"map_id": mid,
		"name": str(meta.get("name", "Mapa %d" % mid)),
		"name_ptbr": str(meta.get("name_ptbr", meta.get("name", "Mapa %d" % mid))),
		"width": w,
		"height": h,
		"respawn_map_id": int(meta.get("respawn_map_id", mid)),
		"is_mission_map": bool(meta.get("is_mission_map", false)),
		"is_dynamic_meta": true,
		"default_spawn": {
			"x": clampf(min_floor_x + 120.0, 80.0, maxf(160.0, w - 80.0)),
			"y": default_y,
		},
		"tiles": [],
		"tiles2": [],
		"animations": [],
		"footholds": normalized_fhs,
		"portals": normalized_portals,
		"spawns": normalized_spawns,
	}


func get_mappic_atlas_path(file_id: int, map_data: Dictionary = {}) -> String:
	var key := str(file_id)
	if map_data.has("tileset_assets") and map_data["tileset_assets"] is Dictionary:
		var entry: Variant = map_data["tileset_assets"].get(key)
		if entry is Dictionary:
			var uncropped := str(entry.get("atlas_uncropped", ""))
			if not uncropped.is_empty() and ResourceLoader.exists(uncropped):
				return uncropped
			var trimmed := str(entry.get("asset", ""))
			if not trimmed.is_empty() and ResourceLoader.exists(trimmed):
				return trimmed
	if mappic_atlases.has(key):
		var path := str(mappic_atlases[key])
		if ResourceLoader.exists(path):
			return path
	var fallback := "res://assets/maps/elgaill/mappic/mappic_%d.png" % file_id
	if ResourceLoader.exists(fallback):
		return fallback
	return ""


func get_class_info(class_id: int) -> Dictionary:
	return classes_by_id.get(class_id, {})


func get_class_name_ptbr(class_id: int) -> String:
	var info := get_class_info(class_id)
	if not info.is_empty():
		return str(info.get("name_ptbr", "Aventureiro"))
	match class_id:
		1:
			return "Espadachim"
		2:
			return "Mago"
		3:
			return "Ladino"
		4:
			return "Batedor"
		_:
			return "Aventureiro"


func get_npc_def(npc_id: int) -> Dictionary:
	return npcs_by_id.get(npc_id, {})


func get_quest_def(quest_id: int) -> Dictionary:
	return quests_by_id.get(quest_id, {})


func get_tutorial_step_data(step_num: int) -> Dictionary:
	for s in tutorial_steps:
		if s is Dictionary and int(s.get("step", 0)) == step_num:
			return s
	return {}


func get_tutorial_text(step_num: int) -> String:
	var data := get_tutorial_step_data(step_num)
	if not data.is_empty():
		return str(data.get("text_ptbr", ""))
	return ""


func get_character_in_slot(slot_idx: int) -> Dictionary:
	for c in characters:
		if c is Dictionary and int(c.get("slot", -1)) == slot_idx:
			return c
	return {}


func get_first_free_slot() -> int:
	for slot_idx in range(max_slots):
		if get_character_in_slot(slot_idx).is_empty():
			return slot_idx
	return -1


func get_self_in_game_id() -> int:
	return int(self_player.get("in_game_id", 0))


func get_self_name() -> String:
	var n := str(self_player.get("name", ""))
	if not n.is_empty():
		return n
	return active_char_name


func set_auth_session(payload: Dictionary) -> void:
	account_id = int(payload.get("account_id", 0))
	username = str(payload.get("username", ""))
	is_gm = bool(payload.get("is_gm", false))
	var srv: Variant = payload.get("servers", [])
	if srv is Array and not srv.is_empty():
		servers = srv
	state_updated.emit()


func set_servers(server_list: Array) -> void:
	servers = server_list
	state_updated.emit()


func set_channel_selected(payload: Dictionary) -> void:
	selected_world_id = int(payload.get("world_id", selected_world_id))
	selected_world_name = str(payload.get("world_name", selected_world_name))
	selected_channel_id = int(payload.get("channel_id", selected_channel_id))
	selected_channel_label = str(payload.get("channel_label", selected_channel_label))
	max_slots = int(payload.get("max_slots", 3))
	var chars: Variant = payload.get("characters", [])
	if chars is Array:
		characters = chars
	state_updated.emit()


func set_character_list(payload: Dictionary) -> void:
	max_slots = int(payload.get("max_slots", 3))
	var chars: Variant = payload.get("characters", [])
	if chars is Array:
		characters = chars
	state_updated.emit()


func add_or_update_character(char_data: Dictionary) -> void:
	var slot_idx := int(char_data.get("slot", -1))
	var updated: Array = []
	for c in characters:
		if c is Dictionary and int(c.get("slot", -2)) != slot_idx:
			updated.append(c)
	updated.append(char_data)
	characters = updated
	selected_slot = slot_idx
	state_updated.emit()


func remove_character_slot(slot_idx: int) -> void:
	var updated: Array = []
	for c in characters:
		if c is Dictionary and int(c.get("slot", -2)) != slot_idx:
			updated.append(c)
	characters = updated
	state_updated.emit()


func apply_world_snapshot(payload: Dictionary) -> void:
	current_map_id = int(payload.get("map_id", 300))
	current_map_name = str(payload.get("map_name", "Floresta de Elgale (Tutorial)"))
	if payload.has("map_meta"):
		_store_map_meta(payload["map_meta"], current_map_id)
	var self_data: Variant = payload.get("self", {})
	if self_data is Dictionary:
		self_player = self_data.duplicate(true)
		active_char_name = str(self_player.get("name", active_char_name))
		active_char_id = int(self_player.get("char_id", active_char_id))
		_hydrate_self_extended_fields(self_player)

	remote_players.clear()
	remote_buffs.clear()
	for p in payload.get("players", []):
		if p is Dictionary:
			var igid := int(p.get("in_game_id", 0))
			if igid != 0 and igid != get_self_in_game_id():
				remote_players[igid] = p
				var pbuffs: Variant = p.get("buffs", [])
				if pbuffs is Array:
					remote_buffs[igid] = pbuffs.duplicate(true)

	npcs_on_map.clear()
	for n in payload.get("npcs", []):
		if n is Dictionary:
			var oid := int(n.get("object_id", 0))
			npcs_on_map[oid] = n

	drops_on_map.clear()
	for d in payload.get("drops", []):
		if d is Dictionary:
			var oid := int(d.get("object_id", 0))
			drops_on_map[oid] = d

	quests_state.clear()
	for q in payload.get("quests", []):
		if q is Dictionary and q.has("quest_id"):
			quests_state[int(q["quest_id"])] = q

	tutorial_step = int(payload.get("tutorial_step", 1))
	tutorial_completed = tutorial_step > 7
	tutorial_text_ptbr = get_tutorial_text(tutorial_step)

	var notice_msg := str(payload.get("notice", ""))
	if not notice_msg.is_empty():
		last_notice = notice_msg
		append_notice("info", notice_msg)

	state_updated.emit()
	inventory_updated.emit()
	stats_updated.emit()
	skills_updated.emit()
	quickslots_updated.emit()
	buffs_updated.emit(get_self_in_game_id(), active_buffs)
	rest_state_changed.emit(is_resting)
	death_state_changed.emit(is_dead)
	drops_updated.emit()
	quests_updated.emit()
	tutorial_updated.emit(tutorial_step, tutorial_text_ptbr, tutorial_completed)


func apply_map_changed(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	current_map_id = int(payload.get("map_id", current_map_id))
	current_map_name = str(payload.get("map_name", current_map_name))
	if payload.has("map_meta"):
		_store_map_meta(payload["map_meta"], current_map_id)
	if payload.has("x"):
		self_player["x"] = float(payload["x"])
	if payload.has("y"):
		self_player["y"] = float(payload["y"])

	remote_players.clear()
	for p in payload.get("players", []):
		if p is Dictionary:
			var igid := int(p.get("in_game_id", 0))
			if igid != 0 and igid != get_self_in_game_id():
				remote_players[igid] = p

	npcs_on_map.clear()
	for n in payload.get("npcs", []):
		if n is Dictionary:
			var oid := int(n.get("object_id", 0))
			npcs_on_map[oid] = n

	drops_on_map.clear()
	for d in payload.get("drops", []):
		if d is Dictionary:
			var oid := int(d.get("object_id", 0))
			drops_on_map[oid] = d

	if payload.has("tutorial_step"):
		tutorial_step = int(payload["tutorial_step"])
		tutorial_completed = tutorial_step > 7
		tutorial_text_ptbr = get_tutorial_text(tutorial_step)
		tutorial_updated.emit(tutorial_step, tutorial_text_ptbr, tutorial_completed)

	drops_updated.emit()
	state_updated.emit()


func apply_tutorial_state(payload: Dictionary) -> void:
	tutorial_step = int(payload.get("current_step", tutorial_step))
	tutorial_completed = bool(payload.get("completed", tutorial_step > 7))
	var txt := str(payload.get("text_ptbr", ""))
	if txt.is_empty() and not tutorial_completed:
		txt = get_tutorial_text(tutorial_step)
	tutorial_text_ptbr = txt
	tutorial_updated.emit(tutorial_step, tutorial_text_ptbr, tutorial_completed)


func apply_player_exp(payload: Dictionary) -> void:
	self_player["exp"] = int(payload.get("exp", self_player.get("exp", 0)))
	self_player["max_exp"] = int(payload.get("max_exp", self_player.get("max_exp", 100)))
	self_player["level"] = int(payload.get("level", self_player.get("level", 1)))
	if payload.has("zed"):
		self_player["zed"] = int(payload["zed"])
	state_updated.emit()


func apply_quest_state(payload: Dictionary) -> void:
	var qid := int(payload.get("quest_id", 0))
	if qid > 0:
		quests_state[qid] = payload
	var rewards: Variant = payload.get("rewards_granted", {})
	if rewards is Dictionary and str(payload.get("status", "")) == "completed":
		var gained_zed := int(rewards.get("zed", 0))
		if gained_zed > 0:
			self_player["zed"] = int(self_player.get("zed", 0)) + gained_zed
	quests_updated.emit()
	state_updated.emit()


# ==============================================================================
# Aplicadores de estado v1.1 / v1.2 (Inventário, Stats, Skills, Buffs, Drops, MonsterBook)
# ==============================================================================

func _hydrate_self_extended_fields(sp: Dictionary) -> void:
	var eq_var: Variant = sp.get("equipped", [])
	if eq_var is Array:
		equipped_ids = eq_var.duplicate()
	var items_var: Variant = sp.get("items", [])
	if items_var is Array:
		inventory_items = items_var.duplicate(true)
	bonus_stats = int(sp.get("bonus_stats", bonus_stats))
	skill_points = int(sp.get("skill_points", skill_points))
	is_dead = int(sp.get("hp", 1)) <= 0
	var sk_var: Variant = sp.get("skills", [])
	if sk_var is Array:
		_ingest_skills_array(sk_var)
	var b_var: Variant = sp.get("buffs", [])
	if b_var is Array:
		active_buffs = b_var.duplicate(true)
		is_resting = _has_rest_buff(active_buffs)
	elif sp.has("is_resting"):
		is_resting = bool(sp["is_resting"])
	var qs_var: Variant = sp.get("quickslots", null)
	if qs_var is Array:
		_apply_quickslots_list(qs_var)


func _has_rest_buff(buffs_arr: Array) -> bool:
	for b in buffs_arr:
		if b is Dictionary and int(b.get("skill_id", 0)) == SKILL_ID_REST:
			return true
	return false


func _enrich_quickslot_binding(kind: String, bid: int, existing: Dictionary = {}) -> Dictionary:
	var clean_kind := kind.strip_edges().to_lower()
	if clean_kind.is_empty() or bid <= 0:
		return {}
	var out: Dictionary = existing.duplicate(true)
	out["kind"] = clean_kind
	out["id"] = bid
	if clean_kind == "item":
		var inst := find_item_in_inventory(bid, CONTAINER_ETC)
		if inst.is_empty():
			inst = find_item_in_inventory(bid)
		out["container"] = int(inst.get("container", out.get("container", CONTAINER_ETC)))
		out["slot"] = int(inst.get("slot", out.get("slot", 0)))
		if str(out.get("label", "")).is_empty():
			var idef: Dictionary = items_catalog.get(bid, {})
			out["label"] = str(idef.get("name_ptbr", "Item #%d" % bid))
	elif clean_kind == "skill":
		var sdef: Dictionary = skills_catalog.get(bid, {})
		if str(out.get("label", "")).is_empty():
			out["label"] = str(sdef.get("name_ptbr", "Skill #%d" % bid))
		if str(out.get("icon_path", "")).is_empty() and sdef.has("icon_path"):
			out["icon_path"] = str(sdef["icon_path"])
	return out


func _apply_quickslots_list(entries: Array) -> void:
	var updated_slots := {"A": {}, "S": {}, "D": {}, "F": {}}
	for entry in entries:
		if not (entry is Dictionary):
			continue
		var slot_idx := int(entry.get("slot", -1))
		if slot_idx < 0 or slot_idx >= QUICKSLOT_KEYS.size():
			continue
		var skey: String = QUICKSLOT_KEYS[slot_idx]
		var kind := str(entry.get("kind", "")).strip_edges().to_lower()
		var bid := int(entry.get("id", 0))
		if not kind.is_empty() and bid > 0:
			updated_slots[skey] = _enrich_quickslot_binding(kind, bid, entry)
		else:
			updated_slots[skey] = {}
	quickslots = updated_slots


func apply_quickslots_update(payload: Dictionary) -> void:
	if payload.has("ok") and not bool(payload.get("ok", true)):
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		return
	var list_var: Variant = payload.get("quickslots", null)
	if list_var is Array:
		_apply_quickslots_list(list_var)
		quickslots_updated.emit()
		return
	if payload.has("slot"):
		var slot_idx := int(payload.get("slot", -1))
		if slot_idx >= 0 and slot_idx < QUICKSLOT_KEYS.size():
			var skey: String = QUICKSLOT_KEYS[slot_idx]
			var kind := str(payload.get("kind", "")).strip_edges().to_lower()
			var bid := int(payload.get("id", 0))
			if kind.is_empty() or bid <= 0:
				quickslots[skey] = {}
			else:
				quickslots[skey] = _enrich_quickslot_binding(kind, bid, payload)
			quickslots_updated.emit()


func _ingest_skills_array(skills_arr: Array) -> void:
	var now_ms := Time.get_ticks_msec()
	learned_skills.clear()
	for entry in skills_arr:
		if not (entry is Dictionary):
			continue
		var sid := int(entry.get("skill_id", 0))
		if sid <= 0:
			continue
		var cd_ms := int(entry.get("cooldown_remaining_ms", 0))
		var rec: Dictionary = entry.duplicate(true)
		rec["skill_id"] = sid
		rec["level"] = int(entry.get("level", 0))
		rec["cooldown_remaining_ms"] = cd_ms
		rec["cooldown_until_msec"] = now_ms + cd_ms if cd_ms > 0 else 0
		learned_skills[sid] = rec


func apply_inventory_update(payload: Dictionary) -> void:
	if not bool(payload.get("ok", true)):
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		inventory_updated.emit()
		return
	if payload.has("zed"):
		self_player["zed"] = int(payload["zed"])
	var eq_var: Variant = payload.get("equipped", null)
	if eq_var is Array:
		equipped_ids = eq_var.duplicate()
		self_player["equipped"] = equipped_ids.duplicate()
	var items_var: Variant = payload.get("items", null)
	if items_var is Array:
		inventory_items = items_var.duplicate(true)
		self_player["items"] = inventory_items.duplicate(true)
	inventory_updated.emit()
	state_updated.emit()


func apply_stats_update(payload: Dictionary) -> void:
	if not bool(payload.get("ok", true)):
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		stats_updated.emit()
		return
	for key in ["level", "job_tier", "job_id", "hp", "max_hp", "mp", "max_mp", "bonus_stats", "skill_points"]:
		if payload.has(key):
			self_player[key] = int(payload[key])
	if payload.has("stats") and payload["stats"] is Dictionary:
		self_player["stats"] = payload["stats"].duplicate(true)
	bonus_stats = int(payload.get("bonus_stats", bonus_stats))
	skill_points = int(payload.get("skill_points", skill_points))
	var prev_rest := is_resting
	is_resting = bool(payload.get("is_resting", is_resting))
	if payload.has("hp"):
		var prev_dead := is_dead
		is_dead = int(payload["hp"]) <= 0
		if is_dead != prev_dead:
			death_state_changed.emit(is_dead)
	if payload.has("derived") and payload["derived"] is Dictionary:
		derived_stats = payload["derived"].duplicate(true)
	if payload.has("skills") and payload["skills"] is Array:
		_ingest_skills_array(payload["skills"])
		self_player["skills"] = payload["skills"].duplicate(true)
		skills_updated.emit()
	if payload.has("buffs") and payload["buffs"] is Array:
		active_buffs = payload["buffs"].duplicate(true)
		self_player["buffs"] = active_buffs.duplicate(true)
		if not payload.has("is_resting"):
			is_resting = _has_rest_buff(active_buffs)
		buffs_updated.emit(get_self_in_game_id(), active_buffs)
	if is_resting != prev_rest:
		rest_state_changed.emit(is_resting)
	stats_updated.emit()
	state_updated.emit()


func apply_player_skill(payload: Dictionary) -> void:
	var err_msg := str(payload.get("error", ""))
	if not err_msg.is_empty():
		append_notice("warn", err_msg)
		return
	var igid := int(payload.get("in_game_id", 0))
	if igid == get_self_in_game_id():
		if payload.has("hp"):
			self_player["hp"] = int(payload["hp"])
		if payload.has("max_hp"):
			self_player["max_hp"] = int(payload["max_hp"])
		if payload.has("mp"):
			self_player["mp"] = int(payload["mp"])
		if payload.has("max_mp"):
			self_player["max_mp"] = int(payload["max_mp"])
		var sid := int(payload.get("skill_id", 0))
		if sid > 0 and learned_skills.has(sid):
			var cd_ms := int(payload.get("cooldown_ms", 0))
			if cd_ms <= 0 and skills_catalog.has(sid):
				cd_ms = int(skills_catalog[sid].get("cooldown_ms", 0))
			if cd_ms > 0:
				var rec: Dictionary = learned_skills[sid]
				rec["cooldown_remaining_ms"] = cd_ms
				rec["cooldown_until_msec"] = Time.get_ticks_msec() + cd_ms
				learned_skills[sid] = rec
				skills_updated.emit()
		state_updated.emit()


func apply_buff_update(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	var buffs_var: Variant = payload.get("buffs", [])
	var buffs_arr: Array = buffs_var.duplicate(true) if buffs_var is Array else []
	if igid == 0 or igid == get_self_in_game_id():
		active_buffs = buffs_arr
		self_player["buffs"] = buffs_arr.duplicate(true)
		var now_resting := _has_rest_buff(active_buffs)
		if now_resting != is_resting:
			is_resting = now_resting
			rest_state_changed.emit(is_resting)
	else:
		remote_buffs[igid] = buffs_arr
		if remote_players.has(igid) and remote_players[igid] is Dictionary:
			remote_players[igid]["buffs"] = buffs_arr.duplicate(true)
	buffs_updated.emit(igid, buffs_arr)


func apply_mob_attack(payload: Dictionary) -> void:
	var target_id := int(payload.get("target_in_game_id", 0))
	if target_id == 0 or target_id != get_self_in_game_id():
		return
	if payload.has("target_hp"):
		self_player["hp"] = maxi(0, int(payload["target_hp"]))
	if payload.has("target_max_hp"):
		self_player["max_hp"] = maxi(1, int(payload["target_max_hp"]))
	if is_resting:
		is_resting = false
		rest_state_changed.emit(false)
	var now_dead := bool(payload.get("dead", false)) or int(self_player.get("hp", 1)) <= 0
	if now_dead and not is_dead:
		is_dead = true
		death_state_changed.emit(true)
	state_updated.emit()


func apply_drop_spawn(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if oid > 0:
		drops_on_map[oid] = payload.duplicate(true)
		drops_updated.emit()


func apply_drop_pickup(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if not bool(payload.get("ok", false)):
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		return
	if oid > 0:
		drops_on_map.erase(oid)
	var picker := int(payload.get("picker_in_game_id", 0))
	if picker == get_self_in_game_id():
		if bool(payload.get("is_zed", false)) and payload.has("zed"):
			self_player["zed"] = int(payload["zed"])
			state_updated.emit()
		elif payload.has("item") and payload["item"] is Dictionary:
			var picked_item: Dictionary = payload["item"]
			var uid := int(picked_item.get("uid", 0))
			var replaced := false
			for i in range(inventory_items.size()):
				if inventory_items[i] is Dictionary and int(inventory_items[i].get("uid", -1)) == uid and uid > 0:
					inventory_items[i] = picked_item.duplicate(true)
					replaced = true
					break
			if not replaced:
				inventory_items.append(picked_item.duplicate(true))
			self_player["items"] = inventory_items.duplicate(true)
			inventory_updated.emit()
	drops_updated.emit()


func apply_drop_disappear(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if oid > 0 and drops_on_map.has(oid):
		drops_on_map.erase(oid)
		drops_updated.emit()


func apply_monsterbook_state(payload: Dictionary, seq: int = 0) -> void:
	if not bool(payload.get("ok", true)):
		monsterbook_state = payload.duplicate(true)
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		monsterbook_updated.emit()
		return
	var igid := int(payload.get("in_game_id", 0))
	var ev := str(payload.get("event", ""))
	if igid > 0 and igid != get_self_in_game_id():
		if remote_players.has(igid) and remote_players[igid] is Dictionary and payload.has("transformed_mob_id"):
			remote_players[igid]["transformed_mob_id"] = int(payload["transformed_mob_id"])
		return
	# Broadcast assíncrono (seq==0, sem in_game_id) de transformação/reversão de OUTRO jogador no mapa:
	# nunca sobrescrever o estado local nem limpar monsterbook_unlocked; a aparência remota vem via player.appear.
	if igid == 0 and seq == 0 and (ev == "transformed" or ev == "reverted"):
		return
	monsterbook_state = payload.duplicate(true)
	if payload.has("unlocked_mobs") and payload["unlocked_mobs"] is Array:
		var unlocked_arr: Array = payload["unlocked_mobs"]
		if not unlocked_arr.is_empty() or ev == "list" or ev == "snapshot":
			monsterbook_unlocked.clear()
			for entry in unlocked_arr:
				if entry is Dictionary and entry.has("mob_id"):
					var copy_entry: Dictionary = entry.duplicate(true)
					if not copy_entry.has("cards_collected") or not (copy_entry["cards_collected"] is Array):
						copy_entry["cards_collected"] = []
					if not copy_entry.has("cards_required") or not (copy_entry["cards_required"] is Array):
						copy_entry["cards_required"] = []
					monsterbook_unlocked[int(copy_entry["mob_id"])] = copy_entry
	if payload.has("registered_cards") and payload["registered_cards"] is Array:
		var reg: Array = []
		for cid_v in payload["registered_cards"]:
			reg.append(int(cid_v))
		monsterbook_registered_cards = reg
	if payload.has("passive_bonus") and payload["passive_bonus"] is Dictionary:
		monsterbook_passive_bonus = payload["passive_bonus"].duplicate(true)
	if payload.has("transformed_mob_id"):
		monsterbook_transformed_mob_id = int(payload["transformed_mob_id"])
		self_player["transformed_mob_id"] = monsterbook_transformed_mob_id
	monsterbook_updated.emit()


func apply_player_death(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if igid == 0 or igid == get_self_in_game_id():
		self_player["hp"] = 0
		is_dead = true
		if is_resting:
			is_resting = false
			rest_state_changed.emit(false)
		death_state_changed.emit(true)
		state_updated.emit()


func apply_player_revived(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		var err_msg := str(payload.get("error", ""))
		if not err_msg.is_empty():
			append_notice("warn", err_msg)
		return
	var igid := int(payload.get("in_game_id", 0))
	if igid == 0 or igid == get_self_in_game_id():
		is_dead = false
		if payload.has("hp"):
			self_player["hp"] = int(payload["hp"])
		if payload.has("max_hp"):
			self_player["max_hp"] = int(payload["max_hp"])
		if payload.has("mp"):
			self_player["mp"] = int(payload["mp"])
		if payload.has("max_mp"):
			self_player["max_mp"] = int(payload["max_mp"])
		if payload.has("x"):
			self_player["x"] = float(payload["x"])
		if payload.has("y"):
			self_player["y"] = float(payload["y"])
		death_state_changed.emit(false)
		state_updated.emit()


# ==============================================================================
# Consultas convenientes para UI (Inventário, Skills, Quickslots, Lojas)
# ==============================================================================

func get_inventory_items_by_container(container: int) -> Array:
	var out: Array = []
	for it in inventory_items:
		if it is Dictionary and int(it.get("container", -1)) == container:
			out.append(it)
	return out


func get_item_count(item_id: int) -> int:
	var total := 0
	for it in inventory_items:
		if it is Dictionary and int(it.get("item_id", 0)) == item_id:
			var cont := int(it.get("container", -1))
			if cont == CONTAINER_EQUIP or cont == CONTAINER_ETC:
				total += int(it.get("count", 1))
	return total


func find_item_in_inventory(item_id: int, container: int = -1) -> Dictionary:
	for it in inventory_items:
		if not (it is Dictionary):
			continue
		if int(it.get("item_id", 0)) != item_id:
			continue
		var cont := int(it.get("container", -1))
		if container >= 0 and cont != container:
			continue
		if container < 0 and cont != CONTAINER_EQUIP and cont != CONTAINER_ETC:
			continue
		return it
	return {}


func get_skill_level(skill_id: int) -> int:
	if learned_skills.has(skill_id):
		return int(learned_skills[skill_id].get("level", 0))
	return 0


func get_skill_cooldown_remaining_ms(skill_id: int) -> int:
	if not learned_skills.has(skill_id):
		return 0
	var until_ms := int(learned_skills[skill_id].get("cooldown_until_msec", 0))
	if until_ms <= 0:
		return 0
	var rem := until_ms - Time.get_ticks_msec()
	return maxi(0, rem)


func set_quickslot(slot_key: String, binding: Dictionary, sync_server: bool = true) -> void:
	var k := slot_key.to_upper()
	if not quickslots.has(k):
		return
	var kind := str(binding.get("kind", "")).strip_edges().to_lower()
	var bid := int(binding.get("id", 0))
	if kind.is_empty() or bid <= 0:
		clear_quickslot(k, sync_server)
		return
	quickslots[k] = _enrich_quickslot_binding(kind, bid, binding)
	quickslots_updated.emit()
	if sync_server and NetworkClient.is_ws_connected():
		var slot_idx := int(QUICKSLOT_INDEX_BY_KEY.get(k, -1))
		if slot_idx >= 0:
			NetworkClient.send_player_set_quickslot(slot_idx, kind, bid)


func clear_quickslot(slot_key: String, sync_server: bool = true) -> void:
	var k := slot_key.to_upper()
	if not quickslots.has(k):
		return
	quickslots[k] = {}
	quickslots_updated.emit()
	if sync_server and NetworkClient.is_ws_connected():
		var slot_idx := int(QUICKSLOT_INDEX_BY_KEY.get(k, -1))
		if slot_idx >= 0:
			NetworkClient.send_player_set_quickslot(slot_idx, "", 0)


func get_quickslot(slot_key: String) -> Dictionary:
	var k := slot_key.to_upper()
	return quickslots.get(k, {})


func get_quickslot_key_for(kind: String, bid: int) -> String:
	var clean_kind := kind.strip_edges().to_lower()
	for k in QUICKSLOT_KEYS:
		var b: Dictionary = quickslots.get(k, {})
		if not b.is_empty() and str(b.get("kind", "")) == clean_kind and int(b.get("id", 0)) == bid:
			return k
	return ""


func get_shop_for_npc(npc_id: int) -> Dictionary:
	return shops_by_npc.get(npc_id, {})


func get_monsterbook_registered_cards() -> Array:
	return monsterbook_registered_cards


func get_monsterbook_passive_bonus() -> Dictionary:
	return monsterbook_passive_bonus


func is_monster_card_registered(card_item_id: int) -> bool:
	return monsterbook_registered_cards.has(card_item_id)


func append_chat(line: String) -> void:
	chat_history.append(line)
	if chat_history.size() > 80:
		chat_history.pop_front()
	chat_appended.emit(line)


func append_notice(level: String, message: String) -> void:
	last_notice = message
	notice_appended.emit(level, message)


func reset_session() -> void:
	account_id = 0
	username = ""
	is_gm = false
	servers.clear()
	characters.clear()
	self_player.clear()
	remote_players.clear()
	npcs_on_map.clear()
	drops_on_map.clear()
	quests_state.clear()
	chat_history.clear()
	inventory_items.clear()
	equipped_ids.clear()
	bonus_stats = 0
	skill_points = 0
	derived_stats.clear()
	is_resting = false
	is_dead = false
	learned_skills.clear()
	active_buffs.clear()
	remote_buffs.clear()
	monsterbook_unlocked.clear()
	monsterbook_registered_cards.clear()
	monsterbook_passive_bonus.clear()
	monsterbook_transformed_mob_id = 0
	monsterbook_state.clear()
	current_map_meta.clear()
	_dynamic_map_meta_cache.clear()
	quickslots = {"A": {}, "S": {}, "D": {}, "F": {}}
	tutorial_step = 1
	tutorial_completed = false
	state_updated.emit()
	inventory_updated.emit()
	stats_updated.emit()
	skills_updated.emit()
	drops_updated.emit()
	monsterbook_updated.emit()
	quickslots_updated.emit()
	rest_state_changed.emit(false)
	death_state_changed.emit(false)


func _load_prefs() -> void:
	var cfg := ConfigFile.new()
	if cfg.load(PREFS_PATH) == OK:
		save_id_enabled = bool(cfg.get_value("login", "save_id", true))
		saved_username = str(cfg.get_value("login", "username", ""))


func save_login_prefs(save_enabled: bool, user_id: String) -> void:
	save_id_enabled = save_enabled
	saved_username = user_id if save_enabled else ""
	var cfg := ConfigFile.new()
	cfg.set_value("login", "save_id", save_id_enabled)
	cfg.set_value("login", "username", saved_username)
	cfg.save(PREFS_PATH)

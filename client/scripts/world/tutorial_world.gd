extends Node2D

## Fase 5 — Mundo jogável do Tutorial em Elgale (constrói dinamicamente Mapa 300 ou Mapa 301
## diretamente de map_300.json / map_301.json com tiles mappic, footholds one-way, portais,
## NPCs Mooke/Eddie, Espantalhos, jogadores remotos e passos 1-7 do tutorial).

const PLAYER_SCENE := preload("res://scenes/entities/Player.tscn")
const REMOTE_PLAYER_SCENE := preload("res://scenes/entities/RemotePlayer.tscn")
const NPC_SCENE := preload("res://scenes/entities/NpcEntity.tscn")
const SCARECROW_SCENE := preload("res://scenes/entities/ScarecrowMob.tscn")
const FIELD_MOB_SCENE := preload("res://scenes/entities/FieldMob.tscn")
const DROP_ITEM_SCENE := preload("res://scenes/entities/DropItem.tscn")

const BG_FOREST_FAR := preload("res://assets/maps/elgaill/bg_elgaill_forest_far.png")
const BG_FOREST_MID := preload("res://assets/maps/elgaill/bg_elgaill_forest_mid.png")
const PROP_PORTAL_RING_CYAN := preload("res://assets/maps/elgaill/prop_portal_ring_cyan.png")
const PROP_PORTAL_RING_PURPLE := preload("res://assets/maps/elgaill/prop_portal_ring_purple.png")
const PORTAL_VORTEX_ANIM := preload("res://assets/maps/elgaill/portal_vortex_anim.tres")
const PORTAL_BEAM_ANIM := preload("res://assets/maps/elgaill/portal_beam_anim.tres")
const PORTAL_CORE_GLOW := preload("res://assets/maps/elgaill/portal_core_glow.png")
const PORTAL_SPARKLE_TEX := preload("res://assets/maps/elgaill/portal_sparkle.png")
const PROP_SIGN_DOWN_ALT := preload("res://assets/maps/elgaill/prop_sign_down_alt.png")
const PROP_TRAINING_TENT := preload("res://assets/maps/elgaill/prop_training_tent.png")
const PROP_TRAINING_BANNER := preload("res://assets/maps/elgaill/prop_training_banner.png")
const FONT_REWARD_EXP: Font = preload("res://assets/fonts/bitmap/font_reward_exp.fnt")
const FONT_DMG_ENEMY: Font = preload("res://assets/fonts/bitmap/font_dmg_enemy.fnt")
const FONT_DMG_NORMAL: Font = preload("res://assets/fonts/bitmap/font_dmg_normal.fnt")
const FONT_DMG_CRIT: Font = preload("res://assets/fonts/bitmap/font_dmg_crit.fnt")
const FONT_UI_DISPLAY: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const TEX_KEYCAP_LEFT: Texture2D = preload("res://assets/ui/tutorial/keycap_left.png")
const TEX_KEYCAP_RIGHT: Texture2D = preload("res://assets/ui/tutorial/keycap_right.png")
const TEX_ARROW_GO: Texture2D = preload("res://assets/ui/tutorial/arrow_go_right.png")
const TEX_SPARKLE_GOLD: Texture2D = preload("res://assets/ui/tutorial/vfx_star_gold.png")
const TEX_SPARKLE_CYAN: Texture2D = preload("res://assets/ui/tutorial/vfx_star_cyan.png")

@onready var parallax_far: ParallaxLayer = %ParallaxFar
@onready var parallax_mid: ParallaxLayer = %ParallaxMid
@onready var map_tiles_root: Node2D = %MapTilesRoot
@onready var map_props_root: Node2D = %MapPropsRoot
@onready var footholds_root: Node2D = %FootholdsRoot
@onready var portals_root: Node2D = %PortalsRoot
@onready var entities_root: Node2D = %EntitiesRoot
@onready var hud: CanvasLayer = %Hud

var _atlas_cache: Dictionary = {} # file_id (int) -> Texture2D
var _add_material: CanvasItemMaterial = null
var _portal_fx_entries: Array[Dictionary] = []
var _fx_elapsed: float = 0.0
var _player: CharacterBody2D = null
var _camera: Camera2D = null
var _remote_nodes: Dictionary = {} # in_game_id -> Node2D
var _npc_nodes: Dictionary = {}    # object_id -> Area2D
var _mob_nodes: Dictionary = {}    # object_id -> Area2D
var _drop_nodes: Dictionary = {}   # object_id -> Area2D (DropItem)
var _active_portal_target: int = 0
var _map_width: float = 2468.0
var _map_height: float = 825.0
var _map_change_pending: bool = false
var _sent_tutorial_steps: Dictionary = {}
var _current_map_data: Dictionary = {}
var _minimap_accum: float = 0.0
var _damage_cascade_by_mob: Dictionary = {} # oid -> {count: int, last_msec: int}
var _tut_key_left: Sprite2D = null
var _tut_key_right: Sprite2D = null
var _tut_go_arrow: Sprite2D = null
var _tut_go_base_pos: Vector2 = Vector2(820.0, 562.0)
var _local_skill_cd_until_msec: Dictionary = {} # skill_id -> msec
var _targeted_mob_oid: int = 0


func _ready() -> void:
	_play_map_bgm(GameState.current_map_id)
	_connect_network_signals()
	if hud != null:
		if hud.has_signal("quickslot_triggered"):
			hud.quickslot_triggered.connect(_on_hud_quickslot_triggered)
		if hud.has_signal("world_vfx_requested"):
			hud.world_vfx_requested.connect(_on_hud_world_vfx_requested)
	build_map(GameState.current_map_id)


func _play_map_bgm(map_id: int, is_mission_map: bool = false) -> void:
	if AudioManager == null:
		return
	if AudioManager.has_method("play_bgm_for_map"):
		AudioManager.play_bgm_for_map(map_id, AudioManager.MAP_BGM_FADE_IN, AudioManager.MAP_BGM_FADE_OUT, is_mission_map)
	else:
		if is_mission_map:
			AudioManager.play_bgm("mission_map")
			return
		match map_id:
			303:
				AudioManager.play_bgm("elgaill_town")
			890:
				AudioManager.play_bgm("mining_site")
			_:
				AudioManager.play_bgm("elgaill")


func _canonical_map_name_ptbr(map_id: int, fallback: String = "") -> String:
	if map_id in [10, 11, 16, 17, 27, 41, 45, 46, 47, 141, 148, 149, 180, 181, 182, 183]:
		return "[Mapa de Missão]"
	match map_id:
		300:
			return "Tutorial"
		301:
			return "Casa de Mooke"
		302:
			return "Campo de Treinamento"
		303:
			return "Vila de Elgale"
		304:
			return "Arredores de Elgale I"
		305:
			return "Arredores de Elgale II"
		306:
			return "Arredores de Elgale III"
		307:
			return "Fazenda I"
		308:
			return "Fazenda II"
		309:
			return "Floresta dos Espíritos"
		310:
			return "Fazenda II"
		311:
			return "Entrada da Floresta dos Espíritos"
		312:
			return "Floresta dos Espíritos I"
		313:
			return "Floresta dos Espíritos II"
		314:
			return "Floresta dos Espíritos III"
		315:
			return "Floresta dos Espíritos IV"
		316:
			return "Ponte Dioraf"
		317:
			return "Colina de Elgale I"
		318:
			return "Colina de Elgale II"
		319:
			return "Colina de Elgale III"
		320:
			return "Colina de Elgale IV"
		321, 322:
			return "Colina de Elgale V"
		323:
			return "Circo Paviola"
		336:
			return "Floresta Contaminada I"
		337:
			return "Floresta Contaminada II"
		338:
			return "Floresta Contaminada III"
		890:
			return "[Mina]"
	var md := GameState.load_map_data(map_id)
	if bool(md.get("is_mission_map", false)):
		return "[Mapa de Missão]"
	var ptbr := str(md.get("name_ptbr", "")).strip_edges()
	if not ptbr.is_empty():
		return ptbr
	if not fallback.strip_edges().is_empty():
		return fallback.strip_edges()
	return "Mapa %d" % map_id


func _set_targeted_mob(oid: int) -> void:
	if _targeted_mob_oid == oid:
		return
	if _targeted_mob_oid > 0 and _mob_nodes.has(_targeted_mob_oid) and is_instance_valid(_mob_nodes[_targeted_mob_oid]):
		var prev_mob: Area2D = _mob_nodes[_targeted_mob_oid]
		if prev_mob.has_method("set_targeted"):
			prev_mob.set_targeted(false)
	_targeted_mob_oid = oid
	if _targeted_mob_oid > 0 and _mob_nodes.has(_targeted_mob_oid) and is_instance_valid(_mob_nodes[_targeted_mob_oid]):
		var next_mob: Area2D = _mob_nodes[_targeted_mob_oid]
		if next_mob.has_method("set_targeted"):
			next_mob.set_targeted(true)


func _exit_tree() -> void:
	_disconnect_network_signals()
	if hud != null:
		if hud.has_signal("quickslot_triggered") and hud.quickslot_triggered.is_connected(_on_hud_quickslot_triggered):
			hud.quickslot_triggered.disconnect(_on_hud_quickslot_triggered)
		if hud.has_signal("world_vfx_requested") and hud.world_vfx_requested.is_connected(_on_hud_world_vfx_requested):
			hud.world_vfx_requested.disconnect(_on_hud_world_vfx_requested)


func _connect_network_signals() -> void:
	NetworkClient.player_appear.connect(_on_player_appear)
	NetworkClient.player_leave.connect(_on_player_leave)
	NetworkClient.player_move.connect(_on_player_move)
	NetworkClient.player_jump.connect(_on_player_jump)
	NetworkClient.player_dash.connect(_on_player_dash)
	NetworkClient.player_attack.connect(_on_player_attack)
	NetworkClient.player_skill.connect(_on_player_skill)
	NetworkClient.player_buff_update.connect(_on_player_buff_update)
	NetworkClient.monsterbook_state.connect(_on_monsterbook_state)
	NetworkClient.map_changed.connect(_on_map_changed)
	NetworkClient.mob_damaged.connect(_on_mob_damaged)
	NetworkClient.mob_die.connect(_on_mob_die)
	NetworkClient.mob_respawn.connect(_on_mob_respawn)
	NetworkClient.mob_move.connect(_on_mob_move)
	NetworkClient.mob_attack.connect(_on_mob_attack)
	NetworkClient.player_death.connect(_on_player_death)
	NetworkClient.player_revived.connect(_on_player_revived)
	NetworkClient.drop_spawn.connect(_on_drop_spawn)
	NetworkClient.drop_pickup.connect(_on_drop_pickup)
	NetworkClient.drop_disappear.connect(_on_drop_disappear)
	NetworkClient.player_exp.connect(_on_player_exp)
	NetworkClient.quest_state.connect(_on_quest_state_vfx)
	NetworkClient.npc_dialog.connect(_on_npc_dialog_received)
	NetworkClient.disconnected.connect(_on_disconnected)


func _disconnect_network_signals() -> void:
	if NetworkClient.player_appear.is_connected(_on_player_appear):
		NetworkClient.player_appear.disconnect(_on_player_appear)
	if NetworkClient.player_leave.is_connected(_on_player_leave):
		NetworkClient.player_leave.disconnect(_on_player_leave)
	if NetworkClient.player_move.is_connected(_on_player_move):
		NetworkClient.player_move.disconnect(_on_player_move)
	if NetworkClient.player_jump.is_connected(_on_player_jump):
		NetworkClient.player_jump.disconnect(_on_player_jump)
	if NetworkClient.player_dash.is_connected(_on_player_dash):
		NetworkClient.player_dash.disconnect(_on_player_dash)
	if NetworkClient.player_attack.is_connected(_on_player_attack):
		NetworkClient.player_attack.disconnect(_on_player_attack)
	if NetworkClient.player_skill.is_connected(_on_player_skill):
		NetworkClient.player_skill.disconnect(_on_player_skill)
	if NetworkClient.player_buff_update.is_connected(_on_player_buff_update):
		NetworkClient.player_buff_update.disconnect(_on_player_buff_update)
	if NetworkClient.monsterbook_state.is_connected(_on_monsterbook_state):
		NetworkClient.monsterbook_state.disconnect(_on_monsterbook_state)
	if NetworkClient.map_changed.is_connected(_on_map_changed):
		NetworkClient.map_changed.disconnect(_on_map_changed)
	if NetworkClient.mob_damaged.is_connected(_on_mob_damaged):
		NetworkClient.mob_damaged.disconnect(_on_mob_damaged)
	if NetworkClient.mob_die.is_connected(_on_mob_die):
		NetworkClient.mob_die.disconnect(_on_mob_die)
	if NetworkClient.mob_respawn.is_connected(_on_mob_respawn):
		NetworkClient.mob_respawn.disconnect(_on_mob_respawn)
	if NetworkClient.mob_move.is_connected(_on_mob_move):
		NetworkClient.mob_move.disconnect(_on_mob_move)
	if NetworkClient.mob_attack.is_connected(_on_mob_attack):
		NetworkClient.mob_attack.disconnect(_on_mob_attack)
	if NetworkClient.player_death.is_connected(_on_player_death):
		NetworkClient.player_death.disconnect(_on_player_death)
	if NetworkClient.player_revived.is_connected(_on_player_revived):
		NetworkClient.player_revived.disconnect(_on_player_revived)
	if NetworkClient.drop_spawn.is_connected(_on_drop_spawn):
		NetworkClient.drop_spawn.disconnect(_on_drop_spawn)
	if NetworkClient.drop_pickup.is_connected(_on_drop_pickup):
		NetworkClient.drop_pickup.disconnect(_on_drop_pickup)
	if NetworkClient.drop_disappear.is_connected(_on_drop_disappear):
		NetworkClient.drop_disappear.disconnect(_on_drop_disappear)
	if NetworkClient.player_exp.is_connected(_on_player_exp):
		NetworkClient.player_exp.disconnect(_on_player_exp)
	if NetworkClient.quest_state.is_connected(_on_quest_state_vfx):
		NetworkClient.quest_state.disconnect(_on_quest_state_vfx)
	if NetworkClient.npc_dialog.is_connected(_on_npc_dialog_received):
		NetworkClient.npc_dialog.disconnect(_on_npc_dialog_received)
	if NetworkClient.disconnected.is_connected(_on_disconnected):
		NetworkClient.disconnected.disconnect(_on_disconnected)


func _clear_children(node: Node) -> void:
	for c in node.get_children():
		node.remove_child(c)
		c.queue_free()


func _get_atlas(file_id: int, map_data: Dictionary) -> Texture2D:
	if _atlas_cache.has(file_id):
		return _atlas_cache[file_id]
	var path := GameState.get_mappic_atlas_path(file_id, map_data)
	if path.is_empty() or not ResourceLoader.exists(path):
		return null
	var tex: Texture2D = load(path)
	_atlas_cache[file_id] = tex
	return tex


func _get_add_material() -> CanvasItemMaterial:
	if _add_material == null:
		_add_material = CanvasItemMaterial.new()
		_add_material.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	return _add_material


func build_map(map_id: int) -> void:
	_clear_children(parallax_far)
	_clear_children(parallax_mid)
	_clear_children(map_tiles_root)
	_clear_children(map_props_root)
	_clear_children(footholds_root)
	_clear_children(portals_root)
	_clear_children(entities_root)
	_remote_nodes.clear()
	_npc_nodes.clear()
	_mob_nodes.clear()
	_drop_nodes.clear()
	_portal_fx_entries.clear()
	_active_portal_target = 0
	_map_change_pending = false
	_damage_cascade_by_mob.clear()
	_minimap_accum = 0.0
	_tut_key_left = null
	_tut_key_right = null
	_tut_go_arrow = null
	_targeted_mob_oid = 0

	var map_data := GameState.load_map_data(map_id)
	if map_data.is_empty():
		push_error("TutorialWorld: falha ao carregar dados do mapa %d" % map_id)
		return
	_current_map_data = map_data
	_play_map_bgm(map_id, bool(map_data.get("is_mission_map", false)))

	_map_width = float(map_data.get("width", 2468))
	_map_height = float(map_data.get("height", 825))

	_build_parallax(map_data)
	_build_tiles(map_data)
	if bool(map_data.get("is_dynamic_meta", false)):
		_build_dynamic_map_visuals(map_data)
	_build_map_animations(map_data)
	_build_landmark_props(map_id)
	_build_footholds(map_data)
	_build_portals(map_data)
	_spawn_local_player(map_data)
	_spawn_remote_players()
	_spawn_npcs_and_mobs(map_data)
	_spawn_existing_drops()
	if hud != null:
		if hud.has_method("clear_target_mob"):
			hud.clear_target_mob()
		var canonical_title := _canonical_map_name_ptbr(map_id, GameState.current_map_name)
		if hud.has_method("setup_minimap"):
			hud.setup_minimap(map_id, canonical_title, GameState.selected_channel_label, map_data)
		if hud.has_method("show_map_entry_title"):
			hud.show_map_entry_title(canonical_title)
		_push_minimap_markers()


func _build_parallax(map_data: Dictionary = {}) -> void:
	# Camada distante da floresta de Elgale (alinhada ao topo da copa em y = -80)
	var far_y := -80.0
	var mid_y := -70.0
	if _map_height > 1100.0:
		# Mapas altos (ex.: Vila de Elgale 303, 5120x1758): posiciona o céu/floresta ao longo da câmera
		far_y = 0.0
		mid_y = 120.0
	parallax_far.motion_scale = Vector2(0.25, 0.1)
	parallax_far.motion_mirroring = Vector2(1024, 0)
	for i in range(4):
		var far_sp := Sprite2D.new()
		far_sp.texture = BG_FOREST_FAR
		far_sp.centered = false
		far_sp.position = Vector2(i * 1024.0, far_y)
		if _map_height > 1100.0:
			far_sp.scale = Vector2(1.0, 1.45)
		parallax_far.add_child(far_sp)

	# Camada intermediária da floresta (alinhada em y = -70 para emoldurar a copa superior)
	parallax_mid.motion_scale = Vector2(0.5, 0.2)
	parallax_mid.motion_mirroring = Vector2(928, 0)
	for i in range(5):
		var mid_sp := Sprite2D.new()
		mid_sp.texture = BG_FOREST_MID
		mid_sp.centered = false
		mid_sp.position = Vector2(i * 464.0, mid_y)
		mid_sp.modulate = Color(1, 1, 1, 0.85)
		if _map_height > 1100.0:
			mid_sp.scale = Vector2(1.0, 1.35)
		parallax_mid.add_child(mid_sp)

	# Suporte a bg_tiles do mapa (ex.: Vila de Elgale 303)
	for bt in map_data.get("bg_tiles", []):
		if not (bt is Dictionary):
			continue
		var fid := int(bt.get("file_id", 0))
		var atlas_tex := _get_atlas(fid, map_data)
		if atlas_tex == null:
			continue
		var w := float(bt.get("width", 0))
		var h := float(bt.get("height", 0))
		if w <= 0.0 or h <= 0.0:
			continue
		var region_tex := AtlasTexture.new()
		region_tex.atlas = atlas_tex
		region_tex.region = Rect2(float(bt.get("tileset_x", 0)), float(bt.get("tileset_y", 0)), w, h)
		var bg_sp := Sprite2D.new()
		bg_sp.texture = region_tex
		bg_sp.centered = false
		bg_sp.position = Vector2(float(bt.get("origin_x", 0)), float(bt.get("origin_y", 0)))
		bg_sp.z_index = -5
		map_tiles_root.add_child(bg_sp)


func _build_tiles(map_data: Dictionary) -> void:
	var all_tiles: Array = []
	for t in map_data.get("tiles", []):
		if t is Dictionary:
			all_tiles.append(t)
	for t2 in map_data.get("tiles2", []):
		if t2 is Dictionary:
			all_tiles.append(t2)

	for t in all_tiles:
		var fid := int(t.get("file_id", 0))
		var atlas_tex := _get_atlas(fid, map_data)
		if atlas_tex == null:
			continue
		var w := float(t.get("width", 0))
		var h := float(t.get("height", 0))
		if w <= 0.0 or h <= 0.0:
			continue
		var tx := float(t.get("tileset_x", 0))
		var ty := float(t.get("tileset_y", 0))

		var region_tex := AtlasTexture.new()
		region_tex.atlas = atlas_tex
		region_tex.region = Rect2(tx, ty, w, h)

		var sp := Sprite2D.new()
		sp.texture = region_tex
		sp.centered = false
		sp.position = Vector2(float(t.get("origin_x", 0)), float(t.get("origin_y", 0)))
		map_tiles_root.add_child(sp)


func _build_dynamic_map_visuals(map_data: Dictionary) -> void:
	# Renderiza plataformas e chão estilizados (sem caixas pretas) para mapas 304+ vindos via MapMeta.
	var is_mission := bool(map_data.get("is_mission_map", false))
	var top_color := Color(0.58, 0.44, 0.78, 0.96) if is_mission else Color(0.36, 0.68, 0.30, 0.96)
	var body_color := Color(0.22, 0.18, 0.30, 0.88) if is_mission else Color(0.30, 0.22, 0.14, 0.88)
	var rim_color := Color(0.84, 0.76, 1.0, 0.90) if is_mission else Color(0.68, 0.88, 0.46, 0.90)

	for fh in map_data.get("footholds", []):
		if not (fh is Dictionary):
			continue
		if str(fh.get("kind", "floor")).to_lower() == "wall":
			continue
		var p1 := Vector2(float(fh.get("x1", 0.0)), float(fh.get("y1", 600.0)))
		var p2 := Vector2(float(fh.get("x2", 400.0)), float(fh.get("y2", 600.0)))
		if p1.distance_to(p2) < 4.0:
			continue
		var is_one_way := bool(fh.get("is_one_way", false))
		var thickness := 16.0 if is_one_way else 44.0

		var deck := Polygon2D.new()
		deck.polygon = PackedVector2Array([
			p1,
			p2,
			p2 + Vector2(0.0, thickness),
			p1 + Vector2(0.0, thickness),
		])
		deck.color = body_color
		map_tiles_root.add_child(deck)

		var turf := Line2D.new()
		turf.points = PackedVector2Array([p1, p2])
		turf.width = 6.0 if is_one_way else 8.0
		turf.default_color = top_color
		turf.begin_cap_mode = Line2D.LINE_CAP_ROUND
		turf.end_cap_mode = Line2D.LINE_CAP_ROUND
		map_tiles_root.add_child(turf)

		var rim := Line2D.new()
		rim.points = PackedVector2Array([p1 + Vector2(0.0, -2.0), p2 + Vector2(0.0, -2.0)])
		rim.width = 2.0
		rim.default_color = rim_color
		map_tiles_root.add_child(rim)


func _should_use_additive_for_map_anim(fid: int, an_x: int, an_y: int) -> bool:
	if fid == 49 or fid == 50:
		return true
	if fid == 200 or fid == 8:
		return true
	if fid == 234:
		# A cachoeira em (276, 0) possui fundo transparente limpo (alpha normal);
		# orbes luminosos (0, 0), brilhos das lanternas (0, 816) e vaga-lumes são aditivos.
		return not (an_x == 276 and an_y == 0)
	return false


func _build_map_animations(map_data: Dictionary) -> void:
	var add_mat := _get_add_material()
	var anim_idx := 0
	var all_anims: Array = []
	for a1 in map_data.get("animations", []):
		all_anims.append(a1)
	for a2 in map_data.get("animations2", []):
		all_anims.append(a2)
	for a in all_anims:
		if not (a is Dictionary):
			continue
		var frames: Array = a.get("frames", [])
		if frames.is_empty() or not (frames[0] is Dictionary):
			continue

		var f0: Dictionary = frames[0]
		var fid0 := int(f0.get("file_id", 0))
		var an_x0 := int(f0.get("an_x", 0))
		var an_y0 := int(f0.get("an_y", 0))
		var w := float(a.get("width", 0))
		var h := float(a.get("height", 0))
		if w <= 0.0 or h <= 0.0:
			continue

		var origin := Vector2(float(a.get("origin_x", 0)), float(a.get("origin_y", 0)))
		var use_additive := _should_use_additive_for_map_anim(fid0, an_x0, an_y0)

		# Raios de sol (fid 49/50): brilho suave aditivo com alternância lenta
		if fid0 == 49 or fid0 == 50:
			var sun_sf := SpriteFrames.new()
			var added_sun := 0
			for fr in frames:
				if not (fr is Dictionary):
					continue
				var fr_fid := int(fr.get("file_id", fid0))
				var fr_tex := _get_atlas(fr_fid, map_data)
				if fr_tex == null:
					continue
				var delay_val := int(fr.get("delay", 100))
				if delay_val <= 0:
					continue
				var duration := clampf(float(delay_val) / 60.0, 0.5, 6.0)
				sun_sf.add_frame("default", fr_tex, duration)
				added_sun += 1
			if added_sun == 0:
				var fallback_tex := _get_atlas(fid0, map_data)
				if fallback_tex == null:
					continue
				sun_sf.add_frame("default", fallback_tex, 1.0)
			sun_sf.set_animation_speed("default", 1.0)
			sun_sf.set_animation_loop("default", true)

			var sun_sp := AnimatedSprite2D.new()
			sun_sp.sprite_frames = sun_sf
			sun_sp.centered = false
			sun_sp.position = origin
			sun_sp.material = add_mat
			sun_sp.modulate = Color(1.0, 0.98, 0.88, 0.14)
			sun_sp.z_index = 2
			sun_sp.play("default")
			map_props_root.add_child(sun_sp)
			anim_idx += 1
			continue

		var sf := SpriteFrames.new()
		var base_delay := maxi(1, int(f0.get("delay", 10)))
		var base_fps := clampf(60.0 / float(base_delay), 3.0, 12.0)
		var added_frames := 0

		for fr in frames:
			if not (fr is Dictionary):
				continue
			var fr_fid := int(fr.get("file_id", fid0))
			var atlas_tex := _get_atlas(fr_fid, map_data)
			if atlas_tex == null:
				continue
			var fx := float(fr.get("an_x", 0))
			var fy := float(fr.get("an_y", 0))
			var atlas_size := atlas_tex.get_size()
			if fx < 0.0 or fy < 0.0 or fx + w > atlas_size.x + 1.0 or fy + h > atlas_size.y + 1.0:
				continue
			var clamped_w := minf(w, atlas_size.x - fx)
			var clamped_h := minf(h, atlas_size.y - fy)
			if clamped_w <= 0.0 or clamped_h <= 0.0:
				continue

			var region_tex := AtlasTexture.new()
			region_tex.atlas = atlas_tex
			region_tex.region = Rect2(fx, fy, clamped_w, clamped_h)

			var fr_delay := maxi(1, int(fr.get("delay", base_delay)))
			var frame_duration := clampf(float(fr_delay) / float(base_delay), 0.5, 6.0)
			sf.add_frame("default", region_tex, frame_duration)
			added_frames += 1

		if added_frames == 0:
			continue

		sf.set_animation_speed("default", base_fps)
		sf.set_animation_loop("default", true)

		var anim_sp := AnimatedSprite2D.new()
		anim_sp.sprite_frames = sf
		anim_sp.centered = false
		anim_sp.position = origin
		if use_additive:
			anim_sp.material = add_mat
		if fid0 == 234 and an_x0 == 0 and an_y0 == 0:
			# Orbes luminosos da fonte sobre a cachoeira
			anim_sp.z_index = 1
			anim_sp.modulate = Color(0.95, 0.98, 1.0, 0.92)
		elif fid0 == 200:
			# Brilhos coloridos da fonte
			anim_sp.z_index = 2
			anim_sp.modulate = Color(1.0, 1.0, 1.0, 0.9)
		elif fid0 == 234 and an_x0 == 0 and an_y0 == 816:
			# Brilhos mágicos sob as lanternas roxas flutuantes
			anim_sp.z_index = 2
			anim_sp.modulate = Color(1.0, 0.98, 1.0, 0.95)
		elif fid0 == 234 and an_y0 >= 750:
			# Vaga-lumes da floresta (dourado-esverdeado)
			anim_sp.z_index = 2
			anim_sp.modulate = Color(1.0, 1.0, 0.85, 0.9)
		elif fid0 == 8:
			# Fagulhas/wisps verdes animados
			anim_sp.z_index = 1
			anim_sp.modulate = Color(0.9, 1.0, 0.92, 0.9)

		anim_sp.play("default")
		if added_frames > 1:
			# Defasa levemente instâncias repetidas (vaga-lumes, lanternas, wisps) para movimento orgânico
			anim_sp.frame = anim_idx % added_frames
		map_props_root.add_child(anim_sp)
		anim_idx += 1


func _build_landmark_props(map_id: int) -> void:
	if map_id == 300:
		# Placa de descida na plataforma one-way do tutorial
		var sign_sp := Sprite2D.new()
		sign_sp.texture = PROP_SIGN_DOWN_ALT
		sign_sp.position = Vector2(2140.0, 388.0)
		map_props_root.add_child(sign_sp)

		# Seta pulsante "Ir ->" na subida direita do Mapa 300 (paridade frame_216791)
		_tut_go_arrow = Sprite2D.new()
		_tut_go_arrow.name = "TutorialGoArrow"
		_tut_go_arrow.texture = TEX_ARROW_GO
		_tut_go_arrow.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		_tut_go_base_pos = Vector2(818.0, 562.0)
		_tut_go_arrow.position = _tut_go_base_pos
		_tut_go_arrow.scale = Vector2(0.62, 0.62)
		_tut_go_arrow.z_index = 14
		map_props_root.add_child(_tut_go_arrow)

		# Teclas 3D [<-] e [->] flanqueando o jogador no spawn do Mapa 300 (frame_216791)
		_tut_key_left = Sprite2D.new()
		_tut_key_left.name = "TutorialKeyLeft"
		_tut_key_left.texture = TEX_KEYCAP_LEFT
		_tut_key_left.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		_tut_key_left.scale = Vector2(0.46, 0.46)
		_tut_key_left.z_index = 16
		map_props_root.add_child(_tut_key_left)

		_tut_key_right = Sprite2D.new()
		_tut_key_right.name = "TutorialKeyRight"
		_tut_key_right.texture = TEX_KEYCAP_RIGHT
		_tut_key_right.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		_tut_key_right.scale = Vector2(0.46, 0.46)
		_tut_key_right.z_index = 16
		map_props_root.add_child(_tut_key_right)
	elif map_id == 301:
		# Bandeira do campo de treinamento próxima ao Mooke
		var banner := Sprite2D.new()
		banner.texture = PROP_TRAINING_BANNER
		banner.position = Vector2(930.0, 386.0)
		map_props_root.add_child(banner)

		# Tenda de treinamento próxima ao Eddie
		var tent := Sprite2D.new()
		tent.texture = PROP_TRAINING_TENT
		tent.position = Vector2(1690.0, 480.0)
		map_props_root.add_child(tent)


func _build_footholds(map_data: Dictionary) -> void:
	var solid_body := StaticBody2D.new()
	solid_body.name = "SolidFootholds"
	solid_body.collision_layer = 1
	solid_body.collision_mask = 0
	footholds_root.add_child(solid_body)

	var oneway_body := StaticBody2D.new()
	oneway_body.name = "OneWayFootholds"
	oneway_body.collision_layer = 4
	oneway_body.collision_mask = 0
	footholds_root.add_child(oneway_body)

	for fh in map_data.get("footholds", []):
		if not (fh is Dictionary):
			continue
		var x1 := float(fh.get("x1", 0))
		var y1 := float(fh.get("y1", 0))
		var x2 := float(fh.get("x2", 0))
		var y2 := float(fh.get("y2", 0))
		var is_one_way := bool(fh.get("is_one_way", false))

		var seg := SegmentShape2D.new()
		seg.a = Vector2(x1, y1)
		seg.b = Vector2(x2, y2)

		var cs := CollisionShape2D.new()
		cs.shape = seg
		cs.one_way_collision = is_one_way
		cs.one_way_collision_margin = 10.0

		if is_one_way:
			oneway_body.add_child(cs)
		else:
			solid_body.add_child(cs)

	# Paredes laterais nos limites do mapa
	for wall_x in [4.0, _map_width - 4.0]:
		var wall_seg := SegmentShape2D.new()
		wall_seg.a = Vector2(wall_x, 0.0)
		wall_seg.b = Vector2(wall_x, _map_height)
		var wcs := CollisionShape2D.new()
		wcs.shape = wall_seg
		solid_body.add_child(wcs)


func _build_portals(map_data: Dictionary) -> void:
	var add_mat := _get_add_material()
	for p in map_data.get("portals", []):
		if not (p is Dictionary):
			continue
		var px := float(p.get("x", 0))
		var py := float(p.get("y", 0))
		var pw := maxf(64.0, float(p.get("w", 100)))
		var ph := maxf(80.0, float(p.get("h", 120)))
		var end_id := int(p.get("end_id", 0))
		var raw_target := str(p.get("target_name", "Mapa %d" % end_id))
		var short_target := raw_target.split(" (")[0].strip_edges()
		if short_target.is_empty():
			short_target = raw_target
		short_target = _canonical_map_name_ptbr(end_id, short_target)

		var area := Area2D.new()
		area.position = Vector2(px + pw * 0.5, py + ph * 0.5)
		area.collision_layer = 32
		area.collision_mask = 2
		area.input_pickable = true

		# 1. Feixe vertical de energia azul-ciano (estilo clássico WK InsertGate)
		var beam := AnimatedSprite2D.new()
		beam.sprite_frames = PORTAL_BEAM_ANIM
		beam.material = add_mat
		beam.position = Vector2(0.0, ph * 0.5 - 64.0)
		beam.scale = Vector2(1.02, 1.15)
		beam.modulate = Color(0.55, 0.88, 1.0, 0.80)
		beam.play("default")
		area.add_child(beam)

		# 2. Brilho radiante central ciano
		var core_glow := Sprite2D.new()
		core_glow.texture = PORTAL_CORE_GLOW
		core_glow.material = add_mat
		core_glow.position = Vector2(0.0, 4.0)
		core_glow.scale = Vector2(0.84, 0.98)
		core_glow.modulate = Color(0.32, 0.84, 1.0, 0.40)
		area.add_child(core_glow)

		# 3. Anel mágico no chão em perspectiva
		var ground_ring := Sprite2D.new()
		ground_ring.texture = PROP_PORTAL_RING_CYAN
		ground_ring.material = add_mat
		ground_ring.position = Vector2(0.0, ph * 0.5 - 6.0)
		ground_ring.scale = Vector2(0.85, 0.28)
		ground_ring.modulate = Color(0.72, 0.98, 1.0, 0.92)
		area.add_child(ground_ring)

		# 4. Círculo arcano giratório central (roxo-ciano aditivo)
		var arcane_ring := Sprite2D.new()
		arcane_ring.texture = PROP_PORTAL_RING_PURPLE
		arcane_ring.material = add_mat
		arcane_ring.position = Vector2(0.0, 4.0)
		arcane_ring.scale = Vector2(0.45, 0.45)
		arcane_ring.modulate = Color(0.78, 0.68, 1.0, 0.84)
		area.add_child(arcane_ring)

		# 5. Núcleo de vórtice ciano giratório animado (effectpic_32)
		var vortex := AnimatedSprite2D.new()
		vortex.sprite_frames = PORTAL_VORTEX_ANIM
		vortex.material = add_mat
		vortex.position = Vector2(0.0, 4.0)
		vortex.scale = Vector2(1.16, 1.24)
		vortex.modulate = Color(0.58, 0.92, 1.0, 0.86)
		vortex.play("default")
		area.add_child(vortex)

		# 6. Partículas ascendentes de luz mágica
		var sparkles := CPUParticles2D.new()
		sparkles.material = add_mat
		sparkles.texture = PORTAL_SPARKLE_TEX
		sparkles.position = Vector2(0.0, ph * 0.5 - 10.0)
		sparkles.amount = 24
		sparkles.lifetime = 1.75
		sparkles.preprocess = 1.75
		sparkles.emission_shape = CPUParticles2D.EMISSION_SHAPE_RECTANGLE
		sparkles.emission_rect_extents = Vector2(pw * 0.34, 8.0)
		sparkles.direction = Vector2(0.0, -1.0)
		sparkles.spread = 18.0
		sparkles.gravity = Vector2(0.0, -16.0)
		sparkles.initial_velocity_min = 42.0
		sparkles.initial_velocity_max = 78.0
		sparkles.scale_amount_min = 0.35
		sparkles.scale_amount_max = 0.68
		var grad := Gradient.new()
		grad.offsets = PackedFloat32Array([0.0, 0.20, 0.78, 1.0])
		grad.colors = PackedColorArray([
			Color(0.55, 0.95, 1.0, 0.0),
			Color(0.90, 0.98, 1.0, 1.0),
			Color(0.62, 0.92, 1.0, 0.82),
			Color(0.45, 0.85, 1.0, 0.0),
		])
		sparkles.color_ramp = grad
		area.add_child(sparkles)

		# 7. Placa clássica de destino dentro do arco do portal (paridade 2010: frame_1231995 / frame_1984131)
		var plaque_base_y := -26.0
		var plaque := PanelContainer.new()
		plaque.name = "PortalDestinationPlaque"
		plaque.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var psb := StyleBoxFlat.new()
		psb.bg_color = Color(0.10, 0.13, 0.34, 0.90)
		psb.border_color = Color(0.95, 0.96, 1.0, 0.96)
		psb.set_border_width_all(2)
		psb.set_corner_radius_all(8)
		psb.content_margin_left = 10.0
		psb.content_margin_right = 10.0
		psb.content_margin_top = 3.0
		psb.content_margin_bottom = 3.0
		psb.shadow_color = Color(0.0, 0.0, 0.0, 0.55)
		psb.shadow_size = 3
		plaque.add_theme_stylebox_override("panel", psb)
		var est_w := clampf(float(short_target.length()) * 7.2 + 24.0, 74.0, 196.0)
		plaque.position = Vector2(-est_w * 0.5, plaque_base_y)
		plaque.custom_minimum_size = Vector2(est_w, 24.0)
		plaque.z_index = 14

		var prompt := Label.new()
		prompt.text = short_target
		prompt.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		prompt.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		prompt.add_theme_font_override("font", FONT_UI_DISPLAY)
		prompt.add_theme_font_size_override("font_size", 11)
		prompt.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		prompt.add_theme_color_override("font_outline_color", Color(0.04, 0.06, 0.18, 0.95))
		prompt.add_theme_constant_override("outline_size", 2)
		prompt.mouse_filter = Control.MOUSE_FILTER_IGNORE
		plaque.add_child(prompt)
		area.add_child(plaque)

		_portal_fx_entries.append({
			"end_id": end_id,
			"area": area,
			"half_size": Vector2(pw * 0.5, ph * 0.5),
			"ground_ring": ground_ring,
			"arcane_ring": arcane_ring,
			"vortex": vortex,
			"core_glow": core_glow,
			"plaque": plaque,
			"plaque_style": psb,
			"prompt": prompt,
			"prompt_base_y": plaque_base_y,
		})

		var rect_shape := RectangleShape2D.new()
		rect_shape.size = Vector2(pw, ph)
		var cs := CollisionShape2D.new()
		cs.shape = rect_shape
		area.add_child(cs)

		var captured_end_id := end_id
		var captured_area := area
		area.body_entered.connect(func(body: Node) -> void:
			if body == _player:
				_active_portal_target = captured_end_id
				_player.set_portal_available(true)
		)
		area.body_exited.connect(func(body: Node) -> void:
			if body == _player and _active_portal_target == captured_end_id:
				_active_portal_target = 0
				_player.set_portal_available(false)
		)
		area.mouse_entered.connect(func() -> void:
			if CursorManager != null:
				CursorManager.set_world_hover_cursor(CursorManager.CursorType.HAND_HOVER, captured_area)
		)
		area.mouse_exited.connect(func() -> void:
			if CursorManager != null:
				CursorManager.clear_world_hover_cursor(captured_area)
		)
		area.input_event.connect(func(_vp: Viewport, ev: InputEvent, _si: int) -> void:
			if ev is InputEventMouseButton and ev.pressed and ev.button_index == MOUSE_BUTTON_LEFT:
				get_viewport().set_input_as_handled()
				_on_portal_clicked(captured_end_id, captured_area.global_position)
		)

		portals_root.add_child(area)


func _spawn_local_player(map_data: Dictionary) -> void:
	var def_spawn: Dictionary = map_data.get("default_spawn", {"x": 151, "y": 606})
	var safe_pos := Vector2(float(def_spawn.get("x", 151)), float(def_spawn.get("y", 606)))
	var px := float(GameState.self_player.get("x", safe_pos.x))
	var py := float(GameState.self_player.get("y", safe_pos.y))
	if px <= 0.0 or py <= 0.0 or px > _map_width or py > _map_height:
		px = safe_pos.x
		py = safe_pos.y

	_player = PLAYER_SCENE.instantiate()
	_player.global_position = Vector2(px, py)
	entities_root.add_child(_player)
	_player.configure_from_state(Vector2(_map_width, _map_height), safe_pos, hud)
	_player.reset_physics_interpolation()

	_player.jumped.connect(_on_player_jumped)
	_player.dropped_down.connect(_on_player_dropped_down)
	_player.portal_requested.connect(_on_portal_requested)
	_player.interact_requested.connect(_on_interact_requested)
	_player.pickup_requested.connect(_on_pickup_requested)
	_player.action_triggered.connect(_on_player_action_triggered)

	_camera = Camera2D.new()
	_camera.process_callback = Camera2D.CAMERA2D_PROCESS_PHYSICS
	_camera.position_smoothing_enabled = false
	_camera.limit_left = 0
	_camera.limit_top = -70
	_camera.limit_right = int(_map_width)
	_camera.limit_bottom = int(_map_height)
	_player.add_child(_camera)
	_camera.make_current()
	_camera.reset_physics_interpolation()


func _spawn_remote_players() -> void:
	for igid in GameState.remote_players:
		_add_remote_player(GameState.remote_players[igid])


func _add_remote_player(data: Dictionary) -> void:
	var igid := int(data.get("in_game_id", 0))
	if igid == 0 or igid == GameState.get_self_in_game_id():
		return
	if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		var existing: Node = _remote_nodes[igid]
		if existing.has_method("apply_appearance_update") and data.has("equipped") and data["equipped"] is Array:
			existing.apply_appearance_update(data["equipped"])
		if existing.has_method("apply_transformation") and data.has("transformed_mob_id"):
			existing.apply_transformation(int(data["transformed_mob_id"]))
		return
	var rp := REMOTE_PLAYER_SCENE.instantiate()
	entities_root.add_child(rp)
	rp.setup(data)
	_remote_nodes[igid] = rp


func _spawn_npcs_and_mobs(map_data: Dictionary) -> void:
	var source_list: Array = []
	if not GameState.npcs_on_map.is_empty():
		for oid in GameState.npcs_on_map:
			source_list.append(GameState.npcs_on_map[oid])
	else:
		# Fallback visual para inspeção offline sem servidor ativo
		var idx := 1
		for sp in map_data.get("spawns", []):
			if sp is Dictionary:
				var copy: Dictionary = sp.duplicate()
				copy["object_id"] = idx
				copy["npc_id"] = int(sp.get("id", 0))
				copy["mob_id"] = int(sp.get("id", 0))
				copy["role"] = "mob" if bool(sp.get("is_hostile", false)) else "npc"
				copy["y"] = float(sp.get("foothold_y", sp.get("y", 491)))
				source_list.append(copy)
				idx += 1

	for entry in source_list:
		if not (entry is Dictionary):
			continue
		var oid := int(entry.get("object_id", 0))
		var role := str(entry.get("role", ""))
		var eid := int(entry.get("npc_id", entry.get("mob_id", entry.get("id", 0))))
		if role == "mob" or eid == 20:
			var mob: Area2D = FIELD_MOB_SCENE.instantiate()
			entities_root.add_child(mob)
			mob.setup(entry)
			mob.clicked.connect(_on_mob_clicked)
			_mob_nodes[oid] = mob
		else:
			var npc := NPC_SCENE.instantiate()
			entities_root.add_child(npc)
			npc.setup(entry)
			npc.talked_to.connect(_on_npc_talked)
			_npc_nodes[oid] = npc


func _spawn_existing_drops() -> void:
	for oid in GameState.drops_on_map:
		var d: Variant = GameState.drops_on_map[oid]
		if d is Dictionary:
			_add_drop_node(d, false)


func _add_drop_node(drop_data: Dictionary, animate_spawn: bool) -> void:
	var oid := int(drop_data.get("object_id", drop_data.get("drop_id", 0)))
	if oid <= 0:
		return
	if _drop_nodes.has(oid) and is_instance_valid(_drop_nodes[oid]):
		return
	var drop_node: Area2D = DROP_ITEM_SCENE.instantiate()
	entities_root.add_child(drop_node)
	drop_node.setup(drop_data, animate_spawn)
	if drop_node.has_signal("pickup_requested"):
		drop_node.pickup_requested.connect(_on_drop_pickup_requested)
	_drop_nodes[oid] = drop_node


func _unhandled_input(event: InputEvent) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	if not (event is InputEventMouseButton):
		return
	var mb := event as InputEventMouseButton
	if not mb.pressed:
		return
	if hud != null and hud.has_method("is_modal_open") and hud.is_modal_open():
		return
	var hovered := get_viewport().gui_get_hovered_control()
	if hovered != null and is_instance_valid(hovered) and hovered.mouse_filter != Control.MOUSE_FILTER_IGNORE:
		return
	if hud != null and hud.has_method("is_chat_focused") and hud.is_chat_focused():
		hud.unfocus_chat()
		get_viewport().set_input_as_handled()
		return

	var mouse_world := get_global_mouse_position()
	if mb.button_index == MOUSE_BUTTON_LEFT:
		# Prioridade 1: NPC (conversa por duplo clique ou clique próximo; nunca ataca o NPC)
		for oid in _npc_nodes:
			var npc: Area2D = _npc_nodes[oid]
			if not is_instance_valid(npc):
				continue
			var rel := mouse_world - npc.global_position
			if absf(rel.x) <= 42.0 and rel.y >= -138.0 and rel.y <= 10.0:
				get_viewport().set_input_as_handled()
				if mb.double_click or (npc.has_method("is_player_near") and npc.is_player_near()):
					npc.trigger_talk()
				elif AudioManager != null:
					AudioManager.play_sfx("ui_click")
				return

		# Prioridade 2: Portal
		for pentry in _portal_fx_entries:
			var parea: Area2D = pentry.get("area")
			if not is_instance_valid(parea):
				continue
			var hs: Vector2 = pentry.get("half_size", Vector2(56.0, 66.0))
			var prel := mouse_world - parea.global_position
			if absf(prel.x) <= hs.x + 10.0 and absf(prel.y) <= hs.y + 12.0:
				get_viewport().set_input_as_handled()
				_on_portal_clicked(int(pentry.get("end_id", 0)), parea.global_position)
				return

		# Prioridade 2.5: Drop no chão (coleta direta sem atacar)
		for doid in _drop_nodes:
			var drop_node: Area2D = _drop_nodes[doid]
			if not is_instance_valid(drop_node):
				continue
			var drel := mouse_world - drop_node.global_position
			if absf(drel.x) <= 28.0 and absf(drel.y + 12.0) <= 32.0:
				get_viewport().set_input_as_handled()
				_on_drop_pickup_requested(int(doid))
				return

		# Prioridade 3: Monstro vivo (Espantalho / FieldMob)
		for moid in _mob_nodes:
			var mob: Area2D = _mob_nodes[moid]
			if not is_instance_valid(mob) or not (mob.has_method("is_alive") and mob.is_alive()):
				continue
			var hit_mob := false
			if mob.has_method("get_hitbox_rect_world"):
				hit_mob = (mob.get_hitbox_rect_world() as Rect2).has_point(mouse_world)
			else:
				var mrel := mouse_world - mob.global_position
				hit_mob = absf(mrel.x) <= 40.0 and mrel.y >= -112.0 and mrel.y <= 10.0
			if hit_mob:
				get_viewport().set_input_as_handled()
				_on_mob_clicked(int(moid), mob.global_position)
				return

		# Prioridade 4: Mundo aberto -> vira para o cursor e executa ataque básico
		if _player.trigger_attack(mouse_world.x):
			get_viewport().set_input_as_handled()
	elif mb.button_index == MOUSE_BUTTON_RIGHT:
		if _player.trigger_dash(mouse_world.x):
			get_viewport().set_input_as_handled()


func _on_mob_clicked(oid: int, mob_pos: Vector2) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	if hud != null and hud.has_method("is_modal_open") and hud.is_modal_open():
		return
	if hud != null and hud.has_method("is_chat_focused") and hud.is_chat_focused():
		hud.unfocus_chat()
	_set_targeted_mob(oid)
	_player.trigger_attack(mob_pos.x, oid)


func _on_portal_clicked(end_id: int, portal_pos: Vector2) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	if hud != null and hud.has_method("is_modal_open") and hud.is_modal_open():
		return
	if hud != null and hud.has_method("is_chat_focused") and hud.is_chat_focused():
		hud.unfocus_chat()
	if _active_portal_target == end_id or _player.global_position.distance_to(portal_pos) <= 150.0:
		_active_portal_target = end_id
		_on_portal_requested()
	else:
		if AudioManager != null:
			AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Aproxime-se do portal para atravessar.")


func _on_hud_quickslot_triggered(slot_key: String) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	if hud != null and hud.has_method("is_chat_focused") and hud.is_chat_focused():
		hud.unfocus_chat()
	var k := slot_key.to_upper()
	var binding: Dictionary = {}
	if hud != null and hud.has_method("get_quickslot_binding"):
		binding = hud.get_quickslot_binding(k)
	else:
		binding = GameState.get_quickslot(k)
	if not binding.is_empty() and str(binding.get("kind", "")) == "skill":
		_cast_quickslot_skill(k, binding)
		return
	match k:
		"Z":
			_player.trigger_attack()
		"X":
			_player.trigger_dash()
		"C":
			_player.trigger_jump()
		"V":
			_player.trigger_interact_or_portal()
		"E":
			_on_interact_requested()
		"R":
			if _player.has_method("toggle_rest"):
				_player.toggle_rest()
		_:
			_cast_quickslot_skill(k, binding)


func _cast_quickslot_skill(slot_key: String, preloaded_binding: Dictionary = {}) -> void:
	if _player == null or not is_instance_valid(_player) or GameState.is_dead:
		return
	var binding: Dictionary = preloaded_binding if not preloaded_binding.is_empty() else GameState.get_quickslot(slot_key)
	if binding.is_empty() or str(binding.get("kind", "")) != "skill":
		return
	var sid := int(binding.get("id", 0))
	if sid <= 0:
		return
	if sid == GameState.SKILL_ID_REST:
		if _player.has_method("toggle_rest"):
			_player.toggle_rest()
		return
	var now_ms := Time.get_ticks_msec()
	var rem_cd := GameState.get_skill_cooldown_remaining_ms(sid)
	var local_until := int(_local_skill_cd_until_msec.get(sid, 0))
	if rem_cd > 0 or now_ms < local_until:
		return
	# Cadência canônica 2010: Energy Bolt (573) ~1000ms de intervalo entre conjurações
	var min_interval_ms := 1000 if sid == 573 else 450
	_local_skill_cd_until_msec[sid] = now_ms + min_interval_ms
	var sk_lv := maxi(1, GameState.get_skill_level(sid))
	var target_oid := _find_nearest_mob_in_front(360.0)
	if _player.has_method("cancel_rest"):
		_player.cancel_rest()
	if _player.has_method("play_skill_cast"):
		_player.play_skill_cast(sid)
	if NetworkClient.is_ws_connected():
		NetworkClient.send_player_skill(
			sid,
			sk_lv,
			_player.facing,
			_player.global_position.x,
			_player.global_position.y,
			target_oid
		)
	else:
		var cid := int(GameState.self_player.get("class_id", 1))
		SkillVfx.spawn_skill(entities_root, sid, cid, _player.global_position, _player.facing)


func _find_nearest_mob_in_front(max_range: float) -> int:
	if _player == null or not is_instance_valid(_player):
		return 0
	var best_oid := 0
	var best_dist := max_range
	for moid in _mob_nodes:
		var mob: Area2D = _mob_nodes[moid]
		if not is_instance_valid(mob) or not (mob.has_method("is_alive") and mob.is_alive()):
			continue
		var rel: Vector2 = mob.global_position - _player.global_position
		if (rel.x * float(_player.facing)) < -28.0 or absf(rel.y) > 120.0:
			continue
		var dist := rel.length()
		if dist <= best_dist:
			best_dist = dist
			best_oid = int(moid)
	return best_oid


func _on_player_action_triggered(action_name: String) -> void:
	if hud == null or not hud.has_method("flash_quickslot"):
		return
	match action_name:
		"attack":
			hud.flash_quickslot("Z")
		"dash":
			hud.flash_quickslot("X")
		"interact":
			hud.flash_quickslot("V")


func _process(delta: float) -> void:
	_fx_elapsed += delta
	_animate_portals(delta)
	_animate_tutorial_world_prompts()

	if _player == null:
		return

	# Atualiza proximidade com NPCs
	for oid in _npc_nodes:
		var npc: Area2D = _npc_nodes[oid]
		if is_instance_valid(npc):
			var dist := _player.global_position.distance_to(npc.global_position)
			npc.set_player_near(dist <= 130.0)

	# Atualiza destaque de proximidade dos drops no chão
	for doid in _drop_nodes:
		var drop_node: Area2D = _drop_nodes[doid]
		if is_instance_valid(drop_node) and drop_node.has_method("update_player_proximity"):
			drop_node.update_player_proximity(_player.global_position)

	# Avaliação contínua das zonas do tutorial (Mapa 300 passos 1..6)
	_evaluate_tutorial_zones()

	# Atualização do minimapa clássico ao vivo (~10 Hz)
	_minimap_accum += delta
	if _minimap_accum >= 0.1:
		_minimap_accum = 0.0
		_push_minimap_markers()


func _push_minimap_markers() -> void:
	if hud == null or not hud.has_method("update_minimap") or _player == null or not is_instance_valid(_player):
		return
	var npcs_arr: Array = []
	for oid in _npc_nodes:
		var npc: Node = _npc_nodes[oid]
		if is_instance_valid(npc):
			npcs_arr.append(npc)
	var mobs_arr: Array = []
	for moid in _mob_nodes:
		var mob: Node = _mob_nodes[moid]
		if is_instance_valid(mob) and (not mob.has_method("is_alive") or mob.is_alive()):
			mobs_arr.append(mob)
	var portals_arr: Array = []
	for pentry in _portal_fx_entries:
		var parea: Variant = pentry.get("area")
		if parea is Node2D and is_instance_valid(parea):
			portals_arr.append({
				"pos": (parea as Node2D).global_position,
				"end_id": int(pentry.get("end_id", 0)),
			})
	var remotes_arr: Array = []
	for igid in _remote_nodes:
		var rp: Node = _remote_nodes[igid]
		if is_instance_valid(rp):
			remotes_arr.append(rp)
	hud.update_minimap(_player.global_position, npcs_arr, mobs_arr, portals_arr, remotes_arr)


func _animate_tutorial_world_prompts() -> void:
	if GameState.current_map_id != 300:
		return
	if _tut_go_arrow != null and is_instance_valid(_tut_go_arrow):
		var show_go := not GameState.tutorial_completed and GameState.tutorial_step <= 3
		_tut_go_arrow.visible = show_go
		if show_go:
			var pulse := 0.5 + 0.5 * sin(_fx_elapsed * 4.5)
			_tut_go_arrow.position = _tut_go_base_pos + Vector2(pulse * 10.0, 0.0)
			var sc := 0.60 + pulse * 0.06
			_tut_go_arrow.scale = Vector2(sc, sc)
	if _player != null and is_instance_valid(_player):
		var show_lr := not GameState.tutorial_completed and GameState.tutorial_step <= 2 and _player.global_position.x < 420.0
		var bob := sin(_fx_elapsed * 4.2) * 2.5
		if _tut_key_left != null and is_instance_valid(_tut_key_left):
			_tut_key_left.visible = show_lr
			if show_lr:
				_tut_key_left.global_position = _player.global_position + Vector2(-46.0, -18.0 + bob)
		if _tut_key_right != null and is_instance_valid(_tut_key_right):
			_tut_key_right.visible = show_lr
			if show_lr:
				_tut_key_right.global_position = _player.global_position + Vector2(46.0, -18.0 + bob)


func _animate_portals(delta: float) -> void:
	if _portal_fx_entries.is_empty():
		return
	var pulse := 0.5 + 0.5 * sin(_fx_elapsed * 2.8)
	var bob := sin(_fx_elapsed * 2.6) * 3.5
	for entry in _portal_fx_entries:
		var arcane: Sprite2D = entry.get("arcane_ring")
		if is_instance_valid(arcane):
			arcane.rotation += delta * 0.95
			var s := 0.42 + pulse * 0.05
			arcane.scale = Vector2(s, s)

		var vortex: AnimatedSprite2D = entry.get("vortex")
		if is_instance_valid(vortex):
			vortex.rotation -= delta * 1.35

		var ground: Sprite2D = entry.get("ground_ring")
		if is_instance_valid(ground):
			var gs := 0.82 + pulse * 0.08
			ground.scale = Vector2(gs, 0.26 + pulse * 0.04)
			ground.modulate.a = 0.80 + pulse * 0.20

		var glow: Sprite2D = entry.get("core_glow")
		if is_instance_valid(glow):
			var gl := 0.80 + pulse * 0.14
			glow.scale = Vector2(gl, gl * 1.15)
			glow.modulate.a = 0.34 + pulse * 0.16

		var plaque: Control = entry.get("plaque")
		var prompt: Label = entry.get("prompt")
		var is_active := int(entry.get("end_id", 0)) == _active_portal_target and _active_portal_target > 0
		if plaque != null and is_instance_valid(plaque):
			var base_y: float = float(entry.get("prompt_base_y", -26.0))
			plaque.position.y = base_y + bob * 0.45
			var psb_v: Variant = entry.get("plaque_style")
			if psb_v is StyleBoxFlat:
				(psb_v as StyleBoxFlat).border_color = Color(1.0, 0.90, 0.36, 1.0) if is_active else Color(0.95, 0.96, 1.0, 0.96)
		if is_instance_valid(prompt):
			prompt.add_theme_color_override("font_color", Color(1.0, 0.94, 0.45) if is_active else Color(1.0, 1.0, 1.0))


func _report_tutorial_step(completed_step: int) -> void:
	if GameState.tutorial_completed:
		return
	if completed_step < GameState.tutorial_step:
		return
	if _sent_tutorial_steps.has(completed_step):
		return
	_sent_tutorial_steps[completed_step] = true
	if NetworkClient.is_ws_connected():
		NetworkClient.send_tutorial_progress(completed_step)
	else:
		var next_step := completed_step + 1
		GameState.apply_tutorial_state({
			"current_step": next_step,
			"completed": next_step > 7,
			"text_ptbr": GameState.get_tutorial_text(next_step) if next_step <= 7 else "",
		})


func _evaluate_tutorial_zones() -> void:
	if GameState.current_map_id != 300 or GameState.tutorial_completed:
		return
	var px := _player.global_position.x
	var py := _player.global_position.y
	if GameState.tutorial_step == 1 and px > 210.0:
		_report_tutorial_step(1)
	elif GameState.tutorial_step == 2 and px >= 870.0:
		_report_tutorial_step(2)
	elif GameState.tutorial_step == 3 and px >= 1226.0:
		_report_tutorial_step(3)
	elif GameState.tutorial_step == 4 and px >= 1820.0:
		_report_tutorial_step(4)
	elif GameState.tutorial_step == 5 and px >= 1950.0 and py >= 540.0:
		_report_tutorial_step(5)


func _on_player_jumped(is_double: bool) -> void:
	if GameState.current_map_id != 300:
		return
	if GameState.tutorial_step == 3 and _player.global_position.x >= 870.0:
		_report_tutorial_step(3)
	elif is_double and GameState.tutorial_step == 4 and _player.global_position.x >= 1226.0:
		_report_tutorial_step(4)


func _on_player_dropped_down() -> void:
	if GameState.current_map_id == 300 and GameState.tutorial_step <= 5:
		_report_tutorial_step(5)


func _on_portal_requested() -> void:
	if _active_portal_target <= 0 or _map_change_pending:
		return
	_map_change_pending = true
	AudioManager.play_sfx("portal")
	if NetworkClient.is_ws_connected():
		NetworkClient.send_map_change(_active_portal_target)
	else:
		# Fallback local offline
		GameState.current_map_id = _active_portal_target
		if _active_portal_target == 301 and GameState.tutorial_step <= 6:
			_report_tutorial_step(6)
		build_map(_active_portal_target)


func _on_interact_requested() -> void:
	if _player == null:
		return
	var nearest: Area2D = null
	var nearest_dist := 145.0
	for oid in _npc_nodes:
		var npc: Area2D = _npc_nodes[oid]
		if not is_instance_valid(npc):
			continue
		var d := _player.global_position.distance_to(npc.global_position)
		if d < nearest_dist:
			nearest_dist = d
			nearest = npc
	if nearest != null:
		nearest.trigger_talk()
	else:
		_on_pickup_requested()


func _on_pickup_requested() -> void:
	if _player == null or not is_instance_valid(_player):
		return
	var nearest_oid := 0
	var nearest_dist := 160.0
	for doid in _drop_nodes:
		var drop_node: Area2D = _drop_nodes[doid]
		if not is_instance_valid(drop_node):
			continue
		if drop_node.has_method("can_pickup_by") and not drop_node.can_pickup_by(_player.global_position, 160.0):
			continue
		var d := _player.global_position.distance_to(drop_node.global_position)
		if d <= nearest_dist:
			nearest_dist = d
			nearest_oid = int(doid)
	if nearest_oid > 0:
		_on_drop_pickup_requested(nearest_oid)


func _on_drop_pickup_requested(object_id: int) -> void:
	if _player == null or not is_instance_valid(_player) or object_id <= 0:
		return
	var drop_node: Area2D = _drop_nodes.get(object_id, null)
	if drop_node != null and is_instance_valid(drop_node):
		if drop_node.has_method("can_pickup_by") and not drop_node.can_pickup_by(_player.global_position, 160.0):
			GameState.append_notice("info", "Aproxime-se do item para coletar.")
			return
	if NetworkClient.is_ws_connected():
		NetworkClient.send_drop_pickup(object_id)
	elif drop_node != null and is_instance_valid(drop_node):
		drop_node.play_pickup_to(_player.global_position + Vector2(0.0, -28.0))
		_drop_nodes.erase(object_id)


func _on_npc_talked(_npc_id: int, _object_id: int) -> void:
	if GameState.current_map_id == 301 and GameState.tutorial_step == 7:
		_report_tutorial_step(7)


func _on_npc_dialog_received(_payload: Dictionary) -> void:
	if GameState.current_map_id == 301 and GameState.tutorial_step == 7:
		_report_tutorial_step(7)


# ==============================================================================
# Handlers de rede em tempo real
# ==============================================================================

func _on_player_appear(payload: Dictionary) -> void:
	_add_remote_player(payload)


func _on_player_leave(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if _remote_nodes.has(igid):
		var node: Node = _remote_nodes[igid]
		if is_instance_valid(node):
			node.queue_free()
		_remote_nodes.erase(igid)


func _on_player_move(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		_remote_nodes[igid].apply_move(payload)


func _on_player_jump(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		_remote_nodes[igid].apply_jump(payload)


func _on_player_dash(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		_remote_nodes[igid].apply_dash(payload)


func _on_player_attack(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		_remote_nodes[igid].apply_attack(payload)


func _on_player_skill(payload: Dictionary) -> void:
	if not str(payload.get("error", "")).is_empty():
		return
	var igid := int(payload.get("in_game_id", 0))
	var sid := int(payload.get("skill_id", 0))
	if sid <= 0:
		return
	var facing_val := int(payload.get("facing", 1))
	var origin := Vector2(float(payload.get("x", 0.0)), float(payload.get("y", 0.0)))
	var caster_class := 1
	if igid == GameState.get_self_in_game_id():
		caster_class = int(GameState.self_player.get("class_id", 1))
		if _player != null and is_instance_valid(_player):
			if origin == Vector2.ZERO:
				origin = _player.global_position
			if _player.has_method("play_skill_cast"):
				_player.play_skill_cast(sid)
	elif _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		var rp: Node2D = _remote_nodes[igid]
		if origin == Vector2.ZERO:
			origin = rp.global_position
		if rp.has_method("apply_skill"):
			rp.apply_skill(payload)
		if GameState.remote_players.has(igid) and GameState.remote_players[igid] is Dictionary:
			caster_class = int(GameState.remote_players[igid].get("class_id", 1))
	var target_pos := Vector2.ZERO
	var target_oid := int(payload.get("target_object_id", 0))
	if target_oid > 0 and _mob_nodes.has(target_oid) and is_instance_valid(_mob_nodes[target_oid]):
		target_pos = _mob_nodes[target_oid].global_position
	SkillVfx.spawn_skill(entities_root, sid, caster_class, origin, facing_val, target_pos)


func _on_player_buff_update(payload: Dictionary) -> void:
	var action := str(payload.get("action", ""))
	if not (action in ["applied", "refreshed"]):
		return
	var igid := int(payload.get("in_game_id", 0))
	var buff_var: Variant = payload.get("buff", null)
	if not (buff_var is Dictionary):
		return
	var bsid := int((buff_var as Dictionary).get("skill_id", 0))
	if bsid <= 0:
		return
	var target_node: Node2D = null
	if igid == 0 or igid == GameState.get_self_in_game_id():
		target_node = _player
	elif _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]):
		target_node = _remote_nodes[igid]
	if target_node != null and is_instance_valid(target_node):
		SkillVfx.spawn_buff(entities_root, bsid, target_node)


func _on_monsterbook_state(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	var igid := int(payload.get("in_game_id", 0))
	if igid > 0 and igid != GameState.get_self_in_game_id():
		if _remote_nodes.has(igid) and is_instance_valid(_remote_nodes[igid]) and _remote_nodes[igid].has_method("apply_transformation"):
			_remote_nodes[igid].apply_transformation(int(payload.get("transformed_mob_id", 0)))


func _on_map_changed(payload: Dictionary) -> void:
	_map_change_pending = false
	if not bool(payload.get("ok", false)):
		var err_msg := str(payload.get("error", "Este portal ainda não está disponível."))
		GameState.append_notice("warn", err_msg)
		return
	var is_town_scroll := (str(payload.get("reason", "")) == "town_scroll" or str(payload.get("vfx", "")) == "town_scroll")
	build_map(GameState.current_map_id)
	if is_town_scroll:
		AudioManager.play_sfx("portal")
		spawn_world_town_scroll_vfx()


func _on_mob_damaged(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	var dmg := int(payload.get("damage", 0))
	var new_hp := int(payload.get("hp", 0))
	var new_max_hp := maxi(1, int(payload.get("max_hp", 40)))
	var is_crit := bool(payload.get("is_crit", false))
	if _mob_nodes.has(oid) and is_instance_valid(_mob_nodes[oid]):
		var mob: Area2D = _mob_nodes[oid]
		mob.apply_damaged(dmg, new_hp, new_max_hp, is_crit)
		# Suprime o HitLabel simples para evitar duplicidade com o popup em cascata clássico
		var old_hit: Variant = mob.get("hit_label")
		if old_hit is Label:
			(old_hit as Label).visible = false
		mob.set("_hit_label_timer", 0.0)
		_spawn_damage_popup(oid, mob.global_position, dmg, is_crit)
		_set_targeted_mob(oid)
		if hud != null and hud.has_method("show_target_mob"):
			var m_name_v: Variant = mob.get("mob_name_ptbr")
			var m_name := str(m_name_v) if (m_name_v != null and not str(m_name_v).is_empty()) else str(payload.get("name", "Monstro"))
			var m_lv_v: Variant = mob.get("mob_level")
			var m_lv := int(m_lv_v) if m_lv_v != null else int(payload.get("level", 1))
			var hide_lv := bool(mob.get("hide_level")) or bool(payload.get("hide_level", false)) or int(mob.get("mob_id")) == 276 or m_lv <= 0
			hud.show_target_mob(oid, m_name, m_lv, new_hp, new_max_hp, hide_lv)


func _spawn_damage_popup(oid: int, mob_pos: Vector2, dmg: int, is_crit: bool) -> void:
	var now_msec := Time.get_ticks_msec()
	var casc: Dictionary = _damage_cascade_by_mob.get(oid, {"count": 0, "last_msec": 0})
	var step := 0
	if (now_msec - int(casc.get("last_msec", 0))) <= 480:
		step = (int(casc.get("count", 0)) + 1) % 4
	_damage_cascade_by_mob[oid] = {"count": step, "last_msec": now_msec}

	var popup := Label.new()
	popup.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	popup.mouse_filter = Control.MOUSE_FILTER_IGNORE
	# Paridade 2010: dígitos vermelho/laranja com contorno branco/preto e sinal '-' à frente ("- 6", "- 489")
	popup.add_theme_font_override("font", FONT_DMG_CRIT if is_crit else FONT_DMG_ENEMY)
	popup.add_theme_font_size_override("font_size", 26 if is_crit else 22)
	popup.add_theme_color_override("font_color", Color.WHITE)
	popup.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0))
	popup.add_theme_constant_override("outline_size", 0)
	popup.text = "- %d!" % absi(dmg) if is_crit else "- %d" % absi(dmg)
	popup.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	popup.size = Vector2(180.0, 32.0)
	popup.pivot_offset = Vector2(90.0, 16.0)
	var x_jitter := randf_range(-12.0, 12.0) + float(step % 2) * 8.0 - 4.0
	var y_cascade := -66.0 - float(step) * 24.0
	popup.global_position = mob_pos + Vector2(-90.0 + x_jitter, y_cascade)
	popup.z_index = 22
	var target_scale := 1.65 if is_crit else 1.35
	popup.scale = Vector2(target_scale * 1.28, target_scale * 1.28)
	entities_root.add_child(popup)

	var tw := create_tween()
	tw.set_parallel(true)
	tw.set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	tw.tween_property(popup, "scale", Vector2(target_scale, target_scale), 0.14)
	tw.tween_property(popup, "global_position:y", popup.global_position.y - 44.0, 0.78).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(popup, "modulate:a", 0.0, 0.34).set_delay(0.44)
	tw.chain().tween_callback(popup.queue_free)


func _on_mob_die(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if _mob_nodes.has(oid) and is_instance_valid(_mob_nodes[oid]):
		_mob_nodes[oid].apply_die()
	if _targeted_mob_oid == oid:
		_set_targeted_mob(0)
	_damage_cascade_by_mob.erase(oid)
	if hud != null and hud.has_method("clear_target_mob"):
		hud.clear_target_mob(oid)


func _on_mob_respawn(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if _mob_nodes.has(oid) and is_instance_valid(_mob_nodes[oid]):
		_mob_nodes[oid].apply_respawn(
			float(payload.get("x", 2200.0)),
			float(payload.get("y", 671.0)),
			int(payload.get("hp", 40)),
			int(payload.get("max_hp", 40))
		)
	else:
		var mob: Area2D = FIELD_MOB_SCENE.instantiate()
		entities_root.add_child(mob)
		mob.setup(payload)
		if mob.has_signal("clicked"):
			mob.clicked.connect(_on_mob_clicked)
		_mob_nodes[oid] = mob


func _on_mob_move(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if not _mob_nodes.has(oid) or not is_instance_valid(_mob_nodes[oid]):
		return
	var mob: Area2D = _mob_nodes[oid]
	var mx := float(payload.get("x", mob.global_position.x))
	var my := float(payload.get("y", mob.global_position.y))
	var vx := float(payload.get("vel_x", payload.get("vx", 0.0)))
	var f := int(payload.get("facing", 0))
	var st := str(payload.get("state", ""))
	if mob.has_method("apply_server_move"):
		mob.apply_server_move(mx, my, vx, f, st)
	elif mob.has_method("apply_move"):
		mob.apply_move(mx, my, f)


func _on_mob_attack(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	var target_id := int(payload.get("target_in_game_id", 0))
	var dmg := int(payload.get("damage", 0))
	if _mob_nodes.has(oid) and is_instance_valid(_mob_nodes[oid]):
		var mob: Area2D = _mob_nodes[oid]
		var atk_facing := int(payload.get("facing", 0))
		if atk_facing == 0 and target_id == GameState.get_self_in_game_id() and _player != null and is_instance_valid(_player):
			atk_facing = 1 if _player.global_position.x >= mob.global_position.x else -1
		if mob.has_method("apply_server_attack"):
			mob.apply_server_attack(atk_facing)
		elif mob.has_method("apply_attack"):
			mob.apply_attack(atk_facing)

	if target_id == GameState.get_self_in_game_id() and _player != null and is_instance_valid(_player):
		if AudioManager != null:
			AudioManager.play_sfx("mob_hit", -2.0)
		if _player.has_method("show_hit_feedback"):
			_player.show_hit_feedback(dmg)
		SkillVfx.spawn_hit_flash(entities_root, _player.global_position + Vector2(0.0, -34.0))


func _on_player_death(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if igid == 0 or igid == GameState.get_self_in_game_id():
		if AudioManager != null:
			AudioManager.play_sfx("mob_hit", 0.0, 0.72)


func _on_player_revived(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	var igid := int(payload.get("in_game_id", 0))
	if igid != 0 and igid != GameState.get_self_in_game_id():
		return
	var target_map := int(payload.get("map_id", GameState.current_map_id))
	if target_map > 0 and target_map != GameState.current_map_id:
		GameState.current_map_id = target_map
		build_map(target_map)
	elif _player != null and is_instance_valid(_player):
		if payload.has("x") and payload.has("y"):
			_player.global_position = Vector2(float(payload["x"]), float(payload["y"]))
			_player.velocity = Vector2.ZERO
			_player.reset_physics_interpolation()


func _on_drop_spawn(payload: Dictionary) -> void:
	_add_drop_node(payload, true)


func _on_drop_pickup(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	var oid := int(payload.get("object_id", 0))
	var picker_id := int(payload.get("picker_in_game_id", 0))
	var target_pos := Vector2.ZERO
	if picker_id == GameState.get_self_in_game_id() and _player != null and is_instance_valid(_player):
		target_pos = _player.global_position + Vector2(0.0, -32.0)
		if AudioManager != null:
			AudioManager.play_sfx("ui_click", -4.0, 1.25)
	elif _remote_nodes.has(picker_id) and is_instance_valid(_remote_nodes[picker_id]):
		target_pos = _remote_nodes[picker_id].global_position + Vector2(0.0, -32.0)
	if _drop_nodes.has(oid):
		var drop_node: Area2D = _drop_nodes[oid]
		_drop_nodes.erase(oid)
		if is_instance_valid(drop_node):
			if target_pos != Vector2.ZERO and drop_node.has_method("play_pickup_to"):
				drop_node.play_pickup_to(target_pos)
			else:
				drop_node.queue_free()


func _on_drop_disappear(payload: Dictionary) -> void:
	var oid := int(payload.get("object_id", 0))
	if not _drop_nodes.has(oid):
		return
	var drop_node: Area2D = _drop_nodes[oid]
	_drop_nodes.erase(oid)
	if is_instance_valid(drop_node):
		var reason := str(payload.get("reason", "expired"))
		if reason == "picked_up" and _player != null and is_instance_valid(_player) and drop_node.has_method("play_pickup_to"):
			drop_node.play_pickup_to(_player.global_position + Vector2(0.0, -32.0))
		elif drop_node.has_method("play_expire"):
			drop_node.play_expire()
		else:
			drop_node.queue_free()


func _on_player_exp(payload: Dictionary) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	var gained := int(payload.get("gained", 0))
	if gained > 0:
		var popup := Label.new()
		popup.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		popup.add_theme_font_override("font", FONT_REWARD_EXP)
		popup.add_theme_font_size_override("font_size", 16)
		popup.add_theme_color_override("font_color", Color.WHITE)
		popup.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0))
		popup.add_theme_constant_override("outline_size", 0)
		popup.text = "EXP.+%d" % gained
		popup.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		popup.size = Vector2(180, 20)
		popup.global_position = _player.global_position + Vector2(-90, -118)
		popup.z_index = 20
		entities_root.add_child(popup)

		var tw := create_tween()
		tw.set_parallel(true)
		tw.tween_property(popup, "global_position:y", popup.global_position.y - 36.0, 1.0)
		tw.tween_property(popup, "modulate:a", 0.0, 1.0).set_delay(0.35)
		tw.chain().tween_callback(popup.queue_free)

	if bool(payload.get("leveled_up", false)):
		spawn_world_level_up_vfx()


func _on_quest_state_vfx(payload: Dictionary) -> void:
	if str(payload.get("status", "")) == "completed":
		spawn_world_quest_complete_vfx()


func _on_hud_world_vfx_requested(kind: String, _label_text: String) -> void:
	if kind == "level_up":
		spawn_world_level_up_vfx()
	elif kind == "quest_complete":
		spawn_world_quest_complete_vfx()
	elif kind == "quest_start":
		spawn_world_quest_start_vfx()
	elif kind == "town_scroll":
		spawn_world_town_scroll_vfx()


func spawn_world_level_up_vfx() -> void:
	if _player == null or not is_instance_valid(_player):
		return
	_spawn_world_celebration_banner("LEVEL UP", Color(1.0, 0.90, 0.24, 1.0), Color(0.55, 0.14, 0.02, 1.0), -98.0, 22)
	_spawn_world_ground_sparkles(true)


func spawn_world_quest_complete_vfx() -> void:
	if _player == null or not is_instance_valid(_player):
		return
	_spawn_world_celebration_banner("Missão Concluída!", Color(1.0, 0.86, 0.22, 1.0), Color(0.10, 0.14, 0.34, 1.0), -130.0, 20)
	_spawn_world_ground_sparkles(false)


func spawn_world_quest_start_vfx() -> void:
	# Paridade 2010 (frame_3211851): banner "Missão Iniciada!" dourado-laranja subindo acima do jogador ao aceitar missão
	if _player == null or not is_instance_valid(_player):
		return
	_spawn_world_celebration_banner("Missão Iniciada!", Color(1.0, 0.78, 0.20, 1.0), Color(0.42, 0.14, 0.02, 1.0), -122.0, 20)
	_spawn_world_ground_sparkles(false)


func spawn_world_town_scroll_vfx() -> void:
	# Paridade 2010 (frame_4027494): pilar vertical luminoso ciano ascendendo sobre o jogador ao usar Pergaminho da Cidade (432)
	if _player == null or not is_instance_valid(_player):
		return
	var add_mat := _get_add_material()
	var holder := Node2D.new()
	holder.name = "TownScrollBeamVfx"
	holder.global_position = _player.global_position
	holder.z_index = 34
	entities_root.add_child(holder)

	var beam := AnimatedSprite2D.new()
	beam.sprite_frames = PORTAL_BEAM_ANIM
	beam.material = add_mat
	beam.position = Vector2(0.0, -76.0)
	beam.scale = Vector2(0.88, 1.65)
	beam.modulate = Color(0.56, 0.96, 1.0, 0.96)
	beam.play("default")
	holder.add_child(beam)

	var core := Sprite2D.new()
	core.texture = PORTAL_CORE_GLOW
	core.material = add_mat
	core.position = Vector2(0.0, -48.0)
	core.scale = Vector2(0.92, 1.35)
	core.modulate = Color(0.68, 0.98, 1.0, 0.78)
	holder.add_child(core)

	var tw := holder.create_tween().set_parallel(true)
	tw.tween_property(beam, "scale", Vector2(1.22, 2.05), 0.55).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(holder, "modulate:a", 0.0, 0.35).set_delay(0.32)
	tw.chain().tween_callback(holder.queue_free)

	_spawn_world_ground_sparkles(true)


func _spawn_world_celebration_banner(text_str: String, fill_col: Color, outline_col: Color, y_offset: float, font_sz: int) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	var holder := Node2D.new()
	holder.global_position = _player.global_position + Vector2(0.0, y_offset)
	holder.z_index = 32
	entities_root.add_child(holder)

	var lbl := Label.new()
	lbl.text = text_str
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.position = Vector2(-130.0, -20.0)
	lbl.size = Vector2(260.0, 40.0)
	lbl.add_theme_font_override("font", FONT_UI_DISPLAY)
	lbl.add_theme_font_size_override("font_size", font_sz)
	lbl.add_theme_color_override("font_color", fill_col)
	lbl.add_theme_color_override("font_outline_color", outline_col)
	lbl.add_theme_constant_override("outline_size", 6)
	lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.75))
	lbl.add_theme_constant_override("shadow_offset_x", 0)
	lbl.add_theme_constant_override("shadow_offset_y", 2)
	holder.add_child(lbl)

	holder.scale = Vector2(0.45, 0.45)
	var tw := holder.create_tween()
	tw.set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	tw.tween_property(holder, "scale", Vector2(1.08, 1.08), 0.24)
	tw.tween_property(holder, "scale", Vector2(1.0, 1.0), 0.12)
	tw.tween_interval(1.65)
	tw.set_parallel(true)
	tw.tween_property(holder, "position:y", holder.position.y - 26.0, 0.65)
	tw.tween_property(holder, "modulate:a", 0.0, 0.65)
	tw.chain().tween_callback(holder.queue_free)


func _spawn_world_ground_sparkles(with_pillar: bool) -> void:
	if _player == null or not is_instance_valid(_player):
		return
	var add_mat := _get_add_material()
	var base := _player.global_position
	var count := 16 if with_pillar else 10
	for i in range(count):
		var sp := Sprite2D.new()
		sp.texture = TEX_SPARKLE_GOLD if (i % 2 == 0) else TEX_SPARKLE_CYAN
		sp.material = add_mat
		sp.z_index = 28
		var rx := randf_range(-34.0, 34.0)
		var ry := randf_range(-8.0, 4.0)
		sp.global_position = base + Vector2(rx, ry)
		var s0 := randf_range(0.32, 0.64)
		sp.scale = Vector2(s0, s0)
		entities_root.add_child(sp)

		var rise := randf_range(58.0, 118.0) if with_pillar else randf_range(38.0, 74.0)
		var delay := randf_range(0.0, 0.35)
		var dur := randf_range(0.75, 1.25)
		var tw := sp.create_tween().set_parallel(true)
		tw.tween_property(sp, "global_position", sp.global_position + Vector2(randf_range(-10.0, 10.0), -rise), dur).set_delay(delay).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
		tw.tween_property(sp, "rotation", randf_range(-2.2, 2.2), dur).set_delay(delay)
		tw.tween_property(sp, "modulate:a", 0.0, dur * 0.45).set_delay(delay + dur * 0.55)
		tw.chain().tween_callback(sp.queue_free)


func _on_disconnected(_reason: String) -> void:
	SceneRouter.go_to("login")

class_name MinimapWidget
extends Control

## Minimapa clássico panorâmico fiel ao Wonder King Online 2009-2010 (canto superior direito).
## Moldura arredondada verde-escura/preta com hairline branca e botões circulares `-` e `+`
## no canto inferior direito; desenha ao vivo em `_draw()` footholds, portais, NPCs (!/?),
## mobs vivos (quadradinhos vermelhos), jogadores remotos e jogador local pulsante.

signal quests_toggled
signal zoom_toggled(expanded: bool)

const COMPACT_SIZE := Vector2(256.0, 100.0)
const EXPANDED_SIZE := Vector2(332.0, 148.0)
const COMPACT_CANVAS_H := 84.0
const EXPANDED_CANVAS_H := 132.0
const COLLAPSED_HEIGHT := 28.0

const COLOR_BG := Color(0.05, 0.11, 0.07, 0.76)
const COLOR_GRID := Color(0.32, 0.62, 0.36, 0.08)
const COLOR_SOLID_FLOOR := Color(0.68, 0.54, 0.36, 0.96)
const COLOR_GRASS_PLATFORM := Color(0.38, 0.80, 0.32, 0.98)
const COLOR_WALL := Color(0.46, 0.56, 0.48, 0.45)
const COLOR_PORTAL := Color(0.30, 0.91, 1.0, 0.96)
const COLOR_NPC := Color(1.0, 0.92, 0.42, 1.0)
const COLOR_QUEST_AVAIL := Color(1.0, 0.92, 0.25, 1.0)
const COLOR_QUEST_DONE := Color(0.38, 0.96, 0.52, 1.0)
const COLOR_MOB := Color(0.96, 0.22, 0.22, 0.98)
const COLOR_REMOTE := Color(0.34, 0.76, 1.0, 0.98)
const COLOR_PLAYER_CORE := Color(1.0, 0.88, 0.38, 1.0)
const COLOR_PLAYER_RING := Color(1.0, 0.48, 0.12, 0.96)
const COLOR_VIEWPORT := Color(0.86, 0.96, 0.88, 0.18)
const COLOR_OUTLINE := Color(0.04, 0.06, 0.04, 0.96)

@onready var root_panel: PanelContainer = %RootPanel
@onready var title_label: Label = %TitleLabel
@onready var collapse_btn: BaseButton = %CollapseBtn
@onready var canvas_frame: Control = %CanvasFrame
@onready var map_canvas: Control = %MapCanvas
@onready var quests_btn: Button = %QuestsBtn
@onready var zoom_btn: BaseButton = %ZoomBtn

var _map_id: int = 300
var _map_name: String = "Elgale"
var _channel_label: String = "CH.A - 01"
var _map_width: float = 2468.0
var _map_height: float = 825.0

var _footholds: Array[Dictionary] = []
var _static_portals: Array[Vector2] = []

var _player_pos: Vector2 = Vector2.ZERO
var _has_player: bool = false
var _npc_markers: Array[Dictionary] = []
var _mob_markers: Array[Vector2] = []
var _portal_markers: Array[Vector2] = []
var _remote_markers: Array[Vector2] = []

var _active_quest_count: int = 0
var _collapsed: bool = false
var _expanded: bool = false
var _pulse_time: float = 0.0
var _redraw_accum: float = 0.0
var _player_head_tex: Texture2D = null
var _player_head_cache_key: String = ""


func _ready() -> void:
	collapse_btn.pressed.connect(_on_minus_pressed)
	quests_btn.pressed.connect(_on_quests_pressed)
	zoom_btn.pressed.connect(_on_plus_pressed)
	map_canvas.draw.connect(_on_map_canvas_draw)
	_apply_layout_mode()
	_refresh_header()
	_refresh_quests_button()


func _process(delta: float) -> void:
	if not visible or _collapsed:
		return
	_pulse_time += delta
	_redraw_accum += delta
	if _redraw_accum >= 0.066:
		_redraw_accum = 0.0
		map_canvas.queue_redraw()


func setup_map(map_id: int, map_name: String, channel_label: String, map_data: Dictionary) -> void:
	_map_id = map_id
	_map_name = map_name.strip_edges()
	if _map_name.is_empty():
		_map_name = str(map_data.get("name_ptbr", map_data.get("name", "Mapa %d" % map_id)))
	_channel_label = channel_label.strip_edges()
	if _channel_label.is_empty():
		_channel_label = "CH.A - 01"

	_footholds.clear()
	_static_portals.clear()

	var max_x := 0.0
	var max_y := 0.0
	for fh_var in map_data.get("footholds", []):
		if not (fh_var is Dictionary):
			continue
		var fh: Dictionary = fh_var
		var x1 := float(fh.get("x1", fh.get("origin_x", 0.0)))
		var y1 := float(fh.get("y1", fh.get("origin_y", 0.0)))
		var x2 := float(fh.get("x2", x1 + float(fh.get("inc_x", 0.0))))
		var y2 := float(fh.get("y2", y1 + float(fh.get("inc_y", 0.0))))
		var kind := str(fh.get("kind", "floor")).to_lower()
		var is_one_way := bool(fh.get("is_one_way", false))
		_footholds.append({
			"x1": x1,
			"y1": y1,
			"x2": x2,
			"y2": y2,
			"kind": kind,
			"is_one_way": is_one_way,
		})
		max_x = maxf(max_x, maxf(x1, x2))
		max_y = maxf(max_y, maxf(y1, y2))

	for p_var in map_data.get("portals", []):
		if not (p_var is Dictionary):
			continue
		var p: Dictionary = p_var
		var px := float(p.get("x", 0.0)) + float(p.get("w", 0.0)) * 0.5
		var py := float(p.get("y", 0.0)) + float(p.get("h", 0.0)) * 0.5
		_static_portals.append(Vector2(px, py))
		max_x = maxf(max_x, px + 60.0)
		max_y = maxf(max_y, py + 60.0)

	_map_width = maxf(float(map_data.get("width", 0.0)), maxf(max_x, 800.0))
	_map_height = maxf(float(map_data.get("height", 0.0)), maxf(max_y, 600.0))

	if _portal_markers.is_empty() and not _static_portals.is_empty():
		_portal_markers = _static_portals.duplicate()

	_refresh_header()
	if map_canvas != null:
		map_canvas.queue_redraw()


func update_live_markers(
	player_pos: Vector2,
	npcs: Array,
	mobs: Array,
	portals: Array,
	remote_players: Array = [],
) -> void:
	_player_pos = player_pos
	_has_player = true

	_npc_markers.clear()
	for n in npcs:
		var m := _extract_npc_marker(n)
		if not m.is_empty():
			_npc_markers.append(m)

	_mob_markers.clear()
	for mb in mobs:
		var pos_opt := _extract_mob_pos(mb)
		if pos_opt.has("pos"):
			_mob_markers.append(pos_opt["pos"])

	_portal_markers.clear()
	for pt in portals:
		var p_opt := _extract_point(pt)
		if p_opt.has("pos"):
			_portal_markers.append(p_opt["pos"])
	if _portal_markers.is_empty() and not _static_portals.is_empty():
		_portal_markers = _static_portals.duplicate()

	_remote_markers.clear()
	for rp in remote_players:
		var r_opt := _extract_point(rp)
		if r_opt.has("pos"):
			_remote_markers.append(r_opt["pos"])

	if map_canvas != null and visible and not _collapsed:
		map_canvas.queue_redraw()


func set_active_quest_count(count: int) -> void:
	_active_quest_count = maxi(0, count)
	_refresh_quests_button()


func _play_click_sfx() -> void:
	var am := get_node_or_null("/root/AudioManager")
	if am != null and am.has_method("play_sfx"):
		am.call("play_sfx", "ui_click")


func _on_minus_pressed() -> void:
	if _expanded:
		set_expanded(false)
	else:
		set_collapsed(not _collapsed)
	_play_click_sfx()


func _on_plus_pressed() -> void:
	if _collapsed:
		set_collapsed(false)
	else:
		set_expanded(not _expanded)
	_play_click_sfx()


func toggle_collapsed() -> void:
	set_collapsed(not _collapsed)
	_play_click_sfx()


func set_collapsed(collapsed: bool) -> void:
	_collapsed = collapsed
	if _collapsed:
		_expanded = false
	_apply_layout_mode()
	zoom_toggled.emit(_expanded)


func toggle_expanded() -> void:
	set_expanded(not _expanded)
	_play_click_sfx()


func set_expanded(expanded: bool) -> void:
	_expanded = expanded
	if _expanded and _collapsed:
		_collapsed = false
	_apply_layout_mode()
	zoom_toggled.emit(_expanded)


func is_collapsed() -> bool:
	return _collapsed


func is_expanded() -> bool:
	return _expanded


func _on_quests_pressed() -> void:
	_play_click_sfx()
	quests_toggled.emit()


func _refresh_header() -> void:
	if title_label == null:
		return
	title_label.text = "%s · %s" % [_channel_label, _map_name]
	title_label.tooltip_text = title_label.text


func _refresh_quests_button() -> void:
	if quests_btn == null:
		return
	if _active_quest_count > 0:
		quests_btn.text = "Missões (%d)" % _active_quest_count
	else:
		quests_btn.text = "Missões [Q]"


func _apply_layout_mode() -> void:
	if root_panel == null or canvas_frame == null or map_canvas == null:
		return
	var target_w := EXPANDED_SIZE.x if _expanded else COMPACT_SIZE.x
	var target_h := COLLAPSED_HEIGHT if _collapsed else (EXPANDED_SIZE.y if _expanded else COMPACT_SIZE.y)
	var canvas_h := EXPANDED_CANVAS_H if _expanded else COMPACT_CANVAS_H

	canvas_frame.visible = not _collapsed
	title_label.visible = _collapsed
	map_canvas.custom_minimum_size = Vector2(target_w - 16.0, canvas_h)
	custom_minimum_size = Vector2(target_w, target_h)
	size = Vector2(target_w, target_h)

	if offset_right != 0.0 or anchor_right >= 0.99:
		offset_left = offset_right - target_w
		offset_bottom = offset_top + target_h

	map_canvas.queue_redraw()


func _extract_point(entry: Variant) -> Dictionary:
	if entry is Vector2:
		return {"pos": entry}
	if entry is Dictionary:
		var d: Dictionary = entry
		if d.has("pos") and d["pos"] is Vector2:
			return {"pos": d["pos"]}
		if d.has("area") and is_instance_valid(d["area"]) and d["area"] is Node2D:
			return {"pos": (d["area"] as Node2D).global_position}
		if d.has("x") or d.has("y"):
			var px := float(d.get("x", 0.0)) + float(d.get("w", 0.0)) * 0.5
			var py := float(d.get("y", 0.0)) + float(d.get("h", 0.0)) * 0.5
			return {"pos": Vector2(px, py)}
		return {}
	if entry is Object and is_instance_valid(entry) and entry is Node2D:
		return {"pos": (entry as Node2D).global_position}
	return {}


func _extract_mob_pos(entry: Variant) -> Dictionary:
	if entry is Dictionary:
		var d: Dictionary = entry
		if d.has("alive") and not bool(d["alive"]):
			return {}
		return _extract_point(d)
	if entry is Object and is_instance_valid(entry) and entry is Node2D:
		var n := entry as Node2D
		if n.has_method("is_alive") and not bool(n.call("is_alive")):
			return {}
		if not n.visible:
			return {}
		return {"pos": n.global_position}
	return {}


func _extract_npc_marker(entry: Variant) -> Dictionary:
	var pos_res := _extract_point(entry)
	if not pos_res.has("pos"):
		return {}
	var quest_tag := ""
	var npc_id := 0
	if entry is Dictionary:
		var d: Dictionary = entry
		npc_id = int(d.get("npc_id", d.get("id", 0)))
		quest_tag = str(d.get("quest_status", d.get("quest_marker", ""))).to_lower()
	elif entry is Object and is_instance_valid(entry):
		var n: Object = entry
		if "npc_id" in n:
			npc_id = int(n.get("npc_id"))
		if "quest_marker" in n:
			var qm: Variant = n.get("quest_marker")
			if qm is AnimatedSprite2D and qm.visible:
				var anim := str(qm.animation)
				if anim == "complete":
					quest_tag = "complete"
				elif anim == "available":
					quest_tag = "available"
	if quest_tag.is_empty() and npc_id > 0:
		quest_tag = _resolve_npc_quest_tag(npc_id)
	return {
		"pos": pos_res["pos"],
		"quest_tag": quest_tag,
	}


func _resolve_npc_quest_tag(npc_id: int) -> String:
	var gs := get_node_or_null("/root/GameState")
	if gs == null or not gs.has_method("get_npc_def"):
		return ""
	var def: Dictionary = gs.call("get_npc_def", npc_id)
	var qids: Array = def.get("quest_ids", [])
	var q_states: Dictionary = gs.get("quests_state") if ("quests_state" in gs) else {}
	var has_avail := false
	for qv in qids:
		var qid := int(qv)
		if not q_states.has(qid):
			has_avail = true
		else:
			var qst: Dictionary = q_states[qid]
			var st := str(qst.get("status", "available"))
			if st == "active":
				if int(qst.get("progress", 0)) >= maxi(1, int(qst.get("required", 1))):
					return "complete"
			elif st == "available":
				has_avail = true
	return "available" if has_avail else ""


func _compute_view_transform(canvas_size: Vector2) -> Dictionary:
	var pad := 5.0
	var inner_w := maxf(16.0, canvas_size.x - pad * 2.0)
	var inner_h := maxf(16.0, canvas_size.y - pad * 2.0)
	var mw := maxf(1.0, _map_width)
	var mh := maxf(1.0, _map_height)

	var fit_scale_x := inner_w / mw
	var fit_scale_y := inner_h / mh
	var scale_val := minf(fit_scale_x, fit_scale_y)
	var view_origin := Vector2.ZERO

	var aspect_ratio := (mw / mh) / maxf(0.25, inner_w / inner_h)
	if not _expanded and aspect_ratio > 1.45 and _has_player:
		scale_val = minf(fit_scale_y * 0.92, fit_scale_x * 1.65)
		var visible_world_w := inner_w / maxf(0.001, scale_val)
		var visible_world_h := inner_h / maxf(0.001, scale_val)
		if visible_world_w < mw:
			view_origin.x = clampf(_player_pos.x - visible_world_w * 0.5, 0.0, mw - visible_world_w)
		if visible_world_h < mh:
			view_origin.y = clampf(_player_pos.y - visible_world_h * 0.55, 0.0, mh - visible_world_h)

	var draw_w := minf(mw * scale_val, inner_w)
	var draw_h := minf(mh * scale_val, inner_h)
	var offset := Vector2(
		pad + maxf(0.0, (inner_w - draw_w) * 0.5),
		pad + maxf(0.0, (inner_h - draw_h) * 0.5)
	)
	return {
		"scale": scale_val,
		"view_origin": view_origin,
		"offset": offset,
		"rect": Rect2(Vector2.ZERO, canvas_size),
	}


func _world_to_canvas(world_pos: Vector2, xform: Dictionary) -> Vector2:
	var scale_val: float = xform["scale"]
	var origin: Vector2 = xform["view_origin"]
	var offset: Vector2 = xform["offset"]
	return (world_pos - origin) * scale_val + offset


func _on_map_canvas_draw() -> void:
	var sz := map_canvas.size
	if sz.x < 8.0 or sz.y < 8.0:
		return

	var full_rect := Rect2(Vector2.ZERO, sz)
	map_canvas.draw_rect(full_rect, COLOR_BG, true)

	# Fundo sutil estilo floresta do minimapa clássico
	var step := 24.0
	var gx := step
	while gx < sz.x:
		map_canvas.draw_line(Vector2(gx, 1.0), Vector2(gx, sz.y - 1.0), COLOR_GRID, 1.0)
		gx += step
	var gy := step
	while gy < sz.y:
		map_canvas.draw_line(Vector2(1.0, gy), Vector2(sz.x - 1.0, gy), COLOR_GRID, 1.0)
		gy += step

	var xform := _compute_view_transform(sz)
	var clip_rect := Rect2(Vector2(2.0, 2.0), sz - Vector2(4.0, 4.0))

	# 1. Footholds e plataformas (terra marrom + grama verde nítida)
	for fh in _footholds:
		var p1 := _world_to_canvas(Vector2(float(fh["x1"]), float(fh["y1"])), xform)
		var p2 := _world_to_canvas(Vector2(float(fh["x2"]), float(fh["y2"])), xform)
		if maxf(p1.x, p2.x) < 0.0 or minf(p1.x, p2.x) > sz.x:
			continue
		if maxf(p1.y, p2.y) < 0.0 or minf(p1.y, p2.y) > sz.y:
			continue
		var kind := str(fh.get("kind", "floor"))
		var is_one_way := bool(fh.get("is_one_way", false))
		if kind == "wall":
			map_canvas.draw_line(p1, p2, COLOR_WALL, 1.0)
		elif is_one_way:
			map_canvas.draw_line(p1, p2, COLOR_GRASS_PLATFORM, 2.4)
		else:
			map_canvas.draw_line(p1, p2, COLOR_SOLID_FLOOR, 3.0)
			map_canvas.draw_line(p1 + Vector2(0.0, -1.2), p2 + Vector2(0.0, -1.2), COLOR_GRASS_PLATFORM, 1.4)

	# 2. Portais (casa/arco azul-ciano)
	var portal_pulse := 0.5 + 0.5 * sin(_pulse_time * 4.0)
	for p_world in _portal_markers:
		var pt := _world_to_canvas(p_world, xform)
		if not clip_rect.has_point(pt):
			continue
		map_canvas.draw_circle(pt, 4.4 + portal_pulse * 0.7, Color(COLOR_PORTAL.r, COLOR_PORTAL.g, COLOR_PORTAL.b, 0.25))
		map_canvas.draw_arc(pt, 3.0, 0.0, TAU, 16, COLOR_PORTAL, 1.5, true)
		map_canvas.draw_circle(pt, 1.4, Color(0.90, 0.99, 1.0, 0.96))

	# 3. Mobs vivos (quadradinhos vermelhos com borda clara como no minimapa clássico!)
	for m_world in _mob_markers:
		var pt := _world_to_canvas(m_world, xform)
		if not clip_rect.has_point(pt):
			continue
		map_canvas.draw_rect(Rect2(pt - Vector2(3.2, 3.2), Vector2(6.4, 6.4)), Color(1, 0.88, 0.88, 0.92), true)
		map_canvas.draw_rect(Rect2(pt - Vector2(2.2, 2.2), Vector2(4.4, 4.4)), COLOR_MOB, true)

	# 4. Jogadores remotos (azuis)
	for r_world in _remote_markers:
		var pt := _world_to_canvas(r_world, xform)
		if not clip_rect.has_point(pt):
			continue
		map_canvas.draw_circle(pt, 3.4, COLOR_OUTLINE)
		map_canvas.draw_circle(pt, 2.5, COLOR_REMOTE)

	# 5. NPCs (pinos claros com ícones ! / ? de missão diretamente no minimapa — frame_801918 / frame_824922)
	var font := ThemeDB.fallback_font
	for n_entry in _npc_markers:
		var pt := _world_to_canvas(n_entry["pos"], xform)
		if not clip_rect.has_point(pt):
			continue
		var qtag := str(n_entry.get("quest_tag", ""))
		if font != null and (qtag == "available" or qtag == "complete" or qtag == "in_progress"):
			var is_done := (qtag == "complete")
			var glyph := "?" if (is_done or qtag == "in_progress") else "!"
			var badge_bg := Color(0.95, 0.78, 0.14, 1.0) if is_done else (Color(0.62, 0.24, 0.88, 1.0) if qtag == "in_progress" else Color(0.92, 0.18, 0.14, 1.0))
			map_canvas.draw_circle(pt + Vector2(0.0, -4.0), 5.8, COLOR_OUTLINE)
			map_canvas.draw_circle(pt + Vector2(0.0, -4.0), 4.6, badge_bg)
			map_canvas.draw_string(font, pt + Vector2(-2.5, -0.5), glyph, HORIZONTAL_ALIGNMENT_LEFT, -1, 10, Color(1.0, 0.98, 0.82, 1.0))
		else:
			map_canvas.draw_circle(pt, 3.8, COLOR_OUTLINE)
			map_canvas.draw_circle(pt, 2.8, COLOR_NPC)

	# 6. Jogador local — retrato da cabeça do personagem (paridade frame_801918 / frame_824922)
	if _has_player:
		var p_pt := _world_to_canvas(_player_pos, xform)
		p_pt.x = clampf(p_pt.x, 9.0, sz.x - 9.0)
		p_pt.y = clampf(p_pt.y, 9.0, sz.y - 9.0)
		var head_tex := _get_player_head_portrait()
		if head_tex != null:
			var hsz := Vector2(18.0, 18.0)
			var dst := Rect2(p_pt - hsz * 0.5, hsz)
			map_canvas.draw_rect(Rect2(dst.position - Vector2(1.5, 1.5), dst.size + Vector2(3.0, 3.0)), COLOR_OUTLINE, true)
			map_canvas.draw_rect(Rect2(dst.position - Vector2(0.5, 0.5), dst.size + Vector2(1.0, 1.0)), Color(1.0, 0.92, 0.60, 1.0), true)
			var ts := head_tex.get_size()
			var src := Rect2(ts.x * 0.14, ts.y * 0.04, ts.x * 0.72, ts.y * 0.44)
			map_canvas.draw_texture_rect_region(head_tex, dst, src)
		else:
			var ring_r := 5.2 + 1.2 * (0.5 + 0.5 * sin(_pulse_time * 5.2))
			map_canvas.draw_arc(p_pt, ring_r, 0.0, TAU, 20, COLOR_PLAYER_RING, 1.6, true)
			map_canvas.draw_circle(p_pt, 4.0, COLOR_OUTLINE)
			map_canvas.draw_circle(p_pt, 3.0, COLOR_PLAYER_CORE)


func _get_player_head_portrait() -> Texture2D:
	var gs := get_node_or_null("/root/GameState")
	var cid := 2
	var gender := 1
	if gs != null and gs.get("self_player") is Dictionary:
		var sp: Dictionary = gs.get("self_player")
		cid = int(sp.get("class_id", 2))
		gender = int(sp.get("gender", 1))
	var cls_key := "swordsman"
	match cid:
		2: cls_key = "mage"
		3: cls_key = "thief"
		4: cls_key = "scout"
		_: cls_key = "swordsman"
	var g_key := "f" if gender == 2 else "m"
	var key := "%s_%s" % [cls_key, g_key]
	if key == _player_head_cache_key and _player_head_tex != null:
		return _player_head_tex
	var path := "res://assets/ui/charcreate/portraits/portrait_%s.png" % key
	if ResourceLoader.exists(path):
		var res := load(path)
		if res is Texture2D:
			_player_head_tex = res as Texture2D
			_player_head_cache_key = key
			return _player_head_tex
	return null

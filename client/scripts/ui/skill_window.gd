class_name SkillWindow
extends Control

## Janela de Habilidades (tecla K) 2× HD estilo Wonder King Online 2007–2010 (PT-BR).
## - Arrastável pela barra de título, botão fechar X, abas Básico / 1ª Classe / 2ª Classe (zero 4th job).
## - Contador de SP em BMFont Nearest (`font_hud_zed_gold.fnt`).
## - Cards com ícone real 32×32 Nearest, nível atual/máximo, botão `+` (`player.alloc_skill`),
##   tooltip PT-BR detalhado e atribuição rápida aos quickslots A/S/D/F (botões, clique direito ou arraste).

signal closed
signal quickslot_assign_requested(slot_key: String, binding: Dictionary)
signal quickslot_cleared(slot_key: String, skill_id: int)
signal skill_alloc_requested(skill_id: int)

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISPLAY: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const FONT_BM_GOLD: Font = preload("res://assets/fonts/bitmap/font_hud_zed_gold.fnt")

const TEX_SLOT_FRAME: Texture2D = preload("res://assets/ui/skills/skill_slot_frame.png")
const TEX_SLOT_LEARNED: Texture2D = preload("res://assets/ui/skills/skill_slot_learned.png")
const TEX_SLOT_LOCKED: Texture2D = preload("res://assets/ui/skills/skill_slot_locked.png")
const TEX_CARD_BG: Texture2D = preload("res://assets/ui/skills/skill_card_bg.png")
const TEX_TAB_NORMAL: Texture2D = preload("res://assets/ui/skills/skill_tab_normal.png")
const TEX_TAB_HOVER: Texture2D = preload("res://assets/ui/skills/skill_tab_hover.png")
const TEX_TAB_SELECTED: Texture2D = preload("res://assets/ui/skills/skill_tab_selected.png")
const TEX_PLUS_NORMAL: Texture2D = preload("res://assets/ui/skills/skill_btn_plus_normal.png")
const TEX_PLUS_HOVER: Texture2D = preload("res://assets/ui/skills/skill_btn_plus_hover.png")
const TEX_PLUS_DISABLED: Texture2D = preload("res://assets/ui/skills/skill_btn_plus_disabled.png")

const QUICKSLOT_KEYS: Array[String] = ["A", "S", "D", "F"]

const TYPE_LABELS_PTBR := {
	"active": "Ativa",
	"buff": "Buff",
	"passive": "Passiva",
}

const TYPE_COLORS := {
	"active": Color(0.95, 0.42, 0.16, 1.0),
	"buff": Color(0.24, 0.68, 0.96, 1.0),
	"passive": Color(0.32, 0.78, 0.42, 1.0),
}

@onready var header_drag_bar: Control = %HeaderDragBar
@onready var sp_value_label: Label = %SpValueLabel
@onready var close_button: TextureButton = %CloseButton
@onready var tab_basic_btn: TextureButton = %TabBasicButton
@onready var tab_basic_lbl: Label = %TabBasicLabel
@onready var tab_job1_btn: TextureButton = %TabJob1Button
@onready var tab_job1_lbl: Label = %TabJob1Label
@onready var tab_job2_btn: TextureButton = %TabJob2Button
@onready var tab_job2_lbl: Label = %TabJob2Label
@onready var tab_job3_btn: TextureButton = %TabJob3Button
@onready var tab_job3_lbl: Label = %TabJob3Label
@onready var class_summary_label: Label = %ClassSummaryLabel
@onready var skill_grid: GridContainer = %SkillGrid
@onready var tooltip_panel: Control = %SkillTooltipPanel
@onready var tt_icon: TextureRect = %TooltipIcon
@onready var tt_title: Label = %TooltipTitle
@onready var tt_type: Label = %TooltipType
@onready var tt_level: Label = %TooltipLevel
@onready var tt_stats: RichTextLabel = %TooltipStats
@onready var tt_desc: Label = %TooltipDesc
@onready var tt_hint: Label = %TooltipHint

var _active_tier: int = 1 # 0=Básico, 1=1ª Classe, 2=2ª Classe
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO
var _hovered_skill_id: int = 0
var _local_catalog: Dictionary = {} # fallback if GameState.skills_catalog is empty
var _icon_cache: Dictionary = {}    # path -> Texture2D
var _qs_btn_normal_style: StyleBoxFlat = null
var _qs_btn_active_style: StyleBoxFlat = null
var _qs_btn_hover_style: StyleBoxFlat = null
var _tree_canvas: Control = null
var _tree_edges: Array[Dictionary] = [] # [{from: Vector2, to: Vector2, unlocked: bool}]


func _ready() -> void:
	visible = false
	tooltip_panel.visible = false
	tooltip_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE

	_init_styles()
	_ensure_catalog_loaded()
	_mount_parchment_tree_canvas()

	close_button.pressed.connect(close_window)
	tab_basic_btn.pressed.connect(func() -> void: _select_tab(0))
	tab_job1_btn.pressed.connect(func() -> void: _select_tab(1))
	tab_job2_btn.pressed.connect(func() -> void: _select_tab(2))
	if tab_job3_btn != null:
		tab_job3_btn.pressed.connect(func() -> void: _select_tab(3))
	header_drag_bar.gui_input.connect(_on_header_gui_input)

	var gs := _get_game_state()
	if gs != null:
		if gs.has_signal("skills_updated"):
			gs.skills_updated.connect(refresh)
		if gs.has_signal("stats_updated"):
			gs.stats_updated.connect(refresh)
		if gs.has_signal("state_updated"):
			gs.state_updated.connect(refresh)
		if gs.has_signal("quickslots_updated"):
			gs.quickslots_updated.connect(refresh)

	refresh()


func _process(_delta: float) -> void:
	if visible and tooltip_panel.visible:
		_position_tooltip(get_viewport().get_mouse_position())


func _init_styles() -> void:
	_qs_btn_normal_style = StyleBoxFlat.new()
	_qs_btn_normal_style.bg_color = Color(0.18, 0.20, 0.26, 0.90)
	_qs_btn_normal_style.border_color = Color(0.58, 0.44, 0.24, 0.90)
	_qs_btn_normal_style.set_border_width_all(1)
	_qs_btn_normal_style.set_corner_radius_all(4)

	_qs_btn_hover_style = StyleBoxFlat.new()
	_qs_btn_hover_style.bg_color = Color(0.32, 0.26, 0.16, 0.95)
	_qs_btn_hover_style.border_color = Color(1.0, 0.80, 0.32, 1.0)
	_qs_btn_hover_style.set_border_width_all(1)
	_qs_btn_hover_style.set_corner_radius_all(4)

	_qs_btn_active_style = StyleBoxFlat.new()
	_qs_btn_active_style.bg_color = Color(0.88, 0.54, 0.10, 0.98)
	_qs_btn_active_style.border_color = Color(1.0, 0.92, 0.58, 1.0)
	_qs_btn_active_style.set_border_width_all(1)
	_qs_btn_active_style.set_corner_radius_all(4)


func _get_game_state() -> Node:
	if Engine.is_editor_hint():
		return null
	return get_node_or_null("/root/GameState")


func _get_network_client() -> Node:
	if Engine.is_editor_hint():
		return null
	return get_node_or_null("/root/NetworkClient")


func _get_audio_manager() -> Node:
	if Engine.is_editor_hint():
		return null
	return get_node_or_null("/root/AudioManager")


func _play_sfx(key: String) -> void:
	var am := _get_audio_manager()
	if am != null and am.has_method("play_sfx"):
		am.play_sfx(key, -4.0)


func _ensure_catalog_loaded() -> void:
	var gs := _get_game_state()
	if gs != null and gs.get("skills_catalog") is Dictionary:
		var cat: Dictionary = gs.get("skills_catalog")
		if not cat.is_empty():
			_local_catalog = cat
			return
	if not _local_catalog.is_empty():
		return
	var project_root := ProjectSettings.globalize_path("res://").rstrip("/")
	var path := project_root.get_base_dir().path_join("shared/data/skills_catalog.json")
	if not FileAccess.file_exists(path):
		return
	var f := FileAccess.open(path, FileAccess.READ)
	if f == null:
		return
	var parsed: Variant = JSON.parse_string(f.get_as_text())
	f.close()
	if parsed is Dictionary and parsed.get("skills") is Array:
		for sk in parsed["skills"]:
			if sk is Dictionary and sk.has("skill_id"):
				_local_catalog[int(sk["skill_id"])] = sk


func _get_catalog() -> Dictionary:
	_ensure_catalog_loaded()
	var gs := _get_game_state()
	if gs != null and gs.get("skills_catalog") is Dictionary:
		var cat: Dictionary = gs.get("skills_catalog")
		if not cat.is_empty():
			return cat
	return _local_catalog


func get_skill_def(skill_id: int) -> Dictionary:
	return _get_catalog().get(skill_id, {})


func open_window() -> void:
	if not visible:
		visible = true
		_play_sfx("ui_popup_open")
	refresh()
	move_to_front()


func close_window() -> void:
	if visible:
		visible = false
		tooltip_panel.visible = false
		_hovered_skill_id = 0
		_play_sfx("ui_popup_close")
		closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()


func is_open() -> bool:
	return visible


func _select_tab(tier: int) -> void:
	if _active_tier == tier:
		return
	_active_tier = tier
	_play_sfx("ui_click")
	tooltip_panel.visible = false
	_hovered_skill_id = 0
	refresh()


func _on_header_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.button_index == MOUSE_BUTTON_LEFT:
			if mb.pressed:
				_dragging = true
				_drag_offset = get_global_mouse_position() - global_position
				move_to_front()
			else:
				_dragging = false
	elif event is InputEventMouseMotion and _dragging:
		var vp := get_viewport_rect().size
		var target := get_global_mouse_position() - _drag_offset
		global_position = Vector2(
			clampf(target.x, 8.0, maxf(8.0, vp.x - size.x - 8.0)),
			clampf(target.y, 8.0, maxf(8.0, vp.y - size.y - 8.0))
		)


func _get_player_class_id() -> int:
	var gs := _get_game_state()
	if gs != null and gs.get("self_player") is Dictionary:
		var cid := int(gs.self_player.get("class_id", 1))
		if cid >= 1 and cid <= 4:
			return cid
	return 1


func _get_player_level() -> int:
	var gs := _get_game_state()
	if gs != null and gs.get("self_player") is Dictionary:
		return maxi(1, int(gs.self_player.get("level", 1)))
	return 1


func _get_player_sp() -> int:
	var gs := _get_game_state()
	if gs != null:
		return maxi(0, int(gs.get("skill_points")))
	return 0


func _get_learned_level(skill_id: int) -> int:
	var gs := _get_game_state()
	if gs != null and gs.has_method("get_skill_level"):
		return int(gs.get_skill_level(skill_id))
	return 0


func _get_effective_level(sk: Dictionary) -> int:
	var sid := int(sk.get("skill_id", 0))
	var lv := _get_learned_level(sid)
	if lv <= 0 and bool(sk.get("is_starter", false)):
		return 1
	return lv


func _can_allocate(sk: Dictionary) -> Dictionary:
	var sid := int(sk.get("skill_id", 0))
	var cur_lv := _get_learned_level(sid)
	var max_lv := maxi(1, int(sk.get("max_level", 1)))
	var req_lv := int(sk.get("req_level", 1))
	var tier := int(sk.get("job_tier", 1))
	var prereq_id := int(sk.get("prereq_skill_id", 0))
	var prereq_lv := int(sk.get("prereq_skill_level", 1))
	var sp_arr: Variant = sk.get("sp_cost_by_lv", [1])
	var sp_cost := 1
	if sp_arr is Array and not sp_arr.is_empty():
		sp_cost = maxi(1, int(sp_arr[mini(cur_lv, sp_arr.size() - 1)]))

	if cur_lv >= max_lv:
		return {"ok": false, "reason": "Nível máximo atingido"}
	if tier == 2:
		var gs := _get_game_state()
		var job_tier := 1
		if gs != null and gs.get("self_player") is Dictionary:
			job_tier = maxi(1, int(gs.self_player.get("job_tier", 1)))
		if job_tier < 2:
			return {"ok": false, "reason": "Requer 2ª Classe (Nv.30)"}
	if _get_player_level() < req_lv:
		return {"ok": false, "reason": "Requer Nv.%d" % req_lv}
	if cur_lv == 0 and prereq_id > 0 and _get_learned_level(prereq_id) < prereq_lv:
		var pdef := get_skill_def(prereq_id)
		var pname := str(pdef.get("name_ptbr", "#%d" % prereq_id))
		return {"ok": false, "reason": "Requer %s Nv.%d" % [pname, prereq_lv]}
	if _get_player_sp() < sp_cost:
		return {"ok": false, "reason": "SP insuficiente (%d)" % sp_cost}
	return {"ok": true, "reason": ""}


func _find_assigned_quickslot(skill_id: int) -> String:
	var assigned := get_assigned_quickslots_for_skill(skill_id)
	return assigned[0] if not assigned.is_empty() else ""


func get_assigned_quickslots_for_skill(skill_id: int) -> Array[String]:
	var result: Array[String] = []
	var gs := _get_game_state()
	if gs == null:
		return result
	for key in QUICKSLOT_KEYS:
		var b: Dictionary = {}
		if gs.has_method("get_quickslot"):
			b = gs.get_quickslot(key)
		elif gs.get("quickslots") is Dictionary:
			var raw: Variant = gs.get("quickslots").get(key, {})
			if raw is Dictionary:
				b = raw
		if str(b.get("kind", "")) == "skill" and int(b.get("id", 0)) == skill_id:
			result.append(key)
	return result


func _load_icon_tex(icon_path: String) -> Texture2D:
	if icon_path.is_empty():
		return null
	if _icon_cache.has(icon_path):
		return _icon_cache[icon_path]
	if ResourceLoader.exists(icon_path):
		var res := load(icon_path)
		if res is Texture2D:
			_icon_cache[icon_path] = res
			return res
	return null


func _mount_parchment_tree_canvas() -> void:
	var scroll := get_node_or_null("SkillScroll") as ScrollContainer
	if scroll == null:
		return
	if skill_grid != null:
		skill_grid.visible = false
	_tree_canvas = Control.new()
	_tree_canvas.name = "SkillTreeCanvas"
	_tree_canvas.custom_minimum_size = Vector2(436, 460)
	_tree_canvas.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_tree_canvas.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tree_canvas.draw.connect(_on_tree_canvas_draw)
	scroll.add_child(_tree_canvas)


func _on_tree_canvas_draw() -> void:
	if _tree_canvas == null:
		return
	var sz := _tree_canvas.size
	# Fundo estilo pergaminho clássico (paridade frame_824922)
	var bg_rect := Rect2(Vector2.ZERO, sz)
	_tree_canvas.draw_rect(bg_rect, Color(0.69, 0.48, 0.22, 1.0), true)
	# Textura sutil de pergaminho (faixas orgânicas quentes + borda marrom escura)
	for i in range(0, int(sz.y), 14):
		var tint := Color(0.76, 0.56, 0.28, 0.22) if ((i / 14) % 2 == 0) else Color(0.56, 0.36, 0.14, 0.16)
		_tree_canvas.draw_rect(Rect2(4.0, float(i), sz.x - 8.0, 10.0), tint, true)
	_tree_canvas.draw_rect(Rect2(1.0, 1.0, sz.x - 2.0, sz.y - 2.0), Color(0.28, 0.14, 0.04, 1.0), false, 3.0)

	# Setas brancas direcionais de pré-requisito conectando pai -> filho (frame_824922)
	for edge in _tree_edges:
		var p_from: Vector2 = edge["from"]
		var p_to: Vector2 = edge["to"]
		var unlocked: bool = bool(edge.get("unlocked", false))
		var line_col := Color(1.0, 0.98, 0.90, 0.98) if unlocked else Color(0.95, 0.92, 0.86, 0.85)
		var out_col := Color(0.22, 0.12, 0.04, 0.92)
		var pts := PackedVector2Array()
		if absf(p_from.x - p_to.x) < 4.0:
			pts = PackedVector2Array([p_from, p_to])
		else:
			var mid_y := p_from.y + 18.0
			if p_to.y <= p_from.y + 24.0:
				mid_y = p_from.y
			pts = PackedVector2Array([p_from, Vector2(p_from.x, mid_y), Vector2(p_to.x, mid_y), p_to])
		_tree_canvas.draw_polyline(pts, out_col, 7.0, true)
		_tree_canvas.draw_polyline(pts, line_col, 3.6, true)

		# Ponta da seta apontando para o ícone filho
		var tip := p_to
		var tri_out := PackedVector2Array([tip + Vector2(0, 3), tip + Vector2(-8, -9), tip + Vector2(8, -9)])
		var tri_in := PackedVector2Array([tip, tip + Vector2(-5.5, -7.5), tip + Vector2(5.5, -7.5)])
		_tree_canvas.draw_colored_polygon(tri_out, out_col)
		_tree_canvas.draw_colored_polygon(tri_in, line_col)


func _update_tab_visuals(class_name_ptbr: String) -> void:
	tab_basic_lbl.text = "Básico"
	tab_job1_lbl.text = class_name_ptbr
	tab_job2_lbl.text = "2ª Classe"
	if tab_job3_lbl != null:
		tab_job3_lbl.text = "3ª Classe"

	var tabs := [
		[0, tab_basic_btn, tab_basic_lbl],
		[1, tab_job1_btn, tab_job1_lbl],
		[2, tab_job2_btn, tab_job2_lbl],
	]
	if tab_job3_btn != null and tab_job3_lbl != null:
		tabs.append([3, tab_job3_btn, tab_job3_lbl])
	for item in tabs:
		var tier: int = item[0]
		var btn: TextureButton = item[1]
		var lbl: Label = item[2]
		var active := (_active_tier == tier)
		btn.texture_normal = TEX_TAB_SELECTED if active else TEX_TAB_NORMAL
		btn.texture_hover = TEX_TAB_SELECTED if active else TEX_TAB_HOVER
		btn.texture_pressed = TEX_TAB_SELECTED
		lbl.add_theme_color_override(
			"font_color",
			Color(0.24, 0.09, 0.02, 1.0) if active else Color(0.92, 0.95, 1.0, 0.94)
		)


func refresh() -> void:
	if not is_node_ready():
		return

	var class_id := _get_player_class_id()
	var gs := _get_game_state()
	var class_name_ptbr := "Espadachim"
	if gs != null and gs.has_method("get_class_name_ptbr"):
		class_name_ptbr = gs.get_class_name_ptbr(class_id)
	var sp := _get_player_sp()
	var lv := _get_player_level()

	sp_value_label.text = str(sp)
	_update_tab_visuals(class_name_ptbr)

	# Coleta skills da aba ativa filtradas pela classe do personagem (anti-P2W: estritamente ZERO 4ª Classe)
	var cat := _get_catalog()
	var list: Array[Dictionary] = []
	for sid_var in cat:
		var sk: Variant = cat[sid_var]
		if not (sk is Dictionary):
			continue
		var sk_tier := int(sk.get("job_tier", 1))
		if sk_tier >= 4:
			continue
		var sk_cid := int(sk.get("class_id", 0))
		if sk_tier != _active_tier:
			continue
		if _active_tier == 0:
			if sk_cid == 0:
				list.append(sk)
		else:
			if sk_cid == class_id:
				list.append(sk)

	list.sort_custom(func(a: Dictionary, b: Dictionary) -> bool:
		var ra := int(a.get("tree_row", 0))
		var rb := int(b.get("tree_row", 0))
		if ra != rb:
			return ra < rb
		var ca := int(a.get("tree_col", 0))
		var cb := int(b.get("tree_col", 0))
		if ca != cb:
			return ca < cb
		return int(a.get("skill_id", 0)) < int(b.get("skill_id", 0))
	)

	var learned_count := 0
	for sk in list:
		if _get_effective_level(sk) > 0:
			learned_count += 1

	var tab_hint := "Clique no ícone para evoluir (+1) · Arraste ou clique direito p/ atalho"
	if _active_tier == 2:
		tab_hint = "Árvore 2ª Classe (desbloqueio no Nv.30)"
	elif _active_tier == 3:
		tab_hint = "Árvore 3ª Classe (desbloqueio no Nv.60 · Clássico)"
	class_summary_label.text = "%s Nv.%d · %d/%d aprendidas · %s" % [
		class_name_ptbr, lv, learned_count, list.size(), tab_hint
	]

	if _tree_canvas == null:
		return
	for child in _tree_canvas.get_children():
		child.queue_free()
	_tree_edges.clear()

	# Posiciona cada nó da árvore em grade de 4 colunas × N linhas (frame_824922)
	var node_centers: Dictionary = {} # skill_id -> Vector2
	var max_row := 0
	var used_cells: Dictionary = {}
	for idx in range(list.size()):
		var sk := list[idx]
		var col := int(sk.get("tree_col", idx % 4))
		var row := int(sk.get("tree_row", idx / 4))
		# Normaliza para caber limpo em 4 colunas (0..3) sem sobrepor nós
		col = clampi(col, 0, 3)
		while used_cells.has("%d:%d" % [col, row]):
			col = (col + 1) % 4
			if col == 0:
				row += 1
		used_cells["%d:%d" % [col, row]] = true
		max_row = maxi(max_row, row)
		var cx := 64.0 + float(col) * 102.0
		var cy := 44.0 + float(row) * 92.0
		var sid := int(sk.get("skill_id", 0))
		node_centers[sid] = Vector2(cx, cy)
		var node_ctrl := _build_tree_skill_node(sk, Vector2(cx, cy))
		_tree_canvas.add_child(node_ctrl)

	# Conecta setas direcionais pai -> filho com base em prereq_skill_id
	for sk in list:
		var sid := int(sk.get("skill_id", 0))
		var pid := int(sk.get("prereq_skill_id", 0))
		if pid > 0 and node_centers.has(pid) and node_centers.has(sid):
			var p_pos: Vector2 = node_centers[pid]
			var c_pos: Vector2 = node_centers[sid]
			var unlocked := _get_learned_level(pid) >= int(sk.get("prereq_skill_level", 1))
			_tree_edges.append({
				"from": p_pos + Vector2(0.0, 34.0),
				"to": c_pos + Vector2(0.0, -30.0),
				"unlocked": unlocked,
			})

	var canvas_h := maxf(392.0, float(max_row + 1) * 92.0 + 48.0)
	_tree_canvas.custom_minimum_size = Vector2(436.0, canvas_h)
	_tree_canvas.queue_redraw()

	if _hovered_skill_id > 0 and tooltip_panel.visible:
		var hsk := get_skill_def(_hovered_skill_id)
		if not hsk.is_empty():
			_populate_tooltip(hsk)


func _build_tree_skill_node(sk: Dictionary, center_pos: Vector2) -> Control:
	var sid := int(sk.get("skill_id", 0))
	var sk_type := str(sk.get("type", "active"))
	var max_lv := maxi(1, int(sk.get("max_level", 1)))
	var learned_lv := _get_learned_level(sid)
	var eff_lv := _get_effective_level(sk)
	var alloc_info := _can_allocate(sk)
	var can_alloc := bool(alloc_info["ok"])
	var can_bind := (sk_type != "passive") and (eff_lv > 0)

	var node := _SkillCardControl.new()
	node.skill_def = sk
	node.can_drag_skill = can_bind
	node.icon_texture = _load_icon_tex(str(sk.get("icon_path", "")))
	node.custom_minimum_size = Vector2(56, 68)
	node.size = Vector2(56, 68)
	node.position = center_pos - Vector2(28.0, 28.0)
	node.mouse_filter = Control.MOUSE_FILTER_STOP
	node.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND

	# Moldura quadrada escura (dourada se aprendida ou alocável)
	var frame := Panel.new()
	frame.position = Vector2(4, 0)
	frame.size = Vector2(48, 48)
	frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var fsb := StyleBoxFlat.new()
	fsb.bg_color = Color(0.14, 0.15, 0.18, 0.98)
	fsb.border_color = Color(1.0, 0.80, 0.24, 1.0) if eff_lv > 0 else (Color(0.86, 0.92, 0.98, 0.95) if can_alloc else Color(0.28, 0.28, 0.32, 0.95))
	fsb.set_border_width_all(2)
	fsb.set_corner_radius_all(4)
	frame.add_theme_stylebox_override("panel", fsb)
	node.add_child(frame)

	var icon_rect := TextureRect.new()
	icon_rect.texture = node.icon_texture
	icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	icon_rect.position = Vector2(10, 6)
	icon_rect.size = Vector2(36, 36)
	icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if eff_lv == 0:
		icon_rect.modulate = Color(0.50, 0.50, 0.54, 0.92) if not can_alloc else Color(0.82, 0.82, 0.86, 0.98)
	node.add_child(icon_rect)

	# Badge [P] no canto inferior direito do ícone para habilidades passivas (frame_824922)
	if sk_type == "passive":
		var p_lbl := Label.new()
		p_lbl.text = "P"
		p_lbl.position = Vector2(34, 30)
		p_lbl.size = Vector2(16, 16)
		p_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		p_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		p_lbl.add_theme_font_override("font", FONT_UI_DISPLAY)
		p_lbl.add_theme_font_size_override("font_size", 11)
		p_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		p_lbl.add_theme_color_override("font_outline_color", Color(0.04, 0.04, 0.06, 1.0))
		p_lbl.add_theme_constant_override("outline_size", 3)
		p_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		node.add_child(p_lbl)

	# Contador cur/max diretamente abaixo do ícone quadrado (3/15, 0/15, 0/10)
	# Paridade 2010 (frame_2640750): destaque AMARELO brilhante com texto escuro quando SP > 0, pré-requisitos ok e nível < máx!
	var cnt_bg := PanelContainer.new()
	cnt_bg.position = Vector2(4, 49)
	cnt_bg.size = Vector2(48, 17)
	cnt_bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var csb := StyleBoxFlat.new()
	var highlight_alloc := can_alloc and learned_lv < max_lv
	csb.bg_color = Color(1.0, 0.86, 0.14, 1.0) if highlight_alloc else Color(0.18, 0.20, 0.24, 0.96)
	csb.border_color = Color(0.24, 0.16, 0.02, 1.0) if highlight_alloc else Color(0.06, 0.06, 0.08, 1.0)
	csb.set_border_width_all(1)
	csb.set_corner_radius_all(3)
	cnt_bg.add_theme_stylebox_override("panel", csb)
	node.add_child(cnt_bg)

	var cnt_lbl := Label.new()
	cnt_lbl.text = "%d/%d" % [learned_lv, max_lv]
	cnt_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	cnt_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	cnt_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	cnt_lbl.add_theme_font_size_override("font_size", 10)
	var cnt_text_col := Color(0.08, 0.08, 0.10, 1.0) if highlight_alloc else (Color(1.0, 0.92, 0.44, 1.0) if learned_lv > 0 else Color(0.88, 0.90, 0.94, 0.95))
	cnt_lbl.add_theme_color_override("font_color", cnt_text_col)
	cnt_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	cnt_bg.add_child(cnt_lbl)

	node.mouse_entered.connect(func() -> void: _show_tooltip(sk))
	node.mouse_exited.connect(func() -> void: _hide_tooltip_for(sid))
	node.gui_input.connect(func(ev: InputEvent) -> void:
		if ev is InputEventMouseButton and ev.pressed:
			var mb := ev as InputEventMouseButton
			if mb.button_index == MOUSE_BUTTON_LEFT and can_alloc:
				_on_alloc_pressed(sid)
				node.accept_event()
			elif mb.button_index == MOUSE_BUTTON_RIGHT and can_bind:
				_assign_skill_next_quickslot(sk)
				node.accept_event()
	)
	return node


func _build_skill_card(sk: Dictionary) -> Control:
	var sid := int(sk.get("skill_id", 0))
	var sk_name := str(sk.get("name_ptbr", "Habilidade"))
	var sk_type := str(sk.get("type", "active"))
	var max_lv := maxi(1, int(sk.get("max_level", 1)))
	var learned_lv := _get_learned_level(sid)
	var eff_lv := _get_effective_level(sk)
	var is_starter := bool(sk.get("is_starter", false))
	var alloc_info := _can_allocate(sk)
	var can_alloc := bool(alloc_info["ok"])
	var can_bind := (sk_type != "passive") and (eff_lv > 0)
	var assigned_keys := get_assigned_quickslots_for_skill(sid)

	var card := _SkillCardControl.new()
	card.custom_minimum_size = Vector2(212, 82)
	card.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	card.skill_def = sk
	card.can_drag_skill = can_bind
	card.icon_texture = _load_icon_tex(str(sk.get("icon_path", "")))
	card.mouse_filter = Control.MOUSE_FILTER_STOP

	var bg := TextureRect.new()
	bg.texture = TEX_CARD_BG
	bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	bg.stretch_mode = TextureRect.STRETCH_SCALE
	bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	bg.set_anchors_preset(Control.PRESET_FULL_RECT)
	bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if eff_lv == 0 and not can_alloc:
		bg.modulate = Color(0.76, 0.72, 0.68, 0.92)
	card.add_child(bg)

	# Moldura do ícone (2x HD Linear) + ícone real 32x32 Nearest
	var slot_frame := TextureRect.new()
	slot_frame.texture = TEX_SLOT_LEARNED if eff_lv > 0 else (TEX_SLOT_FRAME if can_alloc else TEX_SLOT_LOCKED)
	slot_frame.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	slot_frame.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	slot_frame.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	slot_frame.position = Vector2(7, 9)
	slot_frame.size = Vector2(44, 44)
	slot_frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	card.add_child(slot_frame)

	var icon_rect := TextureRect.new()
	icon_rect.texture = card.icon_texture
	icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	icon_rect.position = Vector2(13, 15)
	icon_rect.size = Vector2(32, 32)
	icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if eff_lv == 0:
		icon_rect.modulate = Color(0.58, 0.58, 0.62, 0.95)
	card.add_child(icon_rect)

	# Nome PT-BR
	var name_lbl := Label.new()
	name_lbl.text = sk_name
	name_lbl.position = Vector2(56, 7)
	name_lbl.size = Vector2(124, 18)
	name_lbl.clip_text = true
	name_lbl.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	name_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	name_lbl.add_theme_font_size_override("font_size", 11)
	name_lbl.add_theme_color_override("font_color", Color(0.20, 0.10, 0.03, 1.0))
	name_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	card.add_child(name_lbl)

	# Linha de tipo + nível
	var meta_lbl := Label.new()
	var type_txt := str(TYPE_LABELS_PTBR.get(sk_type, "Ativa"))
	var lv_txt := "Nv.%d/%d" % [learned_lv, max_lv]
	if learned_lv == 0 and is_starter:
		lv_txt = "Inicial (Nv.1)"
	meta_lbl.text = "%s · %s" % [type_txt, lv_txt]
	meta_lbl.position = Vector2(56, 24)
	meta_lbl.size = Vector2(124, 15)
	meta_lbl.add_theme_font_override("font", FONT_UI_REG)
	meta_lbl.add_theme_font_size_override("font_size", 10)
	var type_col: Color = TYPE_COLORS.get(sk_type, Color(0.32, 0.22, 0.12, 1.0))
	meta_lbl.add_theme_color_override("font_color", type_col.darkened(0.35))
	meta_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	card.add_child(meta_lbl)

	# Botão '+' de alocação de SP
	var plus_btn := TextureButton.new()
	plus_btn.texture_normal = TEX_PLUS_NORMAL
	plus_btn.texture_hover = TEX_PLUS_HOVER
	plus_btn.texture_pressed = TEX_PLUS_HOVER
	plus_btn.texture_disabled = TEX_PLUS_DISABLED
	plus_btn.ignore_texture_size = true
	plus_btn.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
	plus_btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	plus_btn.position = Vector2(181, 10)
	plus_btn.size = Vector2(24, 24)
	plus_btn.disabled = not can_alloc
	plus_btn.tooltip_text = "Aprender / Melhorar habilidade (+1 Nv.)" if can_alloc else str(alloc_info["reason"])
	plus_btn.pressed.connect(func() -> void: _on_alloc_pressed(sid))
	card.add_child(plus_btn)

	# Rodapé do card: barra A/S/D/F para equipar ou requisito/passiva
	if can_bind:
		var qbar := HBoxContainer.new()
		qbar.position = Vector2(56, 44)
		qbar.size = Vector2(148, 22)
		qbar.add_theme_constant_override("separation", 3)
		card.add_child(qbar)

		var qhint := Label.new()
		qhint.text = "Atalho:"
		qhint.add_theme_font_override("font", FONT_UI_REG)
		qhint.add_theme_font_size_override("font_size", 9)
		qhint.add_theme_color_override("font_color", Color(0.36, 0.22, 0.08, 0.92))
		qhint.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		qbar.add_child(qhint)

		for key in QUICKSLOT_KEYS:
			var qb := Button.new()
			qb.text = key
			qb.custom_minimum_size = Vector2(23, 20)
			qb.focus_mode = Control.FOCUS_NONE
			qb.add_theme_font_override("font", FONT_UI_BOLD)
			qb.add_theme_font_size_override("font_size", 10)
			var is_assigned := assigned_keys.has(key)
			qb.add_theme_stylebox_override("normal", _qs_btn_active_style if is_assigned else _qs_btn_normal_style)
			qb.add_theme_stylebox_override("hover", _qs_btn_active_style if is_assigned else _qs_btn_hover_style)
			qb.add_theme_stylebox_override("pressed", _qs_btn_active_style)
			qb.add_theme_color_override("font_color", Color(0.18, 0.06, 0.02, 1.0) if is_assigned else Color(0.95, 0.92, 0.84, 1.0))
			qb.tooltip_text = "Desvincular do atalho %s (clique novamente)" % key if is_assigned else "Equipar no atalho %s" % key
			qb.pressed.connect(func() -> void: _toggle_skill_quickslot(sk, key))
			qbar.add_child(qb)
	else:
		var status_lbl := Label.new()
		status_lbl.position = Vector2(56, 45)
		status_lbl.size = Vector2(148, 26)
		status_lbl.clip_text = true
		status_lbl.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
		status_lbl.add_theme_font_override("font", FONT_UI_REG)
		status_lbl.add_theme_font_size_override("font_size", 9)
		if sk_type == "passive":
			status_lbl.text = "Efeito passivo permanente" if eff_lv > 0 else str(alloc_info["reason"])
			status_lbl.add_theme_color_override("font_color", Color(0.16, 0.44, 0.20, 1.0) if eff_lv > 0 else Color(0.54, 0.26, 0.14, 0.95))
		else:
			status_lbl.text = str(alloc_info["reason"]) if not str(alloc_info["reason"]).is_empty() else "Clique '+' para aprender"
			status_lbl.add_theme_color_override("font_color", Color(0.56, 0.18, 0.12, 0.95) if not can_alloc else Color(0.24, 0.42, 0.14, 1.0))
		status_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		card.add_child(status_lbl)

	# Hover para tooltip + clique direito para atalho rápido automático
	card.mouse_entered.connect(func() -> void: _show_tooltip(sk))
	card.mouse_exited.connect(func() -> void: _hide_tooltip_for(sid))
	card.gui_input.connect(func(ev: InputEvent) -> void:
		if ev is InputEventMouseButton:
			var mb := ev as InputEventMouseButton
			if mb.pressed and mb.button_index == MOUSE_BUTTON_RIGHT and can_bind:
				_assign_skill_next_quickslot(sk)
	)

	return card


func _on_alloc_pressed(skill_id: int) -> void:
	_play_sfx("ui_click")
	skill_alloc_requested.emit(skill_id)
	var nc := _get_network_client()
	if nc != null and nc.has_method("send_player_alloc_skill"):
		nc.send_player_alloc_skill(skill_id)


func _toggle_skill_quickslot(sk: Dictionary, slot_key: String) -> void:
	var sid := int(sk.get("skill_id", 0))
	if sid <= 0:
		return
	var key := slot_key.to_upper()
	if get_assigned_quickslots_for_skill(sid).has(key):
		_clear_skill_quickslot(sid, key)
	else:
		_assign_skill_to_quickslot(sk, key)


func _clear_skill_quickslot(skill_id: int, slot_key: String) -> void:
	var key := slot_key.to_upper()
	_play_sfx("ui_click")
	var gs := _get_game_state()
	if gs != null and gs.has_method("clear_quickslot"):
		gs.clear_quickslot(key)
	quickslot_cleared.emit(key, skill_id)
	quickslot_assign_requested.emit(key, {})
	refresh()


func _assign_skill_to_quickslot(sk: Dictionary, slot_key: String) -> void:
	var sid := int(sk.get("skill_id", 0))
	if sid <= 0:
		return
	var key := slot_key.to_upper()
	var binding := {
		"kind": "skill",
		"id": sid,
		"container": 0,
		"slot": 0,
		"label": str(sk.get("name_ptbr", "Skill")),
		"icon_path": str(sk.get("icon_path", "")),
	}
	_play_sfx("ui_click")
	var gs := _get_game_state()
	if gs != null and gs.has_method("set_quickslot"):
		gs.set_quickslot(key, binding)
	quickslot_assign_requested.emit(key, binding)
	refresh()


func _assign_skill_next_quickslot(sk: Dictionary) -> void:
	var sid := int(sk.get("skill_id", 0))
	var current := _find_assigned_quickslot(sid)
	var gs := _get_game_state()
	if not current.is_empty():
		var idx := QUICKSLOT_KEYS.find(current)
		var next_key := QUICKSLOT_KEYS[(idx + 1) % QUICKSLOT_KEYS.size()]
		if gs != null and gs.has_method("clear_quickslot"):
			gs.clear_quickslot(current)
		_assign_skill_to_quickslot(sk, next_key)
		return
	# Primeiro slot livre A..F, senão A
	if gs != null and gs.has_method("get_quickslot"):
		for key in QUICKSLOT_KEYS:
			var b: Dictionary = gs.get_quickslot(key)
			if b.is_empty() or str(b.get("kind", "")).is_empty():
				_assign_skill_to_quickslot(sk, key)
				return
	_assign_skill_to_quickslot(sk, "A")


func _show_tooltip(sk: Dictionary) -> void:
	_hovered_skill_id = int(sk.get("skill_id", 0))
	_populate_tooltip(sk)
	tooltip_panel.visible = true
	_position_tooltip(get_viewport().get_mouse_position())


func _hide_tooltip_for(skill_id: int) -> void:
	if _hovered_skill_id == skill_id:
		_hovered_skill_id = 0
		tooltip_panel.visible = false


func _populate_tooltip(sk: Dictionary) -> void:
	var sid := int(sk.get("skill_id", 0))
	var sk_name := str(sk.get("name_ptbr", "Habilidade"))
	var sk_type := str(sk.get("type", "active"))
	var max_lv := maxi(1, int(sk.get("max_level", 1)))
	var learned_lv := _get_learned_level(sid)
	var eff_lv := _get_effective_level(sk)
	var show_lv := maxi(1, eff_lv)
	var idx := mini(show_lv - 1, max_lv - 1)

	tt_icon.texture = _load_icon_tex(str(sk.get("icon_path", "")))
	tt_title.text = sk_name
	tt_type.text = "%s · %s" % [str(TYPE_LABELS_PTBR.get(sk_type, "Ativa")), str(sk.get("job_name_ptbr", ""))]
	tt_type.add_theme_color_override("font_color", TYPE_COLORS.get(sk_type, Color(0.95, 0.80, 0.40, 1.0)))
	if learned_lv == 0 and bool(sk.get("is_starter", false)):
		tt_level.text = "Inicial (Nv.1/%d)" % max_lv
	else:
		tt_level.text = "Nv. %d / %d" % [learned_lv, max_lv]

	var mp_arr: Variant = sk.get("mp_cost_by_lv", [0])
	var mp_cost := int(mp_arr[mini(idx, mp_arr.size() - 1)]) if (mp_arr is Array and not mp_arr.is_empty()) else 0
	var cd_arr: Variant = sk.get("cooldown_ms_by_lv", [int(sk.get("cooldown_ms", 0))])
	var cd_ms := int(cd_arr[mini(idx, cd_arr.size() - 1)]) if (cd_arr is Array and not cd_arr.is_empty()) else 0
	var dur_arr: Variant = sk.get("duration_ms_by_lv", [int(sk.get("duration_ms", 0))])
	var dur_ms := int(dur_arr[mini(idx, dur_arr.size() - 1)]) if (dur_arr is Array and not dur_arr.is_empty()) else 0
	var dmg_arr: Variant = sk.get("damage_mult_by_lv", [0.0])
	var dmg_mult := float(dmg_arr[mini(idx, dmg_arr.size() - 1)]) if (dmg_arr is Array and not dmg_arr.is_empty()) else 0.0

	var lines: Array[String] = []
	if sk_type != "passive":
		lines.append("[color=#7ecbff]Custo PM:[/color] %d   [color=#ffd97a]Recarga:[/color] %.1fs" % [mp_cost, float(cd_ms) / 1000.0])
	if sk_type == "active" and dmg_mult > 0.0:
		var max_t := maxi(1, int(sk.get("max_targets", 1)))
		var range_px := int(sk.get("range_px", 120))
		var target_txt := "1 alvo" if max_t == 1 else "até %d alvos" % max_t
		lines.append("[color=#ff9c6e]Dano:[/color] %d%% (%s · %d px)" % [int(round(dmg_mult * 100.0)), target_txt, range_px])
	if dur_ms > 0:
		lines.append("[color=#8cf5a2]Duração:[/color] %ds" % int(round(float(dur_ms) / 1000.0)))

	var req_lv := int(sk.get("req_level", 1))
	var lv_ok := _get_player_level() >= req_lv
	var req_color := "#8cf5a2" if lv_ok else "#ff7b7b"
	lines.append("[color=%s]Requisito: Nível %d[/color]" % [req_color, req_lv])

	var prereq_id := int(sk.get("prereq_skill_id", 0))
	if prereq_id > 0:
		var prereq_lv := int(sk.get("prereq_skill_level", 1))
		var pdef := get_skill_def(prereq_id)
		var pname := str(pdef.get("name_ptbr", "#%d" % prereq_id))
		var pok := _get_learned_level(prereq_id) >= prereq_lv
		lines.append("[color=%s]Pré-requisito: %s Nv.%d[/color]" % ["#8cf5a2" if pok else "#ff7b7b", pname, prereq_lv])

	tt_stats.text = "\n".join(lines)
	tt_desc.text = str(sk.get("description_ptbr", ""))

	if sk_type == "passive":
		tt_hint.text = "Habilidade passiva: efeito aplicado automaticamente."
	elif eff_lv > 0:
		tt_hint.text = "Clique em A/S/D/F, clique direito ou arraste para equipar no atalho."
	else:
		tt_hint.text = "Clique em '+' para aprender usando Pontos de Habilidade (SP)."


func _position_tooltip(mouse_pos: Vector2) -> void:
	var vp := get_viewport_rect().size
	var tsize := tooltip_panel.size
	var pos := mouse_pos + Vector2(18.0, 14.0)
	if pos.x + tsize.x > vp.x - 8.0:
		pos.x = mouse_pos.x - tsize.x - 14.0
	if pos.y + tsize.y > vp.y - 8.0:
		pos.y = vp.y - tsize.y - 8.0
	pos.x = clampf(pos.x, 8.0, maxf(8.0, vp.x - tsize.x - 8.0))
	pos.y = clampf(pos.y, 8.0, maxf(8.0, vp.y - tsize.y - 8.0))
	tooltip_panel.global_position = pos


## Subcontrole interno de card com suporte a arrastar habilidade (drag-and-drop) para quickslots.
class _SkillCardControl extends Control:
	var skill_def: Dictionary = {}
	var can_drag_skill: bool = false
	var icon_texture: Texture2D = null

	func _get_drag_data(_at_position: Vector2) -> Variant:
		if not can_drag_skill or skill_def.is_empty():
			return null
		var preview := TextureRect.new()
		preview.texture = icon_texture
		preview.custom_minimum_size = Vector2(36, 36)
		preview.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		preview.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		set_drag_preview(preview)
		return {
			"kind": "skill",
			"id": int(skill_def.get("skill_id", 0)),
			"container": 0,
			"slot": 0,
			"label": str(skill_def.get("name_ptbr", "Skill")),
			"icon_path": str(skill_def.get("icon_path", "")),
		}

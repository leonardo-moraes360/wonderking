class_name QuestWindow
extends Control

## Janela Completa de Missões ([Q] / botão "Missões" no dock) — paridade Wonder King 2010 (frame_2181166 / frame_2218175).
## - Distinta do rastreador compacto lateral ("Minhas Missões / Nova Missão").
## - Abas superiores: "Missões" (laranja) | "Temporárias" (cinza).
## - Sub-abas: "Em andamento" | "Disponíveis" | "Concluídas".
## - Lista rolável de 6 linhas (► Nv.<N> <Título>, verde se pronta para entrega + botão "Abandonar" enviando `quest.abandon`).
## - Caixa de lore/objetivos + faixa inferior de recompensas (ZED, EXP, PH + 7 slots de itens).

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const VISIBLE_LIST_ROWS := 6
const REWARD_SLOT_COUNT := 7

var _top_tab: String = "mission"     # "mission" | "part_time"
var _sub_tab: String = "in_progress" # "in_progress" | "available" | "completed"
var _scroll_offset: int = 0
var _entries: Array[Dictionary] = []
var _selected_index: int = 0
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO

var _tab_mission_btn: Button = null
var _tab_parttime_btn: Button = null
var _sub_inprog_btn: Button = null
var _sub_avail_btn: Button = null
var _sub_comp_btn: Button = null
var _row_widgets: Array[Dictionary] = []
var _desc_scroll: ScrollContainer = null
var _desc_label: Label = null
var _zed_val_lbl: Label = null
var _exp_val_lbl: Label = null
var _sp_val_lbl: Label = null
var _reward_slots: Array[Dictionary] = []
var _confirm_overlay: Panel = null
var _confirm_label: Label = null
var _pending_abandon_qid: int = 0


func _ready() -> void:
	visible = false
	custom_minimum_size = Vector2(448, 428)
	size = Vector2(448, 428)
	position = Vector2(288, 138)
	mouse_filter = Control.MOUSE_FILTER_STOP
	_build_ui()
	if not GameState.quests_updated.is_connected(refresh_all):
		GameState.quests_updated.connect(refresh_all)
	if not GameState.state_updated.is_connected(refresh_all):
		GameState.state_updated.connect(refresh_all)
	refresh_all()


func _exit_tree() -> void:
	if GameState.quests_updated.is_connected(refresh_all):
		GameState.quests_updated.disconnect(refresh_all)
	if GameState.state_updated.is_connected(refresh_all):
		GameState.state_updated.disconnect(refresh_all)


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()
	_row_widgets.clear()
	_reward_slots.clear()

	# Moldura externa branca/marfim clássica (frame_2181166)
	var outer := Panel.new()
	outer.position = Vector2(0, 0)
	outer.size = Vector2(448, 428)
	var osb := StyleBoxFlat.new()
	osb.bg_color = Color(0.96, 0.96, 0.97, 0.98)
	osb.border_color = Color(0.18, 0.16, 0.16, 1.0)
	osb.set_border_width_all(2)
	osb.set_corner_radius_all(10)
	osb.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	osb.shadow_size = 8
	outer.add_theme_stylebox_override("panel", osb)
	add_child(outer)

	# Barra superior arrastável
	var drag_bar := Control.new()
	drag_bar.position = Vector2(0, 0)
	drag_bar.size = Vector2(414, 34)
	drag_bar.mouse_default_cursor_shape = Control.CURSOR_MOVE
	drag_bar.gui_input.connect(_on_header_gui_input)
	outer.add_child(drag_bar)

	# Abas superiores: Missões (laranja) | Temporárias (cinza)
	_tab_mission_btn = Button.new()
	_tab_mission_btn.text = "Missões"
	_tab_mission_btn.position = Vector2(10, 4)
	_tab_mission_btn.size = Vector2(114, 28)
	_tab_mission_btn.focus_mode = Control.FOCUS_NONE
	_tab_mission_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_tab_mission_btn.add_theme_font_override("font", FONT_UI_DISP)
	_tab_mission_btn.add_theme_font_size_override("font_size", 13)
	_tab_mission_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_top_tab = "mission"
		_scroll_offset = 0
		_selected_index = 0
		refresh_all()
	)
	outer.add_child(_tab_mission_btn)

	_tab_parttime_btn = Button.new()
	_tab_parttime_btn.text = "Temporárias"
	_tab_parttime_btn.position = Vector2(128, 6)
	_tab_parttime_btn.size = Vector2(108, 26)
	_tab_parttime_btn.focus_mode = Control.FOCUS_NONE
	_tab_parttime_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_tab_parttime_btn.add_theme_font_override("font", FONT_UI_BOLD)
	_tab_parttime_btn.add_theme_font_size_override("font_size", 12)
	_tab_parttime_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_top_tab = "part_time"
		_scroll_offset = 0
		_selected_index = 0
		refresh_all()
	)
	outer.add_child(_tab_parttime_btn)

	# Botão X circular laranja
	var close_btn := Button.new()
	close_btn.name = "CloseButton"
	close_btn.text = "✕"
	close_btn.position = Vector2(416, 6)
	close_btn.size = Vector2(24, 24)
	close_btn.focus_mode = Control.FOCUS_NONE
	close_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_btn.add_theme_font_override("font", FONT_UI_BOLD)
	close_btn.add_theme_font_size_override("font_size", 11)
	close_btn.add_theme_color_override("font_color", Color.WHITE)
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.95, 0.50, 0.10, 1.0)
	csb.border_color = Color(0.45, 0.18, 0.02, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(12)
	var csb_h := csb.duplicate()
	csb_h.bg_color = Color(1.0, 0.62, 0.18, 1.0)
	close_btn.add_theme_stylebox_override("normal", csb)
	close_btn.add_theme_stylebox_override("hover", csb_h)
	close_btn.add_theme_stylebox_override("pressed", csb_h)
	close_btn.pressed.connect(close_window)
	outer.add_child(close_btn)

	# Corpo interno com borda amadeirada e fundo cinza-grafite (frame_2181166)
	var inner := Panel.new()
	inner.position = Vector2(8, 36)
	inner.size = Vector2(432, 384)
	var isb := StyleBoxFlat.new()
	isb.bg_color = Color(0.26, 0.27, 0.30, 1.0)
	isb.border_color = Color(0.48, 0.26, 0.09, 1.0)
	isb.set_border_width_all(4)
	isb.set_corner_radius_all(8)
	inner.add_theme_stylebox_override("panel", isb)
	outer.add_child(inner)

	# Sub-abas: Em andamento | Disponíveis | Concluídas
	var sub_row := HBoxContainer.new()
	sub_row.position = Vector2(8, 8)
	sub_row.size = Vector2(288, 24)
	sub_row.add_theme_constant_override("separation", 3)
	inner.add_child(sub_row)

	_sub_inprog_btn = _make_sub_tab_btn("Em andamento", "in_progress")
	_sub_avail_btn = _make_sub_tab_btn("Disponíveis", "available")
	_sub_comp_btn = _make_sub_tab_btn("Concluídas", "completed")
	sub_row.add_child(_sub_inprog_btn)
	sub_row.add_child(_sub_avail_btn)
	sub_row.add_child(_sub_comp_btn)

	# Lista de 6 linhas brancas arredondadas + barra de rolagem à direita
	var list_holder := VBoxContainer.new()
	list_holder.position = Vector2(8, 36)
	list_holder.size = Vector2(394, 144)
	list_holder.add_theme_constant_override("separation", 4)
	inner.add_child(list_holder)

	for i in range(VISIBLE_LIST_ROWS):
		var row_panel := PanelContainer.new()
		row_panel.custom_minimum_size = Vector2(394, 20)
		row_panel.mouse_filter = Control.MOUSE_FILTER_STOP
		row_panel.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND

		var rh := HBoxContainer.new()
		rh.add_theme_constant_override("separation", 6)
		row_panel.add_child(rh)

		var badge := Label.new()
		badge.text = "►"
		badge.custom_minimum_size = Vector2(16, 16)
		badge.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		badge.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		badge.add_theme_font_override("font", FONT_UI_BOLD)
		badge.add_theme_font_size_override("font_size", 10)
		badge.add_theme_color_override("font_color", Color(0.96, 0.56, 0.08, 1.0))
		badge.mouse_filter = Control.MOUSE_FILTER_IGNORE
		rh.add_child(badge)

		var title_btn := Button.new()
		title_btn.flat = true
		title_btn.alignment = HORIZONTAL_ALIGNMENT_LEFT
		title_btn.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		title_btn.focus_mode = Control.FOCUS_NONE
		title_btn.clip_text = true
		title_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		title_btn.add_theme_font_override("font", FONT_UI_BOLD)
		title_btn.add_theme_font_size_override("font_size", 10)
		var cap_row := i
		title_btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_select_visible_row(cap_row)
		)
		rh.add_child(title_btn)

		var abandon_btn := Button.new()
		abandon_btn.text = "Abandonar"
		abandon_btn.visible = false
		abandon_btn.custom_minimum_size = Vector2(68, 16)
		abandon_btn.focus_mode = Control.FOCUS_NONE
		abandon_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		abandon_btn.add_theme_font_override("font", FONT_UI_BOLD)
		abandon_btn.add_theme_font_size_override("font_size", 9)
		abandon_btn.add_theme_color_override("font_color", Color.WHITE)
		var asb := StyleBoxFlat.new()
		asb.bg_color = Color(0.14, 0.14, 0.16, 1.0)
		asb.border_color = Color(0.70, 0.72, 0.76, 0.90)
		asb.set_border_width_all(1)
		asb.set_corner_radius_all(8)
		var asb_h := asb.duplicate()
		asb_h.bg_color = Color(0.72, 0.18, 0.14, 1.0)
		abandon_btn.add_theme_stylebox_override("normal", asb)
		abandon_btn.add_theme_stylebox_override("hover", asb_h)
		abandon_btn.add_theme_stylebox_override("pressed", asb_h)
		abandon_btn.pressed.connect(func() -> void:
			_on_row_abandon_pressed(cap_row)
		)
		rh.add_child(abandon_btn)

		list_holder.add_child(row_panel)
		_row_widgets.append({
			"panel": row_panel,
			"title_btn": title_btn,
			"abandon_btn": abandon_btn,
			"badge": badge,
		})

	# Botões de rolagem ▲ / ▼ da lista
	var list_up := _make_scroll_btn("▲", Vector2(406, 36))
	list_up.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_scroll_offset = maxi(0, _scroll_offset - 1)
		_render_rows()
	)
	inner.add_child(list_up)

	var list_dn := _make_scroll_btn("▼", Vector2(406, 162))
	list_dn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		var max_off := maxi(0, _entries.size() - VISIBLE_LIST_ROWS)
		_scroll_offset = mini(max_off, _scroll_offset + 1)
		_render_rows()
	)
	inner.add_child(list_dn)

	# Caixa branca central de descrição/objetivos
	var desc_box := PanelContainer.new()
	desc_box.position = Vector2(8, 186)
	desc_box.size = Vector2(394, 114)
	var dsb := StyleBoxFlat.new()
	dsb.bg_color = Color(0.99, 0.99, 1.0, 1.0)
	dsb.border_color = Color(0.14, 0.14, 0.18, 1.0)
	dsb.set_border_width_all(1)
	dsb.set_corner_radius_all(6)
	dsb.content_margin_left = 10.0
	dsb.content_margin_right = 10.0
	dsb.content_margin_top = 8.0
	dsb.content_margin_bottom = 8.0
	desc_box.add_theme_stylebox_override("panel", dsb)
	inner.add_child(desc_box)

	_desc_scroll = ScrollContainer.new()
	_desc_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	desc_box.add_child(_desc_scroll)

	_desc_label = Label.new()
	_desc_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_desc_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_desc_label.add_theme_font_override("font", FONT_UI_REG)
	_desc_label.add_theme_font_size_override("font_size", 11)
	_desc_label.add_theme_color_override("font_color", Color(0.10, 0.10, 0.14, 1.0))
	_desc_scroll.add_child(_desc_label)

	var desc_up := _make_scroll_btn("▲", Vector2(406, 188))
	desc_up.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		if _desc_scroll != null:
			_desc_scroll.scroll_vertical = maxi(0, _desc_scroll.scroll_vertical - 24)
	)
	inner.add_child(desc_up)

	var desc_dn := _make_scroll_btn("▼", Vector2(406, 282))
	desc_dn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		if _desc_scroll != null:
			_desc_scroll.scroll_vertical += 24
	)
	inner.add_child(desc_dn)

	# Faixa de recompensas: pílulas laranjas ZED, EXP, PH
	var pills_row := HBoxContainer.new()
	pills_row.position = Vector2(8, 306)
	pills_row.size = Vector2(416, 22)
	pills_row.add_theme_constant_override("separation", 6)
	inner.add_child(pills_row)

	_zed_val_lbl = _add_reward_pill(pills_row, "ZED")
	_exp_val_lbl = _add_reward_pill(pills_row, "EXP")
	_sp_val_lbl = _add_reward_pill(pills_row, "PH")

	# 7 slots escuros de itens de recompensa (frame_2181166)
	var slots_row := HBoxContainer.new()
	slots_row.position = Vector2(12, 333)
	slots_row.size = Vector2(408, 42)
	slots_row.alignment = BoxContainer.ALIGNMENT_CENTER
	slots_row.add_theme_constant_override("separation", 8)
	inner.add_child(slots_row)

	for _s in range(REWARD_SLOT_COUNT):
		var slot := Panel.new()
		slot.custom_minimum_size = Vector2(46, 40)
		var ssb := StyleBoxFlat.new()
		ssb.bg_color = Color(0.11, 0.12, 0.15, 0.98)
		ssb.border_color = Color(0.42, 0.44, 0.48, 0.90)
		ssb.set_border_width_all(1)
		ssb.set_corner_radius_all(6)
		slot.add_theme_stylebox_override("panel", ssb)

		var ic := TextureRect.new()
		ic.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		ic.position = Vector2(7, 4)
		ic.size = Vector2(32, 32)
		ic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		ic.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		slot.add_child(ic)

		var ql := Label.new()
		ql.position = Vector2(20, 24)
		ql.size = Vector2(22, 14)
		ql.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		ql.add_theme_font_override("font", FONT_UI_BOLD)
		ql.add_theme_font_size_override("font_size", 9)
		ql.add_theme_color_override("font_color", Color.WHITE)
		ql.add_theme_color_override("font_outline_color", Color.BLACK)
		ql.add_theme_constant_override("outline_size", 2)
		slot.add_child(ql)

		slots_row.add_child(slot)
		_reward_slots.append({"panel": slot, "icon": ic, "qty": ql})

	# Sobreposição de confirmação segura para "Abandonar" missão
	_confirm_overlay = Panel.new()
	_confirm_overlay.visible = false
	_confirm_overlay.position = Vector2(64, 140)
	_confirm_overlay.size = Vector2(320, 126)
	var cosb := StyleBoxFlat.new()
	cosb.bg_color = Color(0.12, 0.13, 0.17, 0.97)
	cosb.border_color = Color(0.96, 0.56, 0.12, 1.0)
	cosb.set_border_width_all(2)
	cosb.set_corner_radius_all(8)
	_confirm_overlay.add_theme_stylebox_override("panel", cosb)
	outer.add_child(_confirm_overlay)

	var cv := VBoxContainer.new()
	cv.position = Vector2(14, 14)
	cv.size = Vector2(292, 98)
	cv.add_theme_constant_override("separation", 12)
	_confirm_overlay.add_child(cv)

	_confirm_label = Label.new()
	_confirm_label.text = "Deseja abandonar esta missão?"
	_confirm_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_confirm_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_confirm_label.size_flags_vertical = Control.SIZE_EXPAND_FILL
	_confirm_label.add_theme_font_override("font", FONT_UI_BOLD)
	_confirm_label.add_theme_font_size_override("font_size", 11)
	_confirm_label.add_theme_color_override("font_color", Color.WHITE)
	cv.add_child(_confirm_label)

	var cbtns := HBoxContainer.new()
	cbtns.alignment = BoxContainer.ALIGNMENT_CENTER
	cbtns.add_theme_constant_override("separation", 18)
	cv.add_child(cbtns)

	var yes_btn := Button.new()
	yes_btn.text = "Abandonar"
	yes_btn.custom_minimum_size = Vector2(96, 26)
	yes_btn.focus_mode = Control.FOCUS_NONE
	yes_btn.pressed.connect(_confirm_abandon)
	cbtns.add_child(yes_btn)

	var no_btn := Button.new()
	no_btn.text = "Cancelar"
	no_btn.custom_minimum_size = Vector2(96, 26)
	no_btn.focus_mode = Control.FOCUS_NONE
	no_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_pending_abandon_qid = 0
		_confirm_overlay.visible = false
	)
	cbtns.add_child(no_btn)


func _make_sub_tab_btn(lbl: String, key: String) -> Button:
	var b := Button.new()
	b.text = lbl
	b.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	b.focus_mode = Control.FOCUS_NONE
	b.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	b.add_theme_font_override("font", FONT_UI_BOLD)
	b.add_theme_font_size_override("font_size", 10)
	b.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_sub_tab = key
		_scroll_offset = 0
		_selected_index = 0
		refresh_all()
	)
	return b


func _make_scroll_btn(glyph: String, pos: Vector2) -> Button:
	var b := Button.new()
	b.text = glyph
	b.position = pos
	b.size = Vector2(18, 18)
	b.focus_mode = Control.FOCUS_NONE
	b.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	b.add_theme_font_override("font", FONT_UI_BOLD)
	b.add_theme_font_size_override("font_size", 8)
	b.add_theme_color_override("font_color", Color(1.0, 0.86, 0.24, 1.0))
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.14, 0.15, 0.18, 1.0)
	sb.border_color = Color(0.74, 0.76, 0.80, 0.92)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(9)
	b.add_theme_stylebox_override("normal", sb)
	b.add_theme_stylebox_override("hover", sb)
	b.add_theme_stylebox_override("pressed", sb)
	return b


func _add_reward_pill(parent: HBoxContainer, tag: String) -> Label:
	var pill := PanelContainer.new()
	pill.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	var psb := StyleBoxFlat.new()
	psb.bg_color = Color(0.98, 0.68, 0.12, 1.0)
	psb.border_color = Color(0.24, 0.14, 0.02, 1.0)
	psb.set_border_width_all(1)
	psb.set_corner_radius_all(10)
	psb.content_margin_left = 4.0
	psb.content_margin_right = 8.0
	pill.add_theme_stylebox_override("panel", psb)
	parent.add_child(pill)

	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 6)
	pill.add_child(h)

	var tag_bg := PanelContainer.new()
	var tsb := StyleBoxFlat.new()
	tsb.bg_color = Color(0.14, 0.14, 0.16, 1.0)
	tsb.set_corner_radius_all(8)
	tsb.content_margin_left = 7.0
	tsb.content_margin_right = 7.0
	tag_bg.add_theme_stylebox_override("panel", tsb)
	var tlbl := Label.new()
	tlbl.text = tag
	tlbl.add_theme_font_override("font", FONT_UI_BOLD)
	tlbl.add_theme_font_size_override("font_size", 9)
	tlbl.add_theme_color_override("font_color", Color(1.0, 0.80, 0.24, 1.0))
	tag_bg.add_child(tlbl)
	h.add_child(tag_bg)

	var vlbl := Label.new()
	vlbl.text = "—"
	vlbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	vlbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	vlbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	vlbl.add_theme_font_override("font", FONT_UI_BOLD)
	vlbl.add_theme_font_size_override("font_size", 10)
	vlbl.add_theme_color_override("font_color", Color(0.12, 0.08, 0.02, 1.0))
	h.add_child(vlbl)
	return vlbl


func refresh_all() -> void:
	_update_tab_styles()
	_rebuild_entries()
	_render_rows()
	_render_selected_detail()


func _update_tab_styles() -> void:
	var on_top := StyleBoxFlat.new()
	on_top.bg_color = Color(0.98, 0.66, 0.14, 1.0)
	on_top.border_color = Color(0.56, 0.30, 0.04, 1.0)
	on_top.set_border_width_all(2)
	on_top.corner_radius_top_left = 8
	on_top.corner_radius_top_right = 8
	var off_top := StyleBoxFlat.new()
	off_top.bg_color = Color(0.74, 0.75, 0.78, 1.0)
	off_top.border_color = Color(0.52, 0.54, 0.58, 1.0)
	off_top.set_border_width_all(1)
	off_top.corner_radius_top_left = 8
	off_top.corner_radius_top_right = 8

	if _tab_mission_btn != null:
		var m_act := _top_tab == "mission"
		_tab_mission_btn.add_theme_stylebox_override("normal", on_top if m_act else off_top)
		_tab_mission_btn.add_theme_stylebox_override("hover", on_top if m_act else off_top)
		_tab_mission_btn.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0) if m_act else Color(0.32, 0.34, 0.38, 1.0))
	if _tab_parttime_btn != null:
		var p_act := _top_tab == "part_time"
		_tab_parttime_btn.add_theme_stylebox_override("normal", on_top if p_act else off_top)
		_tab_parttime_btn.add_theme_stylebox_override("hover", on_top if p_act else off_top)
		_tab_parttime_btn.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0) if p_act else Color(0.32, 0.34, 0.38, 1.0))

	var subs := {
		"in_progress": _sub_inprog_btn,
		"available": _sub_avail_btn,
		"completed": _sub_comp_btn,
	}
	for k in subs:
		var b: Button = subs[k]
		if b == null:
			continue
		var act := (_sub_tab == str(k))
		var ssb := StyleBoxFlat.new()
		ssb.bg_color = Color(0.52, 0.44, 0.28, 1.0) if act else Color(0.16, 0.17, 0.20, 1.0)
		ssb.border_color = Color(0.96, 0.72, 0.24, 1.0) if act else Color(0.38, 0.40, 0.44, 1.0)
		ssb.set_border_width_all(1)
		ssb.corner_radius_top_left = 5
		ssb.corner_radius_top_right = 5
		b.add_theme_stylebox_override("normal", ssb)
		b.add_theme_stylebox_override("hover", ssb)
		b.add_theme_color_override("font_color", Color(1.0, 0.88, 0.30, 1.0) if act else Color(0.88, 0.90, 0.94, 0.92))


func _rebuild_entries() -> void:
	_entries.clear()
	if _top_tab == "part_time":
		# Temporárias (Part Time) — preservado como aba fiel sem conteúdo P2W
		return

	if _sub_tab == "in_progress":
		var ids := GameState.quests_state.keys()
		ids.sort()
		for qid_v in ids:
			var q: Dictionary = GameState.quests_state[qid_v]
			var st := str(q.get("status", "active"))
			if st == "completed":
				continue
			var qid := int(qid_v)
			var qdef: Dictionary = GameState.quests_by_id.get(qid, {})
			var prog := int(q.get("progress", 0))
			var req := maxi(1, int(q.get("required", 1)))
			var ready := (st == "ready") or (prog >= req)
			var objs_v: Variant = q.get("objectives", [])
			if objs_v is Array and not (objs_v as Array).is_empty():
				ready = true
				for ov in (objs_v as Array):
					if ov is Dictionary:
						var od: Dictionary = ov
						if int(od.get("current", od.get("progress", 0))) < maxi(1, int(od.get("required", 1))):
							ready = false
							break
			_entries.append({
				"quest_id": qid,
				"level": maxi(1, int(q.get("level", qdef.get("level", 1)))),
				"name": str(q.get("name", qdef.get("name_ptbr", "Missão #%d" % qid))),
				"summary": str(q.get("summary", qdef.get("summary_ptbr", qdef.get("summary", "")))),
				"objectives": objs_v if objs_v is Array else [],
				"progress": prog,
				"required": req,
				"target_name": str(q.get("target_name", "")),
				"ready": ready,
				"can_abandon": true,
				"rewards": q.get("rewards", qdef.get("rewards", {})),
				"reward_zed": int(q.get("reward_zed", 0)),
				"reward_exp": int(q.get("reward_exp", 0)),
			})
	elif _sub_tab == "completed":
		var ids := GameState.quests_state.keys()
		ids.sort()
		for qid_v in ids:
			var q: Dictionary = GameState.quests_state[qid_v]
			if str(q.get("status", "")) != "completed":
				continue
			var qid := int(qid_v)
			var qdef: Dictionary = GameState.quests_by_id.get(qid, {})
			_entries.append({
				"quest_id": qid,
				"level": maxi(1, int(q.get("level", qdef.get("level", 1)))),
				"name": str(q.get("name", qdef.get("name_ptbr", "Missão #%d" % qid))),
				"summary": str(q.get("summary", qdef.get("summary_ptbr", "Missão concluída."))),
				"objectives": [],
				"progress": 1,
				"required": 1,
				"target_name": "",
				"ready": false,
				"can_abandon": false,
				"rewards": q.get("rewards", qdef.get("rewards", {})),
				"reward_zed": int(q.get("reward_zed", 0)),
				"reward_exp": int(q.get("reward_exp", 0)),
			})
	elif _sub_tab == "available":
		var qids := GameState.quests_by_id.keys()
		qids.sort()
		for qid_v in qids:
			var qid := int(qid_v)
			if GameState.quests_state.has(qid):
				continue
			var qdef: Dictionary = GameState.quests_by_id[qid_v]
			_entries.append({
				"quest_id": qid,
				"level": maxi(1, int(qdef.get("level", 1))),
				"name": str(qdef.get("name_ptbr", qdef.get("name", "Missão #%d" % qid))),
				"summary": str(qdef.get("summary_ptbr", qdef.get("summary", "Fale com o NPC correspondente para iniciar."))),
				"objectives": [],
				"progress": 0,
				"required": 1,
				"target_name": "",
				"ready": false,
				"can_abandon": false,
				"rewards": qdef.get("rewards", {}),
				"reward_zed": 0,
				"reward_exp": 0,
			})

	if _entries.is_empty():
		_selected_index = -1
		_scroll_offset = 0
	else:
		_selected_index = clampi(_selected_index, 0, _entries.size() - 1)
		_scroll_offset = clampi(_scroll_offset, 0, maxi(0, _entries.size() - VISIBLE_LIST_ROWS))


func _render_rows() -> void:
	for row_i in range(_row_widgets.size()):
		var w: Dictionary = _row_widgets[row_i]
		var panel: PanelContainer = w["panel"]
		var tbtn: Button = w["title_btn"]
		var abtn: Button = w["abandon_btn"]
		var badge: Label = w["badge"]
		var data_idx := _scroll_offset + row_i
		var has_entry := data_idx >= 0 and data_idx < _entries.size()
		var is_sel := has_entry and data_idx == _selected_index

		var rsb := StyleBoxFlat.new()
		rsb.bg_color = Color(0.99, 0.72, 0.14, 1.0) if is_sel else Color(0.98, 0.98, 0.99, 1.0)
		rsb.border_color = Color(0.42, 0.24, 0.04, 1.0) if is_sel else Color(0.32, 0.34, 0.38, 0.90)
		rsb.set_border_width_all(1)
		rsb.set_corner_radius_all(10)
		rsb.content_margin_left = 4.0
		rsb.content_margin_right = 4.0
		panel.add_theme_stylebox_override("panel", rsb)

		if not has_entry:
			tbtn.text = ""
			tbtn.disabled = true
			abtn.visible = false
			badge.modulate = Color(1, 1, 1, 0.45)
			continue

		var entry: Dictionary = _entries[data_idx]
		tbtn.disabled = false
		badge.modulate = Color.WHITE
		tbtn.text = "Nv.%d  %s" % [int(entry["level"]), str(entry["name"])]
		var is_ready := bool(entry.get("ready", false))
		var ink := Color(0.05, 0.48, 0.20, 1.0) if (is_ready and not is_sel) else Color(0.10, 0.12, 0.16, 1.0)
		tbtn.add_theme_color_override("font_color", ink)
		tbtn.add_theme_color_override("font_hover_color", ink)
		abtn.visible = bool(entry.get("can_abandon", false))


func _render_selected_detail() -> void:
	for s in _reward_slots:
		(s["icon"] as TextureRect).texture = null
		(s["qty"] as Label).text = ""
		(s["panel"] as Panel).tooltip_text = ""

	if _selected_index < 0 or _selected_index >= _entries.size():
		if _top_tab == "part_time":
			_desc_label.text = "Nenhuma missão temporária disponível no momento."
		elif _sub_tab == "in_progress":
			_desc_label.text = "Nenhuma missão em andamento.\nConverse com os NPCs marcados com [!] em Elgale."
		elif _sub_tab == "completed":
			_desc_label.text = "Nenhuma missão concluída registrada ainda."
		else:
			_desc_label.text = "Nenhuma nova missão listada."
		_zed_val_lbl.text = ""
		_exp_val_lbl.text = ""
		_sp_val_lbl.text = ""
		return

	var e: Dictionary = _entries[_selected_index]
	var lines: PackedStringArray = []
	var summ := str(e.get("summary", "")).strip_edges()
	if not summ.is_empty():
		lines.append(summ)
	lines.append("----------------------------------------")
	var objs: Array = e.get("objectives", [])
	if not objs.is_empty():
		for ov in objs:
			if ov is Dictionary:
				var od: Dictionary = ov
				var oname := str(od.get("target_name", od.get("name", "Objetivo")))
				lines.append("• %s (%d/%d)" % [oname, int(od.get("current", od.get("progress", 0))), maxi(1, int(od.get("required", 1)))])
	elif _sub_tab == "in_progress":
		var tname := str(e.get("target_name", "")).strip_edges()
		if not tname.is_empty():
			lines.append("• %s (%d/%d)" % [tname, int(e.get("progress", 0)), maxi(1, int(e.get("required", 1)))])
		elif bool(e.get("ready", false)):
			lines.append("• Pronta para entrega ao NPC!")
		else:
			lines.append("• Missão de conversa.")
	_desc_label.text = "\n".join(lines)

	var rew: Dictionary = e["rewards"] if e.get("rewards") is Dictionary else {}
	var zed_v := int(e.get("reward_zed", 0))
	if zed_v <= 0:
		zed_v = int(rew.get("zed", 0))
	var exp_v := int(e.get("reward_exp", 0))
	if exp_v <= 0:
		exp_v = int(rew.get("exp", 0))
	var sp_v := int(rew.get("skill_points", rew.get("sp", 0)))

	_zed_val_lbl.text = _format_thousands(zed_v) if zed_v > 0 else ""
	_exp_val_lbl.text = _format_thousands(exp_v) if exp_v > 0 else ""
	_sp_val_lbl.text = str(sp_v) if sp_v > 0 else ""

	var items_all: Array = []
	if rew.get("items") is Array:
		items_all.append_array(rew["items"])
	if rew.get("choose_items") is Array:
		items_all.append_array(rew["choose_items"])
	for i in range(mini(_reward_slots.size(), items_all.size())):
		var iv: Variant = items_all[i]
		if not (iv is Dictionary):
			continue
		var iid := int(iv.get("item_id", 0))
		var amt := maxi(1, int(iv.get("amount", 1)))
		var nm := str(iv.get("name_ptbr", iv.get("name", "")))
		if nm.is_empty() and GameState.items_catalog.has(iid):
			nm = str(GameState.items_catalog[iid].get("name_ptbr", "Item #%d" % iid))
		var slot: Dictionary = _reward_slots[i]
		(slot["panel"] as Panel).tooltip_text = "%s ×%d" % [nm, amt]
		(slot["qty"] as Label).text = str(amt) if amt > 1 else ""
		if GameState.items_catalog.has(iid):
			var ipath := str(GameState.items_catalog[iid].get("icon_path", GameState.items_catalog[iid].get("icon", "")))
			if not ipath.is_empty() and ResourceLoader.exists(ipath):
				(slot["icon"] as TextureRect).texture = load(ipath) as Texture2D


func _select_visible_row(row_idx: int) -> void:
	var data_idx := _scroll_offset + row_idx
	if data_idx >= 0 and data_idx < _entries.size():
		_selected_index = data_idx
		_render_rows()
		_render_selected_detail()


func _on_row_abandon_pressed(row_idx: int) -> void:
	var data_idx := _scroll_offset + row_idx
	if data_idx < 0 or data_idx >= _entries.size():
		return
	var entry: Dictionary = _entries[data_idx]
	_pending_abandon_qid = int(entry.get("quest_id", 0))
	if _pending_abandon_qid <= 0:
		return
	AudioManager.play_sfx("ui_click")
	_confirm_label.text = "Deseja abandonar a missão\n\"%s\"?" % str(entry.get("name", "Missão"))
	_confirm_overlay.visible = true


func _confirm_abandon() -> void:
	var qid := _pending_abandon_qid
	_pending_abandon_qid = 0
	_confirm_overlay.visible = false
	if qid <= 0:
		return
	AudioManager.play_sfx("ui_click")
	if NetworkClient.is_ws_connected():
		NetworkClient.send_message("quest.abandon", {"quest_id": qid})
	else:
		GameState.quests_state.erase(qid)
		GameState.quests_updated.emit()


func _format_thousands(value: int) -> String:
	var s := str(absi(value))
	var out := ""
	var count := 0
	for i in range(s.length() - 1, -1, -1):
		if count > 0 and count % 3 == 0:
			out = "," + out
		out = s[i] + out
		count += 1
	return out


func _on_header_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		_dragging = event.pressed
		if _dragging:
			_drag_offset = get_global_mouse_position() - global_position
			move_to_front()
	elif event is InputEventMouseMotion and _dragging:
		var vp := get_viewport_rect().size
		var np := get_global_mouse_position() - _drag_offset
		global_position = Vector2(
			clampf(np.x, 4.0, maxf(4.0, vp.x - size.x - 4.0)),
			clampf(np.y, 4.0, maxf(4.0, vp.y - size.y - 4.0))
		)


func is_open() -> bool:
	return visible


func open_window() -> void:
	visible = true
	refresh_all()
	move_to_front()


func close_window() -> void:
	if _confirm_overlay != null:
		_confirm_overlay.visible = false
	_pending_abandon_qid = 0
	if visible:
		visible = false
		closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()

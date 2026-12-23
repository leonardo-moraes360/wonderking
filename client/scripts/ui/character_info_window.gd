class_name CharacterInfoWindow
extends Control

## Janela clássica de Informações do Personagem (tecla E) — Wonder King 2010 (PT-BR, anti-P2W).
## - Cartão superior: Equipamento Normal (12 slots canônicos, ZERO aba Cash / ZERO Atributo Atração),
##   nome, nível, classe, guilda/título, barras PV/PM, botões Atributos / Fechar.
## - Cartão inferior expansível (Atributos): 6 atributos base + botões [+], Pontos Bônus,
##   7 atributos derivados de combate (Ataque Físico/Distância, Defesa, Acerto, Evasão, Poder Mágico, Crítico),
##   4 Danos Elementais e 4 Resistências Elementais.

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const TEX_CLOSE_N: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_normal.png")
const TEX_CLOSE_H: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_hover.png")
const TEX_CLOSE_P: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_pressed.png")
const TEX_PLUS_N: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_normal.png")
const TEX_PLUS_H: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_hover.png")
const TEX_PLUS_P: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_pressed.png")
const TEX_PLUS_D: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_disabled.png")

const EQUIP_WATERMARKS := {
	1: preload("res://assets/ui/inventory/equip_slot_head.png"),
	14: preload("res://assets/ui/inventory/equip_slot_face.png"),
	2: preload("res://assets/ui/inventory/equip_slot_chest.png"),
	5: preload("res://assets/ui/inventory/equip_slot_pants.png"),
	6: preload("res://assets/ui/inventory/equip_slot_shoes.png"),
	3: preload("res://assets/ui/inventory/equip_slot_weapon.png"),
	15: preload("res://assets/ui/inventory/equip_slot_offhand.png"),
	4: preload("res://assets/ui/inventory/equip_slot_gloves.png"),
	9: preload("res://assets/ui/inventory/equip_slot_necklace.png"),
	10: preload("res://assets/ui/inventory/equip_slot_ring.png"),
	8: preload("res://assets/ui/inventory/equip_slot_earring.png"),
	11: preload("res://assets/ui/inventory/equip_slot_bracelet.png"),
}

# 12 slots canônicos em grade 4×3 (paridade frame_540372 sem slots Cash)
const EQUIP_GRID_SPECS: Array[Dictionary] = [
	{"slot_no": 1, "label": "Cabeça"},
	{"slot_no": 14, "label": "Rosto"},
	{"slot_no": 9, "label": "Colar"},
	{"slot_no": 8, "label": "Brinco"},
	{"slot_no": 3, "label": "Arma"},
	{"slot_no": 2, "label": "Peito"},
	{"slot_no": 15, "label": "Escudo"},
	{"slot_no": 11, "label": "Bracelete"},
	{"slot_no": 4, "label": "Luvas"},
	{"slot_no": 5, "label": "Calça"},
	{"slot_no": 6, "label": "Calçado"},
	{"slot_no": 10, "label": "Anel"},
]

const STAT_ROWS: Array[Dictionary] = [
	{"key": "str", "short": "For.", "name": "Força", "index": 0},
	{"key": "dex", "short": "Agi.", "name": "Agilidade", "index": 1},
	{"key": "int", "short": "Int.", "name": "Inteligência", "index": 2},
	{"key": "luck", "short": "Sor.", "name": "Sorte", "index": 4},
	{"key": "vit", "short": "Vit.", "name": "Vitalidade", "index": 3},
	{"key": "wis", "short": "Esp.", "name": "Espírito", "index": 5},
]

const ELEMENTS := [
	{"key": "fire", "label": "Fogo", "color": Color(0.92, 0.24, 0.16, 1.0)},
	{"key": "water", "label": "Água", "color": Color(0.20, 0.56, 0.96, 1.0)},
	{"key": "earth", "label": "Terra", "color": Color(0.62, 0.44, 0.20, 1.0)},
	{"key": "holy", "label": "Luz", "color": Color(0.68, 0.44, 0.88, 1.0)},
]

var _top_card: PanelContainer = null
var _stats_card: PanelContainer = null
var _stats_expanded: bool = true
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO

var _name_lbl: Label = null
var _lv_lbl: Label = null
var _class_lbl: Label = null
var _guild_lbl: Label = null
var _title_lbl: Label = null
var _hp_bar: ProgressBar = null
var _hp_val_lbl: Label = null
var _mp_bar: ProgressBar = null
var _mp_val_lbl: Label = null
var _stats_toggle_btn: Button = null

var _equip_slots: Dictionary = {} # slot_no -> _EquipCell
var _stat_val_labels: Dictionary = {} # key -> Label
var _stat_plus_btns: Dictionary = {} # key -> TextureButton
var _bonus_stats_lbl: Label = null

var _melee_lbl: Label = null
var _range_lbl: Label = null
var _pdef_lbl: Label = null
var _hit_lbl: Label = null
var _eva_lbl: Label = null
var _mpow_lbl: Label = null
var _crit_lbl: Label = null
var _elem_dmg_labels: Dictionary = {}
var _elem_res_labels: Dictionary = {}

var _tooltip_node: Control = null
var _item_catalog_script: Variant = null


class _EquipCell extends Control:
	var owner_win: CharacterInfoWindow
	var slot_no: int = 0
	var slot_label: String = ""
	var item_data: Dictionary = {}
	var is_hovered: bool = false

	var bg_panel: Panel
	var watermark: TextureRect
	var icon_rect: TextureRect
	var hint_lbl: Label

	func _init(win: CharacterInfoWindow, p_slot_no: int, p_label: String) -> void:
		owner_win = win
		slot_no = p_slot_no
		slot_label = p_label
		custom_minimum_size = Vector2(44, 44)
		size = Vector2(44, 44)
		mouse_filter = Control.MOUSE_FILTER_STOP
		mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND

		bg_panel = Panel.new()
		bg_panel.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(bg_panel)

		watermark = TextureRect.new()
		watermark.set_anchors_preset(Control.PRESET_FULL_RECT)
		watermark.offset_left = 7
		watermark.offset_top = 5
		watermark.offset_right = -7
		watermark.offset_bottom = -11
		watermark.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		watermark.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		watermark.modulate = Color(0.85, 0.85, 0.90, 0.35)
		watermark.mouse_filter = Control.MOUSE_FILTER_IGNORE
		if EQUIP_WATERMARKS.has(slot_no):
			watermark.texture = EQUIP_WATERMARKS[slot_no]
		add_child(watermark)

		hint_lbl = Label.new()
		hint_lbl.set_anchors_preset(Control.PRESET_BOTTOM_WIDE)
		hint_lbl.offset_top = -13
		hint_lbl.offset_bottom = -1
		hint_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		hint_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		hint_lbl.add_theme_font_size_override("font_size", 8)
		hint_lbl.add_theme_color_override("font_color", Color(0.76, 0.78, 0.82, 0.78))
		hint_lbl.text = slot_label
		hint_lbl.clip_text = true
		hint_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(hint_lbl)

		icon_rect = TextureRect.new()
		icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		icon_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
		icon_rect.offset_left = 5
		icon_rect.offset_top = 5
		icon_rect.offset_right = -5
		icon_rect.offset_bottom = -5
		icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(icon_rect)

		mouse_entered.connect(_on_enter)
		mouse_exited.connect(_on_exit)
		update_visual()

	func update_visual() -> void:
		var has_it := not item_data.is_empty()
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.16, 0.17, 0.20, 0.96) if not is_hovered else Color(0.24, 0.26, 0.32, 0.98)
		sb.border_color = Color(0.96, 0.76, 0.24, 1.0) if is_hovered else Color(0.06, 0.06, 0.08, 1.0)
		sb.set_border_width_all(2 if is_hovered else 1)
		sb.set_corner_radius_all(6)
		bg_panel.add_theme_stylebox_override("panel", sb)

		watermark.visible = not has_it
		hint_lbl.visible = not has_it
		if has_it:
			var iid := int(item_data.get("item_id", 0))
			icon_rect.texture = owner_win._resolve_item_icon(iid)
			icon_rect.visible = icon_rect.texture != null
			tooltip_text = ""
		else:
			icon_rect.texture = null
			icon_rect.visible = false
			tooltip_text = "%s (Vazio)" % slot_label

	func _on_enter() -> void:
		is_hovered = true
		update_visual()
		owner_win._on_equip_hovered(self, get_global_mouse_position())

	func _on_exit() -> void:
		is_hovered = false
		update_visual()
		owner_win._hide_tooltip()

	func _gui_input(event: InputEvent) -> void:
		if event is InputEventMouseButton and event.pressed:
			var mb := event as InputEventMouseButton
			if (mb.button_index == MOUSE_BUTTON_RIGHT or (mb.button_index == MOUSE_BUTTON_LEFT and mb.double_click)) and not item_data.is_empty():
				owner_win._unequip_item(item_data)
				accept_event()

	func _can_drop_data(_at_position: Vector2, data: Variant) -> bool:
		return data is Dictionary and str(data.get("kind", "")) == "inventory_item" and str(data.get("source", "")) == "bag"

	func _drop_data(_at_position: Vector2, data: Variant) -> void:
		if data is Dictionary:
			var it: Dictionary = data.get("item", {})
			if not it.is_empty():
				owner_win._equip_item(it, slot_no)


func _ready() -> void:
	visible = false
	_load_optional_helpers()
	_build_ui()
	_connect_signals()
	refresh_all()


func _exit_tree() -> void:
	_disconnect_signals()
	if _tooltip_node != null and is_instance_valid(_tooltip_node):
		_tooltip_node.queue_free()


func _load_optional_helpers() -> void:
	if ResourceLoader.exists("res://scripts/data/item_catalog.gd"):
		var sc: Variant = load("res://scripts/data/item_catalog.gd")
		if sc != null:
			_item_catalog_script = sc
			if _item_catalog_script.has_method("ensure_loaded"):
				_item_catalog_script.ensure_loaded()
	if ResourceLoader.exists("res://scenes/ui/ItemTooltip.tscn"):
		var packed: Variant = load("res://scenes/ui/ItemTooltip.tscn")
		if packed is PackedScene:
			var inst := (packed as PackedScene).instantiate()
			if inst is Control:
				_tooltip_node = inst as Control
				_tooltip_node.z_index = 140
				_tooltip_node.top_level = true
				_tooltip_node.visible = false
				add_child(_tooltip_node)


func _connect_signals() -> void:
	if GameState.has_signal("inventory_updated"):
		GameState.inventory_updated.connect(refresh_all)
	if GameState.has_signal("stats_updated"):
		GameState.stats_updated.connect(refresh_all)
	if GameState.has_signal("state_updated"):
		GameState.state_updated.connect(refresh_all)


func _disconnect_signals() -> void:
	if GameState.has_signal("inventory_updated") and GameState.inventory_updated.is_connected(refresh_all):
		GameState.inventory_updated.disconnect(refresh_all)
	if GameState.has_signal("stats_updated") and GameState.stats_updated.is_connected(refresh_all):
		GameState.stats_updated.disconnect(refresh_all)
	if GameState.has_signal("state_updated") and GameState.state_updated.is_connected(refresh_all):
		GameState.state_updated.disconnect(refresh_all)


func _make_outer_card_style() -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.95, 0.95, 0.96, 0.98)
	sb.border_color = Color(0.10, 0.10, 0.12, 1.0)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(12)
	sb.content_margin_left = 8.0
	sb.content_margin_right = 8.0
	sb.content_margin_top = 8.0
	sb.content_margin_bottom = 8.0
	return sb


func _make_wood_frame_style() -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.46, 0.25, 0.08, 1.0)
	sb.border_color = Color(0.28, 0.14, 0.04, 1.0)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(8)
	sb.content_margin_left = 6.0
	sb.content_margin_right = 6.0
	sb.content_margin_top = 6.0
	sb.content_margin_bottom = 6.0
	return sb


func _make_orange_btn_style(hovered: bool = false) -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(1.0, 0.68, 0.16, 1.0) if hovered else Color(0.96, 0.58, 0.08, 1.0)
	sb.border_color = Color(0.32, 0.14, 0.02, 1.0)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(6)
	return sb


func _make_white_box_style() -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.99, 0.99, 1.0, 1.0)
	sb.border_color = Color(0.42, 0.44, 0.48, 0.95)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(4)
	sb.content_margin_left = 6.0
	sb.content_margin_right = 6.0
	sb.content_margin_top = 4.0
	sb.content_margin_bottom = 4.0
	return sb


func _build_ui() -> void:
	var root_vbox := VBoxContainer.new()
	root_vbox.set_anchors_preset(Control.PRESET_FULL_RECT)
	root_vbox.add_theme_constant_override("separation", 4)
	root_vbox.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(root_vbox)

	# =========================================================================
	# CARTÃO SUPERIOR: Informações do Personagem + Equipamentos Normais
	# =========================================================================
	_top_card = PanelContainer.new()
	_top_card.custom_minimum_size = Vector2(390, 274)
	_top_card.mouse_filter = Control.MOUSE_FILTER_STOP
	_top_card.add_theme_stylebox_override("panel", _make_outer_card_style())
	root_vbox.add_child(_top_card)

	var top_v := VBoxContainer.new()
	top_v.add_theme_constant_override("separation", 6)
	_top_card.add_child(top_v)

	# Barra de título arrastável + aba "Equipamento Normal" (anti-P2W: sem Cash Item) + X
	var hdr := HBoxContainer.new()
	hdr.custom_minimum_size = Vector2(0, 28)
	hdr.add_theme_constant_override("separation", 6)
	hdr.mouse_default_cursor_shape = Control.CURSOR_MOVE
	hdr.gui_input.connect(_on_header_drag)
	top_v.add_child(hdr)

	var title_pill := PanelContainer.new()
	var tp_sb := StyleBoxFlat.new()
	tp_sb.bg_color = Color(0.98, 0.62, 0.12, 1.0)
	tp_sb.border_color = Color(0.45, 0.22, 0.04, 1.0)
	tp_sb.set_border_width_all(1)
	tp_sb.set_corner_radius_all(8)
	tp_sb.content_margin_left = 10.0
	tp_sb.content_margin_right = 10.0
	title_pill.add_theme_stylebox_override("panel", tp_sb)
	title_pill.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var title_lbl := Label.new()
	title_lbl.text = "Personagem"
	title_lbl.add_theme_font_override("font", FONT_UI_DISP)
	title_lbl.add_theme_font_size_override("font_size", 13)
	title_lbl.add_theme_color_override("font_color", Color(0.14, 0.06, 0.02, 1.0))
	title_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	title_pill.add_child(title_lbl)
	hdr.add_child(title_pill)

	var norm_tab := PanelContainer.new()
	var nt_sb := StyleBoxFlat.new()
	nt_sb.bg_color = Color(1.0, 0.72, 0.14, 1.0)
	nt_sb.border_color = Color(0.60, 0.34, 0.06, 1.0)
	nt_sb.set_border_width_all(1)
	nt_sb.set_corner_radius_all(6)
	nt_sb.content_margin_left = 10.0
	nt_sb.content_margin_right = 10.0
	norm_tab.add_theme_stylebox_override("panel", nt_sb)
	norm_tab.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var nt_lbl := Label.new()
	nt_lbl.text = "Equipamento Normal"
	nt_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	nt_lbl.add_theme_font_size_override("font_size", 11)
	nt_lbl.add_theme_color_override("font_color", Color(0.12, 0.06, 0.02, 1.0))
	nt_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	norm_tab.add_child(nt_lbl)
	hdr.add_child(norm_tab)

	var spacer := Control.new()
	spacer.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	spacer.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hdr.add_child(spacer)

	var close_x := TextureButton.new()
	close_x.custom_minimum_size = Vector2(24, 24)
	close_x.focus_mode = Control.FOCUS_NONE
	close_x.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_x.texture_normal = TEX_CLOSE_N
	close_x.texture_hover = TEX_CLOSE_H
	close_x.texture_pressed = TEX_CLOSE_P
	close_x.ignore_texture_size = true
	close_x.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
	close_x.pressed.connect(close_window)
	hdr.add_child(close_x)

	# Moldura madeira interna
	var wood_top := PanelContainer.new()
	wood_top.size_flags_vertical = Control.SIZE_EXPAND_FILL
	wood_top.add_theme_stylebox_override("panel", _make_wood_frame_style())
	top_v.add_child(wood_top)

	var wood_v := VBoxContainer.new()
	wood_v.add_theme_constant_override("separation", 6)
	wood_top.add_child(wood_v)

	# Corpo dividido: Esquerda (Info PV/PM) | Direita (Grade 4×3 Equipamentos)
	var body_h := HBoxContainer.new()
	body_h.add_theme_constant_override("separation", 8)
	wood_v.add_child(body_h)

	# Painel branco esquerdo de resumo do personagem (ZERO Atração!)
	var info_panel := PanelContainer.new()
	info_panel.custom_minimum_size = Vector2(158, 178)
	info_panel.add_theme_stylebox_override("panel", _make_white_box_style())
	body_h.add_child(info_panel)

	var info_v := VBoxContainer.new()
	info_v.add_theme_constant_override("separation", 5)
	info_panel.add_child(info_v)

	_name_lbl = _make_dark_label("Aventureiro", 12, true, HORIZONTAL_ALIGNMENT_CENTER)
	info_v.add_child(_name_lbl)

	var lv_row := HBoxContainer.new()
	lv_row.add_theme_constant_override("separation", 6)
	_lv_lbl = _make_dark_label("Nv.1", 11, true, HORIZONTAL_ALIGNMENT_CENTER)
	_lv_lbl.custom_minimum_size = Vector2(46, 0)
	_class_lbl = _make_dark_label("Mago", 11, true, HORIZONTAL_ALIGNMENT_CENTER)
	_class_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	lv_row.add_child(_lv_lbl)
	lv_row.add_child(_class_lbl)
	info_v.add_child(lv_row)

	var sep1 := HSeparator.new()
	info_v.add_child(sep1)

	var guild_row := HBoxContainer.new()
	var g_tag := _make_dark_label("Guilda", 10, true, HORIZONTAL_ALIGNMENT_LEFT)
	g_tag.custom_minimum_size = Vector2(44, 0)
	var g_col := VBoxContainer.new()
	g_col.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_guild_lbl = _make_dark_label("Sem Guilda", 10, false, HORIZONTAL_ALIGNMENT_LEFT)
	_title_lbl = _make_dark_label("Sem Título", 10, false, HORIZONTAL_ALIGNMENT_LEFT)
	g_col.add_child(_guild_lbl)
	g_col.add_child(_title_lbl)
	guild_row.add_child(g_tag)
	guild_row.add_child(g_col)
	info_v.add_child(guild_row)

	var sep2 := HSeparator.new()
	info_v.add_child(sep2)

	# Barras PV / PM
	var hp_box := _build_vital_row("PV", Color(0.88, 0.18, 0.16, 1.0))
	_hp_bar = hp_box["bar"]
	_hp_val_lbl = hp_box["val"]
	info_v.add_child(hp_box["row"])

	var mp_box := _build_vital_row("PM", Color(0.18, 0.56, 0.94, 1.0))
	_mp_bar = mp_box["bar"]
	_mp_val_lbl = mp_box["val"]
	info_v.add_child(mp_box["row"])

	# Grade direita 4×3 de equipamentos
	var equip_bg := PanelContainer.new()
	equip_bg.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	var eb_sb := StyleBoxFlat.new()
	eb_sb.bg_color = Color(0.32, 0.19, 0.08, 0.92)
	eb_sb.border_color = Color(0.20, 0.10, 0.03, 1.0)
	eb_sb.set_border_width_all(1)
	eb_sb.set_corner_radius_all(6)
	eb_sb.content_margin_left = 6.0
	eb_sb.content_margin_right = 6.0
	eb_sb.content_margin_top = 8.0
	eb_sb.content_margin_bottom = 8.0
	equip_bg.add_theme_stylebox_override("panel", eb_sb)
	body_h.add_child(equip_bg)

	var eq_grid := GridContainer.new()
	eq_grid.columns = 4
	eq_grid.add_theme_constant_override("h_separation", 4)
	eq_grid.add_theme_constant_override("v_separation", 6)
	equip_bg.add_child(eq_grid)

	_equip_slots.clear()
	for spec in EQUIP_GRID_SPECS:
		var sno := int(spec["slot_no"])
		var cell := _EquipCell.new(self, sno, str(spec["label"]))
		eq_grid.add_child(cell)
		_equip_slots[sno] = cell

	# Botões inferiores do cartão superior: Atributos | Info Combate | Fechar
	var btn_row := HBoxContainer.new()
	btn_row.add_theme_constant_override("separation", 8)
	wood_v.add_child(btn_row)

	_stats_toggle_btn = _make_orange_button("Atributos", 104)
	_stats_toggle_btn.pressed.connect(_toggle_stats_panel)
	btn_row.add_child(_stats_toggle_btn)

	var battle_btn := _make_orange_button("Info Combate", 108)
	battle_btn.pressed.connect(func() -> void:
		_play_sfx("ui_click")
		if not _stats_expanded:
			_toggle_stats_panel()
	)
	btn_row.add_child(battle_btn)

	var bsp := Control.new()
	bsp.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	btn_row.add_child(bsp)

	var close_btn := _make_orange_button("Fechar", 96)
	close_btn.pressed.connect(close_window)
	btn_row.add_child(close_btn)

	# =========================================================================
	# CARTÃO INFERIOR EXPANSÍVEL: Atributos (frame_540372)
	# =========================================================================
	_stats_card = PanelContainer.new()
	_stats_card.custom_minimum_size = Vector2(390, 306)
	_stats_card.mouse_filter = Control.MOUSE_FILTER_STOP
	_stats_card.add_theme_stylebox_override("panel", _make_outer_card_style())
	root_vbox.add_child(_stats_card)

	var wood_bot := PanelContainer.new()
	wood_bot.add_theme_stylebox_override("panel", _make_wood_frame_style())
	_stats_card.add_child(wood_bot)

	var stats_white := PanelContainer.new()
	stats_white.add_theme_stylebox_override("panel", _make_white_box_style())
	wood_bot.add_child(stats_white)

	var stats_v := VBoxContainer.new()
	stats_v.add_theme_constant_override("separation", 6)
	stats_white.add_child(stats_v)

	# Duas colunas superiores: 6 Atributos Base + Pontos Bônus | 7 Atributos Derivados
	var cols_h := HBoxContainer.new()
	cols_h.add_theme_constant_override("separation", 8)
	stats_v.add_child(cols_h)

	var left_col := VBoxContainer.new()
	left_col.custom_minimum_size = Vector2(162, 0)
	left_col.add_theme_constant_override("separation", 3)
	cols_h.add_child(left_col)

	_stat_val_labels.clear()
	_stat_plus_btns.clear()
	for sdef in STAT_ROWS:
		var k := str(sdef["key"])
		var srow := HBoxContainer.new()
		srow.add_theme_constant_override("separation", 4)
		var tag := _make_stat_cell_label(str(sdef["short"]), 44, true, HORIZONTAL_ALIGNMENT_LEFT)
		tag.tooltip_text = str(sdef["name"])
		var val := _make_stat_cell_label("0(0)", 84, false, HORIZONTAL_ALIGNMENT_CENTER)
		var pbtn := TextureButton.new()
		pbtn.custom_minimum_size = Vector2(20, 20)
		pbtn.focus_mode = Control.FOCUS_NONE
		pbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		pbtn.texture_normal = TEX_PLUS_N
		pbtn.texture_hover = TEX_PLUS_H
		pbtn.texture_pressed = TEX_PLUS_P
		pbtn.texture_disabled = TEX_PLUS_D
		pbtn.ignore_texture_size = true
		pbtn.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
		pbtn.tooltip_text = "Adicionar +1 em %s" % str(sdef["name"])
		var sidx := int(sdef["index"])
		pbtn.pressed.connect(func() -> void: _alloc_stat(sidx))
		srow.add_child(tag)
		srow.add_child(val)
		srow.add_child(pbtn)
		left_col.add_child(srow)
		_stat_val_labels[k] = val
		_stat_plus_btns[k] = pbtn

	# Pontos Bônus
	var bonus_row := HBoxContainer.new()
	bonus_row.add_theme_constant_override("separation", 4)
	var btag := _make_stat_cell_label("Pontos Bônus", 96, true, HORIZONTAL_ALIGNMENT_LEFT)
	_bonus_stats_lbl = _make_stat_cell_label("0", 58, true, HORIZONTAL_ALIGNMENT_CENTER)
	bonus_row.add_child(btag)
	bonus_row.add_child(_bonus_stats_lbl)
	left_col.add_child(bonus_row)

	# Coluna direita: 7 atributos de combate
	var right_col := VBoxContainer.new()
	right_col.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	right_col.add_theme_constant_override("separation", 3)
	cols_h.add_child(right_col)

	_melee_lbl = _add_combat_stat_row(right_col, "Ataque Físico")
	_range_lbl = _add_combat_stat_row(right_col, "Atq. Distância")
	_pdef_lbl = _add_combat_stat_row(right_col, "Defesa Física")
	_hit_lbl = _add_combat_stat_row(right_col, "Taxa Acerto")
	_eva_lbl = _add_combat_stat_row(right_col, "Evasão")
	_mpow_lbl = _add_combat_stat_row(right_col, "Poder Mágico")
	_crit_lbl = _add_combat_stat_row(right_col, "Crítico")

	# Seção inferior: Dano Elemental (4) | Resistência Elemental (4)
	var elem_h := HBoxContainer.new()
	elem_h.add_theme_constant_override("separation", 8)
	stats_v.add_child(elem_h)

	elem_h.add_child(_build_elemental_box("Dano Elemental", _elem_dmg_labels))
	elem_h.add_child(_build_elemental_box("Resistência Elemental", _elem_res_labels))


func _build_vital_row(tag_text: String, fill_col: Color) -> Dictionary:
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 4)
	var tag := _make_dark_label(tag_text, 10, true, HORIZONTAL_ALIGNMENT_LEFT)
	tag.custom_minimum_size = Vector2(22, 0)
	row.add_child(tag)

	var v := VBoxContainer.new()
	v.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	v.add_theme_constant_override("separation", 1)
	var bar := ProgressBar.new()
	bar.custom_minimum_size = Vector2(0, 8)
	bar.show_percentage = false
	var bg_sb := StyleBoxFlat.new()
	bg_sb.bg_color = Color(0.82, 0.84, 0.88, 1.0)
	bg_sb.set_corner_radius_all(3)
	var fill_sb := StyleBoxFlat.new()
	fill_sb.bg_color = fill_col
	fill_sb.set_corner_radius_all(3)
	bar.add_theme_stylebox_override("background", bg_sb)
	bar.add_theme_stylebox_override("fill", fill_sb)
	var val := _make_dark_label("75 / 75", 10, true, HORIZONTAL_ALIGNMENT_CENTER)
	val.add_theme_color_override("font_color", fill_col.darkened(0.18))
	v.add_child(bar)
	v.add_child(val)
	row.add_child(v)
	return {"row": row, "bar": bar, "val": val}


func _make_dark_label(txt: String, fsize: int, bold: bool, align: HorizontalAlignment) -> Label:
	var lbl := Label.new()
	lbl.text = txt
	lbl.horizontal_alignment = align
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.add_theme_font_override("font", FONT_UI_BOLD if bold else FONT_UI_REG)
	lbl.add_theme_font_size_override("font_size", fsize)
	lbl.add_theme_color_override("font_color", Color(0.10, 0.10, 0.12, 1.0))
	return lbl


func _make_stat_cell_label(txt: String, min_w: float, is_header: bool, align: HorizontalAlignment) -> Label:
	var lbl := Label.new()
	lbl.custom_minimum_size = Vector2(min_w, 20)
	lbl.text = txt
	lbl.horizontal_alignment = align
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.add_theme_font_override("font", FONT_UI_BOLD if is_header else FONT_UI_REG)
	lbl.add_theme_font_size_override("font_size", 10)
	lbl.add_theme_color_override("font_color", Color(0.10, 0.10, 0.12, 1.0))
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.84, 0.85, 0.87, 1.0) if is_header else Color(0.99, 0.99, 1.0, 1.0)
	sb.border_color = Color(0.55, 0.56, 0.60, 0.90)
	sb.set_border_width_all(1)
	sb.content_margin_left = 4.0
	sb.content_margin_right = 4.0
	lbl.add_theme_stylebox_override("normal", sb)
	return lbl


func _add_combat_stat_row(parent_v: VBoxContainer, label_txt: String) -> Label:
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 4)
	var tag := _make_stat_cell_label(label_txt, 86, true, HORIZONTAL_ALIGNMENT_LEFT)
	var val := _make_stat_cell_label("0(0)", 88, false, HORIZONTAL_ALIGNMENT_CENTER)
	val.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	row.add_child(tag)
	row.add_child(val)
	parent_v.add_child(row)
	return val


func _build_elemental_box(title: String, target_dict: Dictionary) -> Control:
	var box := PanelContainer.new()
	box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.96, 0.96, 0.98, 1.0)
	sb.border_color = Color(0.58, 0.60, 0.65, 1.0)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(4)
	sb.content_margin_left = 4.0
	sb.content_margin_right = 4.0
	sb.content_margin_top = 3.0
	sb.content_margin_bottom = 4.0
	box.add_theme_stylebox_override("panel", sb)

	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 4)
	box.add_child(v)

	var hdr := Label.new()
	hdr.text = title
	hdr.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	hdr.add_theme_font_override("font", FONT_UI_BOLD)
	hdr.add_theme_font_size_override("font_size", 10)
	hdr.add_theme_color_override("font_color", Color(0.14, 0.14, 0.18, 1.0))
	var hsb := StyleBoxFlat.new()
	hsb.bg_color = Color(0.84, 0.85, 0.88, 1.0)
	hsb.content_margin_top = 2.0
	hsb.content_margin_bottom = 2.0
	hdr.add_theme_stylebox_override("normal", hsb)
	v.add_child(hdr)

	var grid := GridContainer.new()
	grid.columns = 2
	grid.add_theme_constant_override("h_separation", 6)
	grid.add_theme_constant_override("v_separation", 4)
	v.add_child(grid)

	for el in ELEMENTS:
		var erow := HBoxContainer.new()
		erow.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		erow.add_theme_constant_override("separation", 4)
		var badge := ColorRect.new()
		badge.custom_minimum_size = Vector2(14, 14)
		badge.color = el["color"]
		badge.tooltip_text = str(el["label"])
		var val := _make_dark_label("0(0)", 10, false, HORIZONTAL_ALIGNMENT_CENTER)
		val.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		erow.add_child(badge)
		erow.add_child(val)
		grid.add_child(erow)
		target_dict[str(el["key"])] = val
	return box


func _make_orange_button(txt: String, min_w: float) -> Button:
	var btn := Button.new()
	btn.text = txt
	btn.custom_minimum_size = Vector2(min_w, 26)
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 11)
	btn.add_theme_color_override("font_color", Color(0.14, 0.06, 0.02, 1.0))
	btn.add_theme_stylebox_override("normal", _make_orange_btn_style(false))
	btn.add_theme_stylebox_override("hover", _make_orange_btn_style(true))
	btn.add_theme_stylebox_override("pressed", _make_orange_btn_style(true))
	return btn


func _toggle_stats_panel() -> void:
	_play_sfx("ui_click")
	_stats_expanded = not _stats_expanded
	if _stats_card != null:
		_stats_card.visible = _stats_expanded
	custom_minimum_size = Vector2(390, 590 if _stats_expanded else 280)
	size = custom_minimum_size


func _on_header_drag(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		if event.pressed:
			_dragging = true
			_drag_offset = get_global_mouse_position() - global_position
			move_to_front()
		else:
			_dragging = false
	elif event is InputEventMouseMotion and _dragging:
		var vp := get_viewport_rect().size
		var target := get_global_mouse_position() - _drag_offset
		global_position = Vector2(
			clampf(target.x, 4.0, maxf(4.0, vp.x - size.x - 4.0)),
			clampf(target.y, 4.0, maxf(4.0, vp.y - 280.0 - 4.0))
		)


func open_window() -> void:
	visible = true
	if _stats_card != null:
		_stats_card.visible = _stats_expanded
	refresh_all()
	move_to_front()
	_play_sfx("ui_popup_open")


func close_window() -> void:
	if not visible:
		return
	visible = false
	_dragging = false
	_hide_tooltip()
	_play_sfx("ui_popup_close")
	closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()


func is_open() -> bool:
	return visible


func refresh_all() -> void:
	if not is_node_ready() or _name_lbl == null:
		return
	var sp: Dictionary = GameState.self_player
	var cname := str(sp.get("name", GameState.active_char_name))
	if cname.is_empty():
		cname = "Aventureiro"
	var lv := maxi(1, int(sp.get("level", 1)))
	var cid := int(sp.get("class_id", 1))
	_name_lbl.text = cname
	_lv_lbl.text = "Nv.%d" % lv
	_class_lbl.text = GameState.get_class_name_ptbr(cid)
	var gname := str(sp.get("guild_name", "")).strip_edges()
	_guild_lbl.text = gname if not gname.is_empty() else "Sem Guilda"
	var tname := str(sp.get("title", "")).strip_edges()
	_title_lbl.text = tname if not tname.is_empty() else "Sem Título"

	var hp := int(sp.get("hp", 63))
	var max_hp := maxi(1, int(sp.get("max_hp", 63)))
	var mp := int(sp.get("mp", 55))
	var max_mp := maxi(1, int(sp.get("max_mp", 55)))
	_hp_bar.max_value = max_hp
	_hp_bar.value = hp
	_hp_val_lbl.text = "%d / %d" % [hp, max_hp]
	_mp_bar.max_value = max_mp
	_mp_bar.value = mp
	_mp_val_lbl.text = "%d / %d" % [mp, max_mp]

	# Equipamentos
	for sno in _equip_slots:
		(_equip_slots[sno] as _EquipCell).item_data = {}
	var items: Array = GameState.inventory_items if not GameState.inventory_items.is_empty() else sp.get("items", [])
	for entry_v in items:
		if not (entry_v is Dictionary):
			continue
		var it: Dictionary = entry_v
		if int(it.get("container", -1)) != 0:
			continue
		var iid := int(it.get("item_id", 0))
		var sno := _resolve_equip_slot_no(iid, int(it.get("slot", 0)))
		if _equip_slots.has(sno):
			(_equip_slots[sno] as _EquipCell).item_data = it
	for sno in _equip_slots:
		(_equip_slots[sno] as _EquipCell).update_visual()

	# Atributos base & derivados
	var stats: Dictionary = sp.get("stats", {})
	var derived: Dictionary = GameState.derived_stats if GameState.derived_stats is Dictionary else {}
	var eff: Dictionary = derived.get("effective_stats", stats) if derived.get("effective_stats") is Dictionary else stats
	var bonus := maxi(int(sp.get("bonus_stats", 0)), int(GameState.bonus_stats))
	if int(GameState.bonus_stats) != bonus:
		bonus = int(GameState.bonus_stats)
	_bonus_stats_lbl.text = str(bonus)

	for sdef in STAT_ROWS:
		var k := str(sdef["key"])
		var base_v := int(stats.get(k, 0))
		var eff_v := int(eff.get(k, base_v))
		var add_v := maxi(0, eff_v - base_v)
		var lbl: Label = _stat_val_labels.get(k, null)
		if lbl != null:
			lbl.text = "%d(%d)" % [base_v, add_v]
		var pbtn: TextureButton = _stat_plus_btns.get(k, null)
		if pbtn != null:
			pbtn.disabled = (bonus <= 0)

	var min_m := int(derived.get("min_melee", maxi(1, int(eff.get("str", 5)))))
	var max_m := int(derived.get("max_melee", min_m + 2))
	var min_r := int(derived.get("min_ranged", 0))
	var max_r := int(derived.get("max_ranged", 0))
	var pdef := int(derived.get("phys_def", 0))
	var hit := int(derived.get("hit", int(eff.get("dex", 5)) * 2))
	var eva := int(derived.get("eva", int(derived.get("evasion", int(eff.get("dex", 5))))))
	var mpow := int(derived.get("magic_power", int(eff.get("int", 5)) * 3))
	var crit := int(derived.get("crit", 0))

	_melee_lbl.text = "%d ~ %d" % [min_m, max_m]
	_range_lbl.text = "%d ~ %d" % [min_r, max_r]
	_pdef_lbl.text = "%d(0)" % pdef
	_hit_lbl.text = "%d(0)" % hit
	_eva_lbl.text = "%d(0)" % eva
	_mpow_lbl.text = "%d(0)" % mpow
	_crit_lbl.text = "%d(0)" % crit

	var elem_dmg: Dictionary = derived.get("elemental_damage", {}) if derived.get("elemental_damage") is Dictionary else {}
	var elem_res: Dictionary = derived.get("elemental_resistance", {}) if derived.get("elemental_resistance") is Dictionary else {}
	var base_el := maxi(0, int(derived.get("elemental_base", int(eff.get("wis", 4)) / 3)))
	for el in ELEMENTS:
		var ek := str(el["key"])
		if _elem_dmg_labels.has(ek):
			(_elem_dmg_labels[ek] as Label).text = "%d(0)" % int(elem_dmg.get(ek, base_el))
		if _elem_res_labels.has(ek):
			(_elem_res_labels[ek] as Label).text = "%d(0)" % int(elem_res.get(ek, base_el))


func _alloc_stat(stat_index: int) -> void:
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_player_alloc_stat"):
		NetworkClient.send_player_alloc_stat(stat_index, 1)
	else:
		NetworkClient.send_message("player.alloc_stat", {"stat_index": stat_index, "amount": 1})


func _equip_item(item: Dictionary, target_slot: int) -> void:
	_play_sfx("ui_click")
	var from_cont := int(item.get("container", 2))
	var from_slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	if NetworkClient.has_method("send_inventory_equip"):
		NetworkClient.send_inventory_equip(from_cont, from_slot, target_slot, uid, false)


func _unequip_item(item: Dictionary) -> void:
	_play_sfx("ui_click")
	var from_cont := int(item.get("container", 0))
	var from_slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	if NetworkClient.has_method("send_inventory_unequip"):
		NetworkClient.send_inventory_unequip(from_cont, from_slot, -1, uid)


func _on_equip_hovered(cell: _EquipCell, pos: Vector2) -> void:
	if cell.item_data.is_empty() or _tooltip_node == null:
		return
	var iid := int(cell.item_data.get("item_id", 0))
	if iid > 0 and _tooltip_node.has_method("show_item"):
		_tooltip_node.show_item(iid, pos, cell.item_data)


func _hide_tooltip() -> void:
	if _tooltip_node != null and _tooltip_node.has_method("hide_tooltip"):
		_tooltip_node.hide_tooltip()


func _resolve_item_icon(item_id: int) -> Texture2D:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_icon"):
		var t: Variant = _item_catalog_script.call("get_icon", item_id)
		if t is Texture2D:
			return t as Texture2D
	if GameState.items_catalog.has(item_id):
		var p := str(GameState.items_catalog[item_id].get("icon_path", GameState.items_catalog[item_id].get("icon", "")))
		if not p.is_empty() and ResourceLoader.exists(p):
			return load(p) as Texture2D
	return null


func _resolve_equip_slot_no(item_id: int, raw_slot: int) -> int:
	if GameState.items_catalog.has(item_id):
		var sn := int(GameState.items_catalog[item_id].get("slot_no", 0))
		if sn > 0:
			return sn
	if item_id >= 49 and item_id <= 54: return 2
	if item_id >= 55 and item_id <= 60: return 5
	if item_id >= 61 and item_id <= 66: return 6
	if item_id >= 67 and item_id <= 69: return 4
	if item_id in [70, 71, 72, 73, 75, 150, 218, 299]: return 3
	if item_id >= 146 and item_id <= 149: return 15
	if item_id in [113, 116, 119, 188]: return 1
	return raw_slot if _equip_slots.has(raw_slot) else 0


func _play_sfx(key: String) -> void:
	if AudioManager != null and AudioManager.has_method("play_sfx"):
		AudioManager.play_sfx(key)

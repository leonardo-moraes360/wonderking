class_name InventoryWindow
extends Control

## Janela compacta da Bolsa de Itens (tecla I) — paridade Wonder King 2010 (frame_515354, PT-BR, anti-P2W).
## - 2 abas exclusivas: "Itens" (Consumíveis/Diversos, container=3) e "Equip." (Equipamentos, container=2) — ZERO aba Cash!
## - 5 páginas circulares (1..5) × grade 4×5 (20 slots/página = 100 slots).
## - Barra inferior: ZED + ícone de moeda + botão Lixeira (descarte seguro com confirmação).
## - Clique direito / duplo clique usa consumível ou equipa; arraste para mover, equipar em [E], atalhos HUD ou descartar.

signal closed
signal quickslot_assign_requested(slot_key: String, binding: Dictionary)

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const FONT_STAT_BM: Font = preload("res://assets/fonts/bitmap/font_hud_stat_white.fnt")

const TEX_CLOSE_N: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_normal.png")
const TEX_CLOSE_H: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_hover.png")
const TEX_CLOSE_P: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_pressed.png")

const BAG_COLS := 4
const BAG_ROWS := 5
const BAG_PAGE_SIZE := BAG_COLS * BAG_ROWS # 20 slots por página
const BAG_MAX_PAGES := 5                   # 5 páginas = 100 slots
const MAX_BAG_CAPACITY := 100

const KNOWN_CONSUMABLE_IDS := {
	380: true, 381: true, 382: true, 383: true, 384: true, 385: true,
	423: true, 432: true, 443: true, 450: true, 560: true, 577: true,
	959: true, 960: true, 965: true, 1049: true, 1742: true, 1743: true,
	4413: true, 5026: true, 5027: true, 5028: true,
}

const FALLBACK_STARTER_ICONS := {
	49: "res://assets/items/starter_tshirt_white.png",
	50: "res://assets/items/starter_tshirt_yellow.png",
	51: "res://assets/items/starter_tshirt_grey.png",
	55: "res://assets/items/starter_cotton_shorts.png",
	56: "res://assets/items/starter_cotton_shorts_blue.png",
	61: "res://assets/items/starter_leather_slippers.png",
	70: "res://assets/items/starter_wooden_club.png",
	150: "res://assets/items/starter_shabby_staff.png",
	218: "res://assets/items/starter_rusty_dagger.png",
	299: "res://assets/items/starter_shabby_bow.png",
}

var _active_tab: String = "item" # "item" (container=3) | "equip" (container=2)
var _bag_page: int = 0
var _selected_bag_item: Dictionary = {}
var _pending_drop_item: Dictionary = {}

var _dragging_window: bool = false
var _drag_offset: Vector2 = Vector2.ZERO

var _tab_item_btn: Button = null
var _tab_equip_btn: Button = null
var _page_buttons: Array[Button] = []
var _bag_slot_nodes: Array = []
var _zed_value_label: Label = null
var _trash_btn: Button = null
var _drop_overlay: Panel = null
var _drop_desc_lbl: Label = null
var _drop_qty_row: HBoxContainer = null
var _drop_qty_spin: SpinBox = null

var _tooltip_node: Control = null
var _tooltip_owned: bool = false
var _item_catalog_script: Variant = null
var _fallback_icon_cache: Dictionary = {}
var _last_click_time_msec: int = 0
var _last_click_key: String = ""


class _BagCell extends Control:
	var owner_window: InventoryWindow
	var visual_index: int = 0
	var target_container: int = 3
	var target_bag_slot: int = 0
	var item_data: Dictionary = {}
	var is_selected: bool = false
	var is_hovered: bool = false

	var bg_panel: Panel
	var icon_rect: TextureRect
	var count_label: Label
	var enchant_label: Label

	func _init(win: InventoryWindow, p_idx: int) -> void:
		owner_window = win
		visual_index = p_idx
		custom_minimum_size = Vector2(46, 46)
		size = Vector2(46, 46)
		mouse_filter = Control.MOUSE_FILTER_STOP
		mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND

		bg_panel = Panel.new()
		bg_panel.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(bg_panel)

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

		enchant_label = Label.new()
		enchant_label.set_anchors_preset(Control.PRESET_TOP_LEFT)
		enchant_label.offset_left = 3
		enchant_label.offset_top = 1
		enchant_label.offset_right = 42
		enchant_label.offset_bottom = 14
		enchant_label.add_theme_font_override("font", FONT_UI_BOLD)
		enchant_label.add_theme_font_size_override("font_size", 9)
		enchant_label.add_theme_color_override("font_color", Color(1.0, 0.88, 0.35, 1.0))
		enchant_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(enchant_label)

		count_label = Label.new()
		count_label.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		count_label.set_anchors_preset(Control.PRESET_BOTTOM_WIDE)
		count_label.offset_left = 2
		count_label.offset_top = -16
		count_label.offset_right = -3
		count_label.offset_bottom = -2
		count_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		count_label.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
		count_label.add_theme_font_override("font", FONT_STAT_BM)
		count_label.add_theme_font_size_override("font_size", 11)
		count_label.add_theme_color_override("font_color", Color(1, 1, 1, 1))
		count_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(count_label)

		mouse_entered.connect(_on_mouse_entered)
		mouse_exited.connect(_on_mouse_exited)
		update_visual()

	func update_visual() -> void:
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.14, 0.15, 0.17, 0.96) if not is_hovered else Color(0.22, 0.24, 0.28, 0.98)
		sb.border_color = Color(1.0, 0.82, 0.24, 1.0) if is_selected else (Color(0.82, 0.86, 0.92, 0.95) if is_hovered else Color(0.05, 0.05, 0.07, 1.0))
		sb.set_border_width_all(2 if (is_selected or is_hovered) else 1)
		sb.set_corner_radius_all(6)
		bg_panel.add_theme_stylebox_override("panel", sb)

		if item_data.is_empty():
			icon_rect.texture = null
			icon_rect.visible = false
			count_label.text = ""
			enchant_label.text = ""
			return

		var iid := int(item_data.get("item_id", 0))
		icon_rect.texture = owner_window._resolve_item_icon(iid)
		icon_rect.visible = icon_rect.texture != null
		var cnt := int(item_data.get("count", 1))
		count_label.text = str(cnt) if cnt > 1 else ""
		var ench := int(item_data.get("enchant_level", 0))
		enchant_label.text = "+%d" % ench if ench > 0 else ""

	func _on_mouse_entered() -> void:
		is_hovered = true
		update_visual()
		owner_window._on_slot_hovered(self, get_global_mouse_position())

	func _on_mouse_exited() -> void:
		is_hovered = false
		update_visual()
		owner_window._hide_tooltip()

	func _gui_input(event: InputEvent) -> void:
		if event is InputEventMouseMotion and is_hovered:
			owner_window._on_slot_hover_moved(self, get_global_mouse_position())
		elif event is InputEventMouseButton and event.pressed:
			var mb := event as InputEventMouseButton
			if mb.button_index == MOUSE_BUTTON_LEFT:
				owner_window._on_slot_left_click(self, mb.double_click)
				accept_event()
			elif mb.button_index == MOUSE_BUTTON_RIGHT:
				owner_window._on_slot_right_click(self)
				accept_event()

	func _get_drag_data(_at_position: Vector2) -> Variant:
		if item_data.is_empty():
			return null
		var iid := int(item_data.get("item_id", 0))
		var tex := owner_window._resolve_item_icon(iid)
		if tex != null:
			var preview := TextureRect.new()
			preview.texture = tex
			preview.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
			preview.custom_minimum_size = Vector2(34, 34)
			preview.size = Vector2(34, 34)
			preview.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			preview.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			set_drag_preview(preview)
		return {
			"kind": "inventory_item",
			"source": "bag",
			"item": item_data.duplicate(true),
			"item_id": iid,
			"uid": int(item_data.get("uid", 0)),
			"container": int(item_data.get("container", target_container)),
			"slot": int(item_data.get("slot", target_bag_slot)),
			"count": int(item_data.get("count", 1)),
			"is_consumable": owner_window._is_item_consumable(iid),
			"label": owner_window._resolve_item_name(iid),
		}

	func _can_drop_data(_at_position: Vector2, data: Variant) -> bool:
		return data is Dictionary and str(data.get("kind", "")) == "inventory_item"

	func _drop_data(_at_position: Vector2, data: Variant) -> void:
		if data is Dictionary:
			owner_window._handle_drop_on_slot(self, data)


func _ready() -> void:
	visible = false
	_load_optional_catalog_and_tooltip()
	_build_ui()
	_connect_signals()
	refresh_all()


func _exit_tree() -> void:
	_disconnect_signals()
	if _tooltip_owned and _tooltip_node != null and is_instance_valid(_tooltip_node):
		_tooltip_node.queue_free()
		_tooltip_node = null


func _unhandled_input(event: InputEvent) -> void:
	if not visible:
		return
	if event is InputEventKey and event.pressed and not event.echo and event.keycode == KEY_ESCAPE:
		if _drop_overlay != null and _drop_overlay.visible:
			_on_drop_modal_cancel()
		else:
			close_window()
		get_viewport().set_input_as_handled()


func _notification(what: int) -> void:
	if what == NOTIFICATION_DRAG_END and visible:
		if not get_viewport().gui_is_drag_successful():
			var d: Variant = get_viewport().gui_get_drag_data()
			if d is Dictionary and str(d.get("kind", "")) == "inventory_item" and str(d.get("source", "")) == "bag":
				if not get_global_rect().has_point(get_global_mouse_position()):
					_open_drop_confirm(d.get("item", {}))


func _build_ui() -> void:
	var outer := PanelContainer.new()
	outer.set_anchors_preset(Control.PRESET_FULL_RECT)
	var out_sb := StyleBoxFlat.new()
	out_sb.bg_color = Color(0.95, 0.95, 0.96, 0.98)
	out_sb.border_color = Color(0.10, 0.10, 0.12, 1.0)
	out_sb.set_border_width_all(2)
	out_sb.set_corner_radius_all(12)
	out_sb.content_margin_left = 8.0
	out_sb.content_margin_right = 8.0
	out_sb.content_margin_top = 8.0
	out_sb.content_margin_bottom = 8.0
	outer.add_theme_stylebox_override("panel", out_sb)
	add_child(outer)

	var vbox := VBoxContainer.new()
	vbox.add_theme_constant_override("separation", 6)
	outer.add_child(vbox)

	# Cabeçalho arrastável: 2 abas (Itens | Equip.) — estritamente anti-P2W (SEM aba Cash) + X
	var hdr := HBoxContainer.new()
	hdr.custom_minimum_size = Vector2(0, 28)
	hdr.add_theme_constant_override("separation", 4)
	hdr.mouse_default_cursor_shape = Control.CURSOR_MOVE
	hdr.gui_input.connect(_on_title_drag_input)
	vbox.add_child(hdr)

	_tab_item_btn = Button.new()
	_tab_item_btn.text = "Itens"
	_tab_item_btn.custom_minimum_size = Vector2(68, 26)
	_tab_item_btn.focus_mode = Control.FOCUS_NONE
	_tab_item_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_tab_item_btn.add_theme_font_override("font", FONT_UI_DISP)
	_tab_item_btn.add_theme_font_size_override("font_size", 12)
	_tab_item_btn.pressed.connect(func() -> void:
		_play_sfx("ui_click")
		open_tab("item")
	)
	hdr.add_child(_tab_item_btn)

	_tab_equip_btn = Button.new()
	_tab_equip_btn.text = "Equip."
	_tab_equip_btn.custom_minimum_size = Vector2(68, 26)
	_tab_equip_btn.focus_mode = Control.FOCUS_NONE
	_tab_equip_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_tab_equip_btn.add_theme_font_override("font", FONT_UI_DISP)
	_tab_equip_btn.add_theme_font_size_override("font_size", 12)
	_tab_equip_btn.pressed.connect(func() -> void:
		_play_sfx("ui_click")
		open_tab("equip")
	)
	hdr.add_child(_tab_equip_btn)

	var sp := Control.new()
	sp.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	sp.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hdr.add_child(sp)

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

	# Moldura interna de madeira marrom escura (frame_515354)
	var wood := PanelContainer.new()
	wood.size_flags_vertical = Control.SIZE_EXPAND_FILL
	var wsb := StyleBoxFlat.new()
	wsb.bg_color = Color(0.46, 0.25, 0.08, 1.0)
	wsb.border_color = Color(0.28, 0.14, 0.04, 1.0)
	wsb.set_border_width_all(2)
	wsb.set_corner_radius_all(8)
	wsb.content_margin_left = 5.0
	wsb.content_margin_right = 5.0
	wsb.content_margin_top = 5.0
	wsb.content_margin_bottom = 5.0
	wood.add_theme_stylebox_override("panel", wsb)
	vbox.add_child(wood)

	var inner_dark := PanelContainer.new()
	var dsb := StyleBoxFlat.new()
	dsb.bg_color = Color(0.24, 0.25, 0.28, 0.96)
	dsb.border_color = Color(0.10, 0.10, 0.12, 1.0)
	dsb.set_border_width_all(1)
	dsb.set_corner_radius_all(6)
	dsb.content_margin_left = 6.0
	dsb.content_margin_right = 6.0
	dsb.content_margin_top = 6.0
	dsb.content_margin_bottom = 6.0
	inner_dark.add_theme_stylebox_override("panel", dsb)
	wood.add_child(inner_dark)

	var body_v := VBoxContainer.new()
	body_v.add_theme_constant_override("separation", 6)
	inner_dark.add_child(body_v)

	# 5 páginas circulares (1..5)
	var page_row := HBoxContainer.new()
	page_row.alignment = BoxContainer.ALIGNMENT_CENTER
	page_row.add_theme_constant_override("separation", 10)
	body_v.add_child(page_row)

	_page_buttons.clear()
	for p in range(BAG_MAX_PAGES):
		var pbtn := Button.new()
		pbtn.text = str(p + 1)
		pbtn.custom_minimum_size = Vector2(24, 24)
		pbtn.focus_mode = Control.FOCUS_NONE
		pbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		pbtn.add_theme_font_override("font", FONT_UI_BOLD)
		pbtn.add_theme_font_size_override("font_size", 11)
		var cap_p := p
		pbtn.pressed.connect(func() -> void:
			_play_sfx("ui_click")
			_bag_page = cap_p
			_selected_bag_item = {}
			_update_page_button_visuals()
			_refresh_bag_grid()
		)
		page_row.add_child(pbtn)
		_page_buttons.append(pbtn)

	# Grade 4×5 (20 slots)
	var grid := GridContainer.new()
	grid.columns = BAG_COLS
	grid.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	grid.add_theme_constant_override("h_separation", 4)
	grid.add_theme_constant_override("v_separation", 4)
	body_v.add_child(grid)

	_bag_slot_nodes.clear()
	for i in range(BAG_PAGE_SIZE):
		var cell := _BagCell.new(self, i)
		grid.add_child(cell)
		_bag_slot_nodes.append(cell)

	# Barra inferior: ZED | <moeda> <valor> [Lixeira]
	var footer := PanelContainer.new()
	footer.custom_minimum_size = Vector2(0, 28)
	var fsb := StyleBoxFlat.new()
	fsb.bg_color = Color(0.10, 0.11, 0.14, 0.96)
	fsb.border_color = Color(0.32, 0.34, 0.40, 0.90)
	fsb.set_border_width_all(1)
	fsb.set_corner_radius_all(4)
	fsb.content_margin_left = 6.0
	fsb.content_margin_right = 4.0
	footer.add_theme_stylebox_override("panel", fsb)
	body_v.add_child(footer)

	var frow := HBoxContainer.new()
	frow.add_theme_constant_override("separation", 6)
	footer.add_child(frow)

	var ztag := Label.new()
	ztag.text = "ZED |"
	ztag.add_theme_font_override("font", FONT_UI_BOLD)
	ztag.add_theme_font_size_override("font_size", 11)
	ztag.add_theme_color_override("font_color", Color(1.0, 0.86, 0.34, 1.0))
	ztag.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	frow.add_child(ztag)

	var coin_dot := Panel.new()
	coin_dot.custom_minimum_size = Vector2(14, 14)
	coin_dot.size_flags_vertical = Control.SIZE_SHRINK_CENTER
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(1.0, 0.78, 0.14, 1.0)
	csb.border_color = Color(0.55, 0.32, 0.04, 1.0)
	csb.set_border_width_all(1)
	csb.set_corner_radius_all(7)
	coin_dot.add_theme_stylebox_override("panel", csb)
	frow.add_child(coin_dot)

	_zed_value_label = Label.new()
	_zed_value_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_zed_value_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_zed_value_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_zed_value_label.add_theme_font_override("font", FONT_UI_BOLD)
	_zed_value_label.add_theme_font_size_override("font_size", 11)
	_zed_value_label.add_theme_color_override("font_color", Color(1.0, 0.90, 0.42, 1.0))
	_zed_value_label.text = "0"
	frow.add_child(_zed_value_label)

	_trash_btn = Button.new()
	_trash_btn.text = "🗑"
	_trash_btn.tooltip_text = "Descartar item selecionado no chão (ou arraste o item até aqui)"
	_trash_btn.custom_minimum_size = Vector2(24, 22)
	_trash_btn.focus_mode = Control.FOCUS_NONE
	_trash_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_trash_btn.pressed.connect(_on_drop_trash_pressed)
	_trash_btn.set_drag_forwarding(Callable(), _can_drop_on_trash, _drop_on_trash)
	frow.add_child(_trash_btn)

	_build_drop_confirm_overlay()
	_update_tab_visuals()
	_update_page_button_visuals()


func _build_drop_confirm_overlay() -> void:
	_drop_overlay = Panel.new()
	_drop_overlay.visible = false
	_drop_overlay.z_index = 20
	_drop_overlay.set_anchors_preset(Control.PRESET_FULL_RECT)
	var ov_sb := StyleBoxFlat.new()
	ov_sb.bg_color = Color(0.03, 0.04, 0.06, 0.78)
	ov_sb.set_corner_radius_all(12)
	_drop_overlay.add_theme_stylebox_override("panel", ov_sb)
	add_child(_drop_overlay)

	var card := PanelContainer.new()
	card.set_anchors_preset(Control.PRESET_CENTER)
	card.offset_left = -114.0
	card.offset_top = -76.0
	card.offset_right = 114.0
	card.offset_bottom = 76.0
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.14, 0.16, 0.22, 0.98)
	csb.border_color = Color(0.96, 0.74, 0.28, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(8)
	csb.content_margin_left = 10.0
	csb.content_margin_right = 10.0
	csb.content_margin_top = 10.0
	csb.content_margin_bottom = 10.0
	card.add_theme_stylebox_override("panel", csb)
	_drop_overlay.add_child(card)

	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 8)
	card.add_child(v)

	var ttl := Label.new()
	ttl.text = "Descartar Item?"
	ttl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	ttl.add_theme_font_override("font", FONT_UI_DISP)
	ttl.add_theme_font_size_override("font_size", 13)
	ttl.add_theme_color_override("font_color", Color(1.0, 0.86, 0.36, 1.0))
	v.add_child(ttl)

	_drop_desc_lbl = Label.new()
	_drop_desc_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_drop_desc_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_drop_desc_lbl.add_theme_font_override("font", FONT_UI_REG)
	_drop_desc_lbl.add_theme_font_size_override("font_size", 10)
	_drop_desc_lbl.add_theme_color_override("font_color", Color(0.94, 0.96, 1.0, 1.0))
	v.add_child(_drop_desc_lbl)

	_drop_qty_row = HBoxContainer.new()
	_drop_qty_row.alignment = BoxContainer.ALIGNMENT_CENTER
	var qlbl := Label.new()
	qlbl.text = "Qtd:"
	qlbl.add_theme_font_size_override("font_size", 11)
	_drop_qty_spin = SpinBox.new()
	_drop_qty_spin.min_value = 1
	_drop_qty_spin.max_value = 999
	_drop_qty_spin.custom_minimum_size = Vector2(72, 24)
	_drop_qty_row.add_child(qlbl)
	_drop_qty_row.add_child(_drop_qty_spin)
	v.add_child(_drop_qty_row)

	var brow := HBoxContainer.new()
	brow.alignment = BoxContainer.ALIGNMENT_CENTER
	brow.add_theme_constant_override("separation", 8)
	var ok_btn := Button.new()
	ok_btn.text = "Confirmar"
	ok_btn.custom_minimum_size = Vector2(88, 26)
	ok_btn.pressed.connect(_on_drop_modal_confirm)
	var cn_btn := Button.new()
	cn_btn.text = "Cancelar"
	cn_btn.custom_minimum_size = Vector2(88, 26)
	cn_btn.pressed.connect(_on_drop_modal_cancel)
	brow.add_child(ok_btn)
	brow.add_child(cn_btn)
	v.add_child(brow)


func _update_tab_visuals() -> void:
	if _tab_item_btn == null or _tab_equip_btn == null:
		return
	var act_sb := StyleBoxFlat.new()
	act_sb.bg_color = Color(1.0, 0.68, 0.14, 1.0)
	act_sb.border_color = Color(0.55, 0.30, 0.04, 1.0)
	act_sb.set_border_width_all(1)
	act_sb.set_corner_radius_all(6)

	var inact_sb := StyleBoxFlat.new()
	inact_sb.bg_color = Color(0.76, 0.77, 0.80, 1.0)
	inact_sb.border_color = Color(0.50, 0.52, 0.56, 1.0)
	inact_sb.set_border_width_all(1)
	inact_sb.set_corner_radius_all(6)

	var item_act := (_active_tab == "item")
	_tab_item_btn.add_theme_stylebox_override("normal", act_sb if item_act else inact_sb)
	_tab_item_btn.add_theme_stylebox_override("hover", act_sb)
	_tab_item_btn.add_theme_color_override("font_color", Color(0.10, 0.06, 0.02, 1.0) if item_act else Color(0.28, 0.30, 0.34, 1.0))

	_tab_equip_btn.add_theme_stylebox_override("normal", act_sb if not item_act else inact_sb)
	_tab_equip_btn.add_theme_stylebox_override("hover", act_sb)
	_tab_equip_btn.add_theme_color_override("font_color", Color(0.10, 0.06, 0.02, 1.0) if not item_act else Color(0.28, 0.30, 0.34, 1.0))


func _update_page_button_visuals() -> void:
	for i in range(_page_buttons.size()):
		var b := _page_buttons[i]
		var act := (i == _bag_page)
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.14, 0.15, 0.18, 1.0)
		sb.border_color = Color(1.0, 0.82, 0.18, 1.0) if act else Color(0.70, 0.72, 0.76, 0.85)
		sb.set_border_width_all(2 if act else 1)
		sb.set_corner_radius_all(12)
		b.add_theme_stylebox_override("normal", sb)
		b.add_theme_stylebox_override("hover", sb)
		b.add_theme_stylebox_override("pressed", sb)
		b.add_theme_color_override("font_color", Color(1.0, 0.88, 0.32, 1.0) if act else Color(0.92, 0.94, 0.98, 0.92))


# ==============================================================================
# API Pública (compatível com Hud / HMR)
# ==============================================================================

func open_window(tab: String = "") -> void:
	if not tab.is_empty():
		open_tab(tab)
	var was_open := visible
	visible = true
	if _drop_overlay != null:
		_drop_overlay.visible = false
	_clamp_to_viewport()
	refresh_all()
	move_to_front()
	if not was_open:
		_play_sfx("ui_popup_open")


func close_window() -> void:
	if not visible:
		return
	visible = false
	if _drop_overlay != null:
		_drop_overlay.visible = false
	_selected_bag_item = {}
	_hide_tooltip()
	_play_sfx("ui_popup_close")
	closed.emit()


func toggle_window(tab: String = "") -> void:
	if visible:
		if not tab.is_empty():
			var norm := "equip" if tab.to_lower() in ["equip", "equipment", "equipamentos", "e"] else "item"
			if norm != _active_tab:
				open_tab(norm)
				return
		close_window()
	else:
		open_window(tab)


func is_open() -> bool:
	return visible


func open_tab(tab_name: String) -> void:
	var norm := tab_name.to_lower().strip_edges()
	if norm in ["equip", "equipment", "equipamentos", "e"]:
		_active_tab = "equip"
	else:
		_active_tab = "item"
	_bag_page = 0
	_selected_bag_item = {}
	_update_tab_visuals()
	_update_page_button_visuals()
	_refresh_bag_grid()


func refresh_all() -> void:
	if not is_node_ready() or _bag_slot_nodes.is_empty():
		return
	_refresh_bag_grid()
	_refresh_footer()


func _load_optional_catalog_and_tooltip() -> void:
	if ResourceLoader.exists("res://scripts/data/item_catalog.gd"):
		var sc: Variant = load("res://scripts/data/item_catalog.gd")
		if sc != null:
			_item_catalog_script = sc
			if _item_catalog_script.has_method("ensure_loaded"):
				_item_catalog_script.ensure_loaded()
	if _tooltip_node == null and ResourceLoader.exists("res://scenes/ui/ItemTooltip.tscn"):
		var packed: Variant = load("res://scenes/ui/ItemTooltip.tscn")
		if packed is PackedScene:
			var inst := (packed as PackedScene).instantiate()
			if inst is Control:
				_tooltip_node = inst as Control
				_tooltip_node.z_index = 140
				_tooltip_node.top_level = true
				_tooltip_node.visible = false
				add_child(_tooltip_node)
				_tooltip_owned = true


func _connect_signals() -> void:
	if GameState.has_signal("inventory_updated"):
		GameState.inventory_updated.connect(_on_inventory_updated)
	if GameState.has_signal("state_updated"):
		GameState.state_updated.connect(_on_state_updated)


func _disconnect_signals() -> void:
	if GameState.has_signal("inventory_updated") and GameState.inventory_updated.is_connected(_on_inventory_updated):
		GameState.inventory_updated.disconnect(_on_inventory_updated)
	if GameState.has_signal("state_updated") and GameState.state_updated.is_connected(_on_state_updated):
		GameState.state_updated.disconnect(_on_state_updated)


func _on_inventory_updated() -> void:
	_selected_bag_item = {}
	refresh_all()


func _on_state_updated() -> void:
	if visible:
		_refresh_footer()


func _get_all_inventory_items() -> Array:
	if not GameState.inventory_items.is_empty():
		return GameState.inventory_items
	var raw: Variant = GameState.self_player.get("items", [])
	return raw if raw is Array else []


func _refresh_bag_grid() -> void:
	var all_items := _get_all_inventory_items()
	var container := 2 if _active_tab == "equip" else 3
	var by_slot: Dictionary = {}
	for entry_v in all_items:
		if not (entry_v is Dictionary):
			continue
		var it: Dictionary = entry_v
		if int(it.get("container", -1)) != container:
			continue
		by_slot[int(it.get("slot", 0))] = it

	var base_slot := _bag_page * BAG_PAGE_SIZE
	for i in range(_bag_slot_nodes.size()):
		var cell: _BagCell = _bag_slot_nodes[i]
		var real_slot := base_slot + i
		cell.target_container = container
		cell.target_bag_slot = real_slot
		cell.item_data = by_slot.get(real_slot, {})
		cell.is_selected = _is_selected_match(cell.item_data)
		cell.update_visual()


func _is_selected_match(it: Dictionary) -> bool:
	if _selected_bag_item.is_empty() or it.is_empty():
		return false
	return int(_selected_bag_item.get("container", -1)) == int(it.get("container", -2)) and int(_selected_bag_item.get("slot", -1)) == int(it.get("slot", -2))


func _refresh_footer() -> void:
	if _zed_value_label != null:
		_zed_value_label.text = _format_thousands(int(GameState.self_player.get("zed", 0)))


func _on_title_drag_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		if event.pressed:
			_dragging_window = true
			_drag_offset = get_global_mouse_position() - global_position
			move_to_front()
		else:
			_dragging_window = false
	elif event is InputEventMouseMotion and _dragging_window:
		global_position = get_global_mouse_position() - _drag_offset
		_clamp_to_viewport()


func _clamp_to_viewport() -> void:
	var vp := get_viewport_rect().size
	if vp.x <= 0.0 or vp.y <= 0.0:
		vp = Vector2(1024, 768)
	position.x = clampf(position.x, 4.0, maxf(4.0, vp.x - size.x - 4.0))
	position.y = clampf(position.y, 4.0, maxf(4.0, vp.y - size.y - 4.0))


func _on_slot_left_click(slot_ctrl: _BagCell, double_click: bool) -> void:
	var now_ms := Time.get_ticks_msec()
	var click_key := "%d:%d" % [slot_ctrl.target_container, slot_ctrl.target_bag_slot]
	var is_double := double_click or (click_key == _last_click_key and (now_ms - _last_click_time_msec) <= 360)
	_last_click_time_msec = now_ms
	_last_click_key = click_key

	if is_double and not slot_ctrl.item_data.is_empty():
		_activate_bag_item(slot_ctrl.item_data)
		_selected_bag_item = {}
		_refresh_bag_grid()
		return

	if _selected_bag_item.is_empty():
		if not slot_ctrl.item_data.is_empty():
			_play_sfx("ui_click")
			_selected_bag_item = slot_ctrl.item_data.duplicate(true)
			_refresh_bag_grid()
	else:
		var src_cont := int(_selected_bag_item.get("container", -1))
		var src_slot := int(_selected_bag_item.get("slot", -1))
		if src_cont == slot_ctrl.target_container and src_slot != slot_ctrl.target_bag_slot:
			_send_move(src_cont, src_slot, slot_ctrl.target_bag_slot)
		_selected_bag_item = {}
		_refresh_bag_grid()


func _on_slot_right_click(slot_ctrl: _BagCell) -> void:
	if slot_ctrl.item_data.is_empty():
		return
	_activate_bag_item(slot_ctrl.item_data)
	_selected_bag_item = {}
	_refresh_bag_grid()


func _handle_drop_on_slot(target: _BagCell, drag_data: Dictionary) -> void:
	var item: Dictionary = drag_data.get("item", {})
	if item.is_empty():
		return
	var src_cont := int(item.get("container", -1))
	var src_slot := int(item.get("slot", -1))
	if src_cont == target.target_container and src_slot != target.target_bag_slot:
		_send_move(src_cont, src_slot, target.target_bag_slot)


func _activate_bag_item(item: Dictionary) -> void:
	var iid := int(item.get("item_id", 0))
	var cont := int(item.get("container", 3))
	if cont == 2:
		_send_equip(item)
	elif _is_item_consumable(iid) or (iid >= 4480 and iid <= 4838):
		_send_use(item)


func _send_move(container: int, from_slot: int, to_slot: int) -> void:
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_inventory_move"):
		NetworkClient.send_inventory_move(container, from_slot, to_slot)


func _send_equip(item: Dictionary) -> void:
	_play_sfx("ui_click")
	var from_cont := int(item.get("container", 2))
	var from_slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	var iid := int(item.get("item_id", 0))
	var target_slot := int(_get_item_def(iid).get("slot_no", 0))
	if NetworkClient.has_method("send_inventory_equip"):
		NetworkClient.send_inventory_equip(from_cont, from_slot, target_slot, uid, false)


func _send_use(item: Dictionary) -> void:
	_play_sfx("ui_click")
	var cont := int(item.get("container", 3))
	var slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	var iid := int(item.get("item_id", 0))
	if NetworkClient.has_method("send_inventory_use"):
		NetworkClient.send_inventory_use(cont, slot, uid, iid)


func _on_drop_trash_pressed() -> void:
	if _selected_bag_item.is_empty():
		return
	_open_drop_confirm(_selected_bag_item)


func _can_drop_on_trash(_at_position: Vector2, data: Variant) -> bool:
	return data is Dictionary and str(data.get("kind", "")) == "inventory_item" and str(data.get("source", "")) == "bag"


func _drop_on_trash(_at_position: Vector2, data: Variant) -> void:
	if data is Dictionary:
		_open_drop_confirm(data.get("item", {}))


func _open_drop_confirm(item: Dictionary) -> void:
	if item.is_empty() or _drop_overlay == null:
		return
	_pending_drop_item = item.duplicate(true)
	var iid := int(item.get("item_id", 0))
	var cnt := maxi(1, int(item.get("count", 1)))
	_drop_desc_lbl.text = "Descartar \"%s\" (x%d) no chão?" % [_resolve_item_name(iid), cnt]
	_drop_qty_row.visible = cnt > 1
	_drop_qty_spin.min_value = 1
	_drop_qty_spin.max_value = cnt
	_drop_qty_spin.value = cnt
	_drop_overlay.visible = true
	_hide_tooltip()
	_play_sfx("ui_popup_open")


func _on_drop_modal_confirm() -> void:
	if _pending_drop_item.is_empty():
		_drop_overlay.visible = false
		return
	var cont := int(_pending_drop_item.get("container", 3))
	var slot := int(_pending_drop_item.get("slot", 0))
	var uid := int(_pending_drop_item.get("uid", 0))
	var max_cnt := maxi(1, int(_pending_drop_item.get("count", 1)))
	var amt := clampi(int(round(_drop_qty_spin.value)), 1, max_cnt) if max_cnt > 1 else 1
	_drop_overlay.visible = false
	_pending_drop_item = {}
	_selected_bag_item = {}
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_inventory_drop"):
		NetworkClient.send_inventory_drop(cont, slot, amt, uid, 0)


func _on_drop_modal_cancel() -> void:
	if _drop_overlay != null:
		_drop_overlay.visible = false
	_pending_drop_item = {}
	_play_sfx("ui_popup_close")


func _on_slot_hovered(slot_ctrl: _BagCell, pos: Vector2) -> void:
	if slot_ctrl.item_data.is_empty() or _tooltip_node == null:
		_hide_tooltip()
		return
	var iid := int(slot_ctrl.item_data.get("item_id", 0))
	if iid > 0 and _tooltip_node.has_method("show_item"):
		_tooltip_node.show_item(iid, pos, slot_ctrl.item_data)


func _on_slot_hover_moved(slot_ctrl: _BagCell, pos: Vector2) -> void:
	if slot_ctrl.item_data.is_empty() or _tooltip_node == null or not _tooltip_node.visible:
		return
	if _tooltip_node.has_method("move_to"):
		_tooltip_node.move_to(pos)


func _hide_tooltip() -> void:
	if _tooltip_node != null and _tooltip_node.has_method("hide_tooltip"):
		_tooltip_node.hide_tooltip()


func _get_item_def(item_id: int) -> Dictionary:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item"):
		var d: Variant = _item_catalog_script.get_item(item_id)
		if d is Dictionary and not d.is_empty():
			return d
	if GameState.items_catalog.has(item_id) and GameState.items_catalog[item_id] is Dictionary:
		return GameState.items_catalog[item_id]
	return {}


func _resolve_item_name(item_id: int) -> String:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item_name"):
		return str(_item_catalog_script.get_item_name(item_id))
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var n := str(d.get("name_ptbr", d.get("name", "")))
		if not n.is_empty():
			return n
	return "Item #%d" % item_id


func _resolve_item_icon(item_id: int) -> Texture2D:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_icon"):
		var tex: Variant = _item_catalog_script.get_icon(item_id)
		if tex is Texture2D:
			return tex as Texture2D
	if _fallback_icon_cache.has(item_id):
		return _fallback_icon_cache[item_id]
	var path := str(FALLBACK_STARTER_ICONS.get(item_id, ""))
	if path.is_empty():
		var d := _get_item_def(item_id)
		path = str(d.get("icon_path", d.get("icon", "")))
	if not path.is_empty() and ResourceLoader.exists(path):
		var loaded: Variant = load(path)
		if loaded is Texture2D:
			_fallback_icon_cache[item_id] = loaded
			return loaded as Texture2D
	return null


func _is_item_consumable(item_id: int) -> bool:
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var cat := str(d.get("category", "")).to_lower()
		if cat == "consume" or cat == "consumable":
			return true
		if int(d.get("hp_restore", 0)) > 0 or int(d.get("mp_restore", 0)) > 0:
			return true
		if cat in ["equip", "etc", "card", "zed"]:
			return false
	return KNOWN_CONSUMABLE_IDS.has(item_id)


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


func _play_sfx(key: String) -> void:
	if AudioManager != null and AudioManager.has_method("play_sfx"):
		AudioManager.play_sfx(key)

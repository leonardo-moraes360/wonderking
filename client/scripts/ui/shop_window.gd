class_name ShopWindow
extends Control

## Janela clássica de Loja lado a lado em 3 painéis (paridade Wonder King 2010, frame_658393, PT-BR, anti-P2W):
## - Esquerda: "Loja" (catálogo com filtro Ver Tudo / Por Classe + botão Comprar em cada linha)
## - Centro: Carrinho "Lista de Compra" (5×2) + "Lista de Venda" (5×2) + saldo líquido ± + Trocar | Limpar | Cancelar
## - Direita: Bolsa "Itens | Equip." (5 páginas 1..5, grade 4×5, ZED) — clique num item para adicionar à Lista de Venda
## Mantém o retrato do mercador (ex.: Jena) visível abaixo no canto inferior esquerdo!

signal closed

const TOOLTIP_SCENE_PATH := "res://scenes/ui/ItemTooltip.tscn"
const ITEM_CATALOG_SCRIPT_PATH := "res://scripts/data/item_catalog.gd"
const FALLBACK_ICON_PATH := "res://assets/items/starter_wooden_club.png"
const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const FONT_STAT_BM: Font = preload("res://assets/fonts/bitmap/font_hud_stat_white.fnt")
const TEX_CLOSE_N: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_normal.png")
const TEX_CLOSE_H: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_hover.png")
const TEX_CLOSE_P: Texture2D = preload("res://assets/ui/inventory/inv_btn_close_pressed.png")

const CART_SLOTS := 10 # 5×2
const BAG_COLS := 4
const BAG_ROWS := 5
const BAG_PAGE_SIZE := 20
const BAG_MAX_PAGES := 5

var _npc_id: int = 0
var _shop_data: Dictionary = {}
var _filter_by_class: bool = false
var _bag_tab: String = "item" # "item" (3) | "equip" (2)
var _bag_page: int = 0

var _buy_cart: Array[Dictionary] = []  # [{shop_index, item_id, cost, qty, name_ptbr}]
var _sell_cart: Array[Dictionary] = [] # [{uid, container, slot, item_id, unit_price, qty, max_qty}]

var _catalog_list: VBoxContainer = null
var _filter_all_btn: Button = null
var _filter_class_btn: Button = null
var _buy_total_lbl: Label = null
var _sell_total_lbl: Label = null
var _net_total_lbl: Label = null
var _buy_cart_cells: Array[Button] = []
var _sell_cart_cells: Array[Button] = []
var _trade_btn: Button = null
var _bag_tab_item_btn: Button = null
var _bag_tab_equip_btn: Button = null
var _bag_page_btns: Array[Button] = []
var _bag_cells: Array[Button] = []
var _bag_zed_lbl: Label = null

var _tooltip: Control = null
var _item_catalog_script: GDScript = null


func _ready() -> void:
	visible = false
	_init_optional_helpers()
	_build_three_panel_ui()
	if GameState != null:
		GameState.inventory_updated.connect(_on_state_refreshed)
		GameState.state_updated.connect(_on_state_refreshed)


func _exit_tree() -> void:
	_hide_tooltip()
	if GameState != null:
		if GameState.inventory_updated.is_connected(_on_state_refreshed):
			GameState.inventory_updated.disconnect(_on_state_refreshed)
		if GameState.state_updated.is_connected(_on_state_refreshed):
			GameState.state_updated.disconnect(_on_state_refreshed)


func _unhandled_input(event: InputEvent) -> void:
	if not visible:
		return
	if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
		close_window()
		get_viewport().set_input_as_handled()


func _init_optional_helpers() -> void:
	if ResourceLoader.exists(ITEM_CATALOG_SCRIPT_PATH):
		var sc: Resource = load(ITEM_CATALOG_SCRIPT_PATH)
		if sc is GDScript:
			_item_catalog_script = sc as GDScript
	if ResourceLoader.exists(TOOLTIP_SCENE_PATH):
		var res: Resource = load(TOOLTIP_SCENE_PATH)
		if res is PackedScene:
			var inst: Node = (res as PackedScene).instantiate()
			if inst is Control:
				_tooltip = inst as Control
				_tooltip.visible = false
				_tooltip.z_index = 200
				add_child(_tooltip)


func _make_outer_sb() -> StyleBoxFlat:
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


func _make_wood_sb() -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.46, 0.25, 0.08, 1.0)
	sb.border_color = Color(0.28, 0.14, 0.04, 1.0)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(8)
	sb.content_margin_left = 5.0
	sb.content_margin_right = 5.0
	sb.content_margin_top = 5.0
	sb.content_margin_bottom = 5.0
	return sb


func _make_dark_inner_sb() -> StyleBoxFlat:
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.24, 0.25, 0.28, 0.96)
	sb.border_color = Color(0.10, 0.10, 0.12, 1.0)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(6)
	sb.content_margin_left = 6.0
	sb.content_margin_right = 6.0
	sb.content_margin_top = 6.0
	sb.content_margin_bottom = 6.0
	return sb


func _make_orange_btn(txt: String, min_w: float) -> Button:
	var btn := Button.new()
	btn.text = txt
	btn.custom_minimum_size = Vector2(min_w, 24)
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 11)
	btn.add_theme_color_override("font_color", Color(0.14, 0.06, 0.02, 1.0))
	var n := StyleBoxFlat.new()
	n.bg_color = Color(0.98, 0.62, 0.10, 1.0)
	n.border_color = Color(0.32, 0.14, 0.02, 1.0)
	n.set_border_width_all(1)
	n.set_corner_radius_all(5)
	var h := n.duplicate()
	h.bg_color = Color(1.0, 0.72, 0.22, 1.0)
	btn.add_theme_stylebox_override("normal", n)
	btn.add_theme_stylebox_override("hover", h)
	btn.add_theme_stylebox_override("pressed", h)
	return btn


func _build_three_panel_ui() -> void:
	# =========================================================================
	# PAINEL 1 (Esquerda): Catálogo da Loja (frame_658393 esquerda)
	# =========================================================================
	var shop_panel := PanelContainer.new()
	shop_panel.name = "ShopCatalogPanel"
	shop_panel.position = Vector2(138.0, 72.0)
	shop_panel.size = Vector2(334.0, 344.0)
	shop_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	shop_panel.add_theme_stylebox_override("panel", _make_outer_sb())
	add_child(shop_panel)

	var sv := VBoxContainer.new()
	sv.add_theme_constant_override("separation", 6)
	shop_panel.add_child(sv)

	var shdr := HBoxContainer.new()
	var stab := PanelContainer.new()
	var st_sb := StyleBoxFlat.new()
	st_sb.bg_color = Color(1.0, 0.68, 0.12, 1.0)
	st_sb.border_color = Color(0.55, 0.30, 0.04, 1.0)
	st_sb.set_border_width_all(1)
	st_sb.set_corner_radius_all(6)
	st_sb.content_margin_left = 14.0
	st_sb.content_margin_right = 14.0
	st_sb.content_margin_top = 2.0
	st_sb.content_margin_bottom = 2.0
	stab.add_theme_stylebox_override("panel", st_sb)
	var slbl := Label.new()
	slbl.text = "Loja"
	slbl.add_theme_font_override("font", FONT_UI_DISP)
	slbl.add_theme_font_size_override("font_size", 13)
	slbl.add_theme_color_override("font_color", Color(0.12, 0.06, 0.02, 1.0))
	stab.add_child(slbl)
	shdr.add_child(stab)
	sv.add_child(shdr)

	var swood := PanelContainer.new()
	swood.size_flags_vertical = Control.SIZE_EXPAND_FILL
	swood.add_theme_stylebox_override("panel", _make_wood_sb())
	sv.add_child(swood)

	var sdark := PanelContainer.new()
	sdark.add_theme_stylebox_override("panel", _make_dark_inner_sb())
	swood.add_child(sdark)

	var scv := VBoxContainer.new()
	scv.add_theme_constant_override("separation", 6)
	sdark.add_child(scv)

	# Filtro: Ver Tudo | Por Classe
	var frow := HBoxContainer.new()
	frow.alignment = BoxContainer.ALIGNMENT_CENTER
	frow.add_theme_constant_override("separation", 10)
	_filter_all_btn = Button.new()
	_filter_all_btn.text = "● Ver Tudo"
	_filter_all_btn.focus_mode = Control.FOCUS_NONE
	_filter_all_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_filter_all_btn.add_theme_font_override("font", FONT_UI_BOLD)
	_filter_all_btn.add_theme_font_size_override("font_size", 11)
	_filter_all_btn.pressed.connect(func() -> void:
		_filter_by_class = false
		_play_sfx("ui_click")
		_rebuild_catalog()
	)
	_filter_class_btn = Button.new()
	_filter_class_btn.text = "○ Por Classe"
	_filter_class_btn.focus_mode = Control.FOCUS_NONE
	_filter_class_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_filter_class_btn.add_theme_font_override("font", FONT_UI_BOLD)
	_filter_class_btn.add_theme_font_size_override("font_size", 11)
	_filter_class_btn.pressed.connect(func() -> void:
		_filter_by_class = true
		_play_sfx("ui_click")
		_rebuild_catalog()
	)
	frow.add_child(_filter_all_btn)
	frow.add_child(_filter_class_btn)
	scv.add_child(frow)

	var scroll := ScrollContainer.new()
	scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
	scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	scv.add_child(scroll)

	_catalog_list = VBoxContainer.new()
	_catalog_list.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_catalog_list.add_theme_constant_override("separation", 5)
	scroll.add_child(_catalog_list)

	# =========================================================================
	# PAINEL 2 (Centro): Carrinho Lista de Compra / Lista de Venda
	# =========================================================================
	var cart_panel := PanelContainer.new()
	cart_panel.name = "ShopCartPanel"
	cart_panel.position = Vector2(478.0, 72.0)
	cart_panel.size = Vector2(272.0, 376.0)
	cart_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	cart_panel.add_theme_stylebox_override("panel", _make_outer_sb())
	add_child(cart_panel)

	var cv := VBoxContainer.new()
	cv.add_theme_constant_override("separation", 5)
	cart_panel.add_child(cv)

	var chdr := HBoxContainer.new()
	var ctitle := Label.new()
	ctitle.text = "Negociação"
	ctitle.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	ctitle.add_theme_font_override("font", FONT_UI_DISP)
	ctitle.add_theme_font_size_override("font_size", 12)
	ctitle.add_theme_color_override("font_color", Color(0.18, 0.12, 0.06, 1.0))
	chdr.add_child(ctitle)

	var close_x := TextureButton.new()
	close_x.custom_minimum_size = Vector2(22, 22)
	close_x.focus_mode = Control.FOCUS_NONE
	close_x.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_x.texture_normal = TEX_CLOSE_N
	close_x.texture_hover = TEX_CLOSE_H
	close_x.texture_pressed = TEX_CLOSE_P
	close_x.ignore_texture_size = true
	close_x.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
	close_x.pressed.connect(close_window)
	chdr.add_child(close_x)
	cv.add_child(chdr)

	var cwood := PanelContainer.new()
	cwood.size_flags_vertical = Control.SIZE_EXPAND_FILL
	cwood.add_theme_stylebox_override("panel", _make_wood_sb())
	cv.add_child(cwood)

	var cdark := PanelContainer.new()
	cdark.add_theme_stylebox_override("panel", _make_dark_inner_sb())
	cwood.add_child(cdark)

	var cart_v := VBoxContainer.new()
	cart_v.add_theme_constant_override("separation", 6)
	cdark.add_child(cart_v)

	# Lista de Compra
	var buy_hdr := HBoxContainer.new()
	var bh_lbl := _make_light_label("Lista de Compra", 11, true)
	bh_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_buy_total_lbl = _make_light_label("0", 11, true)
	_buy_total_lbl.add_theme_color_override("font_color", Color(1.0, 0.84, 0.34, 1.0))
	buy_hdr.add_child(bh_lbl)
	buy_hdr.add_child(_buy_total_lbl)
	cart_v.add_child(buy_hdr)

	var buy_grid := GridContainer.new()
	buy_grid.columns = 5
	buy_grid.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	buy_grid.add_theme_constant_override("h_separation", 4)
	buy_grid.add_theme_constant_override("v_separation", 4)
	cart_v.add_child(buy_grid)
	_buy_cart_cells.clear()
	for i in range(CART_SLOTS):
		var slot_btn := _create_grid_slot_button(42)
		var ci := i
		slot_btn.pressed.connect(func() -> void: _remove_from_buy_cart(ci))
		buy_grid.add_child(slot_btn)
		_buy_cart_cells.append(slot_btn)

	# Lista de Venda
	var sell_hdr := HBoxContainer.new()
	var sh_lbl := _make_light_label("Lista de Venda", 11, true)
	sh_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_sell_total_lbl = _make_light_label("0", 11, true)
	_sell_total_lbl.add_theme_color_override("font_color", Color(0.55, 0.96, 0.64, 1.0))
	sell_hdr.add_child(sh_lbl)
	sell_hdr.add_child(_sell_total_lbl)
	cart_v.add_child(sell_hdr)

	var sell_grid := GridContainer.new()
	sell_grid.columns = 5
	sell_grid.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	sell_grid.add_theme_constant_override("h_separation", 4)
	sell_grid.add_theme_constant_override("v_separation", 4)
	cart_v.add_child(sell_grid)
	_sell_cart_cells.clear()
	for i in range(CART_SLOTS):
		var slot_btn := _create_grid_slot_button(42)
		var ci := i
		slot_btn.pressed.connect(func() -> void: _remove_from_sell_cart(ci))
		sell_grid.add_child(slot_btn)
		_sell_cart_cells.append(slot_btn)

	# Saldo líquido (±)
	var net_row := HBoxContainer.new()
	var net_tag := _make_light_label("± Zed", 11, true)
	net_tag.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_net_total_lbl = _make_light_label("0", 11, true)
	_net_total_lbl.add_theme_color_override("font_color", Color(0.55, 0.96, 0.64, 1.0))
	net_row.add_child(net_tag)
	net_row.add_child(_net_total_lbl)
	cart_v.add_child(net_row)

	# Botões: Trocar | Limpar | Cancelar
	var act_row := HBoxContainer.new()
	act_row.alignment = BoxContainer.ALIGNMENT_CENTER
	act_row.add_theme_constant_override("separation", 6)
	_trade_btn = _make_orange_btn("Trocar", 72)
	_trade_btn.pressed.connect(_execute_trade)
	var reset_btn := _make_orange_btn("Limpar", 72)
	reset_btn.pressed.connect(_clear_carts)
	var cancel_btn := _make_orange_btn("Cancelar", 72)
	cancel_btn.pressed.connect(close_window)
	act_row.add_child(_trade_btn)
	act_row.add_child(reset_btn)
	act_row.add_child(cancel_btn)
	cart_v.add_child(act_row)

	# =========================================================================
	# PAINEL 3 (Direita): Bolsa de Itens integrada (frame_658393 direita)
	# =========================================================================
	var bag_panel := PanelContainer.new()
	bag_panel.name = "ShopBagPanel"
	bag_panel.position = Vector2(758.0, 248.0)
	bag_panel.size = Vector2(252.0, 368.0)
	bag_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	bag_panel.add_theme_stylebox_override("panel", _make_outer_sb())
	add_child(bag_panel)

	var bv := VBoxContainer.new()
	bv.add_theme_constant_override("separation", 6)
	bag_panel.add_child(bv)

	var bhdr := HBoxContainer.new()
	bhdr.add_theme_constant_override("separation", 4)
	_bag_tab_item_btn = Button.new()
	_bag_tab_item_btn.text = "Itens"
	_bag_tab_item_btn.custom_minimum_size = Vector2(68, 24)
	_bag_tab_item_btn.focus_mode = Control.FOCUS_NONE
	_bag_tab_item_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_bag_tab_item_btn.add_theme_font_override("font", FONT_UI_DISP)
	_bag_tab_item_btn.add_theme_font_size_override("font_size", 11)
	_bag_tab_item_btn.pressed.connect(func() -> void:
		_bag_tab = "item"
		_bag_page = 0
		_play_sfx("ui_click")
		_refresh_bag_panel()
	)
	_bag_tab_equip_btn = Button.new()
	_bag_tab_equip_btn.text = "Equip."
	_bag_tab_equip_btn.custom_minimum_size = Vector2(68, 24)
	_bag_tab_equip_btn.focus_mode = Control.FOCUS_NONE
	_bag_tab_equip_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_bag_tab_equip_btn.add_theme_font_override("font", FONT_UI_DISP)
	_bag_tab_equip_btn.add_theme_font_size_override("font_size", 11)
	_bag_tab_equip_btn.pressed.connect(func() -> void:
		_bag_tab = "equip"
		_bag_page = 0
		_play_sfx("ui_click")
		_refresh_bag_panel()
	)
	bhdr.add_child(_bag_tab_item_btn)
	bhdr.add_child(_bag_tab_equip_btn)
	bv.add_child(bhdr)

	var bwood := PanelContainer.new()
	bwood.size_flags_vertical = Control.SIZE_EXPAND_FILL
	bwood.add_theme_stylebox_override("panel", _make_wood_sb())
	bv.add_child(bwood)

	var bdark := PanelContainer.new()
	bdark.add_theme_stylebox_override("panel", _make_dark_inner_sb())
	bwood.add_child(bdark)

	var binner := VBoxContainer.new()
	binner.add_theme_constant_override("separation", 6)
	bdark.add_child(binner)

	var bpages := HBoxContainer.new()
	bpages.alignment = BoxContainer.ALIGNMENT_CENTER
	bpages.add_theme_constant_override("separation", 8)
	binner.add_child(bpages)
	_bag_page_btns.clear()
	for p in range(BAG_MAX_PAGES):
		var pb := Button.new()
		pb.text = str(p + 1)
		pb.custom_minimum_size = Vector2(22, 22)
		pb.focus_mode = Control.FOCUS_NONE
		pb.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		pb.add_theme_font_override("font", FONT_UI_BOLD)
		pb.add_theme_font_size_override("font_size", 10)
		var cp := p
		pb.pressed.connect(func() -> void:
			_bag_page = cp
			_play_sfx("ui_click")
			_refresh_bag_panel()
		)
		bpages.add_child(pb)
		_bag_page_btns.append(pb)

	var bgrid := GridContainer.new()
	bgrid.columns = BAG_COLS
	bgrid.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	bgrid.add_theme_constant_override("h_separation", 4)
	bgrid.add_theme_constant_override("v_separation", 4)
	binner.add_child(bgrid)
	_bag_cells.clear()
	for i in range(BAG_PAGE_SIZE):
		var cell := _create_grid_slot_button(46)
		var bi := i
		cell.pressed.connect(func() -> void: _on_bag_cell_clicked(bi))
		bgrid.add_child(cell)
		_bag_cells.append(cell)

	var bfoot := HBoxContainer.new()
	var ztag := _make_light_label("ZED |", 11, true)
	ztag.add_theme_color_override("font_color", Color(1.0, 0.86, 0.34, 1.0))
	_bag_zed_lbl = _make_light_label("0", 11, true)
	_bag_zed_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_bag_zed_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_bag_zed_lbl.add_theme_color_override("font_color", Color(1.0, 0.90, 0.42, 1.0))
	bfoot.add_child(ztag)
	bfoot.add_child(_bag_zed_lbl)
	binner.add_child(bfoot)


func _make_light_label(txt: String, fsize: int, bold: bool) -> Label:
	var lbl := Label.new()
	lbl.text = txt
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.add_theme_font_override("font", FONT_UI_BOLD if bold else FONT_UI_REG)
	lbl.add_theme_font_size_override("font_size", fsize)
	lbl.add_theme_color_override("font_color", Color(0.95, 0.96, 1.0, 1.0))
	return lbl


func _create_grid_slot_button(sz: int) -> Button:
	var btn := Button.new()
	btn.custom_minimum_size = Vector2(sz, sz)
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.13, 0.14, 0.17, 0.96)
	sb.border_color = Color(0.04, 0.04, 0.06, 1.0)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(6)
	var hsb := sb.duplicate()
	hsb.border_color = Color(1.0, 0.80, 0.24, 1.0)
	btn.add_theme_stylebox_override("normal", sb)
	btn.add_theme_stylebox_override("hover", hsb)
	btn.add_theme_stylebox_override("pressed", hsb)

	var icon := TextureRect.new()
	icon.name = "Icon"
	icon.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	icon.set_anchors_preset(Control.PRESET_FULL_RECT)
	icon.offset_left = 4
	icon.offset_top = 4
	icon.offset_right = -4
	icon.offset_bottom = -4
	icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
	btn.add_child(icon)

	var cnt := Label.new()
	cnt.name = "Count"
	cnt.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	cnt.set_anchors_preset(Control.PRESET_BOTTOM_WIDE)
	cnt.offset_top = -15
	cnt.offset_right = -3
	cnt.offset_bottom = -2
	cnt.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	cnt.add_theme_font_override("font", FONT_STAT_BM)
	cnt.add_theme_font_size_override("font_size", 10)
	cnt.mouse_filter = Control.MOUSE_FILTER_IGNORE
	btn.add_child(cnt)
	return btn


# ==============================================================================
# API Pública
# ==============================================================================

func open_window() -> void:
	if _npc_id <= 0:
		open_for_npc(529)
		return
	visible = true
	refresh_all()
	_play_sfx("ui_popup_open")


func open_for_npc(npc_id: int, shop_data: Dictionary = {}) -> void:
	_npc_id = npc_id
	if not shop_data.is_empty():
		_shop_data = shop_data.duplicate(true)
	elif GameState != null and GameState.has_method("get_shop_for_npc"):
		var fetched: Dictionary = GameState.get_shop_for_npc(npc_id)
		if fetched.is_empty() and GameState.has_method("reload_optional_catalogs"):
			GameState.reload_optional_catalogs()
			fetched = GameState.get_shop_for_npc(npc_id)
		_shop_data = fetched.duplicate(true)
	else:
		_shop_data = {}

	_buy_cart.clear()
	_sell_cart.clear()
	_filter_by_class = false
	_bag_tab = "item"
	_bag_page = 0
	visible = true
	refresh_all()
	_play_sfx("ui_popup_open")


func close_window() -> void:
	if not visible:
		return
	visible = false
	_buy_cart.clear()
	_sell_cart.clear()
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
	if not is_node_ready():
		return
	_rebuild_catalog()
	_refresh_carts()
	_refresh_bag_panel()


func _on_state_refreshed() -> void:
	if visible:
		_refresh_bag_panel()
		_refresh_carts()


func _rebuild_catalog() -> void:
	if _catalog_list == null:
		return
	for c in _catalog_list.get_children():
		c.queue_free()

	if _filter_all_btn != null and _filter_class_btn != null:
		_filter_all_btn.text = ("● Ver Tudo" if not _filter_by_class else "○ Ver Tudo")
		_filter_class_btn.text = ("● Por Classe" if _filter_by_class else "○ Por Classe")

	var shop_items: Array = _shop_data.get("items", [])
	var player_cid := int(GameState.self_player.get("class_id", 1))
	for idx in range(shop_items.size()):
		var entry: Dictionary = shop_items[idx]
		var iid := int(entry.get("item_id", 0))
		if _filter_by_class and GameState.items_catalog.has(iid):
			var req_cls := int(GameState.items_catalog[iid].get("class_req", 0))
			if req_cls > 0 and req_cls != player_cid:
				continue
		var cost := int(entry.get("cost", 0))
		var nm := _get_item_name_ptbr(iid, str(entry.get("name_ptbr", entry.get("name_en", ""))))

		var row := PanelContainer.new()
		row.custom_minimum_size = Vector2(0, 48)
		var rsb := StyleBoxFlat.new()
		rsb.bg_color = Color(0.10, 0.11, 0.14, 0.96)
		rsb.border_color = Color(0.28, 0.30, 0.36, 0.85)
		rsb.set_border_width_all(1)
		rsb.set_corner_radius_all(8)
		rsb.content_margin_left = 6.0
		rsb.content_margin_right = 6.0
		rsb.content_margin_top = 4.0
		rsb.content_margin_bottom = 4.0
		row.add_theme_stylebox_override("panel", rsb)

		var h := HBoxContainer.new()
		h.add_theme_constant_override("separation", 8)
		row.add_child(h)

		var icon_box := PanelContainer.new()
		icon_box.custom_minimum_size = Vector2(38, 38)
		var isb := StyleBoxFlat.new()
		isb.bg_color = Color(0.16, 0.17, 0.20, 1.0)
		isb.border_color = Color(0.75, 0.78, 0.84, 0.85)
		isb.set_border_width_all(1)
		isb.set_corner_radius_all(6)
		icon_box.add_theme_stylebox_override("panel", isb)
		var ic := TextureRect.new()
		ic.texture = _get_item_icon(iid)
		ic.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		ic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		ic.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		icon_box.add_child(ic)
		h.add_child(icon_box)

		var txt_v := VBoxContainer.new()
		txt_v.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		txt_v.alignment = BoxContainer.ALIGNMENT_CENTER
		var nl := _make_light_label(nm, 11, true)
		var pl := _make_light_label("Preço: %d" % cost, 10, false)
		pl.add_theme_color_override("font_color", Color(0.92, 0.94, 0.98, 0.92))
		txt_v.add_child(nl)
		txt_v.add_child(pl)
		h.add_child(txt_v)

		var buy_btn := Button.new()
		buy_btn.text = "Comprar"
		buy_btn.custom_minimum_size = Vector2(72, 28)
		buy_btn.size_flags_vertical = Control.SIZE_SHRINK_CENTER
		buy_btn.focus_mode = Control.FOCUS_NONE
		buy_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		buy_btn.add_theme_font_override("font", FONT_UI_BOLD)
		buy_btn.add_theme_font_size_override("font_size", 11)
		buy_btn.add_theme_color_override("font_color", Color(1, 1, 1, 1))
		var bsb := StyleBoxFlat.new()
		bsb.bg_color = Color(0.14, 0.15, 0.18, 1.0)
		bsb.border_color = Color(0.90, 0.92, 0.96, 0.95)
		bsb.set_border_width_all(2)
		bsb.set_corner_radius_all(12)
		var bsb_h := bsb.duplicate()
		bsb_h.border_color = Color(1.0, 0.80, 0.24, 1.0)
		buy_btn.add_theme_stylebox_override("normal", bsb)
		buy_btn.add_theme_stylebox_override("hover", bsb_h)
		buy_btn.add_theme_stylebox_override("pressed", bsb_h)
		var cap_idx := int(entry.get("shop_index", idx))
		var cap_iid := iid
		var cap_cost := cost
		var cap_nm := nm
		buy_btn.pressed.connect(func() -> void:
			var add_q := 5 if Input.is_key_pressed(KEY_SHIFT) else 1
			_add_to_buy_cart(cap_idx, cap_iid, cap_cost, cap_nm, add_q)
		)
		h.add_child(buy_btn)
		_catalog_list.add_child(row)


func _add_to_buy_cart(shop_index: int, item_id: int, cost: int, nm: String, qty: int) -> void:
	_play_sfx("ui_click")
	for entry in _buy_cart:
		if int(entry["shop_index"]) == shop_index and int(entry["item_id"]) == item_id:
			entry["qty"] = mini(99, int(entry["qty"]) + qty)
			_refresh_carts()
			return
	if _buy_cart.size() >= CART_SLOTS:
		return
	_buy_cart.append({
		"shop_index": shop_index,
		"item_id": item_id,
		"cost": cost,
		"qty": qty,
		"name_ptbr": nm,
	})
	_refresh_carts()


func _remove_from_buy_cart(slot_idx: int) -> void:
	if slot_idx < 0 or slot_idx >= _buy_cart.size():
		return
	_play_sfx("ui_click")
	_buy_cart[slot_idx]["qty"] = int(_buy_cart[slot_idx]["qty"]) - 1
	if int(_buy_cart[slot_idx]["qty"]) <= 0:
		_buy_cart.remove_at(slot_idx)
	_refresh_carts()


func _add_to_sell_cart(item: Dictionary) -> void:
	var uid := int(item.get("uid", 0))
	var cont := int(item.get("container", 3))
	var sl := int(item.get("slot", 0))
	var iid := int(item.get("item_id", 0))
	var max_q := maxi(1, int(item.get("count", 1)))
	var unit_p := _get_item_sell_price(iid)
	_play_sfx("ui_click")
	for entry in _sell_cart:
		if int(entry["container"]) == cont and int(entry["slot"]) == sl and int(entry["uid"]) == uid:
			if int(entry["qty"]) < max_q:
				entry["qty"] = int(entry["qty"]) + 1
			_refresh_carts()
			return
	if _sell_cart.size() >= CART_SLOTS:
		return
	_sell_cart.append({
		"uid": uid,
		"container": cont,
		"slot": sl,
		"item_id": iid,
		"unit_price": unit_p,
		"qty": 1,
		"max_qty": max_q,
	})
	_refresh_carts()


func _remove_from_sell_cart(slot_idx: int) -> void:
	if slot_idx < 0 or slot_idx >= _sell_cart.size():
		return
	_play_sfx("ui_click")
	_sell_cart[slot_idx]["qty"] = int(_sell_cart[slot_idx]["qty"]) - 1
	if int(_sell_cart[slot_idx]["qty"]) <= 0:
		_sell_cart.remove_at(slot_idx)
	_refresh_carts()


func _clear_carts() -> void:
	_play_sfx("ui_click")
	_buy_cart.clear()
	_sell_cart.clear()
	_refresh_carts()


func _refresh_carts() -> void:
	var buy_total := 0
	for i in range(_buy_cart_cells.size()):
		var btn := _buy_cart_cells[i]
		var ic := btn.get_node("Icon") as TextureRect
		var cl := btn.get_node("Count") as Label
		if i < _buy_cart.size():
			var e := _buy_cart[i]
			ic.texture = _get_item_icon(int(e["item_id"]))
			cl.text = str(int(e["qty"]))
			btn.tooltip_text = "%s ×%d (%d Zed) — clique para remover" % [str(e["name_ptbr"]), int(e["qty"]), int(e["cost"]) * int(e["qty"])]
			buy_total += int(e["cost"]) * int(e["qty"])
		else:
			ic.texture = null
			cl.text = ""
			btn.tooltip_text = ""

	var sell_total := 0
	for i in range(_sell_cart_cells.size()):
		var btn := _sell_cart_cells[i]
		var ic := btn.get_node("Icon") as TextureRect
		var cl := btn.get_node("Count") as Label
		if i < _sell_cart.size():
			var e := _sell_cart[i]
			ic.texture = _get_item_icon(int(e["item_id"]))
			cl.text = str(int(e["qty"]))
			btn.tooltip_text = "%s ×%d (+%d Zed) — clique para remover" % [_get_item_name_ptbr(int(e["item_id"])), int(e["qty"]), int(e["unit_price"]) * int(e["qty"])]
			sell_total += int(e["unit_price"]) * int(e["qty"])
		else:
			ic.texture = null
			cl.text = ""
			btn.tooltip_text = ""

	if _buy_total_lbl != null:
		_buy_total_lbl.text = str(buy_total)
	if _sell_total_lbl != null:
		_sell_total_lbl.text = str(sell_total)
	var net := sell_total - buy_total
	if _net_total_lbl != null:
		_net_total_lbl.text = ("%+d" % net) if net != 0 else "0"
		_net_total_lbl.add_theme_color_override("font_color", Color(0.55, 0.96, 0.64, 1.0) if net >= 0 else Color(1.0, 0.45, 0.42, 1.0))
	if _trade_btn != null:
		var zed := int(GameState.self_player.get("zed", 0))
		_trade_btn.disabled = (_buy_cart.is_empty() and _sell_cart.is_empty()) or (zed + net < 0)


func _execute_trade() -> void:
	if _npc_id <= 0 or NetworkClient == null:
		return
	if _buy_cart.is_empty() and _sell_cart.is_empty():
		return
	_play_sfx("ui_click")
	for b in _buy_cart:
		if NetworkClient.has_method("send_shop_buy"):
			NetworkClient.send_shop_buy(_npc_id, int(b["shop_index"]), int(b["qty"]))
	for s in _sell_cart:
		if NetworkClient.has_method("send_shop_sell"):
			NetworkClient.send_shop_sell(_npc_id, int(s["container"]), int(s["slot"]), int(s["qty"]), int(s["uid"]))
	_buy_cart.clear()
	_sell_cart.clear()
	_refresh_carts()


func _refresh_bag_panel() -> void:
	if _bag_zed_lbl != null:
		_bag_zed_lbl.text = str(int(GameState.self_player.get("zed", 0)))
	# Atualiza estilos das abas e páginas
	var act_sb := StyleBoxFlat.new()
	act_sb.bg_color = Color(1.0, 0.68, 0.14, 1.0)
	act_sb.set_corner_radius_all(6)
	var inact_sb := StyleBoxFlat.new()
	inact_sb.bg_color = Color(0.76, 0.77, 0.80, 1.0)
	inact_sb.set_corner_radius_all(6)
	var item_act := (_bag_tab == "item")
	_bag_tab_item_btn.add_theme_stylebox_override("normal", act_sb if item_act else inact_sb)
	_bag_tab_equip_btn.add_theme_stylebox_override("normal", act_sb if not item_act else inact_sb)
	for i in range(_bag_page_btns.size()):
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.14, 0.15, 0.18, 1.0)
		sb.border_color = Color(1.0, 0.82, 0.18, 1.0) if i == _bag_page else Color(0.70, 0.72, 0.76, 0.85)
		sb.set_border_width_all(2 if i == _bag_page else 1)
		sb.set_corner_radius_all(11)
		_bag_page_btns[i].add_theme_stylebox_override("normal", sb)

	var container := 2 if _bag_tab == "equip" else 3
	var by_slot: Dictionary = {}
	for it in GameState.get_inventory_items_by_container(container):
		if it is Dictionary:
			by_slot[int(it.get("slot", 0))] = it
	var base := _bag_page * BAG_PAGE_SIZE
	for i in range(_bag_cells.size()):
		var btn := _bag_cells[i]
		var ic := btn.get_node("Icon") as TextureRect
		var cl := btn.get_node("Count") as Label
		var it: Dictionary = by_slot.get(base + i, {})
		btn.set_meta("bag_item", it)
		if not it.is_empty():
			var iid := int(it.get("item_id", 0))
			ic.texture = _get_item_icon(iid)
			var cnt := int(it.get("count", 1))
			cl.text = str(cnt) if cnt > 1 else ""
			btn.tooltip_text = "%s — clique para adicionar à Lista de Venda" % _get_item_name_ptbr(iid)
		else:
			ic.texture = null
			cl.text = ""
			btn.tooltip_text = ""


func _on_bag_cell_clicked(cell_idx: int) -> void:
	if cell_idx < 0 or cell_idx >= _bag_cells.size():
		return
	var it: Variant = _bag_cells[cell_idx].get_meta("bag_item", {})
	if it is Dictionary and not (it as Dictionary).is_empty():
		_add_to_sell_cart(it as Dictionary)


func _get_item_icon(item_id: int) -> Texture2D:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_icon"):
		var tex: Variant = _item_catalog_script.call("get_icon", item_id)
		if tex is Texture2D:
			return tex
	if GameState != null and GameState.items_catalog.has(item_id):
		var p := str(GameState.items_catalog[item_id].get("icon_path", GameState.items_catalog[item_id].get("icon", "")))
		if not p.is_empty() and ResourceLoader.exists(p):
			return load(p)
	if ResourceLoader.exists(FALLBACK_ICON_PATH):
		return load(FALLBACK_ICON_PATH)
	return null


func _get_item_name_ptbr(item_id: int, fallback: String = "") -> String:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item_name"):
		var nm: String = str(_item_catalog_script.call("get_item_name", item_id))
		if not nm.is_empty() and not nm.begins_with("Item #"):
			return nm
	if GameState != null and GameState.items_catalog.has(item_id):
		var nm2 := str(GameState.items_catalog[item_id].get("name_ptbr", ""))
		if not nm2.is_empty():
			return nm2
	return fallback if not fallback.is_empty() else ("Item #%d" % item_id)


func _get_item_sell_price(item_id: int) -> int:
	if GameState != null and GameState.items_catalog.has(item_id):
		var d: Dictionary = GameState.items_catalog[item_id]
		if int(d.get("sell_price", 0)) > 0:
			return int(d["sell_price"])
		if str(d.get("category", "etc")) == "equip":
			var lv := float(d.get("level_req", 1))
			return int(round((lv * (lv - 1.0) + 30.0) / 10.0)) * 10
	return 10


func _hide_tooltip() -> void:
	if _tooltip != null and _tooltip.has_method("hide_tooltip"):
		_tooltip.call("hide_tooltip")


func _play_sfx(key: String) -> void:
	if AudioManager != null and AudioManager.has_method("play_sfx"):
		AudioManager.play_sfx(key)

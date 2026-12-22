class_name ShopWindow
extends Control

## Janela de Loja NPC 2× HD em PT-BR (Mapas 302/303: Jena, Shue, Adell Schmit,
## Affalo Schmit, Chef Tom, Dozer). Estritamente anti-P2W (zero aba Cash).
##
## Contrato esperado por Hud / TutorialWorld (@integrator):
##   - signal closed
##   - open_window()
##   - open_for_npc(npc_id: int, shop_data: Dictionary = {})
##   - close_window()
##   - toggle_window()
##   - is_open() -> bool

signal closed

const TOOLTIP_SCENE_PATH := "res://scenes/ui/ItemTooltip.tscn"
const ITEM_CATALOG_SCRIPT_PATH := "res://scripts/data/item_catalog.gd"
const FALLBACK_POTION_ICON_PATH := "res://assets/items/starter_wooden_club.png"
const SLOT_CELL_TEX: Texture2D = preload("res://assets/ui/inventory/inv_slot_cell_normal.png")
const FONT_UI_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const PANEL_SIZE := Vector2(580.0, 496.0)

@onready var window_panel: Control = %WindowPanel
@onready var header_bar: Control = %HeaderBar
@onready var title_label: Label = %TitleLabel
@onready var close_btn: BaseButton = %CloseBtn
@onready var portrait_rect: TextureRect = %PortraitRect
@onready var merchant_greeting_label: Label = %MerchantGreetingLabel
@onready var zed_value_label: Label = %ZedValueLabel
@onready var buy_tab_btn: Button = %BuyTabBtn
@onready var sell_tab_btn: Button = %SellTabBtn
@onready var items_list: VBoxContainer = %ItemsList
@onready var empty_label: Label = %EmptyLabel
@onready var selected_name_label: Label = %SelectedNameLabel
@onready var qty_minus_btn: Button = %QtyMinusBtn
@onready var qty_spin: SpinBox = %QtySpin
@onready var qty_plus_btn: Button = %QtyPlusBtn
@onready var qty_x5_btn: Button = %QtyX5Btn
@onready var qty_x10_btn: Button = %QtyX10Btn
@onready var total_label: Label = %TotalLabel
@onready var action_btn: Button = %ActionBtn
@onready var status_label: Label = %StatusLabel

var _npc_id: int = 0
var _shop_data: Dictionary = {}
var _mode: String = "buy" # "buy" | "sell"
var _selected_index: int = -1
var _sell_entries: Array[Dictionary] = []
var _row_buttons: Array[Button] = []
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO
var _tooltip: Control = null
var _item_catalog_script: GDScript = null
var _awaiting_reason: String = ""


func _ready() -> void:
	visible = false
	close_btn.pressed.connect(close_window)
	buy_tab_btn.pressed.connect(func() -> void: _set_mode("buy"))
	sell_tab_btn.pressed.connect(func() -> void: _set_mode("sell"))
	qty_minus_btn.pressed.connect(func() -> void: qty_spin.value = maxf(1.0, qty_spin.value - 1.0))
	qty_plus_btn.pressed.connect(func() -> void: qty_spin.value = minf(qty_spin.max_value, qty_spin.value + 1.0))
	qty_x5_btn.pressed.connect(func() -> void: qty_spin.value = minf(qty_spin.max_value, 5.0))
	qty_x10_btn.pressed.connect(func() -> void:
		if _mode == "sell":
			qty_spin.value = qty_spin.max_value
		else:
			qty_spin.value = minf(qty_spin.max_value, 10.0)
	)
	qty_spin.value_changed.connect(func(_v: float) -> void: _update_action_summary())
	action_btn.pressed.connect(_on_action_pressed)
	header_bar.gui_input.connect(_on_header_gui_input)

	_init_optional_drops_helpers()

	if GameState != null:
		GameState.inventory_updated.connect(_on_state_refreshed)
		GameState.state_updated.connect(_on_state_refreshed)
	if NetworkClient != null and NetworkClient.has_signal("inventory_update"):
		NetworkClient.inventory_update.connect(_on_network_inventory_update)


func _exit_tree() -> void:
	_hide_tooltip()
	if GameState != null:
		if GameState.inventory_updated.is_connected(_on_state_refreshed):
			GameState.inventory_updated.disconnect(_on_state_refreshed)
		if GameState.state_updated.is_connected(_on_state_refreshed):
			GameState.state_updated.disconnect(_on_state_refreshed)
	if NetworkClient != null and NetworkClient.has_signal("inventory_update"):
		if NetworkClient.inventory_update.is_connected(_on_network_inventory_update):
			NetworkClient.inventory_update.disconnect(_on_network_inventory_update)


func _init_optional_drops_helpers() -> void:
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


func _unhandled_input(event: InputEvent) -> void:
	if not visible:
		return
	if event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
		close_window()
		get_viewport().set_input_as_handled()


func _on_header_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		if event.pressed:
			_dragging = true
			_drag_offset = get_global_mouse_position() - window_panel.global_position
		else:
			_dragging = false
	elif event is InputEventMouseMotion and _dragging:
		var vp_size := get_viewport_rect().size
		var target := get_global_mouse_position() - _drag_offset
		target.x = clampf(target.x, 8.0, maxf(8.0, vp_size.x - window_panel.size.x - 8.0))
		target.y = clampf(target.y, 8.0, maxf(8.0, vp_size.y - window_panel.size.y - 8.0))
		window_panel.global_position = target


func open_window() -> void:
	if _npc_id <= 0:
		# Fallback útil para inspeção / abertura direta na loja da Jena (529)
		open_for_npc(529)
		return
	visible = true
	_center_panel()
	_refresh_all()
	if AudioManager != null:
		AudioManager.play_sfx("ui_popup_open")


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

	var npc_def: Dictionary = GameState.get_npc_def(npc_id) if GameState != null else {}
	var merchant_name := str(_shop_data.get("merchant_name_ptbr", npc_def.get("name_ptbr", "Mercador")))
	title_label.text = str(_shop_data.get("name_ptbr", "Loja de %s" % merchant_name))
	merchant_greeting_label.text = str(
		_shop_data.get("greeting_ptbr", npc_def.get("greeting_ptbr", "Bem-vindo! Escolha itens para comprar ou vender."))
	)

	var portrait_path := str(_shop_data.get("portrait", npc_def.get("portrait", "")))
	if not portrait_path.is_empty() and ResourceLoader.exists(portrait_path):
		portrait_rect.texture = load(portrait_path)
		portrait_rect.visible = true
	else:
		portrait_rect.texture = null
		portrait_rect.visible = false

	_mode = "buy"
	_selected_index = -1
	_awaiting_reason = ""
	status_label.text = "Selecione um item para negociar."
	status_label.add_theme_color_override("font_color", Color(0.76, 0.86, 0.98))

	visible = true
	_center_panel()
	_refresh_all()
	if AudioManager != null:
		AudioManager.play_sfx("ui_popup_open")


func close_window() -> void:
	if not visible:
		return
	visible = false
	_dragging = false
	_hide_tooltip()
	if AudioManager != null:
		AudioManager.play_sfx("ui_popup_close")
	closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()


func is_open() -> bool:
	return visible


func _center_panel() -> void:
	var vp_size := get_viewport_rect().size
	if vp_size.x <= 0.0 or vp_size.y <= 0.0:
		vp_size = Vector2(1024.0, 768.0)
	window_panel.size = PANEL_SIZE
	var px := floorf((vp_size.x - PANEL_SIZE.x) * 0.5)
	var py := floorf((vp_size.y - PANEL_SIZE.y) * 0.46)
	window_panel.position = Vector2(
		clampf(px, 8.0, maxf(8.0, vp_size.x - PANEL_SIZE.x - 8.0)),
		clampf(py, 8.0, maxf(8.0, vp_size.y - PANEL_SIZE.y - 8.0))
	)


func refresh_all() -> void:
	if visible:
		_refresh_all()


func _set_mode(new_mode: String) -> void:
	if _mode == new_mode:
		return
	_mode = new_mode
	_selected_index = -1
	_hide_tooltip()
	if AudioManager != null:
		AudioManager.play_sfx("ui_click")
	_refresh_all()


func _on_state_refreshed() -> void:
	if not visible:
		return
	_refresh_zed()
	if _mode == "sell":
		_rebuild_list()
	_update_action_summary()


func _on_network_inventory_update(payload: Dictionary) -> void:
	if not visible:
		return
	var ok := bool(payload.get("ok", false))
	var reason := str(payload.get("reason", ""))
	if not ok:
		var err := str(payload.get("error", "Transação recusada pelo servidor."))
		status_label.text = err
		status_label.add_theme_color_override("font_color", Color(1.0, 0.45, 0.42))
		_awaiting_reason = ""
		return
	if reason == "shop_buy" or _awaiting_reason == "shop_buy":
		status_label.text = "Compra realizada com sucesso!"
		status_label.add_theme_color_override("font_color", Color(0.55, 0.96, 0.62))
		_awaiting_reason = ""
	elif reason == "shop_sell" or _awaiting_reason == "shop_sell":
		status_label.text = "Item vendido com sucesso!"
		status_label.add_theme_color_override("font_color", Color(1.0, 0.88, 0.48))
		_awaiting_reason = ""
	if payload.has("zed"):
		zed_value_label.text = "%d" % int(payload.get("zed", _get_player_zed()))
	call_deferred("_refresh_post_transaction")


func _refresh_post_transaction() -> void:
	if not visible:
		return
	_refresh_zed()
	if _mode == "sell":
		_rebuild_list()
	_update_action_summary()


func _refresh_all() -> void:
	_refresh_zed()
	_update_tab_visuals()
	_rebuild_list()
	_update_action_summary()


func _get_player_zed() -> int:
	if GameState != null and GameState.self_player is Dictionary:
		return int(GameState.self_player.get("zed", 0))
	return 0


func _refresh_zed() -> void:
	zed_value_label.text = "%d" % _get_player_zed()


func _update_tab_visuals() -> void:
	buy_tab_btn.button_pressed = (_mode == "buy")
	sell_tab_btn.button_pressed = (_mode == "sell")
	action_btn.text = "Comprar" if _mode == "buy" else "Vender"
	qty_x10_btn.text = "×10" if _mode == "buy" else "Máx"


func _get_item_icon(item_id: int) -> Texture2D:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_icon"):
		var tex: Variant = _item_catalog_script.call("get_icon", item_id)
		if tex is Texture2D:
			return tex
	if GameState != null and GameState.items_catalog.has(item_id):
		var icon_path := str(GameState.items_catalog[item_id].get("icon_path", ""))
		if not icon_path.is_empty() and ResourceLoader.exists(icon_path):
			return load(icon_path)
	if GameState != null and GameState.starter_items_data.has("items"):
		var raw_it: Variant = GameState.starter_items_data["items"].get(str(item_id))
		if raw_it is Dictionary:
			var sp := str(raw_it.get("icon", ""))
			if not sp.is_empty() and ResourceLoader.exists(sp):
				return load(sp)
	if ResourceLoader.exists(FALLBACK_POTION_ICON_PATH):
		return load(FALLBACK_POTION_ICON_PATH)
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
	if not fallback.is_empty():
		return fallback
	if GameState != null and GameState.starter_items_data.has("items"):
		var raw_it: Variant = GameState.starter_items_data["items"].get(str(item_id))
		if raw_it is Dictionary:
			return str(raw_it.get("name_ptbr", "Item #%d" % item_id))
	return "Item #%d" % item_id


func _get_item_sell_price(item_id: int) -> int:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item"):
		var d: Dictionary = _item_catalog_script.call("get_item", item_id)
		if d.has("sell_price") and int(d["sell_price"]) > 0:
			return int(d["sell_price"])
	if GameState != null and GameState.items_catalog.has(item_id):
		var d2: Dictionary = GameState.items_catalog[item_id]
		if int(d2.get("sell_price", 0)) > 0:
			return int(d2["sell_price"])
		# Fórmula canônica do servidor Go (catalogs.go:141-150)
		var cat := str(d2.get("category", "etc"))
		if cat == "equip":
			var lv := float(d2.get("level_req", 1))
			return int(round((lv * (lv - 1.0) + 30.0) / 10.0)) * 10
	return 20


func _rebuild_list() -> void:
	for c in items_list.get_children():
		items_list.remove_child(c)
		c.queue_free()
	_row_buttons.clear()
	_sell_entries.clear()

	if _mode == "buy":
		var shop_items: Array = _shop_data.get("items", [])
		empty_label.visible = shop_items.is_empty()
		empty_label.text = "Este mercador não possui itens à venda."
		for idx in range(shop_items.size()):
			var entry: Dictionary = shop_items[idx]
			var iid := int(entry.get("item_id", 0))
			var amt := maxi(1, int(entry.get("amount", 1)))
			var cost := int(entry.get("cost", 0))
			var label_name := _get_item_name_ptbr(iid, str(entry.get("name_ptbr", entry.get("name_en", entry.get("item_name", "")))))
			if amt > 1:
				label_name = "%s (×%d)" % [label_name, amt]
			var row := _create_item_row(idx, iid, label_name, "%d Zed" % cost, {
				"buy_price_override": cost,
				"is_shop_buy": true,
				"count": amt,
			})
			items_list.add_child(row)
			_row_buttons.append(row)
		if _selected_index >= shop_items.size():
			_selected_index = -1
	else:
		# Vender: itens das bolsas Equip (2) e Etc (3)
		if GameState != null:
			for cont in [GameState.CONTAINER_EQUIP, GameState.CONTAINER_ETC]:
				for it in GameState.get_inventory_items_by_container(cont):
					if it is Dictionary:
						_sell_entries.append(it)
		empty_label.visible = _sell_entries.is_empty()
		empty_label.text = "Nenhum item disponível para venda na bolsa."
		for idx in range(_sell_entries.size()):
			var inst: Dictionary = _sell_entries[idx]
			var iid := int(inst.get("item_id", 0))
			var cnt := maxi(1, int(inst.get("count", 1)))
			var sell_unit := _get_item_sell_price(iid)
			var nm := _get_item_name_ptbr(iid)
			var disp := "%s ×%d" % [nm, cnt] if cnt > 1 else nm
			var row := _create_item_row(idx, iid, disp, "+%d Zed/un" % sell_unit, {
				"count": cnt,
				"enchant_level": int(inst.get("enchant_level", 0)),
				"rare_type": int(inst.get("rare_type", 0)),
				"options": inst.get("options", []),
				"sell_price_override": sell_unit,
				"is_shop_buy": false,
			})
			items_list.add_child(row)
			_row_buttons.append(row)
		if _selected_index >= _sell_entries.size():
			_selected_index = -1

	if _selected_index < 0 and not _row_buttons.is_empty():
		_select_row(0)
	else:
		_refresh_row_highlights()


func _create_item_row(idx: int, item_id: int, title: String, price_text: String, tooltip_meta: Dictionary) -> Button:
	var btn := Button.new()
	btn.custom_minimum_size = Vector2(0, 48)
	btn.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	btn.toggle_mode = true
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.alignment = HORIZONTAL_ALIGNMENT_LEFT

	var normal_sb := StyleBoxFlat.new()
	normal_sb.bg_color = Color(0.09, 0.12, 0.19, 0.92)
	normal_sb.border_color = Color(0.28, 0.34, 0.48, 0.78)
	normal_sb.set_border_width_all(1)
	normal_sb.set_corner_radius_all(8)

	var hover_sb := normal_sb.duplicate()
	hover_sb.bg_color = Color(0.15, 0.21, 0.32, 0.96)
	hover_sb.border_color = Color(0.86, 0.74, 0.42, 0.92)

	var sel_sb := normal_sb.duplicate()
	sel_sb.bg_color = Color(0.21, 0.27, 0.40, 1.0)
	sel_sb.border_color = Color(1.0, 0.80, 0.30, 1.0)
	sel_sb.set_border_width_all(2)

	btn.add_theme_stylebox_override("normal", normal_sb)
	btn.add_theme_stylebox_override("hover", hover_sb)
	btn.add_theme_stylebox_override("pressed", sel_sb)
	btn.add_theme_stylebox_override("hover_pressed", sel_sb)

	var hbox := HBoxContainer.new()
	hbox.set_anchors_preset(Control.PRESET_FULL_RECT)
	hbox.offset_left = 6
	hbox.offset_right = -12
	hbox.offset_top = 4
	hbox.offset_bottom = -4
	hbox.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hbox.add_theme_constant_override("separation", 10)
	btn.add_child(hbox)

	var icon_frame := TextureRect.new()
	icon_frame.custom_minimum_size = Vector2(40, 40)
	icon_frame.texture = SLOT_CELL_TEX
	icon_frame.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon_frame.stretch_mode = TextureRect.STRETCH_SCALE
	icon_frame.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	icon_frame.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hbox.add_child(icon_frame)

	var icon_box := TextureRect.new()
	icon_box.set_anchors_preset(Control.PRESET_FULL_RECT)
	icon_box.offset_left = 4
	icon_box.offset_top = 4
	icon_box.offset_right = -4
	icon_box.offset_bottom = -4
	icon_box.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon_box.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	icon_box.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	icon_box.texture = _get_item_icon(item_id)
	icon_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	icon_frame.add_child(icon_box)

	var name_lbl := Label.new()
	name_lbl.text = title
	name_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	name_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	name_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	name_lbl.add_theme_font_size_override("font_size", 13)
	name_lbl.add_theme_color_override("font_color", Color(0.96, 0.97, 1.0))
	name_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hbox.add_child(name_lbl)

	var price_lbl := Label.new()
	price_lbl.text = price_text
	price_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	price_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	price_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	price_lbl.add_theme_font_size_override("font_size", 13)
	price_lbl.add_theme_color_override("font_color", Color(1.0, 0.86, 0.36))
	price_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hbox.add_child(price_lbl)

	var captured_idx := idx
	var captured_iid := item_id
	var captured_meta := tooltip_meta
	btn.pressed.connect(func() -> void:
		_select_row(captured_idx)
		if AudioManager != null:
			AudioManager.play_sfx("ui_click")
	)
	btn.gui_input.connect(func(ev: InputEvent) -> void:
		if ev is InputEventMouseButton and ev.pressed and ev.double_click and ev.button_index == MOUSE_BUTTON_LEFT:
			_select_row(captured_idx)
			_on_action_pressed()
		elif ev is InputEventMouseMotion and _tooltip != null and _tooltip.visible:
			if _tooltip.has_method("move_to"):
				_tooltip.call("move_to", get_global_mouse_position())
	)
	btn.mouse_entered.connect(func() -> void:
		_show_tooltip(captured_iid, captured_meta)
	)
	btn.mouse_exited.connect(_hide_tooltip)
	return btn


func _show_tooltip(item_id: int, meta: Dictionary) -> void:
	if _tooltip == null:
		return
	if _tooltip.has_method("show_item"):
		_tooltip.call("show_item", item_id, get_global_mouse_position(), meta)


func _hide_tooltip() -> void:
	if _tooltip != null and _tooltip.has_method("hide_tooltip"):
		_tooltip.call("hide_tooltip")


func _select_row(idx: int) -> void:
	_selected_index = idx
	_refresh_row_highlights()
	qty_spin.value = 1.0
	if _mode == "sell" and idx >= 0 and idx < _sell_entries.size():
		var max_c := maxi(1, int(_sell_entries[idx].get("count", 1)))
		qty_spin.max_value = float(max_c)
	else:
		qty_spin.max_value = 99.0
	_update_action_summary()


func _refresh_row_highlights() -> void:
	for i in range(_row_buttons.size()):
		if is_instance_valid(_row_buttons[i]):
			_row_buttons[i].set_pressed_no_signal(i == _selected_index)


func _update_action_summary() -> void:
	var qty := maxi(1, int(qty_spin.value))
	var zed := _get_player_zed()

	if _mode == "buy":
		var shop_items: Array = _shop_data.get("items", [])
		if _selected_index < 0 or _selected_index >= shop_items.size():
			selected_name_label.text = "Nenhum item selecionado"
			total_label.text = "Total: 0 Zed"
			action_btn.disabled = true
			return
		var entry: Dictionary = shop_items[_selected_index]
		var iid := int(entry.get("item_id", 0))
		var cost := int(entry.get("cost", 0))
		var total_cost := cost * qty
		selected_name_label.text = _get_item_name_ptbr(iid, str(entry.get("name_ptbr", "")))
		total_label.text = "Total: %d Zed" % total_cost
		var can_afford := zed >= total_cost
		total_label.add_theme_color_override("font_color", Color(1.0, 0.88, 0.42) if can_afford else Color(1.0, 0.42, 0.40))
		action_btn.disabled = not can_afford
	else:
		if _selected_index < 0 or _selected_index >= _sell_entries.size():
			selected_name_label.text = "Nenhum item selecionado"
			total_label.text = "Receberá: 0 Zed"
			action_btn.disabled = true
			return
		var inst: Dictionary = _sell_entries[_selected_index]
		var iid := int(inst.get("item_id", 0))
		var max_c := maxi(1, int(inst.get("count", 1)))
		qty_spin.max_value = float(max_c)
		qty = clampi(qty, 1, max_c)
		var payout := _get_item_sell_price(iid) * qty
		selected_name_label.text = _get_item_name_ptbr(iid)
		total_label.text = "Receberá: +%d Zed" % payout
		total_label.add_theme_color_override("font_color", Color(0.58, 0.96, 0.64))
		action_btn.disabled = false


func _on_action_pressed() -> void:
	if _npc_id <= 0 or NetworkClient == null:
		return
	var qty := maxi(1, int(qty_spin.value))

	if _mode == "buy":
		var shop_items: Array = _shop_data.get("items", [])
		if _selected_index < 0 or _selected_index >= shop_items.size():
			return
		var entry: Dictionary = shop_items[_selected_index]
		var shop_idx := int(entry.get("shop_index", _selected_index))
		var total_cost := int(entry.get("cost", 0)) * qty
		if _get_player_zed() < total_cost:
			status_label.text = "Zed insuficiente para esta compra."
			status_label.add_theme_color_override("font_color", Color(1.0, 0.45, 0.42))
			return
		_awaiting_reason = "shop_buy"
		status_label.text = "Enviando compra..."
		status_label.add_theme_color_override("font_color", Color(0.76, 0.88, 1.0))
		if AudioManager != null:
			AudioManager.play_sfx("ui_click")
		if NetworkClient.has_method("send_shop_buy"):
			NetworkClient.send_shop_buy(_npc_id, shop_idx, qty)
	else:
		if _selected_index < 0 or _selected_index >= _sell_entries.size():
			return
		var inst: Dictionary = _sell_entries[_selected_index]
		var container := int(inst.get("container", GameState.CONTAINER_ETC))
		var slot := int(inst.get("slot", 0))
		var uid := int(inst.get("uid", 0))
		var max_c := maxi(1, int(inst.get("count", 1)))
		qty = clampi(qty, 1, max_c)
		_awaiting_reason = "shop_sell"
		status_label.text = "Enviando venda..."
		status_label.add_theme_color_override("font_color", Color(0.76, 0.88, 1.0))
		if AudioManager != null:
			AudioManager.play_sfx("ui_click")
		if NetworkClient.has_method("send_shop_sell"):
			NetworkClient.send_shop_sell(_npc_id, container, slot, qty, uid)

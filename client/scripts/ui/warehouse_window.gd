class_name WarehouseWindow
extends Control

## Janela do Armazém de Lora (Serin, npc_id=14) — paridade Wonder King 2010 (frame_7295068 / #120).
## Conectada diretamente aos handlers autoritativos `warehouse.list`, `warehouse.deposit` e `warehouse.withdraw`.

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const WAREHOUSE_SLOTS := 20

var _npc_id: int = 14
var _warehouse_items: Array = []
var _warehouse_zed: int = 0
var _max_slots: int = WAREHOUSE_SLOTS
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO

var _storage_grid: GridContainer = null
var _bag_list: VBoxContainer = null
var _wh_zed_label: Label = null
var _bag_zed_label: Label = null
var _zed_spin: SpinBox = null


func _ready() -> void:
	visible = false
	custom_minimum_size = Vector2(516, 386)
	size = Vector2(516, 386)
	position = Vector2(254, 152)
	mouse_filter = Control.MOUSE_FILTER_STOP
	z_index = 28
	_build_ui()
	if NetworkClient != null and NetworkClient.has_signal("message_received"):
		if not NetworkClient.message_received.is_connected(_on_network_message):
			NetworkClient.message_received.connect(_on_network_message)
	if GameState != null and GameState.has_signal("inventory_updated"):
		if not GameState.inventory_updated.is_connected(_refresh_bag_list):
			GameState.inventory_updated.connect(_refresh_bag_list)


func _exit_tree() -> void:
	if NetworkClient != null and NetworkClient.has_signal("message_received"):
		if NetworkClient.message_received.is_connected(_on_network_message):
			NetworkClient.message_received.disconnect(_on_network_message)
	if GameState != null and GameState.has_signal("inventory_updated"):
		if GameState.inventory_updated.is_connected(_refresh_bag_list):
			GameState.inventory_updated.disconnect(_refresh_bag_list)


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()

	var outer := Panel.new()
	outer.position = Vector2.ZERO
	outer.size = Vector2(516, 386)
	var osb := StyleBoxFlat.new()
	osb.bg_color = Color(0.97, 0.96, 0.94, 0.99)
	osb.border_color = Color(0.16, 0.14, 0.14, 1.0)
	osb.set_border_width_all(2)
	osb.set_corner_radius_all(10)
	osb.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	osb.shadow_size = 8
	outer.add_theme_stylebox_override("panel", osb)
	add_child(outer)

	var hdr := Panel.new()
	hdr.position = Vector2(8, 6)
	hdr.size = Vector2(500, 26)
	hdr.mouse_default_cursor_shape = Control.CURSOR_MOVE
	var hsb := StyleBoxFlat.new()
	hsb.bg_color = Color(0.98, 0.64, 0.12, 1.0)
	hsb.border_color = Color(0.68, 0.36, 0.04, 1.0)
	hsb.set_border_width_all(1)
	hsb.set_corner_radius_all(8)
	hdr.add_theme_stylebox_override("panel", hsb)
	hdr.gui_input.connect(_on_header_gui_input)
	outer.add_child(hdr)

	var title := Label.new()
	title.text = "Armazém de Lora — Serin"
	title.position = Vector2(12, 2)
	title.size = Vector2(360, 22)
	title.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	title.add_theme_font_override("font", FONT_UI_DISP)
	title.add_theme_font_size_override("font_size", 12)
	title.add_theme_color_override("font_color", Color(0.16, 0.08, 0.02, 1.0))
	title.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hdr.add_child(title)

	var close_btn := Button.new()
	close_btn.text = "✕"
	close_btn.position = Vector2(472, 2)
	close_btn.size = Vector2(22, 22)
	close_btn.focus_mode = Control.FOCUS_NONE
	close_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_btn.add_theme_font_override("font", FONT_UI_BOLD)
	close_btn.add_theme_font_size_override("font_size", 10)
	close_btn.add_theme_color_override("font_color", Color.WHITE)
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.92, 0.44, 0.06, 1.0)
	csb.border_color = Color(0.32, 0.12, 0.02, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(11)
	close_btn.add_theme_stylebox_override("normal", csb)
	close_btn.add_theme_stylebox_override("hover", csb)
	close_btn.pressed.connect(close_window)
	hdr.add_child(close_btn)

	# Painel esquerdo: Armazém da Conta (grade 4x5)
	var left_panel := Panel.new()
	left_panel.position = Vector2(10, 40)
	left_panel.size = Vector2(232, 286)
	var lsb := StyleBoxFlat.new()
	lsb.bg_color = Color(0.16, 0.17, 0.20, 1.0)
	lsb.border_color = Color(0.48, 0.26, 0.08, 1.0)
	lsb.set_border_width_all(3)
	lsb.set_corner_radius_all(8)
	left_panel.add_theme_stylebox_override("panel", lsb)
	outer.add_child(left_panel)

	var lhdr := Label.new()
	lhdr.text = "Armazém (Clique para retirar)"
	lhdr.position = Vector2(10, 8)
	lhdr.size = Vector2(212, 18)
	lhdr.add_theme_font_override("font", FONT_UI_BOLD)
	lhdr.add_theme_font_size_override("font_size", 10)
	lhdr.add_theme_color_override("font_color", Color(1.0, 0.88, 0.36, 1.0))
	left_panel.add_child(lhdr)

	_storage_grid = GridContainer.new()
	_storage_grid.columns = 4
	_storage_grid.position = Vector2(14, 30)
	_storage_grid.size = Vector2(204, 246)
	_storage_grid.add_theme_constant_override("h_separation", 6)
	_storage_grid.add_theme_constant_override("v_separation", 6)
	left_panel.add_child(_storage_grid)

	# Painel direito: Bolsa do Personagem (depositar)
	var right_panel := Panel.new()
	right_panel.position = Vector2(250, 40)
	right_panel.size = Vector2(256, 286)
	right_panel.add_theme_stylebox_override("panel", lsb)
	outer.add_child(right_panel)

	var rhdr := Label.new()
	rhdr.text = "Sua Bolsa (Clique para depositar)"
	rhdr.position = Vector2(10, 8)
	rhdr.size = Vector2(236, 18)
	rhdr.add_theme_font_override("font", FONT_UI_BOLD)
	rhdr.add_theme_font_size_override("font_size", 10)
	rhdr.add_theme_color_override("font_color", Color(0.76, 0.94, 1.0, 1.0))
	right_panel.add_child(rhdr)

	var scroll := ScrollContainer.new()
	scroll.position = Vector2(10, 30)
	scroll.size = Vector2(236, 246)
	scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	right_panel.add_child(scroll)

	_bag_list = VBoxContainer.new()
	_bag_list.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_bag_list.add_theme_constant_override("separation", 4)
	scroll.add_child(_bag_list)

	# Barra inferior de Zed (Depositar / Retirar)
	var zed_bar := HBoxContainer.new()
	zed_bar.position = Vector2(10, 336)
	zed_bar.size = Vector2(496, 38)
	zed_bar.add_theme_constant_override("separation", 8)
	outer.add_child(zed_bar)

	var zv := VBoxContainer.new()
	zv.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_wh_zed_label = Label.new()
	_wh_zed_label.text = "Armazém: 0 Zed"
	_wh_zed_label.add_theme_font_override("font", FONT_UI_BOLD)
	_wh_zed_label.add_theme_font_size_override("font_size", 10)
	_wh_zed_label.add_theme_color_override("font_color", Color(0.38, 0.22, 0.04, 1.0))
	zv.add_child(_wh_zed_label)

	_bag_zed_label = Label.new()
	_bag_zed_label.text = "Bolsa: 0 Zed"
	_bag_zed_label.add_theme_font_override("font", FONT_UI_REG)
	_bag_zed_label.add_theme_font_size_override("font_size", 10)
	_bag_zed_label.add_theme_color_override("font_color", Color(0.24, 0.24, 0.28, 1.0))
	zv.add_child(_bag_zed_label)
	zed_bar.add_child(zv)

	_zed_spin = SpinBox.new()
	_zed_spin.min_value = 0
	_zed_spin.max_value = 99999999
	_zed_spin.step = 100
	_zed_spin.value = 100
	_zed_spin.custom_minimum_size = Vector2(96, 28)
	zed_bar.add_child(_zed_spin)

	var dep_btn := Button.new()
	dep_btn.text = "Depositar Zed"
	dep_btn.custom_minimum_size = Vector2(100, 28)
	dep_btn.focus_mode = Control.FOCUS_NONE
	dep_btn.pressed.connect(func() -> void:
		var amt := int(_zed_spin.value)
		if amt > 0:
			AudioManager.play_sfx("ui_click")
			NetworkClient.send_message("warehouse.deposit", {"npc_id": _npc_id, "zed": amt})
	)
	zed_bar.add_child(dep_btn)

	var wdr_btn := Button.new()
	wdr_btn.text = "Retirar Zed"
	wdr_btn.custom_minimum_size = Vector2(90, 28)
	wdr_btn.focus_mode = Control.FOCUS_NONE
	wdr_btn.pressed.connect(func() -> void:
		var amt := int(_zed_spin.value)
		if amt > 0:
			AudioManager.play_sfx("ui_click")
			NetworkClient.send_message("warehouse.withdraw", {"npc_id": _npc_id, "zed": amt})
	)
	zed_bar.add_child(wdr_btn)


func open_for_npc(npc_id: int = 14) -> void:
	_npc_id = npc_id if npc_id > 0 else 14
	visible = true
	move_to_front()
	AudioManager.play_sfx("ui_popup_open")
	_refresh_storage_grid()
	_refresh_bag_list()
	if NetworkClient != null and NetworkClient.is_ws_connected():
		NetworkClient.send_message("warehouse.list", {"npc_id": _npc_id})


func _on_network_message(msg_type: String, _seq: int, payload: Dictionary) -> void:
	if msg_type != "warehouse.state":
		return
	if not bool(payload.get("ok", false)):
		var err := str(payload.get("error", ""))
		if not err.is_empty():
			GameState.append_notice("warn", err)
		return
	_max_slots = maxi(WAREHOUSE_SLOTS, int(payload.get("max_slots", WAREHOUSE_SLOTS)))
	_warehouse_zed = int(payload.get("warehouse_zed", 0))
	var items_v: Variant = payload.get("items", [])
	_warehouse_items = items_v.duplicate(true) if items_v is Array else []
	_refresh_storage_grid()
	_refresh_bag_list()


func _refresh_storage_grid() -> void:
	if _storage_grid == null:
		return
	for c in _storage_grid.get_children():
		c.queue_free()

	var by_slot: Dictionary = {}
	for it_v in _warehouse_items:
		if it_v is Dictionary:
			by_slot[int(it_v.get("slot", 0))] = it_v

	for s_idx in range(WAREHOUSE_SLOTS):
		var slot_btn := Button.new()
		slot_btn.custom_minimum_size = Vector2(45, 43)
		slot_btn.focus_mode = Control.FOCUS_NONE
		slot_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var ssb := StyleBoxFlat.new()
		ssb.bg_color = Color(0.10, 0.11, 0.14, 0.96)
		ssb.border_color = Color(0.40, 0.42, 0.48, 0.90)
		ssb.set_border_width_all(1)
		ssb.set_corner_radius_all(5)
		slot_btn.add_theme_stylebox_override("normal", ssb)
		slot_btn.add_theme_stylebox_override("hover", ssb)

		if by_slot.has(s_idx):
			var it: Dictionary = by_slot[s_idx]
			var iid := int(it.get("item_id", 0))
			var uid := int(it.get("uid", 0))
			var cnt := maxi(1, int(it.get("count", 1)))
			var nm := _resolve_item_name(iid)
			slot_btn.tooltip_text = "%s ×%d — Clique para retirar" % [nm, cnt]
			var tex := _resolve_item_icon(iid)
			if tex != null:
				var tr := TextureRect.new()
				tr.texture = tex
				tr.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
				tr.set_anchors_preset(Control.PRESET_FULL_RECT)
				tr.offset_left = 5
				tr.offset_top = 4
				tr.offset_right = -5
				tr.offset_bottom = -4
				tr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				tr.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
				tr.mouse_filter = Control.MOUSE_FILTER_IGNORE
				slot_btn.add_child(tr)
			else:
				slot_btn.text = nm.left(3)
				slot_btn.add_theme_font_size_override("font_size", 9)
			if cnt > 1:
				var ql := Label.new()
				ql.text = str(cnt)
				ql.position = Vector2(18, 26)
				ql.size = Vector2(24, 14)
				ql.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
				ql.add_theme_font_override("font", FONT_UI_BOLD)
				ql.add_theme_font_size_override("font_size", 9)
				ql.add_theme_color_override("font_color", Color.WHITE)
				ql.add_theme_color_override("font_outline_color", Color.BLACK)
				ql.add_theme_constant_override("outline_size", 2)
				ql.mouse_filter = Control.MOUSE_FILTER_IGNORE
				slot_btn.add_child(ql)
			var cap_uid := uid
			var cap_cnt := cnt
			slot_btn.pressed.connect(func() -> void:
				AudioManager.play_sfx("ui_click")
				NetworkClient.send_message("warehouse.withdraw", {
					"npc_id": _npc_id,
					"item_uid": cap_uid,
					"count": cap_cnt,
					"target_slot": -1,
					"zed": 0,
				})
			)
		else:
			slot_btn.disabled = true
		_storage_grid.add_child(slot_btn)

	if _wh_zed_label != null:
		_wh_zed_label.text = "Armazém: %s Zed" % _format_thousands(_warehouse_zed)


func _refresh_bag_list() -> void:
	if _bag_zed_label != null:
		_bag_zed_label.text = "Bolsa: %s Zed" % _format_thousands(int(GameState.self_player.get("zed", 0)))
	if _bag_list == null:
		return
	for c in _bag_list.get_children():
		c.queue_free()

	var count_shown := 0
	for it_v in GameState.inventory_items:
		if not (it_v is Dictionary):
			continue
		var it: Dictionary = it_v
		var cont := int(it.get("container", 3))
		if cont == 0:
			continue # Não deposita itens atualmente equipados
		var iid := int(it.get("item_id", 0))
		var uid := int(it.get("uid", 0))
		var cnt := maxi(1, int(it.get("count", 1)))
		if uid <= 0:
			continue
		count_shown += 1

		var btn := Button.new()
		btn.alignment = HORIZONTAL_ALIGNMENT_LEFT
		btn.custom_minimum_size = Vector2(0, 26)
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		btn.text = "  %s (×%d)" % [_resolve_item_name(iid), cnt]
		btn.add_theme_font_override("font", FONT_UI_REG)
		btn.add_theme_font_size_override("font_size", 10)
		btn.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
		var bsb := StyleBoxFlat.new()
		bsb.bg_color = Color(0.22, 0.24, 0.28, 0.95)
		bsb.border_color = Color(0.42, 0.45, 0.52, 0.85)
		bsb.set_border_width_all(1)
		bsb.set_corner_radius_all(4)
		btn.add_theme_stylebox_override("normal", bsb)
		btn.add_theme_stylebox_override("hover", bsb)
		var cap_uid := uid
		var cap_cnt := cnt
		btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			NetworkClient.send_message("warehouse.deposit", {
				"npc_id": _npc_id,
				"item_uid": cap_uid,
				"count": cap_cnt,
				"target_slot": 0,
				"zed": 0,
			})
		)
		_bag_list.add_child(btn)

	if count_shown == 0:
		var empty := Label.new()
		empty.text = "Nenhum item disponível na bolsa."
		empty.add_theme_font_override("font", FONT_UI_REG)
		empty.add_theme_font_size_override("font_size", 10)
		empty.add_theme_color_override("font_color", Color(0.75, 0.78, 0.84, 1.0))
		_bag_list.add_child(empty)


func _resolve_item_name(item_id: int) -> String:
	if GameState.items_catalog.has(item_id):
		var nm := str(GameState.items_catalog[item_id].get("name_ptbr", "")).strip_edges()
		if not nm.is_empty():
			return nm
	return "Item #%d" % item_id


func _resolve_item_icon(item_id: int) -> Texture2D:
	if GameState.items_catalog.has(item_id):
		var ip := str(GameState.items_catalog[item_id].get("icon_path", GameState.items_catalog[item_id].get("icon", "")))
		if not ip.is_empty() and ResourceLoader.exists(ip):
			return load(ip) as Texture2D
	return null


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


func close_window() -> void:
	if visible:
		visible = false
		AudioManager.play_sfx("ui_popup_close")
		closed.emit()

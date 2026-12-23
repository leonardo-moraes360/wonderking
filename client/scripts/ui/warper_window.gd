class_name WarperWindow
extends Control

## Janela Independente de Teleporte ("Viajar para outro mapa" — Wapi 442 / 553)
## Paridade Wonder King 2010 (frame_3506903 / frame_3508903, PT-BR):
## - Cabeçalho laranja com nome do mapa atual em pílula escura + X
## - Tabela de 5 linhas: botão laranja brilhante (destino) + Nv. mín. (verde) + tarifa ZED
## - Modal de confirmação "MENSAGEM" (sem escurecimento de fundo) com "Sim" | "Não" antes de enviar `warper.use`.

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const TABLE_ROWS := 5

var _npc_id: int = 0
var _routes: Array[Dictionary] = []
var _route_buttons: Array[Button] = []
var _current_map_pill_lbl: Label = null
var _rows_box: VBoxContainer = null
var _confirm_modal: Panel = null
var _confirm_msg_lbl: Label = null
var _pending_route: Dictionary = {}
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO


func _ready() -> void:
	visible = false
	custom_minimum_size = Vector2(476, 240)
	size = Vector2(476, 240)
	position = Vector2(274, 198)
	mouse_filter = Control.MOUSE_FILTER_STOP
	z_index = 28
	_build_ui()


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()

	# Moldura branca arredondada clássica (frame_3506903)
	var outer := Panel.new()
	outer.position = Vector2.ZERO
	outer.size = Vector2(476, 240)
	var osb := StyleBoxFlat.new()
	osb.bg_color = Color(0.97, 0.97, 0.98, 0.99)
	osb.border_color = Color(0.14, 0.14, 0.16, 1.0)
	osb.set_border_width_all(2)
	osb.set_corner_radius_all(12)
	osb.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	osb.shadow_size = 8
	outer.add_theme_stylebox_override("panel", osb)
	add_child(outer)

	# Cabeçalho laranja brilhante arrastável
	var hdr := Panel.new()
	hdr.position = Vector2(8, 6)
	hdr.size = Vector2(460, 28)
	hdr.mouse_default_cursor_shape = Control.CURSOR_MOVE
	var hsb := StyleBoxFlat.new()
	hsb.bg_color = Color(0.99, 0.68, 0.14, 1.0)
	hsb.border_color = Color(0.76, 0.42, 0.04, 1.0)
	hsb.set_border_width_all(1)
	hsb.set_corner_radius_all(10)
	hdr.add_theme_stylebox_override("panel", hsb)
	hdr.gui_input.connect(_on_header_gui_input)
	outer.add_child(hdr)

	var title := Label.new()
	title.text = "Viajar para outro mapa"
	title.position = Vector2(14, 3)
	title.size = Vector2(230, 22)
	title.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	title.add_theme_font_override("font", FONT_UI_DISP)
	title.add_theme_font_size_override("font_size", 13)
	title.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0))
	title.mouse_filter = Control.MOUSE_FILTER_IGNORE
	hdr.add_child(title)

	# Pílula escura com nome do mapa atual (ex.: "Vila de Elgale")
	var map_pill := PanelContainer.new()
	map_pill.position = Vector2(280, 4)
	map_pill.size = Vector2(146, 20)
	map_pill.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var mpsb := StyleBoxFlat.new()
	mpsb.bg_color = Color(0.08, 0.08, 0.10, 0.96)
	mpsb.border_color = Color(0.45, 0.36, 0.18, 0.92)
	mpsb.set_border_width_all(1)
	mpsb.set_corner_radius_all(10)
	map_pill.add_theme_stylebox_override("panel", mpsb)
	hdr.add_child(map_pill)

	_current_map_pill_lbl = Label.new()
	_current_map_pill_lbl.text = "Vila de Elgale"
	_current_map_pill_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_current_map_pill_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_current_map_pill_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	_current_map_pill_lbl.add_theme_font_size_override("font_size", 10)
	_current_map_pill_lbl.add_theme_color_override("font_color", Color(1.0, 0.88, 0.34, 1.0))
	map_pill.add_child(_current_map_pill_lbl)

	var close_btn := Button.new()
	close_btn.text = "✕"
	close_btn.position = Vector2(432, 3)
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

	# Moldura amadeirada interna da tabela de 5 linhas
	var table_frame := Panel.new()
	table_frame.position = Vector2(10, 42)
	table_frame.size = Vector2(456, 186)
	var tsb := StyleBoxFlat.new()
	tsb.bg_color = Color(0.18, 0.19, 0.22, 1.0)
	tsb.border_color = Color(0.46, 0.24, 0.08, 1.0)
	tsb.set_border_width_all(5)
	tsb.set_corner_radius_all(8)
	table_frame.add_theme_stylebox_override("panel", tsb)
	outer.add_child(table_frame)

	_rows_box = VBoxContainer.new()
	_rows_box.position = Vector2(8, 8)
	_rows_box.size = Vector2(440, 170)
	_rows_box.add_theme_constant_override("separation", 4)
	table_frame.add_child(_rows_box)

	# Modal de confirmação "MENSAGEM" (paridade frame_3508903 — SEM fundo escurecido!)
	_confirm_modal = Panel.new()
	_confirm_modal.name = "WarperConfirmModal"
	_confirm_modal.visible = false
	_confirm_modal.position = Vector2(102, 86)
	_confirm_modal.size = Vector2(272, 152)
	_confirm_modal.z_index = 10
	var cmsb := StyleBoxFlat.new()
	cmsb.bg_color = Color(0.97, 0.97, 0.98, 1.0)
	cmsb.border_color = Color(0.12, 0.12, 0.14, 1.0)
	cmsb.set_border_width_all(2)
	cmsb.set_corner_radius_all(10)
	cmsb.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	cmsb.shadow_size = 6
	_confirm_modal.add_theme_stylebox_override("panel", cmsb)
	outer.add_child(_confirm_modal)

	var chdr := Panel.new()
	chdr.position = Vector2(6, 5)
	chdr.size = Vector2(260, 24)
	var chsb := StyleBoxFlat.new()
	chsb.bg_color = Color(0.99, 0.68, 0.14, 1.0)
	chsb.set_corner_radius_all(8)
	chdr.add_theme_stylebox_override("panel", chsb)
	_confirm_modal.add_child(chdr)

	var ctitle := Label.new()
	ctitle.text = "  !   MENSAGEM"
	ctitle.position = Vector2(6, 2)
	ctitle.size = Vector2(220, 20)
	ctitle.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	ctitle.add_theme_font_override("font", FONT_UI_DISP)
	ctitle.add_theme_font_size_override("font_size", 11)
	ctitle.add_theme_color_override("font_color", Color(0.32, 0.14, 0.02, 1.0))
	chdr.add_child(ctitle)

	var cx := Button.new()
	cx.text = "✕"
	cx.position = Vector2(236, 2)
	cx.size = Vector2(20, 20)
	cx.focus_mode = Control.FOCUS_NONE
	cx.add_theme_font_override("font", FONT_UI_BOLD)
	cx.add_theme_font_size_override("font_size", 9)
	cx.add_theme_color_override("font_color", Color.WHITE)
	cx.add_theme_stylebox_override("normal", csb)
	cx.pressed.connect(_close_confirm)
	chdr.add_child(cx)

	var cbody := Panel.new()
	cbody.position = Vector2(8, 34)
	cbody.size = Vector2(256, 110)
	var cbsb := StyleBoxFlat.new()
	cbsb.bg_color = Color(0.28, 0.29, 0.32, 1.0)
	cbsb.border_color = Color(0.10, 0.10, 0.12, 1.0)
	cbsb.set_border_width_all(2)
	cbsb.set_corner_radius_all(6)
	cbody.add_theme_stylebox_override("panel", cbsb)
	_confirm_modal.add_child(cbody)

	_confirm_msg_lbl = Label.new()
	_confirm_msg_lbl.position = Vector2(12, 10)
	_confirm_msg_lbl.size = Vector2(232, 58)
	_confirm_msg_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_confirm_msg_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_confirm_msg_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_confirm_msg_lbl.add_theme_font_override("font", FONT_UI_REG)
	_confirm_msg_lbl.add_theme_font_size_override("font_size", 11)
	_confirm_msg_lbl.add_theme_color_override("font_color", Color.WHITE)
	cbody.add_child(_confirm_msg_lbl)

	var btn_sb := StyleBoxFlat.new()
	btn_sb.bg_color = Color(0.98, 0.62, 0.12, 1.0)
	btn_sb.border_color = Color(0.45, 0.20, 0.02, 1.0)
	btn_sb.set_border_width_all(2)
	btn_sb.set_corner_radius_all(6)
	var btn_hov := btn_sb.duplicate()
	btn_hov.bg_color = Color(1.0, 0.74, 0.24, 1.0)

	var yes_btn := Button.new()
	yes_btn.text = "Sim"
	yes_btn.position = Vector2(22, 76)
	yes_btn.size = Vector2(96, 24)
	yes_btn.focus_mode = Control.FOCUS_NONE
	yes_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	yes_btn.add_theme_font_override("font", FONT_UI_DISP)
	yes_btn.add_theme_font_size_override("font_size", 11)
	yes_btn.add_theme_color_override("font_color", Color(0.14, 0.06, 0.02, 1.0))
	yes_btn.add_theme_stylebox_override("normal", btn_sb)
	yes_btn.add_theme_stylebox_override("hover", btn_hov)
	yes_btn.pressed.connect(_confirm_warp)
	cbody.add_child(yes_btn)

	var no_btn := Button.new()
	no_btn.text = "Não"
	no_btn.position = Vector2(138, 76)
	no_btn.size = Vector2(96, 24)
	no_btn.focus_mode = Control.FOCUS_NONE
	no_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	no_btn.add_theme_font_override("font", FONT_UI_DISP)
	no_btn.add_theme_font_size_override("font_size", 11)
	no_btn.add_theme_color_override("font_color", Color(0.14, 0.06, 0.02, 1.0))
	no_btn.add_theme_stylebox_override("normal", btn_sb)
	no_btn.add_theme_stylebox_override("hover", btn_hov)
	no_btn.pressed.connect(_close_confirm)
	cbody.add_child(no_btn)


func open_for_dialog(payload: Dictionary, current_map_label: String = "") -> void:
	_npc_id = int(payload.get("npc_id", 0))
	_routes.clear()
	_route_buttons.clear()
	_pending_route = {}
	if _confirm_modal != null:
		_confirm_modal.visible = false
	if _current_map_pill_lbl != null:
		_current_map_pill_lbl.text = current_map_label if not current_map_label.is_empty() else "Vila de Elgale"

	var raw_routes: Variant = payload.get("warper_routes", [])
	if raw_routes is Array:
		for r_v in raw_routes:
			if r_v is Dictionary:
				_routes.append(r_v)

	_rebuild_rows()
	visible = true
	move_to_front()
	AudioManager.play_sfx("ui_popup_open")


func _rebuild_rows() -> void:
	if _rows_box == null:
		return
	for c in _rows_box.get_children():
		c.queue_free()
	_route_buttons.clear()

	var orange_sb := StyleBoxFlat.new()
	orange_sb.bg_color = Color(0.98, 0.64, 0.10, 1.0)
	orange_sb.border_color = Color(0.45, 0.22, 0.02, 1.0)
	orange_sb.set_border_width_all(1)
	orange_sb.set_corner_radius_all(4)
	var orange_hov := orange_sb.duplicate()
	orange_hov.bg_color = Color(1.0, 0.78, 0.24, 1.0)

	var empty_sb := StyleBoxFlat.new()
	empty_sb.bg_color = Color(0.24, 0.25, 0.28, 0.92)
	empty_sb.border_color = Color(0.48, 0.28, 0.14, 0.65)
	empty_sb.set_border_width_all(1)
	empty_sb.set_corner_radius_all(4)

	var info_sb := StyleBoxFlat.new()
	info_sb.bg_color = Color(0.08, 0.09, 0.11, 0.96)
	info_sb.border_color = Color(0.32, 0.34, 0.38, 0.88)
	info_sb.set_border_width_all(1)
	info_sb.set_corner_radius_all(4)

	for i in range(TABLE_ROWS):
		var row := HBoxContainer.new()
		row.custom_minimum_size = Vector2(440, 30)
		row.add_theme_constant_override("separation", 6)
		_rows_box.add_child(row)

		if i >= _routes.size():
			var blank_left := Panel.new()
			blank_left.custom_minimum_size = Vector2(236, 30)
			blank_left.add_theme_stylebox_override("panel", empty_sb)
			row.add_child(blank_left)
			var blank_right := Panel.new()
			blank_right.size_flags_horizontal = Control.SIZE_EXPAND_FILL
			blank_right.add_theme_stylebox_override("panel", info_sb)
			row.add_child(blank_right)
			continue

		var r: Dictionary = _routes[i]
		var dest_name := str(r.get("dest_map_name", "Mapa %d" % int(r.get("dest_map_id", 0))))
		var min_lv := int(r.get("min_level", r.get("required_level", 0)))
		var cost_zed := int(r.get("cost_zed", 0))

		var dest_btn := Button.new()
		dest_btn.text = dest_name
		dest_btn.custom_minimum_size = Vector2(236, 30)
		dest_btn.focus_mode = Control.FOCUS_NONE
		dest_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		dest_btn.add_theme_font_override("font", FONT_UI_BOLD)
		dest_btn.add_theme_font_size_override("font_size", 11)
		dest_btn.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0))
		dest_btn.add_theme_stylebox_override("normal", orange_sb)
		dest_btn.add_theme_stylebox_override("hover", orange_hov)
		dest_btn.add_theme_stylebox_override("pressed", orange_hov)
		var cap_r: Dictionary = r
		dest_btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_open_confirm_for_route(cap_r)
		)
		row.add_child(dest_btn)
		_route_buttons.append(dest_btn)

		var info_panel := PanelContainer.new()
		info_panel.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		info_panel.add_theme_stylebox_override("panel", info_sb)
		row.add_child(info_panel)

		var ih := HBoxContainer.new()
		ih.add_theme_constant_override("separation", 6)
		info_panel.add_child(ih)

		var lv_lbl := Label.new()
		lv_lbl.text = ("Nv. %d+" % min_lv) if min_lv > 0 else "Livre"
		lv_lbl.custom_minimum_size = Vector2(68, 24)
		lv_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lv_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lv_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		lv_lbl.add_theme_font_size_override("font_size", 10)
		lv_lbl.add_theme_color_override("font_color", Color(0.24, 0.94, 0.34, 1.0))
		ih.add_child(lv_lbl)

		var cost_lbl := Label.new()
		cost_lbl.text = _format_thousands(cost_zed)
		cost_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		cost_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		cost_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		cost_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		cost_lbl.add_theme_font_size_override("font_size", 10)
		cost_lbl.add_theme_color_override("font_color", Color(0.96, 0.97, 0.99, 1.0))
		ih.add_child(cost_lbl)

		var zed_tag := Label.new()
		zed_tag.text = "ZED "
		zed_tag.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		zed_tag.add_theme_font_override("font", FONT_UI_BOLD)
		zed_tag.add_theme_font_size_override("font_size", 9)
		zed_tag.add_theme_color_override("font_color", Color(0.68, 0.70, 0.74, 1.0))
		ih.add_child(zed_tag)


func _open_confirm_for_route(route: Dictionary) -> void:
	_pending_route = route
	var dest_name := str(route.get("dest_map_name", "Destino"))
	var cost_zed := int(route.get("cost_zed", 0))
	_confirm_msg_lbl.text = "Viajar para %s custará\n%s Zed." % [dest_name, _format_thousands(cost_zed)]
	_confirm_modal.visible = true


func _close_confirm() -> void:
	AudioManager.play_sfx("ui_click")
	_pending_route = {}
	if _confirm_modal != null:
		_confirm_modal.visible = false


func _confirm_warp() -> void:
	if _pending_route.is_empty():
		return
	var r := _pending_route
	_pending_route = {}
	if _confirm_modal != null:
		_confirm_modal.visible = false
	var dest_name := str(r.get("dest_map_name", "Destino"))
	var min_lv := int(r.get("min_level", r.get("required_level", 0)))
	var cost_zed := int(r.get("cost_zed", 0))
	var route_idx := int(r.get("route_index", 0))
	var cur_lv := int(GameState.self_player.get("level", 1))
	var cur_zed := int(GameState.self_player.get("zed", 0))
	if cur_lv < min_lv:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("warn", "Nível mínimo %d necessário para viajar para %s." % [min_lv, dest_name])
		return
	if cur_zed < cost_zed:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("warn", "Zed insuficiente para viajar para %s (custo: %s Zed)." % [dest_name, _format_thousands(cost_zed)])
		return
	AudioManager.play_sfx("portal")
	NetworkClient.send_warper_use(_npc_id, route_idx)
	close_window()


func get_route_buttons() -> Array[Button]:
	return _route_buttons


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
	if _confirm_modal != null:
		_confirm_modal.visible = false
	_pending_route = {}
	if visible:
		visible = false
		AudioManager.play_sfx("ui_popup_close")
		closed.emit()

class_name SystemMenuWindow
extends Control

## Janela Clássica Central "Menu" (7 botões) + "Opções do Jogo" (sliders 6 níveis + 7 recusas sociais)
## + Modais de confirmação "Reiniciar" e "Sair do Jogo" — paridade Wonder King 2010 (frame_7303069 / 7305069 / 7389584).

signal closed
signal help_requested
signal control_keys_requested

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const SOCIAL_OPTION_SPECS: Array[Dictionary] = [
	{"key": "refuse_whisper", "label": "Recusar Sussurro", "col": 0},
	{"key": "refuse_party", "label": "Recusar Grupo", "col": 1},
	{"key": "refuse_friend", "label": "Recusar Amizade", "col": 0},
	{"key": "refuse_trade", "label": "Recusar Troca", "col": 1},
	{"key": "refuse_quest_alert", "label": "Recusar Alertas de Missão", "col": 0},
	{"key": "refuse_mail", "label": "Recusar Mensagem", "col": 1},
	{"key": "refuse_pvp", "label": "Recusar PvP", "col": 0},
]

var _menu_panel: Panel = null
var _options_panel: Panel = null
var _confirm_panel: Panel = null
var _confirm_title_lbl: Label = null
var _confirm_body_lbl: Label = null
var _confirm_action: String = "" # "restart" | "exit"

var _saved_bgm_level: int = 5
var _saved_sfx_level: int = 5
var _edit_bgm_level: int = 5
var _edit_sfx_level: int = 5
var _saved_flags: Dictionary = {
	"refuse_whisper": false,
	"refuse_party": false,
	"refuse_friend": false,
	"refuse_trade": false,
	"refuse_quest_alert": false,
	"refuse_mail": false,
	"refuse_pvp": false,
}
var _bgm_node_buttons: Array[Button] = []
var _sfx_node_buttons: Array[Button] = []
var _bgm_bar_fill: ColorRect = null
var _sfx_bar_fill: ColorRect = null
var _flag_checkboxes: Dictionary = {} # key -> CheckBox


func _ready() -> void:
	visible = false
	set_anchors_preset(Control.PRESET_FULL_RECT)
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	z_index = 36
	_sync_saved_audio_levels()
	_build_ui()
	if NetworkClient != null and NetworkClient.has_signal("message_received"):
		if not NetworkClient.message_received.is_connected(_on_network_message):
			NetworkClient.message_received.connect(_on_network_message)


func _exit_tree() -> void:
	if NetworkClient != null and NetworkClient.has_signal("message_received"):
		if NetworkClient.message_received.is_connected(_on_network_message):
			NetworkClient.message_received.disconnect(_on_network_message)


func _sync_saved_audio_levels() -> void:
	if AudioManager != null:
		if AudioManager.has_method("get_bgm_volume_level"):
			_saved_bgm_level = clampi(int(AudioManager.call("get_bgm_volume_level")), 0, 5)
		if AudioManager.has_method("get_sfx_volume_level"):
			_saved_sfx_level = clampi(int(AudioManager.call("get_sfx_volume_level")), 0, 5)
	_edit_bgm_level = _saved_bgm_level
	_edit_sfx_level = _saved_sfx_level


func _apply_audio_levels(bgm_lv: int, sfx_lv: int, persist: bool = false) -> void:
	if AudioManager == null:
		return
	if AudioManager.has_method("set_bgm_volume_level"):
		AudioManager.call("set_bgm_volume_level", clampi(bgm_lv, 0, 5), persist)
	if AudioManager.has_method("set_sfx_volume_level"):
		AudioManager.call("set_sfx_volume_level", clampi(sfx_lv, 0, 5), persist)


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()
	_bgm_node_buttons.clear()
	_sfx_node_buttons.clear()
	_flag_checkboxes.clear()

	_build_main_menu_panel()
	_build_options_panel()
	_build_confirm_panel()


func _make_outer_style() -> StyleBoxFlat:
	var osb := StyleBoxFlat.new()
	osb.bg_color = Color(0.97, 0.97, 0.98, 0.99)
	osb.border_color = Color(0.14, 0.14, 0.16, 1.0)
	osb.set_border_width_all(2)
	osb.set_corner_radius_all(12)
	osb.shadow_color = Color(0.0, 0.0, 0.0, 0.42)
	osb.shadow_size = 8
	return osb


func _make_inner_wood_style() -> StyleBoxFlat:
	var isb := StyleBoxFlat.new()
	isb.bg_color = Color(0.16, 0.17, 0.20, 1.0)
	isb.border_color = Color(0.48, 0.26, 0.08, 1.0)
	isb.set_border_width_all(4)
	isb.set_corner_radius_all(8)
	return isb


func _make_orange_btn(text_str: String, min_sz: Vector2, font_sz: int = 12) -> Button:
	var b := Button.new()
	b.text = text_str
	b.custom_minimum_size = min_sz
	b.focus_mode = Control.FOCUS_NONE
	b.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	b.add_theme_font_override("font", FONT_UI_DISP)
	b.add_theme_font_size_override("font_size", font_sz)
	b.add_theme_color_override("font_color", Color(0.14, 0.07, 0.02, 1.0))
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.99, 0.65, 0.10, 1.0)
	sb.border_color = Color(0.45, 0.20, 0.02, 1.0)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(5)
	var sbh := sb.duplicate()
	sbh.bg_color = Color(1.0, 0.78, 0.24, 1.0)
	b.add_theme_stylebox_override("normal", sb)
	b.add_theme_stylebox_override("hover", sbh)
	b.add_theme_stylebox_override("pressed", sbh)
	return b


func _make_header(parent: Panel, title_str: String, width: float, on_close: Callable) -> Label:
	var hdr := Panel.new()
	hdr.position = Vector2(8, 6)
	hdr.size = Vector2(width - 16.0, 26)
	var hsb := StyleBoxFlat.new()
	hsb.bg_color = Color(0.99, 0.68, 0.14, 1.0)
	hsb.border_color = Color(0.76, 0.42, 0.04, 1.0)
	hsb.set_border_width_all(1)
	hsb.set_corner_radius_all(9)
	hdr.add_theme_stylebox_override("panel", hsb)
	parent.add_child(hdr)

	var tlbl := Label.new()
	tlbl.text = title_str
	tlbl.position = Vector2(12, 2)
	tlbl.size = Vector2(width - 54.0, 22)
	tlbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	tlbl.add_theme_font_override("font", FONT_UI_DISP)
	tlbl.add_theme_font_size_override("font_size", 12)
	tlbl.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0))
	hdr.add_child(tlbl)

	var xbtn := Button.new()
	xbtn.text = "✕"
	xbtn.position = Vector2(width - 42.0, 2)
	xbtn.size = Vector2(22, 22)
	xbtn.focus_mode = Control.FOCUS_NONE
	xbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	xbtn.add_theme_font_override("font", FONT_UI_BOLD)
	xbtn.add_theme_font_size_override("font_size", 10)
	xbtn.add_theme_color_override("font_color", Color.WHITE)
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.92, 0.44, 0.06, 1.0)
	csb.border_color = Color(0.32, 0.12, 0.02, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(11)
	xbtn.add_theme_stylebox_override("normal", csb)
	xbtn.add_theme_stylebox_override("hover", csb)
	xbtn.pressed.connect(on_close)
	hdr.add_child(xbtn)
	return tlbl


func _build_main_menu_panel() -> void:
	# Janela central "Menu" com 7 botões laranja (frame_7303069)
	_menu_panel = Panel.new()
	_menu_panel.name = "ClassicMenuPanel"
	_menu_panel.anchor_left = 0.5
	_menu_panel.anchor_right = 0.5
	_menu_panel.anchor_top = 0.5
	_menu_panel.anchor_bottom = 0.5
	_menu_panel.offset_left = -102.0
	_menu_panel.offset_top = -138.0
	_menu_panel.offset_right = 102.0
	_menu_panel.offset_bottom = 138.0
	_menu_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	_menu_panel.add_theme_stylebox_override("panel", _make_outer_style())
	add_child(_menu_panel)

	_make_header(_menu_panel, "Menu", 204.0, close_window)

	var inner := Panel.new()
	inner.position = Vector2(10, 38)
	inner.size = Vector2(184, 228)
	inner.add_theme_stylebox_override("panel", _make_inner_wood_style())
	_menu_panel.add_child(inner)

	var v := VBoxContainer.new()
	v.position = Vector2(10, 10)
	v.size = Vector2(164, 208)
	v.add_theme_constant_override("separation", 5)
	inner.add_child(v)

	var btn_help := _make_orange_btn("Ajuda", Vector2(164, 25), 11)
	btn_help.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		close_window()
		help_requested.emit()
	)
	v.add_child(btn_help)

	var btn_opts := _make_orange_btn("Opções do Jogo", Vector2(164, 25), 11)
	btn_opts.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		open_options()
	)
	v.add_child(btn_opts)

	var btn_key_cfg := _make_orange_btn("Configurar Teclas", Vector2(164, 25), 11)
	btn_key_cfg.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		close_window()
		control_keys_requested.emit()
	)
	v.add_child(btn_key_cfg)

	var btn_ctrl_keys := _make_orange_btn("Teclas de Controle", Vector2(164, 25), 11)
	btn_ctrl_keys.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		close_window()
		control_keys_requested.emit()
	)
	v.add_child(btn_ctrl_keys)

	var btn_ch := _make_orange_btn("Mudar Canal", Vector2(164, 25), 11)
	btn_ch.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		close_window()
		if NetworkClient != null and NetworkClient.is_ws_connected():
			NetworkClient.send_message("player.restart", {"target": "channel"})
		SceneRouter.go_to("channel")
	)
	v.add_child(btn_ch)

	var btn_restart := _make_orange_btn("Reiniciar", Vector2(164, 25), 11)
	btn_restart.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_open_confirm("restart")
	)
	v.add_child(btn_restart)

	var btn_exit := _make_orange_btn("Sair do Jogo", Vector2(164, 25), 11)
	btn_exit.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_open_confirm("exit")
	)
	v.add_child(btn_exit)


func _build_options_panel() -> void:
	# Modal "Opções do Jogo" com 2 sliders 6 níveis (0..5) + 7 checkboxes sociais + Aplicar/Cancelar (frame_7305069)
	_options_panel = Panel.new()
	_options_panel.name = "GameOptionsPanel"
	_options_panel.visible = false
	_options_panel.anchor_left = 0.5
	_options_panel.anchor_right = 0.5
	_options_panel.anchor_top = 0.5
	_options_panel.anchor_bottom = 0.5
	_options_panel.offset_left = -168.0
	_options_panel.offset_top = -156.0
	_options_panel.offset_right = 168.0
	_options_panel.offset_bottom = 156.0
	_options_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	_options_panel.add_theme_stylebox_override("panel", _make_outer_style())
	add_child(_options_panel)

	_make_header(_options_panel, "Opções do Jogo", 336.0, _cancel_options)

	var inner := Panel.new()
	inner.position = Vector2(10, 38)
	inner.size = Vector2(316, 264)
	inner.add_theme_stylebox_override("panel", _make_inner_wood_style())
	_options_panel.add_child(inner)

	_bgm_bar_fill = _build_step_slider(inner, "Música de\nFundo", 14.0, true, _bgm_node_buttons)
	_sfx_bar_fill = _build_step_slider(inner, "Efeitos\nSonoros", 62.0, false, _sfx_node_buttons)

	var div := ColorRect.new()
	div.position = Vector2(12, 110)
	div.size = Vector2(292, 1)
	div.color = Color(0.42, 0.45, 0.50, 0.65)
	inner.add_child(div)

	# 7 checkboxes de recusa social em 2 colunas (frame_7305069)
	var row_y_by_col := [118.0, 118.0]
	for sp in SOCIAL_OPTION_SPECS:
		var col := int(sp["col"])
		var key := str(sp["key"])
		var cb := CheckBox.new()
		cb.text = str(sp["label"])
		cb.position = Vector2(12.0 if col == 0 else 160.0, row_y_by_col[col])
		cb.size = Vector2(146.0, 24.0)
		cb.focus_mode = Control.FOCUS_NONE
		cb.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		cb.add_theme_font_override("font", FONT_UI_REG)
		cb.add_theme_font_size_override("font_size", 10)
		cb.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
		cb.add_theme_color_override("font_hover_color", Color(1.0, 0.90, 0.45, 1.0))
		cb.add_theme_color_override("font_pressed_color", Color(1.0, 0.86, 0.30, 1.0))
		inner.add_child(cb)
		_flag_checkboxes[key] = cb
		row_y_by_col[col] += 24.0

	var btn_apply := _make_orange_btn("Aplicar", Vector2(114, 26), 11)
	btn_apply.position = Vector2(36, 224)
	btn_apply.pressed.connect(_apply_options)
	inner.add_child(btn_apply)

	var btn_cancel := _make_orange_btn("Cancelar", Vector2(114, 26), 11)
	btn_cancel.position = Vector2(166, 224)
	btn_cancel.pressed.connect(_cancel_options)
	inner.add_child(btn_cancel)


func _build_step_slider(parent: Control, label_txt: String, y_pos: float, is_bgm: bool, out_buttons: Array[Button]) -> ColorRect:
	var row_bg := Panel.new()
	row_bg.position = Vector2(10, y_pos)
	row_bg.size = Vector2(296, 40)
	var rsb := StyleBoxFlat.new()
	rsb.bg_color = Color(0.11, 0.12, 0.15, 0.95)
	rsb.border_color = Color(0.36, 0.38, 0.42, 0.85)
	rsb.set_border_width_all(1)
	rsb.set_corner_radius_all(6)
	row_bg.add_theme_stylebox_override("panel", rsb)
	parent.add_child(row_bg)

	var lbl := Label.new()
	lbl.text = label_txt
	lbl.position = Vector2(6, 3)
	lbl.size = Vector2(72, 34)
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.add_theme_font_override("font", FONT_UI_BOLD)
	lbl.add_theme_font_size_override("font_size", 10)
	lbl.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
	row_bg.add_child(lbl)

	var track_bg := ColorRect.new()
	track_bg.position = Vector2(92, 18)
	track_bg.size = Vector2(180, 5)
	track_bg.color = Color(0.30, 0.32, 0.36, 1.0)
	row_bg.add_child(track_bg)

	var track_fill := ColorRect.new()
	track_fill.position = Vector2(92, 18)
	track_fill.size = Vector2(180, 5)
	track_fill.color = Color(0.98, 0.64, 0.12, 1.0)
	row_bg.add_child(track_fill)

	for step in range(6):
		var nb := Button.new()
		nb.position = Vector2(82.0 + float(step) * 36.0, 10.0)
		nb.size = Vector2(20.0, 20.0)
		nb.focus_mode = Control.FOCUS_NONE
		nb.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		nb.tooltip_text = "Nível %d/5" % step
		var cap_step := step
		nb.pressed.connect(func() -> void:
			if is_bgm:
				_edit_bgm_level = cap_step
			else:
				_edit_sfx_level = cap_step
			_apply_audio_levels(_edit_bgm_level, _edit_sfx_level)
			AudioManager.play_sfx("ui_click")
			_refresh_option_sliders()
		)
		row_bg.add_child(nb)
		out_buttons.append(nb)
	return track_fill


func _refresh_option_sliders() -> void:
	_style_slider_nodes(_bgm_node_buttons, _bgm_bar_fill, _edit_bgm_level)
	_style_slider_nodes(_sfx_node_buttons, _sfx_bar_fill, _edit_sfx_level)


func _style_slider_nodes(btns: Array[Button], fill_bar: ColorRect, level: int) -> void:
	if fill_bar != null:
		fill_bar.size.x = float(clampi(level, 0, 5)) * 36.0
	for i in range(btns.size()):
		var b: Button = btns[i]
		var lit := (i <= level and level > 0) or (i == 0 and level == 0)
		var is_cur := (i == level)
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.99, 0.66, 0.12, 1.0) if (lit and level > 0) else Color(0.46, 0.48, 0.52, 1.0)
		sb.border_color = Color(1.0, 1.0, 1.0, 1.0) if is_cur else Color(0.84, 0.86, 0.90, 0.92)
		sb.set_border_width_all(3 if is_cur else 2)
		sb.set_corner_radius_all(10)
		b.add_theme_stylebox_override("normal", sb)
		b.add_theme_stylebox_override("hover", sb)
		b.add_theme_stylebox_override("pressed", sb)


func _build_confirm_panel() -> void:
	# Modal de confirmação "Reiniciar" / "Sair do Jogo" SEM escurecimento de fundo (frame_7389584)
	_confirm_panel = Panel.new()
	_confirm_panel.name = "SystemConfirmModal"
	_confirm_panel.visible = false
	_confirm_panel.anchor_left = 0.5
	_confirm_panel.anchor_right = 0.5
	_confirm_panel.anchor_top = 0.5
	_confirm_panel.anchor_bottom = 0.5
	_confirm_panel.offset_left = -138.0
	_confirm_panel.offset_top = -78.0
	_confirm_panel.offset_right = 138.0
	_confirm_panel.offset_bottom = 78.0
	_confirm_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	_confirm_panel.add_theme_stylebox_override("panel", _make_outer_style())
	add_child(_confirm_panel)

	_confirm_title_lbl = _make_header(_confirm_panel, "Reiniciar", 276.0, _close_confirm)

	var inner := Panel.new()
	inner.position = Vector2(10, 38)
	inner.size = Vector2(256, 108)
	inner.add_theme_stylebox_override("panel", _make_inner_wood_style())
	_confirm_panel.add_child(inner)

	_confirm_body_lbl = Label.new()
	_confirm_body_lbl.text = "Deseja reiniciar?"
	_confirm_body_lbl.position = Vector2(12, 14)
	_confirm_body_lbl.size = Vector2(232, 46)
	_confirm_body_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_confirm_body_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_confirm_body_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_confirm_body_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	_confirm_body_lbl.add_theme_font_size_override("font_size", 13)
	_confirm_body_lbl.add_theme_color_override("font_color", Color.WHITE)
	inner.add_child(_confirm_body_lbl)

	var yes_btn := _make_orange_btn("Sim", Vector2(96, 26), 11)
	yes_btn.position = Vector2(22, 68)
	yes_btn.pressed.connect(_execute_confirm)
	inner.add_child(yes_btn)

	var no_btn := _make_orange_btn("Não", Vector2(96, 26), 11)
	no_btn.position = Vector2(138, 68)
	no_btn.pressed.connect(_close_confirm)
	inner.add_child(no_btn)


func _open_confirm(action: String) -> void:
	_confirm_action = action
	_menu_panel.visible = false
	_options_panel.visible = false
	_confirm_panel.visible = true
	if action == "restart":
		_confirm_title_lbl.text = "Reiniciar"
		_confirm_body_lbl.text = "Deseja reiniciar?"
	else:
		_confirm_title_lbl.text = "Sair do Jogo"
		_confirm_body_lbl.text = "Deseja sair do jogo?"


func _close_confirm() -> void:
	AudioManager.play_sfx("ui_click")
	_confirm_action = ""
	_confirm_panel.visible = false
	_menu_panel.visible = true


func _execute_confirm() -> void:
	AudioManager.play_sfx("ui_click")
	var act := _confirm_action
	_confirm_action = ""
	close_window()
	if act == "restart":
		# Salva personagem, sai do MapRoom (StateInGame -> StateLobby) e volta à Seleção de Personagem
		if NetworkClient != null and NetworkClient.is_ws_connected():
			NetworkClient.send_message("player.restart", {"target": "char_select"})
		SceneRouter.go_to("char_select")
	elif act == "exit":
		if NetworkClient != null:
			NetworkClient.disconnect_from_server()
		get_tree().quit()


func open_options() -> void:
	_sync_saved_audio_levels()
	for k in _flag_checkboxes:
		(_flag_checkboxes[k] as CheckBox).button_pressed = bool(_saved_flags.get(k, false))
	_refresh_option_sliders()
	visible = true
	_menu_panel.visible = false
	_confirm_panel.visible = false
	_options_panel.visible = true
	move_to_front()


func _apply_options() -> void:
	AudioManager.play_sfx("ui_click")
	_saved_bgm_level = _edit_bgm_level
	_saved_sfx_level = _edit_sfx_level
	_apply_audio_levels(_saved_bgm_level, _saved_sfx_level, true)
	var payload := {
		"bgm_level": _saved_bgm_level,
		"sfx_level": _saved_sfx_level,
	}
	for k in _flag_checkboxes:
		var v: bool = (_flag_checkboxes[k] as CheckBox).button_pressed
		_saved_flags[k] = v
		payload[k] = v
	if NetworkClient != null and NetworkClient.is_ws_connected():
		NetworkClient.send_message("player.options", payload)
	close_window()


func _cancel_options() -> void:
	AudioManager.play_sfx("ui_click")
	_edit_bgm_level = _saved_bgm_level
	_edit_sfx_level = _saved_sfx_level
	_apply_audio_levels(_saved_bgm_level, _saved_sfx_level)
	_options_panel.visible = false
	_menu_panel.visible = true


func _on_network_message(msg_type: String, _seq: int, payload: Dictionary) -> void:
	if msg_type != "player.options":
		return
	for k in _saved_flags.keys():
		if payload.has(k):
			_saved_flags[k] = bool(payload[k])
			if _flag_checkboxes.has(k):
				(_flag_checkboxes[k] as CheckBox).button_pressed = bool(payload[k])


func is_open() -> bool:
	return visible


func open_window() -> void:
	visible = true
	_menu_panel.visible = true
	_options_panel.visible = false
	_confirm_panel.visible = false
	move_to_front()
	AudioManager.play_sfx("ui_popup_open")


func close_window() -> void:
	if _options_panel != null and _options_panel.visible:
		_apply_audio_levels(_saved_bgm_level, _saved_sfx_level)
	if visible:
		visible = false
		_menu_panel.visible = false
		_options_panel.visible = false
		_confirm_panel.visible = false
		AudioManager.play_sfx("ui_popup_close")
		closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()

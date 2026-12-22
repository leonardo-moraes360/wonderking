extends Control

## Fase 0 — Tela de Login clássica (PT-BR) montada 100% sobre o Login UI Kit 2× HD (Paprika 69zeroxvou v10, Nano Banana 3).

const LOGIN_CFG_PATH := "user://login.cfg"

const TEX_INPUT_NORMAL: Texture2D = preload("res://assets/ui/login/kit/login_input_pill_normal.png")
const TEX_INPUT_FOCUSED: Texture2D = preload("res://assets/ui/login/kit/login_input_pill_focused.png")
const TEX_BTN_YELLOW_NORMAL: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_normal.png")
const TEX_BTN_YELLOW_HOVER: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_hover.png")
const TEX_BTN_YELLOW_PRESSED: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_pressed.png")

const DOT_IDLE := Color(0.58, 0.74, 0.88, 1.0)
const DOT_CONNECTING := Color(1.0, 0.76, 0.22, 1.0)
const DOT_CONNECTED := Color(0.36, 0.88, 0.48, 1.0)
const DOT_ERROR := Color(1.0, 0.36, 0.32, 1.0)

const AUDIO_ON_COLOR := Color(1.0, 0.86, 0.38, 0.96)
const AUDIO_MUTED_COLOR := Color(0.62, 0.65, 0.72, 0.88)
const LOGO_FLOAT_AMP_Y := 7.5
const LOGO_FLOAT_PERIOD_Y := 3.2
const LOGO_FLOAT_AMP_X := 2.2
const LOGO_FLOAT_PERIOD_X := 5.7
const LOGO_TILT_DEG := 1.35
const LOGO_TILT_PERIOD := 4.6
const LOGO_BREATH_AMP := 0.014

@onready var logo_sprite: Sprite2D = %Logo
@onready var id_input_pill: TextureRect = %IdInputPill
@onready var id_input: LineEdit = %IdInput
@onready var password_input_pill: TextureRect = %PasswordInputPill
@onready var password_input: LineEdit = %PasswordInput
@onready var save_id_check: TextureButton = %SaveIdCheck
@onready var save_id_label: Label = %SaveIdLabel
@onready var login_button: TextureButton = %LoginButton
@onready var login_button_label: Label = %LoginButtonLabel
@onready var create_account_button: TextureButton = %CreateAccountButton
@onready var controls_button: TextureButton = %ControlsButton
@onready var server_button: TextureButton = %ServerButton
@onready var quit_button: TextureButton = %QuitButton
@onready var status_dot: ColorRect = %StatusDot
@onready var status_label: Label = %StatusLabel
@onready var sound_toggle_button: Button = %SoundToggleButton

@onready var modal_overlay: ColorRect = %ModalOverlay
@onready var modal_dialog: Control = %ModalDialog
@onready var modal_title_label: Label = %ModalTitleLabel
@onready var modal_close_button: TextureButton = %ModalCloseButton
@onready var modal_body_label: RichTextLabel = %ModalBodyLabel
@onready var server_input_box: VBoxContainer = %ServerInputBox
@onready var server_url_input: LineEdit = %ServerUrlInput
@onready var server_hint_label: Label = %ServerHintLabel
@onready var modal_buttons_row: HBoxContainer = %ModalButtonsRow

var _busy: bool = false
var _modal_mode: String = ""
var _return_focus: Control = null
var _logo_base_pos: Vector2 = Vector2(512.5, 102.0)
var _logo_base_scale: Vector2 = Vector2(0.5, 0.5)
var _logo_float_time: float = 0.0
var _logo_intro_offset_y: float = 0.0
var _logo_tween: Tween = null


func _ready() -> void:
	_logo_base_pos = logo_sprite.position
	_logo_base_scale = logo_sprite.scale
	_start_logo_float()

	AudioManager.play_bgm("login")
	AudioManager.mute_changed.connect(_on_audio_mute_changed)
	sound_toggle_button.pressed.connect(_on_sound_toggle_pressed)
	_refresh_sound_toggle()

	_load_saved_login()

	# Sinais de foco nas pílulas de entrada (troca textura normal <-> focused)
	id_input.focus_entered.connect(func() -> void: id_input_pill.texture = TEX_INPUT_FOCUSED)
	id_input.focus_exited.connect(func() -> void: id_input_pill.texture = TEX_INPUT_NORMAL)
	password_input.focus_entered.connect(func() -> void: password_input_pill.texture = TEX_INPUT_FOCUSED)
	password_input.focus_exited.connect(func() -> void: password_input_pill.texture = TEX_INPUT_NORMAL)

	# Enter envia login a partir de qualquer campo (ID ou Senha)
	id_input.text_submitted.connect(func(_t: String) -> void: _on_login_pressed())
	password_input.text_submitted.connect(func(_t: String) -> void: _on_login_pressed())
	server_url_input.text_submitted.connect(func(_t: String) -> void: _apply_server_url())

	# Checkbox Salvar ID (botão + rótulo clicável)
	save_id_check.toggled.connect(_on_save_id_toggled)
	save_id_label.gui_input.connect(_on_save_id_label_gui_input)

	# Botões principais
	login_button.pressed.connect(_on_login_pressed)
	create_account_button.pressed.connect(_open_create_account_modal)
	controls_button.pressed.connect(_open_controls_modal)
	server_button.pressed.connect(_open_server_modal)
	quit_button.pressed.connect(_on_quit_pressed)
	modal_close_button.pressed.connect(_close_modal)

	# Sinais do cliente WebSocket autoritativo
	NetworkClient.connected.connect(_on_ws_connected)
	NetworkClient.connection_error.connect(_on_ws_error)
	NetworkClient.disconnected.connect(_on_ws_disconnected)
	NetworkClient.auth_login_ok.connect(_on_auth_login_ok)
	NetworkClient.auth_error.connect(_on_auth_error)

	_refresh_idle_status()

	# Foco automático: se o ID já foi restaurado por Salvar ID, foca diretamente em Senha
	if not id_input.text.strip_edges().is_empty():
		password_input.grab_focus()
	else:
		id_input.grab_focus()


func _start_logo_float() -> void:
	if _logo_tween != null and _logo_tween.is_valid():
		_logo_tween.kill()
	# Sprite2D ignora gui/common/snap_controls_to_pixels, garantindo flutuação 100% subpixel a 60+ FPS
	logo_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	_logo_float_time = 0.0
	_logo_intro_offset_y = -10.0
	logo_sprite.modulate.a = 0.0
	_update_logo_float()
	_logo_tween = create_tween()
	_logo_tween.bind_node(self)
	_logo_tween.set_parallel(true)
	_logo_tween.tween_property(logo_sprite, "modulate:a", 1.0, 0.45).set_trans(Tween.TRANS_CUBIC).set_ease(Tween.EASE_OUT)
	_logo_tween.tween_property(self, "_logo_intro_offset_y", 0.0, 0.65).set_trans(Tween.TRANS_CUBIC).set_ease(Tween.EASE_OUT)


func _process(delta: float) -> void:
	_logo_float_time += delta
	_update_logo_float()


func _update_logo_float() -> void:
	var t := _logo_float_time
	var dy := sin(t * TAU / LOGO_FLOAT_PERIOD_Y) * LOGO_FLOAT_AMP_Y + _logo_intro_offset_y
	var dx := sin(t * TAU / LOGO_FLOAT_PERIOD_X + 0.6) * LOGO_FLOAT_AMP_X
	var tilt := deg_to_rad(LOGO_TILT_DEG) * sin(t * TAU / LOGO_TILT_PERIOD + 1.1)
	var breath := 1.0 + LOGO_BREATH_AMP * sin(t * TAU / LOGO_FLOAT_PERIOD_Y - 0.55)
	logo_sprite.position = _logo_base_pos + Vector2(dx, dy)
	logo_sprite.rotation = tilt
	logo_sprite.scale = _logo_base_scale * breath


func _refresh_sound_toggle() -> void:
	var muted := AudioManager.is_muted()
	sound_toggle_button.text = "Som: Mudo" if muted else "Som: ON"
	sound_toggle_button.add_theme_color_override("font_color", AUDIO_MUTED_COLOR if muted else AUDIO_ON_COLOR)


func _on_sound_toggle_pressed() -> void:
	AudioManager.toggle_mute()
	if not AudioManager.is_muted():
		AudioManager.play_sfx("ui_click")


func _on_audio_mute_changed(_muted: bool) -> void:
	_refresh_sound_toggle()


func _unhandled_key_input(event: InputEvent) -> void:
	if not (event is InputEventKey):
		return
	var key_event := event as InputEventKey
	if not key_event.pressed or key_event.echo:
		return

	if modal_overlay.visible:
		if key_event.keycode == KEY_ESCAPE:
			_close_modal()
			get_viewport().set_input_as_handled()
			return
		elif key_event.keycode in [KEY_ENTER, KEY_KP_ENTER] and _modal_mode in ["error", "controls"]:
			_close_modal()
			get_viewport().set_input_as_handled()
			return

	# Atalho M para ligar/silenciar música fora de campos de texto
	if key_event.keycode == KEY_M and not key_event.ctrl_pressed and not key_event.alt_pressed and not key_event.meta_pressed:
		var focused := get_viewport().gui_get_focus_owner()
		if not (focused is LineEdit) and not (focused is TextEdit):
			_on_sound_toggle_pressed()
			get_viewport().set_input_as_handled()


func _exit_tree() -> void:
	if _logo_tween != null and _logo_tween.is_valid():
		_logo_tween.kill()
	_logo_tween = null
	if AudioManager.mute_changed.is_connected(_on_audio_mute_changed):
		AudioManager.mute_changed.disconnect(_on_audio_mute_changed)
	if NetworkClient.connected.is_connected(_on_ws_connected):
		NetworkClient.connected.disconnect(_on_ws_connected)
	if NetworkClient.connection_error.is_connected(_on_ws_error):
		NetworkClient.connection_error.disconnect(_on_ws_error)
	if NetworkClient.disconnected.is_connected(_on_ws_disconnected):
		NetworkClient.disconnected.disconnect(_on_ws_disconnected)
	if NetworkClient.auth_login_ok.is_connected(_on_auth_login_ok):
		NetworkClient.auth_login_ok.disconnect(_on_auth_login_ok)
	if NetworkClient.auth_error.is_connected(_on_auth_error):
		NetworkClient.auth_error.disconnect(_on_auth_error)


# ==============================================================================
# Persistência de "Salvar ID" (user://login.cfg + sincronia com GameState)
# ==============================================================================

func _load_saved_login() -> void:
	var save_enabled := GameState.save_id_enabled
	var saved_user := GameState.saved_username

	var cfg := ConfigFile.new()
	if cfg.load(LOGIN_CFG_PATH) == OK:
		save_enabled = bool(cfg.get_value("login", "save_id", true))
		saved_user = str(cfg.get_value("login", "username", ""))

	save_id_check.set_pressed_no_signal(save_enabled)
	if save_enabled and not saved_user.is_empty():
		id_input.text = saved_user
	else:
		id_input.text = ""
	password_input.text = ""


func _persist_saved_login(save_enabled: bool, user_id: String) -> void:
	var clean_user := user_id.strip_edges() if save_enabled else ""
	var cfg := ConfigFile.new()
	cfg.set_value("login", "save_id", save_enabled)
	cfg.set_value("login", "username", clean_user)
	cfg.save(LOGIN_CFG_PATH)
	GameState.save_login_prefs(save_enabled, clean_user)


func _on_save_id_toggled(toggled_on: bool) -> void:
	_persist_saved_login(toggled_on, id_input.text)


func _on_save_id_label_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.button_index == MOUSE_BUTTON_LEFT and mb.pressed and not _busy:
			save_id_check.button_pressed = not save_id_check.button_pressed


# ==============================================================================
# Rodapé de status discreto (sem poluição sobre a arte)
# ==============================================================================

func _set_footer_status(msg: String, dot_color: Color) -> void:
	status_dot.color = dot_color
	status_label.text = msg


func _refresh_idle_status() -> void:
	var short_url := NetworkClient.get_server_url().replace("ws://", "").replace("wss://", "")
	if NetworkClient.is_ws_connected():
		_set_footer_status("Conectado • %s" % short_url, DOT_CONNECTED)
	else:
		_set_footer_status("Pronto • %s" % short_url, DOT_IDLE)


func _set_busy(busy: bool) -> void:
	_busy = busy
	login_button.disabled = busy
	login_button.modulate = Color(0.66, 0.66, 0.74, 0.88) if busy else Color(1, 1, 1, 1)
	login_button_label.text = "..." if busy else "Entrar"
	id_input.editable = not busy
	password_input.editable = not busy
	save_id_check.disabled = busy


# ==============================================================================
# Fluxo de Autenticação (auth.login / auth.login_ok / auth.error)
# ==============================================================================

func _on_login_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_click")

	var user := id_input.text.strip_edges()
	var pwd := password_input.text
	if user.is_empty():
		_open_error_modal("Informe o seu ID de conta para entrar.", id_input)
		return
	if pwd.is_empty():
		_open_error_modal("Informe a sua senha para continuar.", password_input)
		return

	_persist_saved_login(save_id_check.button_pressed, user)
	_set_busy(true)
	_set_footer_status("Conectando ao servidor...", DOT_CONNECTING)

	if NetworkClient.is_ws_connected():
		_set_footer_status("Autenticando conta...", DOT_CONNECTING)
		NetworkClient.send_auth_login(user, pwd)
	else:
		var err := NetworkClient.connect_to_server()
		if err != OK:
			_set_busy(false)
			return
		# Enfileira auth.login para envio automático assim que o socket abrir.
		NetworkClient.send_auth_login(user, pwd)


func _on_ws_connected() -> void:
	if _busy:
		_set_footer_status("Autenticando conta...", DOT_CONNECTING)
	else:
		_refresh_idle_status()


func _on_ws_error(message: String) -> void:
	_set_busy(false)
	_set_footer_status("Servidor indisponível", DOT_ERROR)
	_open_error_modal(message, password_input if not id_input.text.is_empty() else id_input)


func _on_ws_disconnected(reason: String) -> void:
	var was_busy := _busy
	_set_busy(false)
	_set_footer_status("Desconectado", DOT_ERROR)
	if was_busy:
		_open_error_modal("Conexão encerrada pelo servidor: %s" % reason, id_input)


func _on_auth_login_ok(_payload: Dictionary) -> void:
	_set_footer_status("Login aprovado! Carregando canais...", DOT_CONNECTED)
	SceneRouter.go_to("channel")


func _on_auth_error(payload: Dictionary) -> void:
	_set_busy(false)
	var code := int(payload.get("code", -1))
	var msg := str(payload.get("message", ""))
	var focus_target: Control = password_input

	match code:
		0:
			return
		1:
			if msg.is_empty():
				msg = "Conta inexistente. Verifique o ID digitado ou use \"Criar Conta\" para contas de teste."
			focus_target = id_input
		2:
			if msg.is_empty():
				msg = "Senha incorreta. Tente novamente."
			focus_target = password_input
		_:
			if msg.is_empty():
				msg = "Falha na autenticação (código %d)." % code

	_set_footer_status("Falha no login", DOT_ERROR)
	_open_error_modal(msg, focus_target)


func _on_quit_pressed() -> void:
	NetworkClient.disconnect_from_server()
	get_tree().quit()


# ==============================================================================
# Modais 2× HD (login_popup_dialog.png + login_btn_yellow + login_btn_close)
# ==============================================================================

func _clear_modal_buttons() -> void:
	for child in modal_buttons_row.get_children():
		child.queue_free()


func _add_modal_yellow_button(label_text: String, on_pressed: Callable, btn_size: Vector2 = Vector2(96, 36)) -> TextureButton:
	var btn := TextureButton.new()
	btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	btn.custom_minimum_size = btn_size
	btn.ignore_texture_size = true
	btn.stretch_mode = TextureButton.STRETCH_SCALE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.texture_normal = TEX_BTN_YELLOW_NORMAL
	btn.texture_hover = TEX_BTN_YELLOW_HOVER
	btn.texture_pressed = TEX_BTN_YELLOW_PRESSED
	btn.pressed.connect(on_pressed)

	var lbl := Label.new()
	lbl.set_anchors_preset(Control.PRESET_FULL_RECT)
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.theme_type_variation = &"LoginYellowBtnLabel"
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.text = label_text
	btn.add_child(lbl)

	modal_buttons_row.add_child(btn)
	return btn


func _show_modal(mode: String, title: String, bbcode_body: String, dialog_size: Vector2, focus_after: Control = null) -> void:
	_modal_mode = mode
	_return_focus = focus_after
	modal_dialog.custom_minimum_size = dialog_size
	modal_title_label.text = title
	modal_body_label.text = bbcode_body
	modal_body_label.visible = not bbcode_body.is_empty()
	modal_body_label.size_flags_vertical = Control.SIZE_SHRINK_BEGIN if mode == "server" else Control.SIZE_EXPAND_FILL
	server_input_box.visible = (mode == "server")
	_clear_modal_buttons()
	modal_overlay.visible = true
	AudioManager.play_sfx("ui_popup_open")


func _close_modal() -> void:
	if not modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_popup_close")
	modal_overlay.visible = false
	_modal_mode = ""
	if _return_focus != null and is_instance_valid(_return_focus):
		_return_focus.grab_focus()
	elif not id_input.text.strip_edges().is_empty():
		password_input.grab_focus()
	else:
		id_input.grab_focus()
	_return_focus = null


func _open_error_modal(message: String, focus_target: Control = null) -> void:
	var body := "[color=#FFE8C2]%s[/color]" % message
	_show_modal("error", "Aviso — Wonder King", body, Vector2(390, 214), focus_target)
	var ok_btn := _add_modal_yellow_button("OK", _close_modal, Vector2(88, 36))
	ok_btn.grab_focus()


func _open_create_account_modal() -> void:
	var body := (
		"[color=#FFE494][b]Contas locais de desenvolvimento[/b][/color]\n\n"
		+ "O servidor local já inicia com duas contas prontas para teste:\n"
		+ "• [b]dummy[/b] / [b]dummy[/b] — Conta de jogador (tutorial em Elgale)\n"
		+ "• [b]wk3r[/b] / [b]wk3r[/b] — Conta GM (administrador local)\n\n"
		+ "[color=#BCC8D8]Clique abaixo para preencher automaticamente:[/color]"
	)
	_show_modal("create_account", "Criar Conta — Servidor Local", body, Vector2(448, 272), login_button)
	_add_modal_yellow_button("Preencher\ndummy", func() -> void: _quick_fill_account("dummy", "dummy"), Vector2(106, 42))
	_add_modal_yellow_button("Preencher\nwk3r", func() -> void: _quick_fill_account("wk3r", "wk3r"), Vector2(106, 42))
	_add_modal_yellow_button("Fechar", _close_modal, Vector2(88, 42))


func _quick_fill_account(user: String, pwd: String) -> void:
	id_input.text = user
	password_input.text = pwd
	if save_id_check.button_pressed:
		_persist_saved_login(true, user)
	_return_focus = password_input
	_close_modal()
	_set_footer_status("Conta '%s' preenchida — pressione Entrar" % user, DOT_IDLE)


func _open_controls_modal() -> void:
	var body := (
		"[color=#FFE494][b]Controles de Jogo (PT-BR)[/b][/color]\n\n"
		+ "• [b]← / →[/b] ou [b]A / D[/b] — Mover personagem\n"
		+ "• [b]↑[/b] ou [b]Espaço[/b] — Pular ([b]2×[/b] pulo duplo)\n"
		+ "• [b]↓[/b] ou [b]S[/b] — Descer plataforma\n"
		+ "• [b]↑[/b] no portal — Atravessar portal\n"
		+ "• [b]Ctrl[/b], [b]Z[/b] ou [b]J[/b] — Atacar\n"
		+ "• [b]Shift[/b] ou [b]X[/b] — Corrida (Dash)\n"
		+ "• [b]E[/b] ou [b]Clique duplo[/b] — Falar com NPC / Missões\n"
		+ "• [b]M[/b] — Ligar / silenciar música na tela de login\n"
		+ "• [b]Tab / Enter / Esc[/b] — Navegação na tela de login"
	)
	_show_modal("controls", "Controles — Wonder King", body, Vector2(452, 322))
	var ok_btn := _add_modal_yellow_button("OK", _close_modal, Vector2(88, 36))
	ok_btn.grab_focus()


func _open_server_modal() -> void:
	var status_txt := "Conectado" if NetworkClient.is_ws_connected() else "Desconectado"
	var body := "[color=#DCE4EE]Estado atual: [b]%s[/b][/color]" % status_txt
	_show_modal("server", "Configurar Servidor", body, Vector2(440, 224))
	server_url_input.text = NetworkClient.get_server_url()
	server_hint_label.text = "Padrão local: %s" % NetworkClient.DEFAULT_SERVER_URL
	_add_modal_yellow_button("Aplicar", _apply_server_url, Vector2(96, 36))
	_add_modal_yellow_button("Padrão", _reset_server_url, Vector2(96, 36))
	_add_modal_yellow_button("Cancelar", _close_modal, Vector2(96, 36))
	server_url_input.grab_focus()
	server_url_input.caret_column = server_url_input.text.length()


func _apply_server_url() -> void:
	var new_url := server_url_input.text.strip_edges()
	if new_url.is_empty() or (not new_url.begins_with("ws://") and not new_url.begins_with("wss://")):
		server_hint_label.text = "URL inválida! Use o formato ws://host:porta/ws."
		server_hint_label.add_theme_color_override("font_color", DOT_ERROR)
		return

	if new_url != NetworkClient.get_server_url():
		NetworkClient.disconnect_from_server(1000, "Troca de servidor")
		NetworkClient.server_url = new_url

	server_hint_label.remove_theme_color_override("font_color")
	_close_modal()
	_refresh_idle_status()


func _reset_server_url() -> void:
	server_url_input.text = NetworkClient.DEFAULT_SERVER_URL
	_apply_server_url()

extends Control

## Fase 1 — Seleção de Servidor e Canal (PT-BR) montada 100% sobre o Channel UI Kit 2× HD
## (Paprika 69zeroxvou v12, Nano Banana 3) + assets compartilhados de 00 · Login.

const FONT_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")

const TAB_TEXTURES := [
	{
		"normal": preload("res://assets/ui/channel/kit/channel_tab_windus_normal.png"),
		"hover": preload("res://assets/ui/channel/kit/channel_tab_windus_hover.png"),
		"selected": preload("res://assets/ui/channel/kit/channel_tab_windus_selected.png"),
	},
	{
		"normal": preload("res://assets/ui/channel/kit/channel_tab_kadopan_normal.png"),
		"hover": preload("res://assets/ui/channel/kit/channel_tab_kadopan_hover.png"),
		"selected": preload("res://assets/ui/channel/kit/channel_tab_kadopan_selected.png"),
	},
	{
		"normal": preload("res://assets/ui/channel/kit/channel_tab_f3_normal.png"),
		"hover": preload("res://assets/ui/channel/kit/channel_tab_f3_hover.png"),
		"selected": preload("res://assets/ui/channel/kit/channel_tab_f3_selected.png"),
	},
	{
		"normal": preload("res://assets/ui/channel/kit/channel_tab_f4_normal.png"),
		"hover": preload("res://assets/ui/channel/kit/channel_tab_f4_hover.png"),
		"selected": preload("res://assets/ui/channel/kit/channel_tab_f4_selected.png"),
	},
]

const TEX_SLOT_NORMAL: Texture2D = preload("res://assets/ui/channel/kit/channel_slot_btn_normal.png")
const TEX_SLOT_HOVER: Texture2D = preload("res://assets/ui/channel/kit/channel_slot_btn_hover.png")
const TEX_SLOT_SELECTED: Texture2D = preload("res://assets/ui/channel/kit/channel_slot_btn_selected.png")

const TEX_PILL_EXCELLENT: Texture2D = preload("res://assets/ui/channel/kit/channel_status_pill_excellent.png")
const TEX_PILL_NORMAL: Texture2D = preload("res://assets/ui/channel/kit/channel_status_pill_normal.png")
const TEX_PILL_BUSY: Texture2D = preload("res://assets/ui/channel/kit/channel_status_pill_busy.png")

const BADGE_NEW_FRAMES: SpriteFrames = preload("res://assets/ui/channel/kit/channel_badge_new.tres")
const BADGE_PINGPONG := [0, 1, 2, 1]
const BADGE_STEP_SEC := 0.24

# Coordenadas canônicas relativas a ChannelWindow (94, 207) — 1_ServerSelect.dat & 1_ChannelSelect.dat
const TAB_LAYOUTS := [
	{"world_id": 1, "key": "F1", "default_name": "Windus", "pos": Vector2(30, 67), "recommended": true},
	{"world_id": 2, "key": "F2", "default_name": "Kadopan", "pos": Vector2(225, 67), "recommended": false},
	{"world_id": 3, "key": "F3", "default_name": "Em breve", "pos": Vector2(420, 67), "recommended": false},
	{"world_id": 4, "key": "F4", "default_name": "Em breve", "pos": Vector2(615, 67), "recommended": false},
]
const TAB_SIZE := Vector2(191, 73)

const SLOT_COL_X := [41.0, 294.0, 549.0]
const SLOT_START_Y := 154.0
const SLOT_STEP_Y := 36.0
const SLOT_ROWS := 5
const SLOT_COLS := 3
const SLOT_COUNT := 15
const SLOT_SIZE := Vector2(248, 36)

# Flutuação harmônica subpixel idêntica à LoginScreen (Sprite2D ignora snap_controls_to_pixels)
const LOGO_FLOAT_AMP_Y := 7.5
const LOGO_FLOAT_PERIOD_Y := 3.2
const LOGO_FLOAT_AMP_X := 2.2
const LOGO_FLOAT_PERIOD_X := 5.7
const LOGO_TILT_DEG := 1.35
const LOGO_TILT_PERIOD := 4.6
const LOGO_BREATH_AMP := 0.014

const DOT_IDLE := Color(0.58, 0.74, 0.88, 1.0)
const DOT_CONNECTING := Color(1.0, 0.76, 0.22, 1.0)
const DOT_CONNECTED := Color(0.36, 0.88, 0.48, 1.0)
const DOT_ERROR := Color(1.0, 0.36, 0.32, 1.0)

const AUDIO_ON_COLOR := Color(1.0, 0.86, 0.38, 0.96)
const AUDIO_MUTED_COLOR := Color(0.62, 0.65, 0.72, 0.88)

const TAB_NAME_COLOR_NORMAL := Color(0.84, 0.94, 1.0, 1.0)
const TAB_NAME_COLOR_ACTIVE := Color(1.0, 1.0, 1.0, 1.0)
const TAB_NAME_COLOR_DISABLED := Color(0.82, 0.84, 0.88, 0.88)
const TAB_NAME_OUTLINE_ACTIVE := Color(0.05, 0.16, 0.32, 0.96)
const TAB_NAME_OUTLINE_KADOPAN := Color(0.32, 0.10, 0.04, 0.96)
const TAB_NAME_OUTLINE_DISABLED := Color(0.14, 0.14, 0.16, 0.94)

const SLOT_TEXT_ACTIVE := Color(0.95, 0.95, 0.97, 1.0)
const SLOT_TEXT_SELECTED := Color(0.486, 0.957, 1.0, 1.0)
const SLOT_TEXT_DISABLED := Color(0.66, 0.68, 0.72, 0.9)
const SLOT_OUTLINE_ACTIVE := Color(0.06, 0.06, 0.08, 0.96)
const SLOT_OUTLINE_SELECTED := Color(0.0, 0.188, 0.282, 0.98)

const NOTICE_PTBR := "A jogabilidade pode ficar instável quando o canal estiver ocupado. Prefira um canal livre."

@onready var logo_sprite: Sprite2D = %Logo
@onready var server_tabs_layer: Control = %ServerTabsLayer
@onready var channel_slots_layer: Control = %ChannelSlotsLayer
@onready var warning_label: Label = %WarningLabel
@onready var back_button: TextureButton = %BackButton
@onready var refresh_button: TextureButton = %RefreshButton
@onready var enter_button: TextureButton = %EnterButton
@onready var enter_button_label: Label = %EnterButtonLabel
@onready var status_dot: ColorRect = %StatusDot
@onready var status_label: Label = %StatusLabel
@onready var sound_toggle_button: Button = %SoundToggleButton

var _selected_world_id: int = 1
var _selected_channel_id: int = 1
var _tab_entries: Array[Dictionary] = []
var _slot_entries: Array[Dictionary] = []
var _waiting: bool = false
var _empty_btn_style: StyleBoxEmpty = null

var _logo_base_pos: Vector2 = Vector2(512.5, 102.0)
var _logo_base_scale: Vector2 = Vector2(0.5, 0.5)
var _logo_float_time: float = 0.0

var _new_badge_root: Control = null
var _new_badge_rect: TextureRect = null
var _badge_elapsed: float = 0.0
var _badge_step_idx: int = 0


func _ready() -> void:
	_empty_btn_style = StyleBoxEmpty.new()

	_logo_base_pos = logo_sprite.position
	_logo_base_scale = logo_sprite.scale
	logo_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	_update_logo_float()

	AudioManager.play_bgm("login")
	AudioManager.mute_changed.connect(_on_audio_mute_changed)
	sound_toggle_button.pressed.connect(_on_sound_toggle_pressed)
	_refresh_sound_toggle()

	warning_label.text = NOTICE_PTBR

	back_button.pressed.connect(_on_back_pressed)
	refresh_button.pressed.connect(_on_refresh_pressed)
	enter_button.pressed.connect(_on_enter_pressed)

	NetworkClient.channel_list_received.connect(_on_channel_list_received)
	NetworkClient.channel_selected.connect(_on_channel_selected)
	NetworkClient.disconnected.connect(_on_disconnected)
	NetworkClient.connection_error.connect(_on_connection_error)
	NetworkClient.notice_received.connect(_on_notice_received)

	_build_tabs()
	_build_channel_slots()

	if GameState.servers.is_empty():
		_refresh_tab_states()
		_populate_channels()
		_set_footer_status("Carregando lista de servidores e canais...", DOT_CONNECTING)
		if NetworkClient.is_ws_connected():
			NetworkClient.send_channel_list()
	else:
		_select_world(_find_first_open_world(), false)


func _exit_tree() -> void:
	if AudioManager.mute_changed.is_connected(_on_audio_mute_changed):
		AudioManager.mute_changed.disconnect(_on_audio_mute_changed)
	if NetworkClient.channel_list_received.is_connected(_on_channel_list_received):
		NetworkClient.channel_list_received.disconnect(_on_channel_list_received)
	if NetworkClient.channel_selected.is_connected(_on_channel_selected):
		NetworkClient.channel_selected.disconnect(_on_channel_selected)
	if NetworkClient.disconnected.is_connected(_on_disconnected):
		NetworkClient.disconnected.disconnect(_on_disconnected)
	if NetworkClient.connection_error.is_connected(_on_connection_error):
		NetworkClient.connection_error.disconnect(_on_connection_error)
	if NetworkClient.notice_received.is_connected(_on_notice_received):
		NetworkClient.notice_received.disconnect(_on_notice_received)


func _process(delta: float) -> void:
	_logo_float_time += delta
	_update_logo_float()
	_update_new_badge_pulse(delta)


func _update_logo_float() -> void:
	var t := _logo_float_time
	var dy := sin(t * TAU / LOGO_FLOAT_PERIOD_Y) * LOGO_FLOAT_AMP_Y
	var dx := sin(t * TAU / LOGO_FLOAT_PERIOD_X + 0.6) * LOGO_FLOAT_AMP_X
	var tilt := deg_to_rad(LOGO_TILT_DEG) * sin(t * TAU / LOGO_TILT_PERIOD + 1.1)
	var breath := 1.0 + LOGO_BREATH_AMP * sin(t * TAU / LOGO_FLOAT_PERIOD_Y - 0.55)
	logo_sprite.position = _logo_base_pos + Vector2(dx, dy)
	logo_sprite.rotation = tilt
	logo_sprite.scale = _logo_base_scale * breath


func _update_new_badge_pulse(delta: float) -> void:
	if _new_badge_root == null or not _new_badge_root.visible or _new_badge_rect == null:
		return
	_badge_elapsed += delta
	if _badge_elapsed >= BADGE_STEP_SEC:
		_badge_elapsed -= BADGE_STEP_SEC
		_badge_step_idx = (_badge_step_idx + 1) % BADGE_PINGPONG.size()
		var frame_i: int = BADGE_PINGPONG[_badge_step_idx]
		var tex := BADGE_NEW_FRAMES.get_frame_texture(&"pulse", frame_i)
		if tex != null:
			_new_badge_rect.texture = tex
	var pulse_scale := 1.0 + 0.035 * sin(_logo_float_time * 4.8)
	_new_badge_root.scale = Vector2(pulse_scale, pulse_scale)


func _apply_empty_button_styles(btn: Button) -> void:
	btn.flat = true
	btn.focus_mode = Control.FOCUS_NONE
	btn.add_theme_stylebox_override("normal", _empty_btn_style)
	btn.add_theme_stylebox_override("hover", _empty_btn_style)
	btn.add_theme_stylebox_override("pressed", _empty_btn_style)
	btn.add_theme_stylebox_override("disabled", _empty_btn_style)
	btn.add_theme_stylebox_override("focus", _empty_btn_style)


# ==============================================================================
# Construção das 4 Abas de Servidor (1_ServerSelect.dat) + Selo "NOVO"
# ==============================================================================

func _build_tabs() -> void:
	for child in server_tabs_layer.get_children():
		child.queue_free()
	_tab_entries.clear()
	_new_badge_root = null
	_new_badge_rect = null

	for i in range(TAB_LAYOUTS.size()):
		var cfg: Dictionary = TAB_LAYOUTS[i]
		var wid := int(cfg["world_id"])
		var tex_set: Dictionary = TAB_TEXTURES[i]

		var holder := Control.new()
		holder.name = "ServerTab_%d" % wid
		holder.position = cfg["pos"]
		holder.size = TAB_SIZE

		var bg := TextureRect.new()
		bg.name = "TabBg"
		bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		bg.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		bg.stretch_mode = TextureRect.STRETCH_SCALE
		bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bg.texture = tex_set["normal"]
		holder.add_child(bg)

		var key_lbl := Label.new()
		key_lbl.name = "KeyLabel"
		key_lbl.position = Vector2(14, 9)
		key_lbl.size = Vector2(36, 16)
		key_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		key_lbl.text = str(cfg["key"])
		key_lbl.add_theme_font_override("font", FONT_BOLD)
		key_lbl.add_theme_font_size_override("font_size", 11)
		key_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 0.96))
		key_lbl.add_theme_color_override("font_outline_color", Color(0.08, 0.14, 0.22, 0.96))
		key_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.78))
		key_lbl.add_theme_constant_override("outline_size", 2)
		key_lbl.add_theme_constant_override("shadow_offset_y", 1)
		holder.add_child(key_lbl)

		var name_lbl := Label.new()
		name_lbl.name = "NameLabel"
		name_lbl.position = Vector2(14, 28)
		name_lbl.size = Vector2(96, 34)
		name_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		name_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		name_lbl.text = str(cfg["default_name"])
		name_lbl.add_theme_font_override("font", FONT_BOLD)
		name_lbl.add_theme_font_size_override("font_size", 15 if wid <= 2 else 12)
		name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_NORMAL)
		name_lbl.add_theme_color_override("font_outline_color", TAB_NAME_OUTLINE_ACTIVE)
		name_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.85))
		name_lbl.add_theme_constant_override("outline_size", 3)
		name_lbl.add_theme_constant_override("shadow_offset_y", 1)
		holder.add_child(name_lbl)

		var btn := Button.new()
		btn.name = "HitButton"
		btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		_apply_empty_button_styles(btn)
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var tab_idx := i
		btn.pressed.connect(func() -> void: _on_tab_pressed(wid))
		btn.mouse_entered.connect(func() -> void: _on_tab_hover_changed(tab_idx, true))
		btn.mouse_exited.connect(func() -> void: _on_tab_hover_changed(tab_idx, false))
		holder.add_child(btn)

		server_tabs_layer.add_child(holder)
		_tab_entries.append({
			"index": i,
			"world_id": wid,
			"key": str(cfg["key"]),
			"default_name": str(cfg["default_name"]),
			"recommended": bool(cfg["recommended"]),
			"holder": holder,
			"bg": bg,
			"key_label": key_lbl,
			"name_label": name_lbl,
			"button": btn,
			"textures": tex_set,
			"open": false,
			"hovered": false,
		})

	# Selo pulsante "NOVO" sobre o canto superior direito de F1 Windus (acima de todas as abas)
	var badge_root := Control.new()
	badge_root.name = "NewBadge"
	badge_root.size = Vector2(82, 42)
	badge_root.pivot_offset = badge_root.size * 0.5
	badge_root.position = Vector2(142, 46)
	badge_root.mouse_filter = Control.MOUSE_FILTER_IGNORE

	var badge_rect := TextureRect.new()
	badge_rect.name = "BadgeSprite"
	badge_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	badge_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
	badge_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	badge_rect.stretch_mode = TextureRect.STRETCH_SCALE
	badge_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	badge_rect.texture = BADGE_NEW_FRAMES.get_frame_texture(&"pulse", 0)
	badge_root.add_child(badge_rect)

	var badge_lbl := Label.new()
	badge_lbl.name = "BadgeLabel"
	badge_lbl.set_anchors_preset(Control.PRESET_FULL_RECT)
	badge_lbl.pivot_offset = badge_root.size * 0.5
	badge_lbl.rotation_degrees = -6.0
	badge_lbl.offset_top = -1.0
	badge_lbl.offset_bottom = -1.0
	badge_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	badge_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	badge_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	badge_lbl.text = "NOVO"
	badge_lbl.add_theme_font_override("font", FONT_BOLD)
	badge_lbl.add_theme_font_size_override("font_size", 11)
	badge_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	badge_lbl.add_theme_color_override("font_outline_color", Color(0.72, 0.14, 0.0, 0.98))
	badge_lbl.add_theme_color_override("font_shadow_color", Color(0.32, 0.04, 0.0, 0.82))
	badge_lbl.add_theme_constant_override("outline_size", 3)
	badge_lbl.add_theme_constant_override("shadow_offset_y", 1)
	badge_root.add_child(badge_lbl)

	server_tabs_layer.add_child(badge_root)
	_new_badge_root = badge_root
	_new_badge_rect = badge_rect


func _refresh_tab_states() -> void:
	for entry in _tab_entries:
		var wid: int = entry["world_id"]
		var world_data := _get_world_data(wid)
		var channels: Array = world_data.get("channels", []) if world_data.get("channels") is Array else []
		var is_open := (
			not world_data.is_empty()
			and str(world_data.get("status", "open")).to_lower() == "open"
			and not channels.is_empty()
		)
		entry["open"] = is_open

		var holder: Control = entry["holder"]
		var bg: TextureRect = entry["bg"]
		var name_lbl: Label = entry["name_label"]
		var key_lbl: Label = entry["key_label"]
		var btn: Button = entry["button"]
		var tex_set: Dictionary = entry["textures"]

		btn.disabled = (not is_open) or _waiting
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if (is_open and not _waiting) else Control.CURSOR_ARROW

		if is_open:
			var wname := str(world_data.get("name", entry["default_name"])).strip_edges()
			if wname.is_empty():
				wname = str(entry["default_name"])
			name_lbl.text = wname
			var is_kadopan := (wid == 2)
			name_lbl.add_theme_font_size_override("font_size", 13 if (is_kadopan or wname.length() > 6) else 15)
			name_lbl.position = Vector2(11 if is_kadopan else 14, 30 if is_kadopan else 28)
			holder.modulate = Color(1.0, 1.0, 1.0, 1.0)
			bg.modulate = Color(1.0, 1.0, 1.0, 1.0)
			key_lbl.modulate = Color(1.0, 1.0, 1.0, 1.0)

			var outline_col := TAB_NAME_OUTLINE_KADOPAN if wid == 2 else TAB_NAME_OUTLINE_ACTIVE
			if wid == _selected_world_id:
				bg.texture = tex_set["selected"]
				name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_ACTIVE)
				name_lbl.add_theme_color_override("font_outline_color", outline_col)
			elif bool(entry["hovered"]):
				bg.texture = tex_set["hover"]
				name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_ACTIVE)
				name_lbl.add_theme_color_override("font_outline_color", outline_col)
			else:
				bg.texture = tex_set["normal"]
				name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_NORMAL)
				name_lbl.add_theme_color_override("font_outline_color", outline_col)
			btn.tooltip_text = "%s (%s) — %d canais" % [wname, str(entry["key"]), channels.size()]
		else:
			name_lbl.text = "Em breve"
			name_lbl.add_theme_font_size_override("font_size", 12)
			name_lbl.position = Vector2(14, 34)
			name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_DISABLED)
			name_lbl.add_theme_color_override("font_outline_color", TAB_NAME_OUTLINE_DISABLED)
			bg.texture = tex_set["normal"]
			holder.modulate = Color(1.0, 1.0, 1.0, 1.0)
			bg.modulate = Color(0.64, 0.66, 0.72, 0.76)
			key_lbl.modulate = Color(0.86, 0.88, 0.92, 0.90)
			btn.tooltip_text = "Servidor indisponível no momento"

		if bool(entry["recommended"]) and _new_badge_root != null:
			_new_badge_root.visible = is_open


func _on_tab_pressed(world_id: int) -> void:
	if _waiting or world_id == _selected_world_id:
		return
	for entry in _tab_entries:
		if int(entry["world_id"]) == world_id and bool(entry["open"]):
			AudioManager.play_sfx("ui_click")
			_select_world(world_id, true)
			return


func _on_tab_hover_changed(tab_idx: int, hovered: bool) -> void:
	if tab_idx < 0 or tab_idx >= _tab_entries.size():
		return
	var entry: Dictionary = _tab_entries[tab_idx]
	entry["hovered"] = hovered
	if not bool(entry["open"]) or _waiting:
		return
	var wid: int = entry["world_id"]
	if wid == _selected_world_id:
		return
	var bg: TextureRect = entry["bg"]
	var name_lbl: Label = entry["name_label"]
	var tex_set: Dictionary = entry["textures"]
	bg.texture = tex_set["hover"] if hovered else tex_set["normal"]
	name_lbl.add_theme_color_override("font_color", TAB_NAME_COLOR_ACTIVE if hovered else TAB_NAME_COLOR_NORMAL)


# ==============================================================================
# Grade Clássica 3×5 (15 Slots — 1_ChannelSelect.dat)
# ==============================================================================

func _build_channel_slots() -> void:
	for child in channel_slots_layer.get_children():
		child.queue_free()
	_slot_entries.clear()

	for slot_idx in range(SLOT_COUNT):
		var col: int = slot_idx / SLOT_ROWS
		var row: int = slot_idx % SLOT_ROWS
		var pos := Vector2(SLOT_COL_X[col], SLOT_START_Y + float(row) * SLOT_STEP_Y)

		var cell := Control.new()
		cell.name = "ChannelSlot_%02d" % (slot_idx + 1)
		cell.position = pos
		cell.size = SLOT_SIZE

		var bg := TextureRect.new()
		bg.name = "SlotBg"
		bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		bg.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		bg.stretch_mode = TextureRect.STRETCH_SCALE
		bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bg.texture = TEX_SLOT_NORMAL
		cell.add_child(bg)

		var ch_lbl := Label.new()
		ch_lbl.name = "ChannelLabel"
		ch_lbl.position = Vector2(13, 0)
		ch_lbl.size = Vector2(70, 36)
		ch_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		ch_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		ch_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		ch_lbl.text = "---"
		ch_lbl.add_theme_font_override("font", FONT_BOLD)
		ch_lbl.add_theme_font_size_override("font_size", 11)
		ch_lbl.add_theme_color_override("font_color", SLOT_TEXT_DISABLED)
		ch_lbl.add_theme_color_override("font_outline_color", SLOT_OUTLINE_ACTIVE)
		ch_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.8))
		ch_lbl.add_theme_constant_override("outline_size", 2)
		ch_lbl.add_theme_constant_override("shadow_offset_y", 1)
		cell.add_child(ch_lbl)

		var pill := TextureRect.new()
		pill.name = "StatusPill"
		pill.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		pill.position = Vector2(96, 10)
		pill.size = Vector2(136, 16)
		pill.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		pill.stretch_mode = TextureRect.STRETCH_SCALE
		pill.mouse_filter = Control.MOUSE_FILTER_IGNORE
		pill.visible = false
		pill.texture = TEX_PILL_EXCELLENT
		cell.add_child(pill)

		var pill_lbl := Label.new()
		pill_lbl.name = "StatusPillLabel"
		pill_lbl.position = Vector2(96, 8)
		pill_lbl.size = Vector2(136, 20)
		pill_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		pill_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		pill_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		pill_lbl.visible = false
		pill_lbl.text = "Excelente"
		pill_lbl.add_theme_font_override("font", FONT_BOLD)
		pill_lbl.add_theme_font_size_override("font_size", 10)
		pill_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		pill_lbl.add_theme_color_override("font_outline_color", Color(0.08, 0.08, 0.08, 0.96))
		pill_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.85))
		pill_lbl.add_theme_constant_override("outline_size", 2)
		pill_lbl.add_theme_constant_override("shadow_offset_y", 1)
		cell.add_child(pill_lbl)

		var btn := Button.new()
		btn.name = "HitButton"
		btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		_apply_empty_button_styles(btn)
		btn.disabled = true
		var idx := slot_idx
		btn.pressed.connect(func() -> void: _on_slot_pressed(idx))
		btn.gui_input.connect(func(ev: InputEvent) -> void: _on_slot_gui_input(idx, ev))
		btn.mouse_entered.connect(func() -> void: _on_slot_hover_changed(idx, true))
		btn.mouse_exited.connect(func() -> void: _on_slot_hover_changed(idx, false))
		cell.add_child(btn)

		channel_slots_layer.add_child(cell)
		_slot_entries.append({
			"slot_index": slot_idx,
			"col": col,
			"row": row,
			"cell": cell,
			"bg": bg,
			"label": ch_lbl,
			"pill": pill,
			"pill_label": pill_lbl,
			"button": btn,
			"active": false,
			"hovered": false,
			"channel_id": 0,
			"channel_label": "---",
			"status_key": "excellent",
			"load": 0,
			"max_load": 100,
		})


func _resolve_channel_status(ch: Dictionary) -> String:
	var explicit := str(ch.get("status", "")).strip_edges().to_lower()
	if explicit in ["excellent", "normal", "busy"]:
		return explicit
	var load_val := float(ch.get("load", ch.get("players", 0)))
	var max_val := maxf(1.0, float(ch.get("max_load", ch.get("max_players", 100))))
	var ratio := load_val / max_val
	if ratio >= 0.8:
		return "busy"
	if ratio >= 0.4:
		return "normal"
	return "excellent"


func _status_to_ptbr(status_key: String) -> String:
	match status_key:
		"busy":
			return "Ocupado"
		"normal":
			return "Normal"
		_:
			return "Excelente"


func _status_to_pill_texture(status_key: String) -> Texture2D:
	match status_key:
		"busy":
			return TEX_PILL_BUSY
		"normal":
			return TEX_PILL_NORMAL
		_:
			return TEX_PILL_EXCELLENT


func _populate_channels() -> void:
	var world_data := _get_world_data(_selected_world_id)
	var channels: Array = world_data.get("channels", []) if world_data.get("channels") is Array else []

	var valid_selected := false
	for ch in channels:
		if ch is Dictionary and int(ch.get("channel_id", 0)) == _selected_channel_id:
			valid_selected = true
			break
	if not valid_selected:
		if not channels.is_empty() and channels[0] is Dictionary:
			_selected_channel_id = int(channels[0].get("channel_id", 1))
		else:
			_selected_channel_id = 0

	for i in range(SLOT_COUNT):
		var slot: Dictionary = _slot_entries[i]
		var cell: Control = slot["cell"]
		var bg: TextureRect = slot["bg"]
		var ch_lbl: Label = slot["label"]
		var pill: TextureRect = slot["pill"]
		var pill_lbl: Label = slot["pill_label"]
		var btn: Button = slot["button"]

		if i < channels.size() and channels[i] is Dictionary:
			var ch: Dictionary = channels[i]
			var cid := int(ch.get("channel_id", i + 1))
			var label_txt := str(ch.get("label", ch.get("name", ""))).strip_edges()
			if label_txt.is_empty():
				label_txt = "CH.%02d" % cid
			var status_key := _resolve_channel_status(ch)
			var status_ptbr := _status_to_ptbr(status_key)
			var load_val := int(ch.get("load", ch.get("players", 0)))
			var max_load := int(ch.get("max_load", ch.get("max_players", 100)))

			slot["active"] = true
			slot["channel_id"] = cid
			slot["channel_label"] = label_txt
			slot["status_key"] = status_key
			slot["load"] = load_val
			slot["max_load"] = max_load

			cell.modulate = Color(1.0, 1.0, 1.0, 1.0)
			ch_lbl.text = label_txt
			pill.texture = _status_to_pill_texture(status_key)
			pill.visible = true
			pill_lbl.text = status_ptbr
			pill_lbl.visible = true
			btn.disabled = _waiting
			btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if not _waiting else Control.CURSOR_ARROW
			btn.tooltip_text = "%s — %s (%d/%d jogadores)\nClique duplo ou Enter para entrar" % [
				label_txt,
				status_ptbr,
				load_val,
				max_load,
			]
		else:
			slot["active"] = false
			slot["hovered"] = false
			slot["channel_id"] = 0
			slot["channel_label"] = "---"
			slot["status_key"] = "excellent"
			slot["load"] = 0
			slot["max_load"] = 100

			cell.modulate = Color(0.86, 0.88, 0.92, 0.42)
			bg.texture = TEX_SLOT_NORMAL
			ch_lbl.text = "---"
			ch_lbl.add_theme_color_override("font_color", SLOT_TEXT_DISABLED)
			ch_lbl.add_theme_color_override("font_outline_color", SLOT_OUTLINE_ACTIVE)
			pill.visible = false
			pill_lbl.visible = false
			btn.disabled = true
			btn.mouse_default_cursor_shape = Control.CURSOR_ARROW
			btn.tooltip_text = ""

	_refresh_slot_visuals()
	enter_button.disabled = _waiting or _selected_channel_id <= 0 or channels.is_empty()
	enter_button.modulate = Color(0.66, 0.66, 0.74, 0.88) if enter_button.disabled else Color(1.0, 1.0, 1.0, 1.0)

	if channels.is_empty():
		_set_footer_status("Nenhum canal disponível neste servidor", DOT_IDLE)
	else:
		_update_status_summary()


func _refresh_slot_visuals() -> void:
	for slot in _slot_entries:
		if not bool(slot["active"]):
			continue
		var bg: TextureRect = slot["bg"]
		var ch_lbl: Label = slot["label"]
		var cid: int = slot["channel_id"]
		if cid == _selected_channel_id:
			bg.texture = TEX_SLOT_SELECTED
			ch_lbl.add_theme_color_override("font_color", SLOT_TEXT_SELECTED)
			ch_lbl.add_theme_color_override("font_outline_color", SLOT_OUTLINE_SELECTED)
		elif bool(slot["hovered"]):
			bg.texture = TEX_SLOT_HOVER
			ch_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
			ch_lbl.add_theme_color_override("font_outline_color", SLOT_OUTLINE_ACTIVE)
		else:
			bg.texture = TEX_SLOT_NORMAL
			ch_lbl.add_theme_color_override("font_color", SLOT_TEXT_ACTIVE)
			ch_lbl.add_theme_color_override("font_outline_color", SLOT_OUTLINE_ACTIVE)


func _on_slot_pressed(slot_idx: int) -> void:
	if _waiting or slot_idx < 0 or slot_idx >= _slot_entries.size():
		return
	var slot: Dictionary = _slot_entries[slot_idx]
	if not bool(slot["active"]):
		return
	var cid: int = slot["channel_id"]
	if cid != _selected_channel_id:
		AudioManager.play_sfx("ui_click")
	_select_channel(cid)


func _on_slot_gui_input(slot_idx: int, event: InputEvent) -> void:
	if _waiting or slot_idx < 0 or slot_idx >= _slot_entries.size():
		return
	var slot: Dictionary = _slot_entries[slot_idx]
	if not bool(slot["active"]):
		return
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.double_click and mb.button_index == MOUSE_BUTTON_LEFT:
			_select_channel(int(slot["channel_id"]))
			_on_enter_pressed()


func _on_slot_hover_changed(slot_idx: int, hovered: bool) -> void:
	if slot_idx < 0 or slot_idx >= _slot_entries.size():
		return
	var slot: Dictionary = _slot_entries[slot_idx]
	slot["hovered"] = hovered
	if not bool(slot["active"]) or _waiting:
		return
	_refresh_slot_visuals()


# ==============================================================================
# Seleção de Mundo e Canal + Navegação por Teclado
# ==============================================================================

func _find_first_open_world() -> int:
	for s in GameState.servers:
		if s is Dictionary and str(s.get("status", "open")).to_lower() == "open":
			var chs: Variant = s.get("channels", [])
			if chs is Array and not chs.is_empty():
				return int(s.get("world_id", 1))
	return 1


func _get_world_data(world_id: int) -> Dictionary:
	for s in GameState.servers:
		if s is Dictionary and int(s.get("world_id", 0)) == world_id:
			return s
	return {}


func _select_world(world_id: int, _play_sound: bool = false) -> void:
	_selected_world_id = world_id
	_refresh_tab_states()
	_populate_channels()


func _select_channel(channel_id: int) -> void:
	_selected_channel_id = channel_id
	_refresh_slot_visuals()
	_update_status_summary()


func _find_selected_slot_index() -> int:
	for i in range(_slot_entries.size()):
		var slot: Dictionary = _slot_entries[i]
		if bool(slot["active"]) and int(slot["channel_id"]) == _selected_channel_id:
			return i
	for i in range(_slot_entries.size()):
		if bool(_slot_entries[i]["active"]):
			return i
	return -1


func _navigate_slots(dcol: int, drow: int) -> void:
	var cur := _find_selected_slot_index()
	if cur < 0:
		return
	var col: int = cur / SLOT_ROWS
	var row: int = cur % SLOT_ROWS

	if drow != 0:
		for step in range(1, SLOT_COUNT + 1):
			var next_idx := (cur + drow * step + SLOT_COUNT) % SLOT_COUNT
			if bool(_slot_entries[next_idx]["active"]):
				if next_idx != cur:
					AudioManager.play_sfx("ui_click")
					_select_channel(int(_slot_entries[next_idx]["channel_id"]))
				return
	elif dcol != 0:
		for step in range(1, SLOT_COLS + 1):
			var next_col := (col + dcol * step + SLOT_COLS) % SLOT_COLS
			var candidate := next_col * SLOT_ROWS + row
			if bool(_slot_entries[candidate]["active"]):
				if candidate != cur:
					AudioManager.play_sfx("ui_click")
					_select_channel(int(_slot_entries[candidate]["channel_id"]))
				return
			# Se a linha exata não existir naquela coluna, cai no último slot ativo da coluna
			for r in range(SLOT_ROWS - 1, -1, -1):
				var fallback := next_col * SLOT_ROWS + r
				if bool(_slot_entries[fallback]["active"]):
					if fallback != cur:
						AudioManager.play_sfx("ui_click")
						_select_channel(int(_slot_entries[fallback]["channel_id"]))
					return


func _unhandled_key_input(event: InputEvent) -> void:
	if not (event is InputEventKey):
		return
	var key_event := event as InputEventKey
	if not key_event.pressed or key_event.echo:
		return

	if key_event.keycode == KEY_M and not key_event.ctrl_pressed and not key_event.alt_pressed and not key_event.meta_pressed:
		_on_sound_toggle_pressed()
		get_viewport().set_input_as_handled()
		return

	if _waiting:
		return

	match key_event.keycode:
		KEY_F1:
			_on_tab_pressed(1)
			get_viewport().set_input_as_handled()
		KEY_F2:
			_on_tab_pressed(2)
			get_viewport().set_input_as_handled()
		KEY_F3:
			_on_tab_pressed(3)
			get_viewport().set_input_as_handled()
		KEY_F4:
			_on_tab_pressed(4)
			get_viewport().set_input_as_handled()
		KEY_F5:
			_on_refresh_pressed()
			get_viewport().set_input_as_handled()
		KEY_UP:
			_navigate_slots(0, -1)
			get_viewport().set_input_as_handled()
		KEY_DOWN:
			_navigate_slots(0, 1)
			get_viewport().set_input_as_handled()
		KEY_LEFT:
			_navigate_slots(-1, 0)
			get_viewport().set_input_as_handled()
		KEY_RIGHT:
			_navigate_slots(1, 0)
			get_viewport().set_input_as_handled()
		KEY_ENTER, KEY_KP_ENTER:
			_on_enter_pressed()
			get_viewport().set_input_as_handled()
		KEY_ESCAPE:
			_on_back_pressed()
			get_viewport().set_input_as_handled()


# ==============================================================================
# Rodapé de Status & Áudio (padrão visual idêntico ao LoginScreen)
# ==============================================================================

func _set_footer_status(msg: String, dot_color: Color) -> void:
	status_dot.color = dot_color
	status_label.text = msg


func _update_status_summary() -> void:
	var w := _get_world_data(_selected_world_id)
	var wname := str(w.get("name", "Windus"))
	var clabel := "CH.%02d" % _selected_channel_id
	var status_ptbr := "Excelente"
	for slot in _slot_entries:
		if bool(slot["active"]) and int(slot["channel_id"]) == _selected_channel_id:
			clabel = str(slot["channel_label"])
			status_ptbr = _status_to_ptbr(str(slot["status_key"]))
			break
	var user_prefix := ("%s • " % GameState.username) if not GameState.username.is_empty() else ""
	var dot := DOT_CONNECTED if NetworkClient.is_ws_connected() else DOT_IDLE
	_set_footer_status("%s%s — %s (%s)" % [user_prefix, wname, clabel, status_ptbr], dot)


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


func _set_waiting(waiting: bool) -> void:
	_waiting = waiting
	enter_button.disabled = waiting or _selected_channel_id <= 0
	refresh_button.disabled = waiting
	enter_button.modulate = Color(0.66, 0.66, 0.74, 0.88) if enter_button.disabled else Color(1.0, 1.0, 1.0, 1.0)
	refresh_button.modulate = Color(0.66, 0.66, 0.74, 0.88) if waiting else Color(1.0, 1.0, 1.0, 1.0)
	enter_button_label.text = "..." if waiting else "Entrar"
	_refresh_tab_states()
	for slot in _slot_entries:
		var btn: Button = slot["button"]
		btn.disabled = waiting or not bool(slot["active"])
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if not btn.disabled else Control.CURSOR_ARROW


# ==============================================================================
# Ações e Sinais de Rede (channel.list / channel.select / channel.selected)
# ==============================================================================

func _on_channel_list_received(_payload: Dictionary) -> void:
	_set_waiting(false)
	var target_world := _selected_world_id
	var wdata := _get_world_data(target_world)
	if wdata.is_empty() or str(wdata.get("status", "open")).to_lower() != "open":
		target_world = _find_first_open_world()
	_select_world(target_world, false)


func _on_channel_selected(_payload: Dictionary) -> void:
	_set_waiting(false)
	SceneRouter.go_to("char_select")


func _on_refresh_pressed() -> void:
	if _waiting:
		return
	AudioManager.play_sfx("ui_click")
	if NetworkClient.is_ws_connected():
		_set_footer_status("Atualizando canais...", DOT_CONNECTING)
		NetworkClient.send_channel_list()
	else:
		_refresh_tab_states()
		_populate_channels()


func _on_enter_pressed() -> void:
	if _waiting or _selected_channel_id <= 0 or enter_button.disabled:
		return
	AudioManager.play_sfx("ui_click")
	_set_waiting(true)
	var w := _get_world_data(_selected_world_id)
	var wname := str(w.get("name", "Windus"))
	_set_footer_status("Entrando em %s..." % wname, DOT_CONNECTING)
	NetworkClient.send_channel_select(_selected_world_id, _selected_channel_id)


func _on_back_pressed() -> void:
	AudioManager.play_sfx("ui_click")
	_set_waiting(false)
	NetworkClient.disconnect_from_server()
	GameState.reset_session()
	SceneRouter.go_to("login")


func _on_disconnected(reason: String) -> void:
	_set_waiting(false)
	_set_footer_status("Conexão perdida: %s" % reason, DOT_ERROR)
	SceneRouter.go_to("login")


func _on_connection_error(message: String) -> void:
	_set_waiting(false)
	_set_footer_status(message, DOT_ERROR)


func _on_notice_received(payload: Dictionary) -> void:
	if not _waiting:
		return
	_set_waiting(false)
	var msg := str(payload.get("message", "")).strip_edges()
	if msg.is_empty():
		var lines: Variant = payload.get("lines", [])
		if lines is Array and not lines.is_empty():
			msg = str(lines[0])
	if msg.is_empty():
		msg = "Não foi possível entrar no canal selecionado."
	_set_footer_status(msg, DOT_ERROR)

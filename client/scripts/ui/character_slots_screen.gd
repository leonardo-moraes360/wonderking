extends Control

## Fase 2 — Seleção de Personagem (PT-BR) montada 100% sobre o Character Select UI Kit 2× HD
## (Nano Banana 3 + shared/data/charselect_layout.json) e assets compartilhados de Login/Canal.

const FONT_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_REGULAR: FontFile = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")

const PAPERDOLL_SCENE: PackedScene = preload("res://scenes/entities/PaperDollAvatar.tscn")

const TEX_SLOT_FRAME_NORMAL: Texture2D = preload("res://assets/ui/charselect/kit/charselect_slot_frame_normal.png")
const TEX_SLOT_FRAME_HOVER: Texture2D = preload("res://assets/ui/charselect/kit/charselect_slot_frame_hover.png")
const TEX_SLOT_FRAME_SELECTED: Texture2D = preload("res://assets/ui/charselect/kit/charselect_slot_frame_selected.png")

const TEX_STAT_CARD: Texture2D = preload("res://assets/ui/charselect/kit/charselect_stat_card.png")
const TEX_EXP_FILL: Texture2D = preload("res://assets/ui/charselect/kit/charselect_exp_fill.png")

const TEX_EMPTY_BANNER_NORMAL: Texture2D = preload("res://assets/ui/charselect/kit/charselect_empty_banner_normal.png")
const TEX_EMPTY_BANNER_HOVER: Texture2D = preload("res://assets/ui/charselect/kit/charselect_empty_banner_hover.png")

const TEX_STAGE_RING_NORMAL: Texture2D = preload("res://assets/ui/charselect/kit/charselect_stage_ring_normal.png")
const TEX_STAGE_RING_SELECTED: Texture2D = preload("res://assets/ui/charselect/kit/charselect_stage_ring_selected.png")

const TEX_BTN_YELLOW_NORMAL: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_normal.png")
const TEX_BTN_YELLOW_HOVER: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_hover.png")
const TEX_BTN_YELLOW_PRESSED: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_pressed.png")

# Coordenadas canônicas de charselect_layout.json (1_CharacterSelect.dat)
const SLOT_COUNT := 3
const SLOT_FRAME_X := [13.0, 349.0, 685.0]
const SLOT_FRAME_Y := 115.0
const SLOT_FRAME_SIZE := Vector2(327.0, 544.0)

# Vidro fosco encaixado sob a borda da moldura (sem vazar nem deixar fresta)
const GLASS_LOCAL_POS := Vector2(9.0, 9.0)
const GLASS_LOCAL_SIZE := Vector2(309.0, 526.0)
const GLASS_CORNER_RADIUS := 15

# Posições locais relativas a cada SlotCard (327x544)
const STAT_CARD_LOCAL_POS := Vector2(26.0, 353.0)
const STAT_CARD_SIZE := Vector2(275.0, 170.0)
const EXP_TRACK_LOCAL_POS := Vector2(52.5, 124.0)
const EXP_TRACK_SIZE := Vector2(107.0, 15.5)

const EMPTY_BANNER_LOCAL_POS := Vector2(49.0, 155.0)
const EMPTY_BANNER_SIZE := Vector2(228.0, 48.0)

const STAGE_RING_LOCAL_POS := Vector2(89.0, 267.0)
const STAGE_RING_SIZE := Vector2(148.0, 36.0)
const CHARACTER_FEET_LOCAL := Vector2(163.0, 285.0)

# Geometria exata das 7 linhas do charselect_stat_card.png (1x: 275x170)
const LEFT_ROW_FIELDS := [
	{"key": "name", "label": "Nome", "y": 7.0},
	{"key": "class_name", "label": "Classe", "y": 29.5},
	{"key": "level", "label": "Nível", "y": 52.5},
	{"key": "hp", "label": "HP", "y": 75.5},
	{"key": "mp", "label": "MP", "y": 98.5},
	{"key": "exp", "label": "EXP", "y": 122.5},
	{"key": "guild", "label": "Guilda", "y": 144.5},
]

const RIGHT_ROW_FIELDS := [
	{"key": "str", "label": "FOR", "y": 7.0},
	{"key": "dex", "label": "AGI", "y": 29.5},
	{"key": "int", "label": "INT", "y": 52.5},
	{"key": "luck", "label": "SOR", "y": 75.5},
	{"key": "vit", "label": "VIT", "y": 98.5},
	{"key": "wis", "label": "ESP", "y": 122.5},
]

# Cores canônicas de 1_CharacterSelect.dat / charselect_layout.json
const COL_STAT_LABEL := Color8(196, 196, 196, 255)
const COL_STAT_LABEL_OUTLINE := Color8(24, 24, 24, 245)
const COL_VAL_NAME := Color8(255, 255, 255, 255)
const COL_VAL_DEFAULT := Color8(201, 201, 201, 255)
const COL_VAL_HP := Color8(255, 60, 0, 255)
const COL_VAL_HP_OUTLINE := Color8(26, 6, 0, 245)
const COL_VAL_MP := Color8(0, 96, 255, 255)
const COL_VAL_MP_OUTLINE := Color8(0, 16, 48, 245)
const COL_VAL_EXP := Color8(20, 20, 20, 255)
const COL_VAL_EXP_OUTLINE := Color8(240, 240, 240, 225)
const COL_VAL_OUTLINE := Color8(17, 17, 17, 245)

const COL_BANNER_NORMAL := Color(1.0, 1.0, 1.0, 1.0)
const COL_BANNER_NORMAL_OUTLINE := Color8(16, 40, 72, 248)
const COL_BANNER_HOVER := Color8(94, 24, 0, 255)
const COL_BANNER_HOVER_OUTLINE := Color8(255, 242, 168, 235)

# Flutuação suave subpixel do logo marca-d'água atrás do vidro central
const LOGO_FLOAT_AMP_Y := 5.5
const LOGO_FLOAT_PERIOD_Y := 3.6
const LOGO_FLOAT_AMP_X := 1.8
const LOGO_FLOAT_PERIOD_X := 6.0
const LOGO_TILT_DEG := 1.0
const LOGO_TILT_PERIOD := 5.0
const LOGO_BREATH_AMP := 0.012

const DOT_IDLE := Color(0.58, 0.74, 0.88, 1.0)
const DOT_CONNECTING := Color(1.0, 0.76, 0.22, 1.0)
const DOT_CONNECTED := Color(0.36, 0.88, 0.48, 1.0)
const DOT_ERROR := Color(1.0, 0.36, 0.32, 1.0)

const AUDIO_ON_COLOR := Color(1.0, 0.86, 0.38, 0.96)
const AUDIO_MUTED_COLOR := Color(0.62, 0.65, 0.72, 0.88)

@onready var logo_sprite: Sprite2D = %Logo
@onready var header_label: Label = %HeaderLabel
@onready var slots_layer: Control = %SlotsLayer
@onready var delete_button: TextureButton = %DeleteButton
@onready var create_button: TextureButton = %CreateButton
@onready var back_button: TextureButton = %BackButton
@onready var start_button: TextureButton = %StartButton
@onready var start_button_label: Label = %StartButtonLabel
@onready var status_dot: ColorRect = %StatusDot
@onready var status_label: Label = %StatusLabel
@onready var sound_toggle_button: Button = %SoundToggleButton

@onready var modal_overlay: ColorRect = %ModalOverlay
@onready var modal_dialog: Control = %ModalDialog
@onready var modal_title_label: Label = %ModalTitleLabel
@onready var modal_close_button: TextureButton = %ModalCloseButton
@onready var modal_body_label: RichTextLabel = %ModalBodyLabel
@onready var modal_buttons_row: HBoxContainer = %ModalButtonsRow

var _selected_slot: int = 0
var _busy: bool = false
var _modal_mode: String = ""
var _pending_delete_slot: int = -1
var _pending_delete_name: String = ""

var _slot_entries: Array[Dictionary] = []
var _empty_btn_style: StyleBoxEmpty = null
var _glass_clip_style: StyleBoxFlat = null
var _glass_gradient_tex: GradientTexture2D = null

var _logo_base_pos: Vector2 = Vector2(512.5, 102.0)
var _logo_base_scale: Vector2 = Vector2(0.5, 0.5)
var _logo_float_time: float = 0.0


func _ready() -> void:
	_empty_btn_style = StyleBoxEmpty.new()
	_init_frosted_glass_resources()

	_logo_base_pos = logo_sprite.position
	_logo_base_scale = logo_sprite.scale
	logo_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	logo_sprite.modulate = Color(0.75, 0.88, 1.0, 0.55)
	_update_logo_float()

	AudioManager.play_bgm("login")
	AudioManager.mute_changed.connect(_on_audio_mute_changed)
	sound_toggle_button.pressed.connect(_on_sound_toggle_pressed)
	_refresh_sound_toggle()

	_refresh_top_status_pill()

	delete_button.pressed.connect(_on_delete_pressed)
	create_button.pressed.connect(_on_create_pressed)
	back_button.pressed.connect(_on_back_pressed)
	start_button.pressed.connect(_on_start_pressed)
	modal_close_button.pressed.connect(_close_modal)

	NetworkClient.char_list_received.connect(_on_char_list_received)
	NetworkClient.char_deleted.connect(_on_char_deleted)
	NetworkClient.char_selected.connect(_on_char_selected)
	NetworkClient.disconnected.connect(_on_disconnected)
	NetworkClient.connection_error.connect(_on_connection_error)
	NetworkClient.notice_received.connect(_on_notice_received)
	NetworkClient.message_received.connect(_on_raw_message_received)

	_selected_slot = clampi(GameState.selected_slot, 0, SLOT_COUNT - 1)
	_build_slot_cards()
	_populate_all_slots()

	if NetworkClient.is_ws_connected():
		NetworkClient.send_char_list()


func _exit_tree() -> void:
	if AudioManager.mute_changed.is_connected(_on_audio_mute_changed):
		AudioManager.mute_changed.disconnect(_on_audio_mute_changed)
	if NetworkClient.char_list_received.is_connected(_on_char_list_received):
		NetworkClient.char_list_received.disconnect(_on_char_list_received)
	if NetworkClient.char_deleted.is_connected(_on_char_deleted):
		NetworkClient.char_deleted.disconnect(_on_char_deleted)
	if NetworkClient.char_selected.is_connected(_on_char_selected):
		NetworkClient.char_selected.disconnect(_on_char_selected)
	if NetworkClient.disconnected.is_connected(_on_disconnected):
		NetworkClient.disconnected.disconnect(_on_disconnected)
	if NetworkClient.connection_error.is_connected(_on_connection_error):
		NetworkClient.connection_error.disconnect(_on_connection_error)
	if NetworkClient.notice_received.is_connected(_on_notice_received):
		NetworkClient.notice_received.disconnect(_on_notice_received)
	if NetworkClient.message_received.is_connected(_on_raw_message_received):
		NetworkClient.message_received.disconnect(_on_raw_message_received)


func _process(delta: float) -> void:
	_logo_float_time += delta
	_update_logo_float()


func _update_logo_float() -> void:
	var t := _logo_float_time
	var dy := sin(t * TAU / LOGO_FLOAT_PERIOD_Y) * LOGO_FLOAT_AMP_Y
	var dx := sin(t * TAU / LOGO_FLOAT_PERIOD_X + 0.6) * LOGO_FLOAT_AMP_X
	var tilt := deg_to_rad(LOGO_TILT_DEG) * sin(t * TAU / LOGO_TILT_PERIOD + 1.1)
	var breath := 1.0 + LOGO_BREATH_AMP * sin(t * TAU / LOGO_FLOAT_PERIOD_Y - 0.55)
	logo_sprite.position = _logo_base_pos + Vector2(dx, dy)
	logo_sprite.rotation = tilt
	logo_sprite.scale = _logo_base_scale * breath


func _init_frosted_glass_resources() -> void:
	_glass_clip_style = StyleBoxFlat.new()
	_glass_clip_style.bg_color = Color(1.0, 1.0, 1.0, 1.0)
	_glass_clip_style.corner_radius_top_left = GLASS_CORNER_RADIUS
	_glass_clip_style.corner_radius_top_right = GLASS_CORNER_RADIUS
	_glass_clip_style.corner_radius_bottom_right = GLASS_CORNER_RADIUS
	_glass_clip_style.corner_radius_bottom_left = GLASS_CORNER_RADIUS
	_glass_clip_style.anti_aliasing = true
	_glass_clip_style.anti_aliasing_size = 1.0

	var grad := Gradient.new()
	grad.interpolation_mode = Gradient.GRADIENT_INTERPOLATE_LINEAR
	# Paradas exatas de charselect_layout.json (#DCF0FF14 -> #DCF0FF40 -> #FCFEFFD2 -> #FFFFFFE4)
	grad.offsets = PackedFloat32Array([0.0, 0.25, 0.65, 1.0])
	grad.colors = PackedColorArray([
		Color8(220, 240, 255, 20),
		Color8(220, 240, 255, 64),
		Color8(252, 254, 255, 210),
		Color8(255, 255, 255, 228),
	])

	_glass_gradient_tex = GradientTexture2D.new()
	_glass_gradient_tex.gradient = grad
	_glass_gradient_tex.width = 4
	_glass_gradient_tex.height = 256
	_glass_gradient_tex.fill = GradientTexture2D.FILL_LINEAR
	_glass_gradient_tex.fill_from = Vector2(0.0, 0.0)
	_glass_gradient_tex.fill_to = Vector2(0.0, 1.0)


func _refresh_top_status_pill() -> void:
	var parts: Array[String] = []
	var world_txt := GameState.selected_world_name.strip_edges()
	var chan_txt := GameState.selected_channel_label.strip_edges()
	var user_txt := GameState.username.strip_edges()
	if world_txt.is_empty():
		world_txt = "Windus"
	if chan_txt.is_empty():
		chan_txt = "CH.A-01"
	parts.append(world_txt)
	parts.append(chan_txt)
	if not user_txt.is_empty():
		parts.append(user_txt)
	header_label.text = " • ".join(parts)


func _apply_empty_button_styles(btn: Button) -> void:
	btn.flat = true
	btn.focus_mode = Control.FOCUS_NONE
	btn.add_theme_stylebox_override("normal", _empty_btn_style)
	btn.add_theme_stylebox_override("hover", _empty_btn_style)
	btn.add_theme_stylebox_override("pressed", _empty_btn_style)
	btn.add_theme_stylebox_override("disabled", _empty_btn_style)
	btn.add_theme_stylebox_override("focus", _empty_btn_style)


# ==============================================================================
# Construção dos 3 Cartões Translúcidos 2× HD (1_CharacterSelect.dat)
# ==============================================================================

func _build_slot_cards() -> void:
	for child in slots_layer.get_children():
		child.queue_free()
	_slot_entries.clear()

	for slot_idx in range(SLOT_COUNT):
		var card := Control.new()
		card.name = "SlotCard_%d" % slot_idx
		card.position = Vector2(SLOT_FRAME_X[slot_idx], SLOT_FRAME_Y)
		card.size = SLOT_FRAME_SIZE

		# 1) Vidro fosco translúcido com cantos arredondados (céu e castelo de Elgale aparecem por trás)
		var glass_clip := Panel.new()
		glass_clip.name = "FrostedGlassClip"
		glass_clip.position = GLASS_LOCAL_POS
		glass_clip.size = GLASS_LOCAL_SIZE
		glass_clip.clip_children = CanvasItem.CLIP_CHILDREN_ONLY
		glass_clip.mouse_filter = Control.MOUSE_FILTER_IGNORE
		glass_clip.add_theme_stylebox_override("panel", _glass_clip_style)
		card.add_child(glass_clip)

		var glass_grad := TextureRect.new()
		glass_grad.name = "FrostedGlassGradient"
		glass_grad.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		glass_grad.set_anchors_preset(Control.PRESET_FULL_RECT)
		glass_grad.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		glass_grad.stretch_mode = TextureRect.STRETCH_SCALE
		glass_grad.mouse_filter = Control.MOUSE_FILTER_IGNORE
		glass_grad.texture = _glass_gradient_tex
		glass_clip.add_child(glass_grad)

		# 2) Moldura 2× HD (normal / hover / selected) sobre a borda do vidro
		var frame_rect := TextureRect.new()
		frame_rect.name = "SlotFrame"
		frame_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		frame_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
		frame_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		frame_rect.stretch_mode = TextureRect.STRETCH_SCALE
		frame_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		frame_rect.texture = TEX_SLOT_FRAME_NORMAL
		card.add_child(frame_rect)

		# 3) Palco de personagem ocupado (anel de piso + sprite pixel-art animado Nearest + arma)
		var occupied_layer := Control.new()
		occupied_layer.name = "OccupiedLayer"
		occupied_layer.set_anchors_preset(Control.PRESET_FULL_RECT)
		occupied_layer.mouse_filter = Control.MOUSE_FILTER_IGNORE
		occupied_layer.visible = false
		card.add_child(occupied_layer)

		var stage_ring := TextureRect.new()
		stage_ring.name = "StageRing"
		stage_ring.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		stage_ring.position = STAGE_RING_LOCAL_POS
		stage_ring.size = STAGE_RING_SIZE
		stage_ring.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		stage_ring.stretch_mode = TextureRect.STRETCH_SCALE
		stage_ring.mouse_filter = Control.MOUSE_FILTER_IGNORE
		stage_ring.texture = TEX_STAGE_RING_NORMAL
		occupied_layer.add_child(stage_ring)

		var feet_anchor := Node2D.new()
		feet_anchor.name = "CharacterFeetAnchor"
		feet_anchor.position = CHARACTER_FEET_LOCAL
		occupied_layer.add_child(feet_anchor)

		var avatar: PaperDollAvatar = PAPERDOLL_SCENE.instantiate() as PaperDollAvatar
		avatar.name = "PaperDollAvatar"
		avatar.position = Vector2.ZERO
		avatar.scale = Vector2(2.0, 2.0)
		feet_anchor.add_child(avatar)

		# 4) Cartão de atributos 2× HD (charselect_stat_card.png) + rótulos PT-BR + valores + barra EXP
		var stat_card := TextureRect.new()
		stat_card.name = "StatCard"
		stat_card.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		stat_card.position = STAT_CARD_LOCAL_POS
		stat_card.size = STAT_CARD_SIZE
		stat_card.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		stat_card.stretch_mode = TextureRect.STRETCH_SCALE
		stat_card.mouse_filter = Control.MOUSE_FILTER_IGNORE
		stat_card.texture = TEX_STAT_CARD
		card.add_child(stat_card)

		var stat_values: Dictionary = {}
		var exp_bar_clip: Control = null
		var exp_fill_rect: TextureRect = null

		# Coluna esquerda (Nome, Classe, Nível, HP, MP, EXP, Guilda)
		for row_cfg in LEFT_ROW_FIELDS:
			var field_key: String = row_cfg["key"]
			var row_y: float = float(row_cfg["y"])

			var k_lbl := _make_stat_field_label(str(row_cfg["label"]), Vector2(4.0, row_y), Vector2(45.0, 18.0))
			stat_card.add_child(k_lbl)

			if field_key == "exp":
				exp_bar_clip = Control.new()
				exp_bar_clip.name = "ExpBarClip"
				exp_bar_clip.position = EXP_TRACK_LOCAL_POS
				exp_bar_clip.size = Vector2(0.0, EXP_TRACK_SIZE.y)
				exp_bar_clip.clip_contents = true
				exp_bar_clip.mouse_filter = Control.MOUSE_FILTER_IGNORE
				stat_card.add_child(exp_bar_clip)

				exp_fill_rect = TextureRect.new()
				exp_fill_rect.name = "ExpFill"
				exp_fill_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
				exp_fill_rect.position = Vector2.ZERO
				exp_fill_rect.size = EXP_TRACK_SIZE
				exp_fill_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				exp_fill_rect.stretch_mode = TextureRect.STRETCH_SCALE
				exp_fill_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
				exp_fill_rect.texture = TEX_EXP_FILL
				exp_bar_clip.add_child(exp_fill_rect)

				var exp_lbl := _make_stat_value_label(
					Vector2(53.0, row_y),
					Vector2(106.0, 18.0),
					COL_VAL_EXP,
					COL_VAL_EXP_OUTLINE,
					10,
					true
				)
				stat_card.add_child(exp_lbl)
				stat_values["exp"] = exp_lbl
			elif field_key == "guild":
				var g_lbl := _make_stat_value_label(
					Vector2(53.0, row_y),
					Vector2(202.0, 18.0),
					COL_VAL_DEFAULT,
					COL_VAL_OUTLINE,
					11,
					false
				)
				stat_card.add_child(g_lbl)
				stat_values["guild"] = g_lbl
			else:
				var val_col := COL_VAL_DEFAULT
				var out_col := COL_VAL_OUTLINE
				var use_bold := false
				if field_key == "name":
					val_col = COL_VAL_NAME
					use_bold = true
				elif field_key == "hp":
					val_col = COL_VAL_HP
					out_col = COL_VAL_HP_OUTLINE
					use_bold = true
				elif field_key == "mp":
					val_col = COL_VAL_MP
					out_col = COL_VAL_MP_OUTLINE
					use_bold = true
				var v_lbl := _make_stat_value_label(
					Vector2(53.0, row_y),
					Vector2(106.0, 18.0),
					val_col,
					out_col,
					11,
					use_bold
				)
				stat_card.add_child(v_lbl)
				stat_values[field_key] = v_lbl

		# Coluna direita (FOR, AGI, INT, SOR, VIT, ESP)
		for row_cfg in RIGHT_ROW_FIELDS:
			var field_key: String = row_cfg["key"]
			var row_y: float = float(row_cfg["y"])

			var k_lbl := _make_stat_field_label(str(row_cfg["label"]), Vector2(163.0, row_y), Vector2(44.0, 18.0))
			stat_card.add_child(k_lbl)

			var v_lbl := _make_stat_value_label(
				Vector2(209.0, row_y),
				Vector2(48.0, 18.0),
				COL_VAL_DEFAULT,
				COL_VAL_OUTLINE,
				11,
				false
			)
			stat_card.add_child(v_lbl)
			stat_values[field_key] = v_lbl

		# 5) Área clicável do cartão inteiro (selecionar slot / clique duplo para iniciar ou criar)
		var hit_btn := Button.new()
		hit_btn.name = "SlotHitButton"
		hit_btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		_apply_empty_button_styles(hit_btn)
		hit_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var idx_captured := slot_idx
		hit_btn.pressed.connect(func() -> void: _on_slot_clicked(idx_captured))
		hit_btn.gui_input.connect(func(ev: InputEvent) -> void: _on_slot_gui_input(idx_captured, ev))
		hit_btn.mouse_entered.connect(func() -> void: _on_slot_hover_changed(idx_captured, true))
		hit_btn.mouse_exited.connect(func() -> void: _on_slot_hover_changed(idx_captured, false))
		card.add_child(hit_btn)

		# 6) Camada de slot vazio com banner "Criar Personagem" acima do hit_btn (clique direto navega para criação!)
		var empty_layer := Control.new()
		empty_layer.name = "EmptyLayer"
		empty_layer.set_anchors_preset(Control.PRESET_FULL_RECT)
		empty_layer.mouse_filter = Control.MOUSE_FILTER_IGNORE
		empty_layer.visible = true
		card.add_child(empty_layer)

		var empty_banner_btn := TextureButton.new()
		empty_banner_btn.name = "EmptyBannerButton"
		empty_banner_btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		empty_banner_btn.position = EMPTY_BANNER_LOCAL_POS
		empty_banner_btn.size = EMPTY_BANNER_SIZE
		empty_banner_btn.focus_mode = Control.FOCUS_NONE
		empty_banner_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		empty_banner_btn.ignore_texture_size = true
		empty_banner_btn.stretch_mode = TextureButton.STRETCH_SCALE
		empty_banner_btn.texture_normal = TEX_EMPTY_BANNER_NORMAL
		empty_banner_btn.texture_hover = TEX_EMPTY_BANNER_HOVER
		empty_banner_btn.texture_pressed = TEX_EMPTY_BANNER_HOVER
		empty_banner_btn.tooltip_text = "Criar um novo personagem no Slot %d" % (slot_idx + 1)
		empty_banner_btn.pressed.connect(func() -> void: _on_empty_banner_pressed(idx_captured))
		empty_banner_btn.mouse_entered.connect(func() -> void: _on_empty_banner_hover_changed(idx_captured, true))
		empty_banner_btn.mouse_exited.connect(func() -> void: _on_empty_banner_hover_changed(idx_captured, false))
		empty_layer.add_child(empty_banner_btn)

		var empty_banner_lbl := Label.new()
		empty_banner_lbl.name = "EmptyBannerLabel"
		empty_banner_lbl.set_anchors_preset(Control.PRESET_FULL_RECT)
		empty_banner_lbl.offset_top = -1.0
		empty_banner_lbl.offset_bottom = -1.0
		empty_banner_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		empty_banner_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		empty_banner_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		empty_banner_lbl.text = "Criar Personagem"
		empty_banner_lbl.add_theme_font_override("font", FONT_BOLD)
		empty_banner_lbl.add_theme_font_size_override("font_size", 15)
		empty_banner_lbl.add_theme_color_override("font_color", COL_BANNER_NORMAL)
		empty_banner_lbl.add_theme_color_override("font_outline_color", COL_BANNER_NORMAL_OUTLINE)
		empty_banner_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.72))
		empty_banner_lbl.add_theme_constant_override("outline_size", 3)
		empty_banner_lbl.add_theme_constant_override("shadow_offset_y", 1)
		empty_banner_btn.add_child(empty_banner_lbl)

		slots_layer.add_child(card)
		_slot_entries.append({
			"slot_index": slot_idx,
			"card": card,
			"frame": frame_rect,
			"occupied_layer": occupied_layer,
			"stage_ring": stage_ring,
			"avatar": avatar,
			"empty_layer": empty_layer,
			"empty_banner_btn": empty_banner_btn,
			"empty_banner_lbl": empty_banner_lbl,
			"stat_values": stat_values,
			"exp_bar_clip": exp_bar_clip,
			"exp_fill_rect": exp_fill_rect,
			"hit_btn": hit_btn,
			"occupied": false,
			"hovered": false,
			"banner_hovered": false,
		})


func _make_stat_field_label(txt: String, pos: Vector2, sz: Vector2) -> Label:
	var lbl := Label.new()
	lbl.position = pos
	lbl.size = sz
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.text = txt
	lbl.add_theme_font_override("font", FONT_BOLD)
	lbl.add_theme_font_size_override("font_size", 10)
	lbl.add_theme_color_override("font_color", COL_STAT_LABEL)
	lbl.add_theme_color_override("font_outline_color", COL_STAT_LABEL_OUTLINE)
	lbl.add_theme_constant_override("outline_size", 1)
	lbl.add_theme_constant_override("shadow_offset_y", 0)
	return lbl


func _make_stat_value_label(
	pos: Vector2,
	sz: Vector2,
	font_color: Color,
	outline_color: Color,
	font_size: int,
	use_bold: bool
) -> Label:
	var lbl := Label.new()
	lbl.position = pos
	lbl.size = sz
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.clip_text = true
	lbl.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	lbl.text = ""
	lbl.add_theme_font_override("font", FONT_BOLD if use_bold else FONT_REGULAR)
	lbl.add_theme_font_size_override("font_size", font_size)
	lbl.add_theme_color_override("font_color", font_color)
	lbl.add_theme_color_override("font_outline_color", outline_color)
	lbl.add_theme_constant_override("outline_size", 1)
	lbl.add_theme_constant_override("shadow_offset_y", 0)
	return lbl


# ==============================================================================
# Preenchimento dos 3 Slots e Atualização Visual
# ==============================================================================

func _populate_all_slots() -> void:
	_refresh_top_status_pill()
	for i in range(_slot_entries.size()):
		var entry: Dictionary = _slot_entries[i]
		var ch := GameState.get_character_in_slot(i)
		var occupied := not ch.is_empty()
		entry["occupied"] = occupied

		var occupied_layer: Control = entry["occupied_layer"]
		var empty_layer: Control = entry["empty_layer"]
		var avatar: PaperDollAvatar = entry["avatar"]
		var stat_values: Dictionary = entry["stat_values"]
		var exp_bar_clip: Control = entry["exp_bar_clip"]
		var exp_fill_rect: TextureRect = entry["exp_fill_rect"]
		var hit_btn: Button = entry["hit_btn"]

		occupied_layer.visible = occupied
		empty_layer.visible = not occupied

		if occupied:
			var cid := int(ch.get("class_id", 1))
			var cname := str(ch.get("name", "Sem Nome"))
			var cls_name := str(ch.get("class_name", "")).strip_edges()
			if cls_name.is_empty():
				cls_name = GameState.get_class_name_ptbr(cid)
			var lvl := int(ch.get("level", 1))
			var hp := int(ch.get("hp", 100))
			var max_hp := maxi(1, int(ch.get("max_hp", hp)))
			var mp := int(ch.get("mp", 30))
			var max_mp := maxi(1, int(ch.get("max_mp", mp)))
			var exp_val := maxi(0, int(ch.get("exp", 0)))
			var max_exp := maxi(1, int(ch.get("max_exp", 100)))
			var exp_ratio := clampf(float(exp_val) / float(max_exp), 0.0, 1.0)
			var exp_pct := clampi(int(round(exp_ratio * 100.0)), 0, 100)
			var guild_name := str(ch.get("guild_name", "")).strip_edges()
			if guild_name.is_empty():
				guild_name = "—"

			var st_raw: Variant = ch.get("stats", {})
			var st: Dictionary = st_raw if st_raw is Dictionary else {}

			# Paper-doll pixel art completo (cabelo, rosto, roupa, calçado e arma inicial)
			avatar.configure(ch)
			avatar.set_facing(1)

			# Preenchimento dos 13 campos de atributos
			(stat_values["name"] as Label).text = cname
			(stat_values["class_name"] as Label).text = cls_name
			(stat_values["level"] as Label).text = str(lvl)
			(stat_values["hp"] as Label).text = "%d / %d" % [hp, max_hp]
			(stat_values["mp"] as Label).text = "%d / %d" % [mp, max_mp]
			(stat_values["exp"] as Label).text = "%d %%" % exp_pct
			(stat_values["guild"] as Label).text = guild_name

			(stat_values["str"] as Label).text = str(int(st.get("str", 0)))
			(stat_values["dex"] as Label).text = str(int(st.get("dex", 0)))
			(stat_values["int"] as Label).text = str(int(st.get("int", 0)))
			(stat_values["luck"] as Label).text = str(int(st.get("luck", 0)))
			(stat_values["vit"] as Label).text = str(int(st.get("vit", 0)))
			(stat_values["wis"] as Label).text = str(int(st.get("wis", 0)))

			if exp_ratio > 0.0:
				exp_bar_clip.size.x = clampf(round(EXP_TRACK_SIZE.x * exp_ratio), 6.0, EXP_TRACK_SIZE.x)
				exp_fill_rect.visible = true
			else:
				exp_bar_clip.size.x = 0.0
				exp_fill_rect.visible = false

			hit_btn.tooltip_text = "%s — %s Nv.%d\nClique para selecionar • Clique duplo para iniciar" % [
				cname,
				cls_name,
				lvl,
			]
		else:
			for key in stat_values:
				(stat_values[key] as Label).text = ""
			exp_bar_clip.size.x = 0.0
			exp_fill_rect.visible = false
			hit_btn.tooltip_text = "Slot %d vazio — clique em 'Criar Personagem'" % (i + 1)

	_update_selection_visuals()


func _update_selection_visuals() -> void:
	for i in range(_slot_entries.size()):
		var entry: Dictionary = _slot_entries[i]
		var frame_rect: TextureRect = entry["frame"]
		var stage_ring: TextureRect = entry["stage_ring"]
		var empty_banner_lbl: Label = entry["empty_banner_lbl"]
		var empty_banner_btn: TextureButton = entry["empty_banner_btn"]
		var is_selected := (i == _selected_slot)
		var is_hovered := bool(entry["hovered"]) or bool(entry["banner_hovered"])

		if is_selected:
			frame_rect.texture = TEX_SLOT_FRAME_SELECTED
		elif is_hovered and not _busy:
			frame_rect.texture = TEX_SLOT_FRAME_HOVER
		else:
			frame_rect.texture = TEX_SLOT_FRAME_NORMAL

		stage_ring.texture = TEX_STAGE_RING_SELECTED if is_selected else TEX_STAGE_RING_NORMAL

		var avatar: PaperDollAvatar = entry["avatar"]
		if bool(entry["occupied"]):
			avatar.play_anim("walk" if is_selected else "stance")

		var banner_hot := bool(entry["banner_hovered"]) and not _busy
		if banner_hot:
			empty_banner_lbl.add_theme_color_override("font_color", COL_BANNER_HOVER)
			empty_banner_lbl.add_theme_color_override("font_outline_color", COL_BANNER_HOVER_OUTLINE)
		else:
			empty_banner_lbl.add_theme_color_override("font_color", COL_BANNER_NORMAL)
			empty_banner_lbl.add_theme_color_override("font_outline_color", COL_BANNER_NORMAL_OUTLINE)
		empty_banner_btn.disabled = _busy
		empty_banner_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND if not _busy else Control.CURSOR_ARROW

	var ch := GameState.get_character_in_slot(_selected_slot)
	var occupied := not ch.is_empty()
	var has_free_slot := GameState.get_first_free_slot() >= 0

	delete_button.disabled = (not occupied) or _busy
	create_button.disabled = (not has_free_slot) or _busy
	back_button.disabled = _busy
	start_button.disabled = (not occupied) or _busy

	for btn in [delete_button, create_button, back_button, start_button]:
		btn.modulate = Color(0.66, 0.66, 0.74, 0.88) if btn.disabled else Color(1.0, 1.0, 1.0, 1.0)
		btn.mouse_default_cursor_shape = Control.CURSOR_ARROW if btn.disabled else Control.CURSOR_POINTING_HAND

	start_button_label.text = "..." if _busy else "Iniciar\nJogo"

	if not _busy:
		_update_idle_footer_status(ch)


func _update_idle_footer_status(ch: Dictionary) -> void:
	var dot := DOT_CONNECTED if NetworkClient.is_ws_connected() else DOT_IDLE
	if not ch.is_empty():
		var cid := int(ch.get("class_id", 1))
		var cls_name := str(ch.get("class_name", "")).strip_edges()
		if cls_name.is_empty():
			cls_name = GameState.get_class_name_ptbr(cid)
		_set_footer_status(
			"%s — %s Nv.%d (Mapa %d)" % [
				str(ch.get("name", "")),
				cls_name,
				int(ch.get("level", 1)),
				int(ch.get("map_id", 300)),
			],
			dot
		)
	else:
		_set_footer_status(
			"Slot %d vazio — clique em 'Criar Personagem'" % (_selected_slot + 1),
			dot
		)


func _class_tint(class_id: int) -> Color:
	match class_id:
		1:
			return Color(1.0, 0.96, 0.92, 1.0)
		2:
			return Color(0.90, 0.94, 1.0, 1.0)
		3:
			return Color(0.96, 0.90, 1.0, 1.0)
		4:
			return Color(0.90, 1.0, 0.92, 1.0)
		_:
			return Color.WHITE


# ==============================================================================
# Interação dos Slots, Botões do Dock e Teclado
# ==============================================================================

func _select_slot(slot_idx: int, play_sfx: bool = true) -> void:
	var clamped := clampi(slot_idx, 0, SLOT_COUNT - 1)
	if play_sfx and clamped != _selected_slot:
		AudioManager.play_sfx("ui_click")
	_selected_slot = clamped
	GameState.selected_slot = clamped
	_update_selection_visuals()


func _on_slot_clicked(slot_idx: int) -> void:
	if _busy or modal_overlay.visible:
		return
	var changed := (slot_idx != _selected_slot)
	_select_slot(slot_idx, true)
	if not changed:
		AudioManager.play_sfx("ui_click")


func _on_slot_gui_input(slot_idx: int, event: InputEvent) -> void:
	if _busy or modal_overlay.visible:
		return
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.double_click and mb.button_index == MOUSE_BUTTON_LEFT:
			_select_slot(slot_idx, false)
			if GameState.get_character_in_slot(slot_idx).is_empty():
				_open_create_for_slot(slot_idx)
			else:
				_on_start_pressed()


func _on_slot_hover_changed(slot_idx: int, hovered: bool) -> void:
	if slot_idx < 0 or slot_idx >= _slot_entries.size():
		return
	_slot_entries[slot_idx]["hovered"] = hovered
	_update_selection_visuals()


func _on_empty_banner_hover_changed(slot_idx: int, hovered: bool) -> void:
	if slot_idx < 0 or slot_idx >= _slot_entries.size():
		return
	_slot_entries[slot_idx]["banner_hovered"] = hovered
	_update_selection_visuals()


func _on_empty_banner_pressed(slot_idx: int) -> void:
	if _busy or modal_overlay.visible:
		return
	_select_slot(slot_idx, false)
	_open_create_for_slot(slot_idx)


func _open_create_for_slot(slot_idx: int) -> void:
	AudioManager.play_sfx("ui_click")
	GameState.pending_create_slot = slot_idx
	SceneRouter.go_to("char_create")


func _on_create_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	var target_slot := _selected_slot
	if not GameState.get_character_in_slot(target_slot).is_empty():
		target_slot = GameState.get_first_free_slot()
	if target_slot < 0:
		_set_footer_status("Todos os 3 slots de personagem estão ocupados.", DOT_ERROR)
		return
	_open_create_for_slot(target_slot)


func _on_delete_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	var ch := GameState.get_character_in_slot(_selected_slot)
	if ch.is_empty():
		return
	AudioManager.play_sfx("ui_click")
	_open_delete_confirm_modal(_selected_slot, ch)


func _confirm_delete_character() -> void:
	if _busy or _pending_delete_slot < 0:
		return
	var slot_to_del := _pending_delete_slot
	var name_to_del := _pending_delete_name
	_close_modal(false)
	AudioManager.play_sfx("ui_click")
	_busy = true
	_update_selection_visuals()
	_set_footer_status("Excluindo personagem %s..." % name_to_del, DOT_CONNECTING)
	NetworkClient.send_char_delete(slot_to_del, name_to_del)


func _on_start_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	var ch := GameState.get_character_in_slot(_selected_slot)
	if ch.is_empty():
		return
	AudioManager.play_sfx("ui_click")
	_busy = true
	_update_selection_visuals()
	var cname := str(ch.get("name", ""))
	_set_footer_status("Entrando em Wonder World com %s..." % cname, DOT_CONNECTING)
	NetworkClient.send_char_select(_selected_slot, cname)


func _on_back_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_click")
	SceneRouter.go_to("channel")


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
		elif key_event.keycode in [KEY_ENTER, KEY_KP_ENTER]:
			if _modal_mode == "delete_confirm":
				_confirm_delete_character()
			else:
				_close_modal()
			get_viewport().set_input_as_handled()
			return
		return

	if key_event.keycode == KEY_M and not key_event.ctrl_pressed and not key_event.alt_pressed and not key_event.meta_pressed:
		_on_sound_toggle_pressed()
		get_viewport().set_input_as_handled()
		return

	if _busy:
		return

	match key_event.keycode:
		KEY_LEFT, KEY_A:
			_select_slot(posmod(_selected_slot - 1, SLOT_COUNT), true)
			get_viewport().set_input_as_handled()
		KEY_RIGHT, KEY_D:
			_select_slot(posmod(_selected_slot + 1, SLOT_COUNT), true)
			get_viewport().set_input_as_handled()
		KEY_1:
			_select_slot(0, true)
			get_viewport().set_input_as_handled()
		KEY_2:
			_select_slot(1, true)
			get_viewport().set_input_as_handled()
		KEY_3:
			_select_slot(2, true)
			get_viewport().set_input_as_handled()
		KEY_ENTER, KEY_KP_ENTER:
			if GameState.get_character_in_slot(_selected_slot).is_empty():
				_on_create_pressed()
			else:
				_on_start_pressed()
			get_viewport().set_input_as_handled()
		KEY_DELETE, KEY_BACKSPACE:
			if not GameState.get_character_in_slot(_selected_slot).is_empty():
				_on_delete_pressed()
				get_viewport().set_input_as_handled()
		KEY_ESCAPE:
			_on_back_pressed()
			get_viewport().set_input_as_handled()


# ==============================================================================
# Modais 2× HD (login_popup_dialog.png + login_btn_yellow + login_btn_close)
# ==============================================================================

func _clear_modal_buttons() -> void:
	for child in modal_buttons_row.get_children():
		child.queue_free()


func _add_modal_yellow_button(label_text: String, on_pressed: Callable, btn_size: Vector2 = Vector2(104, 38)) -> TextureButton:
	var btn := TextureButton.new()
	btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	btn.custom_minimum_size = btn_size
	btn.ignore_texture_size = true
	btn.stretch_mode = TextureButton.STRETCH_SCALE
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.texture_normal = TEX_BTN_YELLOW_NORMAL
	btn.texture_hover = TEX_BTN_YELLOW_HOVER
	btn.texture_pressed = TEX_BTN_YELLOW_PRESSED
	btn.pressed.connect(on_pressed)

	var lbl := Label.new()
	lbl.set_anchors_preset(Control.PRESET_FULL_RECT)
	lbl.offset_top = -1.0
	lbl.offset_bottom = -1.0
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.theme_type_variation = &"LoginYellowBtnLabel"
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.text = label_text
	btn.add_child(lbl)

	modal_buttons_row.add_child(btn)
	return btn


func _show_modal(mode: String, title: String, bbcode_body: String, dialog_size: Vector2) -> void:
	_modal_mode = mode
	modal_dialog.custom_minimum_size = dialog_size
	modal_title_label.text = title
	modal_body_label.text = bbcode_body
	_clear_modal_buttons()
	modal_overlay.visible = true
	AudioManager.play_sfx("ui_popup_open")


func _close_modal(play_close_sfx: bool = true) -> void:
	if not modal_overlay.visible:
		return
	if play_close_sfx:
		AudioManager.play_sfx("ui_popup_close")
	modal_overlay.visible = false
	_modal_mode = ""
	_pending_delete_slot = -1
	_pending_delete_name = ""


func _open_delete_confirm_modal(slot_idx: int, ch: Dictionary) -> void:
	_pending_delete_slot = slot_idx
	_pending_delete_name = str(ch.get("name", ""))
	var cid := int(ch.get("class_id", 1))
	var cls_name := str(ch.get("class_name", "")).strip_edges()
	if cls_name.is_empty():
		cls_name = GameState.get_class_name_ptbr(cid)
	var lvl := int(ch.get("level", 1))
	var body := (
		"Deseja realmente excluir [b][color=#FFE494]%s[/color][/b] (%s, Nv.%d)?\n\n"
		+ "[color=#FF9980]Esta ação é permanente e não pode ser desfeita.[/color]"
	) % [_pending_delete_name, cls_name, lvl]
	_show_modal("delete_confirm", "Excluir Personagem", body, Vector2(412, 220))
	_add_modal_yellow_button("Confirmar", _confirm_delete_character, Vector2(108, 38))
	_add_modal_yellow_button("Cancelar", _close_modal, Vector2(108, 38))


func _open_error_modal(message: String) -> void:
	var body := "[color=#FFE8C2]%s[/color]" % message
	_show_modal("error", "Aviso — Wonder King", body, Vector2(396, 206))
	_add_modal_yellow_button("OK", _close_modal, Vector2(96, 36))


# ==============================================================================
# Rodapé de Status & Áudio (padrão visual idêntico a LoginScreen e ChannelSelectScreen)
# ==============================================================================

func _set_footer_status(msg: String, dot_color: Color) -> void:
	status_dot.color = dot_color
	status_label.text = msg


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


# ==============================================================================
# Sinais do Servidor Autoritativo (char.list / char.deleted / char.selected / char.error)
# ==============================================================================

func _on_char_list_received(_payload: Dictionary) -> void:
	_busy = false
	_populate_all_slots()


func _on_char_deleted(payload: Dictionary) -> void:
	_busy = false
	if bool(payload.get("ok", false)):
		var del_name := str(payload.get("name", ""))
		_populate_all_slots()
		_set_footer_status("Personagem %s excluído com sucesso." % del_name, DOT_CONNECTED)
	else:
		var err_msg := str(payload.get("error", "Falha ao excluir personagem."))
		_update_selection_visuals()
		_set_footer_status(err_msg, DOT_ERROR)
		_open_error_modal(err_msg)


func _on_char_selected(payload: Dictionary) -> void:
	_busy = false
	if bool(payload.get("ok", false)):
		SceneRouter.go_to("loading")
	else:
		var err_msg := str(payload.get("error", "Não foi possível iniciar o jogo com este personagem."))
		_update_selection_visuals()
		_set_footer_status(err_msg, DOT_ERROR)
		_open_error_modal(err_msg)


func _on_raw_message_received(msg_type: String, _seq: int, payload: Dictionary) -> void:
	if msg_type == "char.error":
		_busy = false
		var err_msg := str(payload.get("message", payload.get("error", "Erro na operação de personagem.")))
		_update_selection_visuals()
		_set_footer_status(err_msg, DOT_ERROR)
		_open_error_modal(err_msg)


func _on_notice_received(payload: Dictionary) -> void:
	if not _busy:
		return
	_busy = false
	var msg := str(payload.get("message", "")).strip_edges()
	if msg.is_empty():
		var lines: Variant = payload.get("lines", [])
		if lines is Array and not lines.is_empty():
			msg = str(lines[0])
	if msg.is_empty():
		msg = "Operação rejeitada pelo servidor."
	_update_selection_visuals()
	_set_footer_status(msg, DOT_ERROR)


func _on_connection_error(message: String) -> void:
	_busy = false
	_update_selection_visuals()
	_set_footer_status(message, DOT_ERROR)


func _on_disconnected(reason: String) -> void:
	_busy = false
	_set_footer_status("Conexão perdida: %s" % reason, DOT_ERROR)
	SceneRouter.go_to("login")

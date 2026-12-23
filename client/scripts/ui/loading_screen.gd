extends Control

## Fase 4 — Tela de Loading 2× HD (Ilha de Elgale — Mapa de Navegação PT-BR).
## Montada sobre os 6 componentes Nano Banana 3 em assets/ui/loading/kit/ +
## layout canônico em shared/data/loading_layout.json, com barco AnimatedSprite2D
## subpixel suave, rótulos cartográficos PT-BR, dicas rotativas e fallback de erro.

const SHIP_FRAMES: SpriteFrames = preload("res://assets/ui/loading/kit/loading_ship_anim.tres")
const TEX_KEYCAP_NORMAL: Texture2D = preload("res://assets/ui/loading/kit/loading_keycap_badge_normal.png")
const TEX_KEYCAP_ACCENT: Texture2D = preload("res://assets/ui/loading/kit/loading_keycap_badge_accent.png")
const FONT_DISPLAY: FontFile = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const FONT_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")

const BAR_TRACK_MAX_W := 852.0
const BAR_TRACK_MIN_FILL_W := 24.0
const SHIP_TRACK_START_X := 86.0
const SHIP_TRACK_END_X := 938.0
const SHIP_BASE_Y := 598.0
const SHIP_BOB_AMP_Y := 2.6
const SHIP_BOB_SPEED := 3.4
const SHIP_ROCK_DEG := 2.0
const SHIP_ROCK_SPEED := 2.5

const TIP_ROTATE_INTERVAL := 4.5
const WORLD_ENTER_DELAY := 0.25
const WORLD_TIMEOUT_SEC := 15.0

const DEFAULT_LANDMARKS := [
	{"id": "hellen", "label_ptbr": "Hellen", "x": 116, "y": 156, "style": "region"},
	{"id": "dark_village", "label_ptbr": "Vila Sombria", "x": 422, "y": 245, "style": "region"},
	{"id": "dasbernstien_castle", "label_ptbr": "Castelo Dasbernstien", "x": 710, "y": 228, "style": "landmark"},
	{"id": "francis", "label_ptbr": "Francis", "x": 220, "y": 384, "style": "region"},
	{"id": "francis_dock", "label_ptbr": "Cais de Francis", "x": 370, "y": 424, "style": "dock"},
	{"id": "elgaill_island", "label_ptbr": "Ilha de Elgale", "x": 814, "y": 514, "style": "destination_highlight"},
	{"id": "elgaill_dock", "label_ptbr": "Cais de Elgale", "x": 720, "y": 564, "style": "dock"},
]

const DEFAULT_ROUTE_WAYPOINTS := [
	Vector2(402, 466),
	Vector2(456, 484),
	Vector2(512, 506),
	Vector2(566, 534),
	Vector2(612, 564),
	Vector2(648, 592),
]

const DEFAULT_CONTROL_BINDINGS := [
	{"keys": ["←", "→"], "key_variant": "normal", "action_ptbr": "Andar"},
	{"keys": ["↑", "Espaço"], "key_variant": "accent", "action_ptbr": "Pular (2× Pulo Duplo)"},
	{"keys": ["↓"], "key_variant": "normal", "action_ptbr": "Descer plataforma"},
	{"keys": ["Shift"], "key_variant": "accent", "action_ptbr": "Dash / Corrida"},
	{"keys": ["Ctrl", "Z"], "key_variant": "normal", "action_ptbr": "Atacar"},
	{"keys": ["E"], "key_variant": "accent", "action_ptbr": "Falar com NPC / Interagir"},
]

const DEFAULT_TIPS := [
	"Dica: Pressione [↑] ou [Espaço] duas vezes seguidas para fazer o Pulo Duplo e alcançar plataformas altas.",
	"Dica: Pressione [↓] sobre plataformas de madeira ou terra para descer rapidamente ao nível inferior.",
	"Dica: Use [Shift] durante a movimentação para executar um Dash ágil e escapar de ataques inimigos.",
	"Dica: Pressione [E] (ou dê clique duplo) nos NPCs marcados com [!] para aceitar e entregar missões.",
	"Dica: Pressione [Ctrl] ou [Z] para golpear e pratique combos nos espantalhos da área de treinamento.",
	"Lore: A Ilha de Elgale é a antiga terra dos elfos — o último refúgio livre da invasão da Sinistry of Devils.",
	"Lore: Sob o olhar do Capitão Mook e do Chefe Draff, jovens heróis treinam em Elgale para cumprir a profecia de Jexius.",
	"Lore: Do Cais de Elgale partem os navios rumo ao Cais de Francis, porta de entrada para o continente de Esior.",
	"Dica: Espadachim, Mago, Ladino e Batedor evoluem para o 2º trabalho no nível 30 e 3º trabalho no nível 60.",
	"Lore: Como alertou o Rei Elfo Dioraf, somente o verdadeiro Wonder King poderá selar as Gate Stones demoníacas.",
]

@onready var map_route_layer: Control = %MapRouteLayer
@onready var map_landmarks_layer: Control = %MapLandmarksLayer
@onready var top_banner_label: Label = %TopBannerLabel
@onready var controls_title_label: Label = %ControlsTitleLabel
@onready var controls_rows_vbox: VBoxContainer = %ControlsRowsVBox
@onready var progress_fill_clip: Control = %ProgressFillClip
@onready var progress_fill_holder: Control = %ProgressFillHolder
@onready var percent_label: Label = %PercentLabel
@onready var status_label: Label = %StatusLabel
@onready var tip_label: Label = %TipLabel
@onready var ship_anim: AnimatedSprite2D = %ShipAnim
@onready var footer_label: Label = %FooterLabel
@onready var error_popup_overlay: ColorRect = %ErrorPopupOverlay
@onready var error_title_label: Label = %ErrorTitleLabel
@onready var error_message_label: Label = %ErrorMessageLabel
@onready var back_button: TextureButton = %BackButton
@onready var back_button_label: Label = %BackButtonLabel

var _layout_data: Dictionary = {}
var _route_points: PackedVector2Array = PackedVector2Array()
var _tips: Array[String] = []
var _tip_index: int = 0
var _tip_elapsed: float = 0.0
var _tip_tween: Tween = null

var _elapsed: float = 0.0
var _progress: float = 8.0
var _sent_enter: bool = false
var _snapshot_ready: bool = false
var _error_active: bool = false
var _preview_mode: bool = false


func _ready() -> void:
	# Mantém a BGM do lobby ("login") contínua durante o loading até a transição direta para "elgaill" no mundo (captura 2010)
	_load_layout_json()
	_apply_copy_from_layout()
	_build_route_waypoints()
	_build_map_landmarks()
	_build_controls_rows()
	_setup_tips()

	ship_anim.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	ship_anim.sprite_frames = SHIP_FRAMES
	ship_anim.scale = Vector2(0.5, 0.5)
	if SHIP_FRAMES.has_animation(&"sail"):
		ship_anim.play(&"sail")
	else:
		ship_anim.play()

	map_route_layer.draw.connect(_on_draw_maritime_route)
	map_route_layer.queue_redraw()

	error_popup_overlay.visible = false
	back_button.pressed.connect(_on_back_pressed)

	_apply_progress_visuals(true)

	NetworkClient.world_snapshot_received.connect(_on_world_snapshot)
	NetworkClient.disconnected.connect(_on_disconnected)
	NetworkClient.connection_error.connect(_on_error)


func _exit_tree() -> void:
	if _tip_tween != null and _tip_tween.is_valid():
		_tip_tween.kill()
	_tip_tween = null
	if NetworkClient.world_snapshot_received.is_connected(_on_world_snapshot):
		NetworkClient.world_snapshot_received.disconnect(_on_world_snapshot)
	if NetworkClient.disconnected.is_connected(_on_disconnected):
		NetworkClient.disconnected.disconnect(_on_disconnected)
	if NetworkClient.connection_error.is_connected(_on_error):
		NetworkClient.connection_error.disconnect(_on_error)


func _unhandled_input(event: InputEvent) -> void:
	if _error_active and event is InputEventKey:
		var kev := event as InputEventKey
		if kev.pressed and not kev.echo and kev.keycode == KEY_ESCAPE:
			_on_back_pressed()
			get_viewport().set_input_as_handled()


func _process(delta: float) -> void:
	_elapsed += delta

	if _preview_mode:
		_update_ship_motion()
		map_route_layer.queue_redraw()
		return

	if not _error_active:
		if not _snapshot_ready:
			# Curva suave de progresso até 88% aguardando world.snapshot
			var target := minf(88.0, 8.0 + _elapsed * 82.0)
			_progress = lerpf(_progress, target, minf(1.0, delta * 10.0))
		else:
			_progress = 100.0

		_tip_elapsed += delta
		if _tip_elapsed >= TIP_ROTATE_INTERVAL and _tips.size() > 1:
			_tip_elapsed -= TIP_ROTATE_INTERVAL
			_advance_tip()

		_apply_progress_visuals(false)

		if not _sent_enter and _elapsed >= WORLD_ENTER_DELAY:
			_sent_enter = true
			if NetworkClient.is_ws_connected():
				NetworkClient.send_world_enter(GameState.active_char_name)
			else:
				_show_error_popup(_get_copy("status_no_connection", "Sem conexão com o servidor."))
		elif _sent_enter and not _snapshot_ready and _elapsed >= WORLD_TIMEOUT_SEC:
			_show_error_popup("Tempo esgotado ao carregar o mapa. Tente entrar novamente.")
	else:
		_update_ship_motion()

	map_route_layer.queue_redraw()


## Auxiliar para captura determinística / inspeção visual da tela em qualquer %.
func set_preview_state(percent: float, tip_idx: int = 0) -> void:
	_preview_mode = true
	_error_active = false
	_snapshot_ready = false
	error_popup_overlay.visible = false
	_progress = clampf(percent, 0.0, 100.0)
	if not _tips.is_empty():
		_tip_index = posmod(tip_idx, _tips.size())
		tip_label.modulate.a = 1.0
		tip_label.text = _tips[_tip_index]
	_apply_progress_visuals(true)
	map_route_layer.queue_redraw()


# ==============================================================================
# Carregamento do Layout Canônico (shared/data/loading_layout.json)
# ==============================================================================

func _load_layout_json() -> void:
	_layout_data = {}
	if GameState == null or GameState.shared_data_dir.is_empty():
		return
	var path := GameState.shared_data_dir.path_join("loading_layout.json")
	if not FileAccess.file_exists(path):
		return
	var file := FileAccess.open(path, FileAccess.READ)
	if file == null:
		return
	var parsed: Variant = JSON.parse_string(file.get_as_text())
	file.close()
	if parsed is Dictionary:
		_layout_data = parsed


func _get_copy(key: String, fallback: String) -> String:
	var copy: Variant = _layout_data.get("ptbr_copy", {})
	if copy is Dictionary and copy.has(key):
		var val := str(copy[key]).strip_edges()
		if not val.is_empty():
			return val
	return fallback


func _apply_copy_from_layout() -> void:
	top_banner_label.text = _get_copy("top_banner_title", "Ilha de Elgale — Mapa de Navegação")
	controls_title_label.text = _get_copy("controls_card_title", "Guia Rápido de Controles")
	footer_label.text = _get_copy("footer_text", "Wonder King Online — Reconstrução Clássica (PT-BR)")
	error_title_label.text = _get_copy("error_popup_title", "Aviso de Conexão")
	back_button_label.text = _get_copy("back_button_label", "Voltar aos Personagens")


# ==============================================================================
# Rota Marítima Cartográfica (Cais de Francis -> Cais de Elgale)
# ==============================================================================

func _build_route_waypoints() -> void:
	_route_points = PackedVector2Array()
	var placements: Variant = _layout_data.get("placements", {})
	var raw_pts: Variant = placements.get("maritime_route_waypoints", []) if placements is Dictionary else []
	if raw_pts is Array and raw_pts.size() >= 2:
		for pt in raw_pts:
			if pt is Dictionary and pt.has("x") and pt.has("y"):
				_route_points.append(Vector2(float(pt["x"]), float(pt["y"])))
	if _route_points.size() < 2:
		for pt in DEFAULT_ROUTE_WAYPOINTS:
			_route_points.append(pt)


func _on_draw_maritime_route() -> void:
	if _route_points.size() < 2:
		return

	# Desenha rota marítima tracejada clássica entre Cais de Francis e Cais de Elgale
	var dash_len := 8.0
	var gap_len := 7.0
	var ink_outline := Color(0.32, 0.11, 0.02, 0.58)
	var ink_dash := Color(1.0, 0.92, 0.68, 0.80)

	var carry := 0.0
	var drawing_dash := true
	for i in range(_route_points.size() - 1):
		var a := _route_points[i]
		var b := _route_points[i + 1]
		var seg_vec := b - a
		var seg_len := seg_vec.length()
		if seg_len < 0.01:
			continue
		var dir := seg_vec / seg_len
		var pos := 0.0
		while pos < seg_len:
			var step_limit := (dash_len if drawing_dash else gap_len) - carry
			var step := minf(step_limit, seg_len - pos)
			if drawing_dash and step > 0.5:
				var p0 := a + dir * pos
				var p1 := a + dir * (pos + step)
				map_route_layer.draw_line(p0, p1, ink_outline, 4.0, true)
				map_route_layer.draw_line(p0, p1, ink_dash, 2.0, true)
			pos += step
			carry += step
			var limit := dash_len if drawing_dash else gap_len
			if carry >= limit - 0.001:
				carry = 0.0
				drawing_dash = not drawing_dash

	# Pinos de porto na origem (Cais de Francis) e destino pulsante (Cais de Elgale)
	var start_pt := _route_points[0]
	var end_pt := _route_points[_route_points.size() - 1]
	map_route_layer.draw_circle(start_pt, 5.0, Color(0.45, 0.12, 0.02, 0.85))
	map_route_layer.draw_circle(start_pt, 3.0, Color(1.0, 0.92, 0.68, 0.95))

	var pulse := 0.5 + 0.5 * sin(_elapsed * 4.2)
	map_route_layer.draw_circle(end_pt, 7.0 + pulse * 3.5, Color(1.0, 0.88, 0.42, 0.28 + pulse * 0.22))
	map_route_layer.draw_circle(end_pt, 5.5, Color(0.48, 0.11, 0.02, 0.92))
	map_route_layer.draw_circle(end_pt, 3.2, Color(1.0, 0.95, 0.72, 1.0))


# ==============================================================================
# Rótulos Cartográficos PT-BR sobre o Mapa de Pergaminho
# ==============================================================================

func _build_map_landmarks() -> void:
	for child in map_landmarks_layer.get_children():
		child.queue_free()

	var items: Array = []
	var placements: Variant = _layout_data.get("placements", {})
	if placements is Dictionary and placements.get("map_landmarks_ptbr") is Array:
		items = placements["map_landmarks_ptbr"]
	if items.is_empty():
		items = DEFAULT_LANDMARKS

	for raw in items:
		if not (raw is Dictionary):
			continue
		var lid := str(raw.get("id", ""))
		var txt := str(raw.get("label_ptbr", "")).strip_edges()
		if txt.is_empty():
			continue
		var px := float(raw.get("x", 0.0))
		var py := float(raw.get("y", 0.0))
		var style := str(raw.get("style", "region"))

		# Ajustes finos para garantir zero colisão com ControlsCard (x>=750) e BottomLoadingDock (y>=614)
		if lid == "dasbernstien_castle":
			px = minf(px, 704.0)
			py = 228.0
			if not txt.contains("\n") and txt.contains(" "):
				txt = txt.replace(" ", "\n")
		elif lid == "elgaill_dock":
			py = minf(py, 558.0)

		var lbl := Label.new()
		lbl.name = "Landmark_%s" % lid
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lbl.text = txt

		var box_w := 176.0
		var box_h := 32.0

		match style:
			"destination_highlight":
				box_w = 196.0
				box_h = 34.0
				lbl.add_theme_font_override("font", FONT_DISPLAY)
				lbl.add_theme_font_size_override("font_size", 19)
				lbl.add_theme_color_override("font_color", Color(1.0, 0.949, 0.698, 1.0)) # #FFF2B2
				lbl.add_theme_color_override("font_outline_color", Color(0.353, 0.102, 0.0, 0.98)) # #5A1A00
				lbl.add_theme_color_override("font_shadow_color", Color(0.18, 0.05, 0.0, 0.80))
				lbl.add_theme_constant_override("outline_size", 4)
				lbl.add_theme_constant_override("shadow_offset_x", 1)
				lbl.add_theme_constant_override("shadow_offset_y", 2)
			"dock":
				box_w = 152.0
				box_h = 26.0
				lbl.add_theme_font_override("font", FONT_BOLD)
				lbl.add_theme_font_size_override("font_size", 13)
				lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0)) # #FFFFFF
				lbl.add_theme_color_override("font_outline_color", Color(0.478, 0.094, 0.016, 0.98)) # #7A1804
				lbl.add_theme_color_override("font_shadow_color", Color(0.16, 0.03, 0.0, 0.78))
				lbl.add_theme_constant_override("outline_size", 4)
				lbl.add_theme_constant_override("shadow_offset_x", 0)
				lbl.add_theme_constant_override("shadow_offset_y", 1)
			"landmark":
				box_w = 104.0
				box_h = 36.0
				lbl.add_theme_font_override("font", FONT_BOLD)
				lbl.add_theme_font_size_override("font_size", 12)
				lbl.add_theme_constant_override("line_spacing", -2)
				lbl.add_theme_color_override("font_color", Color(0.290, 0.118, 0.016, 1.0)) # #4A1E04
				lbl.add_theme_color_override("font_outline_color", Color(0.961, 0.769, 0.412, 0.90)) # #F5C469
				lbl.add_theme_color_override("font_shadow_color", Color(0.24, 0.09, 0.01, 0.42))
				lbl.add_theme_constant_override("outline_size", 3)
				lbl.add_theme_constant_override("shadow_offset_x", 1)
				lbl.add_theme_constant_override("shadow_offset_y", 1)
			_:
				# "region" — tinta sépia clássica sobre pergaminho
				box_w = 190.0
				box_h = 34.0
				lbl.add_theme_font_override("font", FONT_DISPLAY)
				lbl.add_theme_font_size_override("font_size", 19)
				lbl.add_theme_color_override("font_color", Color(0.290, 0.118, 0.016, 1.0)) # #4A1E04
				lbl.add_theme_color_override("font_outline_color", Color(0.961, 0.769, 0.412, 0.88)) # #F5C469
				lbl.add_theme_color_override("font_shadow_color", Color(0.24, 0.09, 0.01, 0.40))
				lbl.add_theme_constant_override("outline_size", 3)
				lbl.add_theme_constant_override("shadow_offset_x", 1)
				lbl.add_theme_constant_override("shadow_offset_y", 1)

		lbl.position = Vector2(px - box_w * 0.5, py - box_h * 0.5)
		lbl.size = Vector2(box_w, box_h)
		map_landmarks_layer.add_child(lbl)


# ==============================================================================
# Guia Rápido de Controles com Keycaps 3D 2× HD
# ==============================================================================

func _build_controls_rows() -> void:
	for child in controls_rows_vbox.get_children():
		child.queue_free()

	var bindings: Array = []
	var placements: Variant = _layout_data.get("placements", {})
	if placements is Dictionary:
		var cc: Variant = placements.get("controls_card", {})
		if cc is Dictionary and cc.get("control_bindings_ptbr") is Array:
			bindings = cc["control_bindings_ptbr"]
	if bindings.is_empty():
		bindings = DEFAULT_CONTROL_BINDINGS

	for i in range(bindings.size()):
		var b: Variant = bindings[i]
		if not (b is Dictionary):
			continue
		var keys_arr: Array = b.get("keys", []) if b.get("keys") is Array else []
		var variant := str(b.get("key_variant", "normal"))
		var action_txt := str(b.get("action_ptbr", ""))

		var row := HBoxContainer.new()
		row.name = "ControlRow_%d" % i
		row.custom_minimum_size = Vector2(0, 25)
		row.mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.add_theme_constant_override("separation", 7)

		var key_group := HBoxContainer.new()
		key_group.name = "KeyGroup"
		key_group.custom_minimum_size = Vector2(88, 25)
		key_group.mouse_filter = Control.MOUSE_FILTER_IGNORE
		key_group.alignment = BoxContainer.ALIGNMENT_BEGIN
		key_group.add_theme_constant_override("separation", 3)

		for k_raw in keys_arr:
			var key_text := str(k_raw)
			key_group.add_child(_create_keycap_badge(key_text, variant == "accent"))

		row.add_child(key_group)

		var action_lbl := Label.new()
		action_lbl.name = "ActionLabel"
		action_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		action_lbl.size_flags_vertical = Control.SIZE_SHRINK_CENTER
		action_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		action_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		action_lbl.text = action_txt
		action_lbl.add_theme_font_override("font", FONT_BOLD)
		action_lbl.add_theme_font_size_override("font_size", 10 if action_txt.length() > 20 else 11)
		action_lbl.add_theme_color_override("font_color", Color(0.957, 0.937, 0.902, 1.0)) # #F4EFE6
		action_lbl.add_theme_color_override("font_outline_color", Color(0.078, 0.063, 0.055, 0.96)) # #14100E
		action_lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.78))
		action_lbl.add_theme_constant_override("outline_size", 2)
		action_lbl.add_theme_constant_override("shadow_offset_y", 1)
		row.add_child(action_lbl)

		controls_rows_vbox.add_child(row)


func _create_keycap_badge(key_text: String, is_accent: bool) -> Control:
	var key_w := 26.0
	if key_text.length() >= 6:
		key_w = 56.0
	elif key_text.length() >= 5:
		key_w = 48.0
	elif key_text.length() >= 4:
		key_w = 38.0
	elif key_text.length() >= 2:
		key_w = 30.0

	var holder := Control.new()
	holder.custom_minimum_size = Vector2(key_w, 25.0)
	holder.size_flags_vertical = Control.SIZE_SHRINK_CENTER
	holder.mouse_filter = Control.MOUSE_FILTER_IGNORE

	var patch := NinePatchRect.new()
	patch.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	patch.set_anchors_preset(Control.PRESET_TOP_LEFT)
	patch.anchor_right = 2.0
	patch.anchor_bottom = 2.0
	patch.scale = Vector2(0.5, 0.5)
	patch.mouse_filter = Control.MOUSE_FILTER_IGNORE
	patch.texture = TEX_KEYCAP_ACCENT if is_accent else TEX_KEYCAP_NORMAL
	patch.patch_margin_left = 20
	patch.patch_margin_top = 18
	patch.patch_margin_right = 20
	patch.patch_margin_bottom = 22
	holder.add_child(patch)

	var lbl := Label.new()
	lbl.set_anchors_preset(Control.PRESET_FULL_RECT)
	lbl.offset_top = 0.0 if is_accent else -1.0
	lbl.offset_bottom = -1.0 if is_accent else -3.0
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.text = key_text
	lbl.add_theme_font_override("font", FONT_BOLD)
	lbl.add_theme_font_size_override("font_size", 10 if key_text.length() >= 3 else 11)
	if is_accent:
		lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		lbl.add_theme_color_override("font_outline_color", Color(0.0, 0.208, 0.502, 0.98)) # #003580
		lbl.add_theme_color_override("font_shadow_color", Color(0.0, 0.12, 0.34, 0.65))
		lbl.add_theme_constant_override("outline_size", 2)
		lbl.add_theme_constant_override("shadow_offset_y", 1)
	else:
		lbl.add_theme_color_override("font_color", Color(0.118, 0.118, 0.141, 1.0)) # #1E1E24
		lbl.add_theme_color_override("font_outline_color", Color(1.0, 1.0, 1.0, 0.65))
		lbl.add_theme_color_override("font_shadow_color", Color(1.0, 1.0, 1.0, 0.0))
		lbl.add_theme_constant_override("outline_size", 1)
		lbl.add_theme_constant_override("shadow_offset_y", 0)
	holder.add_child(lbl)

	return holder


# ==============================================================================
# Dicas Rotativas PT-BR (Elgale Mapas 300/301)
# ==============================================================================

func _setup_tips() -> void:
	_tips.clear()
	var raw_tips: Variant = _layout_data.get("curated_ptbr_tips", [])
	if raw_tips is Array:
		for item in raw_tips:
			if item is Dictionary:
				var txt := str(item.get("text", "")).strip_edges()
				if not txt.is_empty():
					_tips.append(txt)
	if _tips.is_empty():
		for t in DEFAULT_TIPS:
			_tips.append(t)

	_tip_index = int(Time.get_ticks_msec() / 1000) % _tips.size()
	tip_label.text = _tips[_tip_index]
	tip_label.modulate.a = 1.0


func _advance_tip() -> void:
	if _tips.is_empty():
		return
	_tip_index = (_tip_index + 1) % _tips.size()
	var next_text := _tips[_tip_index]
	if _tip_tween != null and _tip_tween.is_valid():
		_tip_tween.kill()
	_tip_tween = create_tween()
	_tip_tween.tween_property(tip_label, "modulate:a", 0.0, 0.18)
	_tip_tween.tween_callback(func() -> void: tip_label.text = next_text)
	_tip_tween.tween_property(tip_label, "modulate:a", 1.0, 0.22)


# ==============================================================================
# Barra de Progresso 2× HD + Barquinho AnimatedSprite2D Subpixel Suave
# ==============================================================================

func _resolve_target_map_label() -> String:
	var default_map := _get_copy("status_default_map", "Ilha de Elgale")
	if _snapshot_ready and not GameState.current_map_name.strip_edges().is_empty():
		return GameState.current_map_name.strip_edges()
	var proto: Variant = _layout_data.get("protocol_mapping", {})
	if proto is Dictionary and proto.get("target_maps") is Dictionary:
		var tmaps: Dictionary = proto["target_maps"]
		var map_key := str(GameState.pending_map_id)
		if tmaps.has(map_key):
			return default_map
	return default_map


func _apply_progress_visuals(force_text: bool) -> void:
	var clamped := clampf(_progress, 0.0, 100.0)
	var ratio := clamped / 100.0
	var pct := int(round(clamped))

	var clip_w := BAR_TRACK_MAX_W * ratio
	progress_fill_clip.size.x = clip_w
	progress_fill_clip.visible = clip_w >= 1.0
	progress_fill_holder.size.x = maxf(BAR_TRACK_MIN_FILL_W, clip_w)

	percent_label.text = "%d%%" % pct

	if force_text or not _error_active:
		if _snapshot_ready:
			var entering_fmt := _get_copy("status_entering_fmt", "Entrando em %s...")
			status_label.text = entering_fmt % _resolve_target_map_label()
		else:
			var map_title := _resolve_target_map_label()
			var char_name := GameState.active_char_name.strip_edges()
			if char_name.is_empty():
				status_label.text = "Carregando %s... %d%%" % [map_title, pct]
			else:
				status_label.text = "Carregando %s (%s)... %d%%" % [map_title, char_name, pct]

	_update_ship_motion()


func _update_ship_motion() -> void:
	var ratio := clampf(_progress / 100.0, 0.0, 1.0)
	var ship_x := lerpf(SHIP_TRACK_START_X, SHIP_TRACK_END_X, ratio)
	var bob_y := sin(_elapsed * SHIP_BOB_SPEED) * SHIP_BOB_AMP_Y
	var rock_rad := deg_to_rad(SHIP_ROCK_DEG) * sin(_elapsed * SHIP_ROCK_SPEED + 0.7)
	ship_anim.position = Vector2(ship_x, SHIP_BASE_Y + bob_y)
	ship_anim.rotation = rock_rad


# ==============================================================================
# Sinais de Rede e Fallback de Erro (world.enter -> world.snapshot)
# ==============================================================================

func _show_error_popup(message: String) -> void:
	_error_active = true
	status_label.text = message
	error_message_label.text = message
	if not error_popup_overlay.visible:
		error_popup_overlay.visible = true
		AudioManager.play_sfx("ui_popup_open")


func _on_back_pressed() -> void:
	AudioManager.play_sfx("ui_click")
	SceneRouter.go_to("char_select")


func _on_world_snapshot(_payload: Dictionary) -> void:
	_snapshot_ready = true
	_error_active = false
	error_popup_overlay.visible = false
	_progress = 100.0
	_apply_progress_visuals(true)
	SceneRouter.go_to("tutorial_world")


func _on_disconnected(reason: String) -> void:
	if _snapshot_ready:
		return
	var fmt := _get_copy("status_disconnected_fmt", "Conexão encerrada durante o carregamento: %s")
	_show_error_popup(fmt % reason)


func _on_error(message: String) -> void:
	if _snapshot_ready:
		return
	_show_error_popup(message)

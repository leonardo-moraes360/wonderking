extends Control

## Tela de Abertura / Dica de Mineração (Pré-Login, silenciosa — captura 2010 frame_7785..10285).
## Exibe dica de jogabilidade em PT-BR + vitrine dos 14 minérios por ~3.0s, sem BGM,
## com transição suave para a LoginScreen (pulável por clique ou tecla).

const FONT_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")

const HOLD_DURATION_SEC := 3.0

const ORE_ITEMS := [
	{"tex": preload("res://assets/ui/loading/splash/ore_01_iron.png"), "label": "Ferro"},
	{"tex": preload("res://assets/ui/loading/splash/ore_02_gold.png"), "label": "Ouro"},
	{"tex": preload("res://assets/ui/loading/splash/ore_03_silver.png"), "label": "Prata"},
	{"tex": preload("res://assets/ui/loading/splash/ore_04_copper.png"), "label": "Cobre"},
	{"tex": preload("res://assets/ui/loading/splash/ore_05_diamond.png"), "label": "Minério de\nDiamante"},
	{"tex": preload("res://assets/ui/loading/splash/ore_06_ruby.png"), "label": "Minério de\nRubi"},
	{"tex": preload("res://assets/ui/loading/splash/ore_07_mithril.png"), "label": "Minério de\nMithril"},
	{"tex": preload("res://assets/ui/loading/splash/ore_08_emerald.png"), "label": "Minério de\nEsmeralda"},
	{"tex": preload("res://assets/ui/loading/splash/ore_09_sun_stone.png"), "label": "Pedra\ndo Sol"},
	{"tex": preload("res://assets/ui/loading/splash/ore_10_moon_stone.png"), "label": "Pedra\nda Lua"},
	{"tex": preload("res://assets/ui/loading/splash/ore_11_shining_stone.png"), "label": "Pedra\nBrilhante"},
	{"tex": preload("res://assets/ui/loading/splash/ore_12_dark_stone.png"), "label": "Pedra\nSombria"},
	{"tex": preload("res://assets/ui/loading/splash/ore_13_otherworld.png"), "label": "Minério de\nOutro Mundo"},
	{"tex": preload("res://assets/ui/loading/splash/ore_14_wonder_stone.png"), "label": "Pedra\nMaravilha"},
]

@onready var ores_grid: GridContainer = %OresGrid

var _elapsed: float = 0.0
var _advancing: bool = false


func _ready() -> void:
	# Mantém silêncio absoluto durante a tela de abertura (BGM só inicia na LoginScreen)
	_populate_ores_grid()
	if OS.get_environment("WK_SKIP_SPLASH").strip_edges() == "1":
		call_deferred("_advance_to_login", true)


func _process(delta: float) -> void:
	if _advancing:
		return
	_elapsed += delta
	if _elapsed >= HOLD_DURATION_SEC:
		_advance_to_login(false)


func _input(event: InputEvent) -> void:
	if _advancing:
		return
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
			get_viewport().set_input_as_handled()
			_advance_to_login(false)
	elif event is InputEventKey:
		var ke := event as InputEventKey
		if ke.pressed and not ke.echo and ke.keycode not in [KEY_SHIFT, KEY_CTRL, KEY_ALT, KEY_META]:
			get_viewport().set_input_as_handled()
			_advance_to_login(false)


func _advance_to_login(instant: bool) -> void:
	if _advancing:
		return
	_advancing = true
	SceneRouter.go_to("login", instant)


func _populate_ores_grid() -> void:
	for child in ores_grid.get_children():
		child.queue_free()

	for item in ORE_ITEMS:
		var cell := VBoxContainer.new()
		cell.custom_minimum_size = Vector2(88, 86)
		cell.alignment = BoxContainer.ALIGNMENT_BEGIN
		cell.add_theme_constant_override("separation", 3)
		cell.mouse_filter = Control.MOUSE_FILTER_IGNORE

		var icon_center := CenterContainer.new()
		icon_center.mouse_filter = Control.MOUSE_FILTER_IGNORE
		cell.add_child(icon_center)

		var ring := PanelContainer.new()
		ring.custom_minimum_size = Vector2(54, 54)
		ring.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var ring_style := StyleBoxFlat.new()
		ring_style.bg_color = Color(0.06, 0.06, 0.07, 0.96)
		ring_style.border_color = Color(0.55, 0.56, 0.58, 0.92)
		ring_style.set_border_width_all(2)
		ring_style.set_corner_radius_all(27)
		ring_style.set_content_margin_all(2)
		ring.add_theme_stylebox_override("panel", ring_style)
		icon_center.add_child(ring)

		var icon_rect := TextureRect.new()
		icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		icon_rect.custom_minimum_size = Vector2(46, 46)
		icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		icon_rect.texture = item["tex"]
		ring.add_child(icon_rect)

		var lbl := Label.new()
		lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_TOP
		lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		lbl.text = str(item["label"])
		lbl.add_theme_font_override("font", FONT_BOLD)
		lbl.add_theme_font_size_override("font_size", 11)
		lbl.add_theme_color_override("font_color", Color(0.95, 0.95, 0.96, 1.0))
		lbl.add_theme_color_override("font_outline_color", Color(0.04, 0.04, 0.06, 0.98))
		lbl.add_theme_constant_override("outline_size", 2)
		lbl.add_theme_constant_override("line_spacing", -2)
		cell.add_child(lbl)

		ores_grid.add_child(cell)

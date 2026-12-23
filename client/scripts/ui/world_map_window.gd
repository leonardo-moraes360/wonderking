class_name WorldMapWindow
extends Control

## Mapa Mundi Ilustrado Clássico ([W] / botão no topo direito) — paridade Wonder King 2010 (frame_3268362 / frame_3338374 / frame_3383381).
## - Visualização regional "Ilha de Elgale" em pergaminho rasgado 2010 (`worldmap_elgaill.png`) com pontos clicáveis laranja-dourados,
##   estrela brilhante no mapa atual, cartão 2×2 de monstros residentes ao passar o mouse (sprite + Nv.<N> <Nome>),
##   e rosa dos ventos "Ver Tudo / MAPA MUNDI" alternando para o continente "Windus" (`worldmap_windus.png`, clique em ELGALE para voltar).

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const TEX_MAP_ELGAILL: Texture2D = preload("res://assets/ui/worldmap/worldmap_elgaill.png")
const TEX_MAP_WINDUS: Texture2D = preload("res://assets/ui/worldmap/worldmap_windus.png")
const TEX_UNKNOWN_MOB: Texture2D = preload("res://assets/ui/monsterbook/cards/card_unknown_silhouette.png")

# Pontos interativos calibrados nas coordenadas exatas de worldmap_elgaill.png (800x600)
const ELGAILL_ZONES: Array[Dictionary] = [
	{
		"map_id": 302, "name": "Campo de Treinamento", "pos": Vector2(124, 466),
		"mobs": [
			{"mob_id": 20, "level": 1, "name": "Espantalho"},
		],
	},
	{
		"map_id": 301, "name": "Casa de Mooke", "pos": Vector2(108, 434),
		"mobs": [
			{"mob_id": 20, "level": 1, "name": "Espantalho"},
		],
	},
	{
		"map_id": 303, "name": "Vila de Elgale", "pos": Vector2(115, 366),
		"mobs": [],
	},
	{
		"map_id": 304, "name": "Arredores de Elgale I", "pos": Vector2(154, 355),
		"mobs": [
			{"mob_id": 21, "level": 2, "name": "Puma Amarelo"},
			{"mob_id": 22, "level": 3, "name": "Puma Rosa"},
		],
	},
	{
		"map_id": 307, "name": "Fazenda I", "pos": Vector2(174, 323),
		"mobs": [
			{"mob_id": 22, "level": 5, "name": "Puma Rosa"},
			{"mob_id": 23, "level": 6, "name": "Puma Azul"},
			{"mob_id": 25, "level": 7, "name": "Minhoca"},
		],
	},
	{
		"map_id": 310, "name": "Fazenda II", "pos": Vector2(146, 294),
		"mobs": [
			{"mob_id": 23, "level": 7, "name": "Puma Azul"},
			{"mob_id": 25, "level": 8, "name": "Minhoca"},
			{"mob_id": 26, "level": 9, "name": "Coelho da Páscoa"},
		],
	},
	{
		"map_id": 305, "name": "Arredores de Elgale II", "pos": Vector2(150, 261),
		"mobs": [
			{"mob_id": 22, "level": 4, "name": "Puma Rosa"},
			{"mob_id": 23, "level": 5, "name": "Puma Azul"},
		],
	},
	{
		"map_id": 306, "name": "Arredores de Elgale III", "pos": Vector2(174, 232),
		"mobs": [
			{"mob_id": 23, "level": 5, "name": "Puma Azul"},
			{"mob_id": 24, "level": 6, "name": "Puma Vermelho"},
		],
	},
	{
		"map_id": 316, "name": "Ponte Dioraf", "pos": Vector2(182, 200),
		"mobs": [
			{"mob_id": 24, "level": 8, "name": "Puma Vermelho"},
			{"mob_id": 27, "level": 9, "name": "Abelha"},
		],
	},
	{
		"map_id": 311, "name": "Entrada da Floresta dos Espíritos", "pos": Vector2(194, 166),
		"mobs": [
			{"mob_id": 27, "level": 9, "name": "Abelha"},
			{"mob_id": 28, "level": 10, "name": "Pônei"},
		],
	},
	{
		"map_id": 317, "name": "Colina de Elgale I", "pos": Vector2(218, 146),
		"mobs": [
			{"mob_id": 28, "level": 10, "name": "Pônei"},
			{"mob_id": 29, "level": 11, "name": "Eremita"},
		],
	},
	{
		"map_id": 318, "name": "Colina de Elgale II", "pos": Vector2(246, 140),
		"mobs": [
			{"mob_id": 29, "level": 11, "name": "Eremita"},
			{"mob_id": 30, "level": 12, "name": "Orcrot"},
		],
	},
	{
		"map_id": 319, "name": "Colina de Elgale III", "pos": Vector2(274, 148),
		"mobs": [
			{"mob_id": 29, "level": 11, "name": "Eremita"},
			{"mob_id": 30, "level": 12, "name": "Orcrot"},
		],
	},
	{
		"map_id": 321, "name": "Colina de Elgale V", "pos": Vector2(292, 174),
		"mobs": [
			{"mob_id": 29, "level": 11, "name": "Eremita"},
			{"mob_id": 30, "level": 12, "name": "Orcrot"},
			{"mob_id": 31, "level": 13, "name": "Debiel"},
		],
	},
	{
		"map_id": 336, "name": "Floresta Contaminada I", "pos": Vector2(288, 232),
		"mobs": [
			{"mob_id": 31, "level": 13, "name": "Debiel"},
			{"mob_id": 32, "level": 14, "name": "Chubby"},
		],
	},
	{
		"map_id": 323, "name": "Circo Paviola", "pos": Vector2(308, 142),
		"mobs": [
			{"mob_id": 32, "level": 14, "name": "Palhaço Paviola"},
		],
	},
	{
		"map_id": 322, "name": "Penhasco do Vento", "pos": Vector2(400, 134),
		"mobs": [
			{"mob_id": 33, "level": 16, "name": "Harpia do Vento"},
			{"mob_id": 34, "level": 17, "name": "Golem de Pedra"},
		],
	},
	{
		"map_id": 325, "name": "Altar do Vento", "pos": Vector2(492, 130),
		"mobs": [
			{"mob_id": 35, "level": 19, "name": "Espírito do Vento"},
		],
	},
	{
		"map_id": 328, "name": "Caverna do Vento (Nv.21–24)", "pos": Vector2(538, 152),
		"mobs": [
			{"mob_id": 36, "level": 21, "name": "Morcego da Caverna"},
			{"mob_id": 37, "level": 23, "name": "Guardião do Vento"},
		],
	},
	{
		"map_id": 330, "name": "Praia de Elgale", "pos": Vector2(494, 224),
		"mobs": [
			{"mob_id": 38, "level": 18, "name": "Caranguejo da Praia"},
		],
	},
	{
		"map_id": 331, "name": "Docas de Elgale", "pos": Vector2(526, 294),
		"mobs": [],
	},
]

# Regiões clicáveis no Mapa Mundi completo (Windus 1024x768)
const WINDUS_REGIONS: Array[Dictionary] = [
	{"key": "elgaill", "label": "ELGALE", "pos": Vector2(692, 576), "size": Vector2(114, 34), "can_zoom": true},
	{"key": "francis", "label": "FRANCIS", "pos": Vector2(278, 496), "size": Vector2(104, 30), "can_zoom": false},
	{"key": "hellen", "label": "HELLEN", "pos": Vector2(214, 336), "size": Vector2(96, 28), "can_zoom": false},
	{"key": "dark_village", "label": "VILA SOMBRIA", "pos": Vector2(408, 398), "size": Vector2(128, 28), "can_zoom": false},
	{"key": "avellia", "label": "AVELLIA", "pos": Vector2(732, 246), "size": Vector2(100, 28), "can_zoom": false},
	{"key": "nagpha", "label": "PÂNTANO NAGPHA", "pos": Vector2(78, 450), "size": Vector2(132, 26), "can_zoom": false},
]

var _mode: String = "regional" # "regional" (Ilha de Elgale) | "continent" (Windus)
var _regional_root: Control = null
var _continent_root: Control = null
var _dot_buttons: Array[Dictionary] = []
var _preview_card: PanelContainer = null
var _preview_title: Label = null
var _preview_slots: Array[Dictionary] = []
var _star_ring: PanelContainer = null
var _pulse_time: float = 0.0
var _mob_art_cache: Dictionary = {}


func _ready() -> void:
	visible = false
	set_anchors_preset(Control.PRESET_FULL_RECT)
	mouse_filter = Control.MOUSE_FILTER_STOP
	z_index = 40
	_build_ui()


func _process(delta: float) -> void:
	if not visible:
		return
	_pulse_time += delta
	if _star_ring != null and is_instance_valid(_star_ring) and _star_ring.visible:
		var s := 1.0 + sin(_pulse_time * 5.0) * 0.12
		_star_ring.scale = Vector2(s, s)


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()
	_dot_buttons.clear()
	_preview_slots.clear()

	# Fundo escurecido translúcido (clique fora fecha o mapa)
	var backdrop := ColorRect.new()
	backdrop.set_anchors_preset(Control.PRESET_FULL_RECT)
	backdrop.color = Color(0.02, 0.03, 0.06, 0.56)
	backdrop.gui_input.connect(func(ev: InputEvent) -> void:
		if ev is InputEventMouseButton and ev.pressed and ev.button_index == MOUSE_BUTTON_LEFT:
			close_window()
	)
	add_child(backdrop)

	_build_regional_view()
	_build_continent_view()
	_set_mode("regional")


func _build_regional_view() -> void:
	_regional_root = Control.new()
	_regional_root.name = "RegionalElgaillMap"
	_regional_root.anchor_left = 0.5
	_regional_root.anchor_right = 0.5
	_regional_root.anchor_top = 0.5
	_regional_root.anchor_bottom = 0.5
	_regional_root.offset_left = -400.0
	_regional_root.offset_top = -300.0
	_regional_root.offset_right = 400.0
	_regional_root.offset_bottom = 300.0
	_regional_root.mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(_regional_root)

	var map_tex := TextureRect.new()
	map_tex.texture = TEX_MAP_ELGAILL
	map_tex.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	map_tex.set_anchors_preset(Control.PRESET_FULL_RECT)
	map_tex.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	map_tex.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	map_tex.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_regional_root.add_child(map_tex)

	# Faixa PT-BR sutil no topo esquerdo + botão fechar no topo direito
	var pt_banner := PanelContainer.new()
	pt_banner.position = Vector2(36, 94)
	pt_banner.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var pbsb := StyleBoxFlat.new()
	pbsb.bg_color = Color(0.14, 0.11, 0.06, 0.86)
	pbsb.border_color = Color(0.92, 0.74, 0.30, 0.95)
	pbsb.set_border_width_all(1)
	pbsb.set_corner_radius_all(6)
	pbsb.content_margin_left = 8.0
	pbsb.content_margin_right = 8.0
	pbsb.content_margin_top = 2.0
	pbsb.content_margin_bottom = 2.0
	pt_banner.add_theme_stylebox_override("panel", pbsb)
	var pbl := Label.new()
	pbl.text = "Ilha de Elgale — Passe o mouse sobre um ponto"
	pbl.add_theme_font_override("font", FONT_UI_BOLD)
	pbl.add_theme_font_size_override("font_size", 10)
	pbl.add_theme_color_override("font_color", Color(1.0, 0.94, 0.72, 1.0))
	pt_banner.add_child(pbl)
	_regional_root.add_child(pt_banner)

	var close_btn := _make_close_btn(Vector2(748, 22))
	_regional_root.add_child(close_btn)

	# Pontos laranja-dourados clicáveis para cada zona de Elgale
	for z in ELGAILL_ZONES:
		var zpos: Vector2 = z["pos"]
		var btn := Button.new()
		btn.position = zpos - Vector2(10, 10)
		btn.size = Vector2(20, 20)
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var norm := StyleBoxFlat.new()
		norm.bg_color = Color(1.0, 0.68, 0.10, 0.96)
		norm.border_color = Color(0.42, 0.16, 0.02, 1.0)
		norm.set_border_width_all(2)
		norm.set_corner_radius_all(10)
		var hov := norm.duplicate()
		hov.bg_color = Color(0.28, 0.74, 1.0, 1.0)
		hov.border_color = Color(1.0, 1.0, 1.0, 1.0)
		btn.add_theme_stylebox_override("normal", norm)
		btn.add_theme_stylebox_override("hover", hov)
		btn.add_theme_stylebox_override("pressed", hov)
		var cap_z: Dictionary = z
		btn.mouse_entered.connect(func() -> void: _show_zone_preview(cap_z))
		btn.mouse_exited.connect(func() -> void: _hide_zone_preview())
		btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_show_zone_preview(cap_z)
		)
		_regional_root.add_child(btn)
		_dot_buttons.append({"zone": z, "btn": btn})

	# Estrela brilhante indicando o mapa atual do jogador (frame_3268362)
	_star_ring = PanelContainer.new()
	_star_ring.name = "CurrentMapStar"
	_star_ring.size = Vector2(28, 28)
	_star_ring.pivot_offset = Vector2(14, 14)
	_star_ring.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_star_ring.z_index = 6
	var ssb := StyleBoxFlat.new()
	ssb.bg_color = Color(1.0, 0.94, 0.42, 0.98)
	ssb.border_color = Color(1.0, 1.0, 1.0, 1.0)
	ssb.set_border_width_all(2)
	ssb.set_corner_radius_all(14)
	ssb.shadow_color = Color(1.0, 0.80, 0.12, 0.85)
	ssb.shadow_size = 5
	_star_ring.add_theme_stylebox_override("panel", ssb)
	var slbl := Label.new()
	slbl.text = "★"
	slbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	slbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	slbl.add_theme_font_override("font", FONT_UI_DISP)
	slbl.add_theme_font_size_override("font_size", 15)
	slbl.add_theme_color_override("font_color", Color(0.86, 0.34, 0.02, 1.0))
	slbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_star_ring.add_child(slbl)
	_regional_root.add_child(_star_ring)

	# Rosa dos ventos clicável "Ver Tudo / MAPA MUNDI" no canto inferior direito (sobre a bússola de worldmap_elgaill.png)
	var compass_btn := Button.new()
	compass_btn.name = "SeeAllTotalMapButton"
	compass_btn.text = "Ver Tudo\nMAPA MUNDI"
	compass_btn.position = Vector2(484, 434)
	compass_btn.size = Vector2(88, 88)
	compass_btn.focus_mode = Control.FOCUS_NONE
	compass_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	compass_btn.add_theme_font_override("font", FONT_UI_BOLD)
	compass_btn.add_theme_font_size_override("font_size", 10)
	compass_btn.add_theme_color_override("font_color", Color.WHITE)
	compass_btn.add_theme_color_override("font_outline_color", Color(0.08, 0.12, 0.36, 1.0))
	compass_btn.add_theme_constant_override("outline_size", 3)
	var cnb := StyleBoxFlat.new()
	cnb.bg_color = Color(0.24, 0.32, 0.72, 0.88)
	cnb.border_color = Color(0.94, 0.84, 0.44, 1.0)
	cnb.set_border_width_all(3)
	cnb.set_corner_radius_all(44)
	var chov := cnb.duplicate()
	chov.bg_color = Color(0.32, 0.46, 0.90, 0.96)
	compass_btn.add_theme_stylebox_override("normal", cnb)
	compass_btn.add_theme_stylebox_override("hover", chov)
	compass_btn.add_theme_stylebox_override("pressed", chov)
	compass_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_set_mode("continent")
	)
	_regional_root.add_child(compass_btn)

	# Cartão flutuante 2×2 de Prévia de Monstros da Zona (paridade frame_3338374)
	_preview_card = PanelContainer.new()
	_preview_card.name = "ZoneMonsterPreviewCard"
	_preview_card.visible = false
	_preview_card.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_preview_card.size = Vector2(316, 296)
	_preview_card.z_index = 12
	var pcsb := StyleBoxFlat.new()
	pcsb.bg_color = Color(1.0, 0.84, 0.14, 0.98)
	pcsb.border_color = Color(0.62, 0.24, 0.02, 1.0)
	pcsb.set_border_width_all(3)
	pcsb.set_corner_radius_all(10)
	pcsb.content_margin_left = 8.0
	pcsb.content_margin_right = 8.0
	pcsb.content_margin_top = 8.0
	pcsb.content_margin_bottom = 8.0
	pcsb.shadow_color = Color(0.0, 0.0, 0.0, 0.55)
	pcsb.shadow_size = 6
	_preview_card.add_theme_stylebox_override("panel", pcsb)
	_regional_root.add_child(_preview_card)

	var pv := VBoxContainer.new()
	pv.add_theme_constant_override("separation", 6)
	pv.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_preview_card.add_child(pv)

	var hdr_bg := PanelContainer.new()
	var hsb := StyleBoxFlat.new()
	hsb.bg_color = Color(0.76, 0.24, 0.04, 1.0)
	hsb.border_color = Color(1.0, 0.94, 0.78, 1.0)
	hsb.set_border_width_all(2)
	hsb.set_corner_radius_all(8)
	hsb.content_margin_top = 2.0
	hsb.content_margin_bottom = 2.0
	hdr_bg.add_theme_stylebox_override("panel", hsb)
	pv.add_child(hdr_bg)

	_preview_title = Label.new()
	_preview_title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_preview_title.add_theme_font_override("font", FONT_UI_DISP)
	_preview_title.add_theme_font_size_override("font_size", 11)
	_preview_title.add_theme_color_override("font_color", Color.WHITE)
	hdr_bg.add_child(_preview_title)

	var grid := GridContainer.new()
	grid.columns = 2
	grid.add_theme_constant_override("h_separation", 8)
	grid.add_theme_constant_override("v_separation", 8)
	grid.size_flags_vertical = Control.SIZE_EXPAND_FILL
	pv.add_child(grid)

	for _i in range(4):
		var cell := VBoxContainer.new()
		cell.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		cell.size_flags_vertical = Control.SIZE_EXPAND_FILL
		cell.add_theme_constant_override("separation", 3)

		var dark_box := Panel.new()
		dark_box.custom_minimum_size = Vector2(140, 96)
		var dbsb := StyleBoxFlat.new()
		dbsb.bg_color = Color(0.08, 0.09, 0.11, 0.96)
		dbsb.border_color = Color(0.36, 0.38, 0.42, 0.92)
		dbsb.set_border_width_all(2)
		dbsb.set_corner_radius_all(6)
		dark_box.add_theme_stylebox_override("panel", dbsb)
		cell.add_child(dark_box)

		var sprite_tr := TextureRect.new()
		sprite_tr.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		sprite_tr.set_anchors_preset(Control.PRESET_FULL_RECT)
		sprite_tr.offset_left = 10
		sprite_tr.offset_top = 6
		sprite_tr.offset_right = -10
		sprite_tr.offset_bottom = -6
		sprite_tr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		sprite_tr.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		dark_box.add_child(sprite_tr)

		var footer := PanelContainer.new()
		var fsb := StyleBoxFlat.new()
		fsb.bg_color = Color(0.76, 0.24, 0.04, 1.0)
		fsb.set_corner_radius_all(4)
		fsb.content_margin_left = 6.0
		fsb.content_margin_right = 6.0
		fsb.content_margin_top = 1.0
		fsb.content_margin_bottom = 1.0
		footer.add_theme_stylebox_override("panel", fsb)
		var flbl := Label.new()
		flbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		flbl.add_theme_font_override("font", FONT_UI_BOLD)
		flbl.add_theme_font_size_override("font_size", 10)
		flbl.add_theme_color_override("font_color", Color.WHITE)
		flbl.clip_text = true
		footer.add_child(flbl)
		cell.add_child(footer)

		grid.add_child(cell)
		_preview_slots.append({"tex": sprite_tr, "lbl": flbl})


func _build_continent_view() -> void:
	_continent_root = Control.new()
	_continent_root.name = "ContinentWindusMap"
	_continent_root.set_anchors_preset(Control.PRESET_FULL_RECT)
	_continent_root.visible = false
	_continent_root.mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(_continent_root)

	var bg := TextureRect.new()
	bg.texture = TEX_MAP_WINDUS
	bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	bg.set_anchors_preset(Control.PRESET_FULL_RECT)
	bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	bg.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_continent_root.add_child(bg)

	for reg in WINDUS_REGIONS:
		var rbtn := Button.new()
		rbtn.text = str(reg["label"])
		rbtn.position = reg["pos"] as Vector2
		rbtn.size = reg["size"] as Vector2
		rbtn.focus_mode = Control.FOCUS_NONE
		rbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		rbtn.add_theme_font_override("font", FONT_UI_DISP)
		rbtn.add_theme_font_size_override("font_size", 13)
		rbtn.add_theme_color_override("font_color", Color(1.0, 0.98, 0.90, 1.0))
		rbtn.add_theme_color_override("font_outline_color", Color(0.45, 0.08, 0.02, 1.0))
		rbtn.add_theme_constant_override("outline_size", 4)
		var can_zoom: bool = bool(reg.get("can_zoom", false))
		var rsb := StyleBoxFlat.new()
		rsb.bg_color = Color(0.62, 0.14, 0.04, 0.88) if can_zoom else Color(0.42, 0.14, 0.06, 0.65)
		rsb.border_color = Color(1.0, 0.88, 0.36, 1.0) if can_zoom else Color(0.84, 0.66, 0.36, 0.75)
		rsb.set_border_width_all(2 if can_zoom else 1)
		rsb.set_corner_radius_all(6)
		var rhov := rsb.duplicate()
		rhov.bg_color = Color(0.88, 0.34, 0.06, 0.96)
		rbtn.add_theme_stylebox_override("normal", rsb)
		rbtn.add_theme_stylebox_override("hover", rhov)
		rbtn.add_theme_stylebox_override("pressed", rhov)
		if can_zoom:
			rbtn.tooltip_text = "Clique para abrir o mapa detalhado da Ilha de Elgale"
			rbtn.pressed.connect(func() -> void:
				AudioManager.play_sfx("ui_click")
				_set_mode("regional")
			)
		else:
			rbtn.tooltip_text = "%s — Região do continente de Windus" % str(reg["label"])
			rbtn.pressed.connect(func() -> void:
				AudioManager.play_sfx("ui_click")
			)
		_continent_root.add_child(rbtn)

	# Botão voltar para Elgale + botão fechar no canto superior direito
	var back_btn := Button.new()
	back_btn.text = "◄ Voltar para Ilha de Elgale"
	back_btn.position = Vector2(24, 18)
	back_btn.size = Vector2(210, 30)
	back_btn.focus_mode = Control.FOCUS_NONE
	back_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	back_btn.add_theme_font_override("font", FONT_UI_BOLD)
	back_btn.add_theme_font_size_override("font_size", 11)
	back_btn.add_theme_color_override("font_color", Color.WHITE)
	var bsb := StyleBoxFlat.new()
	bsb.bg_color = Color(0.42, 0.18, 0.04, 0.92)
	bsb.border_color = Color(1.0, 0.82, 0.32, 1.0)
	bsb.set_border_width_all(2)
	bsb.set_corner_radius_all(8)
	back_btn.add_theme_stylebox_override("normal", bsb)
	back_btn.add_theme_stylebox_override("hover", bsb)
	back_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		_set_mode("regional")
	)
	_continent_root.add_child(back_btn)

	var close_btn := _make_close_btn(Vector2(980, 18))
	_continent_root.add_child(close_btn)


func _make_close_btn(pos: Vector2) -> Button:
	var close_btn := Button.new()
	close_btn.text = "✕"
	close_btn.position = pos
	close_btn.size = Vector2(28, 28)
	close_btn.focus_mode = Control.FOCUS_NONE
	close_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_btn.add_theme_font_override("font", FONT_UI_BOLD)
	close_btn.add_theme_font_size_override("font_size", 13)
	close_btn.add_theme_color_override("font_color", Color.WHITE)
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.92, 0.44, 0.08, 1.0)
	csb.border_color = Color(0.42, 0.16, 0.02, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(14)
	close_btn.add_theme_stylebox_override("normal", csb)
	close_btn.add_theme_stylebox_override("hover", csb)
	close_btn.pressed.connect(close_window)
	return close_btn


func _set_mode(new_mode: String) -> void:
	_mode = new_mode
	if _regional_root != null:
		_regional_root.visible = (_mode == "regional")
	if _continent_root != null:
		_continent_root.visible = (_mode == "continent")
	_hide_zone_preview()
	_refresh_current_map_star()


func _refresh_current_map_star() -> void:
	if _star_ring == null:
		return
	var cur_id := GameState.current_map_id
	if cur_id == 890 or cur_id == 300:
		cur_id = 303 if cur_id == 890 else 301
	var target_pos := Vector2(115, 366)
	for z in ELGAILL_ZONES:
		if int(z.get("map_id", 0)) == cur_id:
			target_pos = z["pos"] as Vector2
			break
	_star_ring.position = target_pos - Vector2(14, 14)
	_star_ring.visible = (_mode == "regional")


func _resolve_mob_texture(mob_id: int) -> Texture2D:
	if _mob_art_cache.has(mob_id):
		return _mob_art_cache[mob_id]
	var tex: Texture2D = null
	if GameState.monsterbook_catalog.has(mob_id):
		var entry: Dictionary = GameState.monsterbook_catalog[mob_id]
		var art_p := str(entry.get("card_art_path", entry.get("sprite_path", "")))
		if not art_p.is_empty() and ResourceLoader.exists(art_p):
			tex = load(art_p) as Texture2D
	if tex == null:
		tex = TEX_UNKNOWN_MOB
	_mob_art_cache[mob_id] = tex
	return tex


func _show_zone_preview(zone: Dictionary) -> void:
	if _preview_card == null:
		return
	_preview_title.text = str(zone.get("name", "Zona de Elgale"))
	var mobs: Array = zone.get("mobs", [])
	for i in range(_preview_slots.size()):
		var slot: Dictionary = _preview_slots[i]
		var tr: TextureRect = slot["tex"]
		var lbl: Label = slot["lbl"]
		if i < mobs.size() and mobs[i] is Dictionary:
			var m: Dictionary = mobs[i]
			tr.texture = _resolve_mob_texture(int(m.get("mob_id", 0)))
			tr.visible = true
			lbl.text = "Nv.%d  %s" % [int(m.get("level", 1)), str(m.get("name", "Monstro"))]
		else:
			tr.texture = null
			tr.visible = false
			lbl.text = "Área Segura" if (i == 0 and mobs.is_empty()) else ""

	var zpos: Vector2 = zone.get("pos", Vector2(200, 200))
	var px := zpos.x + 20.0
	var py := zpos.y - 20.0
	if px + 324.0 > 790.0:
		px = zpos.x - 332.0
	if py + 302.0 > 590.0:
		py = 590.0 - 302.0
	px = clampf(px, 12.0, 790.0 - 316.0)
	py = clampf(py, 12.0, 590.0 - 296.0)
	_preview_card.position = Vector2(px, py)
	_preview_card.visible = true


func _hide_zone_preview() -> void:
	if _preview_card != null:
		_preview_card.visible = false


func is_open() -> bool:
	return visible


func open_window() -> void:
	visible = true
	_set_mode("regional")
	move_to_front()


func close_window() -> void:
	_hide_zone_preview()
	if visible:
		visible = false
		closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()

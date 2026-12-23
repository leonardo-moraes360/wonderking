extends Control

## Fase 3 — Criação de Personagem (PT-BR) montada 100% sobre o CharacterCreate UI Kit 2× HD
## (Nano Banana 3, coordenadas canônicas de 1_CharacterCreate.dat) + 8 retratos HD sem texto.
## Usa IDs canônicos de classe do WK: 1=Espadachim, 2=Mago, 3=Ladino, 4=Batedor.

const FONT_REGULAR: FontFile = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_BOLD: FontFile = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_DISPLAY: FontFile = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const TEX_STAT_BADGE: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_stat_badge.png")

const TEX_PILL_NORMAL: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_appearance_pill_normal.png")
const TEX_PILL_HOVER: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_appearance_pill_hover.png")
const TEX_PILL_PRESSED: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_appearance_pill_pressed.png")

const TEX_ORB_NORMAL: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_class_orb_normal.png")
const TEX_ORB_HOVER: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_class_orb_hover.png")
const TEX_ORB_PRESSED: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_class_orb_pressed.png")
const TEX_ORB_SELECTED: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_class_orb_selected.png")

const TEX_MALE_NORMAL: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_male_normal.png")
const TEX_MALE_HOVER: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_male_hover.png")
const TEX_MALE_SELECTED: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_male_selected.png")

const TEX_FEMALE_NORMAL: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_female_normal.png")
const TEX_FEMALE_HOVER: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_female_hover.png")
const TEX_FEMALE_SELECTED: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_btn_female_selected.png")

const TEX_BTN_YELLOW_NORMAL: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_normal.png")
const TEX_BTN_YELLOW_HOVER: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_hover.png")
const TEX_BTN_YELLOW_PRESSED: Texture2D = preload("res://assets/ui/login/kit/login_btn_yellow_pressed.png")

const PORTRAITS_HD := {
	1: {
		1: preload("res://assets/ui/charcreate/portraits/portrait_swordsman_m.png"),
		2: preload("res://assets/ui/charcreate/portraits/portrait_swordsman_f.png"),
	},
	2: {
		1: preload("res://assets/ui/charcreate/portraits/portrait_mage_m.png"),
		2: preload("res://assets/ui/charcreate/portraits/portrait_mage_f.png"),
	},
	3: {
		1: preload("res://assets/ui/charcreate/portraits/portrait_thief_m.png"),
		2: preload("res://assets/ui/charcreate/portraits/portrait_thief_f.png"),
	},
	4: {
		1: preload("res://assets/ui/charcreate/portraits/portrait_scout_m.png"),
		2: preload("res://assets/ui/charcreate/portraits/portrait_scout_f.png"),
	},
}

const TEX_GENDER_WM_MALE: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_gender_wm_male.png")
const TEX_GENDER_WM_FEMALE: Texture2D = preload("res://assets/ui/charcreate/kit/charcreate_gender_wm_female.png")

const JOB_MEDALLIONS := {
	1: [
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_0.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_1.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_2.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_3.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_4.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c1_5.png"),
	],
	2: [
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_0.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_1.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_2.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_3.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_4.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c2_5.png"),
	],
	3: [
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_0.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_1.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_2.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_3.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_4.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c3_5.png"),
	],
	4: [
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_0.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_1.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_2.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_3.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_4.png"),
		preload("res://assets/ui/charcreate/kit/medallions/medallion_c4_5.png"),
	],
}

# Rótulos curtos PT-BR dos 6 medalhões (2 colunas x 3 linhas — 1_UIsource_137)
const MEDALLION_LABELS_PTBR := {
	1: ["Guerreiro", "Cavaleiro", "Berserker", "Paladino", "Juggernaut", "Templário"],
	2: ["Sacerdote", "Feiticeiro", "Sancto", "Bruxo", "Exorcista", "Necromante"],
	3: ["Renegado", "Ninja", "Velhaco", "Assassino", "Saqueador", "Perseguidor"],
	4: ["Pistoleiro", "Arqueiro", "Atirador", "Patrulheiro", "F. Atirador", "Guardião"],
}

const CLASS_ORDER := [1, 2, 3, 4] # 1=Espadachim, 2=Mago, 3=Ladino, 4=Batedor

# Coordenadas canônicas dos 6 selos de atributo dentro de ClassCard (424×422) — charcreate_layout.json
const STAT_BADGES_LAYOUT := [
	{"key": "str", "abbr": "FOR", "name_ptbr": "Força", "pos": Vector2(25, 335)},
	{"key": "dex", "abbr": "AGI", "name_ptbr": "Agilidade", "pos": Vector2(88, 335)},
	{"key": "int", "abbr": "INT", "name_ptbr": "Inteligência", "pos": Vector2(151, 335)},
	{"key": "luck", "abbr": "SOR", "name_ptbr": "Sorte", "pos": Vector2(214, 335)},
	{"key": "vit", "abbr": "VIT", "name_ptbr": "Vitalidade", "pos": Vector2(277, 335)},
	{"key": "wis", "abbr": "ESP", "name_ptbr": "Espírito", "pos": Vector2(340, 335)},
]
const STAT_BADGE_SIZE := Vector2(60, 62)

# Coordenadas canônicas das 4 pílulas de aparência (1_CharacterCreate.dat — Hair, Eyes, Shirt, Pants)
const APPEARANCE_LAYOUT := [
	{"part": "hair", "label": "Cabelo", "pos": Vector2(324, 418)},
	{"part": "face", "label": "Olhos", "pos": Vector2(324, 447)},
	{"part": "shirt", "label": "Camisa", "pos": Vector2(324, 476)},
	{"part": "bottom", "label": "Calça", "pos": Vector2(324, 505)},
]
const APPEARANCE_SIZE := Vector2(147, 23)

# Coordenadas canônicas dos 4 orbes dourados de classe (1_CharacterCreate.dat)
const CLASS_ORB_LAYOUT := [
	{"class_id": 1, "shortcut": "1", "pos": Vector2(307, 545)},
	{"class_id": 2, "shortcut": "2", "pos": Vector2(410, 545)},
	{"class_id": 3, "shortcut": "3", "pos": Vector2(513, 545)},
	{"class_id": 4, "shortcut": "4", "pos": Vector2(616, 545)},
]
const CLASS_ORB_SIZE := Vector2(99, 99)

# Fallback PT-BR canônico alinhado com shared/data/charcreate_layout.json
const CLASS_FALLBACKS := {
	1: {
		"name_ptbr": "Espadachim",
		"quote_ptbr": "“Você nunca vai passar por mim!”",
		"description_ptbr": "A segurança dos companheiros vem acima de tudo quando o Espadachim luta na linha de frente. Avança para o combate corpo a corpo com convicção e vontade de ferro, focado em Vitalidade e Força. Pode evoluir para Guerreiro (armas de duas mãos) ou Cavaleiro (defensor implacável).",
		"canonical_server_stats": {"str": 13, "dex": 9, "int": 3, "vit": 17, "luck": 5, "wis": 5},
		"base_hp": 117,
		"base_mp": 25,
		"primary_focus": "VIT / FOR",
		"primary_keys": ["str", "vit"],
		"job_paths_ptbr": [
			["Guerreiro", "Berserker", "Juggernaut"],
			["Cavaleiro", "Paladino", "Cavaleiro Templário"],
		],
	},
	2: {
		"name_ptbr": "Mago",
		"quote_ptbr": "“Somos os dominadores onipotentes do mana.”",
		"description_ptbr": "Subestimar a retaguarda é um erro fatal quando há um Mago presente. Focados em Inteligência e Espírito, conjuram feitiços elementais de área e magias de suporte que desafiam a lógica comum. Pode evoluir para Feiticeiro ou Sacerdote.",
		"canonical_server_stats": {"str": 6, "dex": 6, "int": 14, "vit": 15, "luck": 3, "wis": 11},
		"base_hp": 64,
		"base_mp": 55,
		"primary_focus": "INT / ESP",
		"primary_keys": ["int", "wis"],
		"job_paths_ptbr": [
			["Sacerdote", "Sancto", "Exorcista"],
			["Feiticeiro", "Bruxo", "Necromante"],
		],
	},
	3: {
		"name_ptbr": "Ladino",
		"quote_ptbr": "“Golpe devastador! Não há defesa melhor que o ataque.”",
		"description_ptbr": "Sem hesitar diante do perigo, o Ladino concentra toda a energia em derrubar o inimigo rapidamente. Focado em Sorte e Agilidade, confia em esquivas precisas e altíssima taxa de golpes críticos. Pode evoluir para Renegado (adagas gêmeas) ou Assassino (mestre das estrelas ninja).",
		"canonical_server_stats": {"str": 7, "dex": 11, "int": 5, "vit": 15, "luck": 9, "wis": 6},
		"base_hp": 84,
		"base_mp": 39,
		"primary_focus": "AGI / SOR",
		"primary_keys": ["dex", "luck"],
		"job_paths_ptbr": [
			["Renegado", "Velhaco", "Saqueador"],
			["Assassino", "Ninja", "Perseguidor"],
		],
	},
	4: {
		"name_ptbr": "Batedor",
		"quote_ptbr": "“Nossos projéteis são o verdadeiro terror do campo de batalha.”",
		"description_ptbr": "Atirando fora do alcance inimigo, o Batedor aniquila alvos sem sequer ser tocado, combinando armadilhas táticas e instinto de sobrevivência. Focado em Agilidade e Espírito, domina ataques à distância. Pode evoluir para Pistoleiro ou Arqueiro.",
		"canonical_server_stats": {"str": 6, "dex": 13, "int": 8, "vit": 15, "luck": 6, "wis": 7},
		"base_hp": 80,
		"base_mp": 39,
		"primary_focus": "AGI / ESP",
		"primary_keys": ["dex", "wis"],
		"job_paths_ptbr": [
			["Pistoleiro", "Atirador", "Franco-Atirador"],
			["Arqueiro", "Patrulheiro", "Guardião das Feras"],
		],
	},
}

const DOT_IDLE := Color(0.58, 0.74, 0.88, 1.0)
const DOT_CONNECTING := Color(1.0, 0.76, 0.22, 1.0)
const DOT_CONNECTED := Color(0.36, 0.88, 0.48, 1.0)
const DOT_ERROR := Color(1.0, 0.36, 0.32, 1.0)

const AUDIO_ON_COLOR := Color(1.0, 0.86, 0.38, 0.96)
const AUDIO_MUTED_COLOR := Color(0.62, 0.65, 0.72, 0.88)

const ORB_TEXT_NORMAL := Color(0.54, 0.14, 0.0, 1.0)
const ORB_TEXT_SELECTED := Color(0.847, 0.21, 0.0, 1.0)
const ORB_OUTLINE_SELECTED := Color(1.0, 1.0, 1.0, 1.0)

@onready var logo_sprite: Sprite2D = %Logo
@onready var portrait_rect: TextureRect = %PortraitRect
@onready var portrait_class_title: Label = %PortraitClassTitle
@onready var gender_male_btn: TextureButton = %GenderMaleButton
@onready var gender_female_btn: TextureButton = %GenderFemaleButton

@onready var gender_watermark: TextureRect = %GenderWatermark
@onready var class_title_label: Label = %ClassTitleLabel
@onready var medallions_layer: Control = %MedallionsLayer
@onready var class_desc_label: Label = %ClassDescLabel
@onready var stat_badges_layer: Control = %StatBadgesLayer

@onready var name_input: LineEdit = %NameInput
@onready var check_name_button: TextureButton = %CheckNameButton
@onready var preview_avatar: PaperDollAvatar = %PreviewAvatar

@onready var appearance_layer: Control = %AppearanceLayer
@onready var class_orbs_layer: Control = %ClassOrbsLayer
@onready var create_button: TextureButton = %CreateButton
@onready var create_button_label: Label = %CreateButtonLabel
@onready var back_button: TextureButton = %BackButton

@onready var status_dot: ColorRect = %StatusDot
@onready var status_label: Label = %StatusLabel
@onready var sound_toggle_button: Button = %SoundToggleButton

@onready var modal_overlay: ColorRect = %ModalOverlay
@onready var modal_dialog: Control = %ModalDialog
@onready var modal_title_label: Label = %ModalTitleLabel
@onready var modal_close_button: TextureButton = %ModalCloseButton
@onready var modal_body_label: RichTextLabel = %ModalBodyLabel
@onready var modal_buttons_row: HBoxContainer = %ModalButtonsRow

var _class_id: int = 1
var _gender: int = 1 # 1=Masculino, 2=Feminino
var _hair_idx: int = 0
var _face_idx: int = 0
var _shirt_idx: int = 0
var _bottom_idx: int = 0

var _name_verified: bool = false
var _verified_name: String = ""
var _busy: bool = false

var _layout_classes: Dictionary = {} # class_id -> Dictionary from charcreate_layout.json
var _stat_badge_entries: Array[Dictionary] = []
var _medallion_entries: Array[Dictionary] = []
var _appearance_entries: Dictionary = {} # part -> Dictionary
var _class_orb_entries: Dictionary = {} # class_id -> Dictionary
var _name_regex: RegEx = null
var _empty_btn_style: StyleBoxEmpty = null

var _portrait_tween: Tween = null
var _return_focus: Control = null


func _ready() -> void:
	_empty_btn_style = StyleBoxEmpty.new()
	_name_regex = RegEx.new()
	# Alinhado 1:1 com ValidateCharacterName em server/internal/store/store.go (Unicode letters/digits/'_'/'-')
	_name_regex.compile("^[\\p{L}\\p{N}_-]+$")

	# Logo marca-d'água 100% estacionário conforme captura 2010
	logo_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	logo_sprite.modulate = Color(1.0, 1.0, 1.0, 0.35)
	logo_sprite.rotation = 0.0

	AudioManager.play_bgm("login")
	AudioManager.mute_changed.connect(_on_audio_mute_changed)
	sound_toggle_button.pressed.connect(_on_sound_toggle_pressed)
	_refresh_sound_toggle()

	_load_charcreate_layout()

	preview_avatar.set_facing(1)
	preview_avatar.play_anim("stance")

	_build_medallions_grid()
	_build_stat_badges()
	_build_appearance_pills()
	_build_class_orbs()

	gender_male_btn.pressed.connect(func() -> void: _set_gender(1))
	gender_female_btn.pressed.connect(func() -> void: _set_gender(2))

	name_input.text_changed.connect(_on_name_changed)
	name_input.text_submitted.connect(func(_t: String) -> void: _on_check_name_pressed())
	check_name_button.pressed.connect(_on_check_name_pressed)
	create_button.pressed.connect(_on_create_pressed)
	back_button.pressed.connect(_on_back_pressed)
	modal_close_button.pressed.connect(_close_modal)

	NetworkClient.char_check_name_result.connect(_on_check_name_result)
	NetworkClient.char_created.connect(_on_char_created)
	NetworkClient.disconnected.connect(_on_disconnected)
	NetworkClient.connection_error.connect(_on_connection_error)

	_refresh_view(false)
	_refresh_idle_footer()


func _exit_tree() -> void:
	if _portrait_tween != null and _portrait_tween.is_valid():
		_portrait_tween.kill()
	_portrait_tween = null

	if AudioManager.mute_changed.is_connected(_on_audio_mute_changed):
		AudioManager.mute_changed.disconnect(_on_audio_mute_changed)
	if NetworkClient.char_check_name_result.is_connected(_on_check_name_result):
		NetworkClient.char_check_name_result.disconnect(_on_check_name_result)
	if NetworkClient.char_created.is_connected(_on_char_created):
		NetworkClient.char_created.disconnect(_on_char_created)
	if NetworkClient.disconnected.is_connected(_on_disconnected):
		NetworkClient.disconnected.disconnect(_on_disconnected)
	if NetworkClient.connection_error.is_connected(_on_connection_error):
		NetworkClient.connection_error.disconnect(_on_connection_error)


func _unhandled_key_input(event: InputEvent) -> void:
	if not (event is InputEventKey):
		return
	var key_event := event as InputEventKey
	if not key_event.pressed or key_event.echo:
		return

	if modal_overlay.visible:
		if key_event.keycode in [KEY_ESCAPE, KEY_ENTER, KEY_KP_ENTER]:
			_close_modal()
			get_viewport().set_input_as_handled()
		return

	var focused := get_viewport().gui_get_focus_owner()
	var typing_text := (focused is LineEdit) or (focused is TextEdit)

	if key_event.keycode == KEY_ESCAPE:
		if typing_text:
			focused.release_focus()
		else:
			_on_back_pressed()
		get_viewport().set_input_as_handled()
		return

	if typing_text or key_event.ctrl_pressed or key_event.alt_pressed or key_event.meta_pressed:
		return

	match key_event.keycode:
		KEY_M:
			_on_sound_toggle_pressed()
			get_viewport().set_input_as_handled()
		KEY_1, KEY_KP_1:
			_set_class(1)
			get_viewport().set_input_as_handled()
		KEY_2, KEY_KP_2:
			_set_class(2)
			get_viewport().set_input_as_handled()
		KEY_3, KEY_KP_3:
			_set_class(3)
			get_viewport().set_input_as_handled()
		KEY_4, KEY_KP_4:
			_set_class(4)
			get_viewport().set_input_as_handled()


# ==============================================================================
# Carga do Layout Canônico (shared/data/charcreate_layout.json)
# ==============================================================================

func _load_charcreate_layout() -> void:
	_layout_classes.clear()
	var path := GameState.shared_data_dir.path_join("charcreate_layout.json")
	if not FileAccess.file_exists(path):
		return
	var f := FileAccess.open(path, FileAccess.READ)
	if f == null:
		return
	var parsed: Variant = JSON.parse_string(f.get_as_text())
	f.close()
	if not (parsed is Dictionary):
		return
	var classes_var: Variant = parsed.get("classes", [])
	if classes_var is Array:
		for cls in classes_var:
			if cls is Dictionary and cls.has("id"):
				_layout_classes[int(cls["id"])] = cls


func _get_merged_class_data(cid: int) -> Dictionary:
	var fallback: Dictionary = CLASS_FALLBACKS.get(cid, CLASS_FALLBACKS[1])
	var layout_cls: Dictionary = _layout_classes.get(cid, {})
	var gs_cls: Dictionary = GameState.get_class_info(cid)

	var stats: Dictionary = gs_cls.get("base_stats", {})
	if stats.is_empty():
		stats = layout_cls.get("canonical_server_stats", fallback["canonical_server_stats"])

	var name_ptbr := str(layout_cls.get("name_ptbr", GameState.get_class_name_ptbr(cid)))
	if name_ptbr.is_empty():
		name_ptbr = str(fallback["name_ptbr"])

	var quote_ptbr := str(layout_cls.get("quote_ptbr", fallback["quote_ptbr"]))
	var desc_ptbr := str(layout_cls.get("description_ptbr", fallback["description_ptbr"]))
	var job_paths: Array = layout_cls.get("job_paths_ptbr", fallback["job_paths_ptbr"])
	var base_hp := int(gs_cls.get("base_hp", layout_cls.get("base_hp", fallback["base_hp"])))
	var base_mp := int(gs_cls.get("base_mp", layout_cls.get("base_mp", fallback["base_mp"])))

	return {
		"id": cid,
		"name_ptbr": name_ptbr,
		"quote_ptbr": quote_ptbr,
		"description_ptbr": desc_ptbr,
		"stats": stats,
		"base_hp": base_hp,
		"base_mp": base_mp,
		"job_paths_ptbr": job_paths,
		"primary_focus": str(fallback["primary_focus"]),
		"primary_keys": fallback["primary_keys"],
	}


# ==============================================================================
# Construção dos Widgets 2× HD (6 Selos de Atributo, 4 Pílulas, 4 Orbes)
# ==============================================================================

func _apply_empty_button_styles(btn: Button) -> void:
	btn.flat = true
	btn.focus_mode = Control.FOCUS_NONE
	btn.add_theme_stylebox_override("normal", _empty_btn_style)
	btn.add_theme_stylebox_override("hover", _empty_btn_style)
	btn.add_theme_stylebox_override("pressed", _empty_btn_style)
	btn.add_theme_stylebox_override("disabled", _empty_btn_style)
	btn.add_theme_stylebox_override("focus", _empty_btn_style)


func _build_medallions_grid() -> void:
	for child in medallions_layer.get_children():
		child.queue_free()
	_medallion_entries.clear()

	# Grade 2×3 de medalhões circulares de evolução (1_UIsource_137 — captura 2010)
	const COL_XS := [6.0, 78.0]
	const ROW_YS := [4.0, 88.0, 172.0]
	const DISC_SIZE := Vector2(58.0, 58.0)

	for row_i in range(3):
		for col_i in range(2):
			var holder := Control.new()
			holder.name = "Medallion_%d_%d" % [row_i, col_i]
			holder.position = Vector2(COL_XS[col_i], ROW_YS[row_i])
			holder.size = Vector2(68.0, 78.0)
			holder.mouse_filter = Control.MOUSE_FILTER_IGNORE

			var icon := TextureRect.new()
			icon.name = "MedallionIcon"
			icon.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
			icon.position = Vector2(5.0, 0.0)
			icon.size = DISC_SIZE
			icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			icon.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			icon.mouse_filter = Control.MOUSE_FILTER_IGNORE
			holder.add_child(icon)

			var lbl := Label.new()
			lbl.name = "MedallionLabel"
			lbl.position = Vector2(-4.0, 59.0)
			lbl.size = Vector2(76.0, 17.0)
			lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
			lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
			lbl.clip_text = true
			lbl.add_theme_font_override("font", FONT_BOLD)
			lbl.add_theme_font_size_override("font_size", 10)
			lbl.add_theme_color_override("font_color", Color(1.0, 0.85, 0.36, 1.0))
			lbl.add_theme_color_override("font_outline_color", Color(0.42, 0.08, 0.0, 0.92))
			lbl.add_theme_constant_override("outline_size", 2)
			holder.add_child(lbl)

			medallions_layer.add_child(holder)
			_medallion_entries.append({
				"icon": icon,
				"label": lbl,
			})


func _build_stat_badges() -> void:
	for child in stat_badges_layer.get_children():
		child.queue_free()
	_stat_badge_entries.clear()

	for cfg in STAT_BADGES_LAYOUT:
		var holder := Control.new()
		holder.name = "StatBadge_%s" % str(cfg["abbr"])
		holder.position = cfg["pos"]
		holder.size = STAT_BADGE_SIZE
		holder.tooltip_text = str(cfg["name_ptbr"])

		var bg := TextureRect.new()
		bg.name = "BadgeBg"
		bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		bg.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		bg.stretch_mode = TextureRect.STRETCH_SCALE
		bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bg.texture = TEX_STAT_BADGE
		holder.add_child(bg)

		var abbr_lbl := Label.new()
		abbr_lbl.name = "StatAbbr"
		abbr_lbl.position = Vector2(2, 5)
		abbr_lbl.size = Vector2(56, 18)
		abbr_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		abbr_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		abbr_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		abbr_lbl.text = str(cfg["abbr"])
		abbr_lbl.add_theme_font_override("font", FONT_BOLD)
		abbr_lbl.add_theme_font_size_override("font_size", 11)
		abbr_lbl.add_theme_color_override("font_color", Color(0.659, 0.141, 0.0, 1.0))
		abbr_lbl.add_theme_color_override("font_outline_color", Color(1.0, 0.839, 0.471, 0.96))
		abbr_lbl.add_theme_constant_override("outline_size", 2)
		holder.add_child(abbr_lbl)

		var val_lbl := Label.new()
		val_lbl.name = "StatValue"
		val_lbl.position = Vector2(2, 23)
		val_lbl.size = Vector2(56, 32)
		val_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		val_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		val_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		val_lbl.text = "5"
		val_lbl.add_theme_font_override("font", FONT_DISPLAY)
		val_lbl.add_theme_font_size_override("font_size", 20)
		val_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		val_lbl.add_theme_color_override("font_outline_color", Color(0.478, 0.094, 0.0, 1.0))
		val_lbl.add_theme_color_override("font_shadow_color", Color(0.28, 0.04, 0.0, 0.85))
		val_lbl.add_theme_constant_override("outline_size", 3)
		val_lbl.add_theme_constant_override("shadow_offset_y", 1)
		holder.add_child(val_lbl)

		stat_badges_layer.add_child(holder)
		_stat_badge_entries.append({
			"key": str(cfg["key"]),
			"abbr": str(cfg["abbr"]),
			"holder": holder,
			"value_label": val_lbl,
		})


func _build_appearance_pills() -> void:
	for child in appearance_layer.get_children():
		child.queue_free()
	_appearance_entries.clear()

	for cfg in APPEARANCE_LAYOUT:
		var part: String = cfg["part"]
		var holder := Control.new()
		holder.name = "AppearancePill_%s" % part
		holder.position = cfg["pos"]
		holder.size = APPEARANCE_SIZE

		var tex_btn := TextureButton.new()
		tex_btn.name = "PillButton"
		tex_btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		tex_btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		tex_btn.focus_mode = Control.FOCUS_NONE
		tex_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		tex_btn.ignore_texture_size = true
		tex_btn.stretch_mode = TextureButton.STRETCH_SCALE
		tex_btn.texture_normal = TEX_PILL_NORMAL
		tex_btn.texture_hover = TEX_PILL_HOVER
		tex_btn.texture_pressed = TEX_PILL_PRESSED
		tex_btn.tooltip_text = "Clique para alternar %s (botão direito volta)" % str(cfg["label"])

		var captured_part := part
		tex_btn.pressed.connect(func() -> void: _cycle_appearance(captured_part, 1))
		tex_btn.gui_input.connect(func(ev: InputEvent) -> void:
			if ev is InputEventMouseButton:
				var mb := ev as InputEventMouseButton
				if mb.pressed and mb.button_index == MOUSE_BUTTON_RIGHT:
					_cycle_appearance(captured_part, -1)
		)
		holder.add_child(tex_btn)

		var cat_lbl := Label.new()
		cat_lbl.name = "CategoryLabel"
		cat_lbl.position = Vector2(12, 1)
		cat_lbl.size = Vector2(46, 21)
		cat_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		cat_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		cat_lbl.text = str(cfg["label"])
		cat_lbl.add_theme_font_override("font", FONT_BOLD)
		cat_lbl.add_theme_font_size_override("font_size", 10)
		cat_lbl.add_theme_color_override("font_color", Color(0.831, 0.831, 0.831, 1.0))
		cat_lbl.add_theme_color_override("font_outline_color", Color(0.094, 0.094, 0.094, 0.96))
		cat_lbl.add_theme_constant_override("outline_size", 2)
		holder.add_child(cat_lbl)

		var val_lbl := Label.new()
		val_lbl.name = "ValueLabel"
		val_lbl.position = Vector2(56, 1)
		val_lbl.size = Vector2(66, 21)
		val_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		val_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		val_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		val_lbl.clip_text = true
		val_lbl.text = "Estilo 1"
		val_lbl.add_theme_font_override("font", FONT_BOLD)
		val_lbl.add_theme_font_size_override("font_size", 10)
		val_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		val_lbl.add_theme_color_override("font_outline_color", Color(0.094, 0.094, 0.094, 0.96))
		val_lbl.add_theme_constant_override("outline_size", 2)
		holder.add_child(val_lbl)

		appearance_layer.add_child(holder)
		_appearance_entries[part] = {
			"holder": holder,
			"button": tex_btn,
			"category_label": cat_lbl,
			"value_label": val_lbl,
		}


func _build_class_orbs() -> void:
	for child in class_orbs_layer.get_children():
		child.queue_free()
	_class_orb_entries.clear()

	for cfg in CLASS_ORB_LAYOUT:
		var cid: int = cfg["class_id"]
		var cls_name := GameState.get_class_name_ptbr(cid)
		var holder := Control.new()
		holder.name = "ClassOrb_%d" % cid
		holder.position = cfg["pos"]
		holder.size = CLASS_ORB_SIZE

		var bg := TextureRect.new()
		bg.name = "OrbBg"
		bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		bg.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		bg.stretch_mode = TextureRect.STRETCH_SCALE
		bg.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bg.texture = TEX_ORB_NORMAL
		holder.add_child(bg)

		var lbl := Label.new()
		lbl.name = "OrbLabel"
		lbl.position = Vector2(4, 22)
		lbl.size = Vector2(91, 55)
		lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		lbl.text = cls_name
		lbl.add_theme_font_override("font", FONT_DISPLAY)
		lbl.add_theme_font_size_override("font_size", 10 if cls_name.length() >= 9 else 14)
		lbl.add_theme_color_override("font_color", ORB_TEXT_NORMAL)
		lbl.add_theme_constant_override("outline_size", 0)
		holder.add_child(lbl)

		var btn := Button.new()
		btn.name = "HitButton"
		btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		_apply_empty_button_styles(btn)
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		btn.tooltip_text = "%s (tecla %s)" % [cls_name, str(cfg["shortcut"])]

		var captured_cid := cid
		btn.pressed.connect(func() -> void: _set_class(captured_cid))
		btn.mouse_entered.connect(func() -> void: _on_class_orb_state(captured_cid, true, false))
		btn.mouse_exited.connect(func() -> void: _on_class_orb_state(captured_cid, false, false))
		btn.button_down.connect(func() -> void: _on_class_orb_state(captured_cid, true, true))
		btn.button_up.connect(func() -> void: _on_class_orb_state(captured_cid, true, false))
		holder.add_child(btn)

		class_orbs_layer.add_child(holder)
		_class_orb_entries[cid] = {
			"holder": holder,
			"bg": bg,
			"label": lbl,
			"button": btn,
			"hovered": false,
			"pressed": false,
		}


# ==============================================================================
# Atualização Visual (Retrato HD com Tween, Card Vermelho, Orbes, Aparência)
# ==============================================================================

func _set_class(cid: int) -> void:
	if _busy or cid == _class_id or not (cid in CLASS_ORDER):
		return
	AudioManager.play_sfx("ui_click")
	_class_id = cid
	_refresh_view(true)


func _set_gender(g: int) -> void:
	if _busy or g == _gender or not (g in [1, 2]):
		return
	AudioManager.play_sfx("ui_click")
	_gender = g
	_refresh_view(true)


func _cycle_appearance(part: String, delta: int) -> void:
	if _busy:
		return
	AudioManager.play_sfx("ui_click")
	match part:
		"hair":
			_hair_idx = posmod(_hair_idx + delta, 3)
		"face":
			_face_idx = posmod(_face_idx + delta, 3)
		"shirt":
			_shirt_idx = posmod(_shirt_idx + delta, 3)
		"bottom":
			_bottom_idx = posmod(_bottom_idx + delta, 3)
	_refresh_appearance_labels()


func _on_class_orb_state(cid: int, hovered: bool, pressed: bool) -> void:
	if not _class_orb_entries.has(cid):
		return
	var entry: Dictionary = _class_orb_entries[cid]
	entry["hovered"] = hovered
	entry["pressed"] = pressed
	_refresh_single_orb(cid)


func _refresh_single_orb(cid: int) -> void:
	var entry: Dictionary = _class_orb_entries[cid]
	var bg: TextureRect = entry["bg"]
	var lbl: Label = entry["label"]
	var is_selected := (cid == _class_id)
	var is_long := lbl.text.length() >= 9

	# Orbe selecionado: rótulo maior com contorno branco espesso; não selecionado: marrom-avermelhado sem contorno branco (captura 2010)
	if is_selected:
		bg.texture = TEX_ORB_SELECTED
		lbl.add_theme_font_size_override("font_size", 13 if is_long else 19)
		lbl.add_theme_color_override("font_color", ORB_TEXT_SELECTED)
		lbl.add_theme_color_override("font_outline_color", ORB_OUTLINE_SELECTED)
		lbl.add_theme_constant_override("outline_size", 5)
	elif bool(entry["pressed"]):
		bg.texture = TEX_ORB_PRESSED
		lbl.add_theme_font_size_override("font_size", 10 if is_long else 14)
		lbl.add_theme_color_override("font_color", ORB_TEXT_NORMAL)
		lbl.add_theme_constant_override("outline_size", 0)
	elif bool(entry["hovered"]):
		bg.texture = TEX_ORB_HOVER
		lbl.add_theme_font_size_override("font_size", 11 if is_long else 15)
		lbl.add_theme_color_override("font_color", ORB_TEXT_SELECTED)
		lbl.add_theme_constant_override("outline_size", 0)
	else:
		bg.texture = TEX_ORB_NORMAL
		lbl.add_theme_font_size_override("font_size", 10 if is_long else 14)
		lbl.add_theme_color_override("font_color", ORB_TEXT_NORMAL)
		lbl.add_theme_constant_override("outline_size", 0)


func _refresh_gender_buttons() -> void:
	if _gender == 1:
		gender_male_btn.texture_normal = TEX_MALE_SELECTED
		gender_male_btn.texture_hover = TEX_MALE_SELECTED
		gender_male_btn.texture_pressed = TEX_MALE_SELECTED
		gender_female_btn.texture_normal = TEX_FEMALE_NORMAL
		gender_female_btn.texture_hover = TEX_FEMALE_HOVER
		gender_female_btn.texture_pressed = TEX_FEMALE_SELECTED
	else:
		gender_male_btn.texture_normal = TEX_MALE_NORMAL
		gender_male_btn.texture_hover = TEX_MALE_HOVER
		gender_male_btn.texture_pressed = TEX_MALE_SELECTED
		gender_female_btn.texture_normal = TEX_FEMALE_SELECTED
		gender_female_btn.texture_hover = TEX_FEMALE_SELECTED
		gender_female_btn.texture_pressed = TEX_FEMALE_SELECTED


func _update_portrait(animate: bool) -> void:
	var class_portraits: Dictionary = PORTRAITS_HD.get(_class_id, PORTRAITS_HD[1])
	var target_tex: Texture2D = class_portraits.get(_gender, class_portraits[1])
	portrait_rect.texture = target_tex

	if _portrait_tween != null and _portrait_tween.is_valid():
		_portrait_tween.kill()
		_portrait_tween = null

	if not animate:
		portrait_rect.position = Vector2.ZERO
		portrait_rect.modulate = Color(1.0, 1.0, 1.0, 1.0)
		return

	portrait_rect.position = Vector2(-10.0, 4.0)
	portrait_rect.modulate = Color(1.0, 1.0, 1.0, 0.0)
	_portrait_tween = create_tween()
	_portrait_tween.bind_node(self)
	_portrait_tween.set_parallel(true)
	_portrait_tween.tween_property(portrait_rect, "position", Vector2.ZERO, 0.18).set_trans(Tween.TRANS_CUBIC).set_ease(Tween.EASE_OUT)
	_portrait_tween.tween_property(portrait_rect, "modulate:a", 1.0, 0.18).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)


func _refresh_view(animate_portrait: bool = false) -> void:
	var cls := _get_merged_class_data(_class_id)
	var cls_name := str(cls["name_ptbr"])

	for cid in _class_orb_entries:
		_refresh_single_orb(int(cid))

	_refresh_gender_buttons()
	_update_portrait(animate_portrait)

	class_title_label.text = cls_name
	portrait_class_title.text = cls_name.to_upper()
	gender_watermark.texture = TEX_GENDER_WM_MALE if _gender == 1 else TEX_GENDER_WM_FEMALE

	var quote_txt := str(cls["quote_ptbr"]).strip_edges()
	var desc_txt := str(cls["description_ptbr"]).strip_edges()
	class_desc_label.text = "%s\n\n%s" % [quote_txt, desc_txt] if not quote_txt.is_empty() else desc_txt

	# Atualiza grade 2×3 de medalhões de evolução da classe selecionada
	var med_texs: Array = JOB_MEDALLIONS.get(_class_id, JOB_MEDALLIONS[1])
	var med_names: Array = MEDALLION_LABELS_PTBR.get(_class_id, MEDALLION_LABELS_PTBR[1])
	for i in range(_medallion_entries.size()):
		var m_entry: Dictionary = _medallion_entries[i]
		if i < med_texs.size():
			(m_entry["icon"] as TextureRect).texture = med_texs[i]
		if i < med_names.size():
			(m_entry["label"] as Label).text = str(med_names[i])

	var stats: Dictionary = cls.get("stats", {})
	for badge in _stat_badge_entries:
		var sk: String = badge["key"]
		var val_lbl: Label = badge["value_label"]
		var val := int(stats.get(sk, 5))
		val_lbl.text = str(val)
		# Números em branco uniforme em todos os 6 selos (captura 2010)
		val_lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))

	_refresh_appearance_labels()
	if not _busy:
		_refresh_idle_footer()


func _refresh_appearance_labels() -> void:
	var shirt_names := ["Branca", "Cinza", "Oliva"] if _gender == 1 else ["Branca", "Amarela", "Lilás"]
	var bottom_names := ["Oliva", "Marrom", "Azul"] if _gender == 1 else ["Vermelha", "Âmbar", "Violeta"]

	if _appearance_entries.has("hair"):
		(_appearance_entries["hair"]["value_label"] as Label).text = "Cabelo %d" % (_hair_idx + 1)
	if _appearance_entries.has("face"):
		(_appearance_entries["face"]["value_label"] as Label).text = "Olhos %d" % (_face_idx + 1)
	if _appearance_entries.has("shirt"):
		(_appearance_entries["shirt"]["value_label"] as Label).text = shirt_names[_shirt_idx]
	if _appearance_entries.has("bottom"):
		(_appearance_entries["bottom"]["category_label"] as Label).text = "Calça" if _gender == 1 else "Saia"
		(_appearance_entries["bottom"]["value_label"] as Label).text = bottom_names[_bottom_idx]

	# Atualiza o paper-doll pixel art em pose ociosa "stance" (captura 2010)
	preview_avatar.configure({
		"class_id": _class_id,
		"gender": _gender,
		"hair_index": _hair_idx,
		"face_index": _face_idx,
		"shirt_index": _shirt_idx,
		"bottom_index": _bottom_idx,
	})
	preview_avatar.set_facing(1)
	preview_avatar.play_anim("stance")


# ==============================================================================
# Validação de Nome & Fluxo de Protocolo (char.check_name / char.create)
# ==============================================================================

func _validate_name_locally(raw_name: String) -> Dictionary:
	var n := raw_name.strip_edges()
	if n != raw_name:
		return {"ok": false, "message": "Remova espaços no início ou fim do nome."}
	if n.length() < 2 or n.length() > 16:
		return {"ok": false, "message": "Use entre 2 e 16 caracteres."}
	if _name_regex != null and _name_regex.search(n) == null:
		return {"ok": false, "message": "Use apenas letras, números, '_' ou '-'."}
	return {"ok": true, "name": n}


func _on_name_changed(new_text: String) -> void:
	var trimmed := new_text.strip_edges()
	if trimmed.is_empty():
		_name_verified = false
		_verified_name = ""
		_refresh_idle_footer()
	elif trimmed != _verified_name:
		_name_verified = false


func _on_check_name_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_click")

	var check := _validate_name_locally(name_input.text)
	if not bool(check["ok"]):
		_name_verified = false
		_verified_name = ""
		var err_msg := str(check["message"])
		_set_footer_status(err_msg, DOT_ERROR)
		_open_message_modal(err_msg, name_input)
		return

	var clean_name := str(check["name"])
	if NetworkClient.is_ws_connected():
		_set_footer_status("Verificando nome '%s'..." % clean_name, DOT_CONNECTING)
		NetworkClient.send_char_check_name(clean_name)
	else:
		# Validação local limpa quando rodando offline/preview
		_name_verified = true
		_verified_name = clean_name
		_set_footer_status("Nome '%s' disponível (modo offline)" % clean_name, DOT_CONNECTED)
		_open_message_modal("Este nome está disponível.", name_input)


func _on_check_name_result(payload: Dictionary) -> void:
	var avail := bool(payload.get("available", false))
	var msg := str(payload.get("message", "Este nome está disponível." if avail else "Este nome já está em uso."))
	_name_verified = avail
	_verified_name = str(payload.get("name", "")) if avail else ""
	_set_footer_status(msg, DOT_CONNECTED if avail else DOT_ERROR)
	_open_message_modal(msg, name_input)


func _set_busy(busy: bool) -> void:
	_busy = busy
	create_button.disabled = busy
	check_name_button.disabled = busy
	back_button.disabled = busy
	gender_male_btn.disabled = busy
	gender_female_btn.disabled = busy
	name_input.editable = not busy
	create_button.modulate = Color(0.68, 0.68, 0.75, 0.88) if busy else Color(1.0, 1.0, 1.0, 1.0)
	create_button_label.text = "..." if busy else "Criar"


func _on_create_pressed() -> void:
	if _busy or modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_click")

	var check := _validate_name_locally(name_input.text)
	if not bool(check["ok"]):
		var err_msg := str(check["message"])
		_set_footer_status(err_msg, DOT_ERROR)
		_open_message_modal(err_msg, name_input)
		return

	var clean_name := str(check["name"])
	if not NetworkClient.is_ws_connected():
		_open_message_modal("Sem conexão ativa com o servidor para criar o personagem.", name_input)
		return

	_set_busy(true)
	_set_footer_status("Criando '%s'..." % clean_name, DOT_CONNECTING)
	NetworkClient.send_char_create(
		GameState.pending_create_slot,
		clean_name,
		_class_id,
		_gender,
		_hair_idx,
		_face_idx,
		_shirt_idx,
		_bottom_idx
	)


func _on_char_created(payload: Dictionary) -> void:
	_set_busy(false)
	if bool(payload.get("ok", false)):
		_set_footer_status("Personagem criado! Retornando aos slots...", DOT_CONNECTED)
		SceneRouter.go_to("char_select")
	else:
		var err_msg := str(payload.get("error", "Não foi possível criar o personagem."))
		_set_footer_status("Falha na criação", DOT_ERROR)
		_open_message_modal(err_msg, name_input)


func _on_back_pressed() -> void:
	if _busy:
		return
	AudioManager.play_sfx("ui_click")
	SceneRouter.go_to("char_select")


func _on_disconnected(_reason: String) -> void:
	_set_busy(false)
	SceneRouter.go_to("login")


func _on_connection_error(message: String) -> void:
	_set_busy(false)
	_set_footer_status("Erro de conexão", DOT_ERROR)
	_open_message_modal(message, name_input)


# ==============================================================================
# Rodapé de Status & Controle de Áudio (alinhado com Login / Canal)
# ==============================================================================

func _set_footer_status(msg: String, dot_color: Color) -> void:
	status_dot.color = dot_color
	status_label.text = msg


func _refresh_idle_footer() -> void:
	var cls_name := GameState.get_class_name_ptbr(_class_id)
	var gender_txt := "Masculino" if _gender == 1 else "Feminino"
	var slot_num := GameState.pending_create_slot + 1
	_set_footer_status(
		"Slot %d • %s (%s) — Teclas 1-4 mudam a classe" % [slot_num, cls_name, gender_txt],
		DOT_CONNECTED if NetworkClient.is_ws_connected() else DOT_IDLE
	)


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
# Modal 2× HD (login_popup_dialog.png + login_btn_yellow + login_btn_close)
# ==============================================================================

func _clear_modal_buttons() -> void:
	for child in modal_buttons_row.get_children():
		child.queue_free()


func _add_modal_yellow_button(label_text: String, on_pressed: Callable, btn_size: Vector2 = Vector2(92, 36)) -> TextureButton:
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
	lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	lbl.theme_type_variation = &"LoginYellowBtnLabel"
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	lbl.text = label_text
	btn.add_child(lbl)

	modal_buttons_row.add_child(btn)
	return btn


func _open_message_modal(message: String, focus_target: Control = null) -> void:
	_return_focus = focus_target
	modal_dialog.custom_minimum_size = Vector2(360, 196)
	modal_title_label.text = "MENSAGEM"
	modal_body_label.text = "[center][color=#FFFFFF]%s[/color][/center]" % message
	_clear_modal_buttons()
	_add_modal_yellow_button("OK", _close_modal, Vector2(92, 36))
	modal_overlay.visible = true
	AudioManager.play_sfx("ui_popup_open")


func _close_modal() -> void:
	if not modal_overlay.visible:
		return
	AudioManager.play_sfx("ui_popup_close")
	modal_overlay.visible = false
	if _return_focus != null and is_instance_valid(_return_focus):
		_return_focus.grab_focus()
	_return_focus = null

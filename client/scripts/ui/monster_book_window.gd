class_name MonsterBookWindow
extends Control

## Janela do Livro de Monstros (Bestiário clássico Wonder King 2× HD, PT-BR, 100% anti-P2W).
## Tecla B / botão no HUD. Exibe grade paginada (6/página), filtros por região/descobertos/cartas,
## busca rápida, silhuetas "???" para monstros não descobertos, arte real das cartas (cardpic_*),
## lore PT-BR, stats, bônus passivos de coleção e transformação via `monsterbook.transform`.

signal closed
signal transform_requested(mob_id: int)

const FONT_UI_REGULAR: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_DISPLAY_BOLD: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const TEX_BOOK_FRAME: Texture2D = preload("res://assets/ui/monsterbook/mb_book_frame.png")
const TEX_PORTRAIT_FRAME: Texture2D = preload("res://assets/ui/monsterbook/mb_portrait_frame.png")
const TEX_SLOT_LOCKED: Texture2D = preload("res://assets/ui/monsterbook/mb_card_slot_locked.png")
const TEX_SLOT_UNLOCKED: Texture2D = preload("res://assets/ui/monsterbook/mb_card_slot_unlocked.png")
const TEX_SLOT_SELECTED: Texture2D = preload("res://assets/ui/monsterbook/mb_card_slot_selected.png")
const TEX_UNKNOWN_CARD: Texture2D = preload("res://assets/ui/monsterbook/cards/card_unknown_silhouette.png")

const TEX_CLOSE_NORMAL: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_close_normal.png")
const TEX_CLOSE_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_close_hover.png")
const TEX_CLOSE_PRESSED: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_close_pressed.png")

const TEX_NAV_FIRST: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_first.png")
const TEX_NAV_FIRST_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_first_hover.png")
const TEX_NAV_PREV: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_prev.png")
const TEX_NAV_PREV_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_prev_hover.png")
const TEX_NAV_NEXT: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_next.png")
const TEX_NAV_NEXT_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_next_hover.png")
const TEX_NAV_LAST: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_last.png")
const TEX_NAV_LAST_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_nav_last_hover.png")

const TEX_ACTION_NORMAL: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_action_normal.png")
const TEX_ACTION_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_action_hover.png")
const TEX_ACTION_PRESSED: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_action_pressed.png")
const TEX_ACTION_DISABLED: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_action_disabled.png")

const TEX_REVERT_NORMAL: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_revert_normal.png")
const TEX_REVERT_HOVER: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_revert_hover.png")
const TEX_REVERT_PRESSED: Texture2D = preload("res://assets/ui/monsterbook/mb_btn_revert_pressed.png")

const ITEMS_PER_PAGE := 6
const WINDOW_SIZE := Vector2(860.0, 590.0)

# Filtros disponíveis (estritamente anti-P2W: sem aba Cash).
const FILTER_ALL := "all"
const FILTER_UNLOCKED := "unlocked"
const FILTER_CARDS := "cards"

var _catalog_entries: Array[Dictionary] = []
var _catalog_by_id: Dictionary = {} # mob_id (int) -> Dictionary
var _regions: Array[String] = []
var _tex_cache: Dictionary = {} # res_path (String) -> Texture2D

var _filtered_entries: Array[Dictionary] = []
var _current_filter: String = FILTER_ALL
var _selected_region: String = ""
var _search_query: String = ""
var _current_page: int = 0
var _selected_mob_id: int = 0

var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO

# Referências UI criadas programaticamente para layout determinístico e zero conflito de .tscn
var _book_root: Control = null
var _drag_header: Control = null
var _title_label: Label = null
var _progress_badge: Label = null
var _active_transform_label: Label = null
var _close_btn: TextureButton = null

var _filter_btn_all: Button = null
var _filter_btn_unlocked: Button = null
var _filter_btn_cards: Button = null
var _region_option: OptionButton = null
var _search_input: LineEdit = null

var _grid_slots: Array[Dictionary] = []
var _page_label: Label = null
var _btn_first: TextureButton = null
var _btn_prev: TextureButton = null
var _btn_next: TextureButton = null
var _btn_last: TextureButton = null
var _bonus_panel: PanelContainer = null
var _bonus_rank_label: Label = null
var _bonus_stats_label: Label = null

var _detail_name_label: Label = null
var _detail_region_label: Label = null
var _detail_portrait_tex: TextureRect = null
var _detail_unknown_mark: Label = null
var _detail_active_badge: Label = null
var _detail_pieces_row: HBoxContainer = null
var _detail_cards_count_label: Label = null
var _detail_piece_nodes: Array[Dictionary] = []
var _detail_stats_label: Label = null
var _detail_progress_label: Label = null
var _detail_lore_label: RichTextLabel = null
var _detail_bonus_label: Label = null
var _btn_transform: TextureButton = null
var _btn_transform_label: Label = null
var _btn_revert: TextureButton = null
var _btn_revert_label: Label = null

var _style_filter_active: StyleBoxFlat = null
var _style_filter_inactive: StyleBoxFlat = null
var _style_input: StyleBoxFlat = null
var _style_box_light: StyleBoxFlat = null
var _style_box_dark: StyleBoxFlat = null
var _style_card_collected: StyleBoxFlat = null
var _style_card_missing: StyleBoxFlat = null


func _ready() -> void:
	name = "MonsterBookWindow"
	custom_minimum_size = WINDOW_SIZE
	size = WINDOW_SIZE
	position = Vector2(82.0, 56.0)
	visible = false
	mouse_filter = Control.MOUSE_FILTER_STOP
	texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR

	_init_styles()
	_load_catalog()
	_build_ui()
	_connect_signals()
	var gs_inv := _get_game_state()
	if gs_inv != null and gs_inv.has_signal("inventory_updated"):
		if not gs_inv.inventory_updated.is_connected(refresh_from_state):
			gs_inv.inventory_updated.connect(refresh_from_state)
	_apply_filters()
	refresh_from_state()


func _exit_tree() -> void:
	var gs := _get_game_state()
	if gs != null and gs.has_signal("monsterbook_updated"):
		if gs.monsterbook_updated.is_connected(_on_monsterbook_updated):
			gs.monsterbook_updated.disconnect(_on_monsterbook_updated)
	if gs != null and gs.has_signal("inventory_updated"):
		if gs.inventory_updated.is_connected(refresh_from_state):
			gs.inventory_updated.disconnect(refresh_from_state)
	var nc := _get_network_client()
	if nc != null and nc.has_signal("monsterbook_state"):
		if nc.monsterbook_state.is_connected(_on_network_monsterbook_state):
			nc.monsterbook_state.disconnect(_on_network_monsterbook_state)


func _unhandled_input(event: InputEvent) -> void:
	if not visible:
		return
	if event is InputEventKey and event.pressed and not event.echo:
		if event.keycode == KEY_ESCAPE:
			close_window()
			get_viewport().set_input_as_handled()


# ==============================================================================
# API Pública (Contrato @integrator)
# ==============================================================================

func open_window() -> void:
	if not visible:
		visible = true
		_play_sfx("ui_popup_open")
	_clamp_to_viewport()
	if _catalog_entries.is_empty():
		_load_catalog()
		_rebuild_region_options()
		_apply_filters()
	refresh_from_state()
	var nc := _get_network_client()
	if nc != null and nc.has_method("send_monsterbook_list"):
		if not nc.has_method("is_ws_connected") or nc.is_ws_connected():
			nc.send_monsterbook_list()


func close_window() -> void:
	if not visible:
		return
	visible = false
	_dragging = false
	if _search_input != null and _search_input.has_focus():
		_search_input.release_focus()
	_play_sfx("ui_popup_close")
	closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()


func is_open() -> bool:
	return visible


func refresh_from_state() -> void:
	if _book_root == null:
		return
	var unlocked_map := _get_unlocked_map()
	var active_mob_id := _get_transformed_mob_id()

	# Cabeçalho: contagem descobertos + status de transformação ativa
	var total := _catalog_entries.size()
	var unlocked_known := 0
	for entry in _catalog_entries:
		if unlocked_map.has(int(entry.get("mob_id", 0))):
			unlocked_known += 1
	if unlocked_map.size() > unlocked_known:
		unlocked_known = unlocked_map.size()
	_progress_badge.text = "Descobertos: %d / %d" % [unlocked_known, maxi(total, unlocked_known)]

	if active_mob_id > 0:
		var mob_name := _get_mob_display_name(active_mob_id)
		_active_transform_label.text = "Forma ativa: %s" % mob_name
		_active_transform_label.visible = true
	else:
		_active_transform_label.visible = false

	_apply_filters(false)
	_render_grid_page()
	_render_passive_bonuses(unlocked_map)
	_render_detail_panel()


# ==============================================================================
# Carregamento de Catálogo (GameState + fallback JSON direto)
# ==============================================================================

func _load_catalog() -> void:
	_catalog_entries.clear()
	_catalog_by_id.clear()
	_regions.clear()

	var raw_list: Array = []
	var gs := _get_game_state()
	if gs != null and "monsterbook_catalog" in gs and gs.monsterbook_catalog is Dictionary and not gs.monsterbook_catalog.is_empty():
		for k in gs.monsterbook_catalog:
			var item: Variant = gs.monsterbook_catalog[k]
			if item is Dictionary and item.has("mob_id"):
				raw_list.append(item)

	if raw_list.is_empty():
		var fallback_paths: Array[String] = []
		if gs != null and "shared_data_dir" in gs and not str(gs.shared_data_dir).is_empty():
			fallback_paths.append(str(gs.shared_data_dir).path_join("monsterbook_catalog.json"))
		var proj_root := ProjectSettings.globalize_path("res://").rstrip("/")
		fallback_paths.append(proj_root.get_base_dir().path_join("shared/data/monsterbook_catalog.json"))
		for p in fallback_paths:
			var cleaned := p.simplify_path()
			if FileAccess.file_exists(cleaned):
				var f := FileAccess.open(cleaned, FileAccess.READ)
				if f != null:
					var parsed: Variant = JSON.parse_string(f.get_as_text())
					f.close()
					if parsed is Dictionary:
						var arr: Variant = parsed.get("monsters", [])
						if arr is Array:
							raw_list = arr
							break

	# Anti-P2W: filtra qualquer carta cash caso exista e ordena por nível + mob_id
	for entry in raw_list:
		if not (entry is Dictionary):
			continue
		if bool(entry.get("is_cash_card", false)):
			continue
		var mid := int(entry.get("mob_id", 0))
		if mid <= 0:
			continue
		_catalog_entries.append(entry)
		_catalog_by_id[mid] = entry
		var reg := str(entry.get("region_ptbr", "Elgale"))
		if not reg.is_empty() and not _regions.has(reg):
			_regions.append(reg)

	_catalog_entries.sort_custom(func(a: Dictionary, b: Dictionary) -> bool:
		var la := int(a.get("level", 1))
		var lb := int(b.get("level", 1))
		if la != lb:
			return la < lb
		return int(a.get("mob_id", 0)) < int(b.get("mob_id", 0))
	)

	if _selected_mob_id == 0 and not _catalog_entries.is_empty():
		_selected_mob_id = int(_catalog_entries[0].get("mob_id", 0))


# ==============================================================================
# Construção Visual (Estilo Livro Aberto Clássico 2× HD, PT-BR)
# ==============================================================================

func _init_styles() -> void:
	_style_filter_active = StyleBoxFlat.new()
	_style_filter_active.bg_color = Color(0.95, 0.62, 0.12, 1.0)
	_style_filter_active.border_color = Color(0.36, 0.16, 0.04, 1.0)
	_style_filter_active.set_border_width_all(2)
	_style_filter_active.set_corner_radius_all(8)
	_style_filter_active.content_margin_left = 10
	_style_filter_active.content_margin_right = 10
	_style_filter_active.content_margin_top = 3
	_style_filter_active.content_margin_bottom = 3

	_style_filter_inactive = StyleBoxFlat.new()
	_style_filter_inactive.bg_color = Color(0.24, 0.29, 0.44, 0.94)
	_style_filter_inactive.border_color = Color(0.14, 0.18, 0.30, 1.0)
	_style_filter_inactive.set_border_width_all(1)
	_style_filter_inactive.set_corner_radius_all(8)
	_style_filter_inactive.content_margin_left = 10
	_style_filter_inactive.content_margin_right = 10
	_style_filter_inactive.content_margin_top = 3
	_style_filter_inactive.content_margin_bottom = 3

	_style_input = StyleBoxFlat.new()
	_style_input.bg_color = Color(1.0, 0.99, 0.96, 1.0)
	_style_input.border_color = Color(0.58, 0.46, 0.32, 0.92)
	_style_input.set_border_width_all(2)
	_style_input.set_corner_radius_all(7)
	_style_input.content_margin_left = 8
	_style_input.content_margin_right = 8
	_style_input.content_margin_top = 2
	_style_input.content_margin_bottom = 2

	_style_box_light = StyleBoxFlat.new()
	_style_box_light.bg_color = Color(0.93, 0.90, 0.82, 0.95)
	_style_box_light.border_color = Color(0.68, 0.56, 0.40, 0.85)
	_style_box_light.set_border_width_all(1)
	_style_box_light.set_corner_radius_all(8)
	_style_box_light.content_margin_left = 8
	_style_box_light.content_margin_right = 8
	_style_box_light.content_margin_top = 5
	_style_box_light.content_margin_bottom = 5

	_style_box_dark = StyleBoxFlat.new()
	_style_box_dark.bg_color = Color(0.16, 0.20, 0.34, 0.95)
	_style_box_dark.border_color = Color(0.86, 0.68, 0.28, 0.90)
	_style_box_dark.set_border_width_all(1)
	_style_box_dark.set_corner_radius_all(8)
	_style_box_dark.content_margin_left = 8
	_style_box_dark.content_margin_right = 8
	_style_box_dark.content_margin_top = 4
	_style_box_dark.content_margin_bottom = 4

	_style_card_collected = StyleBoxFlat.new()
	_style_card_collected.bg_color = Color(0.99, 0.94, 0.78, 0.98)
	_style_card_collected.border_color = Color(0.90, 0.66, 0.14, 1.0)
	_style_card_collected.set_border_width_all(2)
	_style_card_collected.set_corner_radius_all(6)
	_style_card_collected.content_margin_left = 4
	_style_card_collected.content_margin_right = 5
	_style_card_collected.content_margin_top = 2
	_style_card_collected.content_margin_bottom = 2

	_style_card_missing = StyleBoxFlat.new()
	_style_card_missing.bg_color = Color(0.82, 0.80, 0.76, 0.72)
	_style_card_missing.border_color = Color(0.56, 0.54, 0.50, 0.75)
	_style_card_missing.set_border_width_all(1)
	_style_card_missing.set_corner_radius_all(6)
	_style_card_missing.content_margin_left = 4
	_style_card_missing.content_margin_right = 5
	_style_card_missing.content_margin_top = 2
	_style_card_missing.content_margin_bottom = 2


func _build_ui() -> void:
	_book_root = Control.new()
	_book_root.name = "BookRoot"
	_book_root.set_anchors_preset(Control.PRESET_FULL_RECT)
	_book_root.mouse_filter = Control.MOUSE_FILTER_PASS
	add_child(_book_root)

	# Fundo do livro espiral 2× HD
	var bg := TextureRect.new()
	bg.name = "BookFrameBg"
	bg.texture = TEX_BOOK_FRAME
	bg.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	bg.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	bg.stretch_mode = TextureRect.STRETCH_SCALE
	bg.set_anchors_preset(Control.PRESET_FULL_RECT)
	bg.mouse_filter = Control.MOUSE_FILTER_STOP
	_book_root.add_child(bg)

	# Barra de título arrastável
	_drag_header = Control.new()
	_drag_header.name = "DragHeader"
	_drag_header.position = Vector2(18, 30)
	_drag_header.size = Vector2(780, 48)
	_drag_header.mouse_filter = Control.MOUSE_FILTER_STOP
	_drag_header.gui_input.connect(_on_header_gui_input)
	_book_root.add_child(_drag_header)

	_title_label = Label.new()
	_title_label.name = "TitleLabel"
	_title_label.text = "Livro de Monstros"
	_title_label.position = Vector2(36, 42)
	_title_label.size = Vector2(240, 32)
	_title_label.add_theme_font_override("font", FONT_DISPLAY_BOLD)
	_title_label.add_theme_font_size_override("font_size", 21)
	_title_label.add_theme_color_override("font_color", Color(1.0, 0.91, 0.56, 1.0))
	_title_label.add_theme_color_override("font_outline_color", Color(0.14, 0.08, 0.03, 1.0))
	_title_label.add_theme_constant_override("outline_size", 4)
	_title_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_book_root.add_child(_title_label)

	_progress_badge = Label.new()
	_progress_badge.name = "ProgressBadge"
	_progress_badge.text = "Descobertos: 0 / 14"
	_progress_badge.position = Vector2(262, 46)
	_progress_badge.size = Vector2(170, 24)
	_progress_badge.add_theme_font_override("font", FONT_UI_BOLD)
	_progress_badge.add_theme_font_size_override("font_size", 13)
	_progress_badge.add_theme_color_override("font_color", Color(0.92, 0.95, 1.0, 1.0))
	_progress_badge.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_book_root.add_child(_progress_badge)

	_active_transform_label = Label.new()
	_active_transform_label.name = "ActiveTransformLabel"
	_active_transform_label.text = ""
	_active_transform_label.visible = false
	_active_transform_label.position = Vector2(560, 46)
	_active_transform_label.size = Vector2(238, 24)
	_active_transform_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_active_transform_label.add_theme_font_override("font", FONT_UI_BOLD)
	_active_transform_label.add_theme_font_size_override("font_size", 12)
	_active_transform_label.add_theme_color_override("font_color", Color(0.56, 1.0, 0.68, 1.0))
	_active_transform_label.add_theme_color_override("font_outline_color", Color(0.06, 0.14, 0.08, 1.0))
	_active_transform_label.add_theme_constant_override("outline_size", 3)
	_active_transform_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_book_root.add_child(_active_transform_label)

	# Botão Fechar (X)
	_close_btn = TextureButton.new()
	_close_btn.name = "CloseButton"
	_close_btn.position = Vector2(806, 40)
	_close_btn.size = Vector2(30, 30)
	_close_btn.ignore_texture_size = true
	_close_btn.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
	_close_btn.texture_normal = TEX_CLOSE_NORMAL
	_close_btn.texture_hover = TEX_CLOSE_HOVER
	_close_btn.texture_pressed = TEX_CLOSE_PRESSED
	_close_btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_close_btn.tooltip_text = "Fechar Livro de Monstros (Esc)"
	_close_btn.pressed.connect(close_window)
	_book_root.add_child(_close_btn)

	_build_left_page()
	_build_right_page()


func _build_left_page() -> void:
	# Barra de filtros (x: 32..524, y: 94..126) — ZERO aba Cash!
	var filter_row := HBoxContainer.new()
	filter_row.name = "FilterBar"
	filter_row.position = Vector2(30, 94)
	filter_row.size = Vector2(492, 30)
	filter_row.add_theme_constant_override("separation", 6)
	_book_root.add_child(filter_row)

	_filter_btn_all = _make_filter_button("Todos", FILTER_ALL)
	_filter_btn_unlocked = _make_filter_button("Descobertos", FILTER_UNLOCKED)
	_filter_btn_cards = _make_filter_button("Cartas", FILTER_CARDS)
	filter_row.add_child(_filter_btn_all)
	filter_row.add_child(_filter_btn_unlocked)
	filter_row.add_child(_filter_btn_cards)

	_region_option = OptionButton.new()
	_region_option.name = "RegionFilter"
	_region_option.custom_minimum_size = Vector2(128, 28)
	_region_option.add_theme_font_override("font", FONT_UI_REGULAR)
	_region_option.add_theme_font_size_override("font_size", 11)
	_region_option.add_theme_color_override("font_color", Color(0.18, 0.14, 0.10, 1.0))
	_region_option.add_theme_stylebox_override("normal", _style_input)
	_region_option.add_theme_stylebox_override("hover", _style_input)
	_region_option.item_selected.connect(_on_region_selected)
	filter_row.add_child(_region_option)
	_rebuild_region_options()

	_search_input = LineEdit.new()
	_search_input.name = "SearchInput"
	_search_input.placeholder_text = "Buscar..."
	_search_input.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_search_input.custom_minimum_size = Vector2(84, 28)
	_search_input.add_theme_font_override("font", FONT_UI_REGULAR)
	_search_input.add_theme_font_size_override("font_size", 12)
	_search_input.add_theme_color_override("font_color", Color(0.16, 0.12, 0.08, 1.0))
	_search_input.add_theme_color_override("font_placeholder_color", Color(0.52, 0.46, 0.40, 0.90))
	_search_input.add_theme_stylebox_override("normal", _style_input)
	_search_input.add_theme_stylebox_override("focus", _style_input)
	_search_input.text_changed.connect(_on_search_changed)
	filter_row.add_child(_search_input)

	# Grade 2×3 de cartas (6 monstros por página)
	var grid := GridContainer.new()
	grid.name = "MonsterGrid"
	grid.columns = 2
	grid.position = Vector2(30, 132)
	grid.size = Vector2(492, 344)
	grid.add_theme_constant_override("h_separation", 10)
	grid.add_theme_constant_override("v_separation", 8)
	_book_root.add_child(grid)

	_grid_slots.clear()
	for i in range(ITEMS_PER_PAGE):
		var slot := _create_grid_slot_node(i)
		grid.add_child(slot["root"])
		_grid_slots.append(slot)

	# Paginação (<< < Página 1 / 3 > >>)
	var nav_row := HBoxContainer.new()
	nav_row.name = "PaginationBar"
	nav_row.position = Vector2(126, 480)
	nav_row.size = Vector2(300, 32)
	nav_row.alignment = BoxContainer.ALIGNMENT_CENTER
	nav_row.add_theme_constant_override("separation", 8)
	_book_root.add_child(nav_row)

	_btn_first = _make_nav_btn(TEX_NAV_FIRST, TEX_NAV_FIRST_HOVER, "Primeira página", func() -> void: _set_page(0))
	_btn_prev = _make_nav_btn(TEX_NAV_PREV, TEX_NAV_PREV_HOVER, "Página anterior", func() -> void: _set_page(_current_page - 1))
	_page_label = Label.new()
	_page_label.name = "PageLabel"
	_page_label.custom_minimum_size = Vector2(110, 26)
	_page_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_page_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_page_label.add_theme_font_override("font", FONT_UI_BOLD)
	_page_label.add_theme_font_size_override("font_size", 13)
	_page_label.add_theme_color_override("font_color", Color(0.24, 0.16, 0.08, 1.0))
	_btn_next = _make_nav_btn(TEX_NAV_NEXT, TEX_NAV_NEXT_HOVER, "Próxima página", func() -> void: _set_page(_current_page + 1))
	_btn_last = _make_nav_btn(TEX_NAV_LAST, TEX_NAV_LAST_HOVER, "Última página", func() -> void: _set_page(_total_pages() - 1))

	nav_row.add_child(_btn_first)
	nav_row.add_child(_btn_prev)
	nav_row.add_child(_page_label)
	nav_row.add_child(_btn_next)
	nav_row.add_child(_btn_last)

	# Faixa de bônus passivos de coleção no rodapé da página esquerda
	_bonus_panel = PanelContainer.new()
	_bonus_panel.name = "PassiveBonusPanel"
	_bonus_panel.position = Vector2(30, 514)
	_bonus_panel.custom_minimum_size = Vector2(492, 48)
	_bonus_panel.size = Vector2(492, 48)
	_bonus_panel.clip_contents = true
	_bonus_panel.add_theme_stylebox_override("panel", _style_box_dark)
	_book_root.add_child(_bonus_panel)

	var bonus_vbox := VBoxContainer.new()
	bonus_vbox.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	bonus_vbox.add_theme_constant_override("separation", 1)
	_bonus_panel.add_child(bonus_vbox)

	_bonus_rank_label = Label.new()
	_bonus_rank_label.clip_text = true
	_bonus_rank_label.text = "Bônus Passivo Ativo (Total do Livro) · Aprendiz de Bestiário"
	_bonus_rank_label.add_theme_font_override("font", FONT_UI_BOLD)
	_bonus_rank_label.add_theme_font_size_override("font_size", 11)
	_bonus_rank_label.add_theme_color_override("font_color", Color(1.0, 0.88, 0.44, 1.0))
	bonus_vbox.add_child(_bonus_rank_label)

	_bonus_stats_label = Label.new()
	_bonus_stats_label.clip_text = true
	_bonus_stats_label.text = "PV Máx +0 · PM Máx +0 · ATQ +0 · DEF +0"
	_bonus_stats_label.add_theme_font_override("font", FONT_UI_REGULAR)
	_bonus_stats_label.add_theme_font_size_override("font_size", 11)
	_bonus_stats_label.add_theme_color_override("font_color", Color(0.88, 0.93, 1.0, 1.0))
	bonus_vbox.add_child(_bonus_stats_label)


func _create_grid_slot_node(idx: int) -> Dictionary:
	var root := Control.new()
	root.name = "Slot_%d" % idx
	root.custom_minimum_size = Vector2(240, 108)
	root.mouse_filter = Control.MOUSE_FILTER_STOP

	var frame_tex := TextureRect.new()
	frame_tex.set_anchors_preset(Control.PRESET_FULL_RECT)
	frame_tex.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	frame_tex.stretch_mode = TextureRect.STRETCH_SCALE
	frame_tex.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	frame_tex.texture = TEX_SLOT_LOCKED
	frame_tex.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(frame_tex)

	# Miniatura da carta (aspect ratio ~ 62x86)
	var thumb_tex := TextureRect.new()
	thumb_tex.position = Vector2(10, 11)
	thumb_tex.size = Vector2(62, 86)
	thumb_tex.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	thumb_tex.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	thumb_tex.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	thumb_tex.texture = TEX_UNKNOWN_CARD
	thumb_tex.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(thumb_tex)

	var qmark := Label.new()
	qmark.text = "?"
	qmark.position = Vector2(10, 11)
	qmark.size = Vector2(62, 86)
	qmark.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	qmark.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	qmark.add_theme_font_override("font", FONT_DISPLAY_BOLD)
	qmark.add_theme_font_size_override("font_size", 28)
	qmark.add_theme_color_override("font_color", Color(0.86, 0.90, 1.0, 0.92))
	qmark.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(qmark)

	var name_lbl := Label.new()
	name_lbl.position = Vector2(80, 12)
	name_lbl.size = Vector2(150, 22)
	name_lbl.clip_text = true
	name_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	name_lbl.add_theme_font_size_override("font_size", 13)
	name_lbl.add_theme_color_override("font_color", Color(1.0, 0.98, 0.92, 1.0))
	name_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(name_lbl)

	var sub_lbl := Label.new()
	sub_lbl.position = Vector2(80, 35)
	sub_lbl.size = Vector2(150, 18)
	sub_lbl.clip_text = true
	sub_lbl.add_theme_font_override("font", FONT_UI_REGULAR)
	sub_lbl.add_theme_font_size_override("font_size", 11)
	sub_lbl.add_theme_color_override("font_color", Color(0.82, 0.87, 0.98, 0.94))
	sub_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(sub_lbl)

	var count_lbl := Label.new()
	count_lbl.position = Vector2(80, 56)
	count_lbl.size = Vector2(150, 18)
	count_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	count_lbl.add_theme_font_size_override("font_size", 11)
	count_lbl.add_theme_color_override("font_color", Color(1.0, 0.86, 0.42, 1.0))
	count_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(count_lbl)

	var badge_lbl := Label.new()
	badge_lbl.position = Vector2(80, 78)
	badge_lbl.size = Vector2(150, 18)
	badge_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	badge_lbl.add_theme_font_size_override("font_size", 10)
	badge_lbl.add_theme_color_override("font_color", Color(0.62, 0.96, 0.72, 1.0))
	badge_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	root.add_child(badge_lbl)

	var click_btn := Button.new()
	click_btn.set_anchors_preset(Control.PRESET_FULL_RECT)
	click_btn.flat = true
	click_btn.focus_mode = Control.FOCUS_NONE
	click_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	click_btn.pressed.connect(func() -> void: _on_grid_slot_clicked(idx))
	root.add_child(click_btn)

	return {
		"root": root,
		"frame": frame_tex,
		"thumb": thumb_tex,
		"qmark": qmark,
		"name": name_lbl,
		"sub": sub_lbl,
		"count": count_lbl,
		"badge": badge_lbl,
		"mob_id": 0,
	}


func _build_right_page() -> void:
	# Página direita (x: 552..834, y: 94..564)
	_detail_name_label = Label.new()
	_detail_name_label.name = "DetailName"
	_detail_name_label.position = Vector2(552, 92)
	_detail_name_label.size = Vector2(282, 26)
	_detail_name_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_detail_name_label.add_theme_font_override("font", FONT_DISPLAY_BOLD)
	_detail_name_label.add_theme_font_size_override("font_size", 18)
	_detail_name_label.add_theme_color_override("font_color", Color(0.20, 0.12, 0.06, 1.0))
	_book_root.add_child(_detail_name_label)

	_detail_region_label = Label.new()
	_detail_region_label.name = "DetailRegion"
	_detail_region_label.position = Vector2(552, 117)
	_detail_region_label.size = Vector2(282, 18)
	_detail_region_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_detail_region_label.add_theme_font_override("font", FONT_UI_REGULAR)
	_detail_region_label.add_theme_font_size_override("font_size", 11)
	_detail_region_label.add_theme_color_override("font_color", Color(0.42, 0.32, 0.20, 1.0))
	_book_root.add_child(_detail_region_label)

	# Moldura do retrato da carta (centralizada)
	var portrait_holder := Control.new()
	portrait_holder.name = "PortraitHolder"
	portrait_holder.position = Vector2(616, 138)
	portrait_holder.size = Vector2(154, 214)
	_book_root.add_child(portrait_holder)

	var pframe := TextureRect.new()
	pframe.set_anchors_preset(Control.PRESET_FULL_RECT)
	pframe.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	pframe.stretch_mode = TextureRect.STRETCH_SCALE
	pframe.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	pframe.texture = TEX_PORTRAIT_FRAME
	portrait_holder.add_child(pframe)

	_detail_portrait_tex = TextureRect.new()
	_detail_portrait_tex.position = Vector2(6, 6)
	_detail_portrait_tex.size = Vector2(142, 202)
	_detail_portrait_tex.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	_detail_portrait_tex.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	_detail_portrait_tex.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_detail_portrait_tex.texture = TEX_UNKNOWN_CARD
	portrait_holder.add_child(_detail_portrait_tex)

	_detail_unknown_mark = Label.new()
	_detail_unknown_mark.text = "???"
	_detail_unknown_mark.position = Vector2(6, 6)
	_detail_unknown_mark.size = Vector2(142, 202)
	_detail_unknown_mark.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_detail_unknown_mark.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_detail_unknown_mark.add_theme_font_override("font", FONT_DISPLAY_BOLD)
	_detail_unknown_mark.add_theme_font_size_override("font_size", 32)
	_detail_unknown_mark.add_theme_color_override("font_color", Color(0.90, 0.94, 1.0, 0.95))
	_detail_unknown_mark.add_theme_color_override("font_outline_color", Color(0.08, 0.10, 0.20, 1.0))
	_detail_unknown_mark.add_theme_constant_override("outline_size", 4)
	portrait_holder.add_child(_detail_unknown_mark)

	_detail_active_badge = Label.new()
	_detail_active_badge.text = "ATIVO"
	_detail_active_badge.visible = false
	_detail_active_badge.position = Vector2(82, 10)
	_detail_active_badge.size = Vector2(62, 20)
	_detail_active_badge.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_detail_active_badge.add_theme_font_override("font", FONT_UI_BOLD)
	_detail_active_badge.add_theme_font_size_override("font_size", 11)
	_detail_active_badge.add_theme_color_override("font_color", Color(0.14, 0.08, 0.02, 1.0))
	var active_sb := StyleBoxFlat.new()
	active_sb.bg_color = Color(0.46, 0.98, 0.58, 0.96)
	active_sb.set_corner_radius_all(6)
	_detail_active_badge.add_theme_stylebox_override("normal", active_sb)
	portrait_holder.add_child(_detail_active_badge)

	# Peças de Carta A / B / C + botão "Inventário" para registrar cartas da bolsa (paridade frame_3221853, anti-P2W Geral)
	_detail_pieces_row = HBoxContainer.new()
	_detail_pieces_row.name = "CardPiecesRow"
	_detail_pieces_row.position = Vector2(548, 342)
	_detail_pieces_row.size = Vector2(288, 52)
	_detail_pieces_row.alignment = BoxContainer.ALIGNMENT_CENTER
	_detail_pieces_row.add_theme_constant_override("separation", 5)
	_book_root.add_child(_detail_pieces_row)

	_detail_cards_count_label = Label.new()
	_detail_cards_count_label.name = "CardCountLabel"
	_detail_cards_count_label.text = "Cartas: 0/3"
	_detail_cards_count_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_detail_cards_count_label.add_theme_font_override("font", FONT_UI_BOLD)
	_detail_cards_count_label.add_theme_font_size_override("font_size", 10)
	_detail_cards_count_label.add_theme_color_override("font_color", Color(0.32, 0.22, 0.10, 1.0))
	_detail_pieces_row.add_child(_detail_cards_count_label)

	_detail_piece_nodes.clear()
	for idx_letter in range(3):
		var letter: String = ["A", "B", "C"][idx_letter]
		var slot_col := VBoxContainer.new()
		slot_col.add_theme_constant_override("separation", 2)

		var slot_panel := PanelContainer.new()
		slot_panel.name = "CardSlot_%s" % letter
		slot_panel.add_theme_stylebox_override("panel", _style_card_missing)
		var box := HBoxContainer.new()
		box.add_theme_constant_override("separation", 3)
		var icon_holder := Control.new()
		icon_holder.custom_minimum_size = Vector2(26, 26)
		var icon := TextureRect.new()
		icon.set_anchors_preset(Control.PRESET_FULL_RECT)
		icon.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		icon.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		icon_holder.add_child(icon)
		# Badge vermelho contornado de contagem de cartas no canto inferior direito (frame_3567914)
		var count_badge := Label.new()
		count_badge.visible = false
		count_badge.text = "1"
		count_badge.position = Vector2(10, 12)
		count_badge.size = Vector2(16, 14)
		count_badge.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		count_badge.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
		count_badge.add_theme_font_override("font", FONT_DISPLAY_BOLD)
		count_badge.add_theme_font_size_override("font_size", 10)
		count_badge.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		count_badge.add_theme_color_override("font_outline_color", Color(0.86, 0.08, 0.08, 1.0))
		count_badge.add_theme_constant_override("outline_size", 4)
		count_badge.mouse_filter = Control.MOUSE_FILTER_IGNORE
		icon_holder.add_child(count_badge)
		box.add_child(icon_holder)
		var lbl := Label.new()
		lbl.text = letter
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lbl.add_theme_font_override("font", FONT_UI_BOLD)
		lbl.add_theme_font_size_override("font_size", 10)
		lbl.add_theme_color_override("font_color", Color(0.38, 0.34, 0.30, 1.0))
		box.add_child(lbl)
		slot_panel.add_child(box)
		slot_col.add_child(slot_panel)

		var inv_btn := Button.new()
		inv_btn.name = "CardRegisterBtn_%s" % letter
		inv_btn.text = "Inventário"
		inv_btn.tooltip_text = "Você pode registrar cartas de monstro do seu inventário."
		inv_btn.custom_minimum_size = Vector2(66, 17)
		inv_btn.focus_mode = Control.FOCUS_NONE
		inv_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		inv_btn.add_theme_font_override("font", FONT_UI_BOLD)
		inv_btn.add_theme_font_size_override("font_size", 8)
		var cap_slot := idx_letter
		inv_btn.pressed.connect(func() -> void: _on_register_card_slot_pressed(cap_slot))
		slot_col.add_child(inv_btn)

		_detail_pieces_row.add_child(slot_col)
		_detail_piece_nodes.append({
			"index": idx_letter,
			"letter": letter,
			"panel": slot_panel,
			"box": box,
			"icon": icon,
			"count_badge": count_badge,
			"label": lbl,
			"inv_btn": inv_btn,
			"card_id": 0,
		})

	# Caixa de Stats, Lore e Bônus do Monstro
	var info_panel := PanelContainer.new()
	info_panel.name = "DetailInfoPanel"
	info_panel.position = Vector2(554, 394)
	info_panel.custom_minimum_size = Vector2(278, 124)
	info_panel.size = Vector2(278, 124)
	info_panel.clip_contents = true
	info_panel.add_theme_stylebox_override("panel", _style_box_light)
	_book_root.add_child(info_panel)

	var info_vbox := VBoxContainer.new()
	info_vbox.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	info_vbox.add_theme_constant_override("separation", 2)
	info_panel.add_child(info_vbox)

	_detail_stats_label = Label.new()
	_detail_stats_label.clip_text = true
	_detail_stats_label.add_theme_font_override("font", FONT_UI_BOLD)
	_detail_stats_label.add_theme_font_size_override("font_size", 11)
	_detail_stats_label.add_theme_color_override("font_color", Color(0.24, 0.14, 0.08, 1.0))
	info_vbox.add_child(_detail_stats_label)

	_detail_progress_label = Label.new()
	_detail_progress_label.clip_text = true
	_detail_progress_label.add_theme_font_override("font", FONT_UI_BOLD)
	_detail_progress_label.add_theme_font_size_override("font_size", 11)
	_detail_progress_label.add_theme_color_override("font_color", Color(0.14, 0.42, 0.22, 1.0))
	info_vbox.add_child(_detail_progress_label)

	_detail_lore_label = RichTextLabel.new()
	_detail_lore_label.fit_content = false
	_detail_lore_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_detail_lore_label.size_flags_vertical = Control.SIZE_EXPAND_FILL
	_detail_lore_label.scroll_active = true
	_detail_lore_label.bbcode_enabled = false
	_detail_lore_label.add_theme_font_override("normal_font", FONT_UI_REGULAR)
	_detail_lore_label.add_theme_font_size_override("normal_font_size", 11)
	_detail_lore_label.add_theme_color_override("default_color", Color(0.22, 0.18, 0.14, 1.0))
	info_vbox.add_child(_detail_lore_label)

	_detail_bonus_label = Label.new()
	_detail_bonus_label.clip_text = true
	_detail_bonus_label.add_theme_font_override("font", FONT_UI_BOLD)
	_detail_bonus_label.add_theme_font_size_override("font_size", 10)
	_detail_bonus_label.add_theme_color_override("font_color", Color(0.16, 0.28, 0.56, 1.0))
	info_vbox.add_child(_detail_bonus_label)

	# Botões Transformar e Reverter no rodapé da página direita
	var action_row := HBoxContainer.new()
	action_row.name = "ActionRow"
	action_row.position = Vector2(552, 524)
	action_row.size = Vector2(282, 38)
	action_row.alignment = BoxContainer.ALIGNMENT_CENTER
	action_row.add_theme_constant_override("separation", 10)
	_book_root.add_child(action_row)

	_btn_transform = TextureButton.new()
	_btn_transform.name = "TransformButton"
	_btn_transform.custom_minimum_size = Vector2(148, 36)
	_btn_transform.ignore_texture_size = true
	_btn_transform.stretch_mode = TextureButton.STRETCH_SCALE
	_btn_transform.texture_normal = TEX_ACTION_NORMAL
	_btn_transform.texture_hover = TEX_ACTION_HOVER
	_btn_transform.texture_pressed = TEX_ACTION_PRESSED
	_btn_transform.texture_disabled = TEX_ACTION_DISABLED
	_btn_transform.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_btn_transform.pressed.connect(_on_transform_pressed)
	action_row.add_child(_btn_transform)

	_btn_transform_label = Label.new()
	_btn_transform_label.text = "Transformar"
	_btn_transform_label.set_anchors_preset(Control.PRESET_FULL_RECT)
	_btn_transform_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_btn_transform_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_btn_transform_label.add_theme_font_override("font", FONT_UI_BOLD)
	_btn_transform_label.add_theme_font_size_override("font_size", 13)
	_btn_transform_label.add_theme_color_override("font_color", Color(0.22, 0.09, 0.02, 1.0))
	_btn_transform_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_btn_transform.add_child(_btn_transform_label)

	_btn_revert = TextureButton.new()
	_btn_revert.name = "RevertButton"
	_btn_revert.custom_minimum_size = Vector2(114, 36)
	_btn_revert.ignore_texture_size = true
	_btn_revert.stretch_mode = TextureButton.STRETCH_SCALE
	_btn_revert.texture_normal = TEX_REVERT_NORMAL
	_btn_revert.texture_hover = TEX_REVERT_HOVER
	_btn_revert.texture_pressed = TEX_REVERT_PRESSED
	_btn_revert.texture_disabled = TEX_ACTION_DISABLED
	_btn_revert.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_btn_revert.pressed.connect(_on_revert_pressed)
	action_row.add_child(_btn_revert)

	_btn_revert_label = Label.new()
	_btn_revert_label.text = "Reverter"
	_btn_revert_label.set_anchors_preset(Control.PRESET_FULL_RECT)
	_btn_revert_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_btn_revert_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_btn_revert_label.add_theme_font_override("font", FONT_UI_BOLD)
	_btn_revert_label.add_theme_font_size_override("font_size", 13)
	_btn_revert_label.add_theme_color_override("font_color", Color(0.95, 0.97, 1.0, 1.0))
	_btn_revert_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_btn_revert.add_child(_btn_revert_label)


func _make_filter_button(text: String, filter_key: String) -> Button:
	var btn := Button.new()
	btn.text = text
	btn.custom_minimum_size = Vector2(0, 28)
	btn.focus_mode = Control.FOCUS_NONE
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 11)
	btn.pressed.connect(func() -> void: _set_filter(filter_key))
	return btn


func _make_nav_btn(tex_norm: Texture2D, tex_hov: Texture2D, tip: String, cb: Callable) -> TextureButton:
	var btn := TextureButton.new()
	btn.custom_minimum_size = Vector2(28, 28)
	btn.ignore_texture_size = true
	btn.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
	btn.texture_normal = tex_norm
	btn.texture_hover = tex_hov
	btn.texture_pressed = tex_hov
	btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	btn.tooltip_text = tip
	btn.pressed.connect(cb)
	return btn


func _rebuild_region_options() -> void:
	if _region_option == null:
		return
	_region_option.clear()
	_region_option.add_item("Todas Regiões")
	for reg in _regions:
		_region_option.add_item(reg)
	_region_option.select(0)


func _connect_signals() -> void:
	var gs := _get_game_state()
	if gs != null and gs.has_signal("monsterbook_updated"):
		if not gs.monsterbook_updated.is_connected(_on_monsterbook_updated):
			gs.monsterbook_updated.connect(_on_monsterbook_updated)
	var nc := _get_network_client()
	if nc != null and nc.has_signal("monsterbook_state"):
		if not nc.monsterbook_state.is_connected(_on_network_monsterbook_state):
			nc.monsterbook_state.connect(_on_network_monsterbook_state)


# ==============================================================================
# Filtros, Paginação e Renderização
# ==============================================================================

func _set_filter(filter_key: String) -> void:
	_current_filter = filter_key
	_current_page = 0
	_play_sfx("ui_click")
	_apply_filters()
	_render_grid_page()
	_render_detail_panel()


func _on_region_selected(index: int) -> void:
	if index <= 0 or index - 1 >= _regions.size():
		_selected_region = ""
	else:
		_selected_region = _regions[index - 1]
	_current_page = 0
	_apply_filters()
	_render_grid_page()
	_render_detail_panel()


func _on_search_changed(new_text: String) -> void:
	_search_query = new_text.strip_edges().to_lower()
	_current_page = 0
	_apply_filters()
	_render_grid_page()
	_render_detail_panel()


func _apply_filters(reset_selection_if_missing: bool = true) -> void:
	var unlocked_map := _get_unlocked_map()
	_filtered_entries.clear()

	for entry in _catalog_entries:
		var mob_id := int(entry.get("mob_id", 0))
		var is_unlocked := unlocked_map.has(mob_id)
		var has_cards := bool(entry.get("has_card_set", false))

		if _current_filter == FILTER_UNLOCKED and not is_unlocked:
			continue
		if _current_filter == FILTER_CARDS and not has_cards:
			continue
		if not _selected_region.is_empty() and str(entry.get("region_ptbr", "")) != _selected_region:
			continue
		if not _search_query.is_empty():
			var n_pt := str(entry.get("name_ptbr", "")).to_lower()
			var n_en := str(entry.get("name_en", "")).to_lower()
			var reg := str(entry.get("region_ptbr", "")).to_lower()
			# Para não entregar spoiler de nome de monstros ocultos, busca em ocultos só bate na região/ID
			var searchable := (n_pt + " " + n_en + " " + reg + " " + str(mob_id)) if is_unlocked else (reg + " " + str(mob_id) + " ???")
			if not searchable.contains(_search_query):
				continue

		_filtered_entries.append(entry)

	var max_page := maxi(0, _total_pages() - 1)
	if _current_page > max_page:
		_current_page = max_page

	if reset_selection_if_missing and not _filtered_entries.is_empty():
		var still_present := false
		for e in _filtered_entries:
			if int(e.get("mob_id", 0)) == _selected_mob_id:
				still_present = true
				break
		if not still_present:
			_selected_mob_id = int(_filtered_entries[0].get("mob_id", 0))

	_update_filter_button_styles()


func _update_filter_button_styles() -> void:
	var pairs := [
		[_filter_btn_all, FILTER_ALL],
		[_filter_btn_unlocked, FILTER_UNLOCKED],
		[_filter_btn_cards, FILTER_CARDS],
	]
	for p in pairs:
		var btn: Button = p[0]
		if btn == null:
			continue
		var active := (_current_filter == str(p[1]))
		var sb := _style_filter_active if active else _style_filter_inactive
		btn.add_theme_stylebox_override("normal", sb)
		btn.add_theme_stylebox_override("hover", sb)
		btn.add_theme_stylebox_override("pressed", sb)
		var col := Color(0.20, 0.08, 0.02, 1.0) if active else Color(0.90, 0.93, 1.0, 0.96)
		btn.add_theme_color_override("font_color", col)
		btn.add_theme_color_override("font_hover_color", col)


func _total_pages() -> int:
	return maxi(1, ceili(float(_filtered_entries.size()) / float(ITEMS_PER_PAGE)))


func _set_page(page_idx: int) -> void:
	var clamped := clampi(page_idx, 0, _total_pages() - 1)
	if clamped == _current_page:
		return
	_current_page = clamped
	_play_sfx("ui_click")
	_render_grid_page()


func _render_grid_page() -> void:
	var unlocked_map := _get_unlocked_map()
	var active_mob_id := _get_transformed_mob_id()
	var start := _current_page * ITEMS_PER_PAGE

	for i in range(ITEMS_PER_PAGE):
		var slot: Dictionary = _grid_slots[i]
		var idx := start + i
		var root: Control = slot["root"]
		if idx >= _filtered_entries.size():
			root.visible = false
			slot["mob_id"] = 0
			continue

		root.visible = true
		var entry: Dictionary = _filtered_entries[idx]
		var mob_id := int(entry.get("mob_id", 0))
		slot["mob_id"] = mob_id

		var unlock_info: Variant = unlocked_map.get(mob_id, null)
		var is_unlocked := (unlock_info is Dictionary)
		var kills := int(unlock_info.get("kills", 0)) if is_unlocked else 0
		var req := int(entry.get("required_count", 30))
		var is_selected := (mob_id == _selected_mob_id)

		var frame_tex: TextureRect = slot["frame"]
		var thumb_tex: TextureRect = slot["thumb"]
		var qmark: Label = slot["qmark"]
		var name_lbl: Label = slot["name"]
		var sub_lbl: Label = slot["sub"]
		var count_lbl: Label = slot["count"]
		var badge_lbl: Label = slot["badge"]

		if is_selected:
			frame_tex.texture = TEX_SLOT_SELECTED
		elif is_unlocked:
			frame_tex.texture = TEX_SLOT_UNLOCKED
		else:
			frame_tex.texture = TEX_SLOT_LOCKED

		if is_unlocked:
			thumb_tex.texture = _load_tex(str(entry.get("card_art_path", "")), TEX_UNKNOWN_CARD)
			thumb_tex.modulate = Color.WHITE
			qmark.visible = false
			name_lbl.text = str(entry.get("name_ptbr", "Monstro #%d" % mob_id))
			name_lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.84, 1.0))
			sub_lbl.text = "%s · Nv. %d" % [str(entry.get("region_ptbr", "Elgale")), int(entry.get("level", 1))]
			count_lbl.text = "Derrotados: %d / %d" % [kills, req]
			if active_mob_id == mob_id:
				badge_lbl.text = "★ Transformação Ativa"
				badge_lbl.add_theme_color_override("font_color", Color(0.56, 1.0, 0.66, 1.0))
			elif bool(entry.get("has_card_set", false)) or not _get_mob_required_cards(entry, unlock_info).is_empty():
				var cprog := _get_mob_card_progress(entry, unlock_info)
				var c_got: int = int(cprog["collected_count"])
				var c_req: int = int(cprog["required_count"])
				if c_req > 0 and c_got >= c_req:
					badge_lbl.text = "★ Cartas: %d/%d Completo" % [c_got, c_req]
					badge_lbl.add_theme_color_override("font_color", Color(0.56, 1.0, 0.66, 1.0))
				else:
					badge_lbl.text = "Cartas: %d/%d" % [c_got, maxi(1, c_req)]
					badge_lbl.add_theme_color_override("font_color", Color(1.0, 0.86, 0.44, 1.0))
			else:
				badge_lbl.text = "Bestiário Desbloqueado"
				badge_lbl.add_theme_color_override("font_color", Color(0.74, 0.90, 1.0, 0.95))
		else:
			thumb_tex.texture = TEX_UNKNOWN_CARD
			thumb_tex.modulate = Color(0.76, 0.80, 0.92, 0.95)
			qmark.visible = true
			name_lbl.text = "???"
			name_lbl.add_theme_color_override("font_color", Color(0.74, 0.78, 0.88, 0.92))
			sub_lbl.text = "%s · Nv. %d" % [str(entry.get("region_ptbr", "Elgale")), int(entry.get("level", 1))]
			count_lbl.text = "Não descoberto"
			if bool(entry.get("has_card_set", false)):
				var cprog_locked := _get_mob_card_progress(entry, null)
				var c_got_l: int = int(cprog_locked["collected_count"])
				var c_req_l: int = maxi(3, int(cprog_locked["required_count"]))
				badge_lbl.text = "Cartas: %d/%d" % [c_got_l, c_req_l]
			else:
				badge_lbl.text = "Bestiário"
			badge_lbl.add_theme_color_override("font_color", Color(0.62, 0.68, 0.82, 0.85))

	var total_p := _total_pages()
	_page_label.text = "Página %d / %d" % [_current_page + 1, total_p]
	_btn_first.disabled = (_current_page <= 0)
	_btn_prev.disabled = (_current_page <= 0)
	_btn_next.disabled = (_current_page >= total_p - 1)
	_btn_last.disabled = (_current_page >= total_p - 1)


func _render_detail_panel() -> void:
	var entry: Dictionary = _catalog_by_id.get(_selected_mob_id, {})
	if entry.is_empty():
		_detail_name_label.text = "Selecione um Monstro"
		_detail_region_label.text = ""
		_detail_portrait_tex.texture = TEX_UNKNOWN_CARD
		_detail_unknown_mark.visible = true
		_detail_active_badge.visible = false
		_detail_pieces_row.visible = false
		_detail_stats_label.text = ""
		_detail_progress_label.text = ""
		_detail_lore_label.text = "Explore Elgale e derrote monstros para preencher seu Livro de Monstros."
		_detail_bonus_label.text = ""
		_btn_transform.disabled = true
		_btn_revert.disabled = (_get_transformed_mob_id() <= 0)
		return

	var mob_id := int(entry.get("mob_id", 0))
	var unlocked_map := _get_unlocked_map()
	var unlock_info: Variant = unlocked_map.get(mob_id, null)
	var is_unlocked := (unlock_info is Dictionary)
	var kills := int(unlock_info.get("kills", 0)) if is_unlocked else 0
	var req := int(entry.get("required_count", 30))
	var active_mob_id := _get_transformed_mob_id()
	var is_active := (active_mob_id == mob_id and mob_id > 0)

	_detail_region_label.text = "%s · Nível %d" % [str(entry.get("region_ptbr", "Elgale")), int(entry.get("level", 1))]

	if is_unlocked:
		_detail_name_label.text = str(entry.get("name_ptbr", "Monstro #%d" % mob_id))
		_detail_portrait_tex.texture = _load_tex(str(entry.get("card_art_path", "")), TEX_UNKNOWN_CARD)
		_detail_portrait_tex.modulate = Color.WHITE
		_detail_unknown_mark.visible = false
		_detail_active_badge.visible = is_active

		var atk_min := int(entry.get("min_attack", 0))
		var atk_max := int(entry.get("max_attack", 0))
		_detail_stats_label.text = "PV: %d · EXP: %d · ATQ: %d-%d" % [
			int(entry.get("hp", 0)),
			int(entry.get("exp", 0)),
			atk_min,
			atk_max,
		]
		var mastery_tag := " (Maestria Completa!)" if kills >= req else (" (Maestria I)" if kills >= 5 else "")
		_detail_progress_label.text = "Derrotados/Cartas: %d / %d%s" % [kills, req, mastery_tag]
		_detail_lore_label.text = str(entry.get("lore_ptbr", ""))
		_detail_bonus_label.text = "Bônus: +5 PV, +2 PM, +1 DEF (Maestria +ATQ)"
	else:
		_detail_name_label.text = "???"
		_detail_portrait_tex.texture = TEX_UNKNOWN_CARD
		_detail_portrait_tex.modulate = Color(0.75, 0.80, 0.92, 0.95)
		_detail_unknown_mark.visible = true
		_detail_active_badge.visible = false
		_detail_stats_label.text = "PV: ??? · EXP: ??? · ATQ: ???"
		_detail_progress_label.text = "Status: Ainda não descoberto"
		_detail_lore_label.text = (
			"Derrote este monstro em campo ou registre sua Carta de Monstro "
			+ "para revelar sua história, atributos e liberar a transformação (30 min)."
		)
		_detail_bonus_label.text = "Recompensa ao descobrir: +5 PV, +2 PM, +1 DEF"

	# Mini peças A / B / C individuais com progresso real v1.2.1 (cards_collected / cards_required / registered_cards)
	var pieces: Variant = entry.get("card_piece_paths", {})
	var required_cards: Array[int] = _get_mob_required_cards(entry, unlock_info)
	var has_pieces: bool = (pieces is Dictionary and not (pieces as Dictionary).is_empty()) or not required_cards.is_empty()
	_detail_pieces_row.visible = has_pieces
	if has_pieces:
		var pieces_dict: Dictionary = pieces as Dictionary if pieces is Dictionary else {}
		var card_progress: Dictionary = _get_mob_card_progress(entry, unlock_info)
		var collected_set: Dictionary = card_progress["collected_set"]
		var collected_count: int = int(card_progress["collected_count"])
		var required_count: int = maxi(1, int(card_progress["required_count"]))

		if _detail_cards_count_label != null:
			if collected_count >= required_count:
				_detail_cards_count_label.text = "Cartas: %d/%d ✓" % [collected_count, required_count]
				_detail_cards_count_label.add_theme_color_override("font_color", Color(0.12, 0.48, 0.20, 1.0))
			else:
				_detail_cards_count_label.text = "Cartas: %d/%d" % [collected_count, required_count]
				_detail_cards_count_label.add_theme_color_override("font_color", Color(0.32, 0.22, 0.10, 1.0))

		for pn in _detail_piece_nodes:
			var idx_slot: int = int(pn["index"])
			var letter: String = str(pn["letter"])
			var slot_panel: PanelContainer = pn["panel"]
			var icon: TextureRect = pn["icon"]
			var count_badge: Label = pn.get("count_badge", null)
			var lbl: Label = pn["label"]
			var inv_btn: Button = pn.get("inv_btn", null)
			var ppath: String = str(pieces_dict.get(letter, ""))
			var slot_card_id: int = required_cards[idx_slot] if idx_slot < required_cards.size() else 0
			pn["card_id"] = slot_card_id
			var piece_collected: bool = (slot_card_id > 0 and collected_set.has(slot_card_id))
			var has_in_bag: bool = (slot_card_id > 0 and not _find_card_in_bag(slot_card_id).is_empty())
			var card_cnt: int = 0
			if unlock_info is Dictionary and (unlock_info as Dictionary).get("card_counts") is Dictionary:
				card_cnt = int(((unlock_info as Dictionary)["card_counts"] as Dictionary).get(letter, 0))
			if piece_collected and card_cnt <= 0:
				card_cnt = 1
			if count_badge != null:
				count_badge.visible = card_cnt > 0
				count_badge.text = str(card_cnt)

			if slot_card_id > 0 and not ppath.is_empty():
				icon.texture = _load_tex(ppath, TEX_UNKNOWN_CARD)
			elif not ppath.is_empty() and is_unlocked:
				icon.texture = _load_tex(ppath, TEX_UNKNOWN_CARD)
			else:
				icon.texture = TEX_UNKNOWN_CARD

			if piece_collected:
				icon.modulate = Color.WHITE
				slot_panel.add_theme_stylebox_override("panel", _style_card_collected)
				lbl.text = "%s ✓" % letter
				lbl.add_theme_color_override("font_color", Color(0.12, 0.46, 0.18, 1.0))
				slot_panel.tooltip_text = "Carta %s (#%d) — Registrada!" % [letter, slot_card_id]
			else:
				icon.modulate = Color(0.32, 0.36, 0.46, 0.82)
				slot_panel.add_theme_stylebox_override("panel", _style_card_missing)
				lbl.text = letter
				lbl.add_theme_color_override("font_color", Color(0.42, 0.38, 0.34, 0.88))
				if slot_card_id > 0:
					slot_panel.tooltip_text = "Carta %s (#%d) — Você pode registrar cartas de monstro do seu inventário." % [letter, slot_card_id]
				else:
					slot_panel.tooltip_text = "Carta %s — Você pode registrar cartas de monstro do seu inventário." % letter

			if inv_btn != null:
				var btn_sb := StyleBoxFlat.new()
				btn_sb.set_border_width_all(1)
				btn_sb.set_corner_radius_all(3)
				if piece_collected:
					inv_btn.text = "Registrada"
					inv_btn.disabled = true
					inv_btn.tooltip_text = "Carta %s já registrada no Livro de Monstros." % letter
					btn_sb.bg_color = Color(0.16, 0.34, 0.22, 0.90)
					btn_sb.border_color = Color(0.42, 0.72, 0.48, 0.90)
					inv_btn.add_theme_color_override("font_color", Color(0.76, 0.96, 0.80, 1.0))
				elif has_in_bag:
					inv_btn.text = "Inventário"
					inv_btn.disabled = false
					inv_btn.tooltip_text = "Clique para registrar Carta %s (#%d) do seu inventário!" % [letter, slot_card_id]
					btn_sb.bg_color = Color(0.86, 0.56, 0.10, 1.0)
					btn_sb.border_color = Color(1.0, 0.88, 0.34, 1.0)
					inv_btn.add_theme_color_override("font_color", Color.WHITE)
				else:
					inv_btn.text = "Inventário"
					inv_btn.disabled = false
					inv_btn.tooltip_text = "Você pode registrar cartas de monstro do seu inventário."
					btn_sb.bg_color = Color(0.16, 0.22, 0.32, 0.92)
					btn_sb.border_color = Color(0.38, 0.46, 0.58, 0.88)
					inv_btn.add_theme_color_override("font_color", Color(0.82, 0.86, 0.94, 0.95))
				inv_btn.add_theme_stylebox_override("normal", btn_sb)
				inv_btn.add_theme_stylebox_override("hover", btn_sb)
				inv_btn.add_theme_stylebox_override("pressed", btn_sb)
				inv_btn.add_theme_stylebox_override("disabled", btn_sb)

	# Botões de Transformação / Reverter
	_btn_transform.disabled = (not is_unlocked) or is_active
	if is_active:
		_btn_transform_label.text = "Transformado"
	elif is_unlocked:
		_btn_transform_label.text = "Transformar"
	else:
		_btn_transform_label.text = "Bloqueado"
	_btn_transform_label.add_theme_color_override(
		"font_color",
		Color(0.22, 0.09, 0.02, 1.0) if not _btn_transform.disabled else Color(0.26, 0.28, 0.34, 0.92)
	)

	_btn_revert.disabled = (active_mob_id <= 0)


func _find_card_in_bag(card_item_id: int) -> Dictionary:
	if card_item_id <= 0:
		return {}
	for it_v in GameState.inventory_items:
		if not (it_v is Dictionary):
			continue
		var it: Dictionary = it_v
		if int(it.get("item_id", 0)) == card_item_id and int(it.get("container", 3)) == 3:
			return it
	return {}


func _on_register_card_slot_pressed(slot_idx: int) -> void:
	if slot_idx < 0 or slot_idx >= _detail_piece_nodes.size():
		return
	var pn: Dictionary = _detail_piece_nodes[slot_idx]
	var letter: String = str(pn.get("letter", "A"))
	var card_id: int = int(pn.get("card_id", 0))
	if card_id <= 0:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Você pode registrar cartas de monstro do seu inventário.")
		return
	var bag_item := _find_card_in_bag(card_id)
	if bag_item.is_empty():
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Carta %s (#%d) não encontrada no seu inventário." % [letter, card_id])
		return
	AudioManager.play_sfx("ui_click")
	if NetworkClient.is_ws_connected():
		NetworkClient.send_message("inventory.use", {
			"uid": int(bag_item.get("uid", 0)),
			"container": int(bag_item.get("container", 3)),
			"slot": int(bag_item.get("slot", 0)),
			"item_id": card_id,
		})
	else:
		GameState.append_notice("info", "Carta %s registrada (modo offline)." % letter)


func _render_passive_bonuses(unlocked_map: Dictionary) -> void:
	var unlocked_count := unlocked_map.size()
	var mastered_count := 0
	var local_max_hp := 0
	var local_max_mp := 0
	var local_phys_def := 0
	var local_melee := 0
	var local_magic_power := 0

	for k in unlocked_map:
		var e: Variant = unlocked_map[k]
		var kills := int(e.get("kills", 0)) if e is Dictionary else 0
		local_max_hp += 5
		local_max_mp += 2
		local_phys_def += 1
		if kills >= 5:
			local_melee += 1
			local_magic_power += 1
		if kills >= 30:
			mastered_count += 1
			local_max_hp += 10
			local_phys_def += 2

	var tier := "Aprendiz de Bestiário"
	if unlocked_count >= 12 or mastered_count >= 5:
		tier = "Mestre do Bestiário"
	elif unlocked_count >= 6 or mastered_count >= 2:
		tier = "Estudioso de Elgale"
	elif unlocked_count >= 3:
		tier = "Caçador de Monstros"
	elif unlocked_count >= 1:
		tier = "Explorador Iniciante"

	var reg_cards: Array[int] = _get_registered_cards()
	var server_bonus: Dictionary = _get_server_passive_bonus()
	if not server_bonus.is_empty():
		var parts: Array[String] = _format_server_passive_bonus_parts(server_bonus)
		var cards_suffix: String = " · %d cartas" % reg_cards.size() if not reg_cards.is_empty() else ""
		_bonus_rank_label.text = "Bônus Passivo Ativo (Total do Livro) · %s (%d mobs%s)" % [
			tier, unlocked_count, cards_suffix
		]
		if parts.is_empty():
			_bonus_stats_label.text = "PV Máx +0 · PM Máx +0 · ATQ +0 · DEF +0"
			if _bonus_panel != null:
				_bonus_panel.tooltip_text = "Derrote monstros e registre cartas A/B/C para ativar bônus passivos."
		else:
			var summary_text := " · ".join(parts)
			_bonus_stats_label.text = summary_text
			if _bonus_panel != null:
				_bonus_panel.tooltip_text = "Bônus Passivo Ativo (Total do Livro):\n" + "\n".join(parts)
		return

	# Fallback determinístico (compatibilidade v1.2.0 sem passive_bonus no payload)
	_bonus_rank_label.text = "Bônus Passivo Ativo (Total do Livro) · %s (%d descobertos)" % [tier, unlocked_count]
	_bonus_stats_label.text = "PV Máx +%d · PM Máx +%d · DEF +%d · ATQ +%d · ATQM +%d" % [
		local_max_hp, local_max_mp, local_phys_def, local_melee, local_magic_power
	]
	if _bonus_panel != null:
		_bonus_panel.tooltip_text = _bonus_stats_label.text


func _format_server_passive_bonus_parts(pb: Dictionary) -> Array[String]:
	var parts: Array[String] = []
	var max_hp: int = int(pb.get("max_hp", 0))
	var max_mp: int = int(pb.get("max_mp", 0))
	var min_atk: int = int(pb.get("min_atk", 0))
	var max_atk: int = int(pb.get("max_atk", 0))
	var min_matk: int = int(pb.get("min_matk", 0))
	var max_matk: int = int(pb.get("max_matk", 0))
	var def_val: int = int(pb.get("def", 0))
	var mdef_val: int = int(pb.get("mdef", 0))
	var str_val: int = int(pb.get("str", 0))
	var dex_val: int = int(pb.get("dex", 0))
	var con_val: int = int(pb.get("con", 0))
	var int_val: int = int(pb.get("int", 0))
	var luk_val: int = int(pb.get("luk", 0))
	var wis_val: int = int(pb.get("wis", 0))
	var hit_val: int = int(pb.get("hit", 0))
	var crit_val: int = int(pb.get("crit", 0))

	if max_hp > 0:
		parts.append("+%d PV Máx" % max_hp)
	if max_mp > 0:
		parts.append("+%d PM Máx" % max_mp)
	if min_atk > 0 or max_atk > 0:
		if min_atk == max_atk or min_atk <= 0 or max_atk <= 0:
			parts.append("+%d ATQ" % maxi(min_atk, max_atk))
		else:
			parts.append("+%d~%d ATQ" % [min_atk, max_atk])
	if min_matk > 0 or max_matk > 0:
		if min_matk == max_matk or min_matk <= 0 or max_matk <= 0:
			parts.append("+%d ATQM" % maxi(min_matk, max_matk))
		else:
			parts.append("+%d~%d ATQM" % [min_matk, max_matk])
	if def_val > 0:
		parts.append("+%d DEF" % def_val)
	if mdef_val > 0:
		parts.append("+%d DEFM" % mdef_val)
	if str_val > 0:
		parts.append("+%d FOR" % str_val)
	if dex_val > 0:
		parts.append("+%d DES" % dex_val)
	if con_val > 0:
		parts.append("+%d CON" % con_val)
	if int_val > 0:
		parts.append("+%d INT" % int_val)
	if luk_val > 0:
		parts.append("+%d SOR" % luk_val)
	if wis_val > 0:
		parts.append("+%d SAB" % wis_val)
	if hit_val > 0:
		parts.append("+%d Acerto" % hit_val)
	if crit_val > 0:
		parts.append("+%d Crítico" % crit_val)
	return parts


func _get_mob_required_cards(entry: Dictionary, unlock_info: Variant) -> Array[int]:
	var req_ids: Array[int] = []
	if unlock_info is Dictionary:
		var u_dict: Dictionary = unlock_info as Dictionary
		var srv_req: Variant = u_dict.get("cards_required", [])
		if srv_req is Array and not (srv_req as Array).is_empty():
			for cid in (srv_req as Array):
				var v := int(cid)
				if v > 0 and not req_ids.has(v):
					req_ids.append(v)
	if req_ids.is_empty():
		var cat_req: Variant = entry.get("card_item_ids", [])
		if cat_req is Array:
			for cid in (cat_req as Array):
				var v := int(cid)
				if v > 0 and not req_ids.has(v):
					req_ids.append(v)
	return req_ids


func _get_mob_card_progress(entry: Dictionary, unlock_info: Variant) -> Dictionary:
	var required_ids: Array[int] = _get_mob_required_cards(entry, unlock_info)
	var collected_set: Dictionary = {}

	# 1) Cartas coletadas explicitamente nesta entrada do servidor
	if unlock_info is Dictionary:
		var u_dict: Dictionary = unlock_info as Dictionary
		var srv_col: Variant = u_dict.get("cards_collected", [])
		if srv_col is Array:
			for cid in (srv_col as Array):
				var v := int(cid)
				if v > 0:
					collected_set[v] = true

	# 2) Cartas registradas globais no personagem (GameState.monsterbook_registered_cards)
	var reg_cards: Array[int] = _get_registered_cards()
	for cid in reg_cards:
		if cid > 0:
			collected_set[cid] = true

	var collected_count := 0
	for rid in required_ids:
		if collected_set.has(rid):
			collected_count += 1

	return {
		"required_ids": required_ids,
		"required_count": required_ids.size(),
		"collected_set": collected_set,
		"collected_count": collected_count,
	}


# ==============================================================================
# Interações & Callbacks de Rede
# ==============================================================================

func _on_grid_slot_clicked(slot_idx: int) -> void:
	if slot_idx < 0 or slot_idx >= _grid_slots.size():
		return
	var mid := int(_grid_slots[slot_idx].get("mob_id", 0))
	if mid <= 0:
		return
	_selected_mob_id = mid
	_play_sfx("ui_click")
	_render_grid_page()
	_render_detail_panel()


func _on_transform_pressed() -> void:
	if _selected_mob_id <= 0:
		return
	_play_sfx("ui_click")
	var nc := _get_network_client()
	if nc != null and nc.has_method("send_monsterbook_transform"):
		nc.send_monsterbook_transform(_selected_mob_id)
	transform_requested.emit(_selected_mob_id)


func _on_revert_pressed() -> void:
	_play_sfx("ui_click")
	var nc := _get_network_client()
	if nc != null and nc.has_method("send_monsterbook_transform"):
		nc.send_monsterbook_transform(0)
	transform_requested.emit(0)


func _on_monsterbook_updated() -> void:
	refresh_from_state()


func _on_network_monsterbook_state(_payload: Dictionary) -> void:
	refresh_from_state()


func _on_header_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		if event.pressed:
			_dragging = true
			_drag_offset = get_global_mouse_position() - global_position
		else:
			_dragging = false
	elif event is InputEventMouseMotion and _dragging:
		global_position = get_global_mouse_position() - _drag_offset
		_clamp_to_viewport()


func _clamp_to_viewport() -> void:
	var vp := get_viewport_rect().size
	if vp.x <= 0.0 or vp.y <= 0.0:
		return
	position.x = clampf(position.x, 4.0, maxf(4.0, vp.x - size.x - 4.0))
	position.y = clampf(position.y, 4.0, maxf(4.0, vp.y - size.y - 4.0))


# ==============================================================================
# Helpers seguros para Autoloads e Texturas
# ==============================================================================

func _get_game_state() -> Node:
	return get_node_or_null("/root/GameState")


func _get_network_client() -> Node:
	return get_node_or_null("/root/NetworkClient")


func _get_unlocked_map() -> Dictionary:
	var gs := _get_game_state()
	if gs != null and "monsterbook_unlocked" in gs and gs.monsterbook_unlocked is Dictionary:
		return gs.monsterbook_unlocked
	return {}


func _get_transformed_mob_id() -> int:
	var gs := _get_game_state()
	if gs != null and "monsterbook_transformed_mob_id" in gs:
		return int(gs.monsterbook_transformed_mob_id)
	return 0


func _get_registered_cards() -> Array[int]:
	var out: Array[int] = []
	var gs := _get_game_state()
	if gs == null:
		return out
	var raw: Variant = []
	if gs.has_method("get_monsterbook_registered_cards"):
		raw = gs.get_monsterbook_registered_cards()
	elif "monsterbook_registered_cards" in gs and gs.monsterbook_registered_cards is Array:
		raw = gs.monsterbook_registered_cards
	elif "monsterbook_state" in gs and gs.monsterbook_state is Dictionary:
		raw = (gs.monsterbook_state as Dictionary).get("registered_cards", [])
	if raw is Array:
		for cid in (raw as Array):
			var v := int(cid)
			if v > 0 and not out.has(v):
				out.append(v)
	return out


func _get_server_passive_bonus() -> Dictionary:
	var gs := _get_game_state()
	if gs == null:
		return {}
	var pb: Variant = null
	if gs.has_method("get_monsterbook_passive_bonus"):
		pb = gs.get_monsterbook_passive_bonus()
	elif "monsterbook_passive_bonus" in gs and gs.monsterbook_passive_bonus is Dictionary:
		pb = gs.monsterbook_passive_bonus
	if pb is Dictionary and not (pb as Dictionary).is_empty():
		return pb as Dictionary
	if "monsterbook_state" in gs and gs.monsterbook_state is Dictionary:
		var st_pb: Variant = (gs.monsterbook_state as Dictionary).get("passive_bonus", {})
		if st_pb is Dictionary and not (st_pb as Dictionary).is_empty():
			return st_pb as Dictionary
	return {}


func _get_mob_display_name(mob_id: int) -> String:
	var entry: Dictionary = _catalog_by_id.get(mob_id, {})
	if not entry.is_empty():
		return str(entry.get("name_ptbr", "Monstro #%d" % mob_id))
	var unlocked := _get_unlocked_map()
	var u: Variant = unlocked.get(mob_id, null)
	if u is Dictionary and not str(u.get("name", "")).is_empty():
		return str(u.get("name", ""))
	return "Monstro #%d" % mob_id


func _load_tex(res_path: String, fallback: Texture2D) -> Texture2D:
	if res_path.is_empty():
		return fallback
	if _tex_cache.has(res_path):
		return _tex_cache[res_path]
	if ResourceLoader.exists(res_path):
		var loaded: Variant = load(res_path)
		if loaded is Texture2D:
			_tex_cache[res_path] = loaded
			return loaded
	return fallback


func _play_sfx(sfx_name: String) -> void:
	var am := get_node_or_null("/root/AudioManager")
	if am != null and am.has_method("play_sfx"):
		am.play_sfx(sfx_name)

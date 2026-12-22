class_name InventoryWindow
extends Control

## Janela clássica de Inventário (I) + Equipamentos (E) + Status do Wonder King 2× HD (PT-BR).
## Estritamente anti-P2W: 3 abas (Equipamentos, Consumíveis, Diversos), ZERO aba Cash/stats cosméticos.
## Integrada com GameState/NetworkClient (v1.1.0), PaperDollAvatar ao vivo e ItemTooltip (@drops).

signal closed
signal quickslot_assign_requested(slot_key: String, binding: Dictionary)

const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_REGULAR: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_STAT_BM: Font = preload("res://assets/fonts/bitmap/font_hud_stat_white.fnt")

const TEX_SLOT_NORMAL: Texture2D = preload("res://assets/ui/inventory/inv_slot_cell_normal.png")
const TEX_SLOT_HOVER: Texture2D = preload("res://assets/ui/inventory/inv_slot_cell_hover.png")
const TEX_SLOT_SELECTED: Texture2D = preload("res://assets/ui/inventory/inv_slot_cell_selected.png")
const TEX_SLOT_EQUIP_EMPTY: Texture2D = preload("res://assets/ui/inventory/inv_slot_cell_empty_equip.png")

const TEX_TAB_NORMAL: Texture2D = preload("res://assets/ui/inventory/inv_tab_pill_normal.png")
const TEX_TAB_HOVER: Texture2D = preload("res://assets/ui/inventory/inv_tab_pill_hover.png")
const TEX_TAB_ACTIVE: Texture2D = preload("res://assets/ui/inventory/inv_tab_pill_active.png")

const TEX_PLUS_NORMAL: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_normal.png")
const TEX_PLUS_HOVER: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_hover.png")
const TEX_PLUS_PRESSED: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_pressed.png")
const TEX_PLUS_DISABLED: Texture2D = preload("res://assets/ui/inventory/inv_stat_plus_btn_disabled.png")

const TEX_ACTION_NORMAL: Texture2D = preload("res://assets/ui/inventory/inv_btn_action_normal.png")
const TEX_ACTION_HOVER: Texture2D = preload("res://assets/ui/inventory/inv_btn_action_hover.png")
const TEX_ACTION_PRESSED: Texture2D = preload("res://assets/ui/inventory/inv_btn_action_pressed.png")

const EQUIP_WATERMARKS := {
	1: preload("res://assets/ui/inventory/equip_slot_head.png"),
	14: preload("res://assets/ui/inventory/equip_slot_face.png"),
	2: preload("res://assets/ui/inventory/equip_slot_chest.png"),
	5: preload("res://assets/ui/inventory/equip_slot_pants.png"),
	6: preload("res://assets/ui/inventory/equip_slot_shoes.png"),
	3: preload("res://assets/ui/inventory/equip_slot_weapon.png"),
	15: preload("res://assets/ui/inventory/equip_slot_offhand.png"),
	4: preload("res://assets/ui/inventory/equip_slot_gloves.png"),
	9: preload("res://assets/ui/inventory/equip_slot_necklace.png"),
	10: preload("res://assets/ui/inventory/equip_slot_ring.png"),
	8: preload("res://assets/ui/inventory/equip_slot_earring.png"),
	11: preload("res://assets/ui/inventory/equip_slot_bracelet.png"),
}

# 12 slots canônicos de equipamento (zero slots Cash/P2W)
const EQUIP_SLOT_LAYOUT: Array[Dictionary] = [
	# Coluna esquerda do Paper-Doll
	{"slot_no": 1, "label": "Cabeça", "pos": Vector2(14, 26)},
	{"slot_no": 14, "label": "Rosto", "pos": Vector2(14, 70)},
	{"slot_no": 2, "label": "Peito", "pos": Vector2(14, 114)},
	{"slot_no": 5, "label": "Calça", "pos": Vector2(14, 158)},
	{"slot_no": 6, "label": "Calçado", "pos": Vector2(14, 202)},
	# Coluna direita do Paper-Doll
	{"slot_no": 3, "label": "Arma", "pos": Vector2(250, 26)},
	{"slot_no": 15, "label": "Secundária", "pos": Vector2(250, 70)},
	{"slot_no": 4, "label": "Luvas", "pos": Vector2(250, 114)},
	{"slot_no": 9, "label": "Colar", "pos": Vector2(250, 158)},
	{"slot_no": 10, "label": "Anel", "pos": Vector2(250, 202)},
	# Acessórios abaixo do pedestal
	{"slot_no": 8, "label": "Brinco", "pos": Vector2(106, 202)},
	{"slot_no": 11, "label": "Bracelete", "pos": Vector2(158, 202)},
]

# 6 atributos canônicos Wonder King (alinhados a protocol.StatIndex*)
const STAT_ROWS: Array[Dictionary] = [
	{"key": "str", "short": "FOR", "name": "Força", "index": 0},
	{"key": "dex", "short": "AGI", "name": "Agilidade", "index": 1},
	{"key": "int", "short": "INT", "name": "Inteligência", "index": 2},
	{"key": "vit", "short": "VIT", "name": "Vitalidade", "index": 3},
	{"key": "luck", "short": "SOR", "name": "Sorte", "index": 4},
	{"key": "wis", "short": "ESP", "name": "Espírito", "index": 5},
]

const BAG_TABS: Array[Dictionary] = [
	{"id": "equip", "label": "Equipamentos", "subtitle": "Bolsa de Equipamentos", "container": 2},
	{"id": "consume", "label": "Consumíveis", "subtitle": "Poções e Consumíveis", "container": 3},
	{"id": "etc", "label": "Diversos", "subtitle": "Materiais, Missão e Cartas", "container": 3},
]

const QUICKSLOT_KEYS: Array[String] = ["A", "S", "D", "F"]
const BAG_COLS := 6
const BAG_ROWS := 5
const BAG_PAGE_SIZE := BAG_COLS * BAG_ROWS # 30 slots por página
const BAG_MAX_PAGES := 3
const MAX_BAG_CAPACITY := 100

const FALLBACK_STARTER_ICONS := {
	49: "res://assets/items/starter_tshirt_white.png",
	50: "res://assets/items/starter_tshirt_yellow.png",
	51: "res://assets/items/starter_tshirt_grey.png",
	52: "res://assets/items/starter_tshirt_white.png",
	53: "res://assets/items/starter_tshirt_yellow.png",
	54: "res://assets/items/starter_tshirt_grey.png",
	55: "res://assets/items/starter_cotton_shorts.png",
	56: "res://assets/items/starter_cotton_shorts_blue.png",
	57: "res://assets/items/starter_cotton_shorts.png",
	58: "res://assets/items/starter_cotton_shorts.png",
	59: "res://assets/items/starter_cotton_shorts_blue.png",
	60: "res://assets/items/starter_cotton_shorts.png",
	61: "res://assets/items/starter_leather_slippers.png",
	62: "res://assets/items/starter_leather_slippers.png",
	63: "res://assets/items/starter_leather_slippers.png",
	64: "res://assets/items/starter_leather_slippers.png",
	65: "res://assets/items/starter_leather_slippers.png",
	66: "res://assets/items/starter_leather_slippers.png",
	70: "res://assets/items/starter_wooden_club.png",
	150: "res://assets/items/starter_shabby_staff.png",
	218: "res://assets/items/starter_rusty_dagger.png",
	299: "res://assets/items/starter_shabby_bow.png",
}

const KNOWN_CONSUMABLE_IDS := {
	380: true, 381: true, 382: true, 383: true, 384: true, 385: true,
	423: true, 432: true, 443: true, 450: true, 560: true, 577: true,
	959: true, 960: true, 965: true, 1049: true, 1742: true, 1743: true,
	4413: true, 5026: true, 5027: true, 5028: true,
}

@onready var title_drag_bar: Control = %TitleDragBar
@onready var close_button: TextureButton = %CloseButton
@onready var avatar_name_label: Label = %AvatarNameLabel
@onready var avatar_class_label: Label = %AvatarClassLabel
@onready var paper_doll_preview: Node2D = %PaperDollPreview
@onready var equip_slots_host: Control = %EquipSlotsHost
@onready var bonus_points_label: Label = %BonusPointsLabel
@onready var stat_hp_label: Label = %StatHpLabel
@onready var stat_mp_label: Label = %StatMpLabel
@onready var stat_atk_label: Label = %StatAtkLabel
@onready var stat_def_label: Label = %StatDefLabel
@onready var base_stats_grid: GridContainer = %BaseStatsGrid

@onready var tabs_bar: HBoxContainer = %TabsBar
@onready var page_bar: HBoxContainer = %PageBar
@onready var bag_sub_label: Label = %BagSubLabel
@onready var bag_grid: GridContainer = %BagGrid
@onready var quickslot_drop_host: HBoxContainer = %QuickslotDropHost
@onready var drop_trash_button: Button = %DropTrashButton
@onready var zed_value_label: Label = %ZedValueLabel
@onready var capacity_label: Label = %CapacityLabel
@onready var status_toast_label: Label = %StatusToastLabel

@onready var drop_confirm_overlay: Panel = %DropConfirmOverlay
@onready var drop_modal_desc: Label = %DropModalDesc
@onready var drop_qty_row: HBoxContainer = %DropQtyRow
@onready var drop_qty_spin: SpinBox = %DropQtySpin
@onready var drop_confirm_btn: Button = %DropConfirmBtn
@onready var drop_cancel_btn: Button = %DropCancelBtn

var _active_tab: String = "equip"
var _bag_page: int = 0
var _selected_bag_item: Dictionary = {} # {container, slot, uid, item_id, count}
var _pending_drop_item: Dictionary = {}

var _dragging_window: bool = false
var _drag_offset: Vector2 = Vector2.ZERO
var _toast_timer: float = 0.0

var _tab_buttons: Dictionary = {}        # tab_id -> Button
var _page_buttons: Array[Button] = []
var _equip_slot_nodes: Dictionary = {}   # slot_no -> _InventorySlotControl
var _bag_slot_nodes: Array = []          # Array[_InventorySlotControl]
var _stat_value_labels: Dictionary = {}  # key -> Label
var _stat_plus_buttons: Dictionary = {}  # key -> TextureButton
var _quickslot_buttons: Dictionary = {}  # "A"/"S"/"D"/"F" -> _QuickslotDropPill

var _tooltip_node: Control = null
var _tooltip_owned: bool = false
var _item_catalog_script: Variant = null
var _fallback_icon_cache: Dictionary = {}
var _last_click_time_msec: int = 0
var _last_click_key: String = ""

var _tab_style_normal: StyleBoxTexture
var _tab_style_hover: StyleBoxTexture
var _tab_style_active: StyleBoxTexture
var _action_style_normal: StyleBoxTexture
var _action_style_hover: StyleBoxTexture
var _action_style_pressed: StyleBoxTexture
var _cancel_style_normal: StyleBoxFlat
var _cancel_style_hover: StyleBoxFlat


# ==============================================================================
# Inner Helper Control: Slot interativo (Equipamento ou Bolsa) com Drag & Drop
# ==============================================================================

class _InventorySlotControl extends Control:
	var owner_window: InventoryWindow
	var is_equip_slot: bool = false
	var equip_slot_no: int = 0
	var equip_slot_label: String = ""
	var visual_index: int = 0
	var target_container: int = 2
	var target_bag_slot: int = 0
	var item_data: Dictionary = {} # vazio se slot livre
	var is_selected: bool = false
	var is_hovered: bool = false

	var bg_rect: TextureRect
	var watermark_rect: TextureRect
	var icon_rect: TextureRect
	var count_label: Label
	var enchant_label: Label
	var qs_badge_label: Label

	func _init(win: InventoryWindow, cell_size: Vector2, p_is_equip: bool) -> void:
		owner_window = win
		is_equip_slot = p_is_equip
		custom_minimum_size = cell_size
		size = cell_size
		mouse_filter = Control.MOUSE_FILTER_STOP
		mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND

		bg_rect = TextureRect.new()
		bg_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		bg_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
		bg_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		bg_rect.stretch_mode = TextureRect.STRETCH_SCALE
		bg_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(bg_rect)

		if is_equip_slot:
			watermark_rect = TextureRect.new()
			watermark_rect.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
			watermark_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
			watermark_rect.offset_left = 6
			watermark_rect.offset_top = 6
			watermark_rect.offset_right = -6
			watermark_rect.offset_bottom = -6
			watermark_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			watermark_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			watermark_rect.modulate = Color(1, 1, 1, 0.72)
			watermark_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
			add_child(watermark_rect)

		icon_rect = TextureRect.new()
		icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		icon_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
		var pad := 5 if is_equip_slot else 7
		icon_rect.offset_left = pad
		icon_rect.offset_top = pad
		icon_rect.offset_right = -pad
		icon_rect.offset_bottom = -pad
		icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(icon_rect)

		enchant_label = Label.new()
		enchant_label.set_anchors_preset(Control.PRESET_TOP_LEFT)
		enchant_label.offset_left = 4
		enchant_label.offset_top = 2
		enchant_label.offset_right = cell_size.x - 4
		enchant_label.offset_bottom = 16
		enchant_label.add_theme_font_override("font", FONT_UI_BOLD)
		enchant_label.add_theme_font_size_override("font_size", 9)
		enchant_label.add_theme_color_override("font_color", Color(1.0, 0.88, 0.35, 1.0))
		enchant_label.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0.92))
		enchant_label.add_theme_constant_override("shadow_offset_x", 1)
		enchant_label.add_theme_constant_override("shadow_offset_y", 1)
		enchant_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(enchant_label)

		qs_badge_label = Label.new()
		qs_badge_label.set_anchors_preset(Control.PRESET_TOP_RIGHT)
		qs_badge_label.offset_left = -20
		qs_badge_label.offset_top = 2
		qs_badge_label.offset_right = -4
		qs_badge_label.offset_bottom = 16
		qs_badge_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		qs_badge_label.add_theme_font_override("font", FONT_UI_BOLD)
		qs_badge_label.add_theme_font_size_override("font_size", 9)
		qs_badge_label.add_theme_color_override("font_color", Color(0.55, 0.92, 1.0, 1.0))
		qs_badge_label.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0.92))
		qs_badge_label.add_theme_constant_override("shadow_offset_x", 1)
		qs_badge_label.add_theme_constant_override("shadow_offset_y", 1)
		qs_badge_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(qs_badge_label)

		count_label = Label.new()
		count_label.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		count_label.set_anchors_preset(Control.PRESET_BOTTOM_WIDE)
		count_label.offset_left = 3
		count_label.offset_top = -17
		count_label.offset_right = -4
		count_label.offset_bottom = -2
		count_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		count_label.vertical_alignment = VERTICAL_ALIGNMENT_BOTTOM
		count_label.add_theme_font_override("font", FONT_STAT_BM)
		count_label.add_theme_font_size_override("font_size", 11)
		count_label.add_theme_color_override("font_color", Color(1, 1, 1, 1))
		count_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
		add_child(count_label)

		mouse_entered.connect(_on_mouse_entered)
		mouse_exited.connect(_on_mouse_exited)
		update_visual()

	func update_visual() -> void:
		var has_item := not item_data.is_empty()
		if is_selected:
			bg_rect.texture = TEX_SLOT_SELECTED
		elif is_hovered:
			bg_rect.texture = TEX_SLOT_HOVER
		elif is_equip_slot and not has_item:
			bg_rect.texture = TEX_SLOT_EQUIP_EMPTY
		else:
			bg_rect.texture = TEX_SLOT_NORMAL

		if watermark_rect != null:
			watermark_rect.visible = not has_item

		if not has_item:
			icon_rect.texture = null
			icon_rect.visible = false
			count_label.text = ""
			enchant_label.text = ""
			qs_badge_label.text = ""
			tooltip_text = ("%s (Vazio)" % equip_slot_label) if is_equip_slot else ""
			return

		tooltip_text = ""

		var item_id := int(item_data.get("item_id", 0))
		icon_rect.texture = owner_window._resolve_item_icon(item_id)
		icon_rect.visible = icon_rect.texture != null

		var cnt := int(item_data.get("count", 1))
		count_label.text = str(cnt) if cnt > 1 else ""

		var ench := int(item_data.get("enchant_level", 0))
		enchant_label.text = "+%d" % ench if ench > 0 else ""

		var qs_key := ""
		if not is_equip_slot:
			qs_key = owner_window._find_quickslot_key_for_item(item_id)
		qs_badge_label.text = qs_key

	func _on_mouse_entered() -> void:
		is_hovered = true
		update_visual()
		owner_window._on_slot_hovered(self, get_global_mouse_position())

	func _on_mouse_exited() -> void:
		is_hovered = false
		update_visual()
		owner_window._on_slot_unhovered(self)

	func _gui_input(event: InputEvent) -> void:
		if event is InputEventMouseMotion and is_hovered:
			owner_window._on_slot_hover_moved(self, get_global_mouse_position())
		elif event is InputEventMouseButton and event.pressed:
			var mb := event as InputEventMouseButton
			if mb.button_index == MOUSE_BUTTON_LEFT:
				owner_window._on_slot_left_click(self, mb.double_click)
				accept_event()
			elif mb.button_index == MOUSE_BUTTON_RIGHT:
				owner_window._on_slot_right_click(self)
				accept_event()

	func _get_drag_data(_at_position: Vector2) -> Variant:
		if item_data.is_empty():
			return null
		var item_id := int(item_data.get("item_id", 0))
		var tex := owner_window._resolve_item_icon(item_id)
		if tex != null:
			var preview := TextureRect.new()
			preview.texture = tex
			preview.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
			preview.custom_minimum_size = Vector2(36, 36)
			preview.size = Vector2(36, 36)
			preview.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			preview.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			preview.modulate = Color(1, 1, 1, 0.9)
			set_drag_preview(preview)
		return {
			"kind": "inventory_item",
			"source": "equip" if is_equip_slot else "bag",
			"item": item_data.duplicate(true),
			"item_id": item_id,
			"uid": int(item_data.get("uid", 0)),
			"container": int(item_data.get("container", target_container)),
			"slot": int(item_data.get("slot", target_bag_slot)),
			"count": int(item_data.get("count", 1)),
			"equip_slot_no": equip_slot_no,
			"is_consumable": owner_window._is_item_consumable(item_id),
			"label": owner_window._resolve_item_name(item_id),
		}

	func _can_drop_data(_at_position: Vector2, data: Variant) -> bool:
		if not (data is Dictionary) or str(data.get("kind", "")) != "inventory_item":
			return false
		var src := str(data.get("source", ""))
		if is_equip_slot:
			return src == "bag"
		return src == "bag" or src == "equip"

	func _drop_data(_at_position: Vector2, data: Variant) -> void:
		if data is Dictionary:
			owner_window._handle_drop_on_slot(self, data)


# ==============================================================================
# Inner Helper Control: Quickslot Drop Pill (A / S / D / F)
# ==============================================================================

class _QuickslotDropPill extends Button:
	var owner_window: InventoryWindow
	var slot_key: String = "A"

	func _init(win: InventoryWindow, p_key: String) -> void:
		owner_window = win
		slot_key = p_key
		text = p_key
		custom_minimum_size = Vector2(44, 28)
		focus_mode = Control.FOCUS_NONE
		mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		add_theme_font_override("font", FONT_UI_BOLD)
		add_theme_font_size_override("font_size", 11)
		pressed.connect(func() -> void: owner_window._on_quickslot_pill_pressed(slot_key))

	func _can_drop_data(_at_position: Vector2, data: Variant) -> bool:
		return data is Dictionary and str(data.get("kind", "")) == "inventory_item" and bool(data.get("is_consumable", false))

	func _drop_data(_at_position: Vector2, data: Variant) -> void:
		if data is Dictionary:
			owner_window._assign_item_to_quickslot(slot_key, data.get("item", {}))


# ==============================================================================
# Inner Helper Control: Drop Trash Target Button
# ==============================================================================

func _init_dynamic_styles() -> void:
	_tab_style_normal = StyleBoxTexture.new()
	_tab_style_normal.texture = TEX_TAB_NORMAL
	_tab_style_normal.texture_margin_left = 10
	_tab_style_normal.texture_margin_right = 10
	_tab_style_normal.texture_margin_top = 6
	_tab_style_normal.texture_margin_bottom = 6

	_tab_style_hover = StyleBoxTexture.new()
	_tab_style_hover.texture = TEX_TAB_HOVER
	_tab_style_hover.texture_margin_left = 10
	_tab_style_hover.texture_margin_right = 10
	_tab_style_hover.texture_margin_top = 6
	_tab_style_hover.texture_margin_bottom = 6

	_tab_style_active = StyleBoxTexture.new()
	_tab_style_active.texture = TEX_TAB_ACTIVE
	_tab_style_active.texture_margin_left = 10
	_tab_style_active.texture_margin_right = 10
	_tab_style_active.texture_margin_top = 6
	_tab_style_active.texture_margin_bottom = 6

	_action_style_normal = StyleBoxTexture.new()
	_action_style_normal.texture = TEX_ACTION_NORMAL
	_action_style_normal.texture_margin_left = 12
	_action_style_normal.texture_margin_right = 12
	_action_style_normal.texture_margin_top = 6
	_action_style_normal.texture_margin_bottom = 6

	_action_style_hover = StyleBoxTexture.new()
	_action_style_hover.texture = TEX_ACTION_HOVER
	_action_style_hover.texture_margin_left = 12
	_action_style_hover.texture_margin_right = 12
	_action_style_hover.texture_margin_top = 6
	_action_style_hover.texture_margin_bottom = 6

	_action_style_pressed = StyleBoxTexture.new()
	_action_style_pressed.texture = TEX_ACTION_PRESSED
	_action_style_pressed.texture_margin_left = 12
	_action_style_pressed.texture_margin_right = 12
	_action_style_pressed.texture_margin_top = 6
	_action_style_pressed.texture_margin_bottom = 6

	_cancel_style_normal = StyleBoxFlat.new()
	_cancel_style_normal.bg_color = Color(0.18, 0.22, 0.30, 0.96)
	_cancel_style_normal.border_color = Color(0.55, 0.62, 0.74, 0.85)
	_cancel_style_normal.set_border_width_all(1)
	_cancel_style_normal.set_corner_radius_all(8)

	_cancel_style_hover = StyleBoxFlat.new()
	_cancel_style_hover.bg_color = Color(0.26, 0.31, 0.42, 0.98)
	_cancel_style_hover.border_color = Color(0.95, 0.76, 0.36, 0.95)
	_cancel_style_hover.set_border_width_all(1)
	_cancel_style_hover.set_corner_radius_all(8)


func _ready() -> void:
	_init_dynamic_styles()
	_load_optional_catalog_and_tooltip()
	_build_equip_slots()
	_build_stat_rows()
	_build_bag_tabs_and_pages()
	_build_bag_grid()
	_build_quickslot_pills()
	_style_buttons()

	close_button.pressed.connect(close_window)
	title_drag_bar.gui_input.connect(_on_title_drag_input)
	drop_trash_button.pressed.connect(_on_drop_trash_pressed)
	drop_trash_button.set_drag_forwarding(Callable(), _can_drop_on_trash, _drop_on_trash)
	drop_confirm_btn.pressed.connect(_on_drop_modal_confirm)
	drop_cancel_btn.pressed.connect(_on_drop_modal_cancel)

	_connect_signals()
	refresh_all()


func _exit_tree() -> void:
	_disconnect_signals()
	if _tooltip_owned and _tooltip_node != null and is_instance_valid(_tooltip_node):
		_tooltip_node.queue_free()
		_tooltip_node = null


func _process(delta: float) -> void:
	if _toast_timer > 0.0:
		_toast_timer -= delta
		if _toast_timer <= 0.0:
			status_toast_label.text = "Clique direito / duplo clique usa ou equipa • Arraste para mover ou atalhos A/S/D/F"
			status_toast_label.add_theme_color_override("font_color", Color(0.78, 0.84, 0.94, 0.82))


func _unhandled_input(event: InputEvent) -> void:
	if not visible:
		return
	if event is InputEventKey and event.pressed and not event.echo:
		if event.keycode == KEY_ESCAPE:
			if drop_confirm_overlay.visible:
				_on_drop_modal_cancel()
			else:
				close_window()
			get_viewport().set_input_as_handled()


func _notification(what: int) -> void:
	# Detectar arraste solto FORA da janela de inventário -> confirmar descarte no chão!
	if what == NOTIFICATION_DRAG_END and visible:
		if not get_viewport().gui_is_drag_successful():
			var d: Variant = get_viewport().gui_get_drag_data()
			if d is Dictionary and str(d.get("kind", "")) == "inventory_item" and str(d.get("source", "")) == "bag":
				var global_pos := get_global_mouse_position()
				if not get_global_rect().has_point(global_pos):
					_open_drop_confirm(d.get("item", {}))


# ==============================================================================
# API Pública (alinhada ao contrato @integrator #9)
# ==============================================================================

func open_window(tab: String = "") -> void:
	if not tab.is_empty():
		open_tab(tab)
	var was_open := visible
	visible = true
	drop_confirm_overlay.visible = false
	_clamp_to_viewport()
	refresh_all()
	if not was_open:
		_play_sfx("ui_popup_open")


func close_window() -> void:
	if not visible:
		return
	visible = false
	drop_confirm_overlay.visible = false
	_selected_bag_item = {}
	_hide_tooltip()
	_play_sfx("ui_popup_close")
	closed.emit()


func toggle_window(tab: String = "") -> void:
	if visible:
		if not tab.is_empty() and tab in ["equip", "consume", "etc"] and tab != _active_tab:
			open_tab(tab)
			return
		close_window()
	else:
		open_window(tab)


func is_open() -> bool:
	return visible


func open_tab(tab_name: String) -> void:
	var norm := tab_name.to_lower().strip_edges()
	match norm:
		"equip", "equipment", "equipamentos", "e":
			_active_tab = "equip"
		"consume", "consumiveis", "consumíveis", "potions":
			_active_tab = "consume"
		"etc", "diversos", "misc":
			_active_tab = "etc"
		"inventory", "i":
			if not (_active_tab in ["equip", "consume", "etc"]):
				_active_tab = "equip"
		_:
			return
	_bag_page = 0
	_selected_bag_item = {}
	_update_tab_visuals()
	_refresh_bag_grid()


func set_tooltip(tooltip_node: Control) -> void:
	if _tooltip_owned and _tooltip_node != null and is_instance_valid(_tooltip_node):
		_tooltip_node.queue_free()
	_tooltip_node = tooltip_node
	_tooltip_owned = false


func refresh_all() -> void:
	if not is_node_ready():
		return
	_refresh_avatar_and_equips()
	_refresh_stats()
	_refresh_bag_grid()
	_refresh_quickslot_pills()
	_refresh_footer()


# ==============================================================================
# Construção Dinâmica dos Controles Internos
# ==============================================================================

func _load_optional_catalog_and_tooltip() -> void:
	if ResourceLoader.exists("res://scripts/data/item_catalog.gd"):
		var sc: Variant = load("res://scripts/data/item_catalog.gd")
		if sc != null:
			_item_catalog_script = sc
			if _item_catalog_script.has_method("ensure_loaded"):
				_item_catalog_script.ensure_loaded()

	if _tooltip_node == null and ResourceLoader.exists("res://scenes/ui/ItemTooltip.tscn"):
		var packed: Variant = load("res://scenes/ui/ItemTooltip.tscn")
		if packed is PackedScene:
			var inst := (packed as PackedScene).instantiate()
			if inst is Control:
				_tooltip_node = inst as Control
				_tooltip_node.z_index = 120
				_tooltip_node.top_level = true
				_tooltip_node.visible = false
				add_child(_tooltip_node)
				_tooltip_owned = true


func _build_equip_slots() -> void:
	_equip_slot_nodes.clear()
	for spec in EQUIP_SLOT_LAYOUT:
		var slot_no := int(spec["slot_no"])
		var ctrl := _InventorySlotControl.new(self, Vector2(40, 40), true)
		ctrl.equip_slot_no = slot_no
		ctrl.equip_slot_label = str(spec["label"])
		ctrl.target_container = 0
		ctrl.target_bag_slot = slot_no
		ctrl.position = spec["pos"]
		if ctrl.watermark_rect != null and EQUIP_WATERMARKS.has(slot_no):
			ctrl.watermark_rect.texture = EQUIP_WATERMARKS[slot_no]
		equip_slots_host.add_child(ctrl)
		_equip_slot_nodes[slot_no] = ctrl


func _build_stat_rows() -> void:
	_stat_value_labels.clear()
	_stat_plus_buttons.clear()
	for child in base_stats_grid.get_children():
		child.queue_free()

	for sdef in STAT_ROWS:
		var row := HBoxContainer.new()
		row.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		row.add_theme_constant_override("separation", 4)

		var name_lbl := Label.new()
		name_lbl.custom_minimum_size = Vector2(36, 22)
		name_lbl.text = str(sdef["short"])
		name_lbl.tooltip_text = str(sdef["name"])
		name_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		name_lbl.add_theme_font_size_override("font_size", 11)
		name_lbl.add_theme_color_override("font_color", Color(0.84, 0.89, 0.98, 0.95))
		name_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		row.add_child(name_lbl)

		var val_lbl := Label.new()
		val_lbl.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		val_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		val_lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		val_lbl.text = "0"
		val_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		val_lbl.add_theme_font_size_override("font_size", 12)
		val_lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.82, 1.0))
		row.add_child(val_lbl)

		var plus_btn := TextureButton.new()
		plus_btn.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		plus_btn.custom_minimum_size = Vector2(22, 22)
		plus_btn.focus_mode = Control.FOCUS_NONE
		plus_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		plus_btn.texture_normal = TEX_PLUS_NORMAL
		plus_btn.texture_hover = TEX_PLUS_HOVER
		plus_btn.texture_pressed = TEX_PLUS_PRESSED
		plus_btn.texture_disabled = TEX_PLUS_DISABLED
		plus_btn.ignore_texture_size = true
		plus_btn.stretch_mode = TextureButton.STRETCH_KEEP_ASPECT_CENTERED
		plus_btn.tooltip_text = "Adicionar +1 em %s" % str(sdef["name"])
		var stat_idx := int(sdef["index"])
		plus_btn.pressed.connect(func() -> void: _on_alloc_stat_pressed(stat_idx))
		row.add_child(plus_btn)

		base_stats_grid.add_child(row)
		_stat_value_labels[str(sdef["key"])] = val_lbl
		_stat_plus_buttons[str(sdef["key"])] = plus_btn


func _build_bag_tabs_and_pages() -> void:
	_tab_buttons.clear()
	for child in tabs_bar.get_children():
		child.queue_free()

	for tdef in BAG_TABS:
		var tid := str(tdef["id"])
		var btn := Button.new()
		btn.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		btn.custom_minimum_size = Vector2(0, 30)
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		btn.text = str(tdef["label"])
		btn.add_theme_font_override("font", FONT_UI_BOLD)
		btn.add_theme_font_size_override("font_size", 12)
		var captured_id := tid
		btn.pressed.connect(func() -> void:
			_play_sfx("ui_click")
			open_tab(captured_id)
		)
		tabs_bar.add_child(btn)
		_tab_buttons[tid] = btn

	_page_buttons.clear()
	for p in range(BAG_MAX_PAGES):
		var pbtn := Button.new()
		pbtn.custom_minimum_size = Vector2(26, 20)
		pbtn.focus_mode = Control.FOCUS_NONE
		pbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		pbtn.text = str(p + 1)
		pbtn.add_theme_font_override("font", FONT_UI_BOLD)
		pbtn.add_theme_font_size_override("font_size", 10)
		var captured_p := p
		pbtn.pressed.connect(func() -> void:
			_play_sfx("ui_click")
			_bag_page = captured_p
			_selected_bag_item = {}
			_update_page_button_visuals()
			_refresh_bag_grid()
		)
		page_bar.add_child(pbtn)
		_page_buttons.append(pbtn)

	_update_tab_visuals()
	_update_page_button_visuals()


func _build_bag_grid() -> void:
	_bag_slot_nodes.clear()
	for child in bag_grid.get_children():
		child.queue_free()

	for idx in range(BAG_PAGE_SIZE):
		var cell := _InventorySlotControl.new(self, Vector2(50, 50), false)
		cell.visual_index = idx
		bag_grid.add_child(cell)
		_bag_slot_nodes.append(cell)


func _build_quickslot_pills() -> void:
	_quickslot_buttons.clear()
	for child in quickslot_drop_host.get_children():
		child.queue_free()

	for qk in QUICKSLOT_KEYS:
		var pill := _QuickslotDropPill.new(self, qk)
		pill.tooltip_text = "Arraste um consumível ou clique para vincular ao atalho [%s]" % qk
		quickslot_drop_host.add_child(pill)
		_quickslot_buttons[qk] = pill


func _style_buttons() -> void:
	drop_trash_button.add_theme_stylebox_override("normal", _cancel_style_normal)
	drop_trash_button.add_theme_stylebox_override("hover", _cancel_style_hover)
	drop_trash_button.add_theme_stylebox_override("pressed", _cancel_style_hover)
	drop_trash_button.tooltip_text = "Descarta o item selecionado no chão (ou arraste um item para fora da janela)"

	drop_confirm_btn.add_theme_stylebox_override("normal", _action_style_normal)
	drop_confirm_btn.add_theme_stylebox_override("hover", _action_style_hover)
	drop_confirm_btn.add_theme_stylebox_override("pressed", _action_style_pressed)

	drop_cancel_btn.add_theme_stylebox_override("normal", _cancel_style_normal)
	drop_cancel_btn.add_theme_stylebox_override("hover", _cancel_style_hover)
	drop_cancel_btn.add_theme_stylebox_override("pressed", _cancel_style_hover)


func _update_tab_visuals() -> void:
	for tdef in BAG_TABS:
		var tid := str(tdef["id"])
		var btn: Button = _tab_buttons.get(tid, null)
		if btn == null:
			continue
		var active := (tid == _active_tab)
		btn.add_theme_stylebox_override("normal", _tab_style_active if active else _tab_style_normal)
		btn.add_theme_stylebox_override("hover", _tab_style_active if active else _tab_style_hover)
		btn.add_theme_stylebox_override("pressed", _tab_style_active)
		btn.add_theme_color_override("font_color", Color(0.22, 0.08, 0.02, 1.0) if active else Color(0.86, 0.90, 0.96, 0.94))
		btn.add_theme_color_override("font_hover_color", Color(0.18, 0.06, 0.01, 1.0) if active else Color(1.0, 0.93, 0.72, 1.0))
		if active:
			bag_sub_label.text = str(tdef["subtitle"])
	_update_page_button_visuals()


func _update_page_button_visuals() -> void:
	var active_pill := StyleBoxFlat.new()
	active_pill.bg_color = Color(0.96, 0.62, 0.10, 0.98)
	active_pill.border_color = Color(1.0, 0.90, 0.54, 0.98)
	active_pill.set_border_width_all(1)
	active_pill.set_corner_radius_all(6)
	for i in range(_page_buttons.size()):
		var b := _page_buttons[i]
		var active := (i == _bag_page)
		b.add_theme_stylebox_override("normal", active_pill if active else _cancel_style_normal)
		b.add_theme_stylebox_override("hover", active_pill if active else _cancel_style_hover)
		b.add_theme_stylebox_override("pressed", active_pill)
		b.add_theme_color_override("font_color", Color(0.22, 0.08, 0.02, 1.0) if active else Color(0.84, 0.88, 0.95, 0.92))


# ==============================================================================
# Sinais GameState / NetworkClient
# ==============================================================================

func _connect_signals() -> void:
	if GameState.has_signal("inventory_updated"):
		GameState.inventory_updated.connect(_on_inventory_updated)
	if GameState.has_signal("stats_updated"):
		GameState.stats_updated.connect(_on_stats_updated)
	if GameState.has_signal("quickslots_updated"):
		GameState.quickslots_updated.connect(_refresh_quickslot_pills)
	if GameState.has_signal("state_updated"):
		GameState.state_updated.connect(_on_state_updated)
	if NetworkClient.has_signal("inventory_update"):
		NetworkClient.inventory_update.connect(_on_network_inventory_update)
	if NetworkClient.has_signal("player_stats_update"):
		NetworkClient.player_stats_update.connect(_on_network_stats_update)


func _disconnect_signals() -> void:
	if GameState.has_signal("inventory_updated") and GameState.inventory_updated.is_connected(_on_inventory_updated):
		GameState.inventory_updated.disconnect(_on_inventory_updated)
	if GameState.has_signal("stats_updated") and GameState.stats_updated.is_connected(_on_stats_updated):
		GameState.stats_updated.disconnect(_on_stats_updated)
	if GameState.has_signal("quickslots_updated") and GameState.quickslots_updated.is_connected(_refresh_quickslot_pills):
		GameState.quickslots_updated.disconnect(_refresh_quickslot_pills)
	if GameState.has_signal("state_updated") and GameState.state_updated.is_connected(_on_state_updated):
		GameState.state_updated.disconnect(_on_state_updated)
	if NetworkClient.has_signal("inventory_update") and NetworkClient.inventory_update.is_connected(_on_network_inventory_update):
		NetworkClient.inventory_update.disconnect(_on_network_inventory_update)
	if NetworkClient.has_signal("player_stats_update") and NetworkClient.player_stats_update.is_connected(_on_network_stats_update):
		NetworkClient.player_stats_update.disconnect(_on_network_stats_update)


func _on_inventory_updated() -> void:
	_selected_bag_item = {}
	refresh_all()


func _on_stats_updated() -> void:
	_refresh_stats()
	_refresh_avatar_header()


func _on_state_updated() -> void:
	if visible:
		refresh_all()


func _on_network_inventory_update(payload: Dictionary) -> void:
	if not bool(payload.get("ok", true)):
		var err := str(payload.get("error", "Ação de inventário recusada."))
		_show_toast(err, Color(1.0, 0.52, 0.48, 1.0))
		return
	var reason := str(payload.get("reason", ""))
	match reason:
		"equip":
			_show_toast("Equipamento vestido!", Color(0.58, 0.95, 0.68, 1.0))
		"unequip":
			_show_toast("Equipamento guardado na bolsa.", Color(0.74, 0.88, 1.0, 1.0))
		"use":
			_show_toast("Item consumido!", Color(0.58, 0.95, 0.68, 1.0))
		"drop":
			_show_toast("Item descartado no chão.", Color(1.0, 0.86, 0.48, 1.0))


func _on_network_stats_update(payload: Dictionary) -> void:
	if not bool(payload.get("ok", true)):
		var err := str(payload.get("error", "Falha ao alocar atributo."))
		_show_toast(err, Color(1.0, 0.52, 0.48, 1.0))


# ==============================================================================
# Atualização Visual (Paper-Doll, Equipamentos, Status, Grade da Bolsa, Rodapé)
# ==============================================================================

func _get_all_inventory_items() -> Array:
	if "inventory_items" in GameState:
		var arr: Variant = GameState.get("inventory_items")
		if arr is Array and not arr.is_empty():
			return arr
	var sp: Dictionary = GameState.self_player
	var raw_items: Variant = sp.get("items", [])
	if raw_items is Array:
		return raw_items
	return []


func _refresh_avatar_header() -> void:
	var sp: Dictionary = GameState.self_player
	var cname := str(sp.get("name", GameState.active_char_name))
	if cname.is_empty():
		cname = "Aventureiro"
	var lv := int(sp.get("level", 1))
	var cid := int(sp.get("class_id", 1))
	avatar_name_label.text = cname
	avatar_class_label.text = "Nv. %d • %s" % [lv, GameState.get_class_name_ptbr(cid)]


func _refresh_avatar_and_equips() -> void:
	_refresh_avatar_header()

	# Limpa slots equipados
	for slot_no in _equip_slot_nodes:
		var ctrl: _InventorySlotControl = _equip_slot_nodes[slot_no]
		ctrl.item_data = {}

	var items := _get_all_inventory_items()
	var equipped_item_ids: Array = []

	for entry_v in items:
		if not (entry_v is Dictionary):
			continue
		var it: Dictionary = entry_v
		var cont := int(it.get("container", -1))
		if cont != 0 and cont != 1:
			continue
		var iid := int(it.get("item_id", 0))
		if iid <= 0:
			continue
		if cont == 0:
			equipped_item_ids.append(iid)
		var canonical_slot := _resolve_equip_slot_no(iid, int(it.get("slot", 0)))
		if _equip_slot_nodes.has(canonical_slot):
			var ctrl: _InventorySlotControl = _equip_slot_nodes[canonical_slot]
			# Prioriza ContainerEquipped (0) se houver conflito, ou mostra Cosmético (1) se vazio
			if ctrl.item_data.is_empty() or cont == 0:
				ctrl.item_data = it

	for slot_no in _equip_slot_nodes:
		(_equip_slot_nodes[slot_no] as _InventorySlotControl).update_visual()

	# Atualiza o PaperDollAvatar ao vivo no pedestal!
	if paper_doll_preview != null and paper_doll_preview.has_method("configure"):
		var sp: Dictionary = GameState.self_player
		var eq_arr: Array = equipped_item_ids
		if eq_arr.is_empty() and sp.get("equipped") is Array:
			eq_arr = sp["equipped"]
		var has_weapon := false
		for eid in eq_arr:
			if _resolve_equip_slot_no(int(eid), 0) == 3:
				has_weapon = true
				break
		var app_dict := {
			"class_id": int(sp.get("class_id", 1)),
			"gender": int(sp.get("gender", 1)),
			"appearance": sp.get("appearance", {}),
			"equipped": eq_arr,
			"hide_weapon": not has_weapon and not items.is_empty(),
		}
		paper_doll_preview.configure(app_dict)


func _refresh_stats() -> void:
	var sp: Dictionary = GameState.self_player
	var stats: Dictionary = sp.get("stats", {})
	var derived: Dictionary = {}
	if "derived_stats" in GameState and GameState.get("derived_stats") is Dictionary:
		derived = GameState.get("derived_stats")
	var eff: Dictionary = derived.get("effective_stats", stats) if derived.get("effective_stats") is Dictionary else stats

	var hp := int(sp.get("hp", 100))
	var max_hp := maxi(1, int(sp.get("max_hp", 100)))
	var mp := int(sp.get("mp", 30))
	var max_mp := maxi(1, int(sp.get("max_mp", 30)))

	var class_id := int(sp.get("class_id", 1))
	var min_atk := int(derived.get("min_melee", 0))
	var max_atk := int(derived.get("max_melee", 0))
	if class_id == 4 and int(derived.get("max_ranged", 0)) > 0:
		min_atk = int(derived.get("min_ranged", min_atk))
		max_atk = int(derived.get("max_ranged", max_atk))
	elif class_id == 2 and int(derived.get("magic_power", 0)) > 0:
		min_atk = int(derived.get("magic_power", 0))
		max_atk = min_atk
	if max_atk <= 0:
		min_atk = maxi(1, int(eff.get("str", 5)))
		max_atk = min_atk + 4

	var phys_def := int(derived.get("phys_def", int(eff.get("vit", 5))))
	var crit := int(derived.get("crit", 0))

	stat_hp_label.text = "PV: %d / %d" % [hp, max_hp]
	stat_mp_label.text = "PM: %d / %d" % [mp, max_mp]
	stat_atk_label.text = ("ATQ: %d ~ %d" % [min_atk, max_atk]) if min_atk != max_atk else ("MATQ: %d" % max_atk)
	stat_def_label.text = "DEF: %d  •  CRIT: %d%%" % [phys_def, crit]

	var bonus := int(sp.get("bonus_stats", 0))
	if "bonus_stats" in GameState:
		bonus = maxi(bonus, int(GameState.get("bonus_stats")))
		if int(GameState.get("bonus_stats")) != bonus:
			bonus = int(GameState.get("bonus_stats"))
	bonus_points_label.text = "Pontos: %d" % bonus
	bonus_points_label.add_theme_color_override(
		"font_color",
		Color(0.48, 0.98, 0.56, 1.0) if bonus > 0 else Color(0.68, 0.74, 0.84, 0.86)
	)

	for sdef in STAT_ROWS:
		var k := str(sdef["key"])
		var base_v := int(stats.get(k, 0))
		var eff_v := int(eff.get(k, base_v))
		var lbl: Label = _stat_value_labels.get(k, null)
		if lbl != null:
			if eff_v > base_v:
				lbl.text = "%d (+%d)" % [base_v, eff_v - base_v]
				lbl.add_theme_color_override("font_color", Color(0.56, 0.96, 0.66, 1.0))
			else:
				lbl.text = str(base_v)
				lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.82, 1.0))
		var pbtn: TextureButton = _stat_plus_buttons.get(k, null)
		if pbtn != null:
			pbtn.disabled = (bonus <= 0)


func _refresh_bag_grid() -> void:
	var all_items := _get_all_inventory_items()
	var container := 2 if _active_tab == "equip" else 3

	# Mapeia slots ocupados neste container
	var by_slot: Dictionary = {}
	var occupied_etc_slots: Dictionary = {}
	for entry_v in all_items:
		if not (entry_v is Dictionary):
			continue
		var it: Dictionary = entry_v
		var c := int(it.get("container", -1))
		if c == 3:
			occupied_etc_slots[int(it.get("slot", -1))] = true
		if c != container:
			continue
		var iid := int(it.get("item_id", 0))
		if _active_tab == "consume" and not _is_item_consumable(iid):
			continue
		if _active_tab == "etc" and _is_item_consumable(iid):
			continue
		by_slot[int(it.get("slot", 0))] = it

	var base_slot := _bag_page * BAG_PAGE_SIZE

	if _active_tab == "equip":
		# Mapeamento 1:1 com ContainerEquip (2) slots [base_slot .. base_slot + 29]
		for i in range(_bag_slot_nodes.size()):
			var cell: _InventorySlotControl = _bag_slot_nodes[i]
			var real_slot := base_slot + i
			cell.target_container = 2
			cell.target_bag_slot = real_slot
			cell.item_data = by_slot.get(real_slot, {})
			cell.is_selected = _is_selected_match(cell.item_data)
			cell.update_visual()
	else:
		# Consumíveis e Diversos compartilham ContainerEtc (3) no servidor Go.
		# Mantemos a posição real (slot) se cair na página atual; para células vazias,
		# reservamos o próximo slot livre em ContainerEtc para que move/swap funcionem sem colisão!
		var slot_keys := by_slot.keys()
		slot_keys.sort()

		var free_etc_slots: Array[int] = []
		for s in range(MAX_BAG_CAPACITY):
			if not occupied_etc_slots.has(s):
				free_etc_slots.append(s)
		var free_cursor := 0

		var page_items: Array[Dictionary] = []
		for k in slot_keys:
			page_items.append(by_slot[k])

		for i in range(_bag_slot_nodes.size()):
			var cell: _InventorySlotControl = _bag_slot_nodes[i]
			cell.target_container = 3
			var list_idx := base_slot + i
			if list_idx < page_items.size():
				var it: Dictionary = page_items[list_idx]
				cell.item_data = it
				cell.target_bag_slot = int(it.get("slot", list_idx))
			else:
				cell.item_data = {}
				if free_cursor < free_etc_slots.size():
					cell.target_bag_slot = free_etc_slots[free_cursor]
					free_cursor += 1
				else:
					cell.target_bag_slot = clampi(base_slot + i, 0, MAX_BAG_CAPACITY - 1)
			cell.is_selected = _is_selected_match(cell.item_data)
			cell.update_visual()


func _refresh_quickslot_pills() -> void:
	for qk in QUICKSLOT_KEYS:
		var pill: _QuickslotDropPill = _quickslot_buttons.get(qk, null)
		if pill == null:
			continue
		var binding: Dictionary = {}
		if GameState.has_method("get_quickslot"):
			binding = GameState.get_quickslot(qk)
		var is_bound := not binding.is_empty() and str(binding.get("kind", "")) == "item"
		if is_bound:
			var iid := int(binding.get("id", 0))
			var cnt := GameState.get_item_count(iid) if GameState.has_method("get_item_count") else 0
			pill.text = "%s:%d" % [qk, cnt]
			pill.tooltip_text = "[%s] %s (x%d) — Arraste outro consumível para substituir" % [qk, _resolve_item_name(iid), cnt]
			pill.add_theme_stylebox_override("normal", _tab_style_active)
			pill.add_theme_stylebox_override("hover", _tab_style_active)
			pill.add_theme_color_override("font_color", Color(0.22, 0.08, 0.02, 1.0))
		else:
			pill.text = "[%s]" % qk
			pill.tooltip_text = "Arraste um consumível ou selecione e clique para vincular em [%s]" % qk
			pill.add_theme_stylebox_override("normal", _cancel_style_normal)
			pill.add_theme_stylebox_override("hover", _cancel_style_hover)
			pill.add_theme_color_override("font_color", Color(0.86, 0.90, 0.96, 0.92))


func _refresh_footer() -> void:
	var zed := int(GameState.self_player.get("zed", 0))
	zed_value_label.text = _format_thousands(zed)

	var container := 2 if _active_tab == "equip" else 3
	var used_count := 0
	for entry_v in _get_all_inventory_items():
		if entry_v is Dictionary and int((entry_v as Dictionary).get("container", -1)) == container:
			used_count += 1
	capacity_label.text = "%d/%d" % [used_count, MAX_BAG_CAPACITY]


# ==============================================================================
# Interações: Arrastar Janela, Cliques, Drag-and-Drop, Quickslots e Descarte
# ==============================================================================

func _on_title_drag_input(event: InputEvent) -> void:
	if event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.button_index == MOUSE_BUTTON_LEFT:
			if mb.pressed:
				_dragging_window = true
				_drag_offset = get_global_mouse_position() - global_position
			else:
				_dragging_window = false
	elif event is InputEventMouseMotion and _dragging_window:
		global_position = get_global_mouse_position() - _drag_offset
		_clamp_to_viewport()


func _clamp_to_viewport() -> void:
	var vp := get_viewport_rect().size
	if vp.x <= 0.0 or vp.y <= 0.0:
		vp = Vector2(1024, 768)
	position.x = clampf(position.x, 4.0, maxf(4.0, vp.x - size.x - 4.0))
	position.y = clampf(position.y, 4.0, maxf(4.0, vp.y - size.y - 4.0))


func _on_alloc_stat_pressed(stat_index: int) -> void:
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_player_alloc_stat"):
		NetworkClient.send_player_alloc_stat(stat_index, 1)
	else:
		NetworkClient.send_message("player.alloc_stat", {"stat_index": stat_index, "amount": 1})


func _on_slot_left_click(slot_ctrl: _InventorySlotControl, double_click: bool) -> void:
	var now_ms := Time.get_ticks_msec()
	var click_key := "%s:%d:%d" % ["eq" if slot_ctrl.is_equip_slot else "bg", slot_ctrl.target_container, slot_ctrl.target_bag_slot]
	var is_double := double_click or (click_key == _last_click_key and (now_ms - _last_click_time_msec) <= 360)
	_last_click_time_msec = now_ms
	_last_click_key = click_key

	if slot_ctrl.is_equip_slot:
		if not slot_ctrl.item_data.is_empty():
			# Clicar em slot equipado (ou duplo clique) desequipa de volta para a bolsa!
			_send_unequip(slot_ctrl.item_data, -1)
		elif not _selected_bag_item.is_empty():
			# Se havia item selecionado na bolsa, tenta equipar nesse slot!
			_send_equip(_selected_bag_item, slot_ctrl.equip_slot_no)
			_selected_bag_item = {}
			_refresh_bag_grid()
		return

	# Slot de bolsa
	if is_double and not slot_ctrl.item_data.is_empty():
		_activate_bag_item(slot_ctrl.item_data)
		_selected_bag_item = {}
		_refresh_bag_grid()
		return

	if _selected_bag_item.is_empty():
		if not slot_ctrl.item_data.is_empty():
			_play_sfx("ui_click")
			_selected_bag_item = slot_ctrl.item_data.duplicate(true)
			_refresh_bag_grid()
	else:
		var src_cont := int(_selected_bag_item.get("container", -1))
		var src_slot := int(_selected_bag_item.get("slot", -1))
		if src_cont == slot_ctrl.target_container and src_slot == slot_ctrl.target_bag_slot:
			_selected_bag_item = {}
			_refresh_bag_grid()
			return
		if src_cont == slot_ctrl.target_container:
			_send_move(src_cont, src_slot, slot_ctrl.target_bag_slot)
			_selected_bag_item = {}
			_refresh_bag_grid()
		elif not slot_ctrl.item_data.is_empty():
			_play_sfx("ui_click")
			_selected_bag_item = slot_ctrl.item_data.duplicate(true)
			_refresh_bag_grid()
		else:
			_selected_bag_item = {}
			_refresh_bag_grid()


func _on_slot_right_click(slot_ctrl: _InventorySlotControl) -> void:
	if slot_ctrl.item_data.is_empty():
		return
	if slot_ctrl.is_equip_slot:
		_send_unequip(slot_ctrl.item_data, -1)
	else:
		_activate_bag_item(slot_ctrl.item_data)
		_selected_bag_item = {}
		_refresh_bag_grid()


func _handle_drop_on_slot(target: _InventorySlotControl, drag_data: Dictionary) -> void:
	var src_kind := str(drag_data.get("source", ""))
	var item: Dictionary = drag_data.get("item", {})
	if item.is_empty():
		return

	if target.is_equip_slot and src_kind == "bag":
		_send_equip(item, target.equip_slot_no)
		return

	if not target.is_equip_slot and src_kind == "equip":
		var dest_slot := target.target_bag_slot if target.item_data.is_empty() else -1
		_send_unequip(item, dest_slot)
		return

	if not target.is_equip_slot and src_kind == "bag":
		var src_cont := int(item.get("container", -1))
		var src_slot := int(item.get("slot", -1))
		if src_cont == target.target_container and src_slot != target.target_bag_slot:
			_send_move(src_cont, src_slot, target.target_bag_slot)
		elif src_cont != target.target_container:
			_show_toast("Itens só podem ser movidos dentro da mesma categoria.", Color(1.0, 0.78, 0.44, 1.0))


func _is_item_monster_card(item_id: int) -> bool:
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var cat := str(d.get("category", "")).to_lower()
		if cat == "card" or cat == "monster_card":
			return true
	return item_id >= 4480 and item_id <= 4838


func _activate_bag_item(item: Dictionary) -> void:
	var iid := int(item.get("item_id", 0))
	var cont := int(item.get("container", 3))
	if cont == 2 or _resolve_equip_slot_no(iid, 0) > 0:
		var target_slot := _resolve_equip_slot_no(iid, 0)
		_send_equip(item, target_slot)
	elif _is_item_consumable(iid) or _is_item_monster_card(iid):
		_send_use(item)
	else:
		_show_toast("Este item não pode ser usado diretamente.", Color(0.84, 0.88, 0.96, 0.92))


func _send_move(container: int, from_slot: int, to_slot: int) -> void:
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_inventory_move"):
		NetworkClient.send_inventory_move(container, from_slot, to_slot)
	else:
		NetworkClient.send_message("inventory.move", {
			"container": container,
			"from_slot": from_slot,
			"to_slot": to_slot,
		})


func _send_equip(item: Dictionary, target_slot: int) -> void:
	_play_sfx("ui_click")
	var from_cont := int(item.get("container", 2))
	var from_slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	var iid := int(item.get("item_id", 0))
	var resolved_target := target_slot if target_slot > 0 else _resolve_equip_slot_no(iid, 0)
	if NetworkClient.has_method("send_inventory_equip"):
		NetworkClient.send_inventory_equip(from_cont, from_slot, resolved_target, uid, false)
	else:
		NetworkClient.send_message("inventory.equip", {
			"uid": uid,
			"from_container": from_cont,
			"from_slot": from_slot,
			"target_slot": resolved_target,
			"cosmetic": false,
		})


func _send_unequip(item: Dictionary, target_slot: int = -1) -> void:
	_play_sfx("ui_click")
	var from_cont := int(item.get("container", 0))
	var from_slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	if NetworkClient.has_method("send_inventory_unequip"):
		NetworkClient.send_inventory_unequip(from_cont, from_slot, target_slot, uid)
	else:
		NetworkClient.send_message("inventory.unequip", {
			"uid": uid,
			"from_container": from_cont,
			"from_slot": from_slot,
			"target_slot": target_slot,
		})


func _send_use(item: Dictionary) -> void:
	_play_sfx("ui_click")
	var cont := int(item.get("container", 3))
	var slot := int(item.get("slot", 0))
	var uid := int(item.get("uid", 0))
	var iid := int(item.get("item_id", 0))
	if NetworkClient.has_method("send_inventory_use"):
		NetworkClient.send_inventory_use(cont, slot, uid, iid)
	else:
		NetworkClient.send_message("inventory.use", {
			"uid": uid,
			"container": cont,
			"slot": slot,
			"item_id": iid,
		})


func _on_quickslot_pill_pressed(slot_key: String) -> void:
	if _selected_bag_item.is_empty():
		_show_toast("Selecione ou arraste um consumível para o atalho [%s]." % slot_key, Color(1.0, 0.86, 0.52, 1.0))
		return
	var iid := int(_selected_bag_item.get("item_id", 0))
	if not _is_item_consumable(iid):
		_show_toast("Apenas consumíveis podem ser vinculados aos atalhos A/S/D/F.", Color(1.0, 0.62, 0.48, 1.0))
		return
	_assign_item_to_quickslot(slot_key, _selected_bag_item)


func _assign_item_to_quickslot(slot_key: String, item: Dictionary) -> void:
	if item.is_empty():
		return
	var iid := int(item.get("item_id", 0))
	var binding := {
		"kind": "item",
		"id": iid,
		"container": int(item.get("container", 3)),
		"slot": int(item.get("slot", 0)),
		"label": _resolve_item_name(iid),
	}
	_play_sfx("ui_click")
	if GameState.has_method("set_quickslot"):
		GameState.set_quickslot(slot_key, binding)
	quickslot_assign_requested.emit(slot_key, binding)
	_show_toast("Atalho [%s] definido: %s" % [slot_key, binding["label"]], Color(0.56, 0.94, 0.72, 1.0))
	_refresh_quickslot_pills()
	_refresh_bag_grid()


func _on_drop_trash_pressed() -> void:
	if _selected_bag_item.is_empty():
		_show_toast("Selecione um item na bolsa para descartar (ou arraste para fora da janela).", Color(1.0, 0.86, 0.52, 1.0))
		return
	_open_drop_confirm(_selected_bag_item)


func _can_drop_on_trash(_at_position: Vector2, data: Variant) -> bool:
	return data is Dictionary and str(data.get("kind", "")) == "inventory_item" and str(data.get("source", "")) == "bag"


func _drop_on_trash(_at_position: Vector2, data: Variant) -> void:
	if data is Dictionary:
		_open_drop_confirm(data.get("item", {}))


func _open_drop_confirm(item: Dictionary) -> void:
	if item.is_empty():
		return
	var cont := int(item.get("container", -1))
	if cont != 2 and cont != 3:
		_show_toast("Desequipe o item antes de descartá-lo no chão.", Color(1.0, 0.72, 0.48, 1.0))
		return
	_pending_drop_item = item.duplicate(true)
	var iid := int(item.get("item_id", 0))
	var cnt := maxi(1, int(item.get("count", 1)))
	drop_modal_desc.text = "Descartar \"%s\" (x%d) no chão?\nO item poderá ser coletado por outros jogadores após a proteção inicial." % [_resolve_item_name(iid), cnt]
	drop_qty_row.visible = cnt > 1
	drop_qty_spin.min_value = 1
	drop_qty_spin.max_value = cnt
	drop_qty_spin.value = cnt
	drop_confirm_overlay.visible = true
	_hide_tooltip()
	_play_sfx("ui_popup_open")


func _on_drop_modal_confirm() -> void:
	if _pending_drop_item.is_empty():
		drop_confirm_overlay.visible = false
		return
	var cont := int(_pending_drop_item.get("container", 3))
	var slot := int(_pending_drop_item.get("slot", 0))
	var uid := int(_pending_drop_item.get("uid", 0))
	var max_cnt := maxi(1, int(_pending_drop_item.get("count", 1)))
	var amt := clampi(int(round(drop_qty_spin.value)), 1, max_cnt) if max_cnt > 1 else 1
	drop_confirm_overlay.visible = false
	_pending_drop_item = {}
	_selected_bag_item = {}
	_play_sfx("ui_click")
	if NetworkClient.has_method("send_inventory_drop"):
		NetworkClient.send_inventory_drop(cont, slot, amt, uid, 0)
	else:
		NetworkClient.send_message("inventory.drop", {
			"uid": uid,
			"container": cont,
			"slot": slot,
			"amount": amt,
		})


func _on_drop_modal_cancel() -> void:
	drop_confirm_overlay.visible = false
	_pending_drop_item = {}
	_play_sfx("ui_popup_close")


# ==============================================================================
# Integração com ItemTooltip & ItemCatalog (@drops) + Fallbacks Limpos
# ==============================================================================

func _on_slot_hovered(slot_ctrl: _InventorySlotControl, screen_pos: Vector2) -> void:
	if slot_ctrl.item_data.is_empty():
		_hide_tooltip()
		return
	var iid := int(slot_ctrl.item_data.get("item_id", 0))
	if iid <= 0:
		_hide_tooltip()
		return
	if _tooltip_node != null and is_instance_valid(_tooltip_node):
		if _tooltip_node.has_method("show_item"):
			_tooltip_node.show_item(iid, screen_pos, slot_ctrl.item_data)


func _on_slot_hover_moved(slot_ctrl: _InventorySlotControl, screen_pos: Vector2) -> void:
	if slot_ctrl.item_data.is_empty():
		return
	if _tooltip_node != null and is_instance_valid(_tooltip_node) and _tooltip_node.visible:
		if _tooltip_node.has_method("move_to"):
			_tooltip_node.move_to(screen_pos)


func _on_slot_unhovered(_slot_ctrl: _InventorySlotControl) -> void:
	_hide_tooltip()


func _hide_tooltip() -> void:
	if _tooltip_node != null and is_instance_valid(_tooltip_node):
		if _tooltip_node.has_method("hide_tooltip"):
			_tooltip_node.hide_tooltip()
		else:
			_tooltip_node.visible = false


func _get_item_def(item_id: int) -> Dictionary:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item"):
		var d: Variant = _item_catalog_script.get_item(item_id)
		if d is Dictionary and not d.is_empty():
			return d
	if "items_catalog" in GameState:
		var cat: Variant = GameState.get("items_catalog")
		if cat is Dictionary:
			if cat.has(item_id) and cat[item_id] is Dictionary:
				return cat[item_id]
			if cat.has(str(item_id)) and cat[str(item_id)] is Dictionary:
				return cat[str(item_id)]
	return {}


func _resolve_item_name(item_id: int) -> String:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_item_name"):
		return str(_item_catalog_script.get_item_name(item_id))
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var n := str(d.get("name_ptbr", d.get("name", "")))
		if not n.is_empty():
			return n
	match item_id:
		70: return "Clava de Madeira"
		150: return "Cajado Gasto"
		218: return "Adaga Enferrujada"
		299: return "Arco Gasto"
		305: return "Flecha"
		380: return "Poção de PV (P)"
		381: return "Poção de PM (P)"
		383: return "Poção de PV (M)"
		384: return "Poção de PM (M)"
		4413: return "Poção de PV (Treino)"
		_: return "Item #%d" % item_id


func _resolve_item_icon(item_id: int) -> Texture2D:
	if _item_catalog_script != null and _item_catalog_script.has_method("get_icon"):
		var tex: Variant = _item_catalog_script.get_icon(item_id)
		if tex is Texture2D:
			return tex as Texture2D
	if _fallback_icon_cache.has(item_id):
		return _fallback_icon_cache[item_id]
	var path := str(FALLBACK_STARTER_ICONS.get(item_id, ""))
	if path.is_empty():
		var d := _get_item_def(item_id)
		path = str(d.get("icon_path", ""))
	if not path.is_empty() and ResourceLoader.exists(path):
		var loaded: Variant = load(path)
		if loaded is Texture2D:
			_fallback_icon_cache[item_id] = loaded
			return loaded as Texture2D
	return null


func _is_item_consumable(item_id: int) -> bool:
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var cat := str(d.get("category", "")).to_lower()
		if cat == "consume" or cat == "consumable":
			return true
		if int(d.get("hp_restore", 0)) > 0 or int(d.get("mp_restore", 0)) > 0:
			return true
		if cat in ["equip", "etc", "card", "zed"]:
			return false
	return KNOWN_CONSUMABLE_IDS.has(item_id)


func _resolve_equip_slot_no(item_id: int, raw_slot: int) -> int:
	var d := _get_item_def(item_id)
	if not d.is_empty():
		var sn := int(d.get("slot_no", 0))
		if sn > 0:
			return sn
	# Fallbacks canônicos para itens iniciais (starter_items.json)
	if item_id >= 49 and item_id <= 54:
		return 2 # Peito
	if item_id >= 55 and item_id <= 60:
		return 5 # Calça
	if item_id >= 61 and item_id <= 66:
		return 6 # Calçado
	if item_id >= 67 and item_id <= 69:
		return 4 # Luvas
	if item_id in [70, 71, 72, 73, 75, 150, 218, 299]:
		return 3 # Arma
	if item_id >= 146 and item_id <= 149:
		return 15 # Secundária (Escudo)
	if item_id in [113, 116, 119, 188]:
		return 1 # Cabeça
	if raw_slot > 0 and _equip_slot_nodes.has(raw_slot):
		return raw_slot
	return 0


func _find_quickslot_key_for_item(item_id: int) -> String:
	if item_id <= 0 or not GameState.has_method("get_quickslot"):
		return ""
	for qk in QUICKSLOT_KEYS:
		var b: Dictionary = GameState.get_quickslot(qk)
		if str(b.get("kind", "")) == "item" and int(b.get("id", 0)) == item_id:
			return qk
	return ""


func _is_selected_match(item: Dictionary) -> bool:
	if _selected_bag_item.is_empty() or item.is_empty():
		return false
	var sel_uid := int(_selected_bag_item.get("uid", 0))
	var it_uid := int(item.get("uid", 0))
	if sel_uid > 0 and it_uid > 0:
		return sel_uid == it_uid
	return int(_selected_bag_item.get("container", -1)) == int(item.get("container", -2)) and int(_selected_bag_item.get("slot", -1)) == int(item.get("slot", -2))


func _show_toast(msg: String, color: Color) -> void:
	status_toast_label.text = msg
	status_toast_label.add_theme_color_override("font_color", color)
	_toast_timer = 3.2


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


func _play_sfx(sfx_name: String) -> void:
	if Engine.has_singleton("AudioManager") or has_node("/root/AudioManager"):
		var am := get_node_or_null("/root/AudioManager")
		if am != null and am.has_method("play_sfx"):
			am.play_sfx(sfx_name)

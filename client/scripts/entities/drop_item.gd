class_name DropItem
extends Area2D

## Entidade de item ou Zed derrubado no chão no mundo 2D do Wonder King.
## Recebe payload de drop.spawn / DropState, executa arco parabólico de surgimento,
## flutuação suave + brilho aditivo sem caixa preta, rótulo PT-BR no hover/proximidade,
## cursor GRAB no hover e voo suave até o jogador ao coletar.

signal pickup_requested(object_id: int)

const ZED_COIN_FRAMES: SpriteFrames = preload("res://assets/items/zed_coin_anim.tres")
const ZED_BAG_TEXTURE: Texture2D = preload("res://assets/items/zed_bag.png")

const DEFAULT_PICKUP_MAX_DIST := 160.0
const SPAWN_ARC_DURATION := 0.42
const SPAWN_ARC_HEIGHT := 38.0
const REST_VISUAL_Y := -26.0
const NAMEPLATE_OFFSET_Y := -62.0
const BOB_SPEED := 3.0
const BOB_AMPLITUDE := 3.5

@onready var _shadow: Polygon2D = %GroundShadow
@onready var _glow: Sprite2D = %GlowSprite
@onready var _icon_sprite: Sprite2D = %IconSprite
@onready var _zed_coin_sprite: AnimatedSprite2D = %ZedCoinSprite
@onready var _name_plate: PanelContainer = %NamePlate
@onready var _name_label: Label = %NameLabel
@onready var _collision_shape: CollisionShape2D = %CollisionShape2D

var object_id: int = 0
var item_id: int = 0
var quantity: int = 1
var zed_amount: int = 0
var owner_in_game_id: int = 0

var _is_zed: bool = false
var _rarity_color: Color = Color(0.96, 0.96, 0.98, 1.0)
var _land_position: Vector2 = Vector2.ZERO
var _spawn_start_position: Vector2 = Vector2.ZERO
var _spawn_elapsed: float = 0.0
var _spawning: bool = false
var _bob_phase: float = 0.0
var _hovered: bool = false
var _near_player: bool = false
var _collecting: bool = false

static var _shared_glow_texture: Texture2D = null


func _ready() -> void:
	collision_layer = 64
	collision_mask = 0
	input_pickable = true
	_bob_phase = randf_range(0.0, TAU)
	_ensure_glow_setup()
	_name_plate.visible = false
	input_event.connect(_on_input_event)
	mouse_entered.connect(_on_mouse_entered)
	mouse_exited.connect(_on_mouse_exited)


func _get_cursor_manager() -> Node:
	var tree := get_tree()
	if tree == null or tree.root == null:
		return null
	return tree.root.get_node_or_null("CursorManager")


func _exit_tree() -> void:
	var cm := _get_cursor_manager()
	if cm != null:
		cm.call("clear_world_hover_cursor", self)


func _ensure_glow_setup() -> void:
	if _shared_glow_texture == null:
		var grad := Gradient.new()
		grad.colors = PackedColorArray([
			Color(1.0, 1.0, 1.0, 0.72),
			Color(1.0, 1.0, 1.0, 0.25),
			Color(1.0, 1.0, 1.0, 0.0),
		])
		grad.offsets = PackedFloat32Array([0.0, 0.45, 1.0])
		var gtex := GradientTexture2D.new()
		gtex.width = 48
		gtex.height = 48
		gtex.fill = GradientTexture2D.FILL_RADIAL
		gtex.fill_from = Vector2(0.5, 0.5)
		gtex.fill_to = Vector2(0.5, 0.0)
		gtex.gradient = grad
		_shared_glow_texture = gtex

	if _glow != null:
		_glow.texture = _shared_glow_texture
		var mat := CanvasItemMaterial.new()
		mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
		_glow.material = mat


func setup(drop_data: Dictionary, animate_spawn: bool = true) -> void:
	object_id = int(drop_data.get("object_id", drop_data.get("drop_id", 0)))
	item_id = int(drop_data.get("item_id", 0))
	var raw_qty := int(drop_data.get("amount", drop_data.get("qty", 1)))
	var raw_zed := int(drop_data.get("zed", 0))
	owner_in_game_id = int(drop_data.get("owner_in_game_id", drop_data.get("owner_id", 0)))

	if raw_zed > 0 or item_id == ItemCatalog.ITEM_ID_ZED:
		_is_zed = true
		item_id = ItemCatalog.ITEM_ID_ZED
		zed_amount = raw_zed if raw_zed > 0 else maxi(1, raw_qty)
		quantity = zed_amount
	else:
		_is_zed = false
		zed_amount = 0
		quantity = maxi(1, raw_qty)

	var target_x := float(drop_data.get("x", global_position.x))
	var target_y := float(drop_data.get("y", global_position.y))
	_land_position = Vector2(target_x, target_y)

	var item_def := ItemCatalog.get_item(item_id)
	var rarity := str(item_def.get("rarity", "common"))
	_rarity_color = ItemCatalog.get_rarity_color(rarity)

	if _is_zed:
		_rarity_color = Color(1.0, 0.84, 0.25, 1.0)
		_name_label.text = ItemCatalog.format_zed(zed_amount)
		_name_label.add_theme_color_override("font_color", _rarity_color)
		if zed_amount >= 50:
			_icon_sprite.texture = ZED_BAG_TEXTURE
			_icon_sprite.visible = true
			_zed_coin_sprite.visible = false
		else:
			_icon_sprite.visible = false
			_zed_coin_sprite.sprite_frames = ZED_COIN_FRAMES
			_zed_coin_sprite.visible = true
			_zed_coin_sprite.play(&"spin")
	else:
		var item_name := str(item_def.get("name_ptbr", "Item #%d" % item_id))
		_name_label.text = "%s ×%d" % [item_name, quantity] if quantity > 1 else item_name
		_name_label.add_theme_color_override("font_color", _rarity_color)
		_icon_sprite.texture = ItemCatalog.get_icon(item_id)
		_icon_sprite.visible = true
		_zed_coin_sprite.visible = false

	_glow.modulate = Color(_rarity_color.r, _rarity_color.g, _rarity_color.b, 0.45)

	if animate_spawn:
		var arc_offset_x := randf_range(-16.0, 16.0)
		_spawn_start_position = _land_position + Vector2(arc_offset_x, -12.0)
		global_position = _spawn_start_position
		_spawn_elapsed = 0.0
		_spawning = true
	else:
		global_position = _land_position
		_spawning = false

	_update_label_visibility()


func get_object_id() -> int:
	return object_id


func get_item_id() -> int:
	return item_id


func is_zed() -> bool:
	return _is_zed


func can_pickup_by(player_pos: Vector2, max_dist: float = DEFAULT_PICKUP_MAX_DIST) -> bool:
	if _collecting:
		return false
	return _land_position.distance_to(player_pos) <= max_dist


func set_highlighted(active: bool) -> void:
	_near_player = active
	_update_label_visibility()


func update_player_proximity(player_pos: Vector2, highlight_radius: float = 110.0) -> void:
	if _collecting:
		return
	var is_near := _land_position.distance_to(player_pos) <= highlight_radius
	if is_near != _near_player:
		_near_player = is_near
		_update_label_visibility()


func _update_label_visibility() -> void:
	if _name_plate == null:
		return
	_name_plate.visible = (not _collecting) and (_hovered or _near_player)
	if _name_plate.visible:
		_name_plate.reset_size()
		_name_plate.position = Vector2(-_name_plate.size.x * 0.5, NAMEPLATE_OFFSET_Y)


func _on_mouse_entered() -> void:
	if _collecting:
		return
	_hovered = true
	_update_label_visibility()
	var cm := _get_cursor_manager()
	if cm != null:
		cm.call("set_world_hover_cursor", 6, self) # CursorType.GRAB_OPEN = 6


func _on_mouse_exited() -> void:
	_hovered = false
	_update_label_visibility()
	var cm := _get_cursor_manager()
	if cm != null:
		cm.call("clear_world_hover_cursor", self)


func _on_input_event(_viewport: Viewport, event: InputEvent, _shape_idx: int) -> void:
	if _collecting:
		return
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		pickup_requested.emit(object_id)
		get_viewport().set_input_as_handled()


func _process(delta: float) -> void:
	if _collecting:
		return

	_bob_phase += delta * BOB_SPEED
	var pulse := 0.32 + 0.22 * (0.5 + 0.5 * sin(_bob_phase * 1.4))
	if _hovered:
		pulse += 0.18
	_glow.modulate = Color(_rarity_color.r, _rarity_color.g, _rarity_color.b, clampf(pulse, 0.18, 0.72))

	if _spawning:
		_spawn_elapsed += delta
		var t := clampf(_spawn_elapsed / SPAWN_ARC_DURATION, 0.0, 1.0)
		var base_pos := _spawn_start_position.lerp(_land_position, t)
		# Arco parabólico + pequeno quique no fim
		var arc_y := -4.0 * SPAWN_ARC_HEIGHT * t * (1.0 - t)
		if t > 0.78:
			var bt := (t - 0.78) / 0.22
			arc_y -= sin(bt * PI) * 7.0
		global_position = base_pos
		var visual_y := REST_VISUAL_Y + arc_y
		_icon_sprite.position.y = visual_y
		_zed_coin_sprite.position.y = visual_y
		_glow.position.y = visual_y
		var shadow_scale := clampf(1.0 - absf(arc_y) / 90.0, 0.45, 1.0)
		_shadow.scale = Vector2(shadow_scale, shadow_scale)
		if t >= 1.0:
			_spawning = false
			global_position = _land_position
		return

	var bob_y := sin(_bob_phase) * BOB_AMPLITUDE
	var target_scale := Vector2(1.12, 1.12) if _hovered else Vector2.ONE
	_icon_sprite.position.y = REST_VISUAL_Y + bob_y
	_zed_coin_sprite.position.y = REST_VISUAL_Y + bob_y
	_glow.position.y = REST_VISUAL_Y + bob_y
	_icon_sprite.scale = _icon_sprite.scale.lerp(target_scale, minf(1.0, delta * 14.0))
	_zed_coin_sprite.scale = _zed_coin_sprite.scale.lerp(target_scale, minf(1.0, delta * 14.0))
	var s_bob := 1.0 - (bob_y / 32.0)
	_shadow.scale = Vector2(s_bob, s_bob)


func play_pickup_to(target_pos: Vector2) -> void:
	if _collecting:
		return
	_collecting = true
	_spawning = false
	_hovered = false
	_near_player = false
	_name_plate.visible = false
	_collision_shape.set_deferred("disabled", true)
	var cm := _get_cursor_manager()
	if cm != null:
		cm.call("clear_world_hover_cursor", self)

	var dest := target_pos + Vector2(0.0, -34.0)
	var tw := create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_IN)
	tw.tween_property(self, "global_position", dest, 0.22)
	tw.tween_property(self, "scale", Vector2(0.4, 0.4), 0.22)
	tw.tween_property(self, "modulate:a", 0.0, 0.22)
	tw.chain().tween_callback(queue_free)


func play_expire() -> void:
	if _collecting:
		return
	_collecting = true
	_hovered = false
	_near_player = false
	_name_plate.visible = false
	_collision_shape.set_deferred("disabled", true)
	var cm := _get_cursor_manager()
	if cm != null:
		cm.call("clear_world_hover_cursor", self)

	var tw := create_tween()
	tw.tween_property(self, "modulate:a", 0.0, 0.35)
	tw.tween_callback(queue_free)

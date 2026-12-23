extends Area2D

## Monstro Espantalho (Scarecrow, ID 20) no Mapa 301 com barra de HP, flash de dano,
## morte (mob.die), reaparecimento autoritativo (mob.respawn) e ataque via clique.

signal clicked(object_id: int, world_pos: Vector2)

const SCARECROW_FRAMES := preload("res://assets/npcs/mob_scarecrow_anim.tres")
const FONT_DMG_ENEMY: Font = preload("res://assets/fonts/bitmap/font_dmg_enemy.fnt")
const FONT_DMG_NORMAL: Font = preload("res://assets/fonts/bitmap/font_dmg_normal.fnt")
const FONT_DMG_CRIT: Font = preload("res://assets/fonts/bitmap/font_dmg_crit.fnt")
const FX_HIT_SPARK: Texture2D = preload("res://assets/fx/fx_hit_spark.png")
const TEX_KEYCAP_CTRL: Texture2D = preload("res://assets/ui/tutorial/keycap_ctrl.png")

@onready var mob_sprite: AnimatedSprite2D = %MobSprite
@onready var hp_bar: ProgressBar = %HpBar
@onready var name_label: Label = %NameLabel
@onready var hit_label: Label = %HitLabel
@onready var collision_shape: CollisionShape2D = %CollisionShape2D

var object_id: int = 0
var mob_id: int = 20
var hp: int = 40
var max_hp: int = 40
var _alive: bool = true
var _flash_timer: float = 0.0
var _hit_label_timer: float = 0.0
var _ctrl_keycap: Sprite2D = null
var _ctrl_bob_time: float = 0.0
var _is_targeted: bool = false


func set_targeted(targeted: bool) -> void:
	_is_targeted = targeted
	if hp_bar != null:
		hp_bar.visible = _alive and (_is_targeted or hp < max_hp)


func _ready() -> void:
	input_pickable = true
	mob_sprite.sprite_frames = SCARECROW_FRAMES
	mob_sprite.play("idle")
	hit_label.visible = false
	name_label.visible = false
	name_label.text = ""
	_mount_ctrl_keycap()
	input_event.connect(_on_input_event)
	mouse_entered.connect(_on_mouse_entered)
	mouse_exited.connect(_on_mouse_exited)


func _mount_ctrl_keycap() -> void:
	if _ctrl_keycap != null:
		return
	_ctrl_keycap = Sprite2D.new()
	_ctrl_keycap.name = "CtrlKeycapPrompt"
	_ctrl_keycap.texture = TEX_KEYCAP_CTRL
	_ctrl_keycap.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_ctrl_keycap.position = Vector2(0.0, -124.0)
	_ctrl_keycap.scale = Vector2(0.44, 0.44)
	_ctrl_keycap.z_index = 12
	add_child(_ctrl_keycap)


func _exit_tree() -> void:
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)


func _on_mouse_entered() -> void:
	if _alive and CursorManager != null:
		CursorManager.set_world_hover_cursor(CursorManager.CursorType.SWORD, self)


func _on_mouse_exited() -> void:
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)


func _on_input_event(_viewport: Viewport, event: InputEvent, _shape_idx: int) -> void:
	if not _alive:
		return
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		clicked.emit(object_id, global_position)
		get_viewport().set_input_as_handled()


func setup(data: Dictionary) -> void:
	object_id = int(data.get("object_id", 0))
	mob_id = int(data.get("mob_id", data.get("id", 20)))
	# Paridade 2010: sem nameplate de texto acima/abaixo dos Espantalhos (usa [Ctrl] flutuante)
	name_label.text = ""
	name_label.visible = false

	max_hp = maxi(1, int(data.get("max_hp", data.get("hp", 40))))
	hp = int(data.get("hp", max_hp))
	_alive = bool(data.get("alive", hp > 0))

	var px := float(data.get("x", 2200.0))
	var py := float(data.get("y", data.get("foothold_y", 671.0)))
	global_position = Vector2(px, py)

	_sync_visuals()


func get_object_id() -> int:
	return object_id


func is_alive() -> bool:
	return _alive


func apply_damaged(dmg: int, new_hp: int, new_max_hp: int, is_crit: bool) -> void:
	max_hp = maxi(1, new_max_hp)
	hp = clampi(new_hp, 0, max_hp)
	hp_bar.max_value = max_hp
	hp_bar.value = hp

	mob_sprite.play("hit")
	_flash_timer = 0.22
	mob_sprite.modulate = Color(1.0, 0.45, 0.45)

	hit_label.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	hit_label.add_theme_font_override("font", FONT_DMG_CRIT if is_crit else FONT_DMG_ENEMY)
	hit_label.add_theme_font_size_override("font_size", 32)
	hit_label.add_theme_color_override("font_color", Color.WHITE)
	hit_label.text = "- %d" % absi(dmg)
	hit_label.position = Vector2(-52, -134)
	hit_label.visible = true
	_hit_label_timer = 0.65
	hp_bar.visible = _alive and hp < max_hp

	if AudioManager != null:
		AudioManager.play_sfx("mob_hit", -3.0, randf_range(0.92, 1.08))
	_spawn_hit_spark(is_crit)


func _spawn_hit_spark(is_crit: bool) -> void:
	var spark := Sprite2D.new()
	spark.texture = FX_HIT_SPARK
	spark.position = Vector2(randf_range(-10.0, 10.0), -54.0 + randf_range(-8.0, 8.0))
	spark.rotation = randf_range(-0.6, 0.6)
	var base_s := 1.25 if is_crit else 0.95
	spark.scale = Vector2(base_s * 0.45, base_s * 0.45)
	spark.modulate = Color(1.0, 0.95, 0.85, 1.0) if not is_crit else Color(1.0, 0.92, 0.65, 1.0)
	spark.z_index = 20
	var mat := CanvasItemMaterial.new()
	mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	spark.material = mat
	add_child(spark)

	var tw := spark.create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_EXPO).set_ease(Tween.EASE_OUT)
	tw.tween_property(spark, "scale", Vector2(base_s * 1.22, base_s * 1.22), 0.24)
	tw.tween_property(spark, "rotation", spark.rotation + randf_range(-0.35, 0.35), 0.24)
	tw.tween_property(spark, "modulate:a", 0.0, 0.19).set_delay(0.05)
	tw.chain().tween_callback(spark.queue_free)


func apply_die() -> void:
	_alive = false
	hp = 0
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)
	_sync_visuals()


func apply_respawn(x: float, y: float, new_hp: int, new_max_hp: int) -> void:
	global_position = Vector2(x, y)
	max_hp = maxi(1, new_max_hp)
	hp = new_hp
	_alive = true
	_sync_visuals()
	mob_sprite.play("idle")


func _sync_visuals() -> void:
	visible = _alive
	collision_shape.set_deferred("disabled", not _alive)
	hp_bar.max_value = max_hp
	hp_bar.value = hp
	hp_bar.visible = _alive and hp < max_hp
	name_label.visible = false
	if _ctrl_keycap != null:
		_ctrl_keycap.visible = _alive


func _process(delta: float) -> void:
	if _alive and _ctrl_keycap != null and _ctrl_keycap.visible:
		_ctrl_bob_time += delta
		_ctrl_keycap.position.y = -124.0 + sin(_ctrl_bob_time * 3.0) * 2.5

	if _flash_timer > 0.0:
		_flash_timer -= delta
		if _flash_timer <= 0.0:
			mob_sprite.modulate = Color.WHITE
			if _alive:
				mob_sprite.play("idle")

	if _hit_label_timer > 0.0:
		_hit_label_timer -= delta
		hit_label.position.y -= 28.0 * delta
		if _hit_label_timer <= 0.0:
			hit_label.visible = false

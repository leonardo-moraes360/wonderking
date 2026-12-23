class_name FieldMob
extends Area2D

## Entidade genérica e orientada a dados para monstros de campo do Wonder King
## (Mapas 301/302/303+: Puma Amarelo, Puma Folha, Puma Azul, Puma Vermelho,
## Estátua do Tigre e retrocompatível com Espantalho).
##
## Compatível com a API do ScarecrowMob usada por TutorialWorld + Protocolo v1.2.1:
##   - setup(entry: Dictionary)
##   - get_object_id() -> int
##   - is_alive() -> bool
##   - apply_damaged(dmg, new_hp, new_max_hp, is_crit)
##   - apply_die()
##   - apply_respawn(x, y, new_hp, new_max_hp)
##   - apply_server_move(x, y, vel_x=0.0, facing=0, state="")
##   - apply_server_attack(facing=0)
##   - signal clicked(object_id: int, world_pos: Vector2)

signal clicked(object_id: int, world_pos: Vector2)

const FONT_DMG_ENEMY: Font = preload("res://assets/fonts/bitmap/font_dmg_enemy.fnt")
const FONT_DMG_NORMAL: Font = preload("res://assets/fonts/bitmap/font_dmg_normal.fnt")
const FONT_DMG_CRIT: Font = preload("res://assets/fonts/bitmap/font_dmg_crit.fnt")
const FX_HIT_SPARK: Texture2D = preload("res://assets/fx/fx_hit_spark.png")
const FALLBACK_FRAMES: SpriteFrames = preload("res://assets/mobs/mob_yellow_puma.tres")
const TEX_KEYCAP_CTRL: Texture2D = preload("res://assets/ui/tutorial/keycap_ctrl.png")
const TEX_ARROW_DOWN: Texture2D = preload("res://assets/ui/tutorial/arrow_dock_down.png")
const FONT_UI_DISPLAY: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")

const DEFAULT_MOB_SPRITES := {
	20: "res://assets/npcs/mob_scarecrow_anim.tres",
	21: "res://assets/mobs/mob_yellow_puma.tres",
	63: "res://assets/mobs/mob_blue_puma.tres",
	64: "res://assets/mobs/mob_red_puma.tres",
	74: "res://assets/mobs/mob_leaf_puma.tres",
	510: "res://assets/mobs/mob_tiger_statue.tres",
}

const DEFAULT_MOB_NAMES_PTBR := {
	20: "Espantalho",
	21: "Puma Amarelo",
	63: "Puma Azul",
	64: "Puma Vermelho",
	74: "Puma Folha",
	276: "Pedra de Magia Negra",
	510: "Estátua do Tigre",
}

const STATIONARY_MOB_IDS := {
	20: true,
	276: true,
	510: true,
}

@onready var mob_sprite: AnimatedSprite2D = %MobSprite
@onready var hp_bar: ProgressBar = %HpBar
@onready var name_label: Label = %NameLabel
@onready var hit_label: Label = %HitLabel
@onready var collision_shape: CollisionShape2D = %CollisionShape2D

var object_id: int = 0
var mob_id: int = 21
var mob_name_ptbr: String = "Puma Amarelo"
var mob_level: int = 1
var is_mission_target: bool = false
var hide_level: bool = false
var hp: int = 35
var max_hp: int = 35

const SERVER_MOVE_TIMEOUT_MSEC := 2500
const SERVER_SNAP_DISTANCE := 180.0
const FIELD_MOB_Z_INDEX := 6
const MOBILE_GROUND_LIFT_Y := 7.0

var _alive: bool = true
var _flash_timer: float = 0.0
var _hit_label_timer: float = 0.0
var _attack_timer: float = 0.0
var _die_tween: Tween = null
var _attack_lunge_tween: Tween = null
var _ctrl_keycap: Sprite2D = null
var _ctrl_base_y: float = -122.0
var _ctrl_bob_time: float = 0.0
var _is_targeted: bool = false
var _target_triangle: Node2D = null
var _target_tri_base_y: float = -56.0
var _mission_attack_prompt: Node2D = null
var _mission_prompt_base_y: float = -88.0

var _sprite_w: float = 48.0
var _sprite_h: float = 32.0
var _hitbox_w: float = 60.0
var _hitbox_h: float = 46.0
var _ground_lift_y: float = MOBILE_GROUND_LIFT_Y

# Patrulha suave local / interpolação autoritativa vinda do servidor (mob.move v1.2.1)
var _spawn_pos: Vector2 = Vector2.ZERO
var _patrol_enabled: bool = true
var _patrol_speed: float = 48.0
var _patrol_min_x: float = 0.0
var _patrol_max_x: float = 0.0
var _patrol_dir: int = 1
var _patrol_state: String = "idle"
var _patrol_timer: float = 1.2
var _server_driven: bool = false
var _server_target_pos: Vector2 = Vector2.ZERO
var _server_vel_x: float = 0.0
var _server_state: String = ""
var _last_server_move_msec: int = 0


func _ready() -> void:
	z_index = FIELD_MOB_Z_INDEX
	input_pickable = true
	mob_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	hit_label.visible = false
	input_event.connect(_on_input_event)
	mouse_entered.connect(_on_mouse_entered)
	mouse_exited.connect(_on_mouse_exited)


func _exit_tree() -> void:
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)


func _is_player_ranged() -> bool:
	if GameState != null and GameState.self_player is Dictionary:
		var cid := int(GameState.self_player.get("class_id", 1))
		return cid == 2 or cid == 4
	return false


func _on_mouse_entered() -> void:
	if not _alive or CursorManager == null:
		return
	var cursor_kind := CursorManager.CursorType.SHOOT if _is_player_ranged() else CursorManager.CursorType.SWORD
	CursorManager.set_world_hover_cursor(cursor_kind, self)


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
	mob_id = int(data.get("mob_id", data.get("npc_id", data.get("id", 21))))

	var def: Dictionary = {}
	if GameState != null and GameState.has_method("get_npc_def"):
		def = GameState.get_npc_def(mob_id)

	var raw_name := str(data.get("name_ptbr", data.get("name", def.get("name_ptbr", ""))))
	if DEFAULT_MOB_NAMES_PTBR.has(mob_id):
		if raw_name.is_empty() or raw_name == "Scarecrow" or raw_name == "Yellow Puma" or raw_name == "Leaf Puma" or raw_name == "Blue Puma" or raw_name == "Red Puma" or raw_name == "Tiger Statue" or raw_name == "Black Magic Stone":
			raw_name = str(DEFAULT_MOB_NAMES_PTBR[mob_id])
	elif raw_name.is_empty() and GameState != null and GameState.monsterbook_catalog.has(mob_id):
		var mb_entry: Variant = GameState.monsterbook_catalog.get(mob_id)
		if mb_entry is Dictionary:
			raw_name = str(mb_entry.get("name_ptbr", ""))
	if raw_name.is_empty():
		raw_name = "Monstro %d" % mob_id
	mob_name_ptbr = raw_name

	var raw_lv := int(data.get("level", def.get("level", 1)))
	mob_level = maxi(0, raw_lv)
	is_mission_target = bool(data.get("is_mission_target", false)) or (mob_id == 276)
	hide_level = bool(data.get("hide_level", false)) or (mob_id == 276) or (raw_lv <= 0)
	# Paridade 2010 (frame_376319 / frame_841925): sem nameplate de texto estático sobre mobs de campo ou Espantalhos
	name_label.text = ""
	name_label.visible = false

	max_hp = maxi(1, int(data.get("max_hp", data.get("hp", def.get("hp", 35)))))
	hp = clampi(int(data.get("hp", max_hp)), 0, max_hp)
	_alive = bool(data.get("alive", hp > 0))

	var px := float(data.get("x", 1850.0))
	var py := float(data.get("y", data.get("foothold_y", 562.0)))
	global_position = Vector2(px, py)
	_spawn_pos = global_position
	_server_target_pos = global_position
	_server_driven = false
	_server_vel_x = 0.0
	_server_state = ""
	_last_server_move_msec = 0
	_cancel_attack_lunge()

	# Carrega SpriteFrames data-driven (prioridade: payload -> def -> mapa estático -> fallback limpo)
	var sprite_path := str(data.get("sprite", def.get("sprite", DEFAULT_MOB_SPRITES.get(mob_id, ""))))
	var frames: SpriteFrames = null
	if not sprite_path.is_empty() and ResourceLoader.exists(sprite_path):
		var loaded: Resource = load(sprite_path)
		if loaded is SpriteFrames:
			frames = loaded as SpriteFrames
	if frames == null:
		frames = FALLBACK_FRAMES
	mob_sprite.sprite_frames = frames
	mob_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST

	_configure_geometry(frames, def)
	_configure_patrol(data, def)
	_sync_visuals()
	if _alive:
		_play_anim("idle")


func _get_sprite_base_pos() -> Vector2:
	return Vector2(0.0, -_sprite_h * 0.5 - _ground_lift_y)


func _configure_geometry(frames: SpriteFrames, def: Dictionary) -> void:
	var frame_size := Vector2(48.0, 32.0)
	var sample_anim := "idle" if frames.has_animation("idle") else ("default" if frames.has_animation("default") else "")
	if not sample_anim.is_empty() and frames.get_frame_count(sample_anim) > 0:
		var tex := frames.get_frame_texture(sample_anim, 0)
		if tex != null:
			frame_size = tex.get_size()

	_sprite_w = maxf(24.0, frame_size.x)
	_sprite_h = maxf(24.0, frame_size.y)
	_hitbox_w = maxf(48.0, float(def.get("hitbox_w", _sprite_w + 14.0)))
	_hitbox_h = maxf(42.0, float(def.get("hitbox_h", _sprite_h + 10.0)))
	_ground_lift_y = 0.0 if STATIONARY_MOB_IDS.has(mob_id) else MOBILE_GROUND_LIFT_Y

	# Pés alinhados sobre a linha de grama (z_index=6 acima da folhagem 1..2, sem afundar)
	z_index = FIELD_MOB_Z_INDEX
	mob_sprite.position = _get_sprite_base_pos()

	var rect := RectangleShape2D.new()
	rect.size = Vector2(_hitbox_w, _hitbox_h)
	collision_shape.shape = rect
	collision_shape.position = Vector2(0.0, -_hitbox_h * 0.5 - _ground_lift_y)

	var top_y := -_sprite_h - _ground_lift_y - 10.0
	hp_bar.offset_left = -24.0
	hp_bar.offset_right = 24.0
	hp_bar.offset_top = top_y - 6.0
	hp_bar.offset_bottom = top_y

	name_label.offset_left = -76.0
	name_label.offset_right = 76.0
	name_label.offset_top = 4.0
	name_label.offset_bottom = 24.0

	_ensure_target_triangle(top_y - 14.0)
	if is_mission_target:
		_ensure_mission_attack_prompt(top_y - 46.0)
	elif _mission_attack_prompt != null:
		_mission_attack_prompt.visible = false
	if mob_id == 20:
		_ensure_scarecrow_ctrl_keycap()
	elif _ctrl_keycap != null:
		_ctrl_keycap.visible = false


func _ensure_mission_attack_prompt(prompt_y: float) -> void:
	# Paridade 2010 (frame_5809804): "ATAQUE" laranja em destaque + seta laranja para baixo acima do alvo de missão
	if _mission_attack_prompt == null:
		_mission_attack_prompt = Node2D.new()
		_mission_attack_prompt.name = "MissionAttackPrompt"
		_mission_attack_prompt.z_index = 20

		var lbl := Label.new()
		lbl.text = "ATAQUE"
		lbl.position = Vector2(-68.0, -34.0)
		lbl.size = Vector2(136.0, 28.0)
		lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lbl.add_theme_font_override("font", FONT_UI_DISPLAY)
		lbl.add_theme_font_size_override("font_size", 22)
		lbl.add_theme_color_override("font_color", Color(1.0, 0.56, 0.06, 1.0))
		lbl.add_theme_color_override("font_outline_color", Color(0.14, 0.04, 0.01, 1.0))
		lbl.add_theme_constant_override("outline_size", 6)
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_mission_attack_prompt.add_child(lbl)

		var arr := Sprite2D.new()
		arr.texture = TEX_ARROW_DOWN
		arr.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		arr.position = Vector2(0.0, 12.0)
		arr.scale = Vector2(0.46, 0.46)
		arr.modulate = Color(1.0, 0.62, 0.14, 1.0)
		_mission_attack_prompt.add_child(arr)
		add_child(_mission_attack_prompt)
	_mission_prompt_base_y = prompt_y
	_mission_attack_prompt.position = Vector2(0.0, _mission_prompt_base_y)
	_mission_attack_prompt.visible = _alive and is_mission_target


func _ensure_target_triangle(tri_y: float) -> void:
	if _target_triangle == null:
		_target_triangle = Node2D.new()
		_target_triangle.name = "TargetTriangle"
		_target_triangle.z_index = 18
		var out_tri := Polygon2D.new()
		out_tri.color = Color(0.16, 0.02, 0.02, 0.98)
		out_tri.polygon = PackedVector2Array([Vector2(-8, -8), Vector2(8, -8), Vector2(0, 4)])
		var in_tri := Polygon2D.new()
		in_tri.color = Color(0.96, 0.16, 0.14, 1.0)
		in_tri.polygon = PackedVector2Array([Vector2(-6, -6.5), Vector2(6, -6.5), Vector2(0, 2)])
		_target_triangle.add_child(out_tri)
		_target_triangle.add_child(in_tri)
		add_child(_target_triangle)
	_target_tri_base_y = tri_y
	_target_triangle.position = Vector2(0.0, _target_tri_base_y)
	_target_triangle.visible = _alive and _is_targeted


func set_targeted(targeted: bool) -> void:
	_is_targeted = targeted and _alive
	if _target_triangle != null:
		_target_triangle.visible = _is_targeted
	hp_bar.visible = _alive and (_is_targeted or hp < max_hp)


func _ensure_scarecrow_ctrl_keycap() -> void:
	if _ctrl_keycap == null:
		_ctrl_keycap = Sprite2D.new()
		_ctrl_keycap.name = "CtrlKeycapPrompt"
		_ctrl_keycap.texture = TEX_KEYCAP_CTRL
		_ctrl_keycap.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		_ctrl_keycap.scale = Vector2(0.44, 0.44)
		_ctrl_keycap.z_index = 14
		add_child(_ctrl_keycap)
	_ctrl_base_y = -_sprite_h - _ground_lift_y - 34.0
	_ctrl_keycap.position = Vector2(0.0, _ctrl_base_y)
	_ctrl_keycap.visible = _alive


func _configure_patrol(data: Dictionary, def: Dictionary) -> void:
	var stationary := STATIONARY_MOB_IDS.has(mob_id)
	_patrol_enabled = bool(def.get("patrol_enabled", not stationary))
	if data.has("patrol_enabled"):
		_patrol_enabled = bool(data.get("patrol_enabled"))
	if not mob_sprite.sprite_frames.has_animation("walk"):
		_patrol_enabled = false

	_patrol_speed = clampf(float(def.get("patrol_speed", 48.0)), 18.0, 120.0)
	var p_range := maxf(32.0, float(def.get("patrol_range", 110.0)))
	var fh_left := float(data.get("foothold_left", _spawn_pos.x - p_range))
	var fh_right := float(data.get("foothold_right", _spawn_pos.x + p_range))
	if fh_right <= fh_left + 16.0:
		fh_left = _spawn_pos.x - p_range
		fh_right = _spawn_pos.x + p_range

	_patrol_min_x = maxf(fh_left + 20.0, _spawn_pos.x - p_range)
	_patrol_max_x = minf(fh_right - 20.0, _spawn_pos.x + p_range)
	if _patrol_max_x <= _patrol_min_x + 12.0:
		_patrol_enabled = false

	_patrol_dir = 1 if (object_id % 2 == 0) else -1
	_patrol_state = "idle"
	_patrol_timer = 0.6 + float(object_id % 5) * 0.35


func _play_anim(anim_name: String) -> void:
	if mob_sprite == null or mob_sprite.sprite_frames == null:
		return
	var target := anim_name
	if not mob_sprite.sprite_frames.has_animation(target):
		if mob_sprite.sprite_frames.has_animation("idle"):
			target = "idle"
		elif mob_sprite.sprite_frames.has_animation("default"):
			target = "default"
		else:
			return
	if mob_sprite.animation != target or not mob_sprite.is_playing():
		mob_sprite.play(target)


func get_object_id() -> int:
	return object_id


func get_mob_id() -> int:
	return mob_id


func is_alive() -> bool:
	return _alive


func get_hitbox_rect_world() -> Rect2:
	return Rect2(
		global_position.x - _hitbox_w * 0.5,
		global_position.y - _hitbox_h - _ground_lift_y,
		_hitbox_w,
		_hitbox_h
	)


func _cancel_attack_lunge() -> void:
	if _attack_lunge_tween != null and _attack_lunge_tween.is_valid():
		_attack_lunge_tween.kill()
		_attack_lunge_tween = null
	if mob_sprite != null:
		mob_sprite.position = _get_sprite_base_pos()


func apply_server_move(x: float, y: float, vel_x: float = 0.0, facing: int = 0, state: String = "") -> void:
	if not _alive:
		return
	var target := Vector2(x, y)
	var prev_pos := global_position
	_server_driven = true
	_last_server_move_msec = Time.get_ticks_msec()
	_server_target_pos = target
	_server_vel_x = vel_x
	_server_state = state.strip_edges().to_lower()

	if prev_pos.distance_to(target) > SERVER_SNAP_DISTANCE:
		global_position = target

	if facing != 0:
		mob_sprite.flip_h = facing > 0
	elif absf(vel_x) > 1.0:
		mob_sprite.flip_h = vel_x > 0.0
	elif absf(target.x - prev_pos.x) > 1.0:
		mob_sprite.flip_h = target.x > prev_pos.x

	if _flash_timer <= 0.0 and _attack_timer <= 0.0:
		if _server_state == "attack":
			_play_anim("attack")
		elif _server_state == "walk" or _server_state == "move" or _server_state == "chase" or _server_state == "patrol" or absf(vel_x) > 2.0 or global_position.distance_to(_server_target_pos) > 3.0:
			_play_anim("walk")
		elif _server_state == "idle":
			_play_anim("idle")


func apply_server_attack(facing: int = 0) -> void:
	if not _alive:
		return
	if facing != 0:
		mob_sprite.flip_h = facing > 0
	_attack_timer = 0.42
	_cancel_attack_lunge()

	var has_attack_anim := mob_sprite.sprite_frames != null and mob_sprite.sprite_frames.has_animation("attack")
	if has_attack_anim:
		_play_anim("attack")
	else:
		# Fallback visual limpo (lunge breve + brilho) para mobs sem track de ataque dedicado
		var dir_sign := 1.0 if mob_sprite.flip_h else -1.0
		var base_pos := _get_sprite_base_pos()
		mob_sprite.modulate = Color(1.0, 0.90, 0.68, 1.0)
		_attack_lunge_tween = create_tween()
		_attack_lunge_tween.tween_property(mob_sprite, "position", base_pos + Vector2(dir_sign * 8.0, -3.0), 0.10)
		_attack_lunge_tween.tween_property(mob_sprite, "position", base_pos, 0.16)
		_attack_lunge_tween.parallel().tween_property(mob_sprite, "modulate", Color.WHITE, 0.18)


func apply_move(x: float, y: float, facing: int = 0) -> void:
	apply_server_move(x, y, 0.0, facing, "")


func apply_attack(facing: int = 0) -> void:
	apply_server_attack(facing)


func apply_damaged(dmg: int, new_hp: int, new_max_hp: int, is_crit: bool) -> void:
	max_hp = maxi(1, new_max_hp)
	hp = clampi(new_hp, 0, max_hp)
	hp_bar.max_value = max_hp
	hp_bar.value = hp

	_play_anim("hit")
	_flash_timer = 0.24
	mob_sprite.modulate = Color(1.0, 0.45, 0.45)

	hit_label.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	hit_label.add_theme_font_override("font", FONT_DMG_CRIT if is_crit else FONT_DMG_ENEMY)
	hit_label.add_theme_font_size_override("font_size", 32)
	hit_label.add_theme_color_override("font_color", Color.WHITE)
	hit_label.text = "- %d" % absi(dmg)
	hit_label.position = Vector2(-52.0, -_sprite_h - _ground_lift_y - 46.0)
	hit_label.visible = true
	_hit_label_timer = 0.65
	if mob_id == 20:
		hp_bar.visible = _alive and hp < max_hp

	if AudioManager != null:
		AudioManager.play_sfx("mob_hit", -3.0, randf_range(0.92, 1.08))
	_spawn_hit_spark(is_crit)


func _spawn_hit_spark(is_crit: bool) -> void:
	var spark := Sprite2D.new()
	spark.texture = FX_HIT_SPARK
	spark.position = Vector2(randf_range(-10.0, 10.0), -_sprite_h * 0.55 - _ground_lift_y + randf_range(-6.0, 6.0))
	spark.rotation = randf_range(-0.6, 0.6)
	var base_s := 1.22 if is_crit else 0.92
	spark.scale = Vector2(base_s * 0.45, base_s * 0.45)
	spark.modulate = Color(1.0, 0.95, 0.85, 1.0) if not is_crit else Color(1.0, 0.92, 0.65, 1.0)
	spark.z_index = 20
	var mat := CanvasItemMaterial.new()
	mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	spark.material = mat
	add_child(spark)

	var tw := spark.create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_EXPO).set_ease(Tween.EASE_OUT)
	tw.tween_property(spark, "scale", Vector2(base_s * 1.2, base_s * 1.2), 0.24)
	tw.tween_property(spark, "rotation", spark.rotation + randf_range(-0.35, 0.35), 0.24)
	tw.tween_property(spark, "modulate:a", 0.0, 0.19).set_delay(0.05)
	tw.chain().tween_callback(spark.queue_free)


func apply_die() -> void:
	_alive = false
	_is_targeted = false
	if _target_triangle != null:
		_target_triangle.visible = false
	if _mission_attack_prompt != null:
		_mission_attack_prompt.visible = false
	hp = 0
	hp_bar.value = 0
	_attack_timer = 0.0
	_cancel_attack_lunge()
	collision_shape.set_deferred("disabled", true)
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)

	if _die_tween != null and _die_tween.is_valid():
		_die_tween.kill()

	if mob_sprite.sprite_frames != null and mob_sprite.sprite_frames.has_animation("die"):
		_play_anim("die")
		hp_bar.visible = false
		name_label.visible = false
		_die_tween = create_tween()
		_die_tween.tween_interval(0.32)
		_die_tween.tween_property(mob_sprite, "modulate:a", 0.0, 0.30)
		_die_tween.tween_callback(func() -> void:
			if not _alive:
				visible = false
		)
	else:
		visible = false


func apply_respawn(x: float, y: float, new_hp: int, new_max_hp: int) -> void:
	if _die_tween != null and _die_tween.is_valid():
		_die_tween.kill()
		_die_tween = null

	global_position = Vector2(x, y)
	_spawn_pos = global_position
	_server_target_pos = global_position
	_server_driven = false
	_server_vel_x = 0.0
	_server_state = ""
	_last_server_move_msec = 0
	_cancel_attack_lunge()
	max_hp = maxi(1, new_max_hp)
	hp = clampi(new_hp, 1, max_hp)
	_alive = true
	_flash_timer = 0.0
	_attack_timer = 0.0
	mob_sprite.modulate = Color(1.0, 1.0, 1.0, 0.0)
	_sync_visuals()
	_play_anim("idle")

	var fade_in := create_tween()
	fade_in.tween_property(mob_sprite, "modulate:a", 1.0, 0.24)


func _sync_visuals() -> void:
	visible = _alive
	hp_bar.visible = _alive and (_is_targeted or hp < max_hp)
	name_label.visible = false
	if _target_triangle != null:
		_target_triangle.visible = _alive and _is_targeted
	if _mission_attack_prompt != null:
		_mission_attack_prompt.visible = _alive and is_mission_target
	if _ctrl_keycap != null:
		_ctrl_keycap.visible = _alive and mob_id == 20
	collision_shape.set_deferred("disabled", not _alive)
	hp_bar.max_value = max_hp
	hp_bar.value = hp


func _process(delta: float) -> void:
	if _alive and ((_ctrl_keycap != null and _ctrl_keycap.visible) or (_target_triangle != null and _target_triangle.visible) or (_mission_attack_prompt != null and _mission_attack_prompt.visible)):
		_ctrl_bob_time += delta
		if _ctrl_keycap != null and _ctrl_keycap.visible:
			_ctrl_keycap.position.y = _ctrl_base_y + sin(_ctrl_bob_time * 3.0 + float(object_id) * 0.7) * 2.5
		if _target_triangle != null and _target_triangle.visible:
			_target_triangle.position.y = _target_tri_base_y + sin(_ctrl_bob_time * 6.0) * 2.2
		if _mission_attack_prompt != null and _mission_attack_prompt.visible:
			_mission_attack_prompt.position.y = _mission_prompt_base_y + sin(_ctrl_bob_time * 5.0) * 4.0

	if _flash_timer > 0.0:
		_flash_timer -= delta
		if _flash_timer <= 0.0:
			mob_sprite.modulate = Color.WHITE
			if _alive and _attack_timer <= 0.0:
				_play_anim("walk" if _patrol_state == "walk" else "idle")

	if _attack_timer > 0.0:
		_attack_timer -= delta
		if _attack_timer <= 0.0 and _alive and _flash_timer <= 0.0:
			mob_sprite.modulate = Color.WHITE
			mob_sprite.position = _get_sprite_base_pos()
			var resume_walk := (_server_driven and (absf(_server_vel_x) > 2.0 or global_position.distance_to(_server_target_pos) > 3.0)) or (not _server_driven and _patrol_state == "walk")
			_play_anim("walk" if resume_walk else "idle")

	if _hit_label_timer > 0.0:
		_hit_label_timer -= delta
		hit_label.position.y -= 28.0 * delta
		if _hit_label_timer <= 0.0:
			hit_label.visible = false

	if not _alive or _flash_timer > 0.0 or _attack_timer > 0.0:
		return

	if _server_driven:
		var elapsed_since_server := Time.get_ticks_msec() - _last_server_move_msec
		if elapsed_since_server < SERVER_MOVE_TIMEOUT_MSEC:
			var dist := global_position.distance_to(_server_target_pos)
			if dist > SERVER_SNAP_DISTANCE:
				global_position = _server_target_pos
				_play_anim("walk" if absf(_server_vel_x) > 2.0 else "idle")
			elif dist > 2.0:
				var move_speed := maxf(absf(_server_vel_x), maxf(_patrol_speed * 2.0, 120.0))
				global_position = global_position.move_toward(_server_target_pos, move_speed * delta)
				_play_anim("walk")
			else:
				global_position = _server_target_pos
				if _server_state == "walk" or _server_state == "move" or _server_state == "chase" or absf(_server_vel_x) > 2.0:
					_play_anim("walk")
				else:
					_play_anim("idle")
			return
		# Timeout (> 2.5s sem mob.move): retoma fallback suave de patrulha local
		_server_driven = false
		_server_vel_x = 0.0
		_server_state = ""

	if _patrol_enabled:
		_step_local_patrol(delta)


func _step_local_patrol(delta: float) -> void:
	_patrol_timer -= delta
	if _patrol_state == "idle":
		_play_anim("idle")
		if _patrol_timer <= 0.0:
			_patrol_state = "walk"
			_patrol_timer = randf_range(1.4, 2.8)
			if global_position.x <= _patrol_min_x + 4.0:
				_patrol_dir = 1
			elif global_position.x >= _patrol_max_x - 4.0:
				_patrol_dir = -1
			elif randf() < 0.5:
				_patrol_dir = -_patrol_dir
	else:
		# Sprites originais dos Pumas encaram a esquerda por padrão; flip_h=true quando anda para direita
		mob_sprite.flip_h = _patrol_dir > 0
		global_position.x += float(_patrol_dir) * _patrol_speed * delta
		_play_anim("walk")
		if global_position.x <= _patrol_min_x:
			global_position.x = _patrol_min_x
			_patrol_dir = 1
			_patrol_state = "idle"
			_patrol_timer = randf_range(0.8, 1.8)
		elif global_position.x >= _patrol_max_x:
			global_position.x = _patrol_max_x
			_patrol_dir = -1
			_patrol_state = "idle"
			_patrol_timer = randf_range(0.8, 1.8)
		elif _patrol_timer <= 0.0:
			_patrol_state = "idle"
			_patrol_timer = randf_range(0.9, 2.1)

extends CharacterBody2D

## Jogador local (CharacterBody2D): física side-scrolling 60 FPS (andar, pular,
## pulo duplo, descer plataformas one-way, dash suave por velocidade + afterimages,
## ataque básico com VFX/SFX por classe contra Espantalhos).

signal jumped(is_double: bool)
signal dropped_down
signal portal_requested
signal interact_requested
signal pickup_requested
signal action_triggered(action_name: String)

const GRAVITY := 1200.0
const WALK_SPEED := 220.0
const JUMP_VELOCITY := -530.0
const DOUBLE_JUMP_VELOCITY := -490.0
const DASH_SPEED := 640.0
const DASH_DURATION := 0.16
const DASH_GHOST_INTERVAL := 0.035
const DASH_GHOST_COUNT := 4
const DASH_COOLDOWN := 0.45
# Cadência de ataque básico calibrada pela captura ao vivo 2010 (Mago ~930ms intervalo, ~365ms impacto)
const ATTACK_COOLDOWN := 0.93
const ATTACK_COOLDOWN_BY_CLASS := {
	1: 0.62, # Espadachim
	2: 0.93, # Mago (live 2010: ~930ms)
	3: 0.50, # Ladino
	4: 0.78, # Batedor
}
const ATTACK_HIT_DELAY_BY_CLASS := {
	1: 0.18,
	2: 0.365, # Mago (live 2010: ~365ms cast-to-impact)
	3: 0.14,
	4: 0.26,
}
const SYNC_INTERVAL := 0.08
const LAND_DUST_MIN_VY := 220.0

const FX_DUST_PUFF: Texture2D = preload("res://assets/fx/fx_dust_puff.png")
const FX_AIR_RING: Texture2D = preload("res://assets/fx/fx_air_ring.png")
const FX_SLASH_ARC: Texture2D = preload("res://assets/fx/fx_slash_arc.png")
const FX_MAGIC_BOLT: Texture2D = preload("res://assets/fx/fx_magic_bolt.png")
const FX_ARROW_STREAK: Texture2D = preload("res://assets/fx/fx_arrow_streak.png")
const FONT_DMG_ENEMY: Font = preload("res://assets/fonts/bitmap/font_dmg_enemy.fnt")
const FONT_DMG_HEAL: Font = preload("res://assets/fonts/bitmap/font_dmg_heal.fnt")
const FONT_DMG_MP: Font = preload("res://assets/fonts/bitmap/font_dmg_mp.fnt")

@onready var paper_doll: PaperDollAvatar = %PaperDollAvatar
@onready var name_label: Label = %NameLabel
@onready var attack_area: Area2D = %AttackArea

var facing: int = 1
var map_bounds: Vector2 = Vector2(2468, 825)
var safe_spawn: Vector2 = Vector2(151, 606)
var hud_ref: Node = null

var _jumps_used: int = 0
var _drop_timer: float = 0.0
var _dash_cd: float = 0.0
var _dash_timer: float = 0.0
var _dash_dir: int = 1
var _dash_ghost_timer: float = 0.0
var _dash_ghosts_left: int = 0
var _attack_cd: float = 0.0
var _attack_anim_timer: float = 0.0
var _dash_anim_timer: float = 0.0
var _sync_timer: float = 0.0
var _current_anim_set: String = ""
var _last_sent_pos: Vector2 = Vector2.ZERO
var _last_sent_state: String = ""
var _can_use_portal: bool = false
var _allow_drop_through: bool = true
var _was_on_floor: bool = false
var _prev_vy: float = 0.0
var _rest_aura_node: Node2D = null
var _last_known_hp: int = -1
var _last_known_mp: int = -1


func _ready() -> void:
	floor_max_angle = deg_to_rad(50.0)
	floor_snap_length = 8.0
	_apply_appearance()
	_apply_transformation()
	_on_rest_state_changed(GameState.is_resting)
	_on_death_state_changed(GameState.is_dead)
	_switch_anim("sit" if GameState.is_resting else "stance")
	_last_known_hp = int(GameState.self_player.get("hp", -1))
	_last_known_mp = int(GameState.self_player.get("mp", -1))
	if not GameState.inventory_updated.is_connected(_apply_appearance):
		GameState.inventory_updated.connect(_apply_appearance)
	if not GameState.monsterbook_updated.is_connected(_apply_transformation):
		GameState.monsterbook_updated.connect(_apply_transformation)
	if not GameState.rest_state_changed.is_connected(_on_rest_state_changed):
		GameState.rest_state_changed.connect(_on_rest_state_changed)
	if not GameState.death_state_changed.is_connected(_on_death_state_changed):
		GameState.death_state_changed.connect(_on_death_state_changed)
	if not GameState.state_updated.is_connected(_check_vitals_recovery):
		GameState.state_updated.connect(_check_vitals_recovery)
	if not GameState.stats_updated.is_connected(_check_vitals_recovery):
		GameState.stats_updated.connect(_check_vitals_recovery)


func _exit_tree() -> void:
	if GameState.inventory_updated.is_connected(_apply_appearance):
		GameState.inventory_updated.disconnect(_apply_appearance)
	if GameState.monsterbook_updated.is_connected(_apply_transformation):
		GameState.monsterbook_updated.disconnect(_apply_transformation)
	if GameState.rest_state_changed.is_connected(_on_rest_state_changed):
		GameState.rest_state_changed.disconnect(_on_rest_state_changed)
	if GameState.death_state_changed.is_connected(_on_death_state_changed):
		GameState.death_state_changed.disconnect(_on_death_state_changed)
	if GameState.state_updated.is_connected(_check_vitals_recovery):
		GameState.state_updated.disconnect(_check_vitals_recovery)
	if GameState.stats_updated.is_connected(_check_vitals_recovery):
		GameState.stats_updated.disconnect(_check_vitals_recovery)
	_clear_rest_aura()


func _check_vitals_recovery() -> void:
	var cur_hp := int(GameState.self_player.get("hp", -1))
	var cur_mp := int(GameState.self_player.get("mp", -1))
	if _last_known_hp >= 0 and cur_hp > _last_known_hp:
		show_recovery_float(cur_hp - _last_known_hp, "hp")
	if _last_known_mp >= 0 and cur_mp > _last_known_mp:
		show_recovery_float(cur_mp - _last_known_mp, "mp")
	if cur_hp >= 0:
		_last_known_hp = cur_hp
	if cur_mp >= 0:
		_last_known_mp = cur_mp


func show_recovery_float(amount: int, kind: String) -> void:
	if amount <= 0:
		return
	var parent_node := get_parent()
	if parent_node == null:
		return
	var is_mp := (kind == "mp")
	var popup := Label.new()
	popup.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	popup.add_theme_font_override("font", FONT_DMG_MP if is_mp else FONT_DMG_HEAL)
	popup.add_theme_font_size_override("font_size", 22)
	popup.add_theme_color_override("font_color", Color.WHITE)
	popup.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0))
	popup.add_theme_constant_override("outline_size", 0)
	popup.text = "%d" % amount
	popup.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	popup.size = Vector2(120, 28)
	popup.pivot_offset = Vector2(60, 14)
	var y_off := -122.0 if is_mp else -102.0
	var x_off := 12.0 if is_mp else -12.0
	popup.global_position = global_position + Vector2(-60.0 + x_off, y_off)
	popup.z_index = 34
	popup.scale = Vector2(1.45, 1.45)
	parent_node.add_child(popup)
	var ptw := popup.create_tween().set_parallel(true)
	ptw.set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	ptw.tween_property(popup, "scale", Vector2(1.18, 1.18), 0.16)
	ptw.tween_property(popup, "global_position:y", popup.global_position.y - 38.0, 0.90).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	ptw.tween_property(popup, "modulate:a", 0.0, 0.36).set_delay(0.54)
	ptw.chain().tween_callback(popup.queue_free)


func _unhandled_input(event: InputEvent) -> void:
	if event is InputEventKey and event.pressed and not event.echo:
		if _input_blocked():
			return
		if event.keycode == KEY_G:
			pickup_requested.emit()
			get_viewport().set_input_as_handled()
		elif event.keycode == KEY_R:
			toggle_rest()
			get_viewport().set_input_as_handled()


func configure_from_state(bounds: Vector2, spawn_pos: Vector2, hud: Node) -> void:
	map_bounds = bounds
	safe_spawn = spawn_pos
	hud_ref = hud
	_apply_appearance()


func set_portal_available(avail: bool) -> void:
	_can_use_portal = avail


func set_facing_toward(world_x: float) -> void:
	facing = 1 if world_x >= global_position.x else -1
	if paper_doll != null and paper_doll.is_node_ready():
		paper_doll.set_facing(facing)
	if attack_area != null:
		attack_area.position.x = facing * 46.0


func trigger_attack(target_world_x: float = NAN, preferred_mob_oid: int = 0) -> bool:
	if _input_blocked() or _attack_cd > 0.0:
		return false
	if not is_nan(target_world_x):
		set_facing_toward(target_world_x)
	_perform_attack(preferred_mob_oid)
	return true


func trigger_dash(target_world_x: float = NAN) -> bool:
	if _input_blocked() or _dash_cd > 0.0 or _dash_timer > 0.0:
		return false
	if not is_nan(target_world_x):
		set_facing_toward(target_world_x)
	_perform_dash()
	return true


func trigger_jump() -> bool:
	if _input_blocked():
		return false
	if _can_use_portal and is_on_floor():
		portal_requested.emit()
		return true
	if is_on_floor():
		_perform_jump(false)
		return true
	if _jumps_used < 2:
		_perform_jump(true)
		return true
	return false


func trigger_interact_or_portal() -> bool:
	if _input_blocked():
		return false
	if _can_use_portal and is_on_floor():
		portal_requested.emit()
	else:
		interact_requested.emit()
	action_triggered.emit("interact")
	return true


func trigger_pickup() -> bool:
	if _input_blocked():
		return false
	pickup_requested.emit()
	return true


func play_skill_cast(skill_id: int) -> void:
	if skill_id == GameState.SKILL_ID_REST:
		return
	cancel_rest()
	if paper_doll != null and paper_doll.is_node_ready():
		paper_doll.play_attack()
	_attack_anim_timer = 0.28


func toggle_rest() -> void:
	if GameState.is_dead:
		return
	var next_rest := not GameState.is_resting
	if NetworkClient.is_ws_connected():
		NetworkClient.send_player_rest(next_rest)
	GameState.is_resting = next_rest
	GameState.rest_state_changed.emit(next_rest)


func cancel_rest() -> void:
	if not GameState.is_resting:
		return
	GameState.is_resting = false
	GameState.rest_state_changed.emit(false)
	if NetworkClient.is_ws_connected():
		NetworkClient.send_player_rest(false)


func show_hit_feedback(damage: int) -> void:
	cancel_rest()
	if paper_doll != null and is_instance_valid(paper_doll):
		# Paridade 2010 (frame_843925): flash de impacto + piscada semitransparente de i-frames pós-dano
		paper_doll.modulate = Color(1.45, 0.50, 0.50, 0.55)
		var tw := paper_doll.create_tween()
		var base_col := Color.WHITE if not GameState.is_dead else Color(0.62, 0.62, 0.70, 0.85)
		tw.tween_property(paper_doll, "modulate", Color(1.0, 1.0, 1.0, 0.36), 0.10)
		for _b in range(5):
			tw.tween_property(paper_doll, "modulate", Color(1.0, 1.0, 1.0, 0.92), 0.09)
			tw.tween_property(paper_doll, "modulate", Color(1.0, 1.0, 1.0, 0.34), 0.09)
		tw.tween_property(paper_doll, "modulate", base_col, 0.10)
	if damage > 0:
		var parent_node := get_parent()
		if parent_node != null:
			var popup := Label.new()
			popup.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
			popup.add_theme_font_override("font", FONT_DMG_ENEMY)
			popup.add_theme_font_size_override("font_size", 16)
			popup.add_theme_color_override("font_color", Color.WHITE)
			popup.add_theme_color_override("font_shadow_color", Color(0, 0, 0, 0))
			popup.add_theme_constant_override("outline_size", 0)
			popup.text = "- %d" % damage
			popup.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			popup.size = Vector2(120, 22)
			popup.global_position = global_position + Vector2(-60.0, -96.0)
			popup.z_index = 25
			parent_node.add_child(popup)
			var ptw := popup.create_tween().set_parallel(true)
			ptw.tween_property(popup, "global_position:y", popup.global_position.y - 34.0, 0.78)
			ptw.tween_property(popup, "modulate:a", 0.0, 0.45).set_delay(0.33)
			ptw.chain().tween_callback(popup.queue_free)


func _on_rest_state_changed(resting: bool) -> void:
	if resting and not GameState.is_dead:
		_spawn_rest_aura()
		_switch_anim("sit")
	else:
		_clear_rest_aura()
		if _current_anim_set == "sit":
			_switch_anim("stance")


func _on_death_state_changed(dead: bool) -> void:
	if dead:
		_clear_rest_aura()
		velocity = Vector2.ZERO
		_dash_timer = 0.0
		if paper_doll != null and is_instance_valid(paper_doll):
			paper_doll.modulate = Color(0.62, 0.62, 0.70, 0.85)
		_switch_anim("crouch")
	else:
		if paper_doll != null and is_instance_valid(paper_doll):
			paper_doll.modulate = Color.WHITE
		_switch_anim("stance")


func _spawn_rest_aura() -> void:
	if _rest_aura_node != null and is_instance_valid(_rest_aura_node):
		return
	var spawned: Node2D = SkillVfx.spawn_rest_aura(self)
	if spawned != null:
		_rest_aura_node = spawned
		return
	var ring := Sprite2D.new()
	ring.name = "RestAuraFallback"
	ring.texture = FX_AIR_RING
	ring.position = Vector2(0.0, -6.0)
	ring.scale = Vector2(0.75, 0.24)
	ring.modulate = Color(0.55, 0.95, 0.72, 0.65)
	ring.material = _make_additive_mat()
	ring.z_index = -1
	add_child(ring)
	_rest_aura_node = ring


func _clear_rest_aura() -> void:
	if _rest_aura_node != null and is_instance_valid(_rest_aura_node):
		if _rest_aura_node.has_method("stop_rest_aura"):
			_rest_aura_node.stop_rest_aura()
		else:
			_rest_aura_node.queue_free()
	_rest_aura_node = null


func _apply_transformation() -> void:
	if paper_doll == null or not paper_doll.is_node_ready():
		return
	paper_doll.set_transformed_mob(GameState.monsterbook_transformed_mob_id)


func _apply_appearance() -> void:
	var sp := GameState.self_player
	if sp.is_empty():
		var slot_ch := GameState.get_character_in_slot(GameState.selected_slot)
		if not slot_ch.is_empty():
			sp = slot_ch
	var cname := GameState.get_self_name()
	if cname.is_empty():
		cname = str(sp.get("name", "Aventureiro"))
	if cname.is_empty():
		cname = "Aventureiro"
	name_label.text = cname

	paper_doll.configure(sp)
	paper_doll.set_facing(facing)


func _input_blocked() -> bool:
	if GameState.is_dead:
		return true
	if hud_ref != null:
		if hud_ref.has_method("is_chat_focused") and hud_ref.is_chat_focused():
			return true
		if hud_ref.has_method("is_modal_open") and hud_ref.is_modal_open():
			return true
	return false


func _physics_process(delta: float) -> void:
	if _dash_cd > 0.0:
		_dash_cd -= delta
	if _attack_cd > 0.0:
		_attack_cd -= delta
	if _attack_anim_timer > 0.0:
		_attack_anim_timer -= delta
	if _dash_anim_timer > 0.0:
		_dash_anim_timer -= delta

	# Restaura colisão com plataformas one-way (layer 3 -> bit value 4)
	if _drop_timer > 0.0:
		_drop_timer -= delta
		if _drop_timer <= 0.0:
			set_collision_mask_value(3, true)

	var blocked := _input_blocked()
	var move_dir := 0.0
	if not blocked:
		move_dir = Input.get_axis("move_left", "move_right")

	var is_dashing := _dash_timer > 0.0
	if is_dashing:
		_dash_timer -= delta
		velocity.x = float(_dash_dir) * DASH_SPEED
		velocity.y = minf(velocity.y, 0.0)
		_dash_ghost_timer += delta
		while _dash_ghost_timer >= DASH_GHOST_INTERVAL and _dash_ghosts_left > 0:
			_dash_ghost_timer -= DASH_GHOST_INTERVAL
			_dash_ghosts_left -= 1
			_spawn_afterimage_ghost()
		if _dash_timer <= 0.0:
			_dash_timer = 0.0
			velocity.x = float(_dash_dir) * WALK_SPEED * 0.65
	else:
		if move_dir != 0.0:
			if GameState.is_resting:
				cancel_rest()
			facing = 1 if move_dir > 0.0 else -1
			velocity.x = move_dir * WALK_SPEED
		else:
			velocity.x = move_toward(velocity.x, 0.0, WALK_SPEED * 12.0 * delta)

		# Gravidade
		if not is_on_floor():
			velocity.y += GRAVITY * delta
			velocity.y = minf(velocity.y, 900.0)
		else:
			_jumps_used = 0

	var crouching := false
	if not blocked:
		# Portal ou Pulo / Pulo Duplo (E abre Informações do Personagem e Enter abre Chat no HUD)
		if Input.is_action_just_pressed("jump"):
			if _can_use_portal and is_on_floor() and not Input.is_action_pressed("down"):
				portal_requested.emit()
			elif Input.is_action_pressed("down") and is_on_floor():
				_try_drop_through()
			elif is_on_floor():
				_perform_jump(false)
			elif _jumps_used < 2:
				_perform_jump(true)

		# Pressionar [↓] em plataforma one-way desce diretamente (passo 5 do tutorial)
		if Input.is_action_just_pressed("down") and is_on_floor():
			if _is_standing_on_one_way():
				_try_drop_through()
		if Input.is_action_pressed("down") and is_on_floor() and move_dir == 0.0 and _dash_timer <= 0.0:
			crouching = true

		# Dash ([Shift] / [X]) — impulso contínuo de velocidade + rastros afterimage
		if Input.is_action_just_pressed("dash") and _dash_cd <= 0.0 and _dash_timer <= 0.0:
			_perform_dash()

		# Ataque básico ([Ctrl] / [Z] / [J])
		if Input.is_action_just_pressed("attack") and _attack_cd <= 0.0:
			_perform_attack()

	_prev_vy = velocity.y
	move_and_slide()

	# Poeira sutil de aterrissagem após queda
	var now_on_floor := is_on_floor()
	if now_on_floor and not _was_on_floor and _prev_vy > LAND_DUST_MIN_VY:
		_spawn_jump_dust(0.75)
	_was_on_floor = now_on_floor

	# Limites seguros do mapa
	global_position.x = clampf(global_position.x, 24.0, maxf(64.0, map_bounds.x - 24.0))
	if global_position.y > map_bounds.y + 120.0:
		global_position = safe_spawn
		velocity = Vector2.ZERO
		_dash_timer = 0.0

	# Atualiza orientação, animação e hitbox
	paper_doll.set_facing(facing)
	attack_area.position.x = facing * 46.0

	var state_name := _resolve_state_name(crouching)
	_switch_anim(state_name)

	# Sincronização de rede throttled
	_sync_timer += delta
	var moved_far := global_position.distance_squared_to(_last_sent_pos) > 4.0
	var state_changed := state_name != _last_sent_state
	if (_sync_timer >= SYNC_INTERVAL and (moved_far or state_changed)) or (state_changed and _sync_timer >= 0.03):
		_sync_timer = 0.0
		_last_sent_pos = global_position
		_last_sent_state = state_name
		GameState.self_player["x"] = global_position.x
		GameState.self_player["y"] = global_position.y
		if NetworkClient.is_ws_connected():
			NetworkClient.send_player_move(
				global_position.x,
				global_position.y,
				velocity.x,
				velocity.y,
				facing,
				state_name,
				crouching or GameState.is_resting
			)


func _perform_jump(is_double: bool) -> void:
	cancel_rest()
	if not is_double:
		velocity.y = JUMP_VELOCITY
		_jumps_used = 1
		if AudioManager != null:
			AudioManager.play_sfx("jump", -4.0)
		_spawn_jump_dust(1.0)
		jumped.emit(false)
		if NetworkClient.is_ws_connected():
			NetworkClient.send_message("player.jump", {
				"in_game_id": GameState.get_self_in_game_id(),
				"x": global_position.x,
				"y": global_position.y,
				"facing": facing,
				"double_jump": false,
				"drop_down": false,
				"jump_flag": 1,
			})
	else:
		velocity.y = DOUBLE_JUMP_VELOCITY
		_jumps_used = 2
		if AudioManager != null:
			AudioManager.play_sfx("jump", -3.0, 1.32)
		_spawn_double_jump_ring()
		jumped.emit(true)
		if NetworkClient.is_ws_connected():
			NetworkClient.send_message("player.jump", {
				"in_game_id": GameState.get_self_in_game_id(),
				"x": global_position.x,
				"y": global_position.y,
				"facing": facing,
				"double_jump": true,
				"drop_down": false,
				"jump_flag": 30001,
			})


func _is_standing_on_one_way() -> bool:
	# Evita queda no vazio na metade esquerda do Mapa 301 (onde não há piso inferior abaixo de x=1185)
	if GameState.current_map_id == 301 and global_position.x < 1185.0:
		return false
	for i in range(get_slide_collision_count()):
		var col := get_slide_collision(i)
		var collider := col.get_collider()
		if collider is CollisionObject2D and (collider.collision_layer & 4) != 0:
			return true
	return false


func _try_drop_through() -> void:
	if not _allow_drop_through:
		return
	if not _is_standing_on_one_way():
		return
	set_collision_mask_value(3, false)
	_drop_timer = 0.24
	global_position.y += 4.0
	velocity.y = 80.0
	dropped_down.emit()
	# Paridade 2010 (#32 #5 / #38): descida de plataforma one-way envia drop_down=true / jump_flag=10001
	if NetworkClient.is_ws_connected():
		NetworkClient.send_message("player.jump", {
			"in_game_id": GameState.get_self_in_game_id(),
			"x": global_position.x,
			"y": global_position.y,
			"facing": facing,
			"double_jump": false,
			"drop_down": true,
			"jump_flag": 10001,
		})


func _perform_dash() -> void:
	cancel_rest()
	_dash_cd = DASH_COOLDOWN
	_dash_timer = DASH_DURATION
	_dash_anim_timer = DASH_DURATION + 0.04
	_dash_dir = facing
	_dash_ghost_timer = 0.0
	_dash_ghosts_left = DASH_GHOST_COUNT - 1
	velocity.x = float(_dash_dir) * DASH_SPEED
	velocity.y = minf(velocity.y, 0.0)
	if AudioManager != null:
		AudioManager.play_sfx("dash", -3.0)
	_spawn_afterimage_ghost()
	_spawn_dash_dust(-_dash_dir)
	action_triggered.emit("dash")
	GameState.self_player["x"] = global_position.x
	GameState.self_player["y"] = global_position.y
	if NetworkClient.is_ws_connected():
		NetworkClient.send_player_dash(_dash_dir, global_position.x, global_position.y, 1)


func _get_attack_cooldown(class_id: int) -> float:
	return float(ATTACK_COOLDOWN_BY_CLASS.get(class_id, ATTACK_COOLDOWN))


func _get_attack_hit_delay(class_id: int) -> float:
	return float(ATTACK_HIT_DELAY_BY_CLASS.get(class_id, 0.20))


func _perform_attack(preferred_mob_oid: int = 0) -> void:
	cancel_rest()
	var cid := int(GameState.self_player.get("class_id", 1))
	_attack_cd = _get_attack_cooldown(cid)
	var hit_delay := _get_attack_hit_delay(cid)
	_attack_anim_timer = maxf(0.28, hit_delay + 0.06)
	attack_area.position.x = facing * 46.0
	paper_doll.play_attack()
	action_triggered.emit("attack")
	var atk_type := "melee"
	var sfx_key := "attack_melee"
	match cid:
		2:
			atk_type = "magic"
			sfx_key = "attack_magic"
		3:
			atk_type = "melee"
			sfx_key = "attack_dagger"
		4:
			atk_type = "ranged"
			sfx_key = "attack_bow"
		_:
			atk_type = "melee"
			sfx_key = "attack_melee"

	if AudioManager != null:
		AudioManager.play_sfx(sfx_key, -3.0, randf_range(0.95, 1.05))
	_spawn_attack_vfx(cid)

	if NetworkClient.is_ws_connected():
		NetworkClient.send_player_attack(global_position.x, global_position.y, facing, atk_type)

	# Agenda entrega do impacto de dano alinhada ao cast-to-hit real de 2010 (~365ms Mago)
	var cap_facing := facing
	var cap_cid := cid
	var cap_pref := preferred_mob_oid
	if hit_delay > 0.01 and is_inside_tree():
		get_tree().create_timer(hit_delay).timeout.connect(func() -> void:
			if is_instance_valid(self) and not GameState.is_dead:
				_dispatch_attack_hit(cap_cid, cap_facing, cap_pref)
		)
	else:
		_dispatch_attack_hit(cap_cid, cap_facing, cap_pref)


func _dispatch_attack_hit(cid: int, atk_facing: int, preferred_mob_oid: int) -> void:
	var hit_ids: Array[int] = []
	for area in attack_area.get_overlapping_areas():
		if area.has_method("get_object_id") and area.has_method("is_alive") and area.is_alive():
			var oid: int = area.get_object_id()
			if not hit_ids.has(oid):
				hit_ids.append(oid)

	var max_reach_x := 230.0 if cid in [2, 4] else 118.0
	var parent_node := get_parent()
	if parent_node != null:
		for sibling in parent_node.get_children():
			if sibling == self or not (sibling is Area2D):
				continue
			if not (sibling.has_method("get_object_id") and sibling.has_method("is_alive") and sibling.is_alive()):
				continue
			var oid: int = sibling.get_object_id()
			if hit_ids.has(oid):
				continue
			var rel: Vector2 = (sibling as Area2D).global_position - global_position
			var in_front := (rel.x * float(atk_facing)) >= -18.0 and absf(rel.x) <= max_reach_x
			var in_y := absf(rel.y) <= 76.0
			if (in_front and in_y) or (preferred_mob_oid > 0 and oid == preferred_mob_oid and absf(rel.x) <= max_reach_x + 30.0 and in_y):
				hit_ids.append(oid)

	for oid in hit_ids:
		if NetworkClient.is_ws_connected():
			NetworkClient.send_mob_damage(oid, 0)


func _resolve_state_name(crouching: bool) -> String:
	if GameState.is_dead:
		return "crouch"
	if _dash_timer > 0.0 or _dash_anim_timer > 0.0:
		return "run"
	if not is_on_floor():
		return "jump"
	if GameState.is_resting:
		return "sit"
	if crouching:
		return "crouch"
	if absf(velocity.x) > 15.0:
		return "walk"
	return "idle"


func _switch_anim(state_name: String) -> void:
	if state_name == _current_anim_set:
		return
	_current_anim_set = state_name
	match state_name:
		"walk", "run", "jump", "crouch", "sit":
			paper_doll.play_anim(state_name)
		_:
			paper_doll.play_anim("stance")


func _make_additive_mat() -> CanvasItemMaterial:
	var mat := CanvasItemMaterial.new()
	mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	return mat


func _spawn_afterimage_ghost() -> void:
	var parent := get_parent()
	if parent == null or paper_doll == null or not paper_doll.is_node_ready():
		return
	var ghost := Node2D.new()
	ghost.global_position = global_position
	ghost.z_index = z_index - 1
	ghost.modulate = Color(0.55, 0.92, 1.0, 0.55)

	var vroot := Node2D.new()
	vroot.scale = paper_doll.visual_root.scale
	vroot.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	ghost.add_child(vroot)

	for child in paper_doll.visual_root.get_children():
		if not (child is AnimatedSprite2D):
			continue
		var layer := child as AnimatedSprite2D
		if not layer.visible or layer.sprite_frames == null:
			continue
		if not layer.sprite_frames.has_animation(layer.animation):
			continue
		var fcount := layer.sprite_frames.get_frame_count(layer.animation)
		if fcount <= 0:
			continue
		var tex := layer.sprite_frames.get_frame_texture(layer.animation, clampi(layer.frame, 0, fcount - 1))
		if tex == null:
			continue
		var spr := Sprite2D.new()
		spr.texture = tex
		spr.position = layer.position
		spr.offset = layer.offset
		spr.centered = layer.centered
		spr.flip_h = layer.flip_h
		spr.z_index = layer.z_index
		spr.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		vroot.add_child(spr)

	parent.add_child(ghost)
	var tw := ghost.create_tween()
	tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(ghost, "modulate:a", 0.0, 0.22)
	tw.tween_callback(ghost.queue_free)


func _spawn_dash_dust(behind_dir: int) -> void:
	var parent := get_parent()
	if parent == null:
		return
	for i in range(2):
		var spr := Sprite2D.new()
		spr.texture = FX_DUST_PUFF
		spr.global_position = global_position + Vector2(float(behind_dir) * (8.0 + float(i) * 10.0), -6.0 - float(i) * 5.0)
		spr.scale = Vector2(0.55 + float(i) * 0.15, 0.45 + float(i) * 0.1)
		spr.modulate = Color(0.92, 0.97, 1.0, 0.78 - float(i) * 0.12)
		spr.z_index = z_index + 1
		parent.add_child(spr)

		var drift := Vector2(float(behind_dir) * (24.0 + float(i) * 12.0), -10.0 - float(i) * 6.0)
		var tw := spr.create_tween().set_parallel(true)
		tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
		tw.tween_property(spr, "global_position", spr.global_position + drift, 0.26)
		tw.tween_property(spr, "scale", Vector2(1.25, 0.95), 0.26)
		tw.tween_property(spr, "modulate:a", 0.0, 0.26)
		tw.chain().tween_callback(spr.queue_free)


func _spawn_jump_dust(intensity: float = 1.0) -> void:
	var parent := get_parent()
	if parent == null:
		return
	for side in [-1, 1]:
		var spr := Sprite2D.new()
		spr.texture = FX_DUST_PUFF
		spr.global_position = global_position + Vector2(float(side) * 7.0, -4.0)
		spr.scale = Vector2(0.45 * intensity, 0.35 * intensity)
		spr.modulate = Color(1.0, 0.98, 0.92, 0.78 * intensity)
		spr.z_index = z_index + 1
		parent.add_child(spr)

		var drift := Vector2(float(side) * 18.0 * intensity, -7.0 * intensity)
		var tw := spr.create_tween().set_parallel(true)
		tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
		tw.tween_property(spr, "global_position", spr.global_position + drift, 0.26)
		tw.tween_property(spr, "scale", Vector2(1.05 * intensity, 0.75 * intensity), 0.26)
		tw.tween_property(spr, "modulate:a", 0.0, 0.26)
		tw.chain().tween_callback(spr.queue_free)


func _spawn_double_jump_ring() -> void:
	var parent := get_parent()
	if parent == null:
		return
	var ring := Sprite2D.new()
	ring.texture = FX_AIR_RING
	ring.global_position = global_position + Vector2(0.0, -4.0)
	ring.scale = Vector2(0.55, 0.19)
	ring.modulate = Color(0.8, 0.98, 1.0, 0.95)
	ring.z_index = z_index + 1
	ring.material = _make_additive_mat()
	parent.add_child(ring)

	var tw := ring.create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(ring, "scale", Vector2(1.6, 0.56), 0.28)
	tw.tween_property(ring, "modulate:a", 0.0, 0.22).set_delay(0.06)
	tw.chain().tween_callback(ring.queue_free)

	# Mini faíscas de vento saindo sob os pés no pulo duplo
	for i in range(5):
		var angle := lerpf(-2.6, -0.5, float(i) / 4.0)
		var spark := Polygon2D.new()
		spark.polygon = PackedVector2Array([
			Vector2(0, -4.5), Vector2(3.0, 0), Vector2(0, 4.5), Vector2(-3.0, 0),
		])
		spark.color = Color(0.75, 0.97, 1.0, 0.98)
		spark.global_position = global_position + Vector2(lerpf(-16.0, 16.0, float(i) / 4.0), -3.0)
		spark.z_index = z_index + 2
		spark.material = _make_additive_mat()
		parent.add_child(spark)

		var target := spark.global_position + Vector2(cos(angle) * 28.0, sin(angle) * -14.0 + 10.0)
		var stw := spark.create_tween().set_parallel(true)
		stw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
		stw.tween_property(spark, "global_position", target, 0.25)
		stw.tween_property(spark, "scale", Vector2(0.25, 0.25), 0.25)
		stw.tween_property(spark, "modulate:a", 0.0, 0.20).set_delay(0.05)
		stw.chain().tween_callback(spark.queue_free)


func _spawn_attack_vfx(class_id: int) -> void:
	var parent := get_parent()
	if parent == null:
		return
	var dir_f := float(facing)
	match class_id:
		2:
			# Mago: projétil arcano luminoso voando à frente
			var bolt := Sprite2D.new()
			bolt.texture = FX_MAGIC_BOLT
			bolt.global_position = global_position + Vector2(dir_f * 30.0, -38.0)
			bolt.scale = Vector2(dir_f * 0.85, 0.85)
			bolt.modulate = Color(0.92, 0.85, 1.0, 1.0)
			bolt.z_index = z_index + 5
			bolt.material = _make_additive_mat()
			parent.add_child(bolt)

			var tw := bolt.create_tween().set_parallel(true)
			tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
			tw.tween_property(bolt, "global_position", bolt.global_position + Vector2(dir_f * 165.0, 0.0), 0.365)
			tw.tween_property(bolt, "scale", Vector2(dir_f * 1.1, 0.95), 0.365)
			tw.tween_property(bolt, "modulate:a", 0.0, 0.16).set_delay(0.205)
			tw.chain().tween_callback(bolt.queue_free)
		4:
			# Batedor: rastro veloz de flecha
			var arrow := Sprite2D.new()
			arrow.texture = FX_ARROW_STREAK
			arrow.global_position = global_position + Vector2(dir_f * 34.0, -36.0)
			arrow.scale = Vector2(dir_f * 0.9, 0.78)
			arrow.modulate = Color(1.0, 0.96, 0.82, 1.0)
			arrow.z_index = z_index + 5
			arrow.material = _make_additive_mat()
			parent.add_child(arrow)

			var tw := arrow.create_tween().set_parallel(true)
			tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
			tw.tween_property(arrow, "global_position", arrow.global_position + Vector2(dir_f * 185.0, 0.0), 0.20)
			tw.tween_property(arrow, "scale", Vector2(dir_f * 1.15, 0.62), 0.20)
			tw.tween_property(arrow, "modulate:a", 0.0, 0.14).set_delay(0.06)
			tw.chain().tween_callback(arrow.queue_free)
		3:
			# Ladino: corte crescente ágil azul-ciano
			var slash := Sprite2D.new()
			slash.texture = FX_SLASH_ARC
			slash.global_position = global_position + Vector2(dir_f * 38.0, -36.0)
			slash.scale = Vector2(dir_f * 0.68, 0.68)
			slash.rotation = -0.22 * dir_f
			slash.modulate = Color(0.78, 0.96, 1.0, 1.0)
			slash.z_index = z_index + 5
			slash.material = _make_additive_mat()
			parent.add_child(slash)

			var tw := slash.create_tween().set_parallel(true)
			tw.set_trans(Tween.TRANS_EXPO).set_ease(Tween.EASE_OUT)
			tw.tween_property(slash, "scale", Vector2(dir_f * 1.02, 0.95), 0.19)
			tw.tween_property(slash, "rotation", 0.28 * dir_f, 0.19)
			tw.tween_property(slash, "modulate:a", 0.0, 0.14).set_delay(0.05)
			tw.chain().tween_callback(slash.queue_free)
		_:
			# Espadachim: arco crescente luminoso amplo
			var slash := Sprite2D.new()
			slash.texture = FX_SLASH_ARC
			slash.global_position = global_position + Vector2(dir_f * 42.0, -36.0)
			slash.scale = Vector2(dir_f * 0.78, 0.78)
			slash.rotation = -0.28 * dir_f
			slash.modulate = Color(1.0, 0.96, 0.86, 1.0)
			slash.z_index = z_index + 5
			slash.material = _make_additive_mat()
			parent.add_child(slash)

			var tw := slash.create_tween().set_parallel(true)
			tw.set_trans(Tween.TRANS_EXPO).set_ease(Tween.EASE_OUT)
			tw.tween_property(slash, "scale", Vector2(dir_f * 1.18, 1.12), 0.23)
			tw.tween_property(slash, "rotation", 0.24 * dir_f, 0.23)
			tw.tween_property(slash, "modulate:a", 0.0, 0.17).set_delay(0.06)
			tw.chain().tween_callback(slash.queue_free)

extends Node2D

## Outro jogador conectado no mesmo mapa (interpolação suave + animações paper-doll sincronizadas
## + VFX sutis de dash/pulo/ataque).

const FX_DUST_PUFF: Texture2D = preload("res://assets/fx/fx_dust_puff.png")
const FX_AIR_RING: Texture2D = preload("res://assets/fx/fx_air_ring.png")

@onready var paper_doll: PaperDollAvatar = %PaperDollAvatar
@onready var name_label: Label = %NameLabel

var in_game_id: int = 0
var target_pos: Vector2 = Vector2.ZERO
var facing: int = 1
var _remote_data: Dictionary = {}
var _current_state: String = ""
var _remote_dash_timer: float = 0.0
var _remote_ghost_accum: float = 0.0


func setup(data: Dictionary) -> void:
	_remote_data = data.duplicate(true)
	in_game_id = int(data.get("in_game_id", 0))
	var pname := str(data.get("name", "Jogador"))
	name_label.text = pname
	var px := float(data.get("x", 150.0))
	var py := float(data.get("y", 604.0))
	global_position = Vector2(px, py)
	target_pos = global_position
	facing = int(data.get("facing", 1))

	paper_doll.configure(data)
	if data.has("transformed_mob_id"):
		paper_doll.set_transformed_mob(int(data["transformed_mob_id"]))
	paper_doll.set_facing(facing)
	_switch_anim("idle")


func apply_appearance_update(equipped: Array) -> void:
	_remote_data["equipped"] = equipped.duplicate()
	_remote_data["strict_equipped"] = true
	if paper_doll != null and paper_doll.is_node_ready():
		paper_doll.configure(_remote_data)


func apply_transformation(mob_id: int) -> void:
	_remote_data["transformed_mob_id"] = mob_id
	if paper_doll != null and paper_doll.is_node_ready():
		paper_doll.set_transformed_mob(mob_id)


func apply_skill(payload: Dictionary) -> void:
	facing = int(payload.get("facing", facing))
	if paper_doll != null and paper_doll.is_node_ready():
		paper_doll.set_facing(facing)
		paper_doll.play_attack()


func apply_move(payload: Dictionary) -> void:
	target_pos = Vector2(float(payload.get("x", target_pos.x)), float(payload.get("y", target_pos.y)))
	facing = int(payload.get("facing", facing))
	var st := str(payload.get("state", "walk"))
	if bool(payload.get("is_sit", false)) and st != "walk" and st != "run" and st != "jump":
		st = "sit"
	_switch_anim(st)


func apply_jump(payload: Dictionary) -> void:
	target_pos = Vector2(float(payload.get("x", target_pos.x)), float(payload.get("y", target_pos.y)))
	facing = int(payload.get("facing", facing))
	var jump_flag := int(payload.get("jump_flag", 0))
	var is_drop := bool(payload.get("drop_down", false)) or jump_flag == 10001
	var is_double := bool(payload.get("double_jump", payload.get("is_double", payload.get("double", false)))) or jump_flag == 30001
	_switch_anim("jump")
	if is_drop:
		# Descida por plataforma one-way (jump_flag=10001): anima queda suave sem poeira de salto para cima
		return
	if is_double:
		_spawn_air_ring()
	else:
		_spawn_dust_puff()


func apply_dash(payload: Dictionary) -> void:
	target_pos = Vector2(float(payload.get("x", target_pos.x)), float(payload.get("y", target_pos.y)))
	facing = int(payload.get("direction", facing))
	_switch_anim("run")
	_remote_dash_timer = 0.14
	_remote_ghost_accum = 0.0
	_spawn_dash_afterimage()
	_spawn_dust_puff()


func apply_attack(payload: Dictionary) -> void:
	facing = int(payload.get("facing", facing))
	paper_doll.set_facing(facing)
	paper_doll.play_attack()


func _process(delta: float) -> void:
	global_position = global_position.lerp(target_pos, minf(1.0, delta * 14.0))
	paper_doll.set_facing(facing)
	if _remote_dash_timer > 0.0:
		_remote_dash_timer -= delta
		_remote_ghost_accum += delta
		if _remote_ghost_accum >= 0.045:
			_remote_ghost_accum -= 0.045
			_spawn_dash_afterimage()


func _switch_anim(state_name: String) -> void:
	if state_name == _current_state:
		return
	_current_state = state_name
	match state_name:
		"walk", "run", "jump", "crouch", "sit":
			paper_doll.play_anim(state_name)
		_:
			paper_doll.play_anim("stance")


func _spawn_dash_afterimage() -> void:
	var parent := get_parent()
	if parent == null or paper_doll == null or not paper_doll.is_node_ready():
		return
	var ghost := Node2D.new()
	ghost.global_position = global_position
	ghost.z_index = z_index - 1
	ghost.modulate = Color(0.55, 0.9, 1.0, 0.42)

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
	tw.tween_property(ghost, "modulate:a", 0.0, 0.20)
	tw.tween_callback(ghost.queue_free)


func _spawn_dust_puff() -> void:
	var parent := get_parent()
	if parent == null:
		return
	var spr := Sprite2D.new()
	spr.texture = FX_DUST_PUFF
	spr.global_position = global_position + Vector2(-facing * 8.0, -6.0)
	spr.scale = Vector2(0.55, 0.45)
	spr.modulate = Color(1.0, 0.98, 0.92, 0.65)
	spr.z_index = z_index + 1
	parent.add_child(spr)

	var tw := spr.create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(spr, "scale", Vector2(1.1, 0.85), 0.24)
	tw.tween_property(spr, "global_position", spr.global_position + Vector2(-facing * 14.0, -6.0), 0.24)
	tw.tween_property(spr, "modulate:a", 0.0, 0.24)
	tw.chain().tween_callback(spr.queue_free)


func _spawn_air_ring() -> void:
	var parent := get_parent()
	if parent == null:
		return
	var spr := Sprite2D.new()
	spr.texture = FX_AIR_RING
	spr.global_position = global_position + Vector2(0.0, -4.0)
	spr.scale = Vector2(0.5, 0.17)
	spr.modulate = Color(0.75, 0.96, 1.0, 0.78)
	spr.z_index = z_index + 1
	var mat := CanvasItemMaterial.new()
	mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	spr.material = mat
	parent.add_child(spr)

	var tw := spr.create_tween().set_parallel(true)
	tw.set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
	tw.tween_property(spr, "scale", Vector2(1.35, 0.45), 0.26)
	tw.tween_property(spr, "modulate:a", 0.0, 0.26)
	tw.chain().tween_callback(spr.queue_free)

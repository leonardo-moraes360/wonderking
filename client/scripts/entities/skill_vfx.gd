class_name SkillVfx
extends Node2D

## Efeito visual aditivo (BLEND_MODE_ADD, zero caixa preta) para skills e buffs
## das 4 classes clássicas do Wonder King (Espadachim, Mago, Ladino, Batedor).
## Compatível com chamadas de instância (play_skill / play_buff) e estáticas
## (spawn_skill / spawn_buff) a partir de TutorialWorld, Player e RemotePlayer.

const FX_DIR := "res://assets/ui/skills/fx/"
const SCENE_PATH := "res://scenes/entities/SkillVfx.tscn"
const HIT_SPARK_PATH := "res://assets/fx/fx_hit_spark.png"

const DEFAULT_STYLE_BY_CLASS := {
	1: "sword_slash",
	2: "mage_fire",
	3: "thief_slash",
	4: "archer_multi",
}

const DEFAULT_BUFF_BY_CLASS := {
	1: "buff_sword",
	2: "buff_mage",
	3: "buff_thief",
	4: "buff_archer",
}

const DEFAULT_SFX_BY_STYLE := {
	"sword_slash": "attack_melee",
	"sword_fire": "attack_melee",
	"sword_shock": "attack_melee",
	"sword_slam": "attack_melee",
	"mage_fire": "attack_magic",
	"mage_holy": "attack_magic",
	"mage_lightning": "attack_magic",
	"mage_ice": "attack_magic",
	"archer_wind": "attack_bow",
	"archer_multi": "attack_bow",
	"archer_fire": "attack_bow",
	"thief_slash": "attack_dagger",
	"thief_shadow": "attack_dagger",
	"thief_fire": "attack_dagger",
	"buff_sword": "level_up",
	"buff_mage": "ui_popup_open",
	"buff_archer": "level_up",
	"buff_thief": "dash",
	"buff_heal": "ui_popup_open",
}

const PITCH_BY_STYLE := {
	"sword_slash": 1.12,
	"sword_fire": 0.96,
	"sword_shock": 1.24,
	"sword_slam": 0.82,
	"mage_fire": 0.94,
	"mage_holy": 1.22,
	"mage_lightning": 1.32,
	"mage_ice": 1.16,
	"archer_wind": 1.18,
	"archer_multi": 1.08,
	"archer_fire": 0.90,
	"thief_slash": 1.15,
	"thief_shadow": 0.88,
	"thief_fire": 1.05,
	"buff_sword": 1.02,
	"buff_mage": 1.18,
	"buff_archer": 1.12,
	"buff_thief": 1.22,
	"buff_heal": 1.10,
}

static var _frames_cache: Dictionary = {} # style -> SpriteFrames
static var _additive_mat: CanvasItemMaterial = null
static var _scene_cache: PackedScene = null
static var _hit_spark_tex: Texture2D = null

@onready var sprite: AnimatedSprite2D = $Sprite

var _follow_target: Node2D = null
var _follow_offset: Vector2 = Vector2(0.0, -44.0)
var _alive_tween: Tween = null
var _is_continuous_aura: bool = false
var _hit_flash_sprite: Sprite2D = null


static func _get_additive_material() -> CanvasItemMaterial:
	if _additive_mat == null:
		_additive_mat = CanvasItemMaterial.new()
		_additive_mat.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
		_additive_mat.light_mode = CanvasItemMaterial.LIGHT_MODE_UNSHADED
	return _additive_mat


static func _get_sprite_frames(vfx_style: String) -> SpriteFrames:
	var key := vfx_style if not vfx_style.is_empty() else "sword_slash"
	if _frames_cache.has(key):
		return _frames_cache[key]
	var path := "%svfx_%s.tres" % [FX_DIR, key]
	if ResourceLoader.exists(path):
		var res := load(path)
		if res is SpriteFrames:
			_frames_cache[key] = res
			return res
	if key != "sword_slash":
		return _get_sprite_frames("sword_slash")
	return null


static func _lookup_skill_def(skill_id: int) -> Dictionary:
	if skill_id <= 0:
		return {}
	if Engine.is_editor_hint():
		return {}
	var tree := Engine.get_main_loop() as SceneTree
	if tree != null and tree.root != null:
		var gs := tree.root.get_node_or_null("GameState")
		if gs != null and gs.get("skills_catalog") is Dictionary:
			var cat: Dictionary = gs.get("skills_catalog")
			if cat.has(skill_id):
				return cat[skill_id]
	return {}


static func _play_audio(sfx_key: String, pitch: float = 1.0, volume_db: float = -3.5) -> void:
	if sfx_key.is_empty():
		return
	var tree := Engine.get_main_loop() as SceneTree
	if tree == null or tree.root == null:
		return
	var am := tree.root.get_node_or_null("AudioManager")
	if am != null and am.has_method("play_sfx"):
		am.play_sfx(sfx_key, volume_db, pitch)


static func spawn_skill(
	parent: Node,
	skill_id: int,
	class_id: int,
	origin: Vector2,
	facing: int,
	target_pos: Vector2 = Vector2.ZERO
) -> SkillVfx:
	if parent == null:
		return null
	var vfx := _instantiate()
	parent.add_child(vfx)
	vfx.play_skill(skill_id, class_id, origin, facing, target_pos)
	return vfx


static func spawn_buff(parent: Node, skill_id: int, target_node: Node2D) -> SkillVfx:
	if parent == null:
		return null
	var vfx := _instantiate()
	parent.add_child(vfx)
	vfx.play_buff(skill_id, target_node)
	return vfx


## Cria uma aura contínua suave (BLEND_MODE_ADD, zero caixa preta) para Descansar (SID 41).
## O chamador (ex.: Player) pode encerrar com `aura.stop_rest_aura()` ou `aura.queue_free()`.
static func spawn_rest_aura(target_node: Node2D, parent: Node = null) -> SkillVfx:
	if target_node == null or not is_instance_valid(target_node):
		return null
	var vfx := _instantiate()
	if parent != null and is_instance_valid(parent):
		parent.add_child(vfx)
		vfx.play_rest_aura(target_node, false)
	else:
		target_node.add_child(vfx)
		vfx.play_rest_aura(target_node, true)
	return vfx


## Flash aditivo curto de impacto (BLEND_MODE_ADD, zero caixa preta) para `mob.attack` no jogador.
static func spawn_hit_flash(
	parent: Node,
	pos: Vector2,
	tint: Color = Color(1.0, 0.40, 0.26, 0.96)
) -> SkillVfx:
	if parent == null or not is_instance_valid(parent):
		return null
	var vfx := _instantiate()
	parent.add_child(vfx)
	vfx.play_hit_flash(pos, tint)
	return vfx


static func _instantiate() -> SkillVfx:
	if _scene_cache == null and ResourceLoader.exists(SCENE_PATH):
		_scene_cache = load(SCENE_PATH) as PackedScene
	if _scene_cache != null:
		var inst := _scene_cache.instantiate()
		if inst is SkillVfx:
			return inst
	return SkillVfx.new()


func _ready() -> void:
	z_index = 25
	if not has_node("Sprite"):
		var sp := AnimatedSprite2D.new()
		sp.name = "Sprite"
		add_child(sp)
		sprite = sp
	sprite.material = _get_additive_material()
	sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR


func _process(_delta: float) -> void:
	if _follow_target != null:
		if is_instance_valid(_follow_target):
			global_position = _follow_target.global_position + _follow_offset
		else:
			_follow_target = null


func play_skill(
	skill_id: int,
	class_id: int,
	origin: Vector2,
	facing: int,
	target_pos: Vector2 = Vector2.ZERO
) -> void:
	if sprite == null:
		_ready()
	_kill_tween()
	_follow_target = null

	var dir := -1 if facing < 0 else 1
	var sk := _lookup_skill_def(skill_id)
	var style := str(sk.get("vfx_style", ""))
	if style.is_empty():
		if skill_id == 41:
			style = "buff_heal"
		else:
			style = str(DEFAULT_STYLE_BY_CLASS.get(class_id, "sword_slash"))

	var sk_type := str(sk.get("type", "active"))
	var sfx_key := str(sk.get("sfx_key", DEFAULT_SFX_BY_STYLE.get(style, "attack_melee")))
	var pitch := float(PITCH_BY_STYLE.get(style, 1.0))

	if sk_type == "buff" or style.begins_with("buff_"):
		global_position = origin + Vector2(0.0, -44.0)
		_run_buff_visual(style, sfx_key, pitch)
		return

	var frames := _get_sprite_frames(style)
	if frames == null:
		queue_free()
		return

	sprite.sprite_frames = frames
	sprite.material = _get_additive_material()
	sprite.flip_h = (dir < 0)
	sprite.rotation = 0.0
	sprite.modulate = Color(1.0, 1.0, 1.0, 1.0)
	sprite.scale = Vector2.ONE
	sprite.play("default")

	_play_audio(sfx_key, pitch, -3.0)

	var has_target := target_pos != Vector2.ZERO
	var tw := create_tween()
	_alive_tween = tw

	match style:
		"mage_fire", "mage_holy", "mage_ice", "archer_multi", "archer_fire":
			# Projétil / disparo luminoso que viaja até o alvo ou alcance frontal
			var start_pos := origin + Vector2(dir * 34.0, -42.0)
			var range_px := clampf(float(sk.get("range_px", 220)), 140.0, 290.0)
			var end_pos := target_pos + Vector2(0.0, -34.0) if has_target else (origin + Vector2(dir * range_px * 0.85, -42.0))
			global_position = start_pos
			sprite.scale = Vector2(0.72, 0.72)
			tw.set_parallel(true)
			tw.tween_property(self, "global_position", end_pos, 0.28).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
			tw.tween_property(sprite, "scale", Vector2(1.18, 1.18), 0.22).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
			tw.chain().tween_property(sprite, "modulate:a", 0.0, 0.14)
		"mage_lightning":
			# Relâmpago vertical descendo sobre o alvo
			var strike_pos := target_pos + Vector2(0.0, -78.0) if has_target else (origin + Vector2(dir * 130.0, -78.0))
			global_position = strike_pos
			sprite.flip_h = false
			sprite.scale = Vector2(1.15, 1.25)
			tw.tween_property(sprite, "scale", Vector2(0.95, 1.1), 0.26).set_trans(Tween.TRANS_EXPO).set_ease(Tween.EASE_OUT)
			tw.parallel().tween_property(sprite, "modulate:a", 0.0, 0.34).set_delay(0.12)
		"sword_slam", "archer_wind", "thief_shadow":
			# Impacto / onda radial em área
			var center_pos := target_pos + Vector2(0.0, -28.0) if has_target else (origin + Vector2(dir * 48.0, -32.0))
			global_position = center_pos
			sprite.scale = Vector2(0.65, 0.65)
			tw.set_parallel(true)
			tw.tween_property(sprite, "scale", Vector2(1.32, 1.32), 0.26).set_trans(Tween.TRANS_CUBIC).set_ease(Tween.EASE_OUT)
			tw.tween_property(sprite, "modulate:a", 0.0, 0.24).set_delay(0.16)
		_:
			# Cortes, ondas de espada e estocadas frontais (sword_slash, sword_fire, sword_shock, thief_slash, thief_fire)
			var start_pos := origin + Vector2(dir * 46.0, -40.0)
			var end_pos := start_pos + Vector2(dir * 42.0, -6.0)
			global_position = start_pos
			sprite.scale = Vector2(0.84, 0.84)
			tw.set_parallel(true)
			tw.tween_property(self, "global_position", end_pos, 0.24).set_trans(Tween.TRANS_QUAD).set_ease(Tween.EASE_OUT)
			tw.tween_property(sprite, "scale", Vector2(1.22, 1.22), 0.20).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
			tw.tween_property(sprite, "modulate:a", 0.0, 0.16).set_delay(0.20)

	tw.chain().tween_callback(queue_free)


func play_buff(skill_id: int, target_node: Node2D) -> void:
	if sprite == null:
		_ready()
	_kill_tween()

	var sk := _lookup_skill_def(skill_id)
	var style := str(sk.get("vfx_style", ""))
	if style.is_empty() or not style.begins_with("buff_"):
		if skill_id == 41:
			style = "buff_heal"
		else:
			var cid := int(sk.get("class_id", 1))
			style = str(DEFAULT_BUFF_BY_CLASS.get(cid, "buff_sword"))

	var sfx_key := str(sk.get("sfx_key", DEFAULT_SFX_BY_STYLE.get(style, "level_up")))
	var pitch := float(PITCH_BY_STYLE.get(style, 1.05))

	if target_node != null and is_instance_valid(target_node):
		_follow_target = target_node
		_follow_offset = Vector2(0.0, -44.0)
		global_position = target_node.global_position + _follow_offset

	_run_buff_visual(style, sfx_key, pitch)


func _run_buff_visual(style: String, sfx_key: String, pitch: float) -> void:
	var frames := _get_sprite_frames(style)
	if frames == null:
		queue_free()
		return

	sprite.sprite_frames = frames
	sprite.material = _get_additive_material()
	sprite.flip_h = false
	sprite.modulate = Color(1.0, 1.0, 1.0, 0.96)
	sprite.scale = Vector2(0.68, 0.68)
	sprite.play("default")

	_play_audio(sfx_key, pitch, -4.5)

	var tw := create_tween()
	_alive_tween = tw
	tw.set_parallel(true)
	tw.tween_property(sprite, "scale", Vector2(1.24, 1.24), 0.42).set_trans(Tween.TRANS_SINE).set_ease(Tween.EASE_OUT)
	tw.tween_property(self, "_follow_offset:y", -58.0, 0.48).set_trans(Tween.TRANS_SINE).set_ease(Tween.EASE_OUT)
	tw.tween_property(sprite, "modulate:a", 0.0, 0.24).set_delay(0.32)
	tw.chain().tween_callback(queue_free)


func play_rest_aura(target_node: Node2D, attached_as_child: bool = false) -> void:
	if sprite == null:
		_ready()
	_kill_tween()
	_is_continuous_aura = true
	z_index = 20

	if attached_as_child:
		_follow_target = null
		position = Vector2(0.0, -34.0)
	elif target_node != null and is_instance_valid(target_node):
		_follow_target = target_node
		_follow_offset = Vector2(0.0, -34.0)
		global_position = target_node.global_position + _follow_offset

	var frames := _get_sprite_frames("buff_heal")
	if frames != null:
		sprite.sprite_frames = frames
		sprite.material = _get_additive_material()
		sprite.flip_h = false
		sprite.scale = Vector2(0.78, 0.78)
		sprite.modulate = Color(0.72, 1.0, 0.84, 0.56)
		sprite.speed_scale = 0.55
		sprite.play("default")
		if not sprite.animation_finished.is_connected(_on_rest_aura_loop):
			sprite.animation_finished.connect(_on_rest_aura_loop)

	var tw := create_tween()
	_alive_tween = tw
	tw.set_loops()
	tw.set_trans(Tween.TRANS_SINE)
	tw.set_ease(Tween.EASE_IN_OUT)
	tw.tween_property(sprite, "scale", Vector2(0.96, 0.96), 0.95)
	tw.parallel().tween_property(sprite, "modulate:a", 0.78, 0.95)
	tw.parallel().tween_property(sprite, "position:y", -8.0, 0.95)
	tw.tween_property(sprite, "scale", Vector2(0.76, 0.76), 0.95)
	tw.parallel().tween_property(sprite, "modulate:a", 0.40, 0.95)
	tw.parallel().tween_property(sprite, "position:y", 0.0, 0.95)


func _on_rest_aura_loop() -> void:
	if _is_continuous_aura and is_instance_valid(sprite):
		sprite.frame = 0
		sprite.play("default")


func stop_rest_aura() -> void:
	_is_continuous_aura = false
	_kill_tween()
	if is_instance_valid(sprite) and sprite.animation_finished.is_connected(_on_rest_aura_loop):
		sprite.animation_finished.disconnect(_on_rest_aura_loop)
	queue_free()


func play_hit_flash(pos: Vector2, tint: Color = Color(1.0, 0.40, 0.26, 0.96)) -> void:
	if sprite == null:
		_ready()
	_kill_tween()
	_is_continuous_aura = false
	_follow_target = null
	global_position = pos + Vector2(0.0, -38.0)

	if _hit_spark_tex == null and ResourceLoader.exists(HIT_SPARK_PATH):
		var res := load(HIT_SPARK_PATH)
		if res is Texture2D:
			_hit_spark_tex = res

	if _hit_spark_tex != null:
		sprite.visible = false
		if _hit_flash_sprite == null:
			_hit_flash_sprite = Sprite2D.new()
			_hit_flash_sprite.name = "HitFlashSprite"
			_hit_flash_sprite.material = _get_additive_material()
			_hit_flash_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
			add_child(_hit_flash_sprite)
		_hit_flash_sprite.texture = _hit_spark_tex
		_hit_flash_sprite.modulate = tint
		_hit_flash_sprite.scale = Vector2(0.55, 0.55)
		_hit_flash_sprite.rotation = randf_range(-0.45, 0.45)

		var tw := create_tween()
		_alive_tween = tw
		tw.set_parallel(true)
		tw.tween_property(_hit_flash_sprite, "scale", Vector2(1.18, 1.18), 0.16).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
		tw.tween_property(_hit_flash_sprite, "modulate:a", 0.0, 0.22).set_delay(0.04)
		tw.chain().tween_callback(queue_free)
		return

	# Fallback limpo usando SpriteFrames aditivo nativo
	var frames := _get_sprite_frames("archer_fire")
	if frames == null:
		queue_free()
		return
	sprite.visible = true
	sprite.sprite_frames = frames
	sprite.material = _get_additive_material()
	sprite.modulate = tint
	sprite.scale = Vector2(0.55, 0.55)
	sprite.play("default")
	var tw2 := create_tween()
	_alive_tween = tw2
	tw2.set_parallel(true)
	tw2.tween_property(sprite, "scale", Vector2(0.95, 0.95), 0.18)
	tw2.tween_property(sprite, "modulate:a", 0.0, 0.22)
	tw2.chain().tween_callback(queue_free)


func _kill_tween() -> void:
	if _alive_tween != null and _alive_tween.is_valid():
		_alive_tween.kill()
	_alive_tween = null

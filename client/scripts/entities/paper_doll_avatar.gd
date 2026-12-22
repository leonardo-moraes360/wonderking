class_name PaperDollAvatar
extends Node2D

## Componente reutilizável de Paper-Doll pixel art autêntico do Wonder King Online.
## Origem local (0, 0) = pés do personagem no chão; orientação nativa = direita (+1).
## Todas as camadas usam Nearest (texture_filter = 1) e sincronizam quadro a quadro com BodySprite.

const BODY_FRAMES_FALLBACK := preload("res://assets/player/paperdoll/body/body.tres")

# Defaults canônicos de fallback (espelham shared/data/paperdoll_catalog.json & starter_items.json)
const DEFAULT_WEAPON_BY_CLASS := {
	1: 70,  # Espadachim -> Clava de Madeira
	2: 150, # Mago -> Cajado Gasto
	3: 218, # Ladino -> Adaga Enferrujada (dupla)
	4: 299, # Batedor -> Arco Gasto
}

const DEFAULT_HAIR_BY_CLASS := {
	1: {1: [1, 2, 3], 2: [4, 5, 6]},
	2: {1: [7, 8, 9], 2: [10, 11, 12]},
	3: {1: [13, 14, 15], 2: [16, 17, 18]},
	4: {1: [19, 20, 21], 2: [22, 23, 24]},
}

const DEFAULT_FACE_BY_CLASS := {
	1: {1: [25, 26, 27], 2: [28, 29, 30]},
	2: {1: [31, 32, 33], 2: [34, 35, 36]},
	3: {1: [37, 38, 39], 2: [40, 41, 42]},
	4: {1: [43, 44, 45], 2: [46, 47, 48]},
}

const DEFAULT_CLOTHES_BY_GENDER := {
	1: {"shirts": [49, 50, 51], "bottoms": [58, 59, 60], "shoes": [61, 62, 63]},
	2: {"shirts": [52, 53, 54], "bottoms": [55, 56, 57], "shoes": [64, 65, 66]},
}

static var _catalog_loaded: bool = false
static var _catalog: Dictionary = {}

@onready var visual_root: Node2D = %VisualRoot
@onready var weapon_back_sprite: AnimatedSprite2D = %WeaponBackSprite
@onready var hair_back_sprite: AnimatedSprite2D = %HairBackSprite
@onready var body_sprite: AnimatedSprite2D = %BodySprite
@onready var shoes_sprite: AnimatedSprite2D = %ShoesSprite
@onready var pants_sprite: AnimatedSprite2D = %PantsSprite
@onready var face_sprite: AnimatedSprite2D = %FaceSprite
@onready var shirt_sprite: AnimatedSprite2D = %ShirtSprite
@onready var hair_sprite: AnimatedSprite2D = %HairSprite
@onready var weapon_sprite: AnimatedSprite2D = %WeaponSprite

var _facing: int = 1
var _pose: String = "1h" # "1h" ou "bow"
var _attack_anim: String = "attack_1h"
var _base_anim: String = "stance"
var _active_anim: String = ""
var _is_attacking: bool = false
var _pending_appearance: Dictionary = {}
var _current_appearance: Dictionary = {}
var _transformed_mob_id: int = 0
var _transform_anim_sprite: AnimatedSprite2D = null
var _transform_static_sprite: Sprite2D = null
var _transform_badge: Label = null


func _ready() -> void:
	_ensure_catalog_loaded()
	texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	visual_root.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	for layer in _all_layers():
		layer.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	for layer in _overlay_layers():
		layer.speed_scale = 0.0
		layer.pause()

	if body_sprite.sprite_frames == null:
		body_sprite.sprite_frames = BODY_FRAMES_FALLBACK

	if not body_sprite.frame_changed.is_connected(_sync_layers_to_body_frame):
		body_sprite.frame_changed.connect(_sync_layers_to_body_frame)
	if not body_sprite.animation_finished.is_connected(_on_body_animation_finished):
		body_sprite.animation_finished.connect(_on_body_animation_finished)

	if not _pending_appearance.is_empty():
		var pending := _pending_appearance
		_pending_appearance = {}
		configure(pending)
	elif _current_appearance.is_empty():
		configure({"class_id": 1, "gender": 1})

	set_facing(_facing)
	if _active_anim.is_empty():
		play_anim(_base_anim)


func _all_layers() -> Array[AnimatedSprite2D]:
	return [
		weapon_back_sprite,
		hair_back_sprite,
		body_sprite,
		shoes_sprite,
		pants_sprite,
		face_sprite,
		shirt_sprite,
		hair_sprite,
		weapon_sprite,
	]


func _overlay_layers() -> Array[AnimatedSprite2D]:
	return [
		weapon_back_sprite,
		hair_back_sprite,
		shoes_sprite,
		pants_sprite,
		face_sprite,
		shirt_sprite,
		hair_sprite,
		weapon_sprite,
	]


static func _ensure_catalog_loaded() -> void:
	if _catalog_loaded:
		return
	_catalog_loaded = true
	var candidates: Array[String] = []
	var ml: MainLoop = Engine.get_main_loop()
	if ml is SceneTree:
		var gs: Node = (ml as SceneTree).root.get_node_or_null("GameState")
		if gs != null and not str(gs.get("shared_data_dir")).is_empty():
			candidates.append(str(gs.get("shared_data_dir")).path_join("paperdoll_catalog.json"))
	var proj_root := ProjectSettings.globalize_path("res://").rstrip("/")
	candidates.append(proj_root.get_base_dir().path_join("shared/data/paperdoll_catalog.json"))
	candidates.append(ProjectSettings.globalize_path("res://../shared/data/paperdoll_catalog.json").simplify_path())

	for p in candidates:
		if FileAccess.file_exists(p):
			var f := FileAccess.open(p, FileAccess.READ)
			if f != null:
				var parsed: Variant = JSON.parse_string(f.get_as_text())
				f.close()
				if parsed is Dictionary:
					_catalog = parsed
					return


static func _load_frames(res_path: String) -> SpriteFrames:
	if res_path.is_empty():
		return null
	if not ResourceLoader.exists(res_path):
		return null
	var res: Resource = load(res_path)
	if res is SpriteFrames:
		return res as SpriteFrames
	return null


func _resolve_ids(raw: Dictionary) -> Dictionary:
	_ensure_catalog_loaded()

	var class_id := int(raw.get("class_id", 1))
	if not (class_id in [1, 2, 3, 4]):
		class_id = 1
	var gender := int(raw.get("gender", 1))
	if not (gender in [1, 2]):
		gender = 1

	var nested: Dictionary = {}
	var app_var: Variant = raw.get("appearance", null)
	if app_var is Dictionary:
		nested = app_var

	var hair_id := int(raw.get("hair_id", nested.get("hair_id", 0)))
	var face_id := int(raw.get("face_id", nested.get("face_id", 0)))
	var shirt_id := int(raw.get("shirt_id", nested.get("shirt_id", 0)))
	var bottom_id := int(raw.get("bottom_id", raw.get("pants_id", nested.get("bottom_id", nested.get("pants_id", 0)))))
	var shoes_id := int(raw.get("shoes_id", nested.get("shoes_id", 0)))
	var weapon_id := int(raw.get("weapon_id", nested.get("weapon_id", 0)))

	# Suporte a itens normalizados (container 0 = Equipped, container 1 = CosmeticWardrobe visual)
	var items_var: Variant = raw.get("items", null)
	var has_explicit_equipped_items := false
	if items_var is Array and not (items_var as Array).is_empty():
		var eq_shirt := 0
		var eq_bottom := 0
		var eq_shoes := 0
		var eq_weapon := 0
		var cos_shirt := 0
		var cos_bottom := 0
		var cos_shoes := 0
		var cos_weapon := 0
		for it in items_var:
			if not (it is Dictionary):
				continue
			var cont := int(it.get("container", -1))
			if cont != 0 and cont != 1:
				continue
			has_explicit_equipped_items = true
			var iid := int(it.get("item_id", 0))
			if iid <= 0:
				continue
			var slot_idx := int(it.get("slot", -1))
			var cat_shirt: bool = _catalog.get("shirt", {}).has(str(iid)) or (iid >= 49 and iid <= 54)
			var cat_bottom: bool = _catalog.get("bottom", {}).has(str(iid)) or (iid >= 55 and iid <= 60)
			var cat_shoes: bool = _catalog.get("shoes", {}).has(str(iid)) or (iid >= 61 and iid <= 66)
			var cat_weapon: bool = _catalog.get("weapon", {}).has(str(iid)) or (iid in [70, 150, 218, 299]) or slot_idx == 3
			if cont == 1:
				if cat_shirt:
					cos_shirt = iid
				elif cat_bottom:
					cos_bottom = iid
				elif cat_shoes:
					cos_shoes = iid
				elif cat_weapon:
					cos_weapon = iid
			else:
				if cat_shirt:
					eq_shirt = iid
				elif cat_bottom:
					eq_bottom = iid
				elif cat_shoes:
					eq_shoes = iid
				elif cat_weapon:
					eq_weapon = iid
		if has_explicit_equipped_items:
			if cos_shirt > 0:
				shirt_id = cos_shirt
			elif eq_shirt > 0:
				shirt_id = eq_shirt
			if cos_bottom > 0:
				bottom_id = cos_bottom
			elif eq_bottom > 0:
				bottom_id = eq_bottom
			if cos_shoes > 0:
				shoes_id = cos_shoes
			elif eq_shoes > 0:
				shoes_id = eq_shoes
			if cos_weapon > 0:
				weapon_id = cos_weapon
			elif eq_weapon > 0:
				weapon_id = eq_weapon
			else:
				weapon_id = -1 # explicitamente sem arma equipada

	# Fallback por lista `equipped` (ex.: RemotePlayerState envia equipped=[shirt, bottom, weapon, hair, face])
	var eq_var: Variant = raw.get("equipped", [])
	if eq_var is Array and not (eq_var as Array).is_empty():
		var found_weapon_in_eq := false
		for item_v in eq_var:
			var iid := int(item_v)
			if iid >= 1 and iid <= 24 and hair_id == 0:
				hair_id = iid
			elif iid >= 25 and iid <= 48 and face_id == 0:
				face_id = iid
			elif (_catalog.get("shirt", {}).has(str(iid)) or (iid >= 49 and iid <= 54)) and shirt_id == 0:
				shirt_id = iid
			elif (_catalog.get("bottom", {}).has(str(iid)) or (iid >= 55 and iid <= 60)) and bottom_id == 0:
				bottom_id = iid
			elif (_catalog.get("shoes", {}).has(str(iid)) or (iid >= 61 and iid <= 66)) and shoes_id == 0:
				shoes_id = iid
			elif (_catalog.get("weapon", {}).has(str(iid)) or (iid in [70, 150, 218, 299])) and weapon_id <= 0:
				weapon_id = iid
				found_weapon_in_eq = true
		if not has_explicit_equipped_items and not found_weapon_in_eq and weapon_id == 0 and bool(raw.get("strict_equipped", false)):
			weapon_id = -1

	# Resolução por índices de criação (hair_index, face_index, shirt_index, bottom_index)
	var hair_list: Array = DEFAULT_HAIR_BY_CLASS[class_id][gender]
	var face_list: Array = DEFAULT_FACE_BY_CLASS[class_id][gender]
	var cloth_def: Dictionary = DEFAULT_CLOTHES_BY_GENDER[gender]
	var shirt_list: Array = cloth_def["shirts"]
	var bottom_list: Array = cloth_def["bottoms"]
	var shoes_list: Array = cloth_def["shoes"]

	if hair_id == 0:
		var h_idx := clampi(int(raw.get("hair_index", 0)), 0, hair_list.size() - 1)
		hair_id = int(hair_list[h_idx])
	if face_id == 0:
		var f_idx := clampi(int(raw.get("face_index", 0)), 0, face_list.size() - 1)
		face_id = int(face_list[f_idx])
	if shirt_id == 0:
		var s_idx := clampi(int(raw.get("shirt_index", 0)), 0, shirt_list.size() - 1)
		shirt_id = int(shirt_list[s_idx])
	if bottom_id == 0:
		var b_idx := clampi(int(raw.get("bottom_index", 0)), 0, bottom_list.size() - 1)
		bottom_id = int(bottom_list[b_idx])
	if shoes_id == 0:
		var sh_idx := clampi(int(raw.get("shoes_index", 0)), 0, shoes_list.size() - 1)
		shoes_id = int(shoes_list[sh_idx])
	if weapon_id < 0:
		weapon_id = 0
	elif weapon_id == 0 and not bool(raw.get("hide_weapon", false)):
		weapon_id = int(DEFAULT_WEAPON_BY_CLASS.get(class_id, 70))

	return {
		"class_id": class_id,
		"gender": gender,
		"hair_id": hair_id,
		"face_id": face_id,
		"shirt_id": shirt_id,
		"bottom_id": bottom_id,
		"shoes_id": shoes_id,
		"weapon_id": weapon_id,
	}


func configure(appearance: Dictionary) -> void:
	if not is_node_ready():
		_pending_appearance = appearance.duplicate(true)
		return

	var resolved := _resolve_ids(appearance)
	_current_appearance = resolved

	var hair_id: int = resolved["hair_id"]
	var face_id: int = resolved["face_id"]
	var shirt_id: int = resolved["shirt_id"]
	var bottom_id: int = resolved["bottom_id"]
	var shoes_id: int = resolved["shoes_id"]
	var weapon_id: int = resolved["weapon_id"]

	# Corpo
	var body_path := str(_catalog.get("body", {}).get("tres", "res://assets/player/paperdoll/body/body.tres"))
	var body_sf := _load_frames(body_path)
	body_sprite.sprite_frames = body_sf if body_sf != null else BODY_FRAMES_FALLBACK

	# Cabelo (frente + trás opcional)
	var hair_entry: Dictionary = _catalog.get("hair", {}).get(str(hair_id), {})
	var hair_front_path := str(hair_entry.get("front_tres", "res://assets/player/paperdoll/hair/hair_%d_front.tres" % hair_id))
	var hair_back_path := str(hair_entry.get("back_tres", ""))
	if hair_back_path.is_empty():
		var guess_back := "res://assets/player/paperdoll/hair/hair_%d_back.tres" % hair_id
		if ResourceLoader.exists(guess_back):
			hair_back_path = guess_back
	_assign_layer(hair_sprite, hair_front_path)
	_assign_layer(hair_back_sprite, hair_back_path)

	# Rosto
	var face_entry: Dictionary = _catalog.get("face", {}).get(str(face_id), {})
	var face_path := str(face_entry.get("tres", "res://assets/player/paperdoll/face/face_%d.tres" % face_id))
	_assign_layer(face_sprite, face_path)

	# Camisa
	var shirt_entry: Dictionary = _catalog.get("shirt", {}).get(str(shirt_id), {})
	var shirt_path := str(shirt_entry.get("tres", "res://assets/player/paperdoll/shirt/shirt_%d.tres" % shirt_id))
	_assign_layer(shirt_sprite, shirt_path)

	# Calça / Saia
	var bottom_entry: Dictionary = _catalog.get("bottom", {}).get(str(bottom_id), {})
	var bottom_path := str(bottom_entry.get("tres", "res://assets/player/paperdoll/bottom/bottom_%d.tres" % bottom_id))
	_assign_layer(pants_sprite, bottom_path)

	# Calçado
	var shoes_entry: Dictionary = _catalog.get("shoes", {}).get(str(shoes_id), {})
	var shoes_path := str(shoes_entry.get("tres", "res://assets/player/paperdoll/shoes/shoes_%d.tres" % shoes_id))
	_assign_layer(shoes_sprite, shoes_path)

	# Arma (frente + mão secundária opcional para Adagas do Ladino)
	if weapon_id > 0:
		var weap_entry: Dictionary = _catalog.get("weapon", {}).get(str(weapon_id), {})
		var wf_path := str(weap_entry.get("front_tres", "res://assets/player/paperdoll/weapon/weapon_%d_front.tres" % weapon_id))
		var wb_path := str(weap_entry.get("back_tres", ""))
		if wb_path.is_empty() and weapon_id == 218:
			wb_path = "res://assets/player/paperdoll/weapon/weapon_218_back.tres"
		_assign_layer(weapon_sprite, wf_path)
		_assign_layer(weapon_back_sprite, wb_path)

		_pose = str(weap_entry.get("pose", "bow" if weapon_id == 299 else "1h"))
		if weapon_id == 299:
			_attack_anim = str(weap_entry.get("attack_anim", "attack_bow"))
		elif weapon_id == 218:
			_attack_anim = str(weap_entry.get("attack_anim", "attack_dagger"))
		else:
			_attack_anim = str(weap_entry.get("attack_anim", "attack_1h"))
	else:
		_assign_layer(weapon_sprite, "")
		_assign_layer(weapon_back_sprite, "")
		_pose = "1h"
		_attack_anim = "attack_1h"

	# Reaplica a animação ativa em todas as camadas recém-carregadas
	var target := _attack_anim if _is_attacking else _resolve_anim_name(_base_anim)
	_apply_animation_all(target, true)

	# Se já estiver transformado pelo Livro de Monstros, mantém as camadas paper-doll ocultas
	if _transformed_mob_id > 0:
		_set_paperdoll_layers_visible(false)
	elif appearance.has("transformed_mob_id") and int(appearance["transformed_mob_id"]) > 0:
		set_transformed_mob(int(appearance["transformed_mob_id"]))


func get_transformed_mob_id() -> int:
	return _transformed_mob_id


func clear_transformation() -> void:
	set_transformed_mob(0)


func set_transformed_mob(mob_id: int, sprite_path: String = "") -> void:
	if mob_id == _transformed_mob_id and (mob_id == 0 or sprite_path.is_empty()):
		return
	_transformed_mob_id = maxi(0, mob_id)
	if not is_node_ready():
		return

	if _transformed_mob_id <= 0:
		if _transform_anim_sprite != null and is_instance_valid(_transform_anim_sprite):
			_transform_anim_sprite.visible = false
			_transform_anim_sprite.stop()
		if _transform_static_sprite != null and is_instance_valid(_transform_static_sprite):
			_transform_static_sprite.visible = false
		if _transform_badge != null and is_instance_valid(_transform_badge):
			_transform_badge.visible = false
		_set_paperdoll_layers_visible(true)
		return

	_set_paperdoll_layers_visible(false)
	var resolved_path := sprite_path
	var static_fallback_path := ""
	var mob_label := "Monstro #%d" % _transformed_mob_id
	var ml: MainLoop = Engine.get_main_loop()
	if ml is SceneTree:
		var gs: Node = (ml as SceneTree).root.get_node_or_null("GameState")
		if gs != null:
			# Prioridade 1: SpriteFrames animado canônico de NPC/Mob (ex.: mob_yellow_puma.tres, mob_scarecrow_anim.tres)
			var npc_def: Variant = gs.call("get_npc_def", _transformed_mob_id)
			if npc_def is Dictionary and not npc_def.is_empty():
				mob_label = str(npc_def.get("name_ptbr", mob_label))
				if resolved_path.is_empty():
					var npc_sp := str(npc_def.get("sprite", npc_def.get("sprite_idle", "")))
					if not npc_sp.is_empty() and ResourceLoader.exists(npc_sp):
						resolved_path = npc_sp
			var mb_cat: Variant = gs.get("monsterbook_catalog")
			if mb_cat is Dictionary and mb_cat.has(_transformed_mob_id):
				var entry: Dictionary = mb_cat[_transformed_mob_id]
				if mob_label.begins_with("Monstro #"):
					mob_label = str(entry.get("name_ptbr", mob_label))
				if resolved_path.is_empty():
					var anim_sp := str(entry.get("sprite_path", entry.get("sprite_frames", "")))
					if not anim_sp.is_empty() and ResourceLoader.exists(anim_sp):
						resolved_path = anim_sp
				static_fallback_path = str(entry.get("card_art_path", ""))

	if resolved_path.is_empty():
		var known_tres := {
			20: "res://assets/npcs/mob_scarecrow_anim.tres",
			21: "res://assets/mobs/mob_yellow_puma.tres",
			63: "res://assets/mobs/mob_blue_puma.tres",
			64: "res://assets/mobs/mob_red_puma.tres",
			74: "res://assets/mobs/mob_leaf_puma.tres",
			510: "res://assets/mobs/mob_tiger_statue.tres",
		}
		var candidates: Array[String] = []
		if known_tres.has(_transformed_mob_id):
			candidates.append(str(known_tres[_transformed_mob_id]))
		candidates.append("res://assets/mobs/mob_%d.tres" % _transformed_mob_id)
		candidates.append("res://assets/mobs/mob_%d/mob_%d.tres" % [_transformed_mob_id, _transformed_mob_id])
		if not static_fallback_path.is_empty():
			candidates.append(static_fallback_path)
		candidates.append("res://assets/mobs/mob_%d.png" % _transformed_mob_id)
		for c in candidates:
			if not c.is_empty() and ResourceLoader.exists(c):
				resolved_path = c
				break

	var applied_visual := false
	if not resolved_path.is_empty() and ResourceLoader.exists(resolved_path):
		var res: Resource = load(resolved_path)
		if res is SpriteFrames:
			if _transform_anim_sprite == null:
				_transform_anim_sprite = AnimatedSprite2D.new()
				_transform_anim_sprite.name = "TransformAnimSprite"
				_transform_anim_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
				_transform_anim_sprite.centered = true
				_transform_anim_sprite.position = Vector2(0.0, -34.0)
				visual_root.add_child(_transform_anim_sprite)
			if _transform_static_sprite != null:
				_transform_static_sprite.visible = false
			_transform_anim_sprite.sprite_frames = res as SpriteFrames
			_transform_anim_sprite.visible = true
			_play_transform_anim(_base_anim)
			applied_visual = true
		elif res is Texture2D:
			if _transform_static_sprite == null:
				_transform_static_sprite = Sprite2D.new()
				_transform_static_sprite.name = "TransformStaticSprite"
				_transform_static_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
				_transform_static_sprite.centered = true
				_transform_static_sprite.position = Vector2(0.0, -34.0)
				visual_root.add_child(_transform_static_sprite)
			if _transform_anim_sprite != null:
				_transform_anim_sprite.visible = false
			var tex := res as Texture2D
			_transform_static_sprite.texture = tex
			var sz := tex.get_size()
			var max_dim := maxf(sz.x, sz.y)
			if max_dim > 72.0:
				var sc := 64.0 / max_dim
				_transform_static_sprite.scale = Vector2(sc, sc)
			else:
				_transform_static_sprite.scale = Vector2.ONE
			_transform_static_sprite.visible = true
			applied_visual = true

	if not applied_visual:
		if _transform_badge == null:
			_transform_badge = Label.new()
			_transform_badge.name = "TransformBadge"
			_transform_badge.position = Vector2(-50.0, -64.0)
			_transform_badge.size = Vector2(100.0, 24.0)
			_transform_badge.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
			_transform_badge.add_theme_font_size_override("font_size", 11)
			_transform_badge.add_theme_color_override("font_color", Color(1.0, 0.88, 0.36))
			_transform_badge.add_theme_constant_override("outline_size", 3)
			add_child(_transform_badge)
		_transform_badge.text = "[%s]" % mob_label
		_transform_badge.visible = true
		_set_paperdoll_layers_visible(true)
	elif _transform_badge != null:
		_transform_badge.visible = false


func _set_paperdoll_layers_visible(vis: bool) -> void:
	for layer in _all_layers():
		if layer == null:
			continue
		if vis:
			layer.visible = (layer.sprite_frames != null)
		else:
			layer.visible = false


func _play_transform_anim(logical: String) -> void:
	if _transform_anim_sprite == null or not _transform_anim_sprite.visible or _transform_anim_sprite.sprite_frames == null:
		return
	var sf := _transform_anim_sprite.sprite_frames
	var candidates: Array[String] = []
	match logical:
		"walk", "run":
			candidates = ["walk", "move", "run", "idle", "default"]
		"attack":
			candidates = ["attack", "hit", "idle", "default"]
		_:
			candidates = ["idle", "stance", "default", "walk"]
	for cname in candidates:
		if sf.has_animation(cname):
			if _transform_anim_sprite.animation != cname or not _transform_anim_sprite.is_playing():
				_transform_anim_sprite.play(cname)
			return
	var all_names := sf.get_animation_names()
	if all_names.size() > 0:
		_transform_anim_sprite.play(all_names[0])


func _assign_layer(layer: AnimatedSprite2D, res_path: String) -> void:
	var sf := _load_frames(res_path)
	layer.speed_scale = 0.0
	layer.pause()
	if sf != null:
		layer.sprite_frames = sf
		layer.visible = true
	else:
		layer.sprite_frames = null
		layer.visible = false


func set_facing(dir: int) -> void:
	_facing = -1 if dir < 0 else 1
	if is_node_ready():
		visual_root.scale.x = float(_facing)


func get_facing() -> int:
	return _facing


func get_resolved_appearance() -> Dictionary:
	return _current_appearance.duplicate(true)


func play_anim(anim_name: String) -> void:
	var normalized := anim_name.to_lower().strip_edges()
	if normalized == "idle" or normalized.is_empty():
		normalized = "stance"
	if normalized == "sit":
		if is_node_ready() and body_sprite.sprite_frames != null and body_sprite.sprite_frames.has_animation("sit"):
			normalized = "sit"
		else:
			normalized = "crouch"
	if not (normalized in ["stance", "walk", "run", "jump", "crouch", "sit"]):
		normalized = "stance"
	_base_anim = normalized

	if not is_node_ready():
		return
	if _transformed_mob_id > 0:
		_play_transform_anim(_base_anim)
		return
	if _is_attacking:
		return

	var resolved := _resolve_anim_name(_base_anim)
	if resolved == _active_anim and body_sprite.is_playing():
		return
	_apply_animation_all(resolved, false)


func play_attack() -> void:
	if not is_node_ready():
		return
	if _transformed_mob_id > 0:
		_play_transform_anim("attack")
		return
	_is_attacking = true
	_apply_animation_all(_attack_anim, true)


func _resolve_anim_name(logical: String) -> String:
	if _pose == "bow":
		return "%s_bow" % logical
	return logical


func _apply_animation_all(anim_name: String, force_restart: bool) -> void:
	if body_sprite.sprite_frames == null or not body_sprite.sprite_frames.has_animation(anim_name):
		return
	var keep_frame := (not force_restart) and (_active_anim == anim_name)
	var prev_frame := body_sprite.frame
	var prev_progress := body_sprite.frame_progress
	_active_anim = anim_name

	body_sprite.play(anim_name)
	if keep_frame:
		body_sprite.set_frame_and_progress(prev_frame, prev_progress)
	else:
		body_sprite.set_frame_and_progress(0, 0.0)

	# Apenas BodySprite roda .play(); todas as 8 camadas overlay seguem em lockstep passivo
	# (sem playback independente, eliminando desync de 1 frame por ordem na árvore).
	for layer in _overlay_layers():
		layer.speed_scale = 0.0
		layer.pause()
		if not layer.visible or layer.sprite_frames == null:
			continue
		if layer.sprite_frames.has_animation(anim_name):
			layer.animation = anim_name
			var cnt := layer.sprite_frames.get_frame_count(anim_name)
			if cnt > 0:
				layer.frame = mini(body_sprite.frame, cnt - 1)
		else:
			layer.stop()


func _sync_layers_to_body_frame() -> void:
	var anim := body_sprite.animation
	var f := body_sprite.frame
	for layer in _overlay_layers():
		if not layer.visible or layer.sprite_frames == null:
			continue
		if layer.sprite_frames.has_animation(anim):
			if layer.animation != anim:
				layer.animation = anim
			if layer.is_playing():
				layer.pause()
			layer.speed_scale = 0.0
			var cnt := layer.sprite_frames.get_frame_count(anim)
			if cnt > 0:
				layer.frame = mini(f, cnt - 1)


func _on_body_animation_finished() -> void:
	if _is_attacking:
		_is_attacking = false
		var back_anim := _resolve_anim_name(_base_anim)
		_apply_animation_all(back_anim, true)

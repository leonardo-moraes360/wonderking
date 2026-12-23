extends Area2D

## NPC interativo do tutorial (Mooke ID 16 e Eddie ID 17) com marcador de missão
## 2× HD (! dourado / ? prata / ? dourado) e interação por duplo clique ou tecla [E].

signal talked_to(npc_id: int, object_id: int)

const MOOKE_IDLE := preload("res://assets/npcs/npc_mooke_idle.tres")
const MOOKE_YELL := preload("res://assets/npcs/npc_mooke_yell.tres")
const EDDIE_IDLE := preload("res://assets/npcs/npc_eddie_idle.tres")
const QUEST_MARKERS := preload("res://assets/ui/hud/kit/hud_quest_markers.tres")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const MARKER_BASE_Y := -106.0

# Falas ambiente periódicas em PT-BR por NPC (paridade 2010: tutorial + Vila de Elgale frame_2418213 / frame_2520231 / frame_1984131)
const AMBIENT_SPEECH_BY_NPC := {
	16: {
		"style": "shout",
		"lines": [
			"Você!\nFique reto!",
			"Bem-vindo à Ilha de Elgale!\nHora de começar a aventura!",
		],
	},
	17: {
		"style": "white",
		"lines": [
			"Dedicação sem descanso\né o caminho para ser\no melhor.",
			"Use [Ctrl] para treinar\nnos Espantalhos!",
		],
	},
	529: {
		"style": "gray",
		"lines": [
			"Eu vendo poções, então\nclique duas vezes em mim!",
		],
	},
	524: {
		"style": "gray",
		"lines": [
			"Pressione [Enter] para\ncomeçar um bate-papo.",
		],
	},
	7: {
		"style": "white",
		"lines": [
			"Ahaha! Bem encontrado!\nHic!",
		],
	},
	8: {
		"style": "gray",
		"lines": [
			"O que traz você à nossa\ncidade? Precisa de um\nguia?",
		],
	},
	14: {
		"style": "white",
		"lines": [
			"Sou Serin do Armazém de Lora.\nGuarde seus tesouros com\nsegurança aqui!",
		],
	},
	442: {
		"style": "white",
		"lines": [
			"Wapi da Vila de Elgale!\nO transporte mais rápido\nda região!",
		],
	},
	537: {
		"style": "white",
		"lines": [
			"Picaretas à venda!\nCompre algumas antes\nde entrar na Mina!",
		],
	},
	298: {
		"style": "white",
		"lines": [
			"Ingredientes fresquinhos\npara o melhor ensopado\nde Elgale!",
		],
	},
	13: {
		"style": "white",
		"lines": [
			"Proteja a Vila de Elgale,\njovem aventureiro!",
		],
	},
}

# Emblemas de serviço da Vila de Elgale (ícone à esquerda + 2 linhas: função + nome — frame_2418213 / frame_2520231)
const TOWN_SERVICE_BADGE_BY_NPC := {
	298: {"role": "Mestre Cuca", "icon": "chef"},
	442: {"role": "Teleporte", "icon": "warp"},
	14: {"role": "Armazém", "icon": "warehouse"},
	537: {"role": "Mineração", "icon": "mining"},
	10: {"role": "Ferreiro", "icon": "weapon"},
	9: {"role": "Armaduras", "icon": "armor"},
	11: {"role": "Poções", "icon": "potion"},
	12: {"role": "Mercadora", "icon": "shop"},
	13: {"role": "Chefe da Vila", "icon": "chief"},
}


class _NpcRoleIcon extends Control:
	var icon_kind: String = "shop"

	func _init(kind: String) -> void:
		icon_kind = kind
		custom_minimum_size = Vector2(22, 22)
		size = Vector2(22, 22)
		mouse_filter = Control.MOUSE_FILTER_IGNORE

	func _draw() -> void:
		match icon_kind:
			"chef":
				# Chapéu de Chef branco com faixa dourada (frame_2418213)
				draw_circle(Vector2(7, 8), 4.5, Color(0.98, 0.98, 1.0))
				draw_circle(Vector2(11, 6.5), 5.0, Color(1.0, 1.0, 1.0))
				draw_circle(Vector2(15, 8), 4.5, Color(0.98, 0.98, 1.0))
				draw_rect(Rect2(5, 10, 12, 7), Color(0.95, 0.95, 0.98))
				draw_rect(Rect2(5, 15, 12, 3), Color(0.96, 0.74, 0.18))
			"warp":
				# Diamante azul luminoso de Teleporte (frame_2418213)
				draw_colored_polygon(PackedVector2Array([
					Vector2(11, 2), Vector2(19, 8), Vector2(11, 20), Vector2(3, 8)
				]), Color(0.32, 0.78, 1.0))
				draw_colored_polygon(PackedVector2Array([
					Vector2(11, 4), Vector2(16, 8), Vector2(11, 15), Vector2(6, 8)
				]), Color(0.76, 0.95, 1.0))
			"warehouse":
				# Chave dourada de Armazém (frame_2520231)
				draw_circle(Vector2(8, 8), 4.5, Color(1.0, 0.84, 0.24))
				draw_circle(Vector2(8, 8), 2.0, Color(0.18, 0.14, 0.06))
				draw_rect(Rect2(10, 10, 8, 3), Color(1.0, 0.84, 0.24))
				draw_rect(Rect2(15, 13, 3, 4), Color(1.0, 0.84, 0.24))
			"mining":
				# Picareta de Mineração
				draw_line(Vector2(5, 18), Vector2(16, 7), Color(0.66, 0.44, 0.20), 2.5)
				draw_line(Vector2(8, 5), Vector2(18, 13), Color(0.78, 0.84, 0.92), 3.0)
			"weapon":
				# Martelo/bigorna de Ferreiro
				draw_line(Vector2(6, 18), Vector2(14, 10), Color(0.66, 0.44, 0.20), 2.5)
				draw_rect(Rect2(9, 4, 10, 6), Color(0.80, 0.84, 0.90))
			"armor":
				# Escudo azul/prata de Armaduras
				draw_colored_polygon(PackedVector2Array([
					Vector2(5, 4), Vector2(17, 4), Vector2(16, 13), Vector2(11, 19), Vector2(6, 13)
				]), Color(0.42, 0.66, 0.96))
			"potion":
				# Frasco vermelho de Poções
				draw_rect(Rect2(9, 3, 4, 4), Color(0.86, 0.88, 0.94))
				draw_circle(Vector2(11, 13), 6.0, Color(0.95, 0.24, 0.30))
			_:
				# Estrela/medalhão dourado (Chefe / Mercador)
				draw_circle(Vector2(11, 11), 6.5, Color(1.0, 0.82, 0.24))
				draw_circle(Vector2(11, 11), 3.2, Color(1.0, 0.96, 0.72))

@onready var npc_sprite: AnimatedSprite2D = %NpcSprite
@onready var quest_marker: AnimatedSprite2D = %QuestMarker
@onready var prompt_sprite: Sprite2D = %PromptSprite
@onready var name_label: Label = %NameLabel

var npc_id: int = 16
var object_id: int = 0
var npc_name: String = "Mooke"
var _player_near: bool = false
var _bob_time: float = 0.0
var _bubble_root: Node2D = null
var _bubble_label: Label = null
var _ambient_lines: Array[String] = []
var _ambient_style: String = "white"
var _ambient_index: int = 0
var _ambient_timer: float = 2.0
var _ambient_visible: bool = false
var _service_badge: PanelContainer = null


func _ready() -> void:
	input_pickable = true
	quest_marker.sprite_frames = QUEST_MARKERS
	quest_marker.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	quest_marker.scale = Vector2(0.5, 0.5)
	prompt_sprite.visible = false
	input_event.connect(_on_input_event)
	mouse_entered.connect(_on_mouse_entered)
	mouse_exited.connect(_on_mouse_exited)
	GameState.quests_updated.connect(update_quest_marker)


func _exit_tree() -> void:
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)
	if GameState.quests_updated.is_connected(update_quest_marker):
		GameState.quests_updated.disconnect(update_quest_marker)


func _process(delta: float) -> void:
	if quest_marker != null and quest_marker.visible:
		_bob_time += delta
		quest_marker.position.y = MARKER_BASE_Y + sin(_bob_time * 3.6) * 3.5
	_tick_ambient_bubble(delta)


func _on_mouse_entered() -> void:
	if CursorManager != null:
		CursorManager.set_world_hover_cursor(CursorManager.CursorType.TALK, self)


func _on_mouse_exited() -> void:
	if CursorManager != null:
		CursorManager.clear_world_hover_cursor(self)


func setup(data: Dictionary) -> void:
	npc_id = int(data.get("npc_id", data.get("id", 16)))
	object_id = int(data.get("object_id", 0))
	var def := GameState.get_npc_def(npc_id)
	npc_name = str(data.get("name", def.get("name_ptbr", "NPC")))
	name_label.text = npc_name

	var px := float(data.get("x", 1027.0))
	var py := float(data.get("y", data.get("foothold_y", 491.0)))
	global_position = Vector2(px, py)

	if npc_id == 16:
		npc_sprite.sprite_frames = MOOKE_IDLE
		npc_sprite.position = Vector2(0, -44)
		npc_sprite.play("idle")
	elif npc_id == 17:
		npc_sprite.sprite_frames = EDDIE_IDLE
		npc_sprite.position = Vector2(0, -40)
		npc_sprite.play("idle")
	else:
		var sprite_path := str(data.get("sprite", def.get("sprite_idle", def.get("sprite", ""))))
		var loaded_sf: SpriteFrames = null
		if not sprite_path.is_empty() and ResourceLoader.exists(sprite_path):
			var res: Resource = load(sprite_path)
			if res is SpriteFrames:
				loaded_sf = res as SpriteFrames
		if loaded_sf != null:
			npc_sprite.sprite_frames = loaded_sf
			var anim_name := "idle" if loaded_sf.has_animation("idle") else (loaded_sf.get_animation_names()[0] if loaded_sf.get_animation_names().size() > 0 else "")
			var frame_h := 88.0
			if not anim_name.is_empty() and loaded_sf.get_frame_count(anim_name) > 0:
				var tex := loaded_sf.get_frame_texture(anim_name, 0)
				if tex != null:
					frame_h = tex.get_size().y
			npc_sprite.position = Vector2(0, -frame_h * 0.5)
			if not anim_name.is_empty():
				npc_sprite.play(anim_name)
		else:
			npc_sprite.sprite_frames = MOOKE_IDLE
			npc_sprite.position = Vector2(0, -44)
			npc_sprite.play("idle")

	update_quest_marker()
	_configure_service_badge()
	_configure_ambient_bubble(def)


func _configure_service_badge() -> void:
	if _service_badge != null and is_instance_valid(_service_badge):
		_service_badge.queue_free()
		_service_badge = null
	if not TOWN_SERVICE_BADGE_BY_NPC.has(npc_id):
		name_label.visible = true
		return

	# Paridade 2010 (frame_2418213 / frame_2520231): placa escura arredondada com ícone à esquerda + 2 linhas (função + nome)
	name_label.visible = false
	var cfg: Dictionary = TOWN_SERVICE_BADGE_BY_NPC[npc_id]
	var role_txt := str(cfg.get("role", "Serviço"))
	var icon_kind := str(cfg.get("icon", "shop"))

	_service_badge = PanelContainer.new()
	_service_badge.name = "NpcServiceBadge"
	_service_badge.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_service_badge.z_index = 8
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.06, 0.08, 0.12, 0.84)
	sb.border_color = Color(0.82, 0.86, 0.92, 0.72)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(6)
	sb.content_margin_left = 5.0
	sb.content_margin_right = 7.0
	sb.content_margin_top = 2.0
	sb.content_margin_bottom = 2.0
	_service_badge.add_theme_stylebox_override("panel", sb)

	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 5)
	h.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_service_badge.add_child(h)

	var icon_ctrl := _NpcRoleIcon.new(icon_kind)
	h.add_child(icon_ctrl)

	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", -1)
	v.mouse_filter = Control.MOUSE_FILTER_IGNORE
	h.add_child(v)

	var rl := Label.new()
	rl.text = role_txt
	rl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	rl.add_theme_font_override("font", FONT_UI_BOLD)
	rl.add_theme_font_size_override("font_size", 9)
	rl.add_theme_color_override("font_color", Color(0.95, 0.96, 1.0, 0.96))
	rl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	v.add_child(rl)

	var nl := Label.new()
	nl.text = npc_name
	nl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	nl.add_theme_font_override("font", FONT_UI_BOLD)
	nl.add_theme_font_size_override("font_size", 10)
	nl.add_theme_color_override("font_color", Color(0.96, 0.96, 0.56, 1.0))
	nl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	v.add_child(nl)

	var est_w := clampf(float(maxi(role_txt.length(), npc_name.length())) * 6.4 + 38.0, 86.0, 156.0)
	_service_badge.custom_minimum_size = Vector2(est_w, 28.0)
	_service_badge.position = Vector2(-est_w * 0.5, -104.0)
	add_child(_service_badge)


func _configure_ambient_bubble(def: Dictionary) -> void:
	_ambient_lines.clear()
	_ambient_style = "white"
	if AMBIENT_SPEECH_BY_NPC.has(npc_id):
		var cfg: Dictionary = AMBIENT_SPEECH_BY_NPC[npc_id]
		_ambient_style = str(cfg.get("style", "white"))
		for ln in cfg.get("lines", []):
			_ambient_lines.append(str(ln))
	else:
		var greet := str(def.get("greeting_ptbr", "")).strip_edges()
		if not greet.is_empty():
			_ambient_lines.append(greet)
			_ambient_style = "gray" if bool(def.get("is_shop", false)) else "white"

	if _ambient_lines.is_empty():
		return
	_build_ambient_bubble_node(_ambient_style)
	_ambient_index = 0
	_ambient_visible = false
	_ambient_timer = 1.0 if npc_id == 16 else (2.2 + float(object_id % 4) * 1.4)


func _build_ambient_bubble_node(style_kind: String) -> void:
	if _bubble_root != null and is_instance_valid(_bubble_root):
		_bubble_root.queue_free()
	_bubble_root = Node2D.new()
	_bubble_root.name = "AmbientSpeechBubble"
	_bubble_root.z_index = 18
	_bubble_root.visible = false
	add_child(_bubble_root)

	if style_kind == "shout":
		# Balão pontiagudo azul/branco estilo grito do Mooke (frame_257298 / frame_297806)
		_bubble_root.position = Vector2(-58.0, -76.0)
		var outer := Polygon2D.new()
		outer.color = Color(0.24, 0.64, 0.96, 0.98)
		outer.polygon = PackedVector2Array([
			Vector2(-68, -42), Vector2(-34, -30), Vector2(-16, -46), Vector2(4, -30),
			Vector2(30, -44), Vector2(46, -24), Vector2(72, -32), Vector2(54, -6),
			Vector2(70, 12), Vector2(46, 16), Vector2(56, 36), Vector2(22, 22),
			Vector2(8, 38), Vector2(-8, 22), Vector2(-34, 34), Vector2(-36, 16),
			Vector2(-68, 22), Vector2(-50, -2),
		])
		_bubble_root.add_child(outer)

		var inner := Polygon2D.new()
		inner.color = Color(0.98, 0.99, 1.0, 0.98)
		inner.scale = Vector2(0.88, 0.84)
		inner.polygon = outer.polygon
		_bubble_root.add_child(inner)

		_bubble_label = Label.new()
		_bubble_label.position = Vector2(-46.0, -24.0)
		_bubble_label.size = Vector2(92.0, 46.0)
		_bubble_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		_bubble_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		_bubble_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		_bubble_label.add_theme_font_override("font", FONT_UI_BOLD)
		_bubble_label.add_theme_font_size_override("font_size", 10)
		_bubble_label.add_theme_color_override("font_color", Color(0.10, 0.22, 0.44, 1.0))
		_bubble_label.add_theme_constant_override("line_spacing", -1)
		_bubble_root.add_child(_bubble_label)
	else:
		# Balão arredondado branco (Eddie) ou cinza (Jena / Mercadores)
		var is_gray := (style_kind == "gray")
		_bubble_root.position = Vector2(12.0, -142.0) if not is_gray else Vector2(18.0, -148.0)

		var panel := PanelContainer.new()
		panel.position = Vector2(-74.0, -34.0)
		panel.custom_minimum_size = Vector2(148.0, 56.0)
		panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.56, 0.56, 0.58, 0.94) if is_gray else Color(0.99, 0.99, 1.0, 0.96)
		sb.border_color = Color(0.10, 0.10, 0.12, 0.96)
		sb.set_border_width_all(1)
		sb.set_corner_radius_all(8)
		sb.content_margin_left = 8.0
		sb.content_margin_right = 8.0
		sb.content_margin_top = 6.0
		sb.content_margin_bottom = 6.0
		panel.add_theme_stylebox_override("panel", sb)
		_bubble_root.add_child(panel)

		var tail := Polygon2D.new()
		tail.color = sb.bg_color
		tail.polygon = PackedVector2Array([
			Vector2(-12, 21), Vector2(0, 21), Vector2(-10, 32),
		])
		_bubble_root.add_child(tail)

		_bubble_label = Label.new()
		_bubble_label.custom_minimum_size = Vector2(132.0, 0.0)
		_bubble_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		_bubble_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_LEFT
		_bubble_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		_bubble_label.add_theme_font_override("font", FONT_UI_REG)
		_bubble_label.add_theme_font_size_override("font_size", 10)
		_bubble_label.add_theme_color_override("font_color", Color(0.06, 0.06, 0.08, 1.0))
		_bubble_label.add_theme_constant_override("line_spacing", 1)
		panel.add_child(_bubble_label)


func _tick_ambient_bubble(delta: float) -> void:
	if _bubble_root == null or _ambient_lines.is_empty():
		return
	_ambient_timer -= delta
	if _ambient_timer > 0.0:
		return
	if not _ambient_visible:
		_ambient_visible = true
		_bubble_label.text = _ambient_lines[_ambient_index % _ambient_lines.size()]
		_ambient_index = (_ambient_index + 1) % _ambient_lines.size()
		_bubble_root.visible = true
		_bubble_root.modulate.a = 0.0
		var tw := _bubble_root.create_tween()
		tw.tween_property(_bubble_root, "modulate:a", 1.0, 0.22)
		if npc_id == 16 and _ambient_style == "shout":
			npc_sprite.sprite_frames = MOOKE_YELL
			npc_sprite.play("yell")
			get_tree().create_timer(1.1).timeout.connect(func() -> void:
				if is_instance_valid(self) and npc_id == 16:
					npc_sprite.sprite_frames = MOOKE_IDLE
					npc_sprite.play("idle")
			)
		_ambient_timer = 4.8
	else:
		_ambient_visible = false
		var tw := _bubble_root.create_tween()
		tw.tween_property(_bubble_root, "modulate:a", 0.0, 0.25)
		tw.tween_callback(func() -> void:
			if is_instance_valid(_bubble_root) and not _ambient_visible:
				_bubble_root.visible = false
		)
		_ambient_timer = randf_range(4.5, 7.5)


func set_player_near(near: bool) -> void:
	_player_near = near
	prompt_sprite.visible = near


func is_player_near() -> bool:
	return _player_near


func trigger_talk() -> void:
	if npc_id == 16:
		npc_sprite.sprite_frames = MOOKE_YELL
		npc_sprite.play("yell")
		get_tree().create_timer(1.2).timeout.connect(func() -> void:
			if is_instance_valid(self):
				npc_sprite.sprite_frames = MOOKE_IDLE
				npc_sprite.play("idle")
		)
	talked_to.emit(npc_id, object_id)
	if NetworkClient.is_ws_connected():
		NetworkClient.send_npc_talk(npc_id, object_id)


func update_quest_marker() -> void:
	var def := GameState.get_npc_def(npc_id)
	var qids: Array = def.get("quest_ids", [])
	var has_turnin := false
	var has_available := false
	var has_in_progress := false

	for qid_var in qids:
		var qid := int(qid_var)
		if not GameState.quests_state.has(qid):
			has_available = true
		else:
			var qst: Dictionary = GameState.quests_state[qid]
			var status := str(qst.get("status", "available"))
			if status == "active":
				var prog := int(qst.get("progress", 0))
				var req := int(qst.get("required", 1))
				if prog >= req:
					has_turnin = true
				else:
					has_in_progress = true
			elif status == "available":
				has_available = true

	if has_turnin:
		quest_marker.visible = true
		quest_marker.play("complete")
	elif has_available:
		quest_marker.visible = true
		quest_marker.play("available")
	elif has_in_progress:
		quest_marker.visible = true
		quest_marker.play("in_progress")
	else:
		quest_marker.visible = false


func _on_input_event(_viewport: Viewport, event: InputEvent, _shape_idx: int) -> void:
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		get_viewport().set_input_as_handled()
		if event.double_click or _player_near:
			trigger_talk()
		elif AudioManager != null:
			AudioManager.play_sfx("ui_click")

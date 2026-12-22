extends Area2D

## NPC interativo do tutorial (Mooke ID 16 e Eddie ID 17) com marcador de missão
## 2× HD (! dourado / ? prata / ? dourado) e interação por duplo clique ou tecla [E].

signal talked_to(npc_id: int, object_id: int)

const MOOKE_IDLE := preload("res://assets/npcs/npc_mooke_idle.tres")
const MOOKE_YELL := preload("res://assets/npcs/npc_mooke_yell.tres")
const EDDIE_IDLE := preload("res://assets/npcs/npc_eddie_idle.tres")
const QUEST_MARKERS := preload("res://assets/ui/hud/kit/hud_quest_markers.tres")
const MARKER_BASE_Y := -106.0

@onready var npc_sprite: AnimatedSprite2D = %NpcSprite
@onready var quest_marker: AnimatedSprite2D = %QuestMarker
@onready var prompt_sprite: Sprite2D = %PromptSprite
@onready var name_label: Label = %NameLabel

var npc_id: int = 16
var object_id: int = 0
var npc_name: String = "Mooke"
var _player_near: bool = false
var _bob_time: float = 0.0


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

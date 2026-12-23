extends Node

## Gerenciador central de ponteiros de mouse customizados do Wonder King Online.
## Espelha o sistema CMagicCursur original (GameCursor.obj):
##   - PRIMARY (0): Orbe Alado azul animado (ocioso / padrão)
##   - SHOOT (1): Mira metálica centralizada (ataque à distância)
##   - HAND_HOVER (2): Luva branca apontando (hover em botões/controles)
##   - HAND_CLICK (3): Luva branca pressionada (clique em controles)
##   - TARGET (4): Varinha mágica de cristal azul animada (mira de magia)
##   - SWORD (5): Adaga/espada de cristal animada (hover em monstros)
##   - GRAB_OPEN (6) / GRAB_CLOSED (7): Luva de arrastar/soltar
##   - TALK (8): Balão de fala animado '...' (hover em NPCs)
##   - INSPECT (9): Lupa animada '?' (inspeção)
##
## Renderiza assets 2x HD com filtragem Linear em escala 0.5 no CanvasLayer topo (128),
## garantindo nitidez HiDPI em 1024x768 e janelas maximizadas, sem alterar os sprites
## pixel-art in-game (Nearest).

signal cursor_changed(cursor_type: int)

enum CursorType {
	PRIMARY = 0,
	SHOOT = 1,
	HAND_HOVER = 2,
	HAND_CLICK = 3,
	TARGET = 4,
	SWORD = 5,
	GRAB_OPEN = 6,
	GRAB_CLOSED = 7,
	TALK = 8,
	INSPECT = 9,
}

const CURSOR_RESOURCES := {
	CursorType.PRIMARY: "res://assets/ui/cursors/cursor_primary.tres",
	CursorType.SHOOT: "res://assets/ui/cursors/cursor_shoot.tres",
	CursorType.HAND_HOVER: "res://assets/ui/cursors/cursor_hand.tres",
	CursorType.HAND_CLICK: "res://assets/ui/cursors/cursor_hand.tres",
	CursorType.TARGET: "res://assets/ui/cursors/cursor_target.tres",
	CursorType.SWORD: "res://assets/ui/cursors/cursor_sword.tres",
	CursorType.GRAB_OPEN: "res://assets/ui/cursors/cursor_grab.tres",
	CursorType.GRAB_CLOSED: "res://assets/ui/cursors/cursor_grab.tres",
	CursorType.TALK: "res://assets/ui/cursors/cursor_talk.tres",
	CursorType.INSPECT: "res://assets/ui/cursors/cursor_inspect.tres",
}

const CURSOR_ANIMS := {
	CursorType.PRIMARY: &"default",
	CursorType.SHOOT: &"default",
	CursorType.HAND_HOVER: &"hover",
	CursorType.HAND_CLICK: &"click",
	CursorType.TARGET: &"default",
	CursorType.SWORD: &"default",
	CursorType.GRAB_OPEN: &"open",
	CursorType.GRAB_CLOSED: &"closed",
	CursorType.TALK: &"default",
	CursorType.INSPECT: &"default",
}

## Hotspots calibrados em pixels lógicos 1x (a textura 2x é desenhada em escala 0.5).
const CURSOR_HOTSPOTS_1X := {
	CursorType.PRIMARY: Vector2(3.0, 2.0),
	CursorType.SHOOT: Vector2(30.0, 30.0),
	CursorType.HAND_HOVER: Vector2(6.0, 3.0),
	CursorType.HAND_CLICK: Vector2(2.0, 9.0),
	CursorType.TARGET: Vector2(8.0, 8.0),
	CursorType.SWORD: Vector2(1.0, 1.0),
	CursorType.GRAB_OPEN: Vector2(13.0, 16.0),
	CursorType.GRAB_CLOSED: Vector2(13.0, 14.0),
	CursorType.TALK: Vector2(13.0, 22.0),
	CursorType.INSPECT: Vector2(11.0, 20.0),
}

## Pausa breve no quadro 0 do Orbe Alado antes do brilho diagonal (espelha GameCursor [50,6,6,6,6,6]).
const PRIMARY_IDLE_HOLD_SEC := 1.25
const PRIMARY_GLEAM_STEP_SEC := 0.085

var _layer: CanvasLayer = null
var _sprite: AnimatedSprite2D = null
var _frames_cache: Dictionary = {} # String path -> SpriteFrames
var _current_cursor: int = CursorType.PRIMARY
var _override_cursor: int = -1
var _world_hover_cursor: int = -1
var _world_hover_owner: WeakRef = null
var _left_pressed: bool = false
var _mouse_in_window: bool = true
var _primary_timer: float = 0.0
var _primary_frame_idx: int = 0
var _enabled: bool = true


func _is_headless() -> bool:
	return DisplayServer.get_name() == "headless"


func _ready() -> void:
	process_mode = Node.PROCESS_MODE_ALWAYS
	_preload_all_frames()
	_build_cursor_layer()
	_apply_cursor_visual(CursorType.PRIMARY, true)
	if not _is_headless() and _enabled:
		Input.set_mouse_mode(Input.MOUSE_MODE_HIDDEN)
		_sync_cursor_position()


func _exit_tree() -> void:
	if not _is_headless():
		Input.set_mouse_mode(Input.MOUSE_MODE_VISIBLE)
	_frames_cache.clear()


func _preload_all_frames() -> void:
	for path in CURSOR_RESOURCES.values():
		if _frames_cache.has(path):
			continue
		if ResourceLoader.exists(path):
			var res := load(path)
			if res is SpriteFrames:
				_frames_cache[path] = res
			else:
				push_warning("CursorManager: recurso inválido em '%s'" % path)
		else:
			push_warning("CursorManager: arquivo ausente '%s'" % path)


func _build_cursor_layer() -> void:
	_layer = CanvasLayer.new()
	_layer.name = "WonderKingCursorLayer"
	_layer.layer = 128
	add_child(_layer)

	_sprite = AnimatedSprite2D.new()
	_sprite.name = "CursorSprite"
	_sprite.centered = false
	_sprite.scale = Vector2(0.5, 0.5) # 2x HD asset -> tamanho lógico 1x com nitidez HiDPI
	_sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	_sprite.visible = not _is_headless()
	_layer.add_child(_sprite)


func _notification(what: int) -> void:
	if _is_headless():
		return
	match what:
		NOTIFICATION_WM_MOUSE_EXIT:
			_mouse_in_window = false
			if _sprite != null:
				_sprite.visible = false
		NOTIFICATION_WM_MOUSE_ENTER:
			_mouse_in_window = true
			if _enabled:
				Input.set_mouse_mode(Input.MOUSE_MODE_HIDDEN)
				if _sprite != null:
					_sprite.visible = true
				_sync_cursor_position()
		NOTIFICATION_APPLICATION_FOCUS_IN:
			if _enabled and _mouse_in_window:
				Input.set_mouse_mode(Input.MOUSE_MODE_HIDDEN)


func _input(event: InputEvent) -> void:
	if not _enabled or _is_headless():
		return
	if event is InputEventMouseMotion:
		_sync_cursor_position()
	elif event is InputEventMouseButton:
		var mb := event as InputEventMouseButton
		if mb.button_index == MOUSE_BUTTON_LEFT:
			_left_pressed = mb.pressed
		_sync_cursor_position()
		_refresh_resolved_cursor()


func _process(delta: float) -> void:
	if not _enabled or _is_headless():
		return
	_sync_cursor_position()
	_refresh_resolved_cursor()
	_tick_primary_gleam(delta)


func _sync_cursor_position() -> void:
	if _sprite == null:
		return
	var vp := get_viewport()
	if vp == null:
		return
	var mouse_pos := vp.get_mouse_position()
	var hotspot: Vector2 = CURSOR_HOTSPOTS_1X.get(_current_cursor, Vector2.ZERO)
	_sprite.position = mouse_pos - hotspot


func _tick_primary_gleam(delta: float) -> void:
	if _current_cursor != CursorType.PRIMARY or _sprite == null or _sprite.sprite_frames == null:
		return
	var frame_count := _sprite.sprite_frames.get_frame_count(&"default")
	if frame_count <= 1:
		return
	_primary_timer += delta
	var wait_time := PRIMARY_IDLE_HOLD_SEC if _primary_frame_idx == 0 else PRIMARY_GLEAM_STEP_SEC
	if _primary_timer >= wait_time:
		_primary_timer -= wait_time
		_primary_frame_idx = (_primary_frame_idx + 1) % frame_count
		_sprite.frame = _primary_frame_idx


func _refresh_resolved_cursor() -> void:
	var desired := _resolve_cursor_type()
	if desired != _current_cursor:
		_apply_cursor_visual(desired, false)


func _resolve_cursor_type() -> int:
	# 1. Override explícito (ex.: mira de magia TARGET, mira de tiro SHOOT, modo INSPECT)
	if _override_cursor >= 0:
		return _override_cursor

	var vp := get_viewport()
	if vp != null:
		# 2. Arrasto nativo de UI (Drag & Drop de inventário/slots)
		if vp.gui_is_dragging():
			return CursorType.GRAB_CLOSED

		# 3. Controle de UI sob o ponteiro
		var hovered := vp.gui_get_hovered_control()
		if hovered != null and is_instance_valid(hovered):
			var shape := hovered.mouse_default_cursor_shape
			if shape == Control.CURSOR_DRAG or shape == Control.CURSOR_CAN_DROP:
				return CursorType.GRAB_CLOSED if _left_pressed else CursorType.GRAB_OPEN
			if shape == Control.CURSOR_HELP:
				return CursorType.INSPECT
			if shape == Control.CURSOR_CROSS:
				return CursorType.SHOOT
			if _is_interactive_control(hovered):
				return CursorType.HAND_CLICK if _left_pressed else CursorType.HAND_HOVER

	# 4. Hover em entidades do mundo (NPCs -> TALK, Mobs -> SWORD)
	if _world_hover_cursor >= 0:
		if _world_hover_owner == null or _world_hover_owner.get_ref() != null:
			return _world_hover_cursor
		_world_hover_cursor = -1
		_world_hover_owner = null

	# 5. Padrão clássico Wonder King Online (Primary_Cursor — Orbe Alado azul)
	return CursorType.PRIMARY


func _is_interactive_control(ctrl: Control) -> bool:
	if ctrl.mouse_default_cursor_shape == Control.CURSOR_POINTING_HAND:
		return true
	if ctrl is BaseButton:
		return not (ctrl as BaseButton).disabled
	if ctrl is LineEdit:
		return (ctrl as LineEdit).editable
	if ctrl is TextEdit:
		return (ctrl as TextEdit).editable
	if ctrl is Slider or ctrl is ScrollBar or ctrl is TabBar or ctrl is SpinBox or ctrl is ItemList or ctrl is Tree:
		return true
	return false


func _apply_cursor_visual(cursor_type: int, force: bool) -> void:
	if not force and cursor_type == _current_cursor:
		return
	_current_cursor = cursor_type

	if _sprite == null:
		cursor_changed.emit(cursor_type)
		return

	var path: String = CURSOR_RESOURCES.get(cursor_type, CURSOR_RESOURCES[CursorType.PRIMARY])
	var sf: SpriteFrames = _frames_cache.get(path, null)
	if sf == null:
		cursor_changed.emit(cursor_type)
		return

	var anim_name: StringName = CURSOR_ANIMS.get(cursor_type, &"default")
	if _sprite.sprite_frames != sf:
		_sprite.sprite_frames = sf

	if cursor_type == CursorType.PRIMARY:
		_sprite.stop()
		_sprite.animation = anim_name
		_primary_frame_idx = 0
		_primary_timer = 0.0
		_sprite.frame = 0
	elif sf.get_frame_count(anim_name) > 1:
		_sprite.play(anim_name)
	else:
		_sprite.stop()
		_sprite.animation = anim_name
		_sprite.frame = 0

	_sync_cursor_position()
	cursor_changed.emit(cursor_type)


## API pública compatível com UseCursor(int) original do Wonder King Online.
func use_cursor(cursor_type: int) -> void:
	if cursor_type == CursorType.PRIMARY:
		clear_override_cursor()
	else:
		set_override_cursor(cursor_type)


func set_override_cursor(cursor_type: int) -> void:
	if not CURSOR_RESOURCES.has(cursor_type):
		return
	_override_cursor = cursor_type
	_apply_cursor_visual(cursor_type, false)


func clear_override_cursor() -> void:
	_override_cursor = -1
	_refresh_resolved_cursor()


func set_world_hover_cursor(cursor_type: int, owner: Object = null) -> void:
	if not CURSOR_RESOURCES.has(cursor_type):
		return
	_world_hover_cursor = cursor_type
	_world_hover_owner = weakref(owner) if owner != null else null
	_refresh_resolved_cursor()


func clear_world_hover_cursor(owner: Object = null) -> void:
	if owner != null and _world_hover_owner != null:
		if _world_hover_owner.get_ref() != owner:
			return
	_world_hover_cursor = -1
	_world_hover_owner = null
	_refresh_resolved_cursor()


func get_current_cursor() -> int:
	return _current_cursor


func set_enabled(enabled: bool) -> void:
	_enabled = enabled
	if _is_headless():
		return
	if _sprite != null:
		_sprite.visible = _enabled and _mouse_in_window
	Input.set_mouse_mode(Input.MOUSE_MODE_HIDDEN if (_enabled and _mouse_in_window) else Input.MOUSE_MODE_VISIBLE)


func get_loaded_cursor_count() -> int:
	return _frames_cache.size()

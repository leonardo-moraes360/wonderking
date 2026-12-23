extends Node

## Gerenciador central de transições de cena (Fases 0 a 5) com fade suave.

const SCENES := {
	"splash": "res://scenes/ui/StartupSplashScreen.tscn",
	"login": "res://scenes/ui/LoginScreen.tscn",
	"channel": "res://scenes/ui/ChannelSelectScreen.tscn",
	"char_select": "res://scenes/ui/CharacterSlotsScreen.tscn",
	"char_create": "res://scenes/ui/CharacterCreateScreen.tscn",
	"loading": "res://scenes/ui/LoadingScreen.tscn",
	"tutorial_world": "res://scenes/world/TutorialWorld.tscn",
}

const LOBBY_FOOTER_SCENES := ["login", "channel", "char_select", "char_create"]
const LOBBY_FOOTER_HEIGHT := 19.0
const FADE_DIM_ALPHA := 0.92
const FADE_OUT_SEC := 0.25
const FADE_IN_SEC := 0.25

var current_scene_key: String = "splash"
var _transitioning: bool = false
var _fade_layer: CanvasLayer = null
var _input_blocker: Control = null
var _fade_rect: ColorRect = null


func _ready() -> void:
	_fade_layer = CanvasLayer.new()
	_fade_layer.layer = 100
	add_child(_fade_layer)

	_input_blocker = Control.new()
	_input_blocker.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_input_blocker.set_anchors_preset(Control.PRESET_FULL_RECT)
	_fade_layer.add_child(_input_blocker)

	_fade_rect = ColorRect.new()
	_fade_rect.color = Color(0, 0, 0, 0)
	_fade_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_fade_rect.set_anchors_preset(Control.PRESET_FULL_RECT)
	_fade_layer.add_child(_fade_rect)


func get_scene_path(scene_key: String) -> String:
	return str(SCENES.get(scene_key, ""))


func go_to(scene_key: String, instant: bool = false) -> void:
	if not SCENES.has(scene_key):
		push_error("SceneRouter: cena desconhecida '%s'" % scene_key)
		return
	if _transitioning and not instant:
		return

	var prev_key := current_scene_key
	var target_path: String = SCENES[scene_key]
	current_scene_key = scene_key

	if instant or _fade_rect == null:
		get_tree().change_scene_to_file(target_path)
		return

	var keep_footer := (prev_key in LOBBY_FOOTER_SCENES) and (scene_key in LOBBY_FOOTER_SCENES)
	_fade_rect.offset_bottom = -LOBBY_FOOTER_HEIGHT if keep_footer else 0.0
	var peak_alpha := FADE_DIM_ALPHA if keep_footer else 1.0

	_transitioning = true
	if _input_blocker != null:
		_input_blocker.mouse_filter = Control.MOUSE_FILTER_STOP
	var tween_out := create_tween()
	tween_out.tween_property(_fade_rect, "color:a", peak_alpha, FADE_OUT_SEC)
	await tween_out.finished

	var err := get_tree().change_scene_to_file(target_path)
	if err != OK:
		push_error("SceneRouter: falha ao carregar cena '%s' (erro %d)" % [target_path, err])

	var tween_in := create_tween()
	tween_in.tween_property(_fade_rect, "color:a", 0.0, FADE_IN_SEC)
	await tween_in.finished
	_fade_rect.offset_bottom = 0.0
	if _input_blocker != null:
		_input_blocker.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_transitioning = false

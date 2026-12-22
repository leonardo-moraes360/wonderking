extends Node

## Hot Module Reload (HMR) não-destrutivo para desenvolvimento do Wonder World (Godot 4.7.2).
## Recarrega janelas UI, catálogos JSON e cenas/entidades sem perder o WebSocket nem o GameState.
## Atalhos integrados via DevInspector: F8 (HMR imediato) e Ctrl+F10 (fast-restart para autoloads).

signal reloaded(target: String, files: Array)

const POLL_INTERVAL_SEC := 0.6
const TOAST_DURATION_SEC := 2.6

const WINDOW_FILE_MAP := {
	"inventory_window.gd": "inventory",
	"InventoryWindow.tscn": "inventory",
	"skill_window.gd": "skills",
	"SkillWindow.tscn": "skills",
	"monster_book_window.gd": "monsterbook",
	"MonsterBookWindow.tscn": "monsterbook",
	"shop_window.gd": "shop",
	"ShopWindow.tscn": "shop",
}

const WINDOW_SCRIPT_MAP := {
	"inventory": "res://scripts/ui/inventory_window.gd",
	"skills": "res://scripts/ui/skill_window.gd",
	"monsterbook": "res://scripts/ui/monster_book_window.gd",
	"shop": "res://scripts/ui/shop_window.gd",
}

var _hmr_enabled: bool = false
var _polling_active: bool = false
var _poll_accum: float = 0.0
var _mtimes: Dictionary = {} # abs_path -> int (unix mtime)
var _last_changed_res: Array[String] = []

var _overlay_layer: CanvasLayer = null
var _toast_panel: PanelContainer = null
var _toast_label: Label = null
var _toast_timer: float = 0.0
var _rec_badge: PanelContainer = null
var _rec_label: Label = null


func _ready() -> void:
	var is_headless := DisplayServer.get_name() == "headless"
	var env_hmr := OS.get_environment("WK_HMR").strip_edges()
	var env_dev := OS.get_environment("WK_DEV_TOOLS").strip_edges()
	if env_hmr == "0":
		_hmr_enabled = false
	else:
		_hmr_enabled = OS.is_debug_build() or env_hmr == "1" or env_dev == "1"

	_polling_active = _hmr_enabled and (not is_headless)

	if not is_headless and _hmr_enabled:
		_build_overlay_ui()
		_snapshot_all_mtimes()


func _exit_tree() -> void:
	_polling_active = false
	_mtimes.clear()
	_last_changed_res.clear()
	_toast_panel = null
	_toast_label = null
	_rec_badge = null
	_rec_label = null
	_overlay_layer = null


func is_hmr_enabled() -> bool:
	return _hmr_enabled


func is_polling_active() -> bool:
	return _polling_active


func _process(delta: float) -> void:
	if _toast_timer > 0.0:
		_toast_timer -= delta
		if _toast_timer <= 0.0 and _toast_panel != null:
			_toast_panel.visible = false

	if not _polling_active:
		return

	_poll_accum += delta
	if _poll_accum < POLL_INTERVAL_SEC:
		return
	_poll_accum = 0.0
	_check_file_changes()


func _build_overlay_ui() -> void:
	_overlay_layer = CanvasLayer.new()
	_overlay_layer.name = "DevOverlayLayer"
	_overlay_layer.layer = 120
	add_child(_overlay_layer)

	var root_ctrl := Control.new()
	root_ctrl.name = "DevOverlayRoot"
	root_ctrl.set_anchors_preset(Control.PRESET_FULL_RECT)
	root_ctrl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_overlay_layer.add_child(root_ctrl)

	# Badge discreto ● REC no canto superior esquerdo (acima do HUD sem interferir)
	_rec_badge = PanelContainer.new()
	_rec_badge.name = "RecBadge"
	_rec_badge.visible = false
	_rec_badge.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_rec_badge.position = Vector2(12.0, 6.0)
	var rec_style := StyleBoxFlat.new()
	rec_style.bg_color = Color(0.55, 0.05, 0.06, 0.90)
	rec_style.border_color = Color(1.0, 0.36, 0.36, 0.95)
	rec_style.set_border_width_all(1)
	rec_style.set_corner_radius_all(6)
	rec_style.content_margin_left = 8.0
	rec_style.content_margin_right = 8.0
	rec_style.content_margin_top = 3.0
	rec_style.content_margin_bottom = 3.0
	_rec_badge.add_theme_stylebox_override("panel", rec_style)
	_rec_label = Label.new()
	_rec_label.text = "● REC 0.0s"
	_rec_label.add_theme_font_size_override("font_size", 11)
	_rec_label.add_theme_color_override("font_color", Color(1.0, 0.92, 0.92, 1.0))
	_rec_badge.add_child(_rec_label)
	root_ctrl.add_child(_rec_badge)

	# Toast discreto no topo direito
	_toast_panel = PanelContainer.new()
	_toast_panel.name = "DevToast"
	_toast_panel.visible = false
	_toast_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_toast_panel.anchor_left = 1.0
	_toast_panel.anchor_right = 1.0
	_toast_panel.offset_left = -360.0
	_toast_panel.offset_top = 8.0
	_toast_panel.offset_right = -10.0
	_toast_panel.offset_bottom = 38.0
	var toast_style := StyleBoxFlat.new()
	toast_style.bg_color = Color(0.08, 0.11, 0.17, 0.92)
	toast_style.border_color = Color(0.45, 0.85, 1.0, 0.92)
	toast_style.set_border_width_all(1)
	toast_style.set_corner_radius_all(7)
	toast_style.content_margin_left = 10.0
	toast_style.content_margin_right = 10.0
	toast_style.content_margin_top = 5.0
	toast_style.content_margin_bottom = 5.0
	_toast_panel.add_theme_stylebox_override("panel", toast_style)

	_toast_label = Label.new()
	_toast_label.text = ""
	_toast_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_toast_label.add_theme_font_size_override("font_size", 11)
	_toast_label.add_theme_color_override("font_color", Color(0.84, 0.96, 1.0, 1.0))
	_toast_panel.add_child(_toast_label)
	root_ctrl.add_child(_toast_panel)


func show_toast(message: String, color: Color = Color(0.82, 0.96, 1.0, 1.0)) -> void:
	if _toast_panel == null or _toast_label == null:
		return
	_toast_label.text = message
	_toast_label.add_theme_color_override("font_color", color)
	_toast_panel.visible = true
	_toast_panel.modulate = Color(1, 1, 1, 1)
	_toast_timer = TOAST_DURATION_SEC


func set_rec_badge(recording: bool, elapsed_sec: float = 0.0, frame_count: int = 0) -> void:
	if _rec_badge == null or _rec_label == null:
		return
	_rec_badge.visible = recording
	if recording:
		_rec_label.text = "● REC %.1fs (%d f)" % [elapsed_sec, frame_count]


func _collect_watch_files() -> Array[Dictionary]:
	var files: Array[Dictionary] = []
	var proj_root := ProjectSettings.globalize_path("res://").rstrip("/")
	_scan_dir_recursive(proj_root.path_join("scripts"), proj_root, true, [".gd"], files)
	_scan_dir_recursive(proj_root.path_join("scenes"), proj_root, true, [".tscn"], files)
	_scan_dir_recursive(proj_root.path_join("autoload"), proj_root, true, [".gd"], files)
	if GameState != null and not GameState.shared_data_dir.is_empty():
		_scan_dir_recursive(GameState.shared_data_dir, "", false, [".json"], files)
	return files


func _scan_dir_recursive(abs_dir: String, proj_root: String, is_res: bool, exts: Array, out: Array[Dictionary]) -> void:
	if not DirAccess.dir_exists_absolute(abs_dir):
		return
	var da := DirAccess.open(abs_dir)
	if da == null:
		return
	da.list_dir_begin()
	var fname := da.get_next()
	while not fname.is_empty():
		if not fname.begins_with("."):
			var full := abs_dir.path_join(fname)
			if da.current_is_dir():
				_scan_dir_recursive(full, proj_root, is_res, exts, out)
			else:
				var keep := false
				for ext in exts:
					if fname.ends_with(str(ext)):
						keep = true
						break
				if keep:
					var res_path := ""
					if is_res and full.begins_with(proj_root):
						res_path = "res://" + full.substr(proj_root.length()).lstrip("/")
					out.append({
						"abs": full,
						"res": res_path,
						"name": fname,
					})
		fname = da.get_next()
	da.list_dir_end()


func _snapshot_all_mtimes() -> void:
	_mtimes.clear()
	for entry in _collect_watch_files():
		var abs_p: String = entry["abs"]
		_mtimes[abs_p] = FileAccess.get_modified_time(abs_p)


func _check_file_changes() -> void:
	var changed: Array[Dictionary] = []
	for entry in _collect_watch_files():
		var abs_p: String = entry["abs"]
		var mt := FileAccess.get_modified_time(abs_p)
		if not _mtimes.has(abs_p):
			_mtimes[abs_p] = mt
			continue
		if mt != int(_mtimes[abs_p]):
			_mtimes[abs_p] = mt
			changed.append(entry)

	if changed.is_empty():
		return

	var has_autoload := false
	var has_catalog := false
	var window_keys: Array[String] = []
	var scene_scripts: Array[String] = []

	for entry in changed:
		var res_p: String = entry["res"]
		var fname: String = entry["name"]
		if res_p.begins_with("res://autoload/"):
			has_autoload = true
		elif res_p.is_empty() and fname.ends_with(".json"):
			has_catalog = true
		elif WINDOW_FILE_MAP.has(fname):
			var wk: String = WINDOW_FILE_MAP[fname]
			if not window_keys.has(wk):
				window_keys.append(wk)
			if res_p.ends_with(".gd"):
				_reload_script_resource(res_p)
		else:
			if res_p.ends_with(".gd"):
				scene_scripts.append(res_p)
			elif res_p.ends_with(".tscn"):
				scene_scripts.append(res_p)

	if has_autoload:
		show_toast("Autoload alterado — pressione Ctrl+F10 para fast-restart", Color(1.0, 0.84, 0.36, 1.0))

	if has_catalog:
		reload_target("catalogs")

	for wk in window_keys:
		reload_target(wk)

	if not scene_scripts.is_empty():
		_last_changed_res = scene_scripts
		for sp in scene_scripts:
			if sp.ends_with(".gd"):
				_reload_script_resource(sp)
		reload_target("scene")


func _reload_script_resource(res_path: String) -> bool:
	if res_path.is_empty() or not ResourceLoader.exists(res_path):
		return false
	var res: Resource = ResourceLoader.load(res_path, "", ResourceLoader.CACHE_MODE_REUSE)
	if res is Script:
		var err := (res as Script).reload(true)
		return err == OK
	return false


func _find_active_hud() -> Node:
	var cur := get_tree().current_scene
	if cur == null:
		return null
	if cur.name == "Hud" or cur.has_method("hot_reload_window"):
		return cur
	var hud := cur.get_node_or_null("%Hud")
	if hud != null:
		return hud
	return cur.find_child("Hud", true, false)


func reload_target(target: String = "auto") -> Dictionary:
	var t := target.strip_edges().to_lower()
	if t.is_empty():
		t = "auto"

	var reloaded_items: Array[String] = []
	var ok := true
	var msg := ""

	match t:
		"catalogs":
			GameState.reload_catalogs()
			ItemCatalog.reload()
			var hud := _find_active_hud()
			if hud != null and hud.has_method("refresh_open_windows"):
				hud.refresh_open_windows()
			reloaded_items.append("shared/data/*.json")
			msg = "Catálogos JSON recarregados"
			show_toast("HMR: Catálogos JSON recarregados", Color(0.55, 0.96, 0.68, 1.0))

		"inventory", "skills", "monsterbook", "shop":
			var spath: String = WINDOW_SCRIPT_MAP.get(t, "")
			if not spath.is_empty():
				_reload_script_resource(spath)
			var hud := _find_active_hud()
			if hud != null and hud.has_method("hot_reload_window"):
				ok = bool(hud.hot_reload_window(t))
				if ok:
					reloaded_items.append(t)
					msg = "Janela '%s' recarregada (WS preservado)" % t
					show_toast("HMR: Janela %s recarregada" % t, Color(0.55, 0.96, 0.68, 1.0))
				else:
					msg = "Falha ao recarregar janela '%s'" % t
			else:
				# Sem HUD ativo (ex.: tela de login ou headless): valida reload do PackedScene sem erro
				var scene_by_key := {
					"inventory": "res://scenes/ui/InventoryWindow.tscn",
					"skills": "res://scenes/ui/SkillWindow.tscn",
					"monsterbook": "res://scenes/ui/MonsterBookWindow.tscn",
					"shop": "res://scenes/ui/ShopWindow.tscn",
				}
				var scn_path: String = scene_by_key.get(t, "")
				var packed: Resource = ResourceLoader.load(scn_path, "", ResourceLoader.CACHE_MODE_REPLACE)
				ok = packed is PackedScene
				if ok:
					reloaded_items.append(t)
					msg = "Cena de janela '%s' recarregada em cache (sem HUD ativo)" % t
				else:
					msg = "Falha ao carregar PackedScene '%s'" % scn_path

		"scene", "auto":
			# Recarrega catálogos e a cena atual preservando NetworkClient e GameState
			GameState.reload_catalogs()
			ItemCatalog.reload()
			var cur := get_tree().current_scene
			if cur != null and not cur.scene_file_path.is_empty():
				var cur_path := cur.scene_file_path
				# Preserva posição atual do Player se estiver no TutorialWorld
				var player_node := cur.find_child("Player", true, false)
				if player_node is Node2D:
					GameState.self_player["x"] = (player_node as Node2D).global_position.x
					GameState.self_player["y"] = (player_node as Node2D).global_position.y
				if cur.get_script() is Script:
					(cur.get_script() as Script).reload(true)
				var packed: Resource = ResourceLoader.load(cur_path, "", ResourceLoader.CACHE_MODE_REPLACE)
				if packed is PackedScene:
					var err := get_tree().change_scene_to_packed(packed as PackedScene)
					ok = (err == OK)
					reloaded_items.append(cur_path)
					msg = "Cena '%s' recarregada (WS preservado)" % cur_path.get_file()
					show_toast("HMR: %s recarregada" % cur_path.get_file(), Color(0.55, 0.96, 0.68, 1.0))
				else:
					ok = false
					msg = "Falha ao recarregar PackedScene %s" % cur_path
			else:
				reloaded_items.append("catalogs")
				msg = "Catálogos recarregados (nenhuma cena ativa)"
				show_toast("HMR: Catálogos recarregados", Color(0.55, 0.96, 0.68, 1.0))

		_:
			ok = false
			msg = "Alvo de reload desconhecido: %s" % t

	reloaded.emit(t, reloaded_items)
	return {
		"ok": ok,
		"target": t,
		"reloaded": reloaded_items,
		"message": msg,
	}


func fast_restart() -> void:
	show_toast("Reiniciando cliente (Ctrl+F10)...", Color(1.0, 0.84, 0.36, 1.0))
	if DevInspector != null and DevInspector.has_method("shutdown"):
		DevInspector.shutdown()
	if AudioManager != null and AudioManager.has_method("shutdown"):
		AudioManager.shutdown()
	OS.set_restart_on_exit(true)
	get_tree().quit(0)

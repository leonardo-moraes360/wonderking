extends SceneTree

## Script headless de verificação: carrega e instancia todas as cenas e valida dados/protocolo.

const SCENE_PATHS := [
	"res://scenes/ui/LobbySkyBackdrop.tscn",
	"res://scenes/ui/StartupSplashScreen.tscn",
	"res://scenes/ui/LoginScreen.tscn",
	"res://scenes/ui/ChannelSelectScreen.tscn",
	"res://scenes/ui/CharacterSlotsScreen.tscn",
	"res://scenes/ui/CharacterCreateScreen.tscn",
	"res://scenes/ui/LoadingScreen.tscn",
	"res://scenes/ui/Hud.tscn",
	"res://scenes/ui/MinimapWidget.tscn",
	"res://scenes/ui/ItemTooltip.tscn",
	"res://scenes/ui/InventoryWindow.tscn",
	"res://scenes/ui/SkillWindow.tscn",
	"res://scenes/ui/MonsterBookWindow.tscn",
	"res://scenes/ui/ShopWindow.tscn",
	"res://scenes/entities/Player.tscn",
	"res://scenes/entities/RemotePlayer.tscn",
	"res://scenes/entities/NpcEntity.tscn",
	"res://scenes/entities/ScarecrowMob.tscn",
	"res://scenes/entities/FieldMob.tscn",
	"res://scenes/entities/DropItem.tscn",
	"res://scenes/entities/SkillVfx.tscn",
	"res://scenes/world/TutorialWorld.tscn",
]


func _initialize() -> void:
	call_deferred("_run_checks")


func _run_checks() -> void:
	var errors: Array[String] = []
	var gs := root.get_node_or_null("GameState")
	var nc := root.get_node_or_null("NetworkClient")
	var sr := root.get_node_or_null("SceneRouter")
	var am := root.get_node_or_null("AudioManager")
	var cm := root.get_node_or_null("CursorManager")
	var hr := root.get_node_or_null("HotReloader")
	var di := root.get_node_or_null("DevInspector")

	if gs == null:
		errors.append("Autoload GameState ausente")
	if nc == null:
		errors.append("Autoload NetworkClient ausente")
	if sr == null:
		errors.append("Autoload SceneRouter ausente")
	if am == null:
		errors.append("Autoload AudioManager ausente")
	if hr == null:
		errors.append("Autoload HotReloader ausente")
	else:
		if not hr.has_method("reload_target") or not hr.has_method("fast_restart"):
			errors.append("HotReloader sem métodos reload_target/fast_restart")
		if hr.is_polling_active():
			errors.append("HotReloader não deveria ativar polling de disco em --headless")
		print("[VERIFY] HotReloader OK: hmr_enabled=%s, headless_polling=%s" % [str(hr.is_hmr_enabled()), str(hr.is_polling_active())])
	if di == null:
		errors.append("Autoload DevInspector ausente")
	else:
		if not di.has_method("build_state_snapshot") or not di.has_method("build_audio_status"):
			errors.append("DevInspector sem métodos de telemetria")
		if OS.get_environment("WK_DEV_INSPECTOR_HEADLESS") != "1" and di.is_dev_server_running():
			errors.append("DevInspector não deveria abrir porta TCP em --headless sem WK_DEV_INSPECTOR_HEADLESS=1")
		print("[VERIFY] DevInspector OK: server_running=%s, port=%d" % [str(di.is_dev_server_running()), int(di.get_dev_port())])
	if cm == null:
		errors.append("Autoload CursorManager ausente")
	else:
		var loaded_cursors: int = cm.get_loaded_cursor_count()
		if loaded_cursors != 8:
			errors.append("Esperados 8 SpriteFrames de cursores carregados em CursorManager, obtido %d" % loaded_cursors)
		cm.use_cursor(cm.CursorType.TARGET)
		if cm.get_current_cursor() != cm.CursorType.TARGET:
			errors.append("CursorManager.use_cursor(TARGET) não alterou estado ativo")
		cm.use_cursor(cm.CursorType.SHOOT)
		if cm.get_current_cursor() != cm.CursorType.SHOOT:
			errors.append("CursorManager.use_cursor(SHOOT) não alterou estado ativo")
		cm.use_cursor(cm.CursorType.PRIMARY)
		if cm.get_current_cursor() != cm.CursorType.PRIMARY:
			errors.append("CursorManager.use_cursor(PRIMARY) não restaurou estado padrão")
		print("[VERIFY] CursorManager OK: spriteframes=%d, states_tested=PRIMARY/TARGET/SHOOT" % loaded_cursors)

	if gs != null:
		print("[VERIFY] shared_data_dir = ", gs.shared_data_dir)
		if gs.classes_by_id.size() != 4:
			errors.append("Esperadas 4 classes em starter_items.json, obtido %d" % gs.classes_by_id.size())
		if gs.get_class_name_ptbr(1) != "Espadachim" or gs.get_class_name_ptbr(2) != "Mago" or gs.get_class_name_ptbr(3) != "Ladino" or gs.get_class_name_ptbr(4) != "Batedor":
			errors.append("Mapeamento class_id PT-BR incorreto")
		if gs.tutorial_steps.size() != 7:
			errors.append("Esperados 7 passos em tutorial_steps.json, obtido %d" % gs.tutorial_steps.size())
		var m300: Dictionary = gs.load_map_data(300)
		var m301: Dictionary = gs.load_map_data(301)
		var m302: Dictionary = gs.load_map_data(302)
		var m303: Dictionary = gs.load_map_data(303)
		if m300.is_empty() or m300.get("footholds", []).size() == 0:
			errors.append("map_300.json não carregou footholds")
		if m301.is_empty() or m301.get("spawns", []).size() == 0:
			errors.append("map_301.json não carregou spawns")
		if m302.is_empty() or m302.get("spawns", []).size() == 0 or m302.get("portals", []).size() == 0:
			errors.append("map_302.json não carregou spawns ou portais")
		if m303.is_empty() or m303.get("spawns", []).size() == 0 or m303.get("portals", []).size() == 0:
			errors.append("map_303.json não carregou spawns ou portais")
		if gs.items_catalog.is_empty():
			errors.append("items_catalog.json não carregou no GameState")
		if gs.skills_catalog.is_empty():
			errors.append("skills_catalog.json não carregou no GameState")
		if gs.monsterbook_catalog.is_empty():
			errors.append("monsterbook_catalog.json não carregou no GameState")
		if gs.shops_by_npc.is_empty():
			errors.append("shops_by_npc vazio no GameState")
		print("[VERIFY] Data OK: classes=%d, tutorial_steps=%d, items=%d, skills=%d, monsterbook=%d, shops=%d, m300_tiles=%d, m301_tiles=%d, m302_tiles=%d, m303_tiles=%d" % [
			gs.classes_by_id.size(),
			gs.tutorial_steps.size(),
			gs.items_catalog.size(),
			gs.skills_catalog.size(),
			gs.monsterbook_catalog.size(),
			gs.shops_by_npc.size(),
			m300.get("tiles", []).size(),
			m301.get("tiles", []).size(),
			m302.get("tiles", []).size(),
			m303.get("tiles", []).size(),
		])

	var loaded_count := 0
	for path in SCENE_PATHS:
		if not ResourceLoader.exists(path):
			errors.append("Cena não existe: %s" % path)
			continue
		var packed: Resource = load(path)
		if packed == null or not (packed is PackedScene):
			errors.append("Falha ao carregar PackedScene: %s" % path)
			continue
		var inst: Node = packed.instantiate()
		if inst == null:
			errors.append("Falha ao instanciar cena: %s" % path)
			continue
		root.add_child(inst)
		if path.ends_with("TutorialWorld.tscn"):
			# Testa construção tanto do Mapa 300 quanto do Mapa 301
			var tiles_300: int = inst.get_node("%MapTilesRoot").get_child_count()
			var fh_300: int = inst.get_node("%FootholdsRoot").get_child_count()
			var portals_300: int = inst.get_node("%PortalsRoot").get_child_count()
			print("[VERIFY] TutorialWorld Map 300: tiles=%d, foothold_bodies=%d, portals=%d" % [tiles_300, fh_300, portals_300])
			if tiles_300 == 0 or portals_300 == 0:
				errors.append("TutorialWorld Map 300 sem tiles ou portais")

			gs.current_map_id = 301
			inst.build_map(301)
			var tiles_301: int = inst.get_node("%MapTilesRoot").get_child_count()
			var entities_301: int = inst.get_node("%EntitiesRoot").get_child_count()
			print("[VERIFY] TutorialWorld Map 301: tiles=%d, entities=%d" % [tiles_301, entities_301])
			if tiles_301 == 0 or entities_301 < 3:
				errors.append("TutorialWorld Map 301 sem tiles ou entidades (NPCs/Espantalhos)")

			gs.current_map_id = 302
			inst.build_map(302)
			var tiles_302: int = inst.get_node("%MapTilesRoot").get_child_count()
			var entities_302: int = inst.get_node("%EntitiesRoot").get_child_count()
			var portals_302: int = inst.get_node("%PortalsRoot").get_child_count()
			print("[VERIFY] TutorialWorld Map 302: tiles=%d, entities=%d, portals=%d" % [tiles_302, entities_302, portals_302])
			if tiles_302 == 0 or entities_302 < 3 or portals_302 < 2:
				errors.append("TutorialWorld Map 302 sem tiles, entidades ou portais")

			gs.current_map_id = 303
			inst.build_map(303)
			var tiles_303: int = inst.get_node("%MapTilesRoot").get_child_count()
			var entities_303: int = inst.get_node("%EntitiesRoot").get_child_count()
			var portals_303: int = inst.get_node("%PortalsRoot").get_child_count()
			print("[VERIFY] TutorialWorld Map 303: tiles=%d, entities=%d, portals=%d" % [tiles_303, entities_303, portals_303])
			if tiles_303 == 0 or entities_303 < 5 or portals_303 < 2:
				errors.append("TutorialWorld Map 303 sem tiles, entidades ou portais")

			# Testa mapa dinâmico 304+ construído exclusivamente a partir de MapMeta v1.2.1 (sem JSON local)
			gs.apply_map_changed({
				"ok": true,
				"from_map_id": 303,
				"map_id": 304,
				"map_name": "Arredores de Elgale I",
				"x": 200.0,
				"y": 540.0,
				"players": [],
				"npcs": [],
				"drops": [],
				"map_meta": {
					"map_id": 304,
					"name": "Arredores de Elgale I",
					"width": 2400,
					"height": 825,
					"respawn_map_id": 303,
					"is_mission_map": false,
					"footholds": [
						{"x1": 0, "y1": 560, "x2": 2400, "y2": 560, "kind": "floor"},
						{"x1": 600, "y1": 440, "x2": 1000, "y2": 440, "kind": "platform"},
					],
					"portals": [
						{"id": 1, "name": "Vila de Elgale", "x": 120, "y": 560, "dest_map_id": 303, "dest_x": 400, "dest_y": 1260, "quest_cond": 0, "is_mission_map": false},
					],
					"npcs": [
						{"npc_id": 74, "name": "Puma Folha", "kind": "mob", "x": 920, "y": 560},
					],
				},
			})
			inst.build_map(304)
			var tiles_304: int = inst.get_node("%MapTilesRoot").get_child_count()
			var portals_304: int = inst.get_node("%PortalsRoot").get_child_count()
			var entities_304: int = inst.get_node("%EntitiesRoot").get_child_count()
			print("[VERIFY] TutorialWorld Map 304 (MapMeta): visuals=%d, entities=%d, portals=%d" % [tiles_304, entities_304, portals_304])
			if tiles_304 == 0 or portals_304 < 1 or entities_304 < 2:
				errors.append("TutorialWorld Map 304 dinâmico via MapMeta falhou")
			gs.reset_session()
			gs.current_map_id = 300
		root.remove_child(inst)
		inst.free()
		loaded_count += 1
		print("[VERIFY] Scene OK: %s" % path)

	print("[VERIFY] Total scenes verified: %d / %d, errors=%d" % [loaded_count, SCENE_PATHS.size(), errors.size()])
	for e in errors:
		push_error("[VERIFY FAIL] " + e)

	quit(0 if errors.is_empty() else 1)

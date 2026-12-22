class_name ItemCatalog
extends RefCounted

## Catálogo cliente O(1) de itens canônicos (PT-BR, estritamente anti-P2W) com cache de Texture2D.
## Fonte: wonder-world/shared/data/items_catalog.json (gerado por tools/export_items_drops.py).

const ITEM_ID_ZED := 435

const FALLBACK_ICON_BY_CATEGORY := {
	"equip": "res://assets/items/fallback_equip.png",
	"consume": "res://assets/items/fallback_consume.png",
	"etc": "res://assets/items/fallback_etc.png",
	"card": "res://assets/items/fallback_card.png",
	"zed": "res://assets/items/zed_bag.png",
}

const CATEGORY_LABELS_PTBR := {
	"equip": "Equipamento",
	"consume": "Consumível",
	"etc": "Diversos",
	"card": "Carta de Monstro",
	"zed": "Moeda (Zed)",
}

const EQUIP_SLOT_LABELS_PTBR := {
	"weapon": "Arma",
	"shield": "Escudo / Secundária",
	"hat": "Cabeça",
	"shirt": "Peitoral / Camisa",
	"pants": "Calça",
	"gloves": "Luvas",
	"shoes": "Calçados",
	"cape": "Capa",
	"earrings": "Brincos",
	"necklace": "Colar",
	"ring": "Anel",
	"bracelet": "Bracelete",
	"glasses": "Óculos",
	"charm": "Amuleto",
	"mount": "Montaria",
	"hair": "Cabelo",
	"face": "Rosto",
}

const RARITY_LABELS_PTBR := {
	"common": "Comum",
	"uncommon": "Incomum",
	"rare": "Raro",
	"epic": "Épico",
	"unique": "Único",
}

const RARITY_COLORS := {
	"common": Color(0.96, 0.96, 0.98, 1.0),
	"uncommon": Color(0.36, 0.94, 0.48, 1.0),
	"rare": Color(0.30, 0.77, 1.00, 1.0),
	"epic": Color(0.77, 0.48, 1.00, 1.0),
	"unique": Color(1.00, 0.82, 0.30, 1.0),
}

const CLASS_NAMES_PTBR := {
	1: "Espadachim",
	2: "Mago",
	3: "Ladino",
	4: "Batedor",
	5: "Guerreiro",
	6: "Cavaleiro",
	7: "Feiticeiro",
	8: "Sacerdote",
	9: "Assassino",
	10: "Renegado",
	11: "Arqueiro",
	12: "Pistoleiro",
	13: "Berserker",
	14: "Paladino",
	15: "Bruxo",
	16: "Sancto",
	17: "Dizimador",
	18: "Sombra",
	19: "Atirador de Elite",
	20: "Patrulheiro",
}

static var _loaded: bool = false
static var _items_by_id: Dictionary = {} # int -> Dictionary
static var _icon_cache: Dictionary = {}  # String res_path -> Texture2D


static func ensure_loaded() -> void:
	if _loaded and not _items_by_id.is_empty():
		return
	reload()


static func reload() -> void:
	_items_by_id.clear()
	_loaded = true

	# 1. Reaproveita catálogo já carregado pelo autoload GameState, se presente.
	var tree := Engine.get_main_loop() as SceneTree
	if tree != null and tree.root != null:
		var gs := tree.root.get_node_or_null("GameState")
		if gs != null and "items_catalog" in gs:
			var gs_cat: Variant = gs.get("items_catalog")
			if gs_cat is Dictionary and not gs_cat.is_empty():
				for k in gs_cat:
					var entry: Variant = gs_cat[k]
					if entry is Dictionary:
						var iid := int(entry.get("id", int(k)))
						if iid > 0:
							_items_by_id[iid] = entry
				if not _items_by_id.is_empty():
					return

	# 2. Carrega diretamente de shared/data/items_catalog.json.
	var json_path := _resolve_catalog_path()
	if json_path.is_empty() or not FileAccess.file_exists(json_path):
		push_warning("ItemCatalog: items_catalog.json não encontrado (%s)" % json_path)
		return

	var file := FileAccess.open(json_path, FileAccess.READ)
	if file == null:
		push_warning("ItemCatalog: falha ao abrir %s" % json_path)
		return
	var text := file.get_as_text()
	file.close()

	var parsed: Variant = JSON.parse_string(text)
	if not (parsed is Dictionary):
		push_warning("ItemCatalog: JSON inválido em %s" % json_path)
		return

	var items_var: Variant = parsed.get("items", [])
	if items_var is Array:
		for it in items_var:
			if it is Dictionary and it.has("id"):
				_items_by_id[int(it["id"])] = it
	elif items_var is Dictionary:
		for k in items_var:
			if str(k).is_valid_int() and items_var[k] is Dictionary:
				_items_by_id[int(k)] = items_var[k]


static func _resolve_catalog_path() -> String:
	var tree := Engine.get_main_loop() as SceneTree
	if tree != null and tree.root != null:
		var gs := tree.root.get_node_or_null("GameState")
		if gs != null and "shared_data_dir" in gs:
			var sdir := str(gs.get("shared_data_dir"))
			if not sdir.is_empty():
				var p := sdir.path_join("items_catalog.json")
				if FileAccess.file_exists(p):
					return p

	var env_dir := OS.get_environment("WK_DATA_DIR").strip_edges()
	if not env_dir.is_empty():
		var p_env := env_dir.path_join("items_catalog.json")
		if FileAccess.file_exists(p_env):
			return p_env

	var project_root := ProjectSettings.globalize_path("res://").rstrip("/")
	var candidates: Array[String] = [
		project_root.get_base_dir().path_join("shared/data/items_catalog.json"),
		ProjectSettings.globalize_path("res://../shared/data/items_catalog.json"),
		OS.get_executable_path().get_base_dir().path_join("../shared/data/items_catalog.json"),
	]
	for cand in candidates:
		var cleaned := cand.simplify_path()
		if FileAccess.file_exists(cleaned):
			return cleaned
	return ""


static func has_item(item_id: int) -> bool:
	ensure_loaded()
	return _items_by_id.has(item_id)


static func get_all_items() -> Dictionary:
	ensure_loaded()
	return _items_by_id


static func get_item(item_id: int) -> Dictionary:
	ensure_loaded()
	if _items_by_id.has(item_id):
		return _items_by_id[item_id]
	if item_id == ITEM_ID_ZED:
		return {
			"id": ITEM_ID_ZED,
			"name_ptbr": "Zed",
			"name_en": "Zed",
			"category": "zed",
			"container_default": 0,
			"equip_slot": "",
			"slot_no": 0,
			"slot_no2": 0,
			"rarity": "unique",
			"level_req": 0,
			"class_req": [],
			"sex": 0,
			"stats": {},
			"elements": {},
			"hp_restore": 0,
			"mp_restore": 0,
			"buff_duration_sec": 0,
			"sell_price": 0,
			"buy_price": 0,
			"stackable": true,
			"max_stack": 10000000,
			"description_ptbr": "Moeda corrente de Wonder King.",
			"icon_path": FALLBACK_ICON_BY_CATEGORY["zed"],
			"paperdoll_part": null,
			"is_zed": true,
			"is_card": false,
		}
	return {
		"id": item_id,
		"name_ptbr": "Item #%d" % item_id,
		"name_en": "Item #%d" % item_id,
		"category": "etc",
		"container_default": 3,
		"equip_slot": "",
		"slot_no": 0,
		"slot_no2": 0,
		"rarity": "common",
		"level_req": 0,
		"class_req": [],
		"sex": 0,
		"stats": {},
		"elements": {},
		"hp_restore": 0,
		"mp_restore": 0,
		"buff_duration_sec": 0,
		"sell_price": 20,
		"buy_price": 0,
		"stackable": false,
		"max_stack": 1,
		"description_ptbr": "Item coletado nas terras de Elgale.",
		"icon_path": FALLBACK_ICON_BY_CATEGORY["etc"],
		"paperdoll_part": null,
		"is_zed": false,
		"is_card": false,
	}


static func get_item_name(item_id: int) -> String:
	var item := get_item(item_id)
	return str(item.get("name_ptbr", "Item #%d" % item_id))


static func get_icon_path(item_id: int) -> String:
	var item := get_item(item_id)
	var path := str(item.get("icon_path", ""))
	if not path.is_empty():
		return path
	var cat := str(item.get("category", "etc"))
	return str(FALLBACK_ICON_BY_CATEGORY.get(cat, FALLBACK_ICON_BY_CATEGORY["etc"]))


static func get_icon(item_id: int) -> Texture2D:
	var item := get_item(item_id)
	var path := str(item.get("icon_path", ""))
	var tex := _load_texture_cached(path)
	if tex != null:
		return tex
	return get_category_fallback_icon(str(item.get("category", "etc")))


static func get_category_fallback_icon(category: String) -> Texture2D:
	var fb_path := str(FALLBACK_ICON_BY_CATEGORY.get(category, FALLBACK_ICON_BY_CATEGORY["etc"]))
	var tex := _load_texture_cached(fb_path)
	if tex != null:
		return tex
	# Fallback procedural mínimo 32x32 caso nenhum asset esteja acessível
	if _icon_cache.has("__procedural__"):
		return _icon_cache["__procedural__"]
	var img := Image.create(32, 32, false, Image.FORMAT_RGBA8)
	img.fill(Color(0.25, 0.32, 0.45, 0.9))
	var proc := ImageTexture.create_from_image(img)
	_icon_cache["__procedural__"] = proc
	return proc


static func _load_texture_cached(res_path: String) -> Texture2D:
	if res_path.is_empty():
		return null
	if _icon_cache.has(res_path):
		return _icon_cache[res_path]
	var tex: Texture2D = null
	if ResourceLoader.exists(res_path):
		var loaded := load(res_path)
		if loaded is Texture2D:
			tex = loaded
	if tex == null:
		var abs_path := ProjectSettings.globalize_path(res_path)
		if FileAccess.file_exists(abs_path):
			var img := Image.load_from_file(abs_path)
			if img != null and not img.is_empty():
				tex = ImageTexture.create_from_image(img)
	if tex != null:
		_icon_cache[res_path] = tex
	return tex


static func get_category_label(category: String) -> String:
	return str(CATEGORY_LABELS_PTBR.get(category, "Diversos"))


static func get_equip_slot_label(equip_slot: String) -> String:
	if equip_slot.is_empty():
		return ""
	return str(EQUIP_SLOT_LABELS_PTBR.get(equip_slot, equip_slot.capitalize()))


static func get_rarity_label(rarity: String) -> String:
	return str(RARITY_LABELS_PTBR.get(rarity, "Comum"))


static func get_rarity_color(rarity: String) -> Color:
	return RARITY_COLORS.get(rarity, RARITY_COLORS["common"])


static func get_rare_type_to_rarity(rare_type: int, default_rarity: String = "common") -> String:
	match rare_type:
		1:
			return "uncommon"
		2:
			return "rare"
		3:
			return "epic"
		4:
			return "unique"
		_:
			return default_rarity


static func format_class_req(class_req: Array) -> String:
	if class_req.is_empty():
		return "Todas as classes"
	var names: Array[String] = []
	for c in class_req:
		var cid := int(c)
		if cid > 0 and cid <= 20 and CLASS_NAMES_PTBR.has(cid):
			var nm := str(CLASS_NAMES_PTBR[cid])
			if not names.has(nm):
				names.append(nm)
	if names.is_empty():
		return "Todas as classes"
	return ", ".join(names)


static func format_zed(amount: int) -> String:
	var negative := amount < 0
	var s := str(absi(amount))
	var parts: Array[String] = []
	while s.length() > 3:
		parts.push_front(s.substr(s.length() - 3, 3))
		s = s.substr(0, s.length() - 3)
	parts.push_front(s)
	var formatted := ".".join(parts)
	if negative:
		formatted = "-" + formatted
	return "%s Zed" % formatted

class_name ItemTooltip
extends PanelContainer

## Tooltip reutilizável estilo Wonder King 2x HD (PT-BR, anti-P2W).
## Compartilhado por InventoryWindow, ShopWindow e quickslots do Hud.

const FONT_REGULAR: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")

const CURSOR_OFFSET := Vector2(18.0, 18.0)
const VIEWPORT_MARGIN := 8.0
const FALLBACK_VIEWPORT_SIZE := Vector2(1024.0, 768.0)

const OPTION_LABELS_PTBR := {
	1: "Força",
	2: "Agilidade",
	3: "Inteligência",
	4: "Vitalidade",
	5: "Sorte",
	6: "Ataque",
	7: "Atq. Mágico",
	8: "Defesa",
	9: "PV Máx.",
	10: "PM Máx.",
	11: "Crítico",
	12: "Precisão",
}

@onready var _accent_bar: ColorRect = %AccentBar
@onready var _icon_rect: TextureRect = %IconRect
@onready var _name_label: Label = %NameLabel
@onready var _subtitle_label: Label = %SubtitleLabel
@onready var _req_box: VBoxContainer = %ReqBox
@onready var _req_label: Label = %ReqLabel
@onready var _stats_divider: ColorRect = %StatsDivider
@onready var _stats_box: VBoxContainer = %StatsBox
@onready var _desc_divider: ColorRect = %DescDivider
@onready var _desc_label: Label = %DescLabel
@onready var _price_divider: ColorRect = %PriceDivider
@onready var _price_label: Label = %PriceLabel

var _last_screen_pos: Vector2 = Vector2.ZERO
var _panel_style: StyleBoxFlat = null


func _ready() -> void:
	visible = false
	z_index = 200
	z_as_relative = false
	_apply_mouse_ignore_recursive(self)
	_build_panel_style()


func _build_panel_style() -> void:
	# Paridade 2010 (frame_1984131 / frame_575879): vidro escuro translúcido compacto com borda branca arredondada 1px
	_panel_style = StyleBoxFlat.new()
	_panel_style.bg_color = Color(0.045, 0.055, 0.075, 0.88)
	_panel_style.border_color = Color(0.95, 0.96, 0.98, 0.92)
	_panel_style.set_border_width_all(1)
	_panel_style.set_corner_radius_all(6)
	_panel_style.content_margin_left = 10.0
	_panel_style.content_margin_right = 10.0
	_panel_style.content_margin_top = 8.0
	_panel_style.content_margin_bottom = 8.0
	_panel_style.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	_panel_style.shadow_size = 4
	_panel_style.shadow_offset = Vector2(1.0, 2.0)
	add_theme_stylebox_override("panel", _panel_style)


func _apply_mouse_ignore_recursive(node: Node) -> void:
	if node is Control:
		(node as Control).mouse_filter = Control.MOUSE_FILTER_IGNORE
	for child in node.get_children():
		_apply_mouse_ignore_recursive(child)


func show_item(item_id: int, screen_pos: Vector2, instance_data: Dictionary = {}) -> void:
	var item_def := ItemCatalog.get_item(item_id)
	show_item_dict(item_def, screen_pos, instance_data)


func show_item_dict(item_def: Dictionary, screen_pos: Vector2, instance_data: Dictionary = {}) -> void:
	if item_def.is_empty():
		hide_tooltip()
		return

	var item_id := int(item_def.get("id", 0))
	var base_rarity := str(item_def.get("rarity", "common"))
	var rare_type := int(instance_data.get("rare_type", 0))
	var rarity := ItemCatalog.get_rare_type_to_rarity(rare_type, base_rarity)
	var rarity_color := ItemCatalog.get_rarity_color(rarity)

	# Linha divisória fina e borda branca nítida (raridade destaca o título acima de Comum)
	if _accent_bar != null:
		_accent_bar.color = Color(0.86, 0.89, 0.94, 0.42)
	if _panel_style != null:
		_panel_style.border_color = Color(0.95, 0.96, 0.98, 0.92) if rarity == "common" else rarity_color.lerp(Color(0.96, 0.96, 0.98, 0.95), 0.45)

	# Ícone pixel art 32x32 nítido (Nearest)
	if _icon_rect != null:
		_icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
		_icon_rect.texture = ItemCatalog.get_icon(item_id)

	# Nome + Encantamento + Quantidade (branco limpo no topo esquerdo em itens comuns)
	var name_str := str(item_def.get("name_ptbr", "Item #%d" % item_id))
	var enchant_lvl := int(instance_data.get("enchant_level", 0))
	var qty := int(instance_data.get("count", instance_data.get("amount", 0)))
	if enchant_lvl > 0:
		name_str = "+%d %s" % [enchant_lvl, name_str]
	if qty > 1 and not bool(item_def.get("is_zed", false)):
		name_str = "%s (×%d)" % [name_str, qty]
	if _name_label != null:
		_name_label.text = name_str
		_name_label.add_theme_color_override("font_color", Color.WHITE if rarity == "common" else rarity_color)

	# Subtítulo clássico ao lado do ícone: "Tipo: Material" / "Tipo: Consumível" / "Tipo: Equipamento"
	var cat := str(item_def.get("category", "etc"))
	var slot_lbl := ItemCatalog.get_equip_slot_label(str(item_def.get("equip_slot", "")))
	var type_ptbr := "Material"
	match cat.to_lower():
		"consumable":
			type_ptbr = "Consumível"
		"equipment", "equip", "weapon", "armor":
			type_ptbr = ("Equipamento (%s)" % slot_lbl) if not slot_lbl.is_empty() else "Equipamento"
		"quest":
			type_ptbr = "Missão"
		_:
			type_ptbr = "Material" if not bool(item_def.get("is_zed", false)) else "Moeda"
	if _subtitle_label != null:
		var rar_suffix := "" if rarity == "common" else (" • %s" % ItemCatalog.get_rarity_label(rarity))
		_subtitle_label.text = "Tipo: %s%s" % [type_ptbr, rar_suffix]

	# Requisitos (nível / classe / gênero)
	var req_parts: Array[String] = []
	var lvl_req := int(item_def.get("level_req", 0))
	if lvl_req > 0:
		req_parts.append("Nível mín.: %d" % lvl_req)
	var class_req_var: Variant = item_def.get("class_req", [])
	if class_req_var is Array and not class_req_var.is_empty():
		req_parts.append("Classe: %s" % ItemCatalog.format_class_req(class_req_var))
	var sex := int(item_def.get("sex", 0))
	if sex == 1:
		req_parts.append("Gênero: Masculino")
	elif sex == 2:
		req_parts.append("Gênero: Feminino")

	if _req_box != null and _req_label != null:
		if req_parts.is_empty():
			_req_box.visible = false
		else:
			_req_label.text = " • ".join(req_parts)
			_req_box.visible = true

	# Atributos, cura, buffs e opções aleatórias
	_populate_stats(item_def, instance_data, enchant_lvl)

	# Descrição PT-BR
	var desc := str(item_def.get("description_ptbr", "")).strip_edges()
	if _desc_label != null and _desc_divider != null:
		if desc.is_empty():
			_desc_divider.visible = false
			_desc_label.visible = false
		else:
			_desc_divider.visible = true
			_desc_label.visible = true
			_desc_label.text = desc

	# Preços em Zed
	_populate_price(item_def, instance_data)

	visible = true
	size = Vector2(236.0, 0.0)
	reset_size()
	move_to(screen_pos)
	call_deferred("_reclamp_after_layout")


func _populate_stats(item_def: Dictionary, instance_data: Dictionary, enchant_lvl: int) -> void:
	if _stats_box == null or _stats_divider == null:
		return
	for child in _stats_box.get_children():
		child.queue_free()

	var lines: Array[Dictionary] = []

	# Efeitos consumíveis
	var hp_rec := int(item_def.get("hp_restore", 0))
	var mp_rec := int(item_def.get("mp_restore", 0))
	var buff_dur := int(item_def.get("buff_duration_sec", 0))
	if hp_rec > 0:
		lines.append({"text": "Recupera +%d PV" % hp_rec, "color": Color(0.45, 0.96, 0.56, 1.0)})
	if mp_rec > 0:
		lines.append({"text": "Recupera +%d PM" % mp_rec, "color": Color(0.42, 0.80, 1.00, 1.0)})
	if buff_dur > 0:
		lines.append({"text": "Efeito temporário: %d segundos" % buff_dur, "color": Color(1.0, 0.85, 0.42, 1.0)})

	# Atributos de equipamento
	var stats_var: Variant = item_def.get("stats", {})
	if stats_var is Dictionary:
		var min_atk := int(stats_var.get("min_attack", 0))
		var max_atk := int(stats_var.get("max_attack", 0))
		if min_atk > 0 or max_atk > 0:
			var bonus_txt := " (+%d)" % (enchant_lvl * 3) if enchant_lvl > 0 else ""
			lines.append({"text": "Ataque: %d ~ %d%s" % [min_atk, max_atk, bonus_txt], "color": Color(1.0, 0.78, 0.45, 1.0)})
		_append_signed_stat(lines, "Dano Físico", int(stats_var.get("physical_damage", 0)), Color(1.0, 0.80, 0.50, 1.0))
		_append_signed_stat(lines, "Atq. Mágico", int(stats_var.get("magic_atk", 0)), Color(0.68, 0.75, 1.0, 1.0))
		_append_signed_stat(lines, "Defesa", int(stats_var.get("def", 0)), Color(0.68, 0.92, 1.0, 1.0))
		_append_signed_stat(lines, "Força", int(stats_var.get("str", 0)), Color(0.92, 0.94, 0.98, 1.0))
		_append_signed_stat(lines, "Agilidade", int(stats_var.get("dex", 0)), Color(0.92, 0.94, 0.98, 1.0))
		_append_signed_stat(lines, "Inteligência", int(stats_var.get("int", 0)), Color(0.92, 0.94, 0.98, 1.0))
		_append_signed_stat(lines, "Vitalidade", int(stats_var.get("vit", 0)), Color(0.92, 0.94, 0.98, 1.0))
		_append_signed_stat(lines, "Sorte", int(stats_var.get("luk", 0)), Color(0.92, 0.94, 0.98, 1.0))
		_append_signed_stat(lines, "PV Máx.", int(stats_var.get("add_hp", 0)), Color(0.50, 0.95, 0.60, 1.0))
		_append_signed_stat(lines, "PM Máx.", int(stats_var.get("add_mp", 0)), Color(0.48, 0.82, 1.0, 1.0))
		_append_signed_stat(lines, "Precisão", int(stats_var.get("hit_rate", 0)), Color(0.88, 0.92, 0.98, 1.0))
		_append_signed_stat(lines, "Crítico", int(stats_var.get("critical", 0)), Color(1.0, 0.88, 0.45, 1.0))
		var spd := float(stats_var.get("speed", 0.0))
		if absf(spd) > 0.001:
			lines.append({"text": "Velocidade: %+0.1f" % spd, "color": Color(0.55, 0.95, 0.85, 1.0)})

	# Elementos
	var elems_var: Variant = item_def.get("elements", {})
	if elems_var is Dictionary:
		_append_signed_stat(lines, "Fogo", int(elems_var.get("fire", 0)), Color(1.0, 0.48, 0.32, 1.0))
		_append_signed_stat(lines, "Água", int(elems_var.get("water", 0)), Color(0.40, 0.78, 1.0, 1.0))
		_append_signed_stat(lines, "Trevas", int(elems_var.get("dark", 0)), Color(0.78, 0.52, 1.0, 1.0))
		_append_signed_stat(lines, "Luz", int(elems_var.get("holy", 0)), Color(1.0, 0.96, 0.65, 1.0))

	# Opções aleatórias da instância
	var opts_var: Variant = instance_data.get("options", [])
	if opts_var is Array:
		for opt in opts_var:
			if opt is Dictionary:
				var otype := int(opt.get("type", 0))
				var oval := int(opt.get("value", 0))
				if oval != 0:
					var oname := str(OPTION_LABELS_PTBR.get(otype, "Bônus #%d" % otype))
					lines.append({"text": "✦ %s %+d" % [oname, oval], "color": Color(0.45, 0.88, 1.0, 1.0)})

	if lines.is_empty():
		_stats_divider.visible = false
		_stats_box.visible = false
		return

	_stats_divider.visible = true
	_stats_box.visible = true
	for entry in lines:
		var lbl := Label.new()
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		lbl.add_theme_font_override("font", FONT_REGULAR)
		lbl.add_theme_font_size_override("font_size", 12)
		lbl.add_theme_color_override("font_color", entry["color"])
		lbl.text = entry["text"]
		_stats_box.add_child(lbl)


func _append_signed_stat(lines: Array[Dictionary], label: String, val: int, color: Color) -> void:
	if val == 0:
		return
	lines.append({"text": "%s: %+d" % [label, val], "color": color})


func _populate_price(item_def: Dictionary, instance_data: Dictionary) -> void:
	if _price_label == null or _price_divider == null:
		return
	if bool(item_def.get("is_zed", false)):
		_price_divider.visible = true
		_price_label.visible = true
		_price_label.add_theme_color_override("font_color", Color(1.0, 0.84, 0.30, 1.0))
		_price_label.text = "Moeda oficial de Elgale"
		return

	var is_shop_buy := bool(instance_data.get("is_shop_buy", false))
	var buy_price := int(instance_data.get("buy_price_override", item_def.get("buy_price", 0)))
	var sell_price := int(instance_data.get("sell_price_override", item_def.get("sell_price", 0)))

	_price_divider.visible = true
	_price_label.visible = true
	if is_shop_buy and buy_price > 0:
		_price_label.add_theme_color_override("font_color", Color(1.0, 0.86, 0.34, 1.0))
		_price_label.text = "Compra: %s  |  Venda: %s" % [ItemCatalog.format_zed(buy_price), ItemCatalog.format_zed(sell_price)]
	else:
		_price_label.add_theme_color_override("font_color", Color(0.95, 0.82, 0.38, 1.0))
		_price_label.text = "Venda em NPC: %s" % ItemCatalog.format_zed(sell_price)


func move_to(screen_pos: Vector2) -> void:
	_last_screen_pos = screen_pos
	var vp_size := FALLBACK_VIEWPORT_SIZE
	var vp := get_viewport()
	if vp != null:
		var rect := vp.get_visible_rect()
		if rect.size.x > 64.0 and rect.size.y > 64.0:
			vp_size = rect.size

	var tip_size := get_combined_minimum_size()
	if size.x > tip_size.x:
		tip_size.x = size.x
	if size.y > tip_size.y:
		tip_size.y = size.y

	var pos := screen_pos + CURSOR_OFFSET
	if pos.x + tip_size.x + VIEWPORT_MARGIN > vp_size.x:
		pos.x = screen_pos.x - tip_size.x - 14.0
	if pos.y + tip_size.y + VIEWPORT_MARGIN > vp_size.y:
		pos.y = screen_pos.y - tip_size.y - 14.0

	pos.x = clampf(pos.x, VIEWPORT_MARGIN, maxf(VIEWPORT_MARGIN, vp_size.x - tip_size.x - VIEWPORT_MARGIN))
	pos.y = clampf(pos.y, VIEWPORT_MARGIN, maxf(VIEWPORT_MARGIN, vp_size.y - tip_size.y - VIEWPORT_MARGIN))
	global_position = pos.round()


func _reclamp_after_layout() -> void:
	if visible:
		size = Vector2(maxf(236.0, get_combined_minimum_size().x), 0.0)
		reset_size()
		move_to(_last_screen_pos)


func hide_tooltip() -> void:
	visible = false

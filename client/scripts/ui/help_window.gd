class_name HelpWindow
extends Control

## Janela de Ajuda Clássica multi-abas (botão "?" no topo) — paridade Wonder King 2010 (frame_1069965).
## 7 abas estritamente anti-P2W (SEM Item Mall):
## Controles | Inventário | Missões | Habilidades | Sistemas | Comunidade | PvP

signal closed

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISP: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const TEX_MASCOT_MINER: Texture2D = preload("res://assets/ui/loading/splash/splash_chibi_miner.png")

const HELP_TABS: Array[Dictionary] = [
	{
		"key": "controls",
		"label": "Controles",
		"pages": [
			{
				"title": "Movimentação e Pulo",
				"body": "Use as setas [←] e [→] para caminhar pelos mapas de Elgale.\nPressione [↑] ou [Alt] para pular. Pressione duas vezes seguidas para executar o Pulo Duplo e alcançar plataformas elevadas.\n\nPara descer de plataformas suspensas, pressione [↓] + [Alt] (ou [↓] em plataformas finas).",
				"tip": "Dica: pressione [X] ou clique com o botão direito para executar uma esquiva rápida (Dash)!"
			},
			{
				"title": "Combate e Interação",
				"body": "Pressione [Ctrl] ou [Z] (ou clique no monstro) para realizar ataques básicos com sua arma equipada.\nPressione [↑] dentro dos portais luminosos para viajar entre os mapas da Ilha de Elgale.\n\nPara conversar com NPCs, dê um duplo clique sobre o personagem ou pressione [V] / [Espaço] quando estiver próximo.",
				"tip": "Dica: recolha Zed e itens no chão clicando neles ou pressionando [V] / [G] perto do espólio."
			},
			{
				"title": "Atalhos de Interface",
				"body": "[E] — Informações do Personagem e Atributos\n[I] — Bolsa de Itens e Equipamentos\n[K] — Árvore de Habilidades\n[Q] — Diário de Missões\n[B] — Livro de Monstros\n[Enter] — Abrir / Enviar mensagem no Chat\n[Esc] — Fechar a janela ativa",
				"tip": "Dica: clique em ▲ na barra de atalhos para revelar a segunda fileira [1..8] e arraste habilidades ou poções!"
			}
		]
	},
	{
		"key": "inventory",
		"label": "Inventário",
		"pages": [
			{
				"title": "Bolsa de Itens e Equipamentos",
				"body": "Pressione [I] para abrir sua bolsa compacta com 5 páginas (100 espaços por aba).\n• Aba Itens: poções de PV/PM, materiais de mineração e espólios de monstros.\n• Aba Equip.: armas, armaduras e acessórios de combate.",
				"tip": "Dica: clique com o botão direito ou dê duplo clique em um item para usá-lo ou equipá-lo imediatamente."
			},
			{
				"title": "Organização, Atalhos e Lojas",
				"body": "Arraste itens entre os espaços da bolsa para organizá-los ou arraste poções diretamente para os atalhos [A..V] e [1..8].\nPara descartar um item, clique no ícone da Lixeira no rodapé da bolsa e confirme.\n\nMercadores como Jena possuem o botão [Usar Loja] no diálogo para comprar e vender equipamentos usando Zed.",
				"tip": "Dica: passe o mouse sobre qualquer item para consultar tipo, bônus de combate e valor de venda."
			}
		]
	},
	{
		"key": "quest",
		"label": "Missões",
		"pages": [
			{
				"title": "Aceitando e Acompanhando Missões",
				"body": "NPCs com ponto de exclamação [!] acima da cabeça possuem novas missões disponíveis.\nNPCs com interrogação [?] aguardam você para entregar uma missão concluída!\n\nUse o Diário de Missões [Q] no canto direito para acompanhar objetivos ativos (aba Minhas Missões) e descobrir novas tarefas no mapa atual (aba Nova Missão).",
				"tip": "Dica: ícones [!] e [?] também aparecem diretamente no Minimapa no topo direito."
			},
			{
				"title": "Recompensas e Escolha de Itens",
				"body": "Ao concluir missões, você recebe Zed, pontos de experiência (EXP) e itens úteis para sua jornada.\nAlgumas missões oferecem uma caixa especial \"Escolha um item de recompensa.\" acima da lista: clique no equipamento ideal para a sua classe antes de pressionar [Concluir Missão].",
				"tip": "Dica: confira o tipo de arma da sua classe (Espada, Cajado, Adaga ou Arco) ao escolher recompensas!"
			}
		]
	},
	{
		"key": "skills",
		"label": "Habilidades",
		"pages": [
			{
				"title": "Árvore de Habilidades",
				"body": "Pressione [K] para abrir sua Árvore de Habilidades.\nA cada nível alcançado você ganha Pontos de Habilidade (PT. HAB.).\n\nAs setas brancas na árvore indicam os pré-requisitos necessários para desbloquear técnicas mais poderosas nas abas Básico, 1ª Classe, 2ª Classe e 3ª Classe.",
				"tip": "Dica: clique com o botão esquerdo em uma habilidade disponível para investir +1 ponto."
			},
			{
				"title": "Equipando Habilidades na Barra",
				"body": "Habilidades marcadas com [P] são passivas e fortalecem seu personagem automaticamente.\nHabilidades ativas podem ser arrastadas (ou vinculadas com o botão direito) para os atalhos [A S D F Z X C V] e [1..8] no canto inferior direito.",
				"tip": "Dica: pressione [R] para descansar e recuperar PV e PM mais rapidamente fora de combate."
			}
		]
	},
	{
		"key": "systems",
		"label": "Sistemas",
		"pages": [
			{
				"title": "Atributos do Personagem",
				"body": "Ao subir de nível você recebe Pontos Bônus para distribuir na janela de Personagem [E] -> Atributos:\n• FOR: aumenta dano corpo a corpo.\n• AGI: aumenta ataque à distância, precisão e esquiva.\n• INT: aumenta ataque mágico e PM máximo.\n• VIT / SAB / SOR: ampliam defesa, resistência mágica, PV e crítico.",
				"tip": "Dica: clique no botão [+] ao lado de cada atributo para investir seus pontos disponíveis."
			},
			{
				"title": "Mineração e Livro de Monstros",
				"body": "Na Vila de Elgale, visite o portal [Mina] e equipe uma Picareta para extrair minérios preciosos como Cobre, Ferro, Ouro e Diamante.\n\nDerrotando monstros você também coleta cartas para o Livro de Monstros [B], desbloqueando bônus passivos permanentes!",
				"tip": "Dica: mensagens de mineração aparecem em âmbar no chat (ex.: Mineração> Ouro obtido)."
			}
		]
	},
	{
		"key": "community",
		"label": "Comunidade",
		"pages": [
			{
				"title": "Chat e Canais de Conversa",
				"body": "Pressione [Enter] para abrir o campo de texto do chat e enviar mensagens para os jogadores no mapa.\nUse as abas do chat (Todos, Normal, Sussurro, Guilda, Grupo e Sistema) para filtrar conversas e registros de experiência/Zed.",
				"tip": "Dica: use os botões de seta ao lado do chat para rolar o histórico ou [-] para recolher a janela."
			}
		]
	},
	{
		"key": "pvp",
		"label": "PvP",
		"pages": [
			{
				"title": "Combate entre Aventureiros",
				"body": "A Ilha de Elgale e a Vila de Elgale são áreas seguras de aventura e treinamento cooperativo.\nDisputas amistosas e arenas de combate exigem consentimento entre jogadores — explore, fortaleça seus equipamentos e domine combos antes de desafiar rivais!",
				"tip": "Dica: mantenha sempre poções de PV e PM configuradas nos atalhos [1..8] antes de enfrentar desafios."
			}
		]
	}
]

var _active_tab_idx: int = 0
var _active_page_idx: int = 0
var _tab_buttons: Array[Button] = []
var _title_label: Label = null
var _body_label: Label = null
var _tip_label: Label = null
var _page_label: Label = null
var _prev_btn: Button = null
var _next_btn: Button = null
var _dragging: bool = false
var _drag_offset: Vector2 = Vector2.ZERO


func _ready() -> void:
	visible = false
	custom_minimum_size = Vector2(592, 344)
	size = Vector2(592, 344)
	position = Vector2(216, 174)
	mouse_filter = Control.MOUSE_FILTER_STOP
	_build_ui()
	_select_tab(0)


func _build_ui() -> void:
	for c in get_children():
		c.queue_free()
	_tab_buttons.clear()

	# Aba superior esquerda "Ajuda" (laranja clássico frame_1069965)
	var badge := PanelContainer.new()
	badge.position = Vector2(12, 0)
	badge.size = Vector2(96, 26)
	var bsb := StyleBoxFlat.new()
	bsb.bg_color = Color(0.96, 0.62, 0.14, 1.0)
	bsb.border_color = Color(0.46, 0.28, 0.08, 1.0)
	bsb.set_border_width_all(2)
	bsb.corner_radius_top_left = 8
	bsb.corner_radius_top_right = 8
	badge.add_theme_stylebox_override("panel", bsb)
	badge.gui_input.connect(_on_header_gui_input)
	add_child(badge)

	var blbl := Label.new()
	blbl.text = "Ajuda"
	blbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	blbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	blbl.add_theme_font_override("font", FONT_UI_DISP)
	blbl.add_theme_font_size_override("font_size", 13)
	blbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	blbl.add_theme_color_override("font_outline_color", Color(0.42, 0.20, 0.02, 0.96))
	blbl.add_theme_constant_override("outline_size", 3)
	badge.add_child(blbl)

	# Moldura externa bege/marfim com borda amadeirada
	var frame := Panel.new()
	frame.position = Vector2(0, 22)
	frame.size = Vector2(592, 322)
	var fsb := StyleBoxFlat.new()
	fsb.bg_color = Color(0.95, 0.93, 0.87, 0.98)
	fsb.border_color = Color(0.46, 0.31, 0.18, 1.0)
	fsb.set_border_width_all(3)
	fsb.set_corner_radius_all(10)
	fsb.shadow_color = Color(0.0, 0.0, 0.0, 0.45)
	fsb.shadow_size = 8
	frame.add_theme_stylebox_override("panel", fsb)
	add_child(frame)

	# Barra arrastável superior + botão X laranja
	var drag_bar := Control.new()
	drag_bar.position = Vector2(0, 0)
	drag_bar.size = Vector2(552, 32)
	drag_bar.mouse_default_cursor_shape = Control.CURSOR_MOVE
	drag_bar.gui_input.connect(_on_header_gui_input)
	frame.add_child(drag_bar)

	var close_btn := Button.new()
	close_btn.name = "CloseButton"
	close_btn.text = "✕"
	close_btn.position = Vector2(558, 6)
	close_btn.size = Vector2(26, 24)
	close_btn.focus_mode = Control.FOCUS_NONE
	close_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	close_btn.add_theme_font_override("font", FONT_UI_BOLD)
	close_btn.add_theme_font_size_override("font_size", 12)
	close_btn.add_theme_color_override("font_color", Color.WHITE)
	var csb := StyleBoxFlat.new()
	csb.bg_color = Color(0.93, 0.48, 0.10, 1.0)
	csb.border_color = Color(0.48, 0.20, 0.02, 1.0)
	csb.set_border_width_all(2)
	csb.set_corner_radius_all(6)
	var csb_h := csb.duplicate()
	csb_h.bg_color = Color(1.0, 0.58, 0.18, 1.0)
	close_btn.add_theme_stylebox_override("normal", csb)
	close_btn.add_theme_stylebox_override("hover", csb_h)
	close_btn.add_theme_stylebox_override("pressed", csb_h)
	close_btn.pressed.connect(close_window)
	frame.add_child(close_btn)

	# Fileira das 7 abas clássicas (estritamente SEM Item Mall)
	var tabs_row := HBoxContainer.new()
	tabs_row.position = Vector2(12, 12)
	tabs_row.size = Vector2(540, 26)
	tabs_row.add_theme_constant_override("separation", 3)
	frame.add_child(tabs_row)

	for i in range(HELP_TABS.size()):
		var tinfo: Dictionary = HELP_TABS[i]
		var tb := Button.new()
		tb.text = str(tinfo["label"])
		tb.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		tb.custom_minimum_size = Vector2(62, 24)
		tb.focus_mode = Control.FOCUS_NONE
		tb.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		tb.add_theme_font_override("font", FONT_UI_BOLD)
		tb.add_theme_font_size_override("font_size", 10)
		var cap_i := i
		tb.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_select_tab(cap_i)
		)
		tabs_row.add_child(tb)
		_tab_buttons.append(tb)

	# Painel esquerdo com mascote Toupeira Mineradora (paridade frame_1069965)
	var mascot_box := Panel.new()
	mascot_box.position = Vector2(12, 46)
	mascot_box.size = Vector2(138, 262)
	var msb := StyleBoxFlat.new()
	msb.bg_color = Color(0.86, 0.82, 0.72, 1.0)
	msb.border_color = Color(0.62, 0.52, 0.36, 1.0)
	msb.set_border_width_all(2)
	msb.set_corner_radius_all(8)
	mascot_box.add_theme_stylebox_override("panel", msb)
	frame.add_child(mascot_box)

	var mascot_tex := TextureRect.new()
	mascot_tex.texture = TEX_MASCOT_MINER
	mascot_tex.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	mascot_tex.position = Vector2(8, 22)
	mascot_tex.size = Vector2(122, 184)
	mascot_tex.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	mascot_tex.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	mascot_box.add_child(mascot_tex)

	var mascot_cap := Label.new()
	mascot_cap.text = "Guia de Elgale"
	mascot_cap.position = Vector2(6, 220)
	mascot_cap.size = Vector2(126, 24)
	mascot_cap.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	mascot_cap.add_theme_font_override("font", FONT_UI_BOLD)
	mascot_cap.add_theme_font_size_override("font_size", 11)
	mascot_cap.add_theme_color_override("font_color", Color(0.32, 0.22, 0.10, 1.0))
	mascot_box.add_child(mascot_cap)

	# Cartão interno escuro de explicação (paridade frame_1069965)
	var dark_card := Panel.new()
	dark_card.position = Vector2(158, 46)
	dark_card.size = Vector2(420, 226)
	var dsb := StyleBoxFlat.new()
	dsb.bg_color = Color(0.11, 0.12, 0.15, 0.96)
	dsb.border_color = Color(0.40, 0.44, 0.50, 0.95)
	dsb.set_border_width_all(2)
	dsb.set_corner_radius_all(8)
	dark_card.add_theme_stylebox_override("panel", dsb)
	frame.add_child(dark_card)

	var cv := VBoxContainer.new()
	cv.position = Vector2(14, 12)
	cv.size = Vector2(392, 202)
	cv.add_theme_constant_override("separation", 8)
	dark_card.add_child(cv)

	_title_label = Label.new()
	_title_label.add_theme_font_override("font", FONT_UI_DISP)
	_title_label.add_theme_font_size_override("font_size", 14)
	_title_label.add_theme_color_override("font_color", Color(1.0, 0.86, 0.24, 1.0))
	cv.add_child(_title_label)

	var sep := ColorRect.new()
	sep.custom_minimum_size = Vector2(0, 1)
	sep.color = Color(0.45, 0.50, 0.58, 0.55)
	cv.add_child(sep)

	_body_label = Label.new()
	_body_label.size_flags_vertical = Control.SIZE_EXPAND_FILL
	_body_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_body_label.add_theme_font_override("font", FONT_UI_REG)
	_body_label.add_theme_font_size_override("font_size", 11)
	_body_label.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
	cv.add_child(_body_label)

	_tip_label = Label.new()
	_tip_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_tip_label.add_theme_font_override("font", FONT_UI_BOLD)
	_tip_label.add_theme_font_size_override("font_size", 11)
	_tip_label.add_theme_color_override("font_color", Color(0.56, 0.84, 1.0, 1.0))
	cv.add_child(_tip_label)

	# Rodapé de paginação ◄ 1/3 ►
	var nav_row := HBoxContainer.new()
	nav_row.position = Vector2(158, 280)
	nav_row.size = Vector2(420, 28)
	nav_row.alignment = BoxContainer.ALIGNMENT_CENTER
	nav_row.add_theme_constant_override("separation", 14)
	frame.add_child(nav_row)

	_prev_btn = _make_nav_button("◄")
	_prev_btn.pressed.connect(func() -> void: _step_page(-1))
	nav_row.add_child(_prev_btn)

	_page_label = Label.new()
	_page_label.custom_minimum_size = Vector2(56, 24)
	_page_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_page_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_page_label.add_theme_font_override("font", FONT_UI_BOLD)
	_page_label.add_theme_font_size_override("font_size", 12)
	_page_label.add_theme_color_override("font_color", Color(0.24, 0.18, 0.10, 1.0))
	nav_row.add_child(_page_label)

	_next_btn = _make_nav_button("►")
	_next_btn.pressed.connect(func() -> void: _step_page(1))
	nav_row.add_child(_next_btn)


func _make_nav_button(lbl: String) -> Button:
	var btn := Button.new()
	btn.text = lbl
	btn.custom_minimum_size = Vector2(34, 24)
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 12)
	btn.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.32, 0.36, 0.44, 1.0)
	sb.border_color = Color(0.68, 0.72, 0.78, 1.0)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(6)
	var sbh := sb.duplicate()
	sbh.bg_color = Color(0.92, 0.56, 0.12, 1.0)
	btn.add_theme_stylebox_override("normal", sb)
	btn.add_theme_stylebox_override("hover", sbh)
	btn.add_theme_stylebox_override("pressed", sbh)
	return btn


func _select_tab(idx: int) -> void:
	_active_tab_idx = clampi(idx, 0, HELP_TABS.size() - 1)
	_active_page_idx = 0
	_refresh_view()


func _step_page(delta: int) -> void:
	var pages: Array = HELP_TABS[_active_tab_idx]["pages"]
	if pages.size() <= 1:
		return
	AudioManager.play_sfx("ui_click")
	_active_page_idx = posmod(_active_page_idx + delta, pages.size())
	_refresh_view()


func _refresh_view() -> void:
	for i in range(_tab_buttons.size()):
		var tb: Button = _tab_buttons[i]
		var active := (i == _active_tab_idx)
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(0.96, 0.62, 0.14, 1.0) if active else Color(0.84, 0.80, 0.72, 1.0)
		sb.border_color = Color(0.46, 0.24, 0.04, 1.0) if active else Color(0.62, 0.56, 0.46, 1.0)
		sb.set_border_width_all(1)
		sb.set_corner_radius_all(6)
		tb.add_theme_stylebox_override("normal", sb)
		tb.add_theme_stylebox_override("hover", sb)
		tb.add_theme_stylebox_override("pressed", sb)
		tb.add_theme_color_override("font_color", Color.WHITE if active else Color(0.24, 0.20, 0.14, 1.0))

	var pages: Array = HELP_TABS[_active_tab_idx]["pages"]
	var p: Dictionary = pages[clampi(_active_page_idx, 0, pages.size() - 1)]
	if _title_label != null:
		_title_label.text = str(p.get("title", ""))
	if _body_label != null:
		_body_label.text = str(p.get("body", ""))
	if _tip_label != null:
		_tip_label.text = str(p.get("tip", ""))
	if _page_label != null:
		_page_label.text = "%d / %d" % [_active_page_idx + 1, pages.size()]
	if _prev_btn != null:
		_prev_btn.disabled = pages.size() <= 1
	if _next_btn != null:
		_next_btn.disabled = pages.size() <= 1


func _on_header_gui_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.button_index == MOUSE_BUTTON_LEFT:
		_dragging = event.pressed
		if _dragging:
			_drag_offset = get_global_mouse_position() - global_position
			move_to_front()
	elif event is InputEventMouseMotion and _dragging:
		var vp := get_viewport_rect().size
		var np := get_global_mouse_position() - _drag_offset
		global_position = Vector2(
			clampf(np.x, 4.0, maxf(4.0, vp.x - size.x - 4.0)),
			clampf(np.y, 4.0, maxf(4.0, vp.y - size.y - 4.0))
		)


func is_open() -> bool:
	return visible


func open_window() -> void:
	visible = true
	_refresh_view()
	move_to_front()


func close_window() -> void:
	if visible:
		visible = false
		closed.emit()


func toggle_window() -> void:
	if visible:
		close_window()
	else:
		open_window()

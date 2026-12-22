extends CanvasLayer

## HUD Clássico 2× HD fiel ao Wonder King Online (PT-BR, estritamente anti-P2W):
## - Topo esquerdo compacto (<= 64px): esfera LV + placa metálica PV/PM/Zed + barra de buffs
## - Topo central: ticker fino de 1 linha (tutorial 300-301) + barra de HP do monstro alvo
## - Topo direito: MinimapWidget ao vivo + Diário de Missões recolhível [Q]
## - Rodapé inferior: barra de EXP 6px + dock metálico prateado 32px (ZERO Cash/Gift Box)
## - Canto inferior esquerdo: chat translúcido com abas coloridas + botão recolher
## - Canto inferior direito: quickslots 2x6 (A/S/D/F persistidos v1.2.1 + E/R + Z/X/C/V/I/K)

signal quickslot_triggered(slot_key: String)

const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISPLAY: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const ICON_SOUND_ON: Texture2D = preload("res://assets/ui/hud/classic/icon_sound_on.png")
const ICON_SOUND_OFF: Texture2D = preload("res://assets/ui/hud/classic/icon_sound_off.png")
const TEX_CHAT_TAB_ACTIVE: Texture2D = preload("res://assets/ui/hud/classic/hud_chat_tab_active.png")
const TEX_CHAT_TAB_INACTIVE: Texture2D = preload("res://assets/ui/hud/classic/hud_chat_tab_inactive.png")
const SHOP_WINDOW_SCENE := preload("res://scenes/ui/ShopWindow.tscn")
const INVENTORY_WINDOW_SCENE := preload("res://scenes/ui/InventoryWindow.tscn")
const SKILL_WINDOW_SCENE := preload("res://scenes/ui/SkillWindow.tscn")
const MONSTERBOOK_WINDOW_SCENE := preload("res://scenes/ui/MonsterBookWindow.tscn")

const DOCK_INK_ON := Color(0.12, 0.14, 0.19, 1.0)
const DOCK_INK_MUTED := Color(0.42, 0.45, 0.52, 0.92)

const CHAT_FILTER_ALL := "all"
const CHAT_FILTER_NORMAL := "normal"
const CHAT_FILTER_WHISPER := "whisper"
const CHAT_FILTER_GUILD := "guild"
const CHAT_FILTER_PARTY := "party"
const CHAT_FILTER_SYSTEM := "system"

const TARGET_BAR_TIMEOUT_SEC := 4.0

@onready var class_mini_label: Label = %ClassMiniLabel
@onready var lv_label: Label = %LvLabel
@onready var char_name_label: Label = %CharNameLabel
@onready var channel_code_label: Label = %ChannelCodeLabel
@onready var area_label: Label = %AreaLabel
@onready var hp_bar: ProgressBar = %HpBar
@onready var hp_label: Label = %HpLabel
@onready var mp_bar: ProgressBar = %MpBar
@onready var mp_label: Label = %MpLabel
@onready var exp_bar: ProgressBar = %ExpBar
@onready var exp_label: Label = %ExpLabel
@onready var zed_label: Label = %ZedLabel

@onready var tutorial_box: Control = %TutorialBox
@onready var tutorial_step_label: Label = %TutorialStepLabel
@onready var tutorial_text_label: Label = %TutorialTextLabel
@onready var top_btn_help: TextureButton = %TopBtnHelp
@onready var top_btn_settings: TextureButton = %TopBtnSettings
@onready var top_btn_minimize: TextureButton = %TopBtnMinimize
@onready var top_btn_close: TextureButton = %TopBtnClose

@onready var target_bar: Control = %TargetBar
@onready var target_name_label: Label = %TargetNameLabel
@onready var target_hp_progress: ProgressBar = %TargetHpProgress
@onready var target_hp_label: Label = %TargetHpLabel

@onready var tutorial_popup: Control = %TutorialPopup
@onready var speech_bubble_label: Label = %SpeechBubbleLabel
@onready var tutorial_popup_label: Label = %TutorialPopupLabel

@onready var minimap_widget: Control = %MinimapWidget
@onready var quest_tracker_panel: Control = %QuestTrackerPanel
@onready var tracker_tab_mine: Button = %TrackerTabMine
@onready var tracker_tab_new: Button = %TrackerTabNew
@onready var quest_tracker_close_btn: BaseButton = %QuestTrackerCloseBtn
@onready var quest_list_box: VBoxContainer = %QuestListBox
@onready var quest_complete_banner: Control = %QuestCompleteBanner
@onready var quest_complete_label: Label = %QuestCompleteLabel

@onready var chat_panel: Control = %ChatPanel
@onready var chat_body_bg: TextureRect = %ChatBodyBg
@onready var chat_input_bg: TextureRect = %ChatInputBg
@onready var chat_tab_general: Button = %ChatTabGeneral
@onready var chat_tab_normal: Button = %ChatTabNormal
@onready var chat_tab_whisper: Button = %ChatTabWhisper
@onready var chat_tab_guild: Button = %ChatTabGuild
@onready var chat_tab_party: Button = %ChatTabParty
@onready var chat_tab_system: Button = %ChatTabSystem
@onready var chat_collapse_btn: Button = %ChatCollapseBtn
@onready var chat_scroll_up_btn: TextureButton = %ChatScrollUpBtn
@onready var chat_scroll_down_btn: TextureButton = %ChatScrollDownBtn
@onready var chat_log: RichTextLabel = %ChatLog
@onready var chat_nick_prefix: Label = %ChatNickPrefix
@onready var chat_input: LineEdit = %ChatInput
@onready var chat_send_button: Button = %ChatSendButton

@onready var quickslots_container: Control = %Quickslots
@onready var hotkey_up_btn: TextureButton = %HotkeyUpBtn
@onready var hotkey_down_btn: TextureButton = %HotkeyDownBtn
@onready var hotkey_swap_btn: TextureButton = %HotkeySwapBtn
@onready var character_dock_button: Button = %CharacterDockButton
@onready var skills_dock_button: Button = %SkillsDockButton
@onready var quest_dock_button: Button = %QuestDockButton
@onready var inventory_dock_button: Button = %InventoryDockButton
@onready var community_dock_button: Button = %CommunityDockButton
@onready var pet_dock_button: Button = %PetDockButton
@onready var party_forum_dock_button: Button = %PartyForumDockButton
@onready var monsterbook_dock_button: Button = %MonsterBookDockButton
@onready var menu_dock_button: Button = %MenuDockButton
@onready var system_menu_popover: Control = %SystemMenuPopover
@onready var sound_toggle_button: Button = %SoundToggleButton
@onready var disconnect_button: Button = %DisconnectButton

@onready var npc_modal: Control = %NpcModal
@onready var portrait_frame_clip: Control = %PortraitFrameClip
@onready var npc_portrait: TextureRect = %NpcPortrait
@onready var npc_name_label: Label = %NpcNameLabel
@onready var npc_dialog_label: Label = %NpcDialogLabel
@onready var npc_quest_buttons: VBoxContainer = %NpcQuestButtons
@onready var npc_quest_detail: Label = %NpcQuestDetail
@onready var accept_quest_button: Button = %AcceptQuestButton
@onready var complete_quest_button: Button = %CompleteQuestButton
@onready var close_npc_button: Button = %CloseNpcButton
@onready var close_npc_x_button: TextureButton = %CloseNpcXButton

var _current_npc_dialog: Dictionary = {}
var _selected_quest_offer: Dictionary = {}
var _banner_timer: float = 0.0
var _chat_filter: String = CHAT_FILTER_ALL
var _chat_collapsed: bool = false
var _chat_entries: Array[Dictionary] = []
var _quest_offer_buttons: Array[Button] = []
var _quickslot_buttons: Dictionary = {} # slot_key ("A".."K") -> TextureButton

var _target_mob_oid: int = 0
var _target_bar_timer: float = 0.0
var _quest_tracker_user_toggled: bool = false
var _last_map_id_for_tracker: int = -1

var _tab_active_style: StyleBox = null
var _tab_inactive_style: StyleBox = null
var _quest_tracker_tab: String = "mine"
var _hotkey_page: int = 0
var _quest_btn_normal_style: StyleBoxFlat = null
var _quest_btn_hover_style: StyleBoxFlat = null
var _quest_btn_selected_style: StyleBoxFlat = null

var _shop_window: Control = null
var _inventory_window: Control = null
var _skill_window: Control = null
var _monsterbook_window: Control = null
var _open_shop_btn: Button = null
var _quickslot_overlays: Dictionary = {} # slot_key ("A".."F") -> {icon: TextureRect, count: Label, cd_mask: ColorRect}
var _buff_bar: HBoxContainer = null
var _level_up_banner: Control = null
var _level_up_label: Label = null
var _level_up_timer: float = 0.0
var _death_modal: Control = null
var _revive_button: Button = null
var _warper_route_buttons: Array[Button] = []


func _ready() -> void:
	_init_dynamic_styles()
	npc_modal.visible = false
	quest_complete_banner.visible = false
	target_bar.visible = false

	chat_tab_general.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_ALL))
	chat_tab_normal.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_NORMAL))
	chat_tab_whisper.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_WHISPER))
	chat_tab_guild.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_GUILD))
	chat_tab_party.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_PARTY))
	chat_tab_system.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_SYSTEM))
	chat_collapse_btn.pressed.connect(_toggle_chat_collapsed)
	chat_scroll_up_btn.pressed.connect(func() -> void: _scroll_chat(-3))
	chat_scroll_down_btn.pressed.connect(func() -> void: _scroll_chat(3))
	var ic_msg := get_node_or_null("Root/BottomHud/ChatPanel/ChatHeaderRow/ChatIconMsg") as BaseButton
	if ic_msg != null:
		ic_msg.pressed.connect(func() -> void: chat_input.grab_focus())
	var ic_log := get_node_or_null("Root/BottomHud/ChatPanel/ChatHeaderRow/ChatIconLog") as BaseButton
	if ic_log != null:
		ic_log.pressed.connect(_toggle_chat_collapsed)
	var ic_info := get_node_or_null("Root/BottomHud/ChatPanel/ChatHeaderRow/ChatIconInfo") as BaseButton
	if ic_info != null:
		ic_info.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_SYSTEM))
	chat_send_button.pressed.connect(_on_chat_send)
	chat_input.text_submitted.connect(func(_t: String) -> void: _on_chat_send())

	top_btn_help.pressed.connect(_on_top_help_pressed)
	top_btn_settings.pressed.connect(_on_sound_toggle_pressed)
	top_btn_minimize.pressed.connect(toggle_quest_tracker)
	top_btn_close.pressed.connect(_on_disconnect_pressed)

	tracker_tab_mine.pressed.connect(func() -> void: _set_quest_tracker_tab("mine"))
	tracker_tab_new.pressed.connect(func() -> void: _set_quest_tracker_tab("new"))

	hotkey_up_btn.pressed.connect(func() -> void: _cycle_hotkey_page(-1))
	hotkey_down_btn.pressed.connect(func() -> void: _cycle_hotkey_page(1))
	hotkey_swap_btn.pressed.connect(func() -> void: _cycle_hotkey_page(1))

	character_dock_button.pressed.connect(func() -> void: toggle_inventory_window("equip"))
	skills_dock_button.pressed.connect(func() -> void: toggle_skill_window())
	quest_dock_button.pressed.connect(toggle_quest_tracker)
	inventory_dock_button.pressed.connect(func() -> void: toggle_inventory_window())
	community_dock_button.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Comunidade (Amigos & Guilda): interface em preparação.")
	)
	pet_dock_button.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Sistema de Mascotes (Pet): interface em preparação.")
	)
	party_forum_dock_button.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Fórum de Grupo: interface em preparação.")
	)
	monsterbook_dock_button.pressed.connect(func() -> void: toggle_monsterbook_window())
	menu_dock_button.pressed.connect(_toggle_system_menu_popover)
	sound_toggle_button.pressed.connect(_on_sound_toggle_pressed)
	disconnect_button.pressed.connect(_on_disconnect_pressed)
	quest_tracker_close_btn.pressed.connect(func() -> void: set_quest_tracker_visible(false))
	if system_menu_popover != null:
		system_menu_popover.visible = false
	if tutorial_popup != null:
		tutorial_popup.visible = false

	if minimap_widget != null:
		if minimap_widget.has_signal("quests_toggled"):
			minimap_widget.quests_toggled.connect(toggle_quest_tracker)
		if minimap_widget.has_signal("zoom_toggled"):
			minimap_widget.zoom_toggled.connect(_on_minimap_zoom_toggled)

	accept_quest_button.pressed.connect(_on_accept_quest_pressed)
	complete_quest_button.pressed.connect(_on_complete_quest_pressed)
	close_npc_button.pressed.connect(_close_npc_modal)
	close_npc_x_button.pressed.connect(_close_npc_modal)

	_wire_quickslots()
	_mount_feature_windows()
	_mount_buff_bar_and_levelup_banner()
	_mount_death_modal()

	AudioManager.mute_changed.connect(_on_audio_mute_changed)
	_refresh_sound_toggle()

	GameState.state_updated.connect(_refresh_status)
	GameState.tutorial_updated.connect(_on_tutorial_updated)
	GameState.quests_updated.connect(_refresh_quest_tracker)
	GameState.chat_appended.connect(_on_chat_appended)
	GameState.notice_appended.connect(_on_notice_appended)
	GameState.inventory_updated.connect(_refresh_quickslots_ui)
	GameState.skills_updated.connect(_refresh_quickslots_ui)
	GameState.quickslots_updated.connect(_refresh_quickslots_ui)
	GameState.buffs_updated.connect(_on_buffs_updated)
	GameState.death_state_changed.connect(_on_death_state_changed)

	NetworkClient.npc_dialog.connect(_on_npc_dialog)
	NetworkClient.quest_state.connect(_on_quest_state)
	NetworkClient.player_exp.connect(_on_player_exp)
	NetworkClient.player_death.connect(_on_player_death)
	NetworkClient.player_revived.connect(_on_player_revived)

	_update_chat_tab_visuals()
	_refresh_status()
	_refresh_quest_tracker()
	_refresh_quickslots_ui()
	_sync_quest_tracker_default_visibility(GameState.current_map_id)
	_on_buffs_updated(GameState.get_self_in_game_id(), GameState.active_buffs)
	_on_death_state_changed(GameState.is_dead)
	_on_tutorial_updated(GameState.tutorial_step, GameState.tutorial_text_ptbr, GameState.tutorial_completed)

	for line in GameState.chat_history:
		_push_chat_entry("[color=#F6F2D4]%s[/color]" % line, false, CHAT_FILTER_NORMAL)


func _exit_tree() -> void:
	if AudioManager.mute_changed.is_connected(_on_audio_mute_changed):
		AudioManager.mute_changed.disconnect(_on_audio_mute_changed)
	if GameState.state_updated.is_connected(_refresh_status):
		GameState.state_updated.disconnect(_refresh_status)
	if GameState.tutorial_updated.is_connected(_on_tutorial_updated):
		GameState.tutorial_updated.disconnect(_on_tutorial_updated)
	if GameState.quests_updated.is_connected(_refresh_quest_tracker):
		GameState.quests_updated.disconnect(_refresh_quest_tracker)
	if GameState.chat_appended.is_connected(_on_chat_appended):
		GameState.chat_appended.disconnect(_on_chat_appended)
	if GameState.notice_appended.is_connected(_on_notice_appended):
		GameState.notice_appended.disconnect(_on_notice_appended)
	if GameState.inventory_updated.is_connected(_refresh_quickslots_ui):
		GameState.inventory_updated.disconnect(_refresh_quickslots_ui)
	if GameState.skills_updated.is_connected(_refresh_quickslots_ui):
		GameState.skills_updated.disconnect(_refresh_quickslots_ui)
	if GameState.quickslots_updated.is_connected(_refresh_quickslots_ui):
		GameState.quickslots_updated.disconnect(_refresh_quickslots_ui)
	if GameState.buffs_updated.is_connected(_on_buffs_updated):
		GameState.buffs_updated.disconnect(_on_buffs_updated)
	if GameState.death_state_changed.is_connected(_on_death_state_changed):
		GameState.death_state_changed.disconnect(_on_death_state_changed)
	if NetworkClient.npc_dialog.is_connected(_on_npc_dialog):
		NetworkClient.npc_dialog.disconnect(_on_npc_dialog)
	if NetworkClient.quest_state.is_connected(_on_quest_state):
		NetworkClient.quest_state.disconnect(_on_quest_state)
	if NetworkClient.player_exp.is_connected(_on_player_exp):
		NetworkClient.player_exp.disconnect(_on_player_exp)
	if NetworkClient.player_death.is_connected(_on_player_death):
		NetworkClient.player_death.disconnect(_on_player_death)
	if NetworkClient.player_revived.is_connected(_on_player_revived):
		NetworkClient.player_revived.disconnect(_on_player_revived)


func _unhandled_input(event: InputEvent) -> void:
	if event is InputEventKey and event.pressed and not event.echo:
		if event.keycode == KEY_ESCAPE:
			if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
				_shop_window.close_window()
				get_viewport().set_input_as_handled()
			elif npc_modal != null and npc_modal.visible:
				_close_npc_modal()
				get_viewport().set_input_as_handled()
			elif _monsterbook_window != null and _monsterbook_window.has_method("is_open") and _monsterbook_window.is_open():
				_monsterbook_window.close_window()
				get_viewport().set_input_as_handled()
			elif _skill_window != null and _skill_window.has_method("is_open") and _skill_window.is_open():
				_skill_window.close_window()
				get_viewport().set_input_as_handled()
			elif _inventory_window != null and _inventory_window.has_method("is_open") and _inventory_window.is_open():
				_inventory_window.close_window()
				get_viewport().set_input_as_handled()
			elif is_chat_focused():
				chat_input.release_focus()
				get_viewport().set_input_as_handled()
			return

		if is_chat_focused():
			return

		match event.keycode:
			KEY_I:
				toggle_inventory_window()
				get_viewport().set_input_as_handled()
			KEY_C:
				toggle_inventory_window("equip")
				get_viewport().set_input_as_handled()
			KEY_K:
				toggle_skill_window()
				get_viewport().set_input_as_handled()
			KEY_B:
				toggle_monsterbook_window()
				get_viewport().set_input_as_handled()
			KEY_Q:
				toggle_quest_tracker()
				get_viewport().set_input_as_handled()
			KEY_M:
				_on_sound_toggle_pressed()
				get_viewport().set_input_as_handled()
			KEY_R:
				if not is_modal_open():
					flash_quickslot("R")
					quickslot_triggered.emit("R")
					get_viewport().set_input_as_handled()
			KEY_1:
				_trigger_bound_quickslot("A")
				get_viewport().set_input_as_handled()
			KEY_2:
				_trigger_bound_quickslot("S")
				get_viewport().set_input_as_handled()
			KEY_3:
				_trigger_bound_quickslot("D")
				get_viewport().set_input_as_handled()
			KEY_4, KEY_F:
				_trigger_bound_quickslot("F")
				get_viewport().set_input_as_handled()


func _process(delta: float) -> void:
	if _banner_timer > 0.0:
		_banner_timer -= delta
		if _banner_timer <= 0.0:
			quest_complete_banner.visible = false
	if _level_up_timer > 0.0:
		_level_up_timer -= delta
		if _level_up_timer <= 0.0 and _level_up_banner != null:
			_level_up_banner.visible = false
	if _target_bar_timer > 0.0:
		_target_bar_timer -= delta
		if _target_bar_timer <= 0.0 and target_bar != null:
			target_bar.visible = false
			_target_mob_oid = 0
	_update_quickslot_cooldowns()


# ==============================================================================
# Minimapa Clássico & Barra de Alvo (Monstro)
# ==============================================================================

func setup_minimap(map_id: int, map_name: String, channel_label: String, map_data: Dictionary) -> void:
	if minimap_widget != null and minimap_widget.has_method("setup_map"):
		var display_name := _format_area_display_name()
		if not map_name.strip_edges().is_empty() and map_id >= 304:
			display_name = map_name.strip_edges()
		var ch := channel_label if not channel_label.strip_edges().is_empty() else "CH.1"
		minimap_widget.setup_map(map_id, display_name, ch, map_data)
	_sync_quest_tracker_default_visibility(map_id)
	_reposition_quest_tracker_below_minimap()
	_refresh_status()


func update_minimap(player_pos: Vector2, npcs: Array, mobs: Array, portals: Array, remote_players: Array = []) -> void:
	if minimap_widget != null and minimap_widget.has_method("update_live_markers"):
		minimap_widget.update_live_markers(player_pos, npcs, mobs, portals, remote_players)


func _on_minimap_zoom_toggled(expanded: bool) -> void:
	if minimap_widget != null:
		minimap_widget.offset_right = -6.0
		var collapsed := bool(minimap_widget.is_collapsed()) if minimap_widget.has_method("is_collapsed") else false
		minimap_widget.offset_left = -338.0 if expanded else -262.0
		minimap_widget.offset_bottom = 32.0 if collapsed else (152.0 if expanded else 104.0)
	_reposition_quest_tracker_below_minimap()


func _reposition_quest_tracker_below_minimap() -> void:
	if quest_tracker_panel == null or minimap_widget == null:
		return
	var top_y := minimap_widget.offset_bottom + 6.0
	quest_tracker_panel.offset_top = top_y
	quest_tracker_panel.offset_bottom = top_y + 140.0


func _toggle_system_menu_popover() -> void:
	if system_menu_popover == null:
		return
	AudioManager.play_sfx("ui_click")
	system_menu_popover.visible = not system_menu_popover.visible
	if system_menu_popover.visible:
		system_menu_popover.move_to_front()


func _on_top_help_pressed() -> void:
	AudioManager.play_sfx("ui_click")
	_push_chat_entry("[color=#FBBF24][Ajuda] Atalhos: [Z] Atacar • [C/Alt] Pular • [X] Dash • [V/G] Coletar • [A/S/D/F] Skills/Itens • [I] Inventário • [K] Skills • [Q] Missões • [B] Livro de Monstros[/color]", true, CHAT_FILTER_SYSTEM)


func _set_quest_tracker_tab(tab: String) -> void:
	if _quest_tracker_tab == tab:
		return
	AudioManager.play_sfx("ui_click")
	_quest_tracker_tab = tab
	if tracker_tab_mine != null and tracker_tab_new != null:
		tracker_tab_mine.add_theme_color_override("font_color", Color(1.0, 0.88, 0.24, 1.0) if tab == "mine" else Color(0.92, 0.94, 0.98, 0.92))
		tracker_tab_new.add_theme_color_override("font_color", Color(1.0, 0.88, 0.24, 1.0) if tab == "new" else Color(0.92, 0.94, 0.98, 0.92))
	_refresh_quest_tracker()


func _cycle_hotkey_page(delta_page: int) -> void:
	AudioManager.play_sfx("ui_click")
	_hotkey_page = posmod(_hotkey_page + delta_page, 2)
	var msg := "Barra de atalhos: Página %d/2 (A/S/D/F + C/Z/X/V)" % (_hotkey_page + 1)
	if _hotkey_page == 1:
		msg = "Barra de atalhos: Página 2/2 (Atalhos rápidos — clique ⇄ para retornar)"
	GameState.append_notice("info", msg)


func _scroll_chat(lines_delta: int) -> void:
	if chat_log == null:
		return
	var sb := chat_log.get_v_scroll_bar()
	if sb != null:
		sb.value = clampf(sb.value + float(lines_delta) * 16.0, sb.min_value, sb.max_value)


func show_tutorial_popup(speech_text: String, instruction_text: String) -> void:
	if tutorial_popup == null:
		return
	if speech_bubble_label != null:
		speech_bubble_label.text = speech_text
	if tutorial_popup_label != null:
		tutorial_popup_label.text = instruction_text
	tutorial_popup.visible = not instruction_text.strip_edges().is_empty()


func hide_tutorial_popup() -> void:
	if tutorial_popup != null:
		tutorial_popup.visible = false


func toggle_quest_tracker() -> void:
	set_quest_tracker_visible(not quest_tracker_panel.visible)


func set_quest_tracker_visible(vis: bool) -> void:
	if quest_tracker_panel == null:
		return
	_quest_tracker_user_toggled = true
	quest_tracker_panel.visible = vis
	_reposition_quest_tracker_below_minimap()
	AudioManager.play_sfx("ui_popup_open" if vis else "ui_popup_close")


func _sync_quest_tracker_default_visibility(map_id: int) -> void:
	if quest_tracker_panel == null:
		return
	if map_id == _last_map_id_for_tracker:
		return
	_last_map_id_for_tracker = map_id
	_quest_tracker_user_toggled = false
	if map_id >= 302:
		quest_tracker_panel.visible = false
	else:
		quest_tracker_panel.visible = not GameState.quests_state.is_empty()


func show_target_mob(oid: int, mob_name: String, mob_level: int, cur_hp: int, max_hp_val: int) -> void:
	if target_bar == null:
		return
	_target_mob_oid = oid
	var safe_max := maxi(1, max_hp_val)
	var safe_hp := clampi(cur_hp, 0, safe_max)
	var clean_name := mob_name.strip_edges()
	if clean_name.is_empty():
		clean_name = "Monstro"
	target_name_label.text = "Nv.%d %s" % [maxi(1, mob_level), clean_name]
	target_hp_progress.max_value = safe_max
	target_hp_progress.value = safe_hp
	target_hp_label.text = "%d/%d" % [safe_hp, safe_max]
	target_bar.visible = true
	_target_bar_timer = TARGET_BAR_TIMEOUT_SEC


func clear_target_mob(oid: int = 0) -> void:
	if target_bar == null:
		return
	if oid > 0 and _target_mob_oid != 0 and oid != _target_mob_oid:
		return
	_target_mob_oid = 0
	_target_bar_timer = 0.0
	target_bar.visible = false


# ==============================================================================
# Consultas de foco, modais e HMR
# ==============================================================================

func is_chat_focused() -> bool:
	return chat_input != null and chat_input.has_focus()


func unfocus_chat() -> void:
	if chat_input != null and chat_input.has_focus():
		chat_input.release_focus()


func is_modal_open() -> bool:
	if _death_modal != null and _death_modal.visible:
		return true
	if npc_modal != null and npc_modal.visible:
		return true
	if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
		return true
	return false


func is_death_modal_open() -> bool:
	return _death_modal != null and _death_modal.visible


func trigger_revive() -> void:
	AudioManager.play_sfx("ui_click")
	NetworkClient.send_player_revive()


func get_warper_route_buttons() -> Array[Button]:
	return _warper_route_buttons


func get_open_window_keys() -> Array[String]:
	var keys: Array[String] = []
	if _inventory_window != null and _inventory_window.has_method("is_open") and _inventory_window.is_open():
		keys.append("inventory")
	if _skill_window != null and _skill_window.has_method("is_open") and _skill_window.is_open():
		keys.append("skills")
	if _monsterbook_window != null and _monsterbook_window.has_method("is_open") and _monsterbook_window.is_open():
		keys.append("monsterbook")
	if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
		keys.append("shop")
	if npc_modal != null and npc_modal.visible:
		keys.append("npc_dialog")
	if _death_modal != null and _death_modal.visible:
		keys.append("death")
	return keys


func refresh_open_windows() -> void:
	_refresh_status()
	_refresh_quest_tracker()
	_refresh_quickslots_ui()
	if _inventory_window != null and _inventory_window.has_method("refresh_all"):
		_inventory_window.refresh_all()
	if _skill_window != null and _skill_window.has_method("refresh"):
		_skill_window.refresh()
	if _monsterbook_window != null and _monsterbook_window.has_method("refresh_from_state"):
		_monsterbook_window.refresh_from_state()
	if _shop_window != null and _shop_window.has_method("refresh_all"):
		_shop_window.refresh_all()


func hot_reload_window(window_key: String) -> bool:
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return false
	var key := window_key.strip_edges().to_lower()
	var scene_path := ""
	var old_node: Control = null
	var was_open := false
	var prev_pos := Vector2.ZERO
	var shop_npc_id := 0

	match key:
		"inventory":
			scene_path = "res://scenes/ui/InventoryWindow.tscn"
			old_node = _inventory_window
		"skills":
			scene_path = "res://scenes/ui/SkillWindow.tscn"
			old_node = _skill_window
		"monsterbook":
			scene_path = "res://scenes/ui/MonsterBookWindow.tscn"
			old_node = _monsterbook_window
		"shop":
			scene_path = "res://scenes/ui/ShopWindow.tscn"
			old_node = _shop_window
		_:
			return false

	if old_node != null and is_instance_valid(old_node):
		was_open = old_node.is_open() if old_node.has_method("is_open") else old_node.visible
		prev_pos = old_node.position
		if key == "shop":
			var nid_v: Variant = old_node.get("_npc_id")
			if nid_v is int:
				shop_npc_id = int(nid_v)
		root_ctrl.remove_child(old_node)
		old_node.queue_free()

	var packed: Resource = ResourceLoader.load(scene_path, "", ResourceLoader.CACHE_MODE_REPLACE)
	if not (packed is PackedScene):
		return false
	var fresh: Control = (packed as PackedScene).instantiate() as Control
	if fresh == null:
		return false

	match key:
		"inventory":
			fresh.name = "InventoryWindow"
			_inventory_window = fresh
			if fresh.has_signal("quickslot_assign_requested"):
				fresh.quickslot_assign_requested.connect(_on_quickslot_assign_requested)
		"skills":
			fresh.name = "SkillWindow"
			_skill_window = fresh
			if fresh.has_signal("quickslot_assign_requested"):
				fresh.quickslot_assign_requested.connect(_on_quickslot_assign_requested)
		"monsterbook":
			fresh.name = "MonsterBookWindow"
			_monsterbook_window = fresh
		"shop":
			fresh.name = "ShopWindow"
			_shop_window = fresh

	root_ctrl.add_child(fresh)
	if prev_pos != Vector2.ZERO:
		fresh.position = prev_pos

	if was_open:
		if key == "shop" and shop_npc_id > 0 and fresh.has_method("open_for_npc"):
			fresh.open_for_npc(shop_npc_id)
		elif fresh.has_method("open_window"):
			fresh.open_window()
		else:
			fresh.visible = true
		fresh.move_to_front()
	else:
		if fresh.has_method("close_window"):
			fresh.close_window()
		else:
			fresh.visible = false
	return true


func is_any_window_open() -> bool:
	if is_modal_open():
		return true
	if _inventory_window != null and _inventory_window.has_method("is_open") and _inventory_window.is_open():
		return true
	if _skill_window != null and _skill_window.has_method("is_open") and _skill_window.is_open():
		return true
	if _monsterbook_window != null and _monsterbook_window.has_method("is_open") and _monsterbook_window.is_open():
		return true
	return false


func toggle_inventory_window(tab: String = "") -> void:
	if _inventory_window == null:
		return
	if _inventory_window.has_method("toggle_window"):
		_inventory_window.toggle_window(tab)
	else:
		_inventory_window.visible = not _inventory_window.visible
	if _inventory_window.visible and _inventory_window.get_parent() != null:
		_inventory_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _inventory_window.visible else "ui_popup_close")


func toggle_skill_window() -> void:
	if _skill_window == null:
		return
	if _skill_window.has_method("toggle_window"):
		_skill_window.toggle_window()
	else:
		_skill_window.visible = not _skill_window.visible
	if _skill_window.visible and _skill_window.get_parent() != null:
		_skill_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _skill_window.visible else "ui_popup_close")


func toggle_monsterbook_window() -> void:
	if _monsterbook_window == null:
		_try_mount_monsterbook_window()
	if _monsterbook_window == null:
		GameState.append_notice("info", "Livro de Monstros em preparação.")
		return
	if _monsterbook_window.has_method("toggle_window"):
		_monsterbook_window.toggle_window()
	else:
		_monsterbook_window.visible = not _monsterbook_window.visible
	if _monsterbook_window.visible:
		if _monsterbook_window.get_parent() != null:
			_monsterbook_window.move_to_front()
		if NetworkClient.is_ws_connected():
			NetworkClient.send_monsterbook_list()
	AudioManager.play_sfx("ui_popup_open" if _monsterbook_window.visible else "ui_popup_close")


func open_shop_for_npc(npc_id: int) -> void:
	if _shop_window != null and _shop_window.has_method("open_for_npc"):
		if npc_modal != null and npc_modal.visible:
			npc_modal.visible = false
		_shop_window.open_for_npc(npc_id)
		if _shop_window.get_parent() != null:
			_shop_window.move_to_front()


func _mount_feature_windows() -> void:
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return

	_inventory_window = INVENTORY_WINDOW_SCENE.instantiate()
	_inventory_window.name = "InventoryWindow"
	root_ctrl.add_child(_inventory_window)
	if _inventory_window.has_method("close_window"):
		_inventory_window.close_window()
	else:
		_inventory_window.visible = false
	if _inventory_window.has_signal("quickslot_assign_requested"):
		_inventory_window.quickslot_assign_requested.connect(_on_quickslot_assign_requested)

	_skill_window = SKILL_WINDOW_SCENE.instantiate()
	_skill_window.name = "SkillWindow"
	root_ctrl.add_child(_skill_window)
	if _skill_window.has_method("close_window"):
		_skill_window.close_window()
	else:
		_skill_window.visible = false
	if _skill_window.has_signal("quickslot_assign_requested"):
		_skill_window.quickslot_assign_requested.connect(_on_quickslot_assign_requested)

	_try_mount_monsterbook_window()

	_shop_window = SHOP_WINDOW_SCENE.instantiate()
	_shop_window.name = "ShopWindow"
	root_ctrl.add_child(_shop_window)
	if _shop_window.has_method("close_window"):
		_shop_window.close_window()
	else:
		_shop_window.visible = false

	var modal_btns := get_node_or_null("Root/NpcModal/ModalButtons")
	if modal_btns != null:
		_open_shop_btn = Button.new()
		_open_shop_btn.name = "OpenShopButton"
		_open_shop_btn.text = "Abrir Loja"
		_open_shop_btn.custom_minimum_size = Vector2(92, 30)
		_open_shop_btn.focus_mode = Control.FOCUS_NONE
		_open_shop_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		_open_shop_btn.visible = false
		_open_shop_btn.pressed.connect(func() -> void:
			var nid := int(_current_npc_dialog.get("npc_id", 0))
			if nid > 0:
				open_shop_for_npc(nid)
		)
		modal_btns.add_child(_open_shop_btn)
		modal_btns.move_child(_open_shop_btn, 0)


func _try_mount_monsterbook_window() -> void:
	if _monsterbook_window != null:
		return
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return
	_monsterbook_window = MONSTERBOOK_WINDOW_SCENE.instantiate()
	_monsterbook_window.name = "MonsterBookWindow"
	root_ctrl.add_child(_monsterbook_window)
	if _monsterbook_window.has_method("close_window"):
		_monsterbook_window.close_window()
	else:
		_monsterbook_window.visible = false


func _mount_buff_bar_and_levelup_banner() -> void:
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return

	_buff_bar = HBoxContainer.new()
	_buff_bar.name = "ActiveBuffsBar"
	_buff_bar.position = Vector2(8.0, 114.0)
	_buff_bar.size = Vector2(280.0, 22.0)
	_buff_bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_buff_bar.add_theme_constant_override("separation", 4)
	_buff_bar.visible = false
	root_ctrl.add_child(_buff_bar)

	_level_up_banner = PanelContainer.new()
	_level_up_banner.name = "LevelUpBanner"
	_level_up_banner.visible = false
	_level_up_banner.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_level_up_banner.anchor_left = 0.5
	_level_up_banner.anchor_right = 0.5
	_level_up_banner.offset_left = -190.0
	_level_up_banner.offset_top = 132.0
	_level_up_banner.offset_right = 190.0
	_level_up_banner.offset_bottom = 184.0
	var lu_style := StyleBoxFlat.new()
	lu_style.bg_color = Color(0.16, 0.11, 0.03, 0.92)
	lu_style.border_color = Color(1.0, 0.84, 0.24, 1.0)
	lu_style.set_border_width_all(2)
	lu_style.set_corner_radius_all(10)
	lu_style.content_margin_left = 14.0
	lu_style.content_margin_right = 14.0
	lu_style.content_margin_top = 6.0
	lu_style.content_margin_bottom = 6.0
	_level_up_banner.add_theme_stylebox_override("panel", lu_style)

	_level_up_label = Label.new()
	_level_up_label.text = "LEVEL UP!"
	_level_up_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_level_up_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_level_up_label.add_theme_font_override("font", FONT_UI_DISPLAY)
	_level_up_label.add_theme_font_size_override("font_size", 16)
	_level_up_label.add_theme_color_override("font_color", Color(1.0, 0.94, 0.36, 1.0))
	_level_up_label.add_theme_color_override("font_outline_color", Color(0.28, 0.10, 0.01, 1.0))
	_level_up_label.add_theme_constant_override("outline_size", 4)
	_level_up_banner.add_child(_level_up_label)
	root_ctrl.add_child(_level_up_banner)


func show_level_up_banner(new_level: int) -> void:
	if _level_up_banner == null or _level_up_label == null:
		return
	_level_up_label.text = "★ LEVEL UP! Nível %d  (+5 Atributos • +2 PH) ★" % new_level
	_level_up_banner.visible = true
	_level_up_banner.scale = Vector2(0.82, 0.82)
	_level_up_banner.pivot_offset = _level_up_banner.size * 0.5
	_level_up_banner.modulate = Color(1, 1, 1, 1)
	_level_up_timer = 4.0
	var tw := _level_up_banner.create_tween()
	tw.set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	tw.tween_property(_level_up_banner, "scale", Vector2.ONE, 0.32)
	tw.tween_interval(2.8)
	tw.tween_property(_level_up_banner, "modulate:a", 0.0, 0.75)


func _on_quickslot_assign_requested(slot_key: String, binding: Dictionary) -> void:
	var k := slot_key.to_upper()
	if k in ["A", "S", "D", "F"]:
		var cur: Dictionary = GameState.get_quickslot(k)
		if binding.is_empty():
			if not cur.is_empty():
				GameState.clear_quickslot(k)
		else:
			var same := str(cur.get("kind", "")) == str(binding.get("kind", "")).to_lower() and int(cur.get("id", 0)) == int(binding.get("id", 0))
			if not same:
				GameState.set_quickslot(k, binding)
		flash_quickslot(k)


func _mount_death_modal() -> void:
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return
	var overlay := ColorRect.new()
	overlay.name = "DeathModal"
	overlay.visible = false
	overlay.set_anchors_preset(Control.PRESET_FULL_RECT)
	overlay.color = Color(0.03, 0.02, 0.05, 0.62)
	overlay.mouse_filter = Control.MOUSE_FILTER_STOP

	var card := PanelContainer.new()
	card.name = "DeathCard"
	card.anchor_left = 0.5
	card.anchor_top = 0.5
	card.anchor_right = 0.5
	card.anchor_bottom = 0.5
	card.offset_left = -195.0
	card.offset_top = -95.0
	card.offset_right = 195.0
	card.offset_bottom = 95.0
	var card_style := StyleBoxFlat.new()
	card_style.bg_color = Color(0.11, 0.09, 0.14, 0.96)
	card_style.border_color = Color(0.92, 0.34, 0.28, 0.96)
	card_style.set_border_width_all(2)
	card_style.set_corner_radius_all(10)
	card_style.content_margin_left = 20.0
	card_style.content_margin_right = 20.0
	card_style.content_margin_top = 18.0
	card_style.content_margin_bottom = 18.0
	card.add_theme_stylebox_override("panel", card_style)
	overlay.add_child(card)

	var vbox := VBoxContainer.new()
	vbox.alignment = BoxContainer.ALIGNMENT_CENTER
	vbox.add_theme_constant_override("separation", 12)
	card.add_child(vbox)

	var title := Label.new()
	title.text = "Você foi derrotado!"
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	title.add_theme_font_override("font", FONT_UI_DISPLAY)
	title.add_theme_font_size_override("font_size", 20)
	title.add_theme_color_override("font_color", Color(1.0, 0.42, 0.36, 1.0))
	title.add_theme_color_override("font_outline_color", Color(0.16, 0.02, 0.02, 1.0))
	title.add_theme_constant_override("outline_size", 3)
	vbox.add_child(title)

	var desc := Label.new()
	desc.text = "Retorne ao ponto seguro de Elgale com PV e PM restaurados."
	desc.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	desc.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	desc.add_theme_font_size_override("font_size", 12)
	desc.add_theme_color_override("font_color", Color(0.92, 0.92, 0.95, 0.95))
	vbox.add_child(desc)

	var btn := Button.new()
	btn.name = "ReviveButton"
	btn.text = "Reviver"
	btn.custom_minimum_size = Vector2(140, 34)
	btn.size_flags_horizontal = Control.SIZE_SHRINK_CENTER
	btn.focus_mode = Control.FOCUS_NONE
	btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 13)
	btn.add_theme_color_override("font_color", Color(0.24, 0.08, 0.01, 1.0))
	var rev_style := StyleBoxFlat.new()
	rev_style.bg_color = Color(0.98, 0.78, 0.22, 1.0)
	rev_style.border_color = Color(1.0, 0.94, 0.62, 1.0)
	rev_style.set_border_width_all(2)
	rev_style.set_corner_radius_all(8)
	btn.add_theme_stylebox_override("normal", rev_style)
	btn.add_theme_stylebox_override("hover", rev_style)
	btn.add_theme_stylebox_override("pressed", rev_style)
	btn.pressed.connect(trigger_revive)
	vbox.add_child(btn)

	root_ctrl.add_child(overlay)
	_death_modal = overlay
	_revive_button = btn


func _on_death_state_changed(dead: bool) -> void:
	if _death_modal == null:
		return
	var was_visible := _death_modal.visible
	_death_modal.visible = dead
	if dead and not was_visible:
		if _death_modal.get_parent() != null:
			_death_modal.move_to_front()
		_push_chat_entry("[color=#FCA5A5]Você foi derrotado! Clique em Reviver para retornar.[/color]", true, CHAT_FILTER_SYSTEM)


func _on_player_death(payload: Dictionary) -> void:
	var igid := int(payload.get("in_game_id", 0))
	if igid == 0 or igid == GameState.get_self_in_game_id():
		_on_death_state_changed(true)


func _on_player_revived(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	var igid := int(payload.get("in_game_id", 0))
	if igid == 0 or igid == GameState.get_self_in_game_id():
		_on_death_state_changed(false)
		_push_chat_entry("[color=#86EFAC]Você reviveu com PV e PM restaurados![/color]", true, CHAT_FILTER_SYSTEM)


func _on_buffs_updated(in_game_id: int, buffs: Array) -> void:
	if _buff_bar == null:
		return
	if in_game_id != 0 and in_game_id != GameState.get_self_in_game_id():
		return
	for c in _buff_bar.get_children():
		c.queue_free()
	var count := 0
	for b in buffs:
		if not (b is Dictionary):
			continue
		var sid := int(b.get("skill_id", 0))
		var pill := PanelContainer.new()
		var st := StyleBoxFlat.new()
		st.bg_color = Color(0.08, 0.16, 0.28, 0.88)
		st.border_color = Color(0.45, 0.85, 1.0, 0.92)
		st.set_border_width_all(1)
		st.set_corner_radius_all(4)
		st.content_margin_left = 5.0
		st.content_margin_right = 5.0
		st.content_margin_top = 1.0
		st.content_margin_bottom = 1.0
		pill.add_theme_stylebox_override("panel", st)
		var lbl := Label.new()
		var bname := "Buff #%d" % sid
		if GameState.skills_catalog.has(sid):
			bname = str(GameState.skills_catalog[sid].get("name_ptbr", bname))
		elif sid == 41:
			bname = "Descansar"
		lbl.text = bname
		lbl.add_theme_font_override("font", FONT_UI_BOLD)
		lbl.add_theme_font_size_override("font_size", 9)
		lbl.add_theme_color_override("font_color", Color(0.84, 0.96, 1.0, 1.0))
		pill.add_child(lbl)
		_buff_bar.add_child(pill)
		count += 1
	_buff_bar.visible = count > 0


func flash_quickslot(slot_key: String) -> void:
	var btn: TextureButton = _quickslot_buttons.get(slot_key.to_upper(), null)
	if btn == null or not is_instance_valid(btn):
		return
	btn.modulate = Color(1.35, 1.25, 0.85, 1.0)
	var tw := btn.create_tween()
	tw.tween_property(btn, "modulate", Color.WHITE, 0.18)


func open_npc_dialog(payload: Dictionary) -> void:
	_on_npc_dialog(payload)


func show_quest_complete_banner(quest_name: String, duration: float = 3.5) -> void:
	var clean_name := quest_name.strip_edges().rstrip("!")
	if clean_name.is_empty():
		quest_complete_label.text = "Missão Concluída!"
	else:
		quest_complete_label.text = "Missão Concluída: %s!" % clean_name
	quest_complete_banner.visible = true
	quest_complete_banner.modulate = Color(1, 1, 1, 1)
	_banner_timer = duration


func _init_dynamic_styles() -> void:
	var act := StyleBoxTexture.new()
	act.texture = TEX_CHAT_TAB_ACTIVE
	act.content_margin_left = 15.0
	act.content_margin_right = 4.0
	act.content_margin_top = 1.0
	act.content_margin_bottom = 1.0
	_tab_active_style = act

	var inact := StyleBoxTexture.new()
	inact.texture = TEX_CHAT_TAB_INACTIVE
	inact.content_margin_left = 15.0
	inact.content_margin_right = 4.0
	inact.content_margin_top = 1.0
	inact.content_margin_bottom = 1.0
	_tab_inactive_style = inact

	_quest_btn_normal_style = StyleBoxFlat.new()
	_quest_btn_normal_style.bg_color = Color(0.96, 0.90, 0.76, 0.92)
	_quest_btn_normal_style.border_color = Color(0.74, 0.54, 0.26, 0.85)
	_quest_btn_normal_style.set_border_width_all(1)
	_quest_btn_normal_style.set_corner_radius_all(4)
	_quest_btn_normal_style.content_margin_left = 8.0
	_quest_btn_normal_style.content_margin_right = 8.0
	_quest_btn_normal_style.content_margin_top = 2.0
	_quest_btn_normal_style.content_margin_bottom = 2.0

	_quest_btn_hover_style = StyleBoxFlat.new()
	_quest_btn_hover_style.bg_color = Color(1.0, 0.91, 0.62, 0.98)
	_quest_btn_hover_style.border_color = Color(0.84, 0.46, 0.08, 1.0)
	_quest_btn_hover_style.set_border_width_all(1)
	_quest_btn_hover_style.set_corner_radius_all(4)
	_quest_btn_hover_style.content_margin_left = 8.0
	_quest_btn_hover_style.content_margin_right = 8.0
	_quest_btn_hover_style.content_margin_top = 2.0
	_quest_btn_hover_style.content_margin_bottom = 2.0

	_quest_btn_selected_style = StyleBoxFlat.new()
	_quest_btn_selected_style.bg_color = Color(1.0, 0.83, 0.36, 1.0)
	_quest_btn_selected_style.border_color = Color(0.68, 0.28, 0.04, 1.0)
	_quest_btn_selected_style.set_border_width_all(2)
	_quest_btn_selected_style.set_corner_radius_all(4)
	_quest_btn_selected_style.content_margin_left = 8.0
	_quest_btn_selected_style.content_margin_right = 8.0
	_quest_btn_selected_style.content_margin_top = 2.0
	_quest_btn_selected_style.content_margin_bottom = 2.0


func _wire_quickslots() -> void:
	_quickslot_buttons.clear()
	_quickslot_overlays.clear()
	if quickslots_container == null:
		return
	for child in quickslots_container.get_children():
		if child is TextureButton:
			var slot_btn := child as TextureButton
			var slot_key := slot_btn.name.trim_prefix("Slot").to_upper()
			_quickslot_buttons[slot_key] = slot_btn
			if slot_key in ["A", "S", "D", "F"]:
				var icon_rect := TextureRect.new()
				icon_rect.name = "BoundIcon"
				icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
				icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
				icon_rect.position = Vector2(4.0, 4.0)
				icon_rect.size = Vector2(26.0, 26.0)
				icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
				slot_btn.add_child(icon_rect)
				slot_btn.move_child(icon_rect, 0)

				var cd_mask := ColorRect.new()
				cd_mask.name = "CooldownMask"
				cd_mask.mouse_filter = Control.MOUSE_FILTER_IGNORE
				cd_mask.position = Vector2(3.0, 3.0)
				cd_mask.size = Vector2(28.0, 28.0)
				cd_mask.color = Color(0.02, 0.04, 0.08, 0.65)
				cd_mask.visible = false
				slot_btn.add_child(cd_mask)

				var cnt_lbl := Label.new()
				cnt_lbl.name = "CountLabel"
				cnt_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
				cnt_lbl.position = Vector2(2.0, 18.0)
				cnt_lbl.size = Vector2(30.0, 14.0)
				cnt_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
				cnt_lbl.add_theme_font_override("font", FONT_UI_BOLD)
				cnt_lbl.add_theme_font_size_override("font_size", 9)
				cnt_lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.72, 1.0))
				cnt_lbl.add_theme_color_override("font_outline_color", Color(0.05, 0.05, 0.08, 1.0))
				cnt_lbl.add_theme_constant_override("outline_size", 2)
				cnt_lbl.text = ""
				slot_btn.add_child(cnt_lbl)

				_quickslot_overlays[slot_key] = {
					"icon": icon_rect,
					"count": cnt_lbl,
					"cd_mask": cd_mask,
				}
			var captured_key := slot_key
			slot_btn.pressed.connect(func() -> void: _on_quickslot_pressed(captured_key))


func _on_quickslot_pressed(slot_key: String) -> void:
	flash_quickslot(slot_key)
	if slot_key == "I":
		toggle_inventory_window()
		return
	if slot_key == "K":
		toggle_skill_window()
		return
	if slot_key in ["A", "S", "D", "F"]:
		_trigger_bound_quickslot(slot_key)
		return
	if slot_key in ["Z", "X", "C", "V", "E", "R"]:
		quickslot_triggered.emit(slot_key)
		return
	AudioManager.play_sfx("ui_click")


func _trigger_bound_quickslot(slot_key: String) -> void:
	var k := slot_key.to_upper()
	var binding: Dictionary = GameState.get_quickslot(k)
	if binding.is_empty():
		AudioManager.play_sfx("ui_click")
		GameState.append_notice("info", "Atalho [%s] vazio — vincule uma poção no Inventário [I] ou habilidade em [K]." % k)
		return
	flash_quickslot(k)
	var kind := str(binding.get("kind", ""))
	var bid := int(binding.get("id", 0))
	if kind == "item":
		var inv_item := GameState.find_item_in_inventory(bid)
		if inv_item.is_empty():
			AudioManager.play_sfx("ui_click")
			GameState.append_notice("warn", "Sem unidades restantes no inventário para o atalho [%s]." % k)
			return
		AudioManager.play_sfx("ui_click")
		NetworkClient.send_inventory_use(int(inv_item.get("uid", 0)), int(inv_item.get("container", GameState.CONTAINER_ETC)), int(inv_item.get("slot", 0)))
	elif kind == "skill":
		var rem_ms := GameState.get_skill_cooldown_remaining_ms(bid)
		if rem_ms > 0:
			GameState.append_notice("info", "Habilidade em recarga (%.1fs)." % (float(rem_ms) / 1000.0))
			return
		quickslot_triggered.emit(k)


func _refresh_quickslots_ui() -> void:
	for k in ["A", "S", "D", "F"]:
		var ov: Dictionary = _quickslot_overlays.get(k, {})
		var btn: TextureButton = _quickslot_buttons.get(k, null)
		if ov.is_empty() or btn == null:
			continue
		var icon_rect: TextureRect = ov["icon"]
		var cnt_lbl: Label = ov["count"]
		var cd_mask: ColorRect = ov["cd_mask"]
		var binding: Dictionary = GameState.get_quickslot(k)
		if binding.is_empty():
			icon_rect.texture = null
			cnt_lbl.text = ""
			cd_mask.visible = false
			btn.tooltip_text = "Atalho [%s] — vazio (vincule em Inventário [I] ou Skills [K])" % k
			continue
		var kind := str(binding.get("kind", ""))
		var bid := int(binding.get("id", 0))
		var label_txt := str(binding.get("label", ""))
		var icon_path := str(binding.get("icon_path", ""))
		if icon_path.is_empty():
			if kind == "item" and GameState.items_catalog.has(bid):
				icon_path = str(GameState.items_catalog[bid].get("icon", ""))
				if label_txt.is_empty():
					label_txt = str(GameState.items_catalog[bid].get("name_ptbr", "Item #%d" % bid))
			elif kind == "skill" and GameState.skills_catalog.has(bid):
				icon_path = str(GameState.skills_catalog[bid].get("icon", ""))
				if label_txt.is_empty():
					label_txt = str(GameState.skills_catalog[bid].get("name_ptbr", "Skill #%d" % bid))
		if not icon_path.is_empty() and ResourceLoader.exists(icon_path):
			icon_rect.texture = load(icon_path) as Texture2D
		else:
			icon_rect.texture = null
		if kind == "item":
			var qty := GameState.get_item_count(bid)
			cnt_lbl.text = "x%d" % qty if qty > 0 else "0"
			cnt_lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.72, 1.0) if qty > 0 else Color(0.95, 0.42, 0.42, 1.0))
			cd_mask.visible = qty <= 0
			btn.tooltip_text = "Atalho [%s] — %s (%d un.)" % [k, label_txt, qty]
		else:
			cnt_lbl.text = ""
			cd_mask.visible = false
			btn.tooltip_text = "Atalho [%s] — %s" % [k, label_txt]


func _update_quickslot_cooldowns() -> void:
	for k in ["A", "S", "D", "F"]:
		var binding: Dictionary = GameState.get_quickslot(k)
		if binding.is_empty() or str(binding.get("kind", "")) != "skill":
			continue
		var ov: Dictionary = _quickslot_overlays.get(k, {})
		if ov.is_empty():
			continue
		var cd_mask: ColorRect = ov["cd_mask"]
		var cnt_lbl: Label = ov["count"]
		var rem_ms := GameState.get_skill_cooldown_remaining_ms(int(binding.get("id", 0)))
		if rem_ms > 0:
			cd_mask.visible = true
			cnt_lbl.text = "%.1fs" % (float(rem_ms) / 1000.0)
			cnt_lbl.add_theme_color_override("font_color", Color(0.65, 0.92, 1.0, 1.0))
		else:
			cd_mask.visible = false
			cnt_lbl.text = ""


func _refresh_sound_toggle() -> void:
	var muted := AudioManager.is_muted()
	sound_toggle_button.text = "Mudo" if muted else "Som"
	sound_toggle_button.icon = ICON_SOUND_OFF if muted else ICON_SOUND_ON
	sound_toggle_button.add_theme_color_override("font_color", DOCK_INK_MUTED if muted else DOCK_INK_ON)


func _on_sound_toggle_pressed() -> void:
	AudioManager.toggle_mute()
	if not AudioManager.is_muted():
		AudioManager.play_sfx("ui_click")


func _on_audio_mute_changed(_muted: bool) -> void:
	_refresh_sound_toggle()


func _format_area_display_name() -> String:
	var map_name := GameState.current_map_name.strip_edges()
	if GameState.current_map_id == 300:
		return "Floresta de Elgale"
	if GameState.current_map_id == 301:
		return "Campo de Treinamento"
	if GameState.current_map_id == 302:
		return "Campo de Treinamento II"
	if GameState.current_map_id == 303:
		return "Vila de Elgale"
	var md := GameState.load_map_data(GameState.current_map_id)
	var ptbr := str(md.get("name_ptbr", "")).strip_edges()
	if not ptbr.is_empty():
		return ptbr
	if not map_name.is_empty():
		return map_name
	return "Ilha de Elgale"


func _refresh_status() -> void:
	var sp := GameState.self_player
	var lv := int(sp.get("level", 1))
	var cid := int(sp.get("class_id", 1))
	var cname := str(sp.get("name", GameState.active_char_name))
	if cname.is_empty():
		cname = "Aventureiro"

	var hp := int(sp.get("hp", 100))
	var max_hp := maxi(1, int(sp.get("max_hp", 100)))
	var mp := int(sp.get("mp", 30))
	var max_mp := maxi(1, int(sp.get("max_mp", 30)))
	var exp_val := int(sp.get("exp", 0))
	var max_exp := maxi(1, int(sp.get("max_exp", 100)))
	var zed := int(sp.get("zed", 0))

	if class_mini_label != null:
		class_mini_label.text = GameState.get_class_name_ptbr(cid)
	lv_label.text = "%03d" % lv
	char_name_label.text = cname
	if chat_nick_prefix != null:
		chat_nick_prefix.text = "%s :" % cname
	if channel_code_label != null:
		var ch_txt := GameState.selected_channel_label.strip_edges()
		if ch_txt.is_empty():
			ch_txt = "CH.A - 01"
		channel_code_label.text = "%s /" % ch_txt
	if area_label != null:
		area_label.text = _format_area_display_name()

	hp_bar.max_value = max_hp
	hp_bar.value = hp
	hp_label.text = "%d / %d" % [hp, max_hp]

	mp_bar.max_value = max_mp
	mp_bar.value = mp
	mp_label.text = "%d / %d" % [mp, max_mp]

	exp_bar.max_value = max_exp
	exp_bar.value = exp_val
	var pct := clampf((float(exp_val) / float(max_exp)) * 100.0, 0.0, 100.0)
	exp_label.text = "%.2f%%" % pct
	exp_label.tooltip_text = "%d / %d EXP (%.2f%%)" % [exp_val, max_exp, pct]

	zed_label.text = "%s Z" % _format_thousands(zed)
	_sync_tutorial_box_visibility()


func _sync_tutorial_box_visibility() -> void:
	if tutorial_box == null:
		return
	var is_done := GameState.tutorial_completed or GameState.tutorial_step > 7
	if is_done and GameState.current_map_id >= 302:
		tutorial_box.visible = false
	else:
		tutorial_box.visible = true


func _format_thousands(value: int) -> String:
	var s := str(absi(value))
	var out := ""
	var count := 0
	for i in range(s.length() - 1, -1, -1):
		if count > 0 and count % 3 == 0:
			out = "," + out
		out = s[i] + out
		count += 1
	return out


func _on_tutorial_updated(step: int, text_ptbr: String, completed: bool) -> void:
	var is_done := completed or step > 7
	if is_done and GameState.current_map_id >= 302:
		tutorial_box.visible = false
		return
	tutorial_box.visible = true
	if is_done:
		tutorial_step_label.text = "TUTORIAL CONCLUÍDO"
		tutorial_text_label.text = "Guia inicial completo! Fale com Mooke e Eddie ou avance para o Campo II."
	else:
		var display_text := text_ptbr if not text_ptbr.is_empty() else GameState.get_tutorial_text(step)
		var one_line := display_text.replace("\n", " ").strip_edges()
		tutorial_step_label.text = "PASSO %d/7" % clampi(step, 1, 7)
		tutorial_text_label.text = one_line
		tutorial_text_label.tooltip_text = display_text


func _refresh_quest_tracker() -> void:
	for child in quest_list_box.get_children():
		child.queue_free()

	var active_count := 0
	if GameState.quests_state.is_empty():
		var empty_lbl := Label.new()
		empty_lbl.text = "Nenhuma missão ativa.\nFale com Mooke ou Eddie."
		empty_lbl.add_theme_font_size_override("font_size", 10)
		empty_lbl.add_theme_color_override("font_color", Color(0.84, 0.88, 0.94))
		empty_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		quest_list_box.add_child(empty_lbl)
	else:
		var ids := GameState.quests_state.keys()
		ids.sort()
		for qid in ids:
			var q: Dictionary = GameState.quests_state[qid]
			var status := str(q.get("status", "active"))
			var qname := str(q.get("name", "Missão #%d" % int(qid)))
			var prog := int(q.get("progress", 0))
			var req := int(q.get("required", 1))
			var lbl := Label.new()
			lbl.add_theme_font_size_override("font_size", 10)
			lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
			if status == "completed":
				lbl.text = "✓ %s (Concluída)" % qname
				lbl.add_theme_color_override("font_color", Color(0.52549, 0.937255, 0.67451))
			else:
				active_count += 1
				lbl.text = "• %s (%d/%d)" % [qname, prog, req]
				lbl.add_theme_color_override("font_color", Color(1.0, 0.909804, 0.447059))
			quest_list_box.add_child(lbl)

	if minimap_widget != null and minimap_widget.has_method("set_active_quest_count"):
		minimap_widget.set_active_quest_count(active_count)
	if not _quest_tracker_user_toggled and GameState.current_map_id < 302:
		quest_tracker_panel.visible = active_count > 0


# ==============================================================================
# Chat Clássico Translúcido (Abas coloridas + Recolhível)
# ==============================================================================

func _set_chat_filter(filter_key: String) -> void:
	if _chat_filter == filter_key:
		return
	AudioManager.play_sfx("ui_click")
	_chat_filter = filter_key
	_update_chat_tab_visuals()
	_rebuild_chat_log()


func _toggle_chat_collapsed() -> void:
	AudioManager.play_sfx("ui_click")
	_chat_collapsed = not _chat_collapsed
	if chat_body_bg != null:
		chat_body_bg.visible = not _chat_collapsed
	if _chat_collapsed:
		chat_panel.offset_top = 100.0
		chat_panel.offset_bottom = 146.0
		if chat_input_bg != null:
			chat_input_bg.offset_top = 22.0
			chat_input_bg.offset_bottom = 44.0
		chat_collapse_btn.text = "+"
	else:
		chat_panel.offset_top = 4.0
		chat_panel.offset_bottom = 146.0
		if chat_input_bg != null:
			chat_input_bg.offset_top = 120.0
			chat_input_bg.offset_bottom = 142.0
		chat_collapse_btn.text = "-"


func _update_chat_tab_visuals() -> void:
	var tabs := {
		CHAT_FILTER_ALL: chat_tab_general,
		CHAT_FILTER_NORMAL: chat_tab_normal,
		CHAT_FILTER_WHISPER: chat_tab_whisper,
		CHAT_FILTER_GUILD: chat_tab_guild,
		CHAT_FILTER_PARTY: chat_tab_party,
		CHAT_FILTER_SYSTEM: chat_tab_system,
	}
	for key in tabs:
		var btn: Button = tabs[key]
		if btn == null:
			continue
		var active: bool = (_chat_filter == str(key))
		var style := _tab_active_style if active else _tab_inactive_style
		btn.add_theme_stylebox_override("normal", style)
		btn.add_theme_stylebox_override("hover", _tab_active_style)
		btn.add_theme_stylebox_override("pressed", _tab_active_style)
		btn.add_theme_stylebox_override("focus", style)


func _entry_matches_filter(entry: Dictionary) -> bool:
	if _chat_filter == CHAT_FILTER_ALL:
		return true
	var ch := str(entry.get("channel", CHAT_FILTER_NORMAL))
	if _chat_filter == CHAT_FILTER_SYSTEM:
		return bool(entry.get("is_system", false)) or ch == CHAT_FILTER_SYSTEM
	return ch == _chat_filter


func _push_chat_entry(bbcode_line: String, is_system: bool, channel: String = "") -> void:
	var resolved_ch := channel if not channel.is_empty() else (CHAT_FILTER_SYSTEM if is_system else CHAT_FILTER_NORMAL)
	var entry := {"bbcode": bbcode_line, "is_system": is_system, "channel": resolved_ch}
	_chat_entries.append(entry)
	if _chat_entries.size() > 120:
		_chat_entries.pop_front()
	if _entry_matches_filter(entry):
		chat_log.append_text("%s\n" % bbcode_line)


func _rebuild_chat_log() -> void:
	chat_log.clear()
	for entry in _chat_entries:
		if _entry_matches_filter(entry):
			chat_log.append_text("%s\n" % str(entry.get("bbcode", "")))


func _on_chat_send() -> void:
	var raw := chat_input.text.strip_edges()
	chat_input.text = ""
	chat_input.release_focus()
	if raw.is_empty():
		return
	AudioManager.play_sfx("ui_click")
	# NetworkClient.send_chat garante o separador obrigatório "<Nick> : "
	NetworkClient.send_chat(raw)


func _on_chat_appended(line: String) -> void:
	var ch := CHAT_FILTER_NORMAL
	var color := "#F6F2D4"
	if line.begins_with("[Sussurro]") or line.begins_with("/w "):
		ch = CHAT_FILTER_WHISPER
		color = "#FBCFE8"
	elif line.begins_with("[Guilda]"):
		ch = CHAT_FILTER_GUILD
		color = "#86EFAC"
	elif line.begins_with("[Grupo]"):
		ch = CHAT_FILTER_PARTY
		color = "#93C5FD"
	_push_chat_entry("[color=%s]%s[/color]" % [color, line], false, ch)


func _on_notice_appended(level: String, message: String) -> void:
	var color_hex := "#7DD3FC"
	if level == "warn":
		color_hex = "#FBBF24"
	elif level == "gm":
		color_hex = "#C084FC"
	_push_chat_entry("[color=%s][Aviso] %s[/color]" % [color_hex, message], true, CHAT_FILTER_SYSTEM)


func _on_player_exp(payload: Dictionary) -> void:
	var gained := int(payload.get("gained", 0))
	if gained > 0:
		_push_chat_entry("[color=#F59E0B]Pontos de experiência %d obtidos[/color]" % gained, true, CHAT_FILTER_SYSTEM)
	if bool(payload.get("leveled_up", false)):
		var new_lv := int(payload.get("level", 1))
		AudioManager.play_sfx("level_up")
		show_level_up_banner(new_lv)
		_push_chat_entry("[color=#FDE047]★ Você subiu para o nível %d! (+5 Atributos / +2 PH)[/color]" % new_lv, true, CHAT_FILTER_SYSTEM)


# ==============================================================================
# Modal de Diálogo NPC, Missões & Warper Wapi
# ==============================================================================

func _close_npc_modal() -> void:
	if npc_modal.visible:
		npc_modal.visible = false
		AudioManager.play_sfx("ui_popup_close")


func _style_quest_offer_button(btn: Button, selected: bool) -> void:
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 11)
	btn.add_theme_color_override("font_color", Color(0.227451, 0.0862745, 0.0235294, 1.0))
	btn.add_theme_color_override("font_hover_color", Color(0.18, 0.05, 0.01, 1.0))
	btn.add_theme_color_override("font_pressed_color", Color(0.14, 0.04, 0.0, 1.0))
	btn.add_theme_constant_override("outline_size", 0)
	btn.add_theme_stylebox_override("normal", _quest_btn_selected_style if selected else _quest_btn_normal_style)
	btn.add_theme_stylebox_override("hover", _quest_btn_selected_style if selected else _quest_btn_hover_style)
	btn.add_theme_stylebox_override("pressed", _quest_btn_selected_style)
	btn.add_theme_stylebox_override("focus", _quest_btn_selected_style if selected else _quest_btn_hover_style)


func _fit_npc_portrait(npc_id: int, tex: Texture2D, portrait_path: String = "") -> void:
	npc_portrait.texture = tex
	npc_portrait.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	if tex == null:
		return

	var frame_size := portrait_frame_clip.size
	if frame_size.x <= 1.0 or frame_size.y <= 1.0:
		frame_size = Vector2(140.0, 217.0)

	var tex_size := tex.get_size()
	if tex_size.x <= 0.0 or tex_size.y <= 0.0:
		return

	var aspect := tex_size.x / tex_size.y
	var lower_path := portrait_path.to_lower()
	var is_mooke := (npc_id == 16) or lower_path.contains("mooke")
	var is_eddie := (npc_id == 17) or lower_path.contains("eddie")

	npc_portrait.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	npc_portrait.stretch_mode = TextureRect.STRETCH_SCALE

	if is_mooke:
		var target_h := frame_size.y * 1.05
		var target_w := target_h * aspect
		npc_portrait.position = Vector2(-15.0, 2.0)
		npc_portrait.size = Vector2(target_w, target_h)
	elif is_eddie:
		var target_h := frame_size.y * 1.12
		var target_w := target_h * aspect
		npc_portrait.position = Vector2(-6.0, 2.0)
		npc_portrait.size = Vector2(target_w, target_h)
	else:
		var scale_cover := maxf(frame_size.x / tex_size.x, frame_size.y / tex_size.y)
		var target_w := tex_size.x * scale_cover
		var target_h := tex_size.y * scale_cover
		var pos_x := (frame_size.x - target_w) * 0.5
		var pos_y := frame_size.y - target_h
		npc_portrait.position = Vector2(pos_x, pos_y)
		npc_portrait.size = Vector2(target_w, target_h)


func _on_npc_dialog(payload: Dictionary) -> void:
	var was_open := npc_modal.visible
	_current_npc_dialog = payload
	_selected_quest_offer = {}
	_quest_offer_buttons.clear()
	_warper_route_buttons.clear()

	var npc_id := int(payload.get("npc_id", 0))
	var quests_check: Array = payload.get("quests", [])
	var warper_routes_check: Variant = payload.get("warper_routes", [])
	var has_warper_routes := (warper_routes_check is Array and not (warper_routes_check as Array).is_empty())
	var shop_def := GameState.get_shop_for_npc(npc_id)
	if not shop_def.is_empty() and quests_check.is_empty() and not has_warper_routes and _shop_window != null:
		open_shop_for_npc(npc_id)
		return
	if _open_shop_btn != null:
		_open_shop_btn.visible = not shop_def.is_empty()
	var npc_name := str(payload.get("npc_name", "NPC"))
	var portrait_path := str(payload.get("portrait", ""))
	var resolved_tex: Texture2D = null
	var resolved_path := portrait_path
	if not portrait_path.is_empty() and ResourceLoader.exists(portrait_path):
		resolved_tex = load(portrait_path) as Texture2D
	else:
		var def := GameState.get_npc_def(npc_id)
		var fallback := str(def.get("portrait", ""))
		if not fallback.is_empty() and ResourceLoader.exists(fallback):
			resolved_tex = load(fallback) as Texture2D
			resolved_path = fallback
	_fit_npc_portrait(npc_id, resolved_tex, resolved_path)

	npc_name_label.text = npc_name
	var lines: Array = payload.get("lines", [])
	var greeting := str(payload.get("greeting", ""))
	var body_lines: PackedStringArray = []
	if not greeting.is_empty():
		body_lines.append(greeting)
	for l in lines:
		body_lines.append(str(l))
	npc_dialog_label.text = "\n".join(body_lines)

	for child in npc_quest_buttons.get_children():
		child.queue_free()

	# Rotas de Teleporte (Warper Wapi 442 e demais transportadores v1.2.1)
	var warper_routes: Array = warper_routes_check if warper_routes_check is Array else []
	if not warper_routes.is_empty():
		var player_lv := int(GameState.self_player.get("level", 1))
		var player_zed := int(GameState.self_player.get("zed", 0))
		for r_var in warper_routes:
			if not (r_var is Dictionary):
				continue
			var r_dict: Dictionary = r_var
			var r_idx := int(r_dict.get("route_index", 0))
			var dest_name := str(r_dict.get("dest_map_name", "Mapa %d" % int(r_dict.get("dest_map_id", 0))))
			var cost_zed := int(r_dict.get("cost_zed", 0))
			var req_lv := int(r_dict.get("required_level", 0))
			var wbtn := Button.new()
			wbtn.focus_mode = Control.FOCUS_NONE
			wbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
			wbtn.alignment = HORIZONTAL_ALIGNMENT_LEFT
			if req_lv > 0:
				wbtn.text = "✦ %s · Nv.%d · %s Zed" % [dest_name, req_lv, _format_thousands(cost_zed)]
			else:
				wbtn.text = "✦ %s · %s Zed" % [dest_name, _format_thousands(cost_zed)]
			_style_quest_offer_button(wbtn, false)
			var can_afford := (player_lv >= req_lv and player_zed >= cost_zed)
			if not can_afford:
				wbtn.modulate = Color(0.85, 0.78, 0.78, 0.92)
			var cap_npc_id := npc_id
			var cap_route_idx := r_idx
			var cap_req_lv := req_lv
			var cap_cost := cost_zed
			var cap_dest := dest_name
			wbtn.pressed.connect(func() -> void:
				var cur_lv := int(GameState.self_player.get("level", 1))
				var cur_zed := int(GameState.self_player.get("zed", 0))
				if cur_lv < cap_req_lv:
					AudioManager.play_sfx("ui_click")
					GameState.append_notice("warn", "Nível insuficiente para viajar até %s (requer Nv.%d)." % [cap_dest, cap_req_lv])
					return
				if cur_zed < cap_cost:
					AudioManager.play_sfx("ui_click")
					GameState.append_notice("warn", "Zed insuficiente para viajar até %s (custo: %s Zed)." % [cap_dest, _format_thousands(cap_cost)])
					return
				AudioManager.play_sfx("portal")
				NetworkClient.send_warper_use(cap_npc_id, cap_route_idx)
				_close_npc_modal()
			)
			npc_quest_buttons.add_child(wbtn)
			_warper_route_buttons.append(wbtn)

	var quests: Array = payload.get("quests", [])
	for idx in range(quests.size()):
		var q: Variant = quests[idx]
		if not (q is Dictionary):
			continue
		var btn := Button.new()
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var qname := str(q.get("name", "Missão"))
		var status := str(q.get("status", "available"))
		var prefix := "[!] " if bool(q.get("can_accept", false)) else ("[?] " if bool(q.get("can_complete", false)) else "[•] ")
		if status == "completed":
			prefix = "[✓] "
		btn.text = "%s%s" % [prefix, qname]
		btn.alignment = HORIZONTAL_ALIGNMENT_LEFT
		_style_quest_offer_button(btn, false)
		var captured_q: Dictionary = q
		var captured_btn := btn
		btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_select_quest_offer(captured_q, captured_btn)
		)
		npc_quest_buttons.add_child(btn)
		_quest_offer_buttons.append(btn)

	if not quests.is_empty() and quests[0] is Dictionary:
		var first_btn: Button = _quest_offer_buttons[0] if not _quest_offer_buttons.is_empty() else null
		_select_quest_offer(quests[0], first_btn)
	elif not warper_routes.is_empty():
		npc_quest_detail.text = "Escolha um destino acima para se teleportar."
		accept_quest_button.visible = false
		complete_quest_button.visible = false
	else:
		npc_quest_detail.text = "Sem missões disponíveis no momento."
		accept_quest_button.visible = false
		complete_quest_button.visible = false

	npc_modal.visible = true
	if not was_open:
		AudioManager.play_sfx("ui_popup_open")


func _select_quest_offer(offer: Dictionary, active_btn: Button = null) -> void:
	_selected_quest_offer = offer
	for b in _quest_offer_buttons:
		if is_instance_valid(b):
			_style_quest_offer_button(b, b == active_btn)

	var qname := str(offer.get("name", ""))
	var summary := str(offer.get("summary", ""))
	var dialog_arr: Array = offer.get("dialog", [])
	var prog := int(offer.get("progress", 0))
	var req := int(offer.get("required", 1))
	var status := str(offer.get("status", "available"))

	var parts: PackedStringArray = ["%s (%d/%d)" % [qname, prog, req]]
	if not summary.is_empty():
		parts.append(summary)
	for d in dialog_arr:
		parts.append("“%s”" % str(d))
	if status == "completed":
		parts.append("(Missão já concluída)")
	npc_quest_detail.text = "\n".join(parts)

	accept_quest_button.visible = bool(offer.get("can_accept", false))
	complete_quest_button.visible = bool(offer.get("can_complete", false))


func _on_accept_quest_pressed() -> void:
	if _selected_quest_offer.is_empty():
		return
	var qid := int(_selected_quest_offer.get("quest_id", 0))
	var npc_id := int(_current_npc_dialog.get("npc_id", 0))
	if qid > 0:
		AudioManager.play_sfx("quest_accept")
		NetworkClient.send_quest_accept(qid, npc_id)
		NetworkClient.send_npc_talk(npc_id, int(_current_npc_dialog.get("object_id", 0)))
	else:
		AudioManager.play_sfx("ui_click")


func _on_complete_quest_pressed() -> void:
	if _selected_quest_offer.is_empty():
		return
	AudioManager.play_sfx("ui_popup_close")
	var qid := int(_selected_quest_offer.get("quest_id", 0))
	var npc_id := int(_current_npc_dialog.get("npc_id", 0))
	if qid > 0:
		NetworkClient.send_quest_complete(qid, npc_id)
		npc_modal.visible = false


func _on_quest_state(payload: Dictionary) -> void:
	var status := str(payload.get("status", ""))
	var qname := str(payload.get("name", "Missão"))
	if status == "completed":
		AudioManager.play_sfx("quest_complete")
		show_quest_complete_banner(qname)


func _on_disconnect_pressed() -> void:
	AudioManager.play_sfx("ui_click")
	NetworkClient.disconnect_from_server()
	GameState.reset_session()
	SceneRouter.go_to("login")

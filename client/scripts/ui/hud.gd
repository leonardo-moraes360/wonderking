extends CanvasLayer

## HUD Clássico 2× HD fiel ao Wonder King Online (PT-BR, estritamente anti-P2W):
## - Topo esquerdo compacto (<= 64px): esfera LV + placa metálica PV/PM/Zed + barra de buffs
## - Topo central: ticker fino de 1 linha (tutorial 300-301) + barra de HP do monstro alvo
## - Topo direito: MinimapWidget ao vivo + Diário de Missões recolhível [Q]
## - Rodapé inferior: barra de EXP 6px + dock metálico prateado 32px (ZERO Cash/Gift Box)
## - Canto inferior esquerdo: chat translúcido com abas coloridas + botão recolher
## - Canto inferior direito: quickslots 2x6 (A/S/D/F persistidos v1.2.1 + E/R + Z/X/C/V/I/K)

signal quickslot_triggered(slot_key: String)
signal world_vfx_requested(kind: String, text: String)

const FONT_UI_REG: Font = preload("res://assets/fonts/ui/NotoSans-Regular.ttf")
const FONT_UI_BOLD: Font = preload("res://assets/fonts/ui/NotoSans-Bold.ttf")
const FONT_UI_DISPLAY: Font = preload("res://assets/fonts/ui/NotoSansDisplay-Bold.ttf")
const ICON_SOUND_ON: Texture2D = preload("res://assets/ui/hud/classic/icon_sound_on.png")
const ICON_SOUND_OFF: Texture2D = preload("res://assets/ui/hud/classic/icon_sound_off.png")
const TEX_CHAT_TAB_ACTIVE: Texture2D = preload("res://assets/ui/hud/classic/hud_chat_tab_active.png")
const TEX_CHAT_TAB_INACTIVE: Texture2D = preload("res://assets/ui/hud/classic/hud_chat_tab_inactive.png")
const TEX_HK_SLOT: Texture2D = preload("res://assets/ui/hud/classic/hud_hotkey_slot_normal.png")
const TEX_HK_SLOT_HOVER: Texture2D = preload("res://assets/ui/hud/classic/hud_hotkey_slot_hover.png")
const TEX_KEYCAP_LEFT: Texture2D = preload("res://assets/ui/tutorial/keycap_left.png")
const TEX_KEYCAP_RIGHT: Texture2D = preload("res://assets/ui/tutorial/keycap_right.png")
const TEX_KEYCAP_UP: Texture2D = preload("res://assets/ui/tutorial/keycap_up.png")
const TEX_KEYCAP_DOWN: Texture2D = preload("res://assets/ui/tutorial/keycap_down.png")
const TEX_KEYCAP_E: Texture2D = preload("res://assets/ui/tutorial/keycap_e.png")
const TEX_KEYCAP_K: Texture2D = preload("res://assets/ui/tutorial/keycap_k.png")
const TEX_KEYCAP_I: Texture2D = preload("res://assets/ui/tutorial/keycap_i.png")
const TEX_ARROW_DOWN: Texture2D = preload("res://assets/ui/tutorial/arrow_dock_down.png")
const TEX_MOUSE_RIGHT: Texture2D = preload("res://assets/ui/tutorial/mouse_right_click.png")
const ICON_ITEM_DOCK: Texture2D = preload("res://assets/ui/hud/classic/icon_item.png")

const SHOP_WINDOW_SCENE := preload("res://scenes/ui/ShopWindow.tscn")
const INVENTORY_WINDOW_SCENE := preload("res://scenes/ui/InventoryWindow.tscn")
const CHARACTER_INFO_WINDOW_SCENE := preload("res://scenes/ui/CharacterInfoWindow.tscn")
const SKILL_WINDOW_SCENE := preload("res://scenes/ui/SkillWindow.tscn")
const MONSTERBOOK_WINDOW_SCENE := preload("res://scenes/ui/MonsterBookWindow.tscn")
const HELP_WINDOW_SCENE := preload("res://scenes/ui/HelpWindow.tscn")
const QUEST_WINDOW_SCENE := preload("res://scenes/ui/QuestWindow.tscn")
const WORLD_MAP_WINDOW_SCENE := preload("res://scenes/ui/WorldMapWindow.tscn")
const WARPER_WINDOW_SCENE := preload("res://scenes/ui/WarperWindow.tscn")
const SYSTEM_MENU_WINDOW_SCENE := preload("res://scenes/ui/SystemMenuWindow.tscn")
const WAREHOUSE_WINDOW_SCENE := preload("res://scenes/ui/WarehouseWindow.tscn")


class _QuickslotCastRing extends Control:
	var progress: float = 0.0

	func _init() -> void:
		mouse_filter = Control.MOUSE_FILTER_IGNORE
		z_index = 15

	func _draw() -> void:
		var c := size * 0.5
		var r := lerpf(13.0, 23.0, progress)
		var alpha := clampf(1.0 - progress, 0.0, 1.0)
		var col_outer := Color(1.0, 0.88, 0.36, alpha * 0.95)
		var col_inner := Color(1.0, 1.0, 1.0, alpha)
		draw_arc(c, r, 0.0, TAU, 28, col_outer, 3.2, true)
		draw_arc(c, r - 2.0, 0.0, TAU, 28, col_inner, 1.6, true)
		for i in range(8):
			var ang := float(i) * (TAU / 8.0) + progress * 0.65
			var p1 := c + Vector2(cos(ang), sin(ang)) * (r - 4.0)
			var p2 := c + Vector2(cos(ang), sin(ang)) * (r + 5.5)
			draw_line(p1, p2, col_inner, 1.6, true)

const ALL_QUICKSLOT_KEYS: Array[String] = ["A", "S", "D", "F", "Z", "X", "C", "V", "1", "2", "3", "4", "5", "6", "7", "8"]
const ROW1_QUICKSLOT_KEYS: Array[String] = ["A", "S", "D", "F", "Z", "X", "C", "V"]
const ROW2_QUICKSLOT_KEYS: Array[String] = ["1", "2", "3", "4", "5", "6", "7", "8"]

const DOCK_INK_ON := Color(0.12, 0.14, 0.19, 1.0)
const DOCK_INK_MUTED := Color(0.42, 0.45, 0.52, 0.92)

const CHAT_FILTER_ALL := "all"
const CHAT_FILTER_NORMAL := "normal"
const CHAT_FILTER_WHISPER := "whisper"
const CHAT_FILTER_GUILD := "guild"
const CHAT_FILTER_PARTY := "party"
const CHAT_FILTER_SYSTEM := "system"

const TARGET_BAR_TIMEOUT_SEC := 4.0
const MISSION_MAP_IDS := {
	10: true, 11: true, 16: true, 17: true, 27: true,
	41: true, 45: true, 46: true, 47: true,
	141: true, 148: true, 149: true,
	180: true, 181: true, 182: true, 183: true,
}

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
@onready var quest_scroll: ScrollContainer = %QuestScroll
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
var _is_mission_map_active: bool = false

var _tab_active_style: StyleBox = null
var _tab_inactive_style: StyleBox = null
var _quest_tracker_tab: String = "mine"
var _hotkey_page: int = 0
var _quest_btn_normal_style: StyleBoxFlat = null
var _quest_btn_hover_style: StyleBoxFlat = null
var _quest_btn_selected_style: StyleBoxFlat = null

var _shop_window: Control = null
var _inventory_window: Control = null
var _character_info_window: Control = null
var _skill_window: Control = null
var _monsterbook_window: Control = null
var _help_window: Control = null
var _quest_window: Control = null
var _world_map_window: Control = null
var _warper_window: Control = null
var _system_menu_window: Control = null
var _warehouse_window: Control = null
var _announcement_toast_label: Label = null
var _announcement_toast_tween: Tween = null
var _last_announcement_text: String = ""
var _last_announcement_msec: int = 0
var _quest_progress_toast_label: Label = null
var _quest_progress_toast_tween: Tween = null
var _last_quest_progress_snapshot: Dictionary = {} # quest_id -> {progress: int, objectives: Dictionary}
var _cooking_modal: PanelContainer = null
var _cooking_list_box: VBoxContainer = null
var _timed_quest_deadlines_ms: Dictionary = {} # quest_id -> Time.get_ticks_msec() deadline
var _timed_quest_labels: Dictionary = {}       # quest_id -> Label
var _timed_quest_expired_sent: Dictionary = {} # quest_id -> true
var _timed_quest_tick_accum: float = 0.0
var _open_shop_btn: Button = null
var _npc_shop_tile_btn: Button = null
var _npc_reward_zed_lbl: Label = null
var _npc_reward_exp_lbl: Label = null
var _npc_reward_sp_lbl: Label = null
var _npc_reward_items_row: HBoxContainer = null
var _npc_quest_slots_box: VBoxContainer = null
var _npc_action_placeholder: Panel = null
var _npc_choice_panel: PanelContainer = null
var _npc_choice_slots_box: HBoxContainer = null
var _npc_choice_slot_panels: Array[PanelContainer] = []
var _current_choice_rewards: Array = []
var _selected_reward_index: int = 0
var _npc_state_banner_lbl: Label = null
var _npc_state_sub_lbl: Label = null

var _map_entry_title_label: Label = null
var _map_entry_tween: Tween = null
var _dock_click_bubbles: Dictionary = {} # "skills" / "quest" -> {root: Control, btn: Control}
var _quest_click_callout_pending: bool = false

var _quickslot_overlays: Dictionary = {} # slot_key ("A".."V", "1".."8") -> {icon, count, cd_mask}
var _extended_quickslots: Dictionary = {} # slot_key ("Z","X","C","V","1".."8") -> binding Dictionary
var _quickslot_row2_panel: Control = null
var _quickslot_expand_btn: Button = null
var _quickslot_expanded: bool = false

var _tutorial_directive_box: PanelContainer = null
var _tutorial_directive_row: HBoxContainer = null
var _dock_pointers_root: Control = null
var _dock_pointer_nodes: Dictionary = {} # "E"/"K"/"I" -> {root: Control, arrow: TextureRect, base_y: float}
var _dock_pointer_time: float = 0.0
var _lv2_opened_char: bool = false
var _lv2_opened_skill: bool = false
var _lv2_opened_item: bool = false
var _lv2_used_item_hint_shown: bool = false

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
		ic_msg.pressed.connect(_open_chat_input)
	var ic_log := get_node_or_null("Root/BottomHud/ChatPanel/ChatHeaderRow/ChatIconLog") as BaseButton
	if ic_log != null:
		ic_log.pressed.connect(_toggle_chat_collapsed)
	var ic_info := get_node_or_null("Root/BottomHud/ChatPanel/ChatHeaderRow/ChatIconInfo") as BaseButton
	if ic_info != null:
		ic_info.pressed.connect(func() -> void: _set_chat_filter(CHAT_FILTER_SYSTEM))
	chat_send_button.pressed.connect(_on_chat_send)
	chat_input.text_submitted.connect(func(_t: String) -> void: _on_chat_send())
	if chat_input_bg != null:
		chat_input_bg.visible = false

	top_btn_help.pressed.connect(_on_top_help_pressed)
	top_btn_settings.pressed.connect(_on_sound_toggle_pressed)
	top_btn_minimize.tooltip_text = "Mapa Mundi [W]"
	top_btn_minimize.pressed.connect(toggle_world_map_window)
	top_btn_close.pressed.connect(_on_disconnect_pressed)

	tracker_tab_mine.pressed.connect(func() -> void: _set_quest_tracker_tab("mine"))
	tracker_tab_new.pressed.connect(func() -> void: _set_quest_tracker_tab("new"))

	hotkey_up_btn.pressed.connect(_toggle_quickslot_row2)
	hotkey_down_btn.pressed.connect(_toggle_quickslot_row2)
	hotkey_swap_btn.pressed.connect(func() -> void: _cycle_hotkey_page(1))

	character_dock_button.pressed.connect(func() -> void: toggle_character_info_window())
	skills_dock_button.pressed.connect(func() -> void: toggle_skill_window())
	quest_dock_button.pressed.connect(func() -> void: toggle_quest_window())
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
	_mount_exp_bar_10_segments()
	_mount_tutorial_directive_box()
	_mount_map_entry_title_overlay()
	_mount_announcement_toast()
	_mount_quest_progress_toast()
	_mount_quest_tracker_scrollbar_buttons()
	_mount_dock_pointers()
	_mount_dock_click_bubbles()
	_upgrade_npc_modal_classic_layout()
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
	GameState.skills_updated.connect(_refresh_dock_pointers_visibility)
	GameState.stats_updated.connect(_refresh_dock_pointers_visibility)
	GameState.quickslots_updated.connect(_refresh_quickslots_ui)
	GameState.buffs_updated.connect(_on_buffs_updated)
	GameState.death_state_changed.connect(_on_death_state_changed)

	NetworkClient.npc_dialog.connect(_on_npc_dialog)
	NetworkClient.quest_state.connect(_on_quest_state)
	NetworkClient.player_exp.connect(_on_player_exp)
	NetworkClient.drop_pickup.connect(_on_drop_pickup_chat)
	NetworkClient.player_death.connect(_on_player_death)
	NetworkClient.player_revived.connect(_on_player_revived)
	NetworkClient.monsterbook_state.connect(_on_hud_monsterbook_state)

	_update_chat_tab_visuals()
	_refresh_status()
	_seed_quest_progress_snapshot()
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
	if GameState.skills_updated.is_connected(_refresh_dock_pointers_visibility):
		GameState.skills_updated.disconnect(_refresh_dock_pointers_visibility)
	if GameState.stats_updated.is_connected(_refresh_dock_pointers_visibility):
		GameState.stats_updated.disconnect(_refresh_dock_pointers_visibility)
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
	if NetworkClient.drop_pickup.is_connected(_on_drop_pickup_chat):
		NetworkClient.drop_pickup.disconnect(_on_drop_pickup_chat)
	if NetworkClient.player_death.is_connected(_on_player_death):
		NetworkClient.player_death.disconnect(_on_player_death)
	if NetworkClient.player_revived.is_connected(_on_player_revived):
		NetworkClient.player_revived.disconnect(_on_player_revived)
	if NetworkClient.monsterbook_state.is_connected(_on_hud_monsterbook_state):
		NetworkClient.monsterbook_state.disconnect(_on_hud_monsterbook_state)


func _unhandled_input(event: InputEvent) -> void:
	if event is InputEventKey and event.pressed and not event.echo:
		if event.keycode == KEY_ESCAPE:
			if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
				_shop_window.close_window()
				get_viewport().set_input_as_handled()
			elif _warehouse_window != null and _warehouse_window.has_method("is_open") and _warehouse_window.is_open():
				_warehouse_window.close_window()
				get_viewport().set_input_as_handled()
			elif _warper_window != null and _warper_window.has_method("is_open") and _warper_window.is_open():
				_warper_window.close_window()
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
			elif _character_info_window != null and _character_info_window.has_method("is_open") and _character_info_window.is_open():
				_character_info_window.close_window()
				get_viewport().set_input_as_handled()
			elif _help_window != null and _help_window.has_method("is_open") and _help_window.is_open():
				_help_window.close_window()
				get_viewport().set_input_as_handled()
			elif _quest_window != null and _quest_window.has_method("is_open") and _quest_window.is_open():
				_quest_window.close_window()
				get_viewport().set_input_as_handled()
			elif _world_map_window != null and _world_map_window.has_method("is_open") and _world_map_window.is_open():
				_world_map_window.close_window()
				get_viewport().set_input_as_handled()
			elif _cooking_modal != null and _cooking_modal.visible:
				_close_cooking_modal()
				get_viewport().set_input_as_handled()
			elif _system_menu_window != null and _system_menu_window.has_method("is_open") and _system_menu_window.is_open():
				_system_menu_window.close_window()
				get_viewport().set_input_as_handled()
			elif is_chat_focused():
				unfocus_chat()
				get_viewport().set_input_as_handled()
			else:
				_toggle_system_menu_popover()
				get_viewport().set_input_as_handled()
			return

		if is_chat_focused():
			return

		if event.keycode == KEY_ENTER or event.keycode == KEY_KP_ENTER:
			if not is_modal_open():
				_open_chat_input()
				get_viewport().set_input_as_handled()
			return

		match event.keycode:
			KEY_I:
				toggle_inventory_window()
				get_viewport().set_input_as_handled()
			KEY_E:
				toggle_character_info_window()
				get_viewport().set_input_as_handled()
			KEY_C:
				if not get_quickslot_binding("C").is_empty():
					_trigger_bound_quickslot("C")
					get_viewport().set_input_as_handled()
				else:
					toggle_character_info_window()
					get_viewport().set_input_as_handled()
			KEY_K:
				toggle_skill_window()
				get_viewport().set_input_as_handled()
			KEY_B:
				toggle_monsterbook_window()
				get_viewport().set_input_as_handled()
			KEY_Q:
				toggle_quest_window()
				get_viewport().set_input_as_handled()
			KEY_W:
				toggle_world_map_window()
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
				_trigger_bound_quickslot("1")
				get_viewport().set_input_as_handled()
			KEY_2:
				_trigger_bound_quickslot("2")
				get_viewport().set_input_as_handled()
			KEY_3:
				_trigger_bound_quickslot("3")
				get_viewport().set_input_as_handled()
			KEY_4:
				_trigger_bound_quickslot("4")
				get_viewport().set_input_as_handled()
			KEY_5:
				_trigger_bound_quickslot("5")
				get_viewport().set_input_as_handled()
			KEY_6:
				_trigger_bound_quickslot("6")
				get_viewport().set_input_as_handled()
			KEY_7:
				_trigger_bound_quickslot("7")
				get_viewport().set_input_as_handled()
			KEY_8:
				_trigger_bound_quickslot("8")
				get_viewport().set_input_as_handled()
			KEY_F:
				_trigger_bound_quickslot("F")
				get_viewport().set_input_as_handled()
			KEY_A:
				if not get_quickslot_binding("A").is_empty():
					_trigger_bound_quickslot("A")
					get_viewport().set_input_as_handled()
			KEY_S:
				if not get_quickslot_binding("S").is_empty():
					_trigger_bound_quickslot("S")
					get_viewport().set_input_as_handled()
			KEY_D:
				if not get_quickslot_binding("D").is_empty():
					_trigger_bound_quickslot("D")
					get_viewport().set_input_as_handled()
			KEY_Z:
				if not get_quickslot_binding("Z").is_empty():
					_trigger_bound_quickslot("Z")
					get_viewport().set_input_as_handled()
			KEY_X:
				if not get_quickslot_binding("X").is_empty():
					_trigger_bound_quickslot("X")
					get_viewport().set_input_as_handled()
			KEY_V:
				if not get_quickslot_binding("V").is_empty():
					_trigger_bound_quickslot("V")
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
	_animate_dock_pointers(delta)
	_tick_timed_quest_countdowns(delta)


# ==============================================================================
# Minimapa Clássico & Barra de Alvo (Monstro)
# ==============================================================================

func setup_minimap(map_id: int, _map_name: String, channel_label: String, map_data: Dictionary) -> void:
	_is_mission_map_active = bool(map_data.get("is_mission_map", false)) or MISSION_MAP_IDS.has(map_id)
	if minimap_widget != null:
		# Paridade 2010 (frame_5781297 / frame_5809804): oculta o minimapa em [Mapa de Missão]
		minimap_widget.visible = not _is_mission_map_active
		if minimap_widget.has_method("setup_map"):
			var display_name := _format_area_display_name(map_id)
			var ch := channel_label if not channel_label.strip_edges().is_empty() else "CH.1"
			minimap_widget.setup_map(map_id, display_name, ch, map_data)
	_sync_quest_tracker_default_visibility(map_id)
	if _is_mission_map_active and quest_tracker_panel != null and not GameState.quests_state.is_empty():
		quest_tracker_panel.visible = true
	_reposition_quest_tracker_below_minimap()
	_refresh_status()
	_refresh_quest_tracker()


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
	var top_y := 34.0 if (_is_mission_map_active or not minimap_widget.visible) else (minimap_widget.offset_bottom + 6.0)
	quest_tracker_panel.offset_top = top_y
	quest_tracker_panel.offset_bottom = top_y + 186.0


func _toggle_system_menu_popover() -> void:
	if system_menu_popover != null:
		system_menu_popover.visible = false
	if _system_menu_window != null and _system_menu_window.has_method("toggle_window"):
		_system_menu_window.toggle_window()
		return
	if system_menu_popover == null:
		return
	AudioManager.play_sfx("ui_click")
	system_menu_popover.visible = not system_menu_popover.visible
	if system_menu_popover.visible:
		system_menu_popover.move_to_front()


func _on_top_help_pressed() -> void:
	toggle_help_window()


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
	if vis:
		_quest_click_callout_pending = false
		_refresh_dock_pointers_visibility()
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


func show_target_mob(oid: int, mob_name: String, mob_level: int, cur_hp: int, max_hp_val: int, hide_level: bool = false) -> void:
	if target_bar == null:
		return
	_target_mob_oid = oid
	var safe_max := maxi(1, max_hp_val)
	var safe_hp := clampi(cur_hp, 0, safe_max)
	var clean_name := mob_name.strip_edges()
	if clean_name.is_empty():
		clean_name = "Monstro"
	if hide_level or mob_level <= 0:
		target_name_label.text = "Nv.??  %s" % clean_name
	else:
		target_name_label.text = "Nv.%d  %s" % [mob_level, clean_name]
	target_hp_progress.max_value = safe_max
	target_hp_progress.value = safe_hp
	# Paridade 2010: barra vermelha limpa sem sobreposição numérica HP/MaxHP
	target_hp_label.text = ""
	target_hp_label.visible = false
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


func _open_chat_input() -> void:
	if chat_input_bg != null:
		chat_input_bg.visible = true
	if chat_input != null:
		chat_input.grab_focus()


func unfocus_chat() -> void:
	if chat_input != null and chat_input.has_focus():
		chat_input.release_focus()
	if chat_input_bg != null:
		chat_input_bg.visible = false


func is_modal_open() -> bool:
	if _death_modal != null and _death_modal.visible:
		return true
	if _system_menu_window != null and _system_menu_window.has_method("is_open") and _system_menu_window.is_open():
		return true
	if _warehouse_window != null and _warehouse_window.has_method("is_open") and _warehouse_window.is_open():
		return true
	if _warper_window != null and _warper_window.has_method("is_open") and _warper_window.is_open():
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
	if _warper_window != null and _warper_window.has_method("get_route_buttons"):
		var btns: Array[Button] = _warper_window.get_route_buttons()
		if not btns.is_empty():
			return btns
	return _warper_route_buttons


func get_open_window_keys() -> Array[String]:
	var keys: Array[String] = []
	if _character_info_window != null and _character_info_window.has_method("is_open") and _character_info_window.is_open():
		keys.append("character_info")
	if _inventory_window != null and _inventory_window.has_method("is_open") and _inventory_window.is_open():
		keys.append("inventory")
	if _skill_window != null and _skill_window.has_method("is_open") and _skill_window.is_open():
		keys.append("skills")
	if _monsterbook_window != null and _monsterbook_window.has_method("is_open") and _monsterbook_window.is_open():
		keys.append("monsterbook")
	if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
		keys.append("shop")
	if _help_window != null and _help_window.has_method("is_open") and _help_window.is_open():
		keys.append("help")
	if _quest_window != null and _quest_window.has_method("is_open") and _quest_window.is_open():
		keys.append("quests")
	if _world_map_window != null and _world_map_window.has_method("is_open") and _world_map_window.is_open():
		keys.append("worldmap")
	if _warper_window != null and _warper_window.has_method("is_open") and _warper_window.is_open():
		keys.append("warper")
	if _warehouse_window != null and _warehouse_window.has_method("is_open") and _warehouse_window.is_open():
		keys.append("warehouse")
	if _system_menu_window != null and _system_menu_window.has_method("is_open") and _system_menu_window.is_open():
		keys.append("system_menu")
	if _cooking_modal != null and _cooking_modal.visible:
		keys.append("cooking")
	if npc_modal != null and npc_modal.visible:
		keys.append("npc_dialog")
	if _death_modal != null and _death_modal.visible:
		keys.append("death")
	return keys


func refresh_open_windows() -> void:
	_refresh_status()
	_refresh_quest_tracker()
	_refresh_quickslots_ui()
	if _character_info_window != null and _character_info_window.has_method("refresh_all"):
		_character_info_window.refresh_all()
	if _inventory_window != null and _inventory_window.has_method("refresh_all"):
		_inventory_window.refresh_all()
	if _skill_window != null and _skill_window.has_method("refresh"):
		_skill_window.refresh()
	if _monsterbook_window != null and _monsterbook_window.has_method("refresh_from_state"):
		_monsterbook_window.refresh_from_state()
	if _shop_window != null and _shop_window.has_method("refresh_all"):
		_shop_window.refresh_all()
	if _quest_window != null and _quest_window.has_method("refresh_all"):
		_quest_window.refresh_all()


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
		"help":
			scene_path = "res://scenes/ui/HelpWindow.tscn"
			old_node = _help_window
		"quests":
			scene_path = "res://scenes/ui/QuestWindow.tscn"
			old_node = _quest_window
		"worldmap":
			scene_path = "res://scenes/ui/WorldMapWindow.tscn"
			old_node = _world_map_window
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
		"help":
			fresh.name = "HelpWindow"
			_help_window = fresh
		"quests":
			fresh.name = "QuestWindow"
			_quest_window = fresh
		"worldmap":
			fresh.name = "WorldMapWindow"
			_world_map_window = fresh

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
	if _character_info_window != null and _character_info_window.has_method("is_open") and _character_info_window.is_open():
		return true
	if _inventory_window != null and _inventory_window.has_method("is_open") and _inventory_window.is_open():
		return true
	if _skill_window != null and _skill_window.has_method("is_open") and _skill_window.is_open():
		return true
	if _monsterbook_window != null and _monsterbook_window.has_method("is_open") and _monsterbook_window.is_open():
		return true
	if _help_window != null and _help_window.has_method("is_open") and _help_window.is_open():
		return true
	if _quest_window != null and _quest_window.has_method("is_open") and _quest_window.is_open():
		return true
	if _world_map_window != null and _world_map_window.has_method("is_open") and _world_map_window.is_open():
		return true
	if _cooking_modal != null and _cooking_modal.visible:
		return true
	return false


func toggle_world_map_window() -> void:
	if _world_map_window == null:
		return
	if _world_map_window.has_method("toggle_window"):
		_world_map_window.toggle_window()
	else:
		_world_map_window.visible = not _world_map_window.visible
	if _world_map_window.visible and _world_map_window.get_parent() != null:
		_world_map_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _world_map_window.visible else "ui_popup_close")


func toggle_quest_window() -> void:
	if _quest_window == null:
		return
	if _quest_window.has_method("toggle_window"):
		_quest_window.toggle_window()
	else:
		_quest_window.visible = not _quest_window.visible
	if _quest_window.visible:
		_quest_click_callout_pending = false
		_refresh_dock_pointers_visibility()
		if _quest_window.get_parent() != null:
			_quest_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _quest_window.visible else "ui_popup_close")


func toggle_help_window() -> void:
	if _help_window == null:
		return
	if _help_window.has_method("toggle_window"):
		_help_window.toggle_window()
	else:
		_help_window.visible = not _help_window.visible
	if _help_window.visible and _help_window.get_parent() != null:
		_help_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _help_window.visible else "ui_popup_close")


func toggle_character_info_window() -> void:
	if _character_info_window == null:
		return
	if _character_info_window.has_method("toggle_window"):
		_character_info_window.toggle_window()
	else:
		_character_info_window.visible = not _character_info_window.visible
	if _character_info_window.visible:
		_lv2_opened_char = true
		_refresh_dock_pointers_visibility()
		if _character_info_window.get_parent() != null:
			_character_info_window.move_to_front()
	AudioManager.play_sfx("ui_popup_open" if _character_info_window.visible else "ui_popup_close")


func toggle_inventory_window(tab: String = "") -> void:
	if _inventory_window == null:
		return
	if _inventory_window.has_method("toggle_window"):
		_inventory_window.toggle_window(tab)
	else:
		_inventory_window.visible = not _inventory_window.visible
	if _inventory_window.visible:
		_lv2_opened_item = true
		_refresh_dock_pointers_visibility()
		_refresh_tutorial_directive_box()
		if _inventory_window.get_parent() != null:
			_inventory_window.move_to_front()
	else:
		_refresh_tutorial_directive_box()
	AudioManager.play_sfx("ui_popup_open" if _inventory_window.visible else "ui_popup_close")


func toggle_skill_window() -> void:
	if _skill_window == null:
		return
	if _skill_window.has_method("toggle_window"):
		_skill_window.toggle_window()
	else:
		_skill_window.visible = not _skill_window.visible
	if _skill_window.visible:
		_lv2_opened_skill = true
		_refresh_dock_pointers_visibility()
		if _skill_window.get_parent() != null:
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
		# Paridade 2010 (frame_658393): mantém o retrato do mercador e o diálogo NPC visíveis abaixo da loja!
		_shop_window.open_for_npc(npc_id)
		if _shop_window.get_parent() != null:
			_shop_window.move_to_front()


func _mount_feature_windows() -> void:
	var root_ctrl := get_node_or_null("Root")
	if root_ctrl == null:
		return

	_character_info_window = CHARACTER_INFO_WINDOW_SCENE.instantiate()
	_character_info_window.name = "CharacterInfoWindow"
	root_ctrl.add_child(_character_info_window)
	if _character_info_window.has_method("close_window"):
		_character_info_window.close_window()
	else:
		_character_info_window.visible = false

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

	_help_window = HELP_WINDOW_SCENE.instantiate()
	_help_window.name = "HelpWindow"
	root_ctrl.add_child(_help_window)
	if _help_window.has_method("close_window"):
		_help_window.close_window()
	else:
		_help_window.visible = false

	_quest_window = QUEST_WINDOW_SCENE.instantiate()
	_quest_window.name = "QuestWindow"
	root_ctrl.add_child(_quest_window)
	if _quest_window.has_method("close_window"):
		_quest_window.close_window()
	else:
		_quest_window.visible = false

	_world_map_window = WORLD_MAP_WINDOW_SCENE.instantiate()
	_world_map_window.name = "WorldMapWindow"
	root_ctrl.add_child(_world_map_window)
	if _world_map_window.has_method("close_window"):
		_world_map_window.close_window()
	else:
		_world_map_window.visible = false

	_warper_window = WARPER_WINDOW_SCENE.instantiate()
	_warper_window.name = "WarperWindow"
	root_ctrl.add_child(_warper_window)
	if _warper_window.has_method("close_window"):
		_warper_window.close_window()
	else:
		_warper_window.visible = false

	_warehouse_window = WAREHOUSE_WINDOW_SCENE.instantiate()
	_warehouse_window.name = "WarehouseWindow"
	root_ctrl.add_child(_warehouse_window)
	if _warehouse_window.has_method("close_window"):
		_warehouse_window.close_window()
	else:
		_warehouse_window.visible = false

	_system_menu_window = SYSTEM_MENU_WINDOW_SCENE.instantiate()
	_system_menu_window.name = "SystemMenuWindow"
	root_ctrl.add_child(_system_menu_window)
	if _system_menu_window.has_signal("help_requested"):
		_system_menu_window.help_requested.connect(toggle_help_window)
	if _system_menu_window.has_signal("control_keys_requested"):
		_system_menu_window.control_keys_requested.connect(toggle_help_window)
	if _system_menu_window.has_method("close_window"):
		_system_menu_window.close_window()
	else:
		_system_menu_window.visible = false

	_mount_cooking_modal(root_ctrl)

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


func show_level_up_banner(_new_level: int) -> void:
	# Paridade 2010 (frame_507352): LEVEL UP renderizado em world-space sobre o jogador (sem banner plano HUD)
	if _level_up_banner != null:
		_level_up_banner.visible = false
	world_vfx_requested.emit("level_up", "LEVEL UP")


func _on_quickslot_assign_requested(slot_key: String, binding: Dictionary) -> void:
	assign_quickslot(slot_key, binding)


func assign_quickslot(slot_key: String, binding: Dictionary) -> void:
	var k := slot_key.to_upper()
	if not (k in ALL_QUICKSLOT_KEYS):
		return
	if k in ["A", "S", "D", "F"]:
		var cur: Dictionary = GameState.get_quickslot(k)
		if binding.is_empty():
			if not cur.is_empty():
				GameState.clear_quickslot(k)
		else:
			var same := str(cur.get("kind", "")) == str(binding.get("kind", "")).to_lower() and int(cur.get("id", 0)) == int(binding.get("id", 0))
			if not same:
				GameState.set_quickslot(k, binding)
	else:
		if binding.is_empty():
			_extended_quickslots.erase(k)
		else:
			_extended_quickslots[k] = binding.duplicate(true)
	_refresh_quickslots_ui()
	flash_quickslot(k)


func get_quickslot_binding(slot_key: String) -> Dictionary:
	var k := slot_key.to_upper()
	if k in ["A", "S", "D", "F"]:
		return GameState.get_quickslot(k)
	var b: Variant = _extended_quickslots.get(k, {})
	return b if b is Dictionary else {}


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
	btn.modulate = Color(1.38, 1.28, 0.88, 1.0)
	var tw := btn.create_tween()
	tw.tween_property(btn, "modulate", Color.WHITE, 0.20)
	# Paridade 2010 (frame_2597243): anel starburst branco/dourado sobre o atalho acionado
	var ring := _QuickslotCastRing.new()
	ring.size = Vector2(56.0, 56.0)
	ring.position = (btn.size - ring.size) * 0.5
	btn.add_child(ring)
	var rtw := ring.create_tween()
	var step_cb := func(v: float) -> void:
		if is_instance_valid(ring):
			ring.progress = v
			ring.queue_redraw()
	rtw.tween_method(step_cb, 0.0, 1.0, 0.26)
	rtw.tween_callback(ring.queue_free)


func open_npc_dialog(payload: Dictionary) -> void:
	_on_npc_dialog(payload)


func show_quest_complete_banner(quest_name: String, _duration: float = 3.5) -> void:
	# Paridade 2010 (frame_507352): "Missão Concluída!" renderizado em world-space sobre o jogador
	if quest_complete_banner != null:
		quest_complete_banner.visible = false
	world_vfx_requested.emit("quest_complete", quest_name)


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
			_setup_bindable_quickslot_button(slot_btn, slot_key)

	_mount_quickslot_row2_and_expand_toggle()


func _setup_bindable_quickslot_button(slot_btn: TextureButton, slot_key: String) -> void:
	_quickslot_buttons[slot_key] = slot_btn

	var icon_rect := TextureRect.new()
	icon_rect.name = "BoundIcon"
	icon_rect.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	icon_rect.mouse_filter = Control.MOUSE_FILTER_IGNORE
	icon_rect.position = Vector2(4.0, 4.0)
	icon_rect.size = Vector2(30.0, 30.0)
	icon_rect.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	icon_rect.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	slot_btn.add_child(icon_rect)
	slot_btn.move_child(icon_rect, 0)

	var cd_mask := ColorRect.new()
	cd_mask.name = "CooldownMask"
	cd_mask.mouse_filter = Control.MOUSE_FILTER_IGNORE
	cd_mask.position = Vector2(3.0, 3.0)
	cd_mask.size = Vector2(32.0, 32.0)
	cd_mask.color = Color(0.02, 0.04, 0.08, 0.65)
	cd_mask.visible = false
	slot_btn.add_child(cd_mask)

	var cnt_lbl := Label.new()
	cnt_lbl.name = "CountLabel"
	cnt_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
	cnt_lbl.position = Vector2(2.0, 21.0)
	cnt_lbl.size = Vector2(34.0, 15.0)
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
	var can_drop_cb := func(_pos: Vector2, data: Variant) -> bool:
		if not (data is Dictionary):
			return false
		var kind := str(data.get("kind", ""))
		return (kind == "inventory_item" and bool(data.get("is_consumable", false))) or kind == "skill"
	var drop_cb := func(_pos: Vector2, data: Variant) -> void:
		if not (data is Dictionary):
			return
		var kind := str(data.get("kind", ""))
		if kind == "inventory_item":
			assign_quickslot(captured_key, {
				"kind": "item",
				"id": int(data.get("item_id", 0)),
				"label": str(data.get("label", "")),
			})
		elif kind == "skill":
			assign_quickslot(captured_key, {
				"kind": "skill",
				"id": int(data.get("skill_id", data.get("id", 0))),
				"label": str(data.get("label", "")),
			})
	slot_btn.set_drag_forwarding(Callable(), can_drop_cb, drop_cb)


func _mount_quickslot_row2_and_expand_toggle() -> void:
	var hk_bar := get_node_or_null("Root/BottomHud/HotkeyBar") as Control
	if hk_bar == null:
		return

	# Fileira 2 (teclas 1..8) — recolhida por padrão e revelada ao clicar no botão ▲ (frame_523869)
	_quickslot_row2_panel = PanelContainer.new()
	_quickslot_row2_panel.name = "HotkeyBarRow2"
	_quickslot_row2_panel.visible = false
	_quickslot_row2_panel.position = Vector2(2.0, -48.0)
	_quickslot_row2_panel.size = Vector2(360.0, 48.0)
	var r2_sb := StyleBoxFlat.new()
	r2_sb.bg_color = Color(0.08, 0.09, 0.12, 0.92)
	r2_sb.border_color = Color(0.74, 0.78, 0.84, 0.94)
	r2_sb.set_border_width_all(2)
	r2_sb.set_corner_radius_all(8)
	r2_sb.content_margin_left = 8.0
	r2_sb.content_margin_right = 8.0
	r2_sb.content_margin_top = 4.0
	r2_sb.content_margin_bottom = 4.0
	_quickslot_row2_panel.add_theme_stylebox_override("panel", r2_sb)
	hk_bar.add_child(_quickslot_row2_panel)

	var hbox := HBoxContainer.new()
	hbox.add_theme_constant_override("separation", 5)
	_quickslot_row2_panel.add_child(hbox)

	for rk in ROW2_QUICKSLOT_KEYS:
		var sbtn := TextureButton.new()
		sbtn.name = "Slot%s" % rk
		sbtn.custom_minimum_size = Vector2(38.0, 38.0)
		sbtn.focus_mode = Control.FOCUS_NONE
		sbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		sbtn.texture_normal = TEX_HK_SLOT
		sbtn.texture_hover = TEX_HK_SLOT_HOVER
		sbtn.ignore_texture_size = true
		sbtn.stretch_mode = TextureButton.STRETCH_SCALE
		var kl := Label.new()
		kl.text = rk
		kl.position = Vector2(4.0, 2.0)
		kl.size = Vector2(18.0, 14.0)
		kl.add_theme_font_override("font", FONT_UI_BOLD)
		kl.add_theme_font_size_override("font_size", 10)
		kl.add_theme_color_override("font_color", Color(1, 1, 1, 0.96))
		kl.add_theme_color_override("font_outline_color", Color(0.04, 0.04, 0.06, 0.95))
		kl.add_theme_constant_override("outline_size", 2)
		kl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		sbtn.add_child(kl)
		hbox.add_child(sbtn)
		_setup_bindable_quickslot_button(sbtn, rk)

	# Aba dourada ▲ / ▼ no canto superior esquerdo da barra de atalhos (frame_216791 / frame_523869)
	_quickslot_expand_btn = Button.new()
	_quickslot_expand_btn.name = "QuickslotExpandToggle"
	_quickslot_expand_btn.text = "▲"
	_quickslot_expand_btn.tooltip_text = "Expandir / recolher fileira extra de atalhos [1..8]"
	_quickslot_expand_btn.position = Vector2(10.0, -14.0)
	_quickslot_expand_btn.size = Vector2(22.0, 16.0)
	_quickslot_expand_btn.focus_mode = Control.FOCUS_NONE
	_quickslot_expand_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_quickslot_expand_btn.add_theme_font_override("font", FONT_UI_BOLD)
	_quickslot_expand_btn.add_theme_font_size_override("font_size", 9)
	_quickslot_expand_btn.add_theme_color_override("font_color", Color(1.0, 0.86, 0.24, 1.0))
	var tsb := StyleBoxFlat.new()
	tsb.bg_color = Color(0.12, 0.13, 0.16, 0.96)
	tsb.border_color = Color(0.76, 0.80, 0.86, 0.95)
	tsb.set_border_width_all(1)
	tsb.set_corner_radius_all(4)
	_quickslot_expand_btn.add_theme_stylebox_override("normal", tsb)
	_quickslot_expand_btn.add_theme_stylebox_override("hover", tsb)
	_quickslot_expand_btn.add_theme_stylebox_override("pressed", tsb)
	_quickslot_expand_btn.pressed.connect(_toggle_quickslot_row2)
	hk_bar.add_child(_quickslot_expand_btn)


func _toggle_quickslot_row2() -> void:
	AudioManager.play_sfx("ui_click")
	_quickslot_expanded = not _quickslot_expanded
	if _quickslot_row2_panel != null:
		_quickslot_row2_panel.visible = _quickslot_expanded
	if _quickslot_expand_btn != null:
		_quickslot_expand_btn.text = "▼" if _quickslot_expanded else "▲"
		_quickslot_expand_btn.position.y = -62.0 if _quickslot_expanded else -14.0


func _on_quickslot_pressed(slot_key: String) -> void:
	flash_quickslot(slot_key)
	if slot_key == "I":
		toggle_inventory_window()
		return
	if slot_key == "K":
		toggle_skill_window()
		return
	if slot_key in ALL_QUICKSLOT_KEYS:
		_trigger_bound_quickslot(slot_key)
		return
	if slot_key in ["E", "R"]:
		quickslot_triggered.emit(slot_key)
		return
	AudioManager.play_sfx("ui_click")


func _trigger_bound_quickslot(slot_key: String) -> void:
	var k := slot_key.to_upper()
	var binding: Dictionary = get_quickslot_binding(k)
	if binding.is_empty():
		AudioManager.play_sfx("ui_click")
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
		if bid == 432:
			AudioManager.play_sfx("portal")
			world_vfx_requested.emit("town_scroll", "")
		else:
			AudioManager.play_sfx("ui_click")
		NetworkClient.send_inventory_use(int(inv_item.get("uid", 0)), int(inv_item.get("container", GameState.CONTAINER_ETC)), int(inv_item.get("slot", 0)))
	elif kind == "skill":
		var rem_ms := GameState.get_skill_cooldown_remaining_ms(bid)
		if rem_ms > 0:
			return
		quickslot_triggered.emit(k)


func _refresh_quickslots_ui() -> void:
	for k in ALL_QUICKSLOT_KEYS:
		var ov: Dictionary = _quickslot_overlays.get(k, {})
		var btn: TextureButton = _quickslot_buttons.get(k, null)
		if ov.is_empty() or btn == null:
			continue
		var icon_rect: TextureRect = ov["icon"]
		var cnt_lbl: Label = ov["count"]
		var cd_mask: ColorRect = ov["cd_mask"]
		var binding: Dictionary = get_quickslot_binding(k)
		if binding.is_empty():
			icon_rect.texture = null
			cnt_lbl.text = ""
			cd_mask.visible = false
			btn.tooltip_text = "Atalho [%s] — arraste uma habilidade ou item para usar" % k
			continue
		var kind := str(binding.get("kind", ""))
		var bid := int(binding.get("id", 0))
		var label_txt := str(binding.get("label", ""))
		var icon_path := str(binding.get("icon_path", ""))
		if icon_path.is_empty():
			if kind == "item" and GameState.items_catalog.has(bid):
				icon_path = str(GameState.items_catalog[bid].get("icon_path", GameState.items_catalog[bid].get("icon", "")))
				if label_txt.is_empty():
					label_txt = str(GameState.items_catalog[bid].get("name_ptbr", "Item #%d" % bid))
			elif kind == "skill" and GameState.skills_catalog.has(bid):
				icon_path = str(GameState.skills_catalog[bid].get("icon", ""))
				if label_txt.is_empty():
					label_txt = str(GameState.skills_catalog[bid].get("name_ptbr", "Habilidade #%d" % bid))
		if not icon_path.is_empty() and ResourceLoader.exists(icon_path):
			icon_rect.texture = load(icon_path) as Texture2D
		else:
			icon_rect.texture = null
		if kind == "item":
			var qty := GameState.get_item_count(bid)
			cnt_lbl.text = str(qty) if qty > 0 else "0"
			cnt_lbl.add_theme_color_override("font_color", Color(1.0, 0.96, 0.72, 1.0) if qty > 0 else Color(0.95, 0.42, 0.42, 1.0))
			cd_mask.visible = qty <= 0
			btn.tooltip_text = "Atalho [%s] — %s (%d un.)" % [k, label_txt, qty]
		else:
			cnt_lbl.text = ""
			cd_mask.visible = false
			btn.tooltip_text = "Atalho [%s] — %s" % [k, label_txt]


func _update_quickslot_cooldowns() -> void:
	for k in ALL_QUICKSLOT_KEYS:
		var binding: Dictionary = get_quickslot_binding(k)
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


func _format_area_display_name(map_id_override: int = -1) -> String:
	var mid := map_id_override if map_id_override >= 0 else GameState.current_map_id
	if MISSION_MAP_IDS.has(mid):
		return "[Mapa de Missão]"
	match mid:
		300:
			return "Tutorial"
		301:
			return "Casa de Mooke"
		302:
			return "Campo de Treinamento"
		303:
			return "Vila de Elgale"
		304:
			return "Arredores de Elgale I"
		305:
			return "Arredores de Elgale II"
		306:
			return "Arredores de Elgale III"
		307:
			return "Fazenda I"
		308:
			return "Fazenda II"
		309:
			return "Floresta dos Espíritos"
		310:
			return "Fazenda II"
		311:
			return "Entrada da Floresta dos Espíritos"
		312:
			return "Floresta dos Espíritos I"
		313:
			return "Floresta dos Espíritos II"
		314:
			return "Floresta dos Espíritos III"
		315:
			return "Floresta dos Espíritos IV"
		316:
			return "Ponte Dioraf"
		317:
			return "Colina de Elgale I"
		318:
			return "Colina de Elgale II"
		319:
			return "Colina de Elgale III"
		320:
			return "Colina de Elgale IV"
		321, 322:
			return "Colina de Elgale V"
		323:
			return "Circo Paviola"
		336:
			return "Floresta Contaminada I"
		337:
			return "Floresta Contaminada II"
		338:
			return "Floresta Contaminada III"
		890:
			return "[Mina]"
	var md := GameState.load_map_data(mid)
	if bool(md.get("is_mission_map", false)) or (mid == GameState.current_map_id and _is_mission_map_active):
		return "[Mapa de Missão]"
	var ptbr := str(md.get("name_ptbr", "")).strip_edges()
	if not ptbr.is_empty():
		return ptbr
	var map_name := GameState.current_map_name.strip_edges()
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
	_refresh_tutorial_directive_box()
	_refresh_dock_pointers_visibility()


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
		tutorial_text_label.text = "Guia inicial completo! Fale com Mooke e Eddie ou avance para o Campo de Treinamento."
	else:
		var display_text := text_ptbr if not text_ptbr.is_empty() else GameState.get_tutorial_text(step)
		var one_line := display_text.replace("\n", " ").strip_edges()
		tutorial_step_label.text = "PASSO %d/7" % clampi(step, 1, 7)
		tutorial_text_label.text = one_line
		tutorial_text_label.tooltip_text = display_text
	_refresh_tutorial_directive_box()


func _refresh_quest_tracker() -> void:
	for child in quest_list_box.get_children():
		child.queue_free()

	var active_count := 0
	for qid_c in GameState.quests_state:
		var qc: Dictionary = GameState.quests_state[qid_c]
		if str(qc.get("status", "active")) != "completed":
			active_count += 1

	if _quest_tracker_tab == "new":
		_populate_new_quests_tracker_tab()
	else:
		_populate_my_quests_tracker_tab()

	if minimap_widget != null and minimap_widget.has_method("set_active_quest_count"):
		minimap_widget.set_active_quest_count(active_count)
	if not _quest_tracker_user_toggled and GameState.current_map_id < 302:
		quest_tracker_panel.visible = active_count > 0
	_refresh_dock_pointers_visibility()


func _populate_my_quests_tracker_tab() -> void:
	_timed_quest_labels.clear()
	if GameState.quests_state.is_empty():
		var empty_lbl := Label.new()
		empty_lbl.text = "Nenhuma missão ativa.\nFale com Mooke ou Eddie."
		empty_lbl.add_theme_font_override("font", FONT_UI_REG)
		empty_lbl.add_theme_font_size_override("font_size", 10)
		empty_lbl.add_theme_color_override("font_color", Color(0.84, 0.88, 0.94))
		empty_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		quest_list_box.add_child(empty_lbl)
		return

	var ids := GameState.quests_state.keys()
	ids.sort()
	var shown := 0
	var now_unix_ms := int(Time.get_unix_time_from_system() * 1000.0)
	var now_ticks := Time.get_ticks_msec()
	for qid in ids:
		var q: Dictionary = GameState.quests_state[qid]
		var status := str(q.get("status", "active"))
		if status == "completed" or status == "abandoned":
			_timed_quest_deadlines_ms.erase(int(qid))
			_timed_quest_expired_sent.erase(int(qid))
			continue
		shown += 1
		var qname := str(q.get("name", "Missão #%d" % int(qid)))

		var entry_box := VBoxContainer.new()
		entry_box.add_theme_constant_override("separation", 1)
		quest_list_box.add_child(entry_box)

		# Título amarelo clássico 2010 (frame_1019957 / frame_1515045 / frame_2040142)
		var title_lbl := Label.new()
		title_lbl.text = qname
		title_lbl.add_theme_font_override("font", FONT_UI_BOLD)
		title_lbl.add_theme_font_size_override("font_size", 10)
		title_lbl.add_theme_color_override("font_color", Color(1.0, 0.90, 0.34, 1.0))
		title_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		entry_box.add_child(title_lbl)

		var is_delivery := bool(q.get("is_delivery", false))
		var exp_unix_ms := int(q.get("expires_at_ms", 0))
		var rem_sec_srv := int(q.get("remaining_sec", 0))
		var time_lim := int(q.get("time_limit_sec", 0))
		var is_mission := bool(q.get("is_mission", false)) or (_is_mission_map_active and (exp_unix_ms > 0 or rem_sec_srv > 0 or time_lim > 0))
		var is_timed := is_mission or is_delivery or exp_unix_ms > 0 or rem_sec_srv > 0 or time_lim > 0

		if is_timed:
			var qid_int := int(qid)
			var rem_ms := 0
			if exp_unix_ms > 0:
				rem_ms = maxi(0, exp_unix_ms - now_unix_ms)
				_timed_quest_deadlines_ms[qid_int] = now_ticks + rem_ms
			elif rem_sec_srv > 0:
				rem_ms = rem_sec_srv * 1000
				_timed_quest_deadlines_ms[qid_int] = now_ticks + rem_ms
			elif not _timed_quest_deadlines_ms.has(qid_int) and time_lim > 0:
				rem_ms = time_lim * 1000
				_timed_quest_deadlines_ms[qid_int] = now_ticks + rem_ms
			else:
				rem_ms = maxi(0, int(_timed_quest_deadlines_ms.get(qid_int, now_ticks)) - now_ticks)

			if is_mission:
				var mis_lbl := Label.new()
				mis_lbl.text = "  Missão de instância."
				mis_lbl.add_theme_font_override("font", FONT_UI_REG)
				mis_lbl.add_theme_font_size_override("font_size", 10)
				mis_lbl.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
				entry_box.add_child(mis_lbl)
			elif is_delivery:
				var del_lbl := Label.new()
				del_lbl.text = "  Missão de entrega."
				del_lbl.add_theme_font_override("font", FONT_UI_REG)
				del_lbl.add_theme_font_size_override("font_size", 10)
				del_lbl.add_theme_color_override("font_color", Color(0.95, 0.96, 0.98, 1.0))
				entry_box.add_child(del_lbl)

			var timer_lbl := Label.new()
			timer_lbl.text = "  %s" % _format_countdown_hms(int(ceili(float(rem_ms) / 1000.0)))
			timer_lbl.add_theme_font_override("font", FONT_UI_BOLD)
			timer_lbl.add_theme_font_size_override("font_size", 10)
			timer_lbl.add_theme_color_override("font_color", Color(1.0, 0.72, 0.36, 1.0) if rem_ms <= 30000 else Color(0.92, 0.94, 0.98, 1.0))
			entry_box.add_child(timer_lbl)
			_timed_quest_labels[qid_int] = timer_lbl
			continue

		var objs_var: Variant = q.get("objectives", [])
		if objs_var is Array and not (objs_var as Array).is_empty():
			for obj_v in (objs_var as Array):
				if not (obj_v is Dictionary):
					continue
				var obj: Dictionary = obj_v
				var oname := str(obj.get("target_name", obj.get("name", obj.get("label", "Objetivo")))).strip_edges()
				var oprog := int(obj.get("current", obj.get("progress", 0)))
				var oreq := maxi(1, int(obj.get("required", 1)))
				var olbl := Label.new()
				olbl.text = "  %s (%d/%d)" % [oname, oprog, oreq]
				olbl.add_theme_font_override("font", FONT_UI_REG)
				olbl.add_theme_font_size_override("font_size", 10)
				olbl.add_theme_color_override("font_color", Color(0.68, 0.96, 0.72, 1.0) if oprog >= oreq else Color(0.96, 0.97, 0.99, 1.0))
				olbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
				entry_box.add_child(olbl)
		else:
			var prog := int(q.get("progress", 0))
			var req := int(q.get("required", 1))
			var target_nm := str(q.get("target_name", q.get("objective", ""))).strip_edges()
			var qtype := str(q.get("type", q.get("kind", ""))).to_lower()
			var is_talk := (qtype in ["talk", "conversation", "npc"]) or (req <= 1 and target_nm.is_empty() and str(q.get("status", "")) != "ready")
			var sub_lbl := Label.new()
			sub_lbl.add_theme_font_override("font", FONT_UI_REG)
			sub_lbl.add_theme_font_size_override("font_size", 10)
			sub_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
			if is_talk:
				sub_lbl.text = "  Missão de conversa."
				sub_lbl.add_theme_color_override("font_color", Color(0.94, 0.95, 0.98, 1.0))
			else:
				var obj_label := target_nm if not target_nm.is_empty() else "Progresso"
				sub_lbl.text = "  %s (%d/%d)" % [obj_label, prog, maxi(1, req)]
				sub_lbl.add_theme_color_override("font_color", Color(0.68, 0.96, 0.72, 1.0) if prog >= maxi(1, req) else Color(0.96, 0.97, 0.99, 1.0))
			entry_box.add_child(sub_lbl)

	if shown == 0:
		var done_lbl := Label.new()
		done_lbl.text = "Todas as missões ativas foram concluídas!"
		done_lbl.add_theme_font_override("font", FONT_UI_REG)
		done_lbl.add_theme_font_size_override("font_size", 10)
		done_lbl.add_theme_color_override("font_color", Color(0.62, 0.94, 0.72, 1.0))
		done_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		quest_list_box.add_child(done_lbl)


func _format_countdown_hms(total_sec: int) -> String:
	var s := maxi(0, total_sec)
	var hh := int(s / 3600)
	var mm := int((s % 3600) / 60)
	var ss := int(s % 60)
	return "Tempo - %02d : %02d : %02d" % [hh, mm, ss]


func _tick_timed_quest_countdowns(delta: float) -> void:
	if _timed_quest_deadlines_ms.is_empty():
		return
	_timed_quest_tick_accum += delta
	if _timed_quest_tick_accum < 0.25:
		return
	_timed_quest_tick_accum = 0.0
	var now_ticks := Time.get_ticks_msec()
	for qid_v in _timed_quest_deadlines_ms.keys():
		var qid := int(qid_v)
		if not GameState.quests_state.has(qid):
			_timed_quest_deadlines_ms.erase(qid)
			continue
		var deadline := int(_timed_quest_deadlines_ms[qid])
		var rem_ms := maxi(0, deadline - now_ticks)
		var rem_sec := int(ceili(float(rem_ms) / 1000.0))
		var lbl: Label = _timed_quest_labels.get(qid, null)
		if lbl != null and is_instance_valid(lbl):
			lbl.text = "  %s" % _format_countdown_hms(rem_sec)
			lbl.add_theme_color_override("font_color", Color(1.0, 0.45, 0.36, 1.0) if rem_sec <= 30 else Color(0.92, 0.94, 0.98, 1.0))
		if rem_ms <= 0 and not _timed_quest_expired_sent.has(qid):
			_timed_quest_expired_sent[qid] = true
			if NetworkClient.is_ws_connected():
				NetworkClient.send_message("quest.abandon", {"quest_id": qid})


func _populate_new_quests_tracker_tab() -> void:
	# Lista missões disponíveis para NPCs presentes no mapa atual (paridade frame_1515045)
	var npc_ids_here: Dictionary = {} # npc_id -> npc_name
	for oid in GameState.npcs_on_map:
		var n: Variant = GameState.npcs_on_map[oid]
		if not (n is Dictionary):
			continue
		if str(n.get("role", "")) == "mob":
			continue
		var nid := int(n.get("npc_id", n.get("id", 0)))
		if nid > 0:
			var nname := str(n.get("name", ""))
			if nname.is_empty() and GameState.npcs_by_id.has(nid):
				nname = str(GameState.npcs_by_id[nid].get("name_ptbr", GameState.npcs_by_id[nid].get("name", "NPC")))
			npc_ids_here[nid] = nname if not nname.is_empty() else ("NPC #%d" % nid)

	var md := GameState.load_map_data(GameState.current_map_id)
	for sp in md.get("spawns", []):
		if sp is Dictionary and not bool(sp.get("is_hostile", false)):
			var nid := int(sp.get("id", sp.get("npc_id", 0)))
			if nid > 0 and not npc_ids_here.has(nid):
				var nname := str(sp.get("name", ""))
				if nname.is_empty() and GameState.npcs_by_id.has(nid):
					nname = str(GameState.npcs_by_id[nid].get("name_ptbr", GameState.npcs_by_id[nid].get("name", "NPC")))
				npc_ids_here[nid] = nname if not nname.is_empty() else ("NPC #%d" % nid)

	var area_nm := _format_area_display_name()
	var found_new: Array[Dictionary] = []
	var qids := GameState.quests_by_id.keys()
	qids.sort()
	for qid_v in qids:
		var qid := int(qid_v)
		if GameState.quests_state.has(qid):
			continue
		var qdef: Dictionary = GameState.quests_by_id[qid_v]
		var giver_id := int(qdef.get("npc_id", qdef.get("giver_npc_id", 0)))
		var qmap := int(qdef.get("map_id", 0))
		if (giver_id > 0 and npc_ids_here.has(giver_id)) or (qmap > 0 and qmap == GameState.current_map_id):
			var giver_nm := str(npc_ids_here.get(giver_id, str(qdef.get("npc_name", "NPC"))))
			found_new.append({
				"title": str(qdef.get("name_ptbr", qdef.get("name", "Missão #%d" % qid))),
				"npc": giver_nm,
				"map": area_nm,
			})

	if found_new.is_empty():
		var none_lbl := Label.new()
		none_lbl.text = "Nenhuma nova missão disponível em %s." % area_nm
		none_lbl.add_theme_font_override("font", FONT_UI_REG)
		none_lbl.add_theme_font_size_override("font_size", 10)
		none_lbl.add_theme_color_override("font_color", Color(0.80, 0.83, 0.88, 1.0))
		none_lbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		quest_list_box.add_child(none_lbl)
		return

	for item in found_new:
		var box := VBoxContainer.new()
		box.add_theme_constant_override("separation", 1)
		quest_list_box.add_child(box)

		var t := Label.new()
		t.text = str(item["title"])
		t.add_theme_font_override("font", FONT_UI_BOLD)
		t.add_theme_font_size_override("font_size", 10)
		t.add_theme_color_override("font_color", Color(1.0, 0.90, 0.34, 1.0))
		t.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		box.add_child(t)

		var sub := Label.new()
		sub.text = "(%s, %s)" % [str(item["npc"]), str(item["map"])]
		sub.add_theme_font_override("font", FONT_UI_REG)
		sub.add_theme_font_size_override("font_size", 9)
		sub.add_theme_color_override("font_color", Color(0.76, 0.78, 0.84, 1.0))
		sub.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		box.add_child(sub)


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
	unfocus_chat()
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
	# Paridade 2010: anúncios de Carta de Monstro em ciano + toast amarelo no topo central (frame_3563413);
	# demais linhas de sistema em âmbar quente limpo sem prefixo "[Aviso]"
	if level == "announcement" or message.begins_with("Anúncio :"):
		var chat_line := message if message.begins_with("Anúncio :") else ("Anúncio : %s" % message)
		_push_chat_entry("[color=#5CE1E6]%s[/color]" % chat_line, true, CHAT_FILTER_SYSTEM)
		var toast_txt := message.trim_prefix("Anúncio :").strip_edges()
		show_announcement_toast(toast_txt)
		return
	var color_hex := "#F5A623"
	if level == "gm":
		color_hex = "#C084FC"
	_push_chat_entry("[color=%s]%s[/color]" % [color_hex, message], true, CHAT_FILTER_SYSTEM)


func _on_hud_monsterbook_state(payload: Dictionary) -> void:
	if str(payload.get("event", "")) != "card_registered":
		return
	var ann := str(payload.get("announcement", "")).strip_edges()
	if ann.is_empty():
		var clabel := str(payload.get("card_label", "")).strip_edges()
		if not clabel.is_empty():
			ann = "%s adicionada." % clabel
	if not ann.is_empty():
		show_announcement_toast(ann)


func _mount_announcement_toast() -> void:
	var root_ctrl := get_node_or_null("Root") as Control
	if root_ctrl == null:
		return
	_announcement_toast_label = Label.new()
	_announcement_toast_label.name = "AnnouncementToastLabel"
	_announcement_toast_label.visible = false
	_announcement_toast_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_announcement_toast_label.anchor_left = 0.5
	_announcement_toast_label.anchor_right = 0.5
	_announcement_toast_label.offset_left = -280.0
	_announcement_toast_label.offset_right = 280.0
	_announcement_toast_label.offset_top = 188.0
	_announcement_toast_label.offset_bottom = 228.0
	_announcement_toast_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_announcement_toast_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_announcement_toast_label.add_theme_font_override("font", FONT_UI_DISPLAY)
	_announcement_toast_label.add_theme_font_size_override("font_size", 18)
	_announcement_toast_label.add_theme_color_override("font_color", Color(1.0, 0.86, 0.20, 1.0))
	_announcement_toast_label.add_theme_color_override("font_outline_color", Color(0.06, 0.04, 0.02, 0.98))
	_announcement_toast_label.add_theme_constant_override("outline_size", 5)
	_announcement_toast_label.z_index = 25
	root_ctrl.add_child(_announcement_toast_label)


func show_announcement_toast(text_str: String) -> void:
	var clean := text_str.strip_edges()
	if clean.is_empty() or _announcement_toast_label == null:
		return
	var now_ms := Time.get_ticks_msec()
	if clean == _last_announcement_text and (now_ms - _last_announcement_msec) < 900:
		return
	_last_announcement_text = clean
	_last_announcement_msec = now_ms
	if _announcement_toast_tween != null and _announcement_toast_tween.is_valid():
		_announcement_toast_tween.kill()
	_announcement_toast_label.text = clean
	_announcement_toast_label.modulate = Color(1.0, 1.0, 1.0, 0.0)
	_announcement_toast_label.visible = true
	_announcement_toast_tween = create_tween()
	_announcement_toast_tween.tween_property(_announcement_toast_label, "modulate:a", 1.0, 0.18)
	_announcement_toast_tween.tween_interval(2.4)
	_announcement_toast_tween.tween_property(_announcement_toast_label, "modulate:a", 0.0, 0.55)
	_announcement_toast_tween.tween_callback(func() -> void:
		if _announcement_toast_label != null:
			_announcement_toast_label.visible = false
	)


func _on_drop_pickup_chat(payload: Dictionary) -> void:
	if not bool(payload.get("ok", false)):
		return
	var picker := int(payload.get("picker_in_game_id", 0))
	if picker != GameState.get_self_in_game_id():
		return
	if bool(payload.get("is_zed", false)):
		var amt := int(payload.get("amount", payload.get("count", 0)))
		if amt > 0:
			_push_chat_entry("[color=#F5A623]%d Zed obtido[/color]" % amt, true, CHAT_FILTER_SYSTEM)
	elif bool(payload.get("is_mining", false)) or str(payload.get("source", "")) == "mining":
		var iname := str(payload.get("item_name", payload.get("name", "Minério")))
		_push_chat_entry("[color=#F5A623]Mineração> %s obtido[/color]" % iname, true, CHAT_FILTER_SYSTEM)
	else:
		# Paridade 2010 (frame_2640750): linha âmbar "<Item> <N>x obtido" para qualquer item coletado
		var iid := int(payload.get("item_id", 0))
		var qty := maxi(1, int(payload.get("amount", payload.get("count", 1))))
		var iname := str(payload.get("item_name", payload.get("name", ""))).strip_edges()
		if iname.is_empty() and iid > 0 and GameState.items_catalog.has(iid):
			iname = str(GameState.items_catalog[iid].get("name_ptbr", "Item #%d" % iid))
		if iname.is_empty():
			iname = "Item #%d" % iid if iid > 0 else "Item"
		_push_chat_entry("[color=#F5A623]%s %dx obtido[/color]" % [iname, qty], true, CHAT_FILTER_SYSTEM)


func _on_player_exp(payload: Dictionary) -> void:
	var gained := int(payload.get("gained", 0))
	if gained > 0:
		_push_chat_entry("[color=#F5A623]%d pontos de experiência obtidos[/color]" % gained, true, CHAT_FILTER_SYSTEM)
	if bool(payload.get("leveled_up", false)):
		var new_lv := int(payload.get("level", 1))
		AudioManager.play_sfx("level_up")
		show_level_up_banner(new_lv)
		_refresh_dock_pointers_visibility()
		_refresh_tutorial_directive_box()
		_push_chat_entry("[color=#FDE047]★ Você subiu para o nível %d! (+5 Atributos / +2 PH)[/color]" % new_lv, true, CHAT_FILTER_SYSTEM)


# ==============================================================================
# Barra de EXP 10 Segmentos, Caixa de Diretivas do Tutorial & Ponteiros Dock Nv.2
# ==============================================================================

func _mount_exp_bar_10_segments() -> void:
	if exp_bar == null:
		return
	var seg_host := Control.new()
	seg_host.name = "ExpSegments10"
	seg_host.set_anchors_preset(Control.PRESET_FULL_RECT)
	seg_host.mouse_filter = Control.MOUSE_FILTER_IGNORE
	exp_bar.add_child(seg_host)
	for i in range(1, 10):
		var frac := float(i) / 10.0
		var line := ColorRect.new()
		line.anchor_left = frac
		line.anchor_right = frac
		line.anchor_top = 0.0
		line.anchor_bottom = 1.0
		line.offset_left = -1.0
		line.offset_right = 1.0
		line.color = Color(0.03, 0.03, 0.05, 0.92)
		line.mouse_filter = Control.MOUSE_FILTER_IGNORE
		seg_host.add_child(line)


func _mount_tutorial_directive_box() -> void:
	var root_ctrl := get_node_or_null("Root") as Control
	if root_ctrl == null:
		return
	_tutorial_directive_box = PanelContainer.new()
	_tutorial_directive_box.name = "TutorialDirectiveBox"
	_tutorial_directive_box.visible = false
	_tutorial_directive_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tutorial_directive_box.anchor_left = 0.5
	_tutorial_directive_box.anchor_right = 0.5
	_tutorial_directive_box.offset_left = -245.0
	_tutorial_directive_box.offset_top = 92.0
	_tutorial_directive_box.offset_right = 245.0
	_tutorial_directive_box.offset_bottom = 166.0
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.05, 0.07, 0.06, 0.88)
	sb.border_color = Color(0.95, 0.96, 0.98, 0.96)
	sb.set_border_width_all(2)
	sb.set_corner_radius_all(8)
	sb.content_margin_left = 18.0
	sb.content_margin_right = 18.0
	sb.content_margin_top = 10.0
	sb.content_margin_bottom = 10.0
	_tutorial_directive_box.add_theme_stylebox_override("panel", sb)
	root_ctrl.add_child(_tutorial_directive_box)

	_tutorial_directive_row = HBoxContainer.new()
	_tutorial_directive_row.alignment = BoxContainer.ALIGNMENT_CENTER
	_tutorial_directive_row.add_theme_constant_override("separation", 6)
	_tutorial_directive_row.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tutorial_directive_box.add_child(_tutorial_directive_row)


func _set_tutorial_directive_tokens(tokens: Array) -> void:
	if _tutorial_directive_box == null or _tutorial_directive_row == null:
		return
	for c in _tutorial_directive_row.get_children():
		c.queue_free()
	if tokens.is_empty():
		_tutorial_directive_box.visible = false
		return
	for tok in tokens:
		if tok is String:
			var lbl := Label.new()
			lbl.text = str(tok)
			lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
			lbl.add_theme_font_override("font", FONT_UI_DISPLAY)
			lbl.add_theme_font_size_override("font_size", 16)
			lbl.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
			lbl.add_theme_color_override("font_outline_color", Color(0.02, 0.03, 0.04, 0.96))
			lbl.add_theme_constant_override("outline_size", 3)
			lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
			_tutorial_directive_row.add_child(lbl)
		elif tok is Dictionary:
			var kind := str(tok.get("kind", ""))
			if kind == "icon" and tok.get("tex") is Texture2D:
				var tr := TextureRect.new()
				tr.texture = tok["tex"] as Texture2D
				tr.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
				var sz: Vector2 = tok.get("size", Vector2(36, 32))
				tr.custom_minimum_size = sz
				tr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				tr.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
				tr.mouse_filter = Control.MOUSE_FILTER_IGNORE
				_tutorial_directive_row.add_child(tr)
			elif kind == "menu_pill":
				var pill := PanelContainer.new()
				var psb := StyleBoxFlat.new()
				psb.bg_color = Color(0.92, 0.94, 0.97, 1.0)
				psb.border_color = Color(1.0, 0.84, 0.14, 1.0)
				psb.set_border_width_all(2)
				psb.set_corner_radius_all(12)
				psb.content_margin_left = 8.0
				psb.content_margin_right = 8.0
				psb.content_margin_top = 3.0
				psb.content_margin_bottom = 3.0
				pill.add_theme_stylebox_override("panel", psb)
				pill.mouse_filter = Control.MOUSE_FILTER_IGNORE
				var ph := HBoxContainer.new()
				ph.add_theme_constant_override("separation", 4)
				var ic := TextureRect.new()
				ic.texture = ICON_ITEM_DOCK
				ic.custom_minimum_size = Vector2(18, 18)
				ic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
				ic.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
				var pl := Label.new()
				pl.text = str(tok.get("label", "Itens"))
				pl.add_theme_font_override("font", FONT_UI_BOLD)
				pl.add_theme_font_size_override("font_size", 11)
				pl.add_theme_color_override("font_color", Color(0.14, 0.14, 0.18, 1.0))
				ph.add_child(ic)
				ph.add_child(pl)
				pill.add_child(ph)
				_tutorial_directive_row.add_child(pill)
	_tutorial_directive_box.visible = true


func _refresh_tutorial_directive_box() -> void:
	if _tutorial_directive_box == null:
		return
	var map_id := GameState.current_map_id
	var lv := int(GameState.self_player.get("level", 1))
	if map_id == 300 and not GameState.tutorial_completed:
		match GameState.tutorial_step:
			1:
				_set_tutorial_directive_tokens(["Esta é a terra dos elfos, Elgale."])
			2:
				_set_tutorial_directive_tokens([
					"Use as teclas",
					{"kind": "icon", "tex": TEX_KEYCAP_LEFT, "size": Vector2(34, 30)},
					{"kind": "icon", "tex": TEX_KEYCAP_RIGHT, "size": Vector2(34, 30)},
					"para seguir o caminho.",
				])
			3:
				_set_tutorial_directive_tokens([
					"Pressione",
					{"kind": "icon", "tex": TEX_KEYCAP_UP, "size": Vector2(34, 30)},
					"para pular.",
				])
			4:
				_set_tutorial_directive_tokens([
					"Pressione",
					{"kind": "icon", "tex": TEX_KEYCAP_UP, "size": Vector2(34, 30)},
					"duas vezes para pular o obstáculo.",
				])
			5:
				_set_tutorial_directive_tokens([
					"Pressione",
					{"kind": "icon", "tex": TEX_KEYCAP_DOWN, "size": Vector2(34, 30)},
					"para descer.",
				])
			6:
				_set_tutorial_directive_tokens([
					"Pressione",
					{"kind": "icon", "tex": TEX_KEYCAP_UP, "size": Vector2(34, 30)},
					"para usar o portal.",
				])
			_:
				_set_tutorial_directive_tokens([])
		return

	if map_id == 301 and lv >= 2:
		if not _lv2_opened_item:
			_set_tutorial_directive_tokens([
				"Pressione",
				{"kind": "icon", "tex": TEX_KEYCAP_I, "size": Vector2(36, 32)},
				"ou clique no menu",
				{"kind": "menu_pill", "label": "Itens"},
				"abaixo.",
			])
		elif _inventory_window != null and _inventory_window.visible and not _lv2_used_item_hint_shown:
			_lv2_used_item_hint_shown = true
			_set_tutorial_directive_tokens([
				{"kind": "icon", "tex": TEX_MOUSE_RIGHT, "size": Vector2(34, 38)},
				"Itens podem ser usados com o botão direito.",
			])
		else:
			_set_tutorial_directive_tokens(["Siga para o leste e use o portal."])
		return

	_set_tutorial_directive_tokens([])


func _mount_dock_pointers() -> void:
	var bottom_dock := get_node_or_null("Root/BottomHud/BottomDock") as Control
	if bottom_dock == null:
		return
	_dock_pointers_root = Control.new()
	_dock_pointers_root.name = "Level2DockPointers"
	_dock_pointers_root.set_anchors_preset(Control.PRESET_FULL_RECT)
	_dock_pointers_root.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bottom_dock.add_child(_dock_pointers_root)

	var specs := [
		{"key": "E", "btn": character_dock_button, "tex": TEX_KEYCAP_E},
		{"key": "K", "btn": skills_dock_button, "tex": TEX_KEYCAP_K},
		{"key": "I", "btn": inventory_dock_button, "tex": TEX_KEYCAP_I},
	]
	_dock_pointer_nodes.clear()
	for sp in specs:
		var holder := Control.new()
		holder.name = "DockPtr_%s" % str(sp["key"])
		holder.visible = false
		holder.size = Vector2(46.0, 88.0)
		holder.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_dock_pointers_root.add_child(holder)

		var kcap := TextureRect.new()
		kcap.texture = sp["tex"] as Texture2D
		kcap.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		kcap.position = Vector2(3.0, 0.0)
		kcap.size = Vector2(40.0, 38.0)
		kcap.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		kcap.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		kcap.mouse_filter = Control.MOUSE_FILTER_IGNORE
		holder.add_child(kcap)

		var arr := TextureRect.new()
		arr.texture = TEX_ARROW_DOWN
		arr.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		arr.position = Vector2(6.0, 42.0)
		arr.size = Vector2(34.0, 36.0)
		arr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
		arr.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		arr.mouse_filter = Control.MOUSE_FILTER_IGNORE
		holder.add_child(arr)

		_dock_pointer_nodes[str(sp["key"])] = {
			"root": holder,
			"arrow": arr,
			"btn": sp["btn"],
		}


func _mount_map_entry_title_overlay() -> void:
	var root_ctrl := get_node_or_null("Root") as Control
	if root_ctrl == null:
		return
	_map_entry_title_label = Label.new()
	_map_entry_title_label.name = "MapEntryZoneTitle"
	_map_entry_title_label.visible = false
	_map_entry_title_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_map_entry_title_label.anchor_left = 0.5
	_map_entry_title_label.anchor_right = 0.5
	_map_entry_title_label.offset_left = -300.0
	_map_entry_title_label.offset_right = 300.0
	_map_entry_title_label.offset_top = 186.0
	_map_entry_title_label.offset_bottom = 250.0
	_map_entry_title_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_map_entry_title_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_map_entry_title_label.add_theme_font_override("font", FONT_UI_DISPLAY)
	_map_entry_title_label.add_theme_font_size_override("font_size", 34)
	_map_entry_title_label.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	_map_entry_title_label.add_theme_color_override("font_outline_color", Color(0.04, 0.05, 0.08, 0.98))
	_map_entry_title_label.add_theme_constant_override("outline_size", 7)
	_map_entry_title_label.add_theme_color_override("font_shadow_color", Color(0.0, 0.0, 0.0, 0.72))
	_map_entry_title_label.add_theme_constant_override("shadow_offset_x", 0)
	_map_entry_title_label.add_theme_constant_override("shadow_offset_y", 3)
	_map_entry_title_label.z_index = 20
	root_ctrl.add_child(_map_entry_title_label)


func show_map_entry_title(title: String) -> void:
	if _map_entry_title_label == null:
		return
	var clean := title.strip_edges()
	if clean.is_empty():
		return
	if _map_entry_tween != null and _map_entry_tween.is_valid():
		_map_entry_tween.kill()
	_map_entry_title_label.text = clean
	_map_entry_title_label.modulate = Color(1.0, 1.0, 1.0, 0.0)
	_map_entry_title_label.visible = true
	_map_entry_tween = create_tween()
	_map_entry_tween.tween_property(_map_entry_title_label, "modulate:a", 1.0, 0.25)
	_map_entry_tween.tween_interval(1.85)
	_map_entry_tween.tween_property(_map_entry_title_label, "modulate:a", 0.0, 0.65)
	_map_entry_tween.tween_callback(func() -> void:
		if _map_entry_title_label != null:
			_map_entry_title_label.visible = false
	)


func _mount_quest_tracker_scrollbar_buttons() -> void:
	var body_bg := get_node_or_null("Root/QuestTrackerPanel/TrackerBodyBg") as Control
	if body_bg == null or quest_scroll == null:
		return
	# Botões circulares clássicos ▲ / ▼ na borda direita do Diário de Missões (frame_1515045 / frame_2040142)
	var up_btn := _make_tracker_scroll_btn("▲", Vector2(194.0, 4.0))
	up_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		quest_scroll.scroll_vertical = maxi(0, quest_scroll.scroll_vertical - 28)
	)
	body_bg.add_child(up_btn)

	var dn_btn := _make_tracker_scroll_btn("▼", Vector2(194.0, 134.0))
	dn_btn.pressed.connect(func() -> void:
		AudioManager.play_sfx("ui_click")
		quest_scroll.scroll_vertical += 28
	)
	body_bg.add_child(dn_btn)


func _make_tracker_scroll_btn(glyph: String, pos: Vector2) -> Button:
	var b := Button.new()
	b.text = glyph
	b.position = pos
	b.size = Vector2(16.0, 16.0)
	b.focus_mode = Control.FOCUS_NONE
	b.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	b.add_theme_font_override("font", FONT_UI_BOLD)
	b.add_theme_font_size_override("font_size", 8)
	b.add_theme_color_override("font_color", Color(0.95, 0.96, 1.0, 1.0))
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.14, 0.16, 0.20, 0.92)
	sb.border_color = Color(0.84, 0.88, 0.94, 0.95)
	sb.set_border_width_all(1)
	sb.set_corner_radius_all(8)
	b.add_theme_stylebox_override("normal", sb)
	b.add_theme_stylebox_override("hover", sb)
	b.add_theme_stylebox_override("pressed", sb)
	return b


func _mount_dock_click_bubbles() -> void:
	var bottom_dock := get_node_or_null("Root/BottomHud/BottomDock") as Control
	if bottom_dock == null:
		return
	var targets := [
		{"key": "character", "btn": character_dock_button},
		{"key": "skills", "btn": skills_dock_button},
		{"key": "quest", "btn": quest_dock_button},
	]
	_dock_click_bubbles.clear()
	for t in targets:
		var holder := Control.new()
		holder.name = "DockClickBubble_%s" % str(t["key"])
		holder.visible = false
		holder.size = Vector2(62.0, 32.0)
		holder.mouse_filter = Control.MOUSE_FILTER_IGNORE
		bottom_dock.add_child(holder)

		var pill := PanelContainer.new()
		pill.position = Vector2(0.0, 0.0)
		pill.size = Vector2(62.0, 22.0)
		pill.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var psb := StyleBoxFlat.new()
		psb.bg_color = Color(1.0, 1.0, 1.0, 0.98)
		psb.border_color = Color(0.98, 0.54, 0.10, 1.0)
		psb.set_border_width_all(2)
		psb.set_corner_radius_all(9)
		psb.content_margin_left = 4.0
		psb.content_margin_right = 4.0
		pill.add_theme_stylebox_override("panel", psb)
		holder.add_child(pill)

		var lbl := Label.new()
		lbl.text = "Clique!"
		lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		lbl.add_theme_font_override("font", FONT_UI_BOLD)
		lbl.add_theme_font_size_override("font_size", 10)
		lbl.add_theme_color_override("font_color", Color(0.92, 0.42, 0.04, 1.0))
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		pill.add_child(lbl)

		var tail := Label.new()
		tail.text = "▼"
		tail.position = Vector2(22.0, 17.0)
		tail.size = Vector2(18.0, 12.0)
		tail.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		tail.add_theme_font_override("font", FONT_UI_BOLD)
		tail.add_theme_font_size_override("font_size", 9)
		tail.add_theme_color_override("font_color", Color(0.98, 0.54, 0.10, 1.0))
		tail.mouse_filter = Control.MOUSE_FILTER_IGNORE
		holder.add_child(tail)

		_dock_click_bubbles[str(t["key"])] = {
			"root": holder,
			"btn": t["btn"],
		}


func _refresh_dock_pointers_visibility() -> void:
	var dock := get_node_or_null("Root/BottomHud/BottomDock") as Control
	var show_e_ptr := false
	var show_k_ptr := false
	if not _dock_pointer_nodes.is_empty():
		var lv := int(GameState.self_player.get("level", 1))
		var active_map := GameState.current_map_id in [301, 302]
		var show_any := lv >= 2 and active_map
		var state_map := {
			"E": show_any and not _lv2_opened_char,
			"K": show_any and not _lv2_opened_skill,
			"I": show_any and not _lv2_opened_item,
		}
		show_e_ptr = bool(state_map.get("E", false))
		show_k_ptr = bool(state_map.get("K", false))
		for k in _dock_pointer_nodes:
			var rec: Dictionary = _dock_pointer_nodes[k]
			var holder: Control = rec["root"]
			var btn: Control = rec["btn"]
			var vis: bool = bool(state_map.get(k, false))
			holder.visible = vis
			if vis and btn != null and is_instance_valid(btn) and dock != null:
				var cx := btn.global_position.x - dock.global_position.x + btn.size.x * 0.5 - 23.0
				holder.position = Vector2(cx, -88.0)

	# Balões "Clique!" sobre Personagem (bonus_stats > 0), Habilidades (skill_points > 0) e Missões (atualização)
	if not _dock_click_bubbles.is_empty() and dock != null:
		var char_win_open: bool = _character_info_window != null and _character_info_window.has_method("is_open") and bool(_character_info_window.is_open())
		var skill_win_open: bool = _skill_window != null and _skill_window.has_method("is_open") and bool(_skill_window.is_open())
		var quest_win_open: bool = _quest_window != null and _quest_window.has_method("is_open") and bool(_quest_window.is_open())
		var show_char_click: bool = GameState.bonus_stats > 0 and not char_win_open and not show_e_ptr
		var show_skill_click: bool = GameState.skill_points > 0 and not skill_win_open and not show_k_ptr
		var show_quest_click: bool = _quest_click_callout_pending and not quest_win_open and (quest_tracker_panel == null or not quest_tracker_panel.visible)
		var bubble_states := {
			"character": show_char_click,
			"skills": show_skill_click,
			"quest": show_quest_click,
		}
		for bkey in _dock_click_bubbles:
			var brec: Dictionary = _dock_click_bubbles[bkey]
			var bholder: Control = brec["root"]
			var bbtn: Control = brec["btn"]
			var bvis: bool = bool(bubble_states.get(bkey, false))
			bholder.visible = bvis
			if bvis and bbtn != null and is_instance_valid(bbtn):
				var bcx := bbtn.global_position.x - dock.global_position.x + bbtn.size.x * 0.5 - 31.0
				bholder.position = Vector2(bcx, -34.0)


func _animate_dock_pointers(delta: float) -> void:
	_dock_pointer_time += delta
	var bounce := absf(sin(_dock_pointer_time * 5.2)) * -7.0
	for k in _dock_pointer_nodes:
		var rec: Dictionary = _dock_pointer_nodes[k]
		var holder: Control = rec["root"]
		if holder.visible:
			var arr: TextureRect = rec["arrow"]
			arr.position.y = 42.0 + bounce
	var cbounce := sin(_dock_pointer_time * 4.4) * 3.0
	for bkey in _dock_click_bubbles:
		var brec: Dictionary = _dock_click_bubbles[bkey]
		var bholder: Control = brec["root"]
		if bholder.visible:
			bholder.position.y = -34.0 + cbounce


# ==============================================================================
# Modal de Diálogo NPC, Missões & Warper Wapi (Layout Split 3 Painéis 2010)
# ==============================================================================

func _upgrade_npc_modal_classic_layout() -> void:
	if npc_modal == null:
		return
	# Ocupa toda a viewport de forma transparente na parte superior (retrato sem recorte + 2 painéis inferiores)
	npc_modal.set_anchors_preset(Control.PRESET_FULL_RECT)
	npc_modal.offset_left = 0.0
	npc_modal.offset_top = 0.0
	npc_modal.offset_right = 0.0
	npc_modal.offset_bottom = 0.0
	npc_modal.mouse_filter = Control.MOUSE_FILTER_IGNORE

	# Oculta o antigo fundo único de janela pequena
	var old_bg := npc_modal.get_node_or_null("DialogBg")
	if old_bg != null:
		old_bg.visible = false
	var old_dscroll := npc_modal.get_node_or_null("DialogScroll")
	if old_dscroll != null:
		old_dscroll.visible = false
	var old_qscroll := npc_modal.get_node_or_null("QuestScrollModal")
	if old_qscroll != null:
		old_qscroll.visible = false
	var old_mbtns := npc_modal.get_node_or_null("ModalButtons")
	if old_mbtns != null:
		old_mbtns.visible = false
	if npc_name_label != null:
		npc_name_label.visible = false

	# 1. Retrato do NPC SEM RECORTE nascendo em altura total do canto inferior esquerdo
	portrait_frame_clip.clip_contents = false
	portrait_frame_clip.anchor_left = 0.0
	portrait_frame_clip.anchor_right = 0.0
	portrait_frame_clip.anchor_top = 1.0
	portrait_frame_clip.anchor_bottom = 1.0
	portrait_frame_clip.offset_left = 0.0
	portrait_frame_clip.offset_top = -510.0
	portrait_frame_clip.offset_right = 330.0
	portrait_frame_clip.offset_bottom = 0.0
	portrait_frame_clip.mouse_filter = Control.MOUSE_FILTER_IGNORE
	portrait_frame_clip.z_index = 2

	# 2. Coluna Centro-Esquerda: Missões Disponíveis + 2 Azulejos de Ação (Usar Loja)
	var left_col := VBoxContainer.new()
	left_col.name = "ClassicNpcLeftCol"
	left_col.anchor_left = 0.0
	left_col.anchor_right = 0.0
	left_col.anchor_top = 1.0
	left_col.anchor_bottom = 1.0
	left_col.offset_left = 312.0
	left_col.offset_top = -332.0
	left_col.offset_right = 526.0
	left_col.offset_bottom = -8.0
	left_col.add_theme_constant_override("separation", 6)
	left_col.mouse_filter = Control.MOUSE_FILTER_STOP
	left_col.z_index = 3
	npc_modal.add_child(left_col)

	var green_outer := StyleBoxFlat.new()
	green_outer.bg_color = Color(0.28, 0.39, 0.04, 0.98)
	green_outer.border_color = Color(0.86, 0.78, 0.34, 1.0)
	green_outer.set_border_width_all(3)
	green_outer.set_corner_radius_all(14)
	green_outer.content_margin_left = 8.0
	green_outer.content_margin_right = 8.0
	green_outer.content_margin_top = 8.0
	green_outer.content_margin_bottom = 8.0

	# 1.5. Painel Seletor de Recompensa ("Escolha um item de recompensa." — paridade frame_1251999)
	_npc_choice_panel = PanelContainer.new()
	_npc_choice_panel.name = "ClassicNpcRewardPicker"
	_npc_choice_panel.visible = false
	_npc_choice_panel.anchor_left = 0.0
	_npc_choice_panel.anchor_right = 0.0
	_npc_choice_panel.anchor_top = 1.0
	_npc_choice_panel.anchor_bottom = 1.0
	_npc_choice_panel.offset_left = 312.0
	_npc_choice_panel.offset_top = -432.0
	_npc_choice_panel.offset_right = 672.0
	_npc_choice_panel.offset_bottom = -338.0
	_npc_choice_panel.mouse_filter = Control.MOUSE_FILTER_STOP
	_npc_choice_panel.z_index = 4
	_npc_choice_panel.add_theme_stylebox_override("panel", green_outer)
	npc_modal.add_child(_npc_choice_panel)

	var choice_v := VBoxContainer.new()
	choice_v.add_theme_constant_override("separation", 5)
	_npc_choice_panel.add_child(choice_v)

	var choice_hdr := Label.new()
	choice_hdr.text = "Escolha um item de recompensa."
	choice_hdr.add_theme_font_override("font", FONT_UI_DISPLAY)
	choice_hdr.add_theme_font_size_override("font_size", 12)
	choice_hdr.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	choice_v.add_child(choice_hdr)

	var choice_white := PanelContainer.new()
	choice_white.size_flags_vertical = Control.SIZE_EXPAND_FILL
	var cwsb := StyleBoxFlat.new()
	cwsb.bg_color = Color(0.98, 0.99, 0.97, 1.0)
	cwsb.border_color = Color(0.75, 0.80, 0.70, 1.0)
	cwsb.set_border_width_all(1)
	cwsb.set_corner_radius_all(8)
	cwsb.content_margin_left = 8.0
	cwsb.content_margin_right = 8.0
	cwsb.content_margin_top = 5.0
	cwsb.content_margin_bottom = 5.0
	choice_white.add_theme_stylebox_override("panel", cwsb)
	choice_v.add_child(choice_white)

	_npc_choice_slots_box = HBoxContainer.new()
	_npc_choice_slots_box.add_theme_constant_override("separation", 6)
	choice_white.add_child(_npc_choice_slots_box)

	var quests_card := PanelContainer.new()
	quests_card.custom_minimum_size = Vector2(214, 218)
	quests_card.add_theme_stylebox_override("panel", green_outer)
	left_col.add_child(quests_card)

	var qcv := VBoxContainer.new()
	qcv.add_theme_constant_override("separation", 6)
	quests_card.add_child(qcv)

	var qhdr := Label.new()
	qhdr.text = "Missões Disponíveis"
	qhdr.add_theme_font_override("font", FONT_UI_DISPLAY)
	qhdr.add_theme_font_size_override("font_size", 14)
	qhdr.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	qcv.add_child(qhdr)

	var qwhite := PanelContainer.new()
	qwhite.size_flags_vertical = Control.SIZE_EXPAND_FILL
	var qwsb := StyleBoxFlat.new()
	qwsb.bg_color = Color(0.98, 0.98, 0.99, 1.0)
	qwsb.border_color = Color(0.75, 0.80, 0.70, 1.0)
	qwsb.set_border_width_all(1)
	qwsb.set_corner_radius_all(8)
	qwsb.content_margin_left = 6.0
	qwsb.content_margin_right = 6.0
	qwsb.content_margin_top = 6.0
	qwsb.content_margin_bottom = 6.0
	qwhite.add_theme_stylebox_override("panel", qwsb)
	qcv.add_child(qwhite)

	_npc_quest_slots_box = VBoxContainer.new()
	_npc_quest_slots_box.add_theme_constant_override("separation", 4)
	qwhite.add_child(_npc_quest_slots_box)

	# 2 azulejos quadrados inferiores (Usar Loja + slot secundário)
	var tiles_card := PanelContainer.new()
	tiles_card.custom_minimum_size = Vector2(214, 98)
	tiles_card.add_theme_stylebox_override("panel", green_outer)
	left_col.add_child(tiles_card)

	var th := HBoxContainer.new()
	th.alignment = BoxContainer.ALIGNMENT_CENTER
	th.add_theme_constant_override("separation", 8)
	tiles_card.add_child(th)

	_npc_shop_tile_btn = Button.new()
	_npc_shop_tile_btn.name = "UseStoreTileButton"
	_npc_shop_tile_btn.custom_minimum_size = Vector2(92, 78)
	_npc_shop_tile_btn.focus_mode = Control.FOCUS_NONE
	_npc_shop_tile_btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
	_npc_shop_tile_btn.add_theme_font_override("font", FONT_UI_DISPLAY)
	_npc_shop_tile_btn.add_theme_font_size_override("font_size", 14)
	_npc_shop_tile_btn.pressed.connect(func() -> void:
		var nid := int(_current_npc_dialog.get("npc_id", 0))
		if nid == 14:
			if _warehouse_window != null and _warehouse_window.has_method("open_for_npc"):
				_warehouse_window.open_for_npc(14)
		elif nid == 298:
			_open_cooking_modal()
		elif nid > 0 and not GameState.get_shop_for_npc(nid).is_empty():
			open_shop_for_npc(nid)
	)
	th.add_child(_npc_shop_tile_btn)

	var tile2 := Panel.new()
	tile2.custom_minimum_size = Vector2(92, 78)
	var empty_tile_sb := StyleBoxFlat.new()
	empty_tile_sb.bg_color = Color(0.58, 0.56, 0.14, 0.72)
	empty_tile_sb.border_color = Color(0.84, 0.80, 0.32, 0.90)
	empty_tile_sb.set_border_width_all(2)
	empty_tile_sb.set_corner_radius_all(8)
	tile2.add_theme_stylebox_override("panel", empty_tile_sb)
	th.add_child(tile2)

	# 3. Painel Direito Branco/Verde: Diálogo + ZED | EXP | PT. HAB. + Recompensa + Botões
	var right_card := PanelContainer.new()
	right_card.name = "ClassicNpcRightPanel"
	right_card.anchor_left = 0.0
	right_card.anchor_right = 1.0
	right_card.anchor_top = 1.0
	right_card.anchor_bottom = 1.0
	right_card.offset_left = 534.0
	right_card.offset_top = -332.0
	right_card.offset_right = -8.0
	right_card.offset_bottom = -8.0
	right_card.mouse_filter = Control.MOUSE_FILTER_STOP
	right_card.z_index = 3
	right_card.add_theme_stylebox_override("panel", green_outer)
	npc_modal.add_child(right_card)

	var right_white := PanelContainer.new()
	var rwsb := StyleBoxFlat.new()
	rwsb.bg_color = Color(0.99, 0.99, 1.0, 1.0)
	rwsb.border_color = Color(0.86, 0.88, 0.84, 1.0)
	rwsb.set_border_width_all(4)
	rwsb.set_corner_radius_all(10)
	rwsb.content_margin_left = 16.0
	rwsb.content_margin_right = 16.0
	rwsb.content_margin_top = 14.0
	rwsb.content_margin_bottom = 12.0
	right_white.add_theme_stylebox_override("panel", rwsb)
	right_card.add_child(right_white)

	var rv := VBoxContainer.new()
	rv.add_theme_constant_override("separation", 8)
	right_white.add_child(rv)

	# Reparenta NpcDialogLabel & NpcQuestDetail no topo branco com texto escuro limpo
	var text_scroll := ScrollContainer.new()
	text_scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
	text_scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	rv.add_child(text_scroll)

	var text_v := VBoxContainer.new()
	text_v.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	text_v.add_theme_constant_override("separation", 5)
	text_scroll.add_child(text_v)

	# Cabeçalho de entrega de missão: "Missão Concluída!!!" (laranja) + "Escolha a conversa abaixo" (azul) — frame_1251999 / frame_1266001
	_npc_state_banner_lbl = Label.new()
	_npc_state_banner_lbl.visible = false
	_npc_state_banner_lbl.text = "Missão Concluída!!!"
	_npc_state_banner_lbl.add_theme_font_override("font", FONT_UI_DISPLAY)
	_npc_state_banner_lbl.add_theme_font_size_override("font_size", 14)
	_npc_state_banner_lbl.add_theme_color_override("font_color", Color(0.95, 0.45, 0.04, 1.0))
	text_v.add_child(_npc_state_banner_lbl)

	_npc_state_sub_lbl = Label.new()
	_npc_state_sub_lbl.visible = false
	_npc_state_sub_lbl.text = "Escolha a conversa abaixo"
	_npc_state_sub_lbl.add_theme_font_override("font", FONT_UI_BOLD)
	_npc_state_sub_lbl.add_theme_font_size_override("font_size", 11)
	_npc_state_sub_lbl.add_theme_color_override("font_color", Color(0.14, 0.38, 0.82, 1.0))
	text_v.add_child(_npc_state_sub_lbl)

	if npc_dialog_label.get_parent() != null:
		npc_dialog_label.get_parent().remove_child(npc_dialog_label)
	npc_dialog_label.add_theme_font_override("font", FONT_UI_REG)
	npc_dialog_label.add_theme_font_size_override("font_size", 12)
	npc_dialog_label.add_theme_color_override("font_color", Color(0.08, 0.08, 0.10, 1.0))
	npc_dialog_label.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	text_v.add_child(npc_dialog_label)

	if npc_quest_detail.get_parent() != null:
		npc_quest_detail.get_parent().remove_child(npc_quest_detail)
	npc_quest_detail.add_theme_font_override("font", FONT_UI_REG)
	npc_quest_detail.add_theme_font_size_override("font_size", 11)
	npc_quest_detail.add_theme_color_override("font_color", Color(0.18, 0.18, 0.22, 1.0))
	npc_quest_detail.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	text_v.add_child(npc_quest_detail)

	# Divisor pontilhado 1
	var dot1 := Label.new()
	dot1.text = "•  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •  •"
	dot1.add_theme_font_size_override("font_size", 10)
	dot1.add_theme_color_override("font_color", Color(0.78, 0.80, 0.82, 1.0))
	dot1.clip_text = true
	rv.add_child(dot1)

	# Linha ZED | EXP | PT. HAB.
	var rew_stats := HBoxContainer.new()
	rew_stats.add_theme_constant_override("separation", 18)
	_npc_reward_zed_lbl = _make_npc_reward_label("ZED |  —")
	_npc_reward_exp_lbl = _make_npc_reward_label("EXP |  —")
	_npc_reward_sp_lbl = _make_npc_reward_label("PT. HAB. |  —")
	rew_stats.add_child(_npc_reward_zed_lbl)
	rew_stats.add_child(_npc_reward_exp_lbl)
	rew_stats.add_child(_npc_reward_sp_lbl)
	rv.add_child(rew_stats)

	# Seção Recompensa (itens)
	var rew_row := HBoxContainer.new()
	rew_row.custom_minimum_size = Vector2(0, 32)
	rew_row.add_theme_constant_override("separation", 10)
	var rew_tag := Label.new()
	rew_tag.text = "Recompensa"
	rew_tag.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	rew_tag.add_theme_font_override("font", FONT_UI_BOLD)
	rew_tag.add_theme_font_size_override("font_size", 12)
	rew_tag.add_theme_color_override("font_color", Color(0.08, 0.08, 0.10, 1.0))
	rew_row.add_child(rew_tag)
	_npc_reward_items_row = HBoxContainer.new()
	_npc_reward_items_row.add_theme_constant_override("separation", 8)
	_npc_reward_items_row.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	rew_row.add_child(_npc_reward_items_row)
	rv.add_child(rew_row)

	# Divisor pontilhado 2
	var dot2 := dot1.duplicate()
	rv.add_child(dot2)

	# Linha de botões inferiores (Aceitar/Concluir à esquerda, Fechar à direita)
	var bot_row := HBoxContainer.new()
	bot_row.alignment = BoxContainer.ALIGNMENT_CENTER
	bot_row.add_theme_constant_override("separation", 42)
	rv.add_child(bot_row)

	var left_action_slot := Control.new()
	left_action_slot.custom_minimum_size = Vector2(138, 36)
	bot_row.add_child(left_action_slot)

	_npc_action_placeholder = Panel.new()
	_npc_action_placeholder.set_anchors_preset(Control.PRESET_FULL_RECT)
	var ph_sb := StyleBoxFlat.new()
	ph_sb.bg_color = Color(0.98, 0.98, 0.99, 1.0)
	ph_sb.border_color = Color(0.84, 0.86, 0.84, 1.0)
	ph_sb.set_border_width_all(2)
	ph_sb.set_corner_radius_all(10)
	_npc_action_placeholder.add_theme_stylebox_override("panel", ph_sb)
	left_action_slot.add_child(_npc_action_placeholder)

	var lime_btn_sb := StyleBoxFlat.new()
	lime_btn_sb.bg_color = Color(0.76, 0.84, 0.14, 1.0)
	lime_btn_sb.border_color = Color(0.45, 0.56, 0.06, 1.0)
	lime_btn_sb.set_border_width_all(2)
	lime_btn_sb.set_corner_radius_all(10)
	var lime_btn_hov := lime_btn_sb.duplicate()
	lime_btn_hov.bg_color = Color(0.84, 0.92, 0.22, 1.0)

	# Botão laranja vibrante "Receber Missão" (frame_1295006) e dourado-laranja "Concluir Missão" (frame_1251999)
	var orange_btn_sb := StyleBoxFlat.new()
	orange_btn_sb.bg_color = Color(0.96, 0.52, 0.08, 1.0)
	orange_btn_sb.border_color = Color(0.68, 0.28, 0.02, 1.0)
	orange_btn_sb.set_border_width_all(2)
	orange_btn_sb.set_corner_radius_all(10)
	var orange_btn_hov := orange_btn_sb.duplicate()
	orange_btn_hov.bg_color = Color(1.0, 0.62, 0.16, 1.0)

	var gold_btn_sb := StyleBoxFlat.new()
	gold_btn_sb.bg_color = Color(1.0, 0.72, 0.12, 1.0)
	gold_btn_sb.border_color = Color(0.84, 0.38, 0.02, 1.0)
	gold_btn_sb.set_border_width_all(2)
	gold_btn_sb.set_corner_radius_all(10)
	var gold_btn_hov := gold_btn_sb.duplicate()
	gold_btn_hov.bg_color = Color(1.0, 0.82, 0.26, 1.0)

	accept_quest_button.text = "Receber Missão"
	complete_quest_button.text = "Concluir Missão"
	close_npc_button.text = "Fechar"

	for btn_ref in [accept_quest_button, complete_quest_button]:
		if btn_ref.get_parent() != null:
			btn_ref.get_parent().remove_child(btn_ref)
		btn_ref.set_anchors_preset(Control.PRESET_FULL_RECT)
		btn_ref.offset_left = 0
		btn_ref.offset_top = 0
		btn_ref.offset_right = 0
		btn_ref.offset_bottom = 0
		var b_norm: StyleBoxFlat = gold_btn_sb if btn_ref == complete_quest_button else orange_btn_sb
		var b_hov: StyleBoxFlat = gold_btn_hov if btn_ref == complete_quest_button else orange_btn_hov
		btn_ref.add_theme_stylebox_override("normal", b_norm)
		btn_ref.add_theme_stylebox_override("hover", b_hov)
		btn_ref.add_theme_stylebox_override("pressed", b_hov)
		btn_ref.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		btn_ref.add_theme_color_override("font_outline_color", Color(0.45, 0.16, 0.01, 0.98))
		btn_ref.add_theme_constant_override("outline_size", 3)
		btn_ref.add_theme_font_size_override("font_size", 13)
		left_action_slot.add_child(btn_ref)

	if close_npc_button.get_parent() != null:
		close_npc_button.get_parent().remove_child(close_npc_button)
	close_npc_button.custom_minimum_size = Vector2(138, 36)
	close_npc_button.add_theme_stylebox_override("normal", lime_btn_sb)
	close_npc_button.add_theme_stylebox_override("hover", lime_btn_hov)
	close_npc_button.add_theme_stylebox_override("pressed", lime_btn_hov)
	close_npc_button.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	close_npc_button.add_theme_color_override("font_outline_color", Color(0.24, 0.30, 0.02, 0.95))
	close_npc_button.add_theme_constant_override("outline_size", 3)
	close_npc_button.add_theme_font_size_override("font_size", 13)
	bot_row.add_child(close_npc_button)

	# Reposiciona o botão X laranja no canto superior direito do painel branco
	if close_npc_x_button.get_parent() != null:
		close_npc_x_button.get_parent().remove_child(close_npc_x_button)
	close_npc_x_button.anchor_left = 1.0
	close_npc_x_button.anchor_right = 1.0
	close_npc_x_button.anchor_top = 1.0
	close_npc_x_button.anchor_bottom = 1.0
	close_npc_x_button.offset_left = -38.0
	close_npc_x_button.offset_top = -336.0
	close_npc_x_button.offset_right = -10.0
	close_npc_x_button.offset_bottom = -308.0
	close_npc_x_button.z_index = 6
	npc_modal.add_child(close_npc_x_button)


func _make_npc_reward_label(txt: String) -> Label:
	var l := Label.new()
	l.text = txt
	l.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	l.add_theme_font_override("font", FONT_UI_BOLD)
	l.add_theme_font_size_override("font_size", 11)
	l.add_theme_color_override("font_color", Color(0.10, 0.10, 0.14, 1.0))
	return l


func _close_npc_modal() -> void:
	if _shop_window != null and _shop_window.has_method("is_open") and _shop_window.is_open():
		_shop_window.close_window()
	if npc_modal.visible:
		npc_modal.visible = false
		AudioManager.play_sfx("ui_popup_close")


func _style_quest_offer_button(btn: Button, selected: bool) -> void:
	btn.custom_minimum_size = Vector2(0, 24)
	btn.add_theme_font_override("font", FONT_UI_BOLD)
	btn.add_theme_font_size_override("font_size", 10)
	btn.add_theme_color_override("font_color", Color(0.06, 0.24, 0.68, 1.0) if selected else Color(0.12, 0.14, 0.18, 1.0))
	btn.add_theme_color_override("font_hover_color", Color(0.06, 0.24, 0.68, 1.0))
	btn.add_theme_color_override("font_pressed_color", Color(0.04, 0.18, 0.56, 1.0))
	btn.add_theme_constant_override("outline_size", 0)

	var pill_norm := StyleBoxFlat.new()
	pill_norm.bg_color = Color(0.95, 0.96, 0.97, 1.0)
	pill_norm.border_color = Color(0.84, 0.86, 0.88, 1.0)
	pill_norm.set_border_width_all(1)
	pill_norm.set_corner_radius_all(12)
	pill_norm.content_margin_left = 10.0
	pill_norm.content_margin_right = 8.0

	var pill_sel := StyleBoxFlat.new()
	pill_sel.bg_color = Color(1.0, 1.0, 1.0, 1.0)
	pill_sel.border_color = Color(0.88, 0.12, 0.12, 1.0) # Borda vermelha clássica 2010 (frame_297806)
	pill_sel.set_border_width_all(2)
	pill_sel.set_corner_radius_all(12)
	pill_sel.content_margin_left = 10.0
	pill_sel.content_margin_right = 8.0

	btn.add_theme_stylebox_override("normal", pill_sel if selected else pill_norm)
	btn.add_theme_stylebox_override("hover", pill_sel if selected else pill_norm)
	btn.add_theme_stylebox_override("pressed", pill_sel)
	btn.add_theme_stylebox_override("focus", pill_sel if selected else pill_norm)


func _fit_npc_portrait(_npc_id: int, tex: Texture2D, _portrait_path: String = "") -> void:
	npc_portrait.texture = tex
	npc_portrait.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
	if tex == null:
		npc_portrait.visible = false
		return
	npc_portrait.visible = true
	var tex_size := tex.get_size()
	if tex_size.x <= 0.0 or tex_size.y <= 0.0:
		return
	# Retrato em altura total nascendo do canto inferior esquerdo sem recorte (frame_297806 / frame_658393 / frame_670895)
	var target_h := 486.0
	var aspect := tex_size.x / tex_size.y
	var target_w := minf(390.0, target_h * aspect)
	target_h = target_w / aspect
	npc_portrait.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	npc_portrait.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT
	npc_portrait.size = Vector2(target_w, target_h)
	npc_portrait.position = Vector2(0.0, 510.0 - target_h)


func _style_npc_shop_tile(is_merchant: bool, npc_id: int = 0) -> void:
	if _npc_shop_tile_btn == null:
		return
	var is_warehouse := (npc_id == 14)
	var is_cook := (npc_id == 298)
	var active := is_merchant or is_cook or is_warehouse
	_npc_shop_tile_btn.disabled = not active
	if active:
		# Serin (14): "Usar Armazém" (frame_7295068); Chef Tom (298): "Aprender Culinária" (frame_3250859); mercadores: "Usar Loja"
		if is_warehouse:
			_npc_shop_tile_btn.text = "Usar\nArmazém"
		elif is_cook:
			_npc_shop_tile_btn.text = "Aprender\nCulinária"
		else:
			_npc_shop_tile_btn.text = "Usar\nLoja"
		_npc_shop_tile_btn.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
		_npc_shop_tile_btn.add_theme_color_override("font_outline_color", Color(0.55, 0.24, 0.02, 1.0))
		_npc_shop_tile_btn.add_theme_constant_override("outline_size", 3)
		var on_sb := StyleBoxFlat.new()
		on_sb.bg_color = Color(0.96, 0.56, 0.06, 1.0)
		on_sb.border_color = Color(1.0, 0.88, 0.34, 1.0)
		on_sb.set_border_width_all(2)
		on_sb.set_corner_radius_all(8)
		var on_h := on_sb.duplicate()
		on_h.bg_color = Color(1.0, 0.66, 0.14, 1.0)
		_npc_shop_tile_btn.add_theme_stylebox_override("normal", on_sb)
		_npc_shop_tile_btn.add_theme_stylebox_override("hover", on_h)
		_npc_shop_tile_btn.add_theme_stylebox_override("pressed", on_h)
	else:
		_npc_shop_tile_btn.text = ""
		var off_sb := StyleBoxFlat.new()
		off_sb.bg_color = Color(0.58, 0.56, 0.14, 0.72)
		off_sb.border_color = Color(0.84, 0.80, 0.32, 0.90)
		off_sb.set_border_width_all(2)
		off_sb.set_corner_radius_all(8)
		_npc_shop_tile_btn.add_theme_stylebox_override("normal", off_sb)
		_npc_shop_tile_btn.add_theme_stylebox_override("disabled", off_sb)


func _mount_cooking_modal(root_ctrl: Node) -> void:
	_cooking_modal = PanelContainer.new()
	_cooking_modal.name = "ChefTomCookingModal"
	_cooking_modal.visible = false
	_cooking_modal.anchor_left = 0.5
	_cooking_modal.anchor_right = 0.5
	_cooking_modal.anchor_top = 0.5
	_cooking_modal.anchor_bottom = 0.5
	_cooking_modal.offset_left = -205.0
	_cooking_modal.offset_top = -170.0
	_cooking_modal.offset_right = 205.0
	_cooking_modal.offset_bottom = 140.0
	_cooking_modal.z_index = 26
	var sb := StyleBoxFlat.new()
	sb.bg_color = Color(0.97, 0.95, 0.90, 0.98)
	sb.border_color = Color(0.52, 0.28, 0.08, 1.0)
	sb.set_border_width_all(3)
	sb.set_corner_radius_all(10)
	sb.content_margin_left = 12.0
	sb.content_margin_right = 12.0
	sb.content_margin_top = 10.0
	sb.content_margin_bottom = 10.0
	_cooking_modal.add_theme_stylebox_override("panel", sb)
	root_ctrl.add_child(_cooking_modal)

	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 8)
	_cooking_modal.add_child(v)

	var hdr := HBoxContainer.new()
	var title := Label.new()
	title.text = "Culinária do Chef Tom (0 Zed)"
	title.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	title.add_theme_font_override("font", FONT_UI_DISPLAY)
	title.add_theme_font_size_override("font_size", 14)
	title.add_theme_color_override("font_color", Color(0.68, 0.28, 0.04, 1.0))
	hdr.add_child(title)
	var xbtn := Button.new()
	xbtn.text = "✕"
	xbtn.custom_minimum_size = Vector2(26, 24)
	xbtn.focus_mode = Control.FOCUS_NONE
	xbtn.pressed.connect(_close_cooking_modal)
	hdr.add_child(xbtn)
	v.add_child(hdr)

	var scroll := ScrollContainer.new()
	scroll.size_flags_vertical = Control.SIZE_EXPAND_FILL
	scroll.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	v.add_child(scroll)

	_cooking_list_box = VBoxContainer.new()
	_cooking_list_box.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_cooking_list_box.add_theme_constant_override("separation", 6)
	scroll.add_child(_cooking_list_box)


func _open_cooking_modal() -> void:
	if _cooking_modal == null or _cooking_list_box == null:
		return
	for c in _cooking_list_box.get_children():
		c.queue_free()

	var recipes: Array[Dictionary] = [
		{"recipe_id": 362, "title": "Salada Fresca (×10)", "mats": [{"item_id": 115, "count": 5}, {"item_id": 434, "count": 5}]},
		{"recipe_id": 4488, "title": "Bolo de Morango (×12)", "mats": [{"item_id": 452, "count": 15}, {"item_id": 4498, "count": 5}]},
	]
	for rec in recipes:
		var rid := int(rec["recipe_id"])
		var card := PanelContainer.new()
		var csb := StyleBoxFlat.new()
		csb.bg_color = Color(1.0, 1.0, 1.0, 1.0)
		csb.border_color = Color(0.84, 0.72, 0.46, 1.0)
		csb.set_border_width_all(1)
		csb.set_corner_radius_all(6)
		csb.content_margin_left = 8.0
		csb.content_margin_right = 8.0
		csb.content_margin_top = 6.0
		csb.content_margin_bottom = 6.0
		card.add_theme_stylebox_override("panel", csb)

		var row := HBoxContainer.new()
		row.add_theme_constant_override("separation", 8)
		card.add_child(row)

		var info_v := VBoxContainer.new()
		info_v.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		var rlbl := Label.new()
		rlbl.text = str(rec["title"])
		rlbl.add_theme_font_override("font", FONT_UI_BOLD)
		rlbl.add_theme_font_size_override("font_size", 11)
		rlbl.add_theme_color_override("font_color", Color(0.14, 0.12, 0.10, 1.0))
		info_v.add_child(rlbl)

		var mat_parts: PackedStringArray = []
		var can_cook := true
		for m in rec["mats"]:
			var mid := int(m["item_id"])
			var need := int(m["count"])
			var have := GameState.get_item_count(mid)
			if have < need:
				can_cook = false
			var mname := str(GameState.items_catalog.get(mid, {}).get("name_ptbr", "Ingrediente #%d" % mid))
			mat_parts.append("%s (%d/%d)" % [mname, have, need])
		var mlbl := Label.new()
		mlbl.text = "Ingredientes: " + ", ".join(mat_parts)
		mlbl.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		mlbl.add_theme_font_override("font", FONT_UI_REG)
		mlbl.add_theme_font_size_override("font_size", 10)
		mlbl.add_theme_color_override("font_color", Color(0.14, 0.48, 0.18, 1.0) if can_cook else Color(0.54, 0.30, 0.24, 1.0))
		info_v.add_child(mlbl)
		row.add_child(info_v)

		var cbtn := Button.new()
		cbtn.text = "Cozinhar"
		cbtn.custom_minimum_size = Vector2(78, 28)
		cbtn.focus_mode = Control.FOCUS_NONE
		cbtn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var cap_rid := rid
		cbtn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			if NetworkClient.is_ws_connected():
				NetworkClient.send_message("craft.make", {"mode": "cook", "recipe_item_id": cap_rid, "npc_id": 298})
			else:
				GameState.append_notice("info", "Receita culinária #%d enviada ao Chef Tom." % cap_rid)
		)
		row.add_child(cbtn)
		_cooking_list_box.add_child(card)

	_cooking_modal.visible = true
	_cooking_modal.move_to_front()
	AudioManager.play_sfx("ui_popup_open")


func _close_cooking_modal() -> void:
	if _cooking_modal != null and _cooking_modal.visible:
		_cooking_modal.visible = false
		AudioManager.play_sfx("ui_popup_close")


func _on_npc_dialog(payload: Dictionary) -> void:
	var was_open := npc_modal.visible
	_current_npc_dialog = payload
	_selected_quest_offer = {}
	_quest_offer_buttons.clear()
	_warper_route_buttons.clear()

	var npc_id := int(payload.get("npc_id", 0))
	var quests_check: Array = payload.get("quests", [])
	var warper_routes_check: Variant = payload.get("warper_routes", [])
	# Paridade 2010 (frame_3506903 / frame_3508903): NPCs Warper (Wapi 442/553) abrem a janela independente "Viajar para outro mapa"
	if warper_routes_check is Array and not (warper_routes_check as Array).is_empty() and quests_check.is_empty():
		if _warper_window != null and _warper_window.has_method("open_for_dialog"):
			npc_modal.visible = false
			_warper_window.open_for_dialog(payload, _format_area_display_name())
			return
	var shop_def := GameState.get_shop_for_npc(npc_id)
	var is_merchant := not shop_def.is_empty()
	_style_npc_shop_tile(is_merchant, npc_id)
	if _open_shop_btn != null:
		_open_shop_btn.visible = is_merchant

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

	var list_host: VBoxContainer = _npc_quest_slots_box if _npc_quest_slots_box != null else npc_quest_buttons
	for child in list_host.get_children():
		child.queue_free()

	var filled_rows := 0

	# Rotas de Teleporte (Warper Wapi 442 e transportadores)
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
			wbtn.text = ("✦ %s · Nv.%d · %s Z" % [dest_name, req_lv, _format_thousands(cost_zed)]) if req_lv > 0 else ("✦ %s · %s Z" % [dest_name, _format_thousands(cost_zed)])
			_style_quest_offer_button(wbtn, false)
			if not (player_lv >= req_lv and player_zed >= cost_zed):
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
			list_host.add_child(wbtn)
			_warper_route_buttons.append(wbtn)
			filled_rows += 1

	var quests: Array = quests_check
	for idx in range(quests.size()):
		var q: Variant = quests[idx]
		if not (q is Dictionary):
			continue
		var btn := Button.new()
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		var qname := str(q.get("name", "Missão"))
		var status := str(q.get("status", "available"))
		btn.text = ("✓ " + qname) if status == "completed" else qname
		btn.alignment = HORIZONTAL_ALIGNMENT_LEFT
		btn.clip_text = true
		_style_quest_offer_button(btn, false)
		var captured_q: Dictionary = q
		var captured_btn := btn
		btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_select_quest_offer(captured_q, captured_btn)
		)
		list_host.add_child(btn)
		_quest_offer_buttons.append(btn)
		filled_rows += 1

	# Preenche até 6 linhas com pílulas brancas vazias (paridade visual frame_297806 / frame_658393)
	for _pad in range(maxi(0, 6 - filled_rows)):
		var empty_pill := Panel.new()
		empty_pill.custom_minimum_size = Vector2(0, 23)
		var ep_sb := StyleBoxFlat.new()
		ep_sb.bg_color = Color(0.92, 0.93, 0.94, 0.95)
		ep_sb.border_color = Color(0.84, 0.85, 0.87, 0.90)
		ep_sb.set_border_width_all(1)
		ep_sb.set_corner_radius_all(11)
		empty_pill.add_theme_stylebox_override("panel", ep_sb)
		list_host.add_child(empty_pill)

	if not quests.is_empty() and quests[0] is Dictionary:
		var first_btn: Button = _quest_offer_buttons[0] if not _quest_offer_buttons.is_empty() else null
		_select_quest_offer(quests[0], first_btn)
	elif not warper_routes.is_empty():
		if _npc_state_banner_lbl != null:
			_npc_state_banner_lbl.visible = false
		if _npc_state_sub_lbl != null:
			_npc_state_sub_lbl.visible = false
		npc_quest_detail.text = "Escolha um destino à esquerda para se teleportar."
		_update_npc_rewards_display({})
		accept_quest_button.visible = false
		complete_quest_button.visible = false
		if _npc_action_placeholder != null:
			_npc_action_placeholder.visible = true
	else:
		if _npc_state_banner_lbl != null:
			_npc_state_banner_lbl.visible = false
		if _npc_state_sub_lbl != null:
			_npc_state_sub_lbl.visible = false
		npc_quest_detail.text = ""
		_update_npc_rewards_display({})
		accept_quest_button.visible = false
		complete_quest_button.visible = false
		if _npc_action_placeholder != null:
			_npc_action_placeholder.visible = true

	_quest_click_callout_pending = false
	_refresh_dock_pointers_visibility()
	npc_modal.visible = true
	if not was_open:
		AudioManager.play_sfx("ui_popup_open")


func _update_npc_rewards_display(offer: Dictionary) -> void:
	if _npc_reward_zed_lbl == null:
		return
	for c in _npc_reward_items_row.get_children():
		c.queue_free()

	var qid := int(offer.get("quest_id", 0))
	var rew: Dictionary = {}
	if offer.get("rewards") is Dictionary:
		rew = offer["rewards"]
	elif qid > 0 and GameState.quests_by_id.has(qid) and GameState.quests_by_id[qid].get("rewards") is Dictionary:
		rew = GameState.quests_by_id[qid]["rewards"]

	var zed_v := int(offer.get("reward_zed", rew.get("zed", 0)))
	var exp_v := int(offer.get("reward_exp", rew.get("exp", 0)))
	var sp_v := int(offer.get("reward_sp", rew.get("skill_points", rew.get("sp", 0))))

	_npc_reward_zed_lbl.text = "ZED |  %s" % (_format_thousands(zed_v) if zed_v > 0 else "")
	_npc_reward_exp_lbl.text = "EXP |  %s" % (_format_thousands(exp_v) if exp_v > 0 else "")
	_npc_reward_sp_lbl.text = "PT. HAB. |  %s" % (str(sp_v) if sp_v > 0 else "")

	# Recompensas fixas: prioriza fixed_rewards (#48) e cai para rewards.items
	var fixed_arr: Array = []
	if offer.get("fixed_rewards") is Array and not (offer["fixed_rewards"] as Array).is_empty():
		fixed_arr = offer["fixed_rewards"]
	elif rew.get("items") is Array:
		fixed_arr = rew["items"]

	for it_v in fixed_arr:
		if not (it_v is Dictionary):
			continue
		var iid := int(it_v.get("item_id", 0))
		var amt := maxi(1, int(it_v.get("amount", 1)))
		var nm := str(it_v.get("name", it_v.get("name_ptbr", "")))
		if nm.is_empty() and GameState.items_catalog.has(iid):
			nm = str(GameState.items_catalog[iid].get("name_ptbr", "Item #%d" % iid))
		if nm.is_empty():
			nm = "Item #%d" % iid
		var chip := PanelContainer.new()
		var csb := StyleBoxFlat.new()
		csb.bg_color = Color(0.94, 0.96, 0.92, 1.0)
		csb.border_color = Color(0.62, 0.72, 0.50, 1.0)
		csb.set_border_width_all(1)
		csb.set_corner_radius_all(6)
		csb.content_margin_left = 6.0
		csb.content_margin_right = 6.0
		csb.content_margin_top = 2.0
		csb.content_margin_bottom = 2.0
		chip.add_theme_stylebox_override("panel", csb)
		var ch := HBoxContainer.new()
		ch.add_theme_constant_override("separation", 4)
		var ic_tex := _resolve_reward_item_icon(iid)
		if ic_tex != null:
			var ic := TextureRect.new()
			ic.texture = ic_tex
			ic.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
			ic.custom_minimum_size = Vector2(20, 20)
			ic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			ic.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			ch.add_child(ic)
		var rl := Label.new()
		rl.text = "%s ×%d" % [nm, amt]
		rl.add_theme_font_override("font", FONT_UI_BOLD)
		rl.add_theme_font_size_override("font_size", 10)
		rl.add_theme_color_override("font_color", Color(0.14, 0.16, 0.14, 1.0))
		ch.add_child(rl)
		chip.add_child(ch)
		_npc_reward_items_row.add_child(chip)

	# Recompensas selecionáveis: choice_rewards (#48) / rewards.choose_items
	var choices_arr: Array = []
	if offer.get("choice_rewards") is Array and not (offer["choice_rewards"] as Array).is_empty():
		choices_arr = offer["choice_rewards"]
	elif rew.get("choose_items") is Array and not (rew["choose_items"] as Array).is_empty():
		choices_arr = rew["choose_items"]
	_populate_npc_choice_rewards(choices_arr)


func _resolve_reward_item_icon(item_id: int) -> Texture2D:
	if item_id <= 0:
		return null
	if GameState.items_catalog.has(item_id):
		var ipath := str(GameState.items_catalog[item_id].get("icon_path", GameState.items_catalog[item_id].get("icon", "")))
		if not ipath.is_empty() and ResourceLoader.exists(ipath):
			return load(ipath) as Texture2D
	if ResourceLoader.exists("res://scripts/ui/item_catalog.gd"):
		var icat: Variant = load("res://scripts/ui/item_catalog.gd")
		if icat != null and icat.has_method("get_icon"):
			return icat.get_icon(item_id) as Texture2D
	return null


func _populate_npc_choice_rewards(choices: Array) -> void:
	_current_choice_rewards = choices.duplicate()
	_npc_choice_slot_panels.clear()
	_selected_reward_index = 0
	if _npc_choice_panel == null or _npc_choice_slots_box == null:
		return
	for c in _npc_choice_slots_box.get_children():
		c.queue_free()
	if _current_choice_rewards.is_empty():
		_npc_choice_panel.visible = false
		return

	_npc_choice_panel.visible = true
	for idx in range(_current_choice_rewards.size()):
		var entry_v: Variant = _current_choice_rewards[idx]
		if not (entry_v is Dictionary):
			continue
		var entry: Dictionary = entry_v
		var iid := int(entry.get("item_id", 0))
		var amt := maxi(1, int(entry.get("amount", 1)))
		var nm := str(entry.get("name", entry.get("name_ptbr", "")))
		if nm.is_empty() and GameState.items_catalog.has(iid):
			nm = str(GameState.items_catalog[iid].get("name_ptbr", "Item #%d" % iid))
		if nm.is_empty():
			nm = "Item #%d" % iid

		var slot_panel := PanelContainer.new()
		slot_panel.custom_minimum_size = Vector2(40, 40)
		slot_panel.mouse_filter = Control.MOUSE_FILTER_STOP
		slot_panel.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		slot_panel.tooltip_text = "%s ×%d — Clique para selecionar como recompensa" % [nm, amt]

		var btn := Button.new()
		btn.flat = true
		btn.set_anchors_preset(Control.PRESET_FULL_RECT)
		btn.focus_mode = Control.FOCUS_NONE
		btn.mouse_default_cursor_shape = Control.CURSOR_POINTING_HAND
		btn.tooltip_text = slot_panel.tooltip_text
		var ic_tex := _resolve_reward_item_icon(iid)
		if ic_tex != null:
			var tr := TextureRect.new()
			tr.texture = ic_tex
			tr.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
			tr.set_anchors_preset(Control.PRESET_FULL_RECT)
			tr.offset_left = 4
			tr.offset_top = 4
			tr.offset_right = -4
			tr.offset_bottom = -4
			tr.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
			tr.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
			tr.mouse_filter = Control.MOUSE_FILTER_IGNORE
			btn.add_child(tr)
		else:
			btn.text = nm.left(3)
			btn.add_theme_font_size_override("font_size", 9)
		if amt > 1:
			var ql := Label.new()
			ql.text = str(amt)
			ql.position = Vector2(20, 22)
			ql.size = Vector2(16, 14)
			ql.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
			ql.add_theme_font_override("font", FONT_UI_BOLD)
			ql.add_theme_font_size_override("font_size", 9)
			ql.add_theme_color_override("font_color", Color.WHITE)
			ql.add_theme_color_override("font_outline_color", Color.BLACK)
			ql.add_theme_constant_override("outline_size", 2)
			ql.mouse_filter = Control.MOUSE_FILTER_IGNORE
			btn.add_child(ql)
		var cap_idx := idx
		btn.pressed.connect(func() -> void:
			AudioManager.play_sfx("ui_click")
			_select_reward_choice(cap_idx)
		)
		slot_panel.add_child(btn)
		_npc_choice_slots_box.add_child(slot_panel)
		_npc_choice_slot_panels.append(slot_panel)

	_select_reward_choice(0)


func _select_reward_choice(idx: int) -> void:
	if _current_choice_rewards.is_empty():
		_selected_reward_index = 0
		return
	_selected_reward_index = clampi(idx, 0, _current_choice_rewards.size() - 1)
	for i in range(_npc_choice_slot_panels.size()):
		var p: PanelContainer = _npc_choice_slot_panels[i]
		if not is_instance_valid(p):
			continue
		var selected := (i == _selected_reward_index)
		var sb := StyleBoxFlat.new()
		sb.bg_color = Color(1.0, 0.96, 0.86, 1.0) if selected else Color(0.92, 0.93, 0.95, 1.0)
		sb.border_color = Color(1.0, 0.56, 0.08, 1.0) if selected else Color(0.68, 0.72, 0.66, 1.0)
		sb.set_border_width_all(3 if selected else 1)
		sb.set_corner_radius_all(6)
		p.add_theme_stylebox_override("panel", sb)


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
	var can_complete := bool(offer.get("can_complete", false))
	var is_in_progress := (status == "active" and not can_complete)

	if _npc_state_banner_lbl != null:
		if can_complete:
			_npc_state_banner_lbl.text = "Missão Concluída!!!"
			_npc_state_banner_lbl.add_theme_color_override("font_color", Color(0.95, 0.45, 0.04, 1.0))
			_npc_state_banner_lbl.visible = true
		elif is_in_progress:
			# Paridade 2010 (frame_3211851): cabeçalho azul celeste "Missão em Andamento >>>"
			_npc_state_banner_lbl.text = "Missão em Andamento >>>"
			_npc_state_banner_lbl.add_theme_color_override("font_color", Color(0.24, 0.68, 0.98, 1.0))
			_npc_state_banner_lbl.visible = true
		else:
			_npc_state_banner_lbl.visible = false
	if _npc_state_sub_lbl != null:
		_npc_state_sub_lbl.visible = can_complete or is_in_progress

	var parts: PackedStringArray = []
	for d in dialog_arr:
		parts.append(str(d))
	if not summary.is_empty():
		parts.append(summary)
	if status == "active" and not can_complete:
		parts.append("Progresso: %s (%d/%d)" % [qname, prog, req])
	elif status == "completed":
		parts.append("(Missão já concluída)")
	npc_quest_detail.text = "\n".join(parts)
	_update_npc_rewards_display(offer)

	accept_quest_button.visible = bool(offer.get("can_accept", false))
	complete_quest_button.visible = can_complete
	if _npc_action_placeholder != null:
		_npc_action_placeholder.visible = not (accept_quest_button.visible or complete_quest_button.visible)


func _on_accept_quest_pressed() -> void:
	if _selected_quest_offer.is_empty():
		return
	var qid := int(_selected_quest_offer.get("quest_id", 0))
	var npc_id := int(_current_npc_dialog.get("npc_id", 0))
	var qname := str(_selected_quest_offer.get("name", "Missão"))
	if qid > 0:
		AudioManager.play_sfx("quest_accept")
		world_vfx_requested.emit("quest_start", qname)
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
		if not _current_choice_rewards.is_empty():
			NetworkClient.send_message("quest.complete", {
				"quest_id": qid,
				"npc_id": npc_id,
				"reward_index": _selected_reward_index,
				"choice_index": _selected_reward_index,
			})
		else:
			NetworkClient.send_quest_complete(qid, npc_id)
		npc_modal.visible = false


func _mount_quest_progress_toast() -> void:
	var root_ctrl := get_node_or_null("Root") as Control
	if root_ctrl == null:
		return
	# Paridade 2010 (frame_4869638): toast central branco com contorno preto "<Título> : <Alvo> (<cur>/<req>)"
	_quest_progress_toast_label = Label.new()
	_quest_progress_toast_label.name = "QuestProgressToastLabel"
	_quest_progress_toast_label.visible = false
	_quest_progress_toast_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_quest_progress_toast_label.anchor_left = 0.5
	_quest_progress_toast_label.anchor_right = 0.5
	_quest_progress_toast_label.offset_left = -320.0
	_quest_progress_toast_label.offset_right = 320.0
	_quest_progress_toast_label.offset_top = 224.0
	_quest_progress_toast_label.offset_bottom = 258.0
	_quest_progress_toast_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_quest_progress_toast_label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_quest_progress_toast_label.add_theme_font_override("font", FONT_UI_BOLD)
	_quest_progress_toast_label.add_theme_font_size_override("font_size", 16)
	_quest_progress_toast_label.add_theme_color_override("font_color", Color(1.0, 1.0, 1.0, 1.0))
	_quest_progress_toast_label.add_theme_color_override("font_outline_color", Color(0.02, 0.02, 0.04, 0.98))
	_quest_progress_toast_label.add_theme_constant_override("outline_size", 4)
	_quest_progress_toast_label.z_index = 24
	root_ctrl.add_child(_quest_progress_toast_label)


func show_quest_progress_toast(text_str: String) -> void:
	var clean := text_str.strip_edges()
	if clean.is_empty() or _quest_progress_toast_label == null:
		return
	if _quest_progress_toast_tween != null and _quest_progress_toast_tween.is_valid():
		_quest_progress_toast_tween.kill()
	_quest_progress_toast_label.text = clean
	_quest_progress_toast_label.modulate = Color(1.0, 1.0, 1.0, 0.0)
	_quest_progress_toast_label.visible = true
	_quest_progress_toast_tween = create_tween()
	_quest_progress_toast_tween.tween_property(_quest_progress_toast_label, "modulate:a", 1.0, 0.18)
	_quest_progress_toast_tween.tween_interval(2.0)
	_quest_progress_toast_tween.tween_property(_quest_progress_toast_label, "modulate:a", 0.0, 0.55)
	_quest_progress_toast_tween.tween_callback(func() -> void:
		if _quest_progress_toast_label != null:
			_quest_progress_toast_label.visible = false
	)


func _seed_quest_progress_snapshot() -> void:
	_last_quest_progress_snapshot.clear()
	for qid_v in GameState.quests_state:
		var q: Variant = GameState.quests_state[qid_v]
		if q is Dictionary:
			_record_quest_progress_snapshot(int(qid_v), q)


func _record_quest_progress_snapshot(qid: int, q: Dictionary) -> void:
	var obj_map: Dictionary = {}
	var objs_v: Variant = q.get("objectives", [])
	if objs_v is Array:
		for i in range((objs_v as Array).size()):
			var ov: Variant = (objs_v as Array)[i]
			if ov is Dictionary:
				var od: Dictionary = ov
				obj_map[i] = int(od.get("current", od.get("progress", 0)))
	_last_quest_progress_snapshot[qid] = {
		"progress": int(q.get("progress", 0)),
		"objectives": obj_map,
	}


func _on_quest_state(payload: Dictionary) -> void:
	var qid := int(payload.get("quest_id", 0))
	var status := str(payload.get("status", ""))
	var qname := str(payload.get("name", "Missão"))
	if status == "completed":
		_last_quest_progress_snapshot.erase(qid)
		AudioManager.play_sfx("quest_complete")
		show_quest_complete_banner(qname)
	elif status == "abandoned":
		_last_quest_progress_snapshot.erase(qid)
	else:
		_quest_click_callout_pending = true
		if qid > 0:
			var prev: Dictionary = _last_quest_progress_snapshot.get(qid, {})
			var prev_objs: Dictionary = prev.get("objectives", {})
			var objs_v: Variant = payload.get("objectives", [])
			var toasted := false
			if objs_v is Array and not (objs_v as Array).is_empty():
				for i in range((objs_v as Array).size()):
					var ov: Variant = (objs_v as Array)[i]
					if not (ov is Dictionary):
						continue
					var obj: Dictionary = ov
					var cur_p := int(obj.get("current", obj.get("progress", 0)))
					var prev_p := int(prev_objs.get(i, 0))
					var req_p := maxi(1, int(obj.get("required", 1)))
					if cur_p > prev_p:
						var tname := str(obj.get("target_name", obj.get("name", obj.get("label", "Objetivo")))).strip_edges()
						if tname.is_empty():
							tname = "Objetivo"
						show_quest_progress_toast("%s : %s (%d/%d)" % [qname, tname, cur_p, req_p])
						toasted = true
						break
			if not toasted:
				var cur_prog := int(payload.get("progress", 0))
				var prev_prog := int(prev.get("progress", 0))
				var req := maxi(1, int(payload.get("required", 1)))
				if cur_prog > prev_prog:
					var tname := str(payload.get("target_name", payload.get("objective", ""))).strip_edges()
					if tname.is_empty() and objs_v is Array and not (objs_v as Array).is_empty() and (objs_v as Array)[0] is Dictionary:
						var first_obj: Dictionary = (objs_v as Array)[0]
						tname = str(first_obj.get("target_name", first_obj.get("name", first_obj.get("label", "")))).strip_edges()
					if tname.is_empty():
						tname = "Objetivo"
					show_quest_progress_toast("%s : %s (%d/%d)" % [qname, tname, cur_prog, req])
			_record_quest_progress_snapshot(qid, payload)
	_refresh_dock_pointers_visibility()


func _on_disconnect_pressed() -> void:
	AudioManager.play_sfx("ui_click")
	NetworkClient.disconnect_from_server()
	GameState.reset_session()
	SceneRouter.go_to("login")

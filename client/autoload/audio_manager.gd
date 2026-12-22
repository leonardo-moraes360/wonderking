extends Node

## Gerenciador central de áudio (BGM com loop e crossfade suave + SFX clássicos de UI).
## Mantém a música de Login contínua entre Login -> Canal -> Slots -> Criação
## e realiza transição suave ao entrar na Ilha de Elgale.

signal mute_changed(muted: bool)
signal audio_event(kind: String, id: String, meta: Dictionary)

const AUDIO_CFG_PATH := "user://audio.cfg"
const DEFAULT_BGM_DB := -6.0
const DEFAULT_SFX_DB := -5.0
const SILENT_DB := -60.0
const FADE_IN_DURATION := 0.6
const FADE_OUT_DURATION := 0.5

const SFX_POOL_SIZE := 8

const BGM_TRACKS := {
	"login": "res://assets/audio/bgm/bgm_login.mp3",
	"elgaill": "res://assets/audio/bgm/bgm_elgaill.mp3",
}

const SFX_CLIPS := {
	"ui_click": "res://assets/audio/sfx/ui_click.wav",
	"ui_popup_open": "res://assets/audio/sfx/ui_popup_open.wav",
	"ui_popup_close": "res://assets/audio/sfx/ui_popup_close.wav",
	"jump": "res://assets/audio/sfx/jump.wav",
	"double_jump": "res://assets/audio/sfx/jump.wav",
	"dash": "res://assets/audio/sfx/dash.wav",
	"attack_melee": "res://assets/audio/sfx/attack_melee.wav",
	"attack_dagger": "res://assets/audio/sfx/attack_dagger.wav",
	"attack_bow": "res://assets/audio/sfx/attack_bow.wav",
	"attack_magic": "res://assets/audio/sfx/attack_magic.wav",
	"mob_hit": "res://assets/audio/sfx/mob_hit.wav",
	"portal": "res://assets/audio/sfx/portal.wav",
	"quest_accept": "res://assets/audio/sfx/quest_accept.wav",
	"quest_complete": "res://assets/audio/sfx/quest_complete.wav",
	"level_up": "res://assets/audio/sfx/level_up.wav",
}

var _bgm_a: AudioStreamPlayer = null
var _bgm_b: AudioStreamPlayer = null
var _active_bgm: AudioStreamPlayer = null
var _sfx_pool: Array[AudioStreamPlayer] = []
var _sfx_pool_cursor: int = 0

var _bgm_cache: Dictionary = {} # track_key -> AudioStream
var _sfx_cache: Dictionary = {} # sfx_key -> AudioStream
var _current_track_key: String = ""
var _muted: bool = false
var _virtual_playing: bool = false
var _fade_tween_in: Tween = null
var _fade_tween_out: Tween = null
var _tracked_playbacks: Array[AudioStreamPlayback] = []


func _is_dummy_audio_driver() -> bool:
	return AudioServer.get_driver_name() == "Dummy"


func _ready() -> void:
	_bgm_a = AudioStreamPlayer.new()
	_bgm_a.name = "BgmPlayerA"
	_bgm_a.bus = &"Master"
	_bgm_a.volume_db = SILENT_DB
	add_child(_bgm_a)

	_bgm_b = AudioStreamPlayer.new()
	_bgm_b.name = "BgmPlayerB"
	_bgm_b.bus = &"Master"
	_bgm_b.volume_db = SILENT_DB
	add_child(_bgm_b)

	_active_bgm = _bgm_a

	_sfx_pool.clear()
	_sfx_pool_cursor = 0
	for i in range(SFX_POOL_SIZE):
		var sp := AudioStreamPlayer.new()
		sp.name = "SfxPlayer%d" % i
		sp.bus = &"Master"
		sp.volume_db = DEFAULT_SFX_DB
		add_child(sp)
		_sfx_pool.append(sp)

	_load_audio_prefs()
	_apply_bus_mute()


func _notification(what: int) -> void:
	if what == NOTIFICATION_WM_CLOSE_REQUEST:
		shutdown()


func _exit_tree() -> void:
	shutdown()


func _track_player_playback(player: AudioStreamPlayer) -> void:
	if player == null or not is_instance_valid(player):
		return
	# Prune playbacks que já finalizaram para manter a lista enxuta
	for i in range(_tracked_playbacks.size() - 1, -1, -1):
		var pb := _tracked_playbacks[i]
		if pb == null or not pb.is_playing():
			_tracked_playbacks.remove_at(i)
	if player.has_stream_playback():
		var cur_pb := player.get_stream_playback()
		if cur_pb != null and not _tracked_playbacks.has(cur_pb):
			_tracked_playbacks.append(cur_pb)


func _stop_player_clean(player: AudioStreamPlayer) -> void:
	if player == null or not is_instance_valid(player):
		return
	var pb: AudioStreamPlayback = player.get_stream_playback() if player.has_stream_playback() else null
	if pb != null:
		pb.stop()
		_tracked_playbacks.erase(pb)
	player.stop()
	player.stream = null


func shutdown() -> void:
	_kill_fade_tweens()
	var had_active := not _tracked_playbacks.is_empty()
	for player in [_bgm_a, _bgm_b]:
		if player != null and is_instance_valid(player) and (player.playing or player.has_stream_playback()):
			had_active = true
		_stop_player_clean(player)
	for sp in _sfx_pool:
		if sp != null and is_instance_valid(sp) and (sp.playing or sp.has_stream_playback()):
			had_active = true
		_stop_player_clean(sp)
	for pb in _tracked_playbacks:
		if pb != null:
			pb.stop()
	_tracked_playbacks.clear()
	_sfx_pool.clear()
	_sfx_pool_cursor = 0
	_bgm_cache.clear()
	_sfx_cache.clear()
	_active_bgm = null
	_bgm_a = null
	_bgm_b = null
	_current_track_key = ""
	_virtual_playing = false
	# Permite 1 ciclo de mixagem do driver real (PulseAudio/PipeWire) liberar os Ref<AudioStreamPlayback>
	# antes do ObjectDB::cleanup() no encerramento, evitando falsos leaks de AudioStreamMP3/WAV.
	if had_active and not _is_dummy_audio_driver():
		OS.delay_msec(45)


func _load_audio_prefs() -> void:
	var cfg := ConfigFile.new()
	if cfg.load(AUDIO_CFG_PATH) == OK:
		_muted = bool(cfg.get_value("audio", "muted", false))


func _save_audio_prefs() -> void:
	var cfg := ConfigFile.new()
	cfg.set_value("audio", "muted", _muted)
	cfg.save(AUDIO_CFG_PATH)


func _apply_bus_mute() -> void:
	var master_idx := AudioServer.get_bus_index("Master")
	if master_idx >= 0:
		AudioServer.set_bus_mute(master_idx, _muted)


func _kill_fade_tweens() -> void:
	if _fade_tween_in != null and _fade_tween_in.is_valid():
		_fade_tween_in.kill()
	_fade_tween_in = null
	if _fade_tween_out != null and _fade_tween_out.is_valid():
		_fade_tween_out.kill()
	_fade_tween_out = null


func _load_bgm_stream(track_key: String) -> AudioStream:
	if _bgm_cache.has(track_key):
		return _bgm_cache[track_key]
	if not BGM_TRACKS.has(track_key):
		push_warning("AudioManager: faixa BGM desconhecida '%s'" % track_key)
		return null
	var path: String = BGM_TRACKS[track_key]
	if not ResourceLoader.exists(path):
		push_warning("AudioManager: arquivo BGM ausente '%s'" % path)
		return null
	var res: Resource = load(path)
	if not (res is AudioStream):
		push_warning("AudioManager: recurso inválido para BGM '%s'" % path)
		return null
	var stream := res as AudioStream
	if stream is AudioStreamMP3:
		(stream as AudioStreamMP3).loop = true
	elif stream is AudioStreamOggVorbis:
		(stream as AudioStreamOggVorbis).loop = true
	_bgm_cache[track_key] = stream
	return stream


func _load_sfx_stream(sfx_key: String) -> AudioStream:
	if _sfx_cache.has(sfx_key):
		return _sfx_cache[sfx_key]
	if not SFX_CLIPS.has(sfx_key):
		return null
	var path: String = SFX_CLIPS[sfx_key]
	if not ResourceLoader.exists(path):
		return null
	var res: Resource = load(path)
	if not (res is AudioStream):
		return null
	var stream := res as AudioStream
	_sfx_cache[sfx_key] = stream
	return stream


func play_bgm(track_key: String, fade_in_seconds: float = FADE_IN_DURATION, fade_out_seconds: float = FADE_OUT_DURATION) -> bool:
	if track_key.is_empty():
		stop_bgm(fade_out_seconds)
		return false

	# Se a mesma música já está tocando, mantém contínua sem reiniciar.
	if track_key == _current_track_key and is_bgm_playing():
		return true

	var stream := _load_bgm_stream(track_key)
	if stream == null:
		return false

	_kill_fade_tweens()

	var outgoing: AudioStreamPlayer = _active_bgm
	var incoming: AudioStreamPlayer = _bgm_b if _active_bgm == _bgm_a else _bgm_a
	_active_bgm = incoming
	_current_track_key = track_key

	if outgoing != null and outgoing.playing:
		if fade_out_seconds > 0.0:
			_fade_tween_out = create_tween()
			_fade_tween_out.bind_node(self)
			_fade_tween_out.tween_property(outgoing, "volume_db", SILENT_DB, fade_out_seconds)
			_fade_tween_out.tween_callback(_stop_player_clean.bind(outgoing))
		else:
			_stop_player_clean(outgoing)
			outgoing.volume_db = SILENT_DB

	incoming.stream = stream
	var dummy_driver := _is_dummy_audio_driver()
	_virtual_playing = true
	if fade_in_seconds > 0.0:
		incoming.volume_db = SILENT_DB
		if not dummy_driver:
			incoming.play()
			_track_player_playback(incoming)
		_fade_tween_in = create_tween()
		_fade_tween_in.bind_node(self)
		_fade_tween_in.set_trans(Tween.TRANS_SINE)
		_fade_tween_in.set_ease(Tween.EASE_OUT)
		_fade_tween_in.tween_property(incoming, "volume_db", DEFAULT_BGM_DB, fade_in_seconds)
	else:
		incoming.volume_db = DEFAULT_BGM_DB
		if not dummy_driver:
			incoming.play()
			_track_player_playback(incoming)

	audio_event.emit("bgm_play", track_key, {
		"fade_in_sec": fade_in_seconds,
		"fade_out_sec": fade_out_seconds,
		"dummy_driver": dummy_driver,
	})
	return true


func stop_bgm(fade_out_seconds: float = FADE_OUT_DURATION) -> void:
	var prev_key := _current_track_key
	_current_track_key = ""
	_virtual_playing = false
	_kill_fade_tweens()
	for player in [_bgm_a, _bgm_b]:
		if player == null or not player.playing:
			continue
		if fade_out_seconds > 0.0:
			var tw := create_tween()
			tw.bind_node(self)
			tw.tween_property(player, "volume_db", SILENT_DB, fade_out_seconds)
			tw.tween_callback(_stop_player_clean.bind(player))
			if player == _active_bgm:
				_fade_tween_out = tw
		else:
			_stop_player_clean(player)
			player.volume_db = SILENT_DB
	if not prev_key.is_empty():
		audio_event.emit("bgm_stop", prev_key, {"fade_out_sec": fade_out_seconds})


func _pick_sfx_player() -> AudioStreamPlayer:
	if _sfx_pool.is_empty():
		return null
	for sp in _sfx_pool:
		if sp != null and is_instance_valid(sp) and not sp.playing:
			return sp
	var chosen := _sfx_pool[_sfx_pool_cursor % _sfx_pool.size()]
	_sfx_pool_cursor = (_sfx_pool_cursor + 1) % _sfx_pool.size()
	return chosen


func play_sfx(sfx_key: String, volume_db: float = DEFAULT_SFX_DB, pitch_scale: float = 1.0) -> void:
	if _muted or _sfx_pool.is_empty():
		return
	var stream := _load_sfx_stream(sfx_key)
	if stream == null:
		return
	var sp := _pick_sfx_player()
	if sp == null:
		return
	var effective_pitch := pitch_scale
	if sfx_key == "double_jump" and is_equal_approx(pitch_scale, 1.0):
		effective_pitch = 1.28
	sp.stream = stream
	sp.volume_db = volume_db
	sp.pitch_scale = clampf(effective_pitch, 0.25, 4.0)
	if not _is_dummy_audio_driver():
		sp.play()
		_track_player_playback(sp)
	audio_event.emit("sfx_play", sfx_key, {
		"volume_db": volume_db,
		"pitch_scale": sp.pitch_scale,
		"player": sp.name,
	})


func get_sfx_pool_size() -> int:
	return _sfx_pool.size()


func is_muted() -> bool:
	return _muted


func set_muted(muted: bool, persist: bool = true) -> void:
	if _muted == muted:
		return
	_muted = muted
	_apply_bus_mute()
	if persist:
		_save_audio_prefs()
	mute_changed.emit(_muted)
	audio_event.emit("mute", "master", {"muted": _muted})


func toggle_mute() -> bool:
	set_muted(not _muted, true)
	return _muted


func get_current_track_key() -> String:
	return _current_track_key


func get_active_stream() -> AudioStream:
	return _active_bgm.stream if _active_bgm != null else null


func is_bgm_playing() -> bool:
	if _active_bgm == null or _active_bgm.stream == null:
		return false
	if _is_dummy_audio_driver():
		return _virtual_playing
	return _active_bgm.playing


func get_debug_state() -> Dictionary:
	var active_sfx := 0
	var active_sfx_names: Array[String] = []
	for sp in _sfx_pool:
		if sp != null and is_instance_valid(sp) and sp.playing:
			active_sfx += 1
			active_sfx_names.append(sp.name)
	var bgm_vol := _active_bgm.volume_db if _active_bgm != null else SILENT_DB
	return {
		"driver": AudioServer.get_driver_name(),
		"muted": _muted,
		"bgm": _current_track_key,
		"bgm_playing": is_bgm_playing(),
		"bgm_volume_db": bgm_vol,
		"active_sfx": active_sfx,
		"active_sfx_players": active_sfx_names,
		"sfx_pool_size": _sfx_pool.size(),
	}

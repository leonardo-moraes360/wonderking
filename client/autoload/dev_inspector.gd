extends Node

## Instrumentação em tempo real do Wonder World (Godot 4.7.2):
## - Servidor HTTP local não-bloqueante em 127.0.0.1:19876 (env WK_DEV_PORT)
## - Logger nativo Godot 4.7 (OS.add_logger) + telemetria JSONL em /tmp/wk_live_telemetry.jsonl
## - Captura nativa de áudio do bus Master (AudioEffectRecord -> audio.wav + dB/clipping)
## - Captura sincronizada de frames PNG (gravação F7 + ring-buffer + dump instantâneo F9)
## - Atalhos: F7 gravar vídeo+áudio, F8 HMR, F9 dump de bug, Ctrl+F10 fast-restart.

const DEFAULT_PORT := 19876
const TELEMETRY_PATH := "/tmp/wk_live_telemetry.jsonl"
const LAST_CAPTURE_PATH := "/tmp/wk_last_capture.txt"
const DEFAULT_SCREENSHOT_PATH := "/tmp/wk_live_frame.png"

const MAX_ERRORS := 60
const MAX_WS_LOG := 80
const MAX_AUDIO_HISTORY := 120
const RING_BUFFER_FPS := 4.0
const RING_BUFFER_MAX_FRAMES := 20
const ROLLING_AUDIO_ROTATE_SEC := 10.0
const MIN_AUDIO_RECORD_MSEC := 80
const HTTP_CLIENT_TIMEOUT_MSEC := 1500
const FPS_SPIKE_THRESHOLD_MS := 33.3


class _DevLogger extends Logger:
	var _mutex := Mutex.new()
	var _pending: Array[Dictionary] = []

	func _log_error(
		function: String,
		file: String,
		line: int,
		code: String,
		rationale: String,
		_editor_notify: bool,
		error_type: int,
		_script_backtraces: Array[ScriptBacktrace]
	) -> void:
		var kind := "warning" if error_type == ERROR_TYPE_WARNING else "error"
		var msg := rationale if not rationale.is_empty() else code
		_mutex.lock()
		if _pending.size() < 120:
			_pending.append({
				"t_ms": Time.get_ticks_msec(),
				"kind": kind,
				"function": function,
				"file": file,
				"line": line,
				"code": code,
				"message": msg,
				"error_type": error_type,
			})
		_mutex.unlock()

	func _log_message(message: String, error: bool) -> void:
		if not error:
			return
		_mutex.lock()
		if _pending.size() < 120:
			_pending.append({
				"t_ms": Time.get_ticks_msec(),
				"kind": "error",
				"message": message.strip_edges(),
			})
		_mutex.unlock()

	func drain() -> Array[Dictionary]:
		_mutex.lock()
		var out := _pending.duplicate()
		_pending.clear()
		_mutex.unlock()
		return out


var _is_headless: bool = false
var _enabled: bool = false
var _server_enabled: bool = false
var _port: int = DEFAULT_PORT

var _tcp: TCPServer = null
var _clients: Array[Dictionary] = [] # {peer: StreamPeerTCP, buf: PackedByteArray, started_msec: int}
var _logger: _DevLogger = null
var _logger_installed: bool = false

var _audio_record: AudioEffectRecord = null
var _audio_bus_idx: int = 0
var _audio_rec_started_msec: int = 0
var _rolling_audio_elapsed: float = 0.0
var _prev_rolling_audio: AudioStreamWAV = null
var _last_peak_l_db: float = -120.0
var _last_peak_r_db: float = -120.0
var _clip_count: int = 0
var _audio_history: Array[Dictionary] = []
var _audio_hist_accum: float = 0.0

var _errors_log: Array[Dictionary] = []
var _ws_log: Array[Dictionary] = []
var _last_frame_ms: float = 16.6
var _last_spike_msec: int = 0
var _last_map_id: int = -1

# Captura de vídeo + ring-buffer
var _recording: bool = false
var _record_audio: bool = true
var _record_fps: int = 12
var _record_max_seconds: float = 15.0
var _record_started_msec: int = 0
var _record_accum: float = 0.0
var _record_frames: Array[Dictionary] = [] # {image: Image, meta: Dictionary}

var _ring_buffer_enabled: bool = false
var _ring_accum: float = 0.0
var _ring_frames: Array[Dictionary] = []


func _ready() -> void:
	_is_headless = DisplayServer.get_name() == "headless"
	var env_dev := OS.get_environment("WK_DEV_TOOLS").strip_edges()
	var env_headless := OS.get_environment("WK_DEV_INSPECTOR_HEADLESS").strip_edges()
	_enabled = (env_dev == "1") or (OS.is_debug_build() and env_dev != "0")
	_server_enabled = _enabled and ((not _is_headless) or env_headless == "1")

	var env_port := OS.get_environment("WK_DEV_PORT").strip_edges()
	if env_port.is_valid_int() and int(env_port) > 0:
		_port = int(env_port)

	var env_ring := OS.get_environment("WK_DEV_RING_BUFFER").strip_edges()
	_ring_buffer_enabled = (not _is_headless) and _enabled and (env_ring != "0")

	if not _server_enabled:
		return

	_install_logger()
	_attach_audio_recorder()
	_connect_telemetry_signals()
	_start_http_server()


func _notification(what: int) -> void:
	if what == NOTIFICATION_WM_CLOSE_REQUEST:
		shutdown()


func _exit_tree() -> void:
	shutdown()


func shutdown() -> void:
	_disconnect_telemetry_signals()
	_recording = false
	_ring_buffer_enabled = false
	if _audio_record != null:
		if _audio_record.is_recording_active():
			_audio_record.set_recording_active(false)
		var eff_count := AudioServer.get_bus_effect_count(_audio_bus_idx)
		for i in range(eff_count - 1, -1, -1):
			if AudioServer.get_bus_effect(_audio_bus_idx, i) == _audio_record:
				AudioServer.remove_bus_effect(_audio_bus_idx, i)
		_audio_record = null
	_prev_rolling_audio = null
	_rolling_audio_elapsed = 0.0
	_audio_rec_started_msec = 0
	_record_frames.clear()
	_ring_frames.clear()
	_audio_history.clear()
	_errors_log.clear()
	_ws_log.clear()
	for c in _clients:
		var peer: StreamPeerTCP = c.get("peer")
		if peer != null:
			peer.disconnect_from_host()
	_clients.clear()
	if _tcp != null:
		_tcp.stop()
		_tcp = null
	if _logger_installed and _logger != null:
		OS.remove_logger(_logger)
		_logger_installed = false
	_logger = null


func is_dev_server_running() -> bool:
	return _tcp != null and _tcp.is_listening()


func get_dev_port() -> int:
	return _port


func _install_logger() -> void:
	if _logger_installed:
		return
	_logger = _DevLogger.new()
	OS.add_logger(_logger)
	_logger_installed = true


func _can_record_audio() -> bool:
	return _audio_record != null and AudioServer.get_driver_name() != "Dummy"


func _start_rolling_audio() -> void:
	if not _can_record_audio():
		return
	if _audio_record.is_recording_active():
		_audio_record.set_recording_active(false)
	_audio_record.set_recording_active(true)
	_audio_rec_started_msec = Time.get_ticks_msec()
	_rolling_audio_elapsed = 0.0


func _take_audio_recording() -> AudioStreamWAV:
	if not _can_record_audio():
		return null
	var had_active := _audio_record.is_recording_active()
	if had_active:
		_audio_record.set_recording_active(false)
	if not had_active:
		return null
	if (Time.get_ticks_msec() - _audio_rec_started_msec) < MIN_AUDIO_RECORD_MSEC:
		return null
	var wav := _audio_record.get_recording()
	if wav != null and wav.data.size() > 0:
		return wav
	return null


func _attach_audio_recorder() -> void:
	_audio_bus_idx = AudioServer.get_bus_index("Master")
	if _audio_bus_idx < 0:
		_audio_bus_idx = 0
	var count := AudioServer.get_bus_effect_count(_audio_bus_idx)
	for i in range(count):
		var eff := AudioServer.get_bus_effect(_audio_bus_idx, i)
		if eff is AudioEffectRecord:
			_audio_record = eff as AudioEffectRecord
			_start_rolling_audio()
			return
	_audio_record = AudioEffectRecord.new()
	_audio_record.format = AudioStreamWAV.FORMAT_16_BITS
	AudioServer.add_bus_effect(_audio_bus_idx, _audio_record)
	_start_rolling_audio()


func _connect_telemetry_signals() -> void:
	if NetworkClient != null:
		if not NetworkClient.message_received.is_connected(_on_ws_received):
			NetworkClient.message_received.connect(_on_ws_received)
		if NetworkClient.has_signal("message_sent") and not NetworkClient.message_sent.is_connected(_on_ws_sent):
			NetworkClient.message_sent.connect(_on_ws_sent)
	if AudioManager != null and AudioManager.has_signal("audio_event"):
		if not AudioManager.audio_event.is_connected(_on_audio_event):
			AudioManager.audio_event.connect(_on_audio_event)
	if HotReloader != null and HotReloader.has_signal("reloaded"):
		if not HotReloader.reloaded.is_connected(_on_hmr_reloaded):
			HotReloader.reloaded.connect(_on_hmr_reloaded)


func _disconnect_telemetry_signals() -> void:
	if NetworkClient != null:
		if NetworkClient.message_received.is_connected(_on_ws_received):
			NetworkClient.message_received.disconnect(_on_ws_received)
		if NetworkClient.has_signal("message_sent") and NetworkClient.message_sent.is_connected(_on_ws_sent):
			NetworkClient.message_sent.disconnect(_on_ws_sent)
	if AudioManager != null and AudioManager.has_signal("audio_event"):
		if AudioManager.audio_event.is_connected(_on_audio_event):
			AudioManager.audio_event.disconnect(_on_audio_event)
	if HotReloader != null and HotReloader.has_signal("reloaded"):
		if HotReloader.reloaded.is_connected(_on_hmr_reloaded):
			HotReloader.reloaded.disconnect(_on_hmr_reloaded)


func _start_http_server() -> void:
	_tcp = TCPServer.new()
	var err := _tcp.listen(_port, "127.0.0.1")
	if err != OK:
		push_warning("DevInspector: porta 127.0.0.1:%d indisponível (err=%d)" % [_port, err])
		_tcp = null
		return
	_write_telemetry({
		"t_ms": Time.get_ticks_msec(),
		"kind": "dev_ready",
		"port": _port,
		"pid": OS.get_process_id(),
		"headless": _is_headless,
	})


func _unhandled_input(event: InputEvent) -> void:
	if not _enabled or _is_headless:
		return
	if not (event is InputEventKey):
		return
	var ke := event as InputEventKey
	if not ke.pressed or ke.echo:
		return
	match ke.keycode:
		KEY_F7:
			if _recording:
				dump_capture(true)
			else:
				start_capture(12, 15.0, true)
			get_viewport().set_input_as_handled()
		KEY_F8:
			if HotReloader != null:
				HotReloader.reload_target("auto")
			get_viewport().set_input_as_handled()
		KEY_F9:
			dump_capture(true)
			get_viewport().set_input_as_handled()
		KEY_F10:
			if ke.ctrl_pressed:
				if HotReloader != null:
					HotReloader.fast_restart()
				get_viewport().set_input_as_handled()


func _process(delta: float) -> void:
	if not _server_enabled:
		return

	_last_frame_ms = delta * 1000.0
	var now_msec := Time.get_ticks_msec()

	# 1. Drain custom Logger errors/warnings
	if _logger != null:
		var drained := _logger.drain()
		for rec in drained:
			_errors_log.append(rec)
			if _errors_log.size() > MAX_ERRORS:
				_errors_log.pop_front()
			_write_telemetry(rec)

	# 2. Detect map change + FPS spikes (> 33.3ms)
	if GameState != null:
		if _last_map_id >= 0 and GameState.current_map_id != _last_map_id:
			_write_telemetry({
				"t_ms": now_msec,
				"kind": "map_change",
				"from_map_id": _last_map_id,
				"to_map_id": GameState.current_map_id,
				"map_name": GameState.current_map_name,
			})
		_last_map_id = GameState.current_map_id

	if _last_frame_ms > FPS_SPIKE_THRESHOLD_MS and (now_msec - _last_spike_msec) >= 500:
		_last_spike_msec = now_msec
		_write_telemetry({
			"t_ms": now_msec,
			"kind": "fps_spike",
			"frame_ms": snappedf(_last_frame_ms, 0.1),
			"fps": Engine.get_frames_per_second(),
			"map_id": GameState.current_map_id if GameState != null else 0,
		})

	# 3. Monitor Master bus audio peaks, clipping & rolling audio buffer
	_sample_audio_peaks(delta, now_msec)
	_tick_rolling_audio(delta)

	# 4. Video capture / ring-buffer
	_tick_video_capture(delta, now_msec)

	# 5. Poll non-blocking HTTP server
	_poll_http_server(now_msec)


func _safe_db(val: float) -> float:
	if is_nan(val) or is_inf(val):
		return -120.0
	return clampf(val, -120.0, 24.0)


func _sample_audio_peaks(delta: float, now_msec: int) -> void:
	_last_peak_l_db = _safe_db(AudioServer.get_bus_peak_volume_left_db(_audio_bus_idx, 0))
	_last_peak_r_db = _safe_db(AudioServer.get_bus_peak_volume_right_db(_audio_bus_idx, 0))
	if _last_peak_l_db >= -0.2 or _last_peak_r_db >= -0.2:
		_clip_count += 1
	_audio_hist_accum += delta
	if _audio_hist_accum >= 0.25:
		_audio_hist_accum = 0.0
		_audio_history.append({
			"t_ms": now_msec,
			"l_db": snappedf(_last_peak_l_db, 0.1),
			"r_db": snappedf(_last_peak_r_db, 0.1),
		})
		if _audio_history.size() > MAX_AUDIO_HISTORY:
			_audio_history.pop_front()


func _tick_rolling_audio(delta: float) -> void:
	if _recording or not _can_record_audio():
		return
	if not _audio_record.is_recording_active():
		_start_rolling_audio()
		return
	_rolling_audio_elapsed += delta
	if _rolling_audio_elapsed >= ROLLING_AUDIO_ROTATE_SEC:
		var rotated_wav := _take_audio_recording()
		if rotated_wav != null:
			_prev_rolling_audio = rotated_wav
		_start_rolling_audio()


func _capture_viewport_image() -> Image:
	if _is_headless:
		return null
	var vp := get_viewport()
	if vp == null:
		return null
	var tex := vp.get_texture()
	if tex == null:
		return null
	var img := tex.get_image()
	if img == null or img.is_empty():
		return null
	return img


func _build_frame_meta(idx: int, now_msec: int, dt_ms: float) -> Dictionary:
	var p_pos := [0.0, 0.0]
	var anim_st := ""
	var cur := get_tree().current_scene
	if cur != null:
		var pnode := cur.find_child("Player", true, false)
		if pnode is Node2D:
			p_pos = [snappedf((pnode as Node2D).global_position.x, 0.1), snappedf((pnode as Node2D).global_position.y, 0.1)]
			var anim_v: Variant = pnode.get("_current_anim_set")
			if anim_v != null:
				anim_st = str(anim_v)
	return {
		"index": idx,
		"file": "frames/frame_%04d.png" % idx,
		"t_ms": now_msec,
		"dt_ms": snappedf(dt_ms, 0.1),
		"render_frame_ms": snappedf(_last_frame_ms, 0.1),
		"fps": Engine.get_frames_per_second(),
		"map_id": GameState.current_map_id if GameState != null else 0,
		"player_pos": p_pos,
		"anim_state": anim_st,
		"audio_peak_l_db": snappedf(_last_peak_l_db, 0.1),
		"audio_peak_r_db": snappedf(_last_peak_r_db, 0.1),
		"open_windows": _get_open_windows(),
	}


func _tick_video_capture(delta: float, now_msec: int) -> void:
	if _recording:
		var elapsed_sec := float(now_msec - _record_started_msec) / 1000.0
		if HotReloader != null:
			HotReloader.set_rec_badge(true, elapsed_sec, _record_frames.size())
		var interval := 1.0 / float(maxi(1, _record_fps))
		_record_accum += delta
		if _record_accum >= interval:
			_record_accum = fmod(_record_accum, interval)
			var img := _capture_viewport_image()
			var idx := _record_frames.size()
			var prev_t: int = _record_frames[idx - 1]["meta"]["t_ms"] if idx > 0 else _record_started_msec
			var dt_ms := float(maxi(0, now_msec - prev_t))
			_record_frames.append({
				"image": img,
				"meta": _build_frame_meta(idx, now_msec, dt_ms),
			})
		if elapsed_sec >= _record_max_seconds:
			dump_capture(true)
		return

	if _ring_buffer_enabled:
		var r_interval := 1.0 / RING_BUFFER_FPS
		_ring_accum += delta
		if _ring_accum >= r_interval:
			_ring_accum = 0.0
			var img := _capture_viewport_image()
			if img != null:
				var idx := _ring_frames.size()
				var prev_t: int = _ring_frames[idx - 1]["meta"]["t_ms"] if idx > 0 else now_msec
				var dt_ms := float(maxi(0, now_msec - prev_t))
				_ring_frames.append({
					"image": img,
					"meta": _build_frame_meta(idx, now_msec, dt_ms),
				})
				if _ring_frames.size() > RING_BUFFER_MAX_FRAMES:
					_ring_frames.pop_front()


func start_capture(fps: int = 12, max_seconds: float = 15.0, record_audio: bool = true) -> Dictionary:
	_record_fps = clampi(fps, 1, 30)
	_record_max_seconds = clampf(max_seconds, 1.0, 60.0)
	_record_audio = record_audio
	_record_frames.clear()
	_record_accum = 0.0
	_record_started_msec = Time.get_ticks_msec()
	_recording = true

	_prev_rolling_audio = null
	_rolling_audio_elapsed = 0.0
	if _record_audio and _can_record_audio():
		_audio_record.set_recording_active(false)
		_audio_record.set_recording_active(true)
		_audio_rec_started_msec = Time.get_ticks_msec()
	elif _audio_record != null and _audio_record.is_recording_active():
		_audio_record.set_recording_active(false)

	# Captura frame inicial imediatamente
	var img := _capture_viewport_image()
	_record_frames.append({
		"image": img,
		"meta": _build_frame_meta(0, _record_started_msec, 0.0),
	})

	if HotReloader != null:
		HotReloader.set_rec_badge(true, 0.0, 1)
		HotReloader.show_toast("Gravação iniciada (%d FPS, áudio=%s)" % [_record_fps, "ON" if _record_audio else "OFF"], Color(1.0, 0.65, 0.65, 1.0))

	_write_telemetry({
		"t_ms": _record_started_msec,
		"kind": "capture",
		"event": "start",
		"fps": _record_fps,
		"max_seconds": _record_max_seconds,
		"audio": _record_audio,
	})
	return {
		"ok": true,
		"recording": true,
		"fps": _record_fps,
		"max_seconds": _record_max_seconds,
		"audio": _record_audio,
	}


func dump_capture(stop_recording: bool = true) -> Dictionary:
	var now_msec := Time.get_ticks_msec()
	var was_recording := _recording
	var audio_wav: AudioStreamWAV = null

	if was_recording and stop_recording:
		_recording = false
		if HotReloader != null:
			HotReloader.set_rec_badge(false)
		if _record_audio:
			audio_wav = _take_audio_recording()
	elif not was_recording:
		audio_wav = _take_audio_recording()
		if audio_wav == null and _prev_rolling_audio != null and _prev_rolling_audio.data.size() > 0:
			audio_wav = _prev_rolling_audio

	var dt := Time.get_datetime_dict_from_system()
	var ts := "%04d%02d%02d_%02d%02d%02d_%03d" % [
		int(dt["year"]),
		int(dt["month"]),
		int(dt["day"]),
		int(dt["hour"]),
		int(dt["minute"]),
		int(dt["second"]),
		now_msec % 1000,
	]
	var out_dir := "/tmp/wk_capture_%s" % ts
	var frames_dir := out_dir.path_join("frames")
	DirAccess.make_dir_recursive_absolute(frames_dir)

	var source_frames: Array[Dictionary] = []
	if not _record_frames.is_empty():
		source_frames = _record_frames.duplicate()
		if stop_recording:
			_record_frames.clear()
	elif not _ring_frames.is_empty():
		source_frames = _ring_frames.duplicate()
	else:
		var snap_img := _capture_viewport_image()
		source_frames.append({
			"image": snap_img,
			"meta": _build_frame_meta(0, now_msec, 0.0),
		})

	var saved_meta: Array[Dictionary] = []
	var saved_png_count := 0
	for i in range(source_frames.size()):
		var entry: Dictionary = source_frames[i]
		var meta: Dictionary = (entry["meta"] as Dictionary).duplicate(true)
		meta["index"] = i
		var rel_file := "frames/frame_%04d.png" % i
		meta["file"] = rel_file
		var img_var: Variant = entry.get("image", null)
		if img_var is Image and not (img_var as Image).is_empty():
			var png_path := out_dir.path_join(rel_file)
			var err := (img_var as Image).save_png(png_path)
			if err == OK:
				saved_png_count += 1
				meta["saved"] = true
			else:
				meta["saved"] = false
		else:
			meta["saved"] = false
		saved_meta.append(meta)

	var audio_path := out_dir.path_join("audio.wav")
	var has_audio := false
	if audio_wav != null and audio_wav.data.size() > 0:
		var werr := audio_wav.save_to_wav(audio_path)
		if werr == OK:
			has_audio = true
	audio_wav = null

	if not _recording and _can_record_audio():
		_prev_rolling_audio = null
		_start_rolling_audio()

	var frames_meta_path := out_dir.path_join("frames_meta.json")
	var frames_meta_obj := {
		"capture_dir": out_dir,
		"created_at_ms": now_msec,
		"fps_target": _record_fps if was_recording else int(RING_BUFFER_FPS),
		"frame_count": saved_png_count,
		"meta_count": saved_meta.size(),
		"headless": _is_headless,
		"has_audio": has_audio,
		"frames": saved_meta,
	}
	_write_json_file(frames_meta_path, frames_meta_obj)

	var state_path := out_dir.path_join("state.json")
	_write_json_file(state_path, build_state_snapshot())

	var ptr_file := FileAccess.open(LAST_CAPTURE_PATH, FileAccess.WRITE)
	if ptr_file != null:
		ptr_file.store_string(out_dir + "\n")
		ptr_file.close()

	if HotReloader != null:
		HotReloader.show_toast("Dump salvo: %s (%d frames)" % [out_dir.get_file(), saved_png_count], Color(0.58, 0.96, 0.68, 1.0))

	_write_telemetry({
		"t_ms": now_msec,
		"kind": "capture",
		"event": "dump",
		"dir": out_dir,
		"frame_count": saved_png_count,
		"has_audio": has_audio,
	})

	return {
		"ok": true,
		"dir": out_dir,
		"frames_dir": frames_dir,
		"frame_count": saved_png_count,
		"meta_count": saved_meta.size(),
		"has_audio": has_audio,
		"audio_path": audio_path if has_audio else "",
		"frames_meta_path": frames_meta_path,
		"state_path": state_path,
	}


func capture_screenshot(target_path: String = DEFAULT_SCREENSHOT_PATH) -> Dictionary:
	var out_path := target_path.strip_edges()
	if out_path.is_empty():
		out_path = DEFAULT_SCREENSHOT_PATH
	if not out_path.begins_with("/tmp/") or out_path.contains(".."):
		return {"ok": false, "error": "Caminho de screenshot permitido apenas dentro de /tmp/"}
	var img := _capture_viewport_image()
	if img == null:
		return {
			"ok": true,
			"path": out_path,
			"width": 0,
			"height": 0,
			"headless_skipped": true,
		}
	var err := img.save_png(out_path)
	if err != OK:
		return {"ok": false, "error": "Falha ao salvar PNG (%d)" % err}
	return {
		"ok": true,
		"path": out_path,
		"width": img.get_width(),
		"height": img.get_height(),
		"headless_skipped": false,
	}


func _get_open_windows() -> Array[String]:
	var cur := get_tree().current_scene
	if cur == null:
		return []
	var hud: Node = cur if cur.has_method("get_open_window_keys") else cur.find_child("Hud", true, false)
	if hud != null and hud.has_method("get_open_window_keys"):
		return hud.get_open_window_keys()
	return []


func build_audio_status() -> Dictionary:
	var base := AudioManager.get_debug_state() if (AudioManager != null and AudioManager.has_method("get_debug_state")) else {}
	base["ok"] = true
	base["peak_l_db"] = snappedf(_last_peak_l_db, 0.1)
	base["peak_r_db"] = snappedf(_last_peak_r_db, 0.1)
	base["clip_count"] = _clip_count
	base["recording"] = _audio_record != null and _audio_record.is_recording_active()
	base["rolling_audio"] = (not _recording) and _audio_record != null and _audio_record.is_recording_active()
	base["peak_history"] = _audio_history.duplicate(true)
	return base


func build_state_snapshot() -> Dictionary:
	var cur := get_tree().current_scene
	var scene_path := cur.scene_file_path if cur != null else ""
	var gs_snap := {}
	var player_snap := {}
	if GameState != null:
		var sp: Dictionary = GameState.self_player if GameState.self_player is Dictionary else {}
		var p_char_id := int(sp.get("char_id", GameState.active_char_id))
		var p_name := str(sp.get("name", GameState.active_char_name))
		var p_class_id := int(sp.get("class_id", 0))
		var p_class_name := str(sp.get("class_name", GameState.get_class_name_ptbr(p_class_id) if p_class_id > 0 else ""))
		var p_level := int(sp.get("level", 0))
		var p_hp := int(sp.get("hp", 0))
		var p_max_hp := int(sp.get("max_hp", 0))
		var p_mp := int(sp.get("mp", 0))
		var p_max_mp := int(sp.get("max_mp", 0))
		var p_exp := int(sp.get("exp", 0))
		var p_max_exp := int(sp.get("max_exp", 0))
		var p_zed := int(sp.get("zed", 0))
		player_snap = {
			"char_id": p_char_id,
			"name": p_name,
			"class_id": p_class_id,
			"class_name": p_class_name,
			"level": p_level,
			"hp": p_hp,
			"max_hp": p_max_hp,
			"mp": p_mp,
			"max_mp": p_max_mp,
			"exp": p_exp,
			"max_exp": p_max_exp,
			"zed": p_zed,
			"x": float(sp.get("x", 0.0)),
			"y": float(sp.get("y", 0.0)),
		}
		gs_snap = {
			"account_id": GameState.account_id,
			"username": GameState.username,
			"active_char_id": p_char_id,
			"active_char_name": p_name,
			"class_id": p_class_id,
			"class_name": p_class_name,
			"level": p_level,
			"hp": p_hp,
			"max_hp": p_max_hp,
			"mp": p_mp,
			"max_mp": p_max_mp,
			"exp": p_exp,
			"max_exp": p_max_exp,
			"zed": p_zed,
			"world_name": GameState.selected_world_name,
			"channel_label": GameState.selected_channel_label,
			"current_map_id": GameState.current_map_id,
			"current_map_name": GameState.current_map_name,
			"tutorial_step": GameState.tutorial_step,
			"tutorial_completed": GameState.tutorial_completed,
			"is_resting": GameState.is_resting,
			"is_dead": GameState.is_dead,
			"bonus_stats": GameState.bonus_stats,
			"skill_points": GameState.skill_points,
			"self_player": GameState.self_player,
			"remote_player_count": GameState.remote_players.size(),
			"npc_count": GameState.npcs_on_map.size(),
			"drop_count": GameState.drops_on_map.size(),
			"inventory_count": GameState.inventory_items.size(),
			"equipped_ids": GameState.equipped_ids,
			"learned_skills_count": GameState.learned_skills.size(),
			"active_buffs": GameState.active_buffs,
			"quickslots": GameState.quickslots,
			"monsterbook_unlocked_count": GameState.monsterbook_unlocked.size(),
			"monsterbook_registered_cards_count": GameState.monsterbook_registered_cards.size(),
			"monsterbook_transformed_mob_id": GameState.monsterbook_transformed_mob_id,
			"monsterbook_passive_bonus": GameState.monsterbook_passive_bonus,
			"last_notice": GameState.last_notice,
		}
	var net_snap := {}
	if NetworkClient != null:
		net_snap = {
			"connected": NetworkClient.is_ws_connected(),
			"connecting": NetworkClient.is_ws_connecting(),
			"url": NetworkClient.get_server_url(),
		}
	return {
		"ok": true,
		"timestamp_ms": Time.get_ticks_msec(),
		"pid": OS.get_process_id(),
		"fps": Engine.get_frames_per_second(),
		"frame_ms": snappedf(_last_frame_ms, 0.1),
		"scene": scene_path,
		"recording": _recording,
		"open_windows": _get_open_windows(),
		"player": player_snap,
		"game_state": gs_snap,
		"network": net_snap,
		"audio": build_audio_status(),
		"errors": _errors_log.slice(maxi(0, _errors_log.size() - 40)),
		"ws_recent": _ws_log.slice(maxi(0, _ws_log.size() - 60)),
	}


func build_scene_tree_dump() -> Dictionary:
	var cur := get_tree().current_scene
	var nodes: Array[Dictionary] = []
	if cur != null:
		_collect_visible_nodes(cur, "", nodes, 240)
	return {
		"ok": true,
		"scene": cur.scene_file_path if cur != null else "",
		"count": nodes.size(),
		"nodes": nodes,
	}


func _collect_visible_nodes(node: Node, prefix: String, out: Array[Dictionary], limit: int) -> void:
	if out.size() >= limit or node == null:
		return
	var node_path := "%s/%s" % [prefix, node.name]
	var vis := true
	var entry := {
		"name": String(node.name),
		"class": node.get_class(),
		"path": node_path,
	}
	if node is CanvasItem:
		var ci := node as CanvasItem
		vis = ci.visible
		entry["visible"] = vis
		entry["z_index"] = ci.z_index
		if node is Control:
			var ctrl := node as Control
			var r := ctrl.get_global_rect()
			entry["rect"] = [snappedf(r.position.x, 0.1), snappedf(r.position.y, 0.1), snappedf(r.size.x, 0.1), snappedf(r.size.y, 0.1)]
		elif node is Node2D:
			var n2 := node as Node2D
			entry["pos"] = [snappedf(n2.global_position.x, 0.1), snappedf(n2.global_position.y, 0.1)]
	else:
		entry["visible"] = true

	if vis:
		out.append(entry)
		for child in node.get_children():
			if out.size() >= limit:
				break
			_collect_visible_nodes(child, node_path, out, limit)


# ==============================================================================
# Servidor HTTP local não-bloqueante (127.0.0.1:19876)
# ==============================================================================

func _poll_http_server(now_msec: int) -> void:
	if _tcp == null or not _tcp.is_listening():
		return

	while _tcp.is_connection_available():
		var peer := _tcp.take_connection()
		if peer != null:
			peer.set_no_delay(true)
			_clients.append({
				"peer": peer,
				"buf": PackedByteArray(),
				"started_msec": now_msec,
			})

	var idx := _clients.size() - 1
	while idx >= 0:
		var client: Dictionary = _clients[idx]
		var peer: StreamPeerTCP = client["peer"]
		peer.poll()
		var st := peer.get_status()
		if st == StreamPeerTCP.STATUS_NONE or st == StreamPeerTCP.STATUS_ERROR:
			_clients.remove_at(idx)
			idx -= 1
			continue

		var avail := peer.get_available_bytes()
		if avail > 0:
			var res := peer.get_data(mini(avail, 65536))
			if int(res[0]) == OK and res[1] is PackedByteArray:
				var buf: PackedByteArray = client["buf"]
				buf.append_array(res[1])
				client["buf"] = buf

		var raw_str := (client["buf"] as PackedByteArray).get_string_from_utf8()
		var header_end := raw_str.find("\r\n\r\n")
		var timed_out := (now_msec - int(client["started_msec"])) > HTTP_CLIENT_TIMEOUT_MSEC
		if header_end >= 0:
			var header_part := raw_str.substr(0, header_end)
			var body_part := raw_str.substr(header_end + 4)
			var content_len := _parse_content_length(header_part)
			if body_part.to_utf8_buffer().size() >= content_len or timed_out:
				_handle_http_request(peer, header_part, body_part)
				peer.disconnect_from_host()
				_clients.remove_at(idx)
		elif timed_out:
			peer.disconnect_from_host()
			_clients.remove_at(idx)
		idx -= 1


func _parse_content_length(header_part: String) -> int:
	for line in header_part.split("\r\n"):
		var lower := line.to_lower()
		if lower.begins_with("content-length:"):
			var v := line.substr(15).strip_edges()
			if v.is_valid_int():
				return maxi(0, int(v))
	return 0


func _handle_http_request(peer: StreamPeerTCP, header_part: String, body_part: String) -> void:
	var lines := header_part.split("\r\n")
	if lines.is_empty():
		_send_http_json(peer, 400, {"ok": false, "error": "Requisição vazia"})
		return
	var req_parts := lines[0].split(" ")
	if req_parts.size() < 2:
		_send_http_json(peer, 400, {"ok": false, "error": "Linha HTTP inválida"})
		return

	var method := req_parts[0].strip_edges().to_upper()
	var full_target := req_parts[1].strip_edges()
	var path := full_target
	var query: Dictionary = {}
	var q_pos := full_target.find("?")
	if q_pos >= 0:
		path = full_target.substr(0, q_pos)
		query = _parse_query(full_target.substr(q_pos + 1))

	if method == "OPTIONS":
		_send_http_json(peer, 200, {"ok": true})
		return

	var body_json: Dictionary = {}
	var trimmed_body := body_part.strip_edges()
	if not trimmed_body.is_empty():
		var parsed: Variant = JSON.parse_string(trimmed_body)
		if parsed is Dictionary:
			body_json = parsed

	match path:
		"/health":
			var cur := get_tree().current_scene
			_send_http_json(peer, 200, {
				"ok": true,
				"pid": OS.get_process_id(),
				"fps": Engine.get_frames_per_second(),
				"frame_ms": snappedf(_last_frame_ms, 0.1),
				"recording": _recording,
				"hmr_enabled": HotReloader.is_hmr_enabled() if HotReloader != null else false,
				"headless": _is_headless,
				"port": _port,
				"map_id": GameState.current_map_id if GameState != null else 0,
				"scene": cur.scene_file_path if cur != null else "",
			})
		"/state":
			_send_http_json(peer, 200, build_state_snapshot())
		"/tree":
			_send_http_json(peer, 200, build_scene_tree_dump())
		"/screenshot":
			var out_path := str(query.get("path", DEFAULT_SCREENSHOT_PATH))
			var res := capture_screenshot(out_path)
			_send_http_json(peer, 200 if bool(res.get("ok", false)) else 400, res)
		"/audio/status":
			_send_http_json(peer, 200, build_audio_status())
		"/capture/start":
			var fps := int(body_json.get("fps", 12))
			var max_sec := float(body_json.get("max_seconds", 15.0))
			var rec_audio := bool(body_json.get("audio", true))
			_send_http_json(peer, 200, start_capture(fps, max_sec, rec_audio))
		"/capture/dump", "/capture/stop":
			_send_http_json(peer, 200, dump_capture(true))
		"/reload":
			var target := str(body_json.get("target", query.get("target", "auto")))
			var r_res := HotReloader.reload_target(target) if HotReloader != null else {"ok": false, "error": "HotReloader indisponível"}
			_send_http_json(peer, 200 if bool(r_res.get("ok", false)) else 400, r_res)
		"/restart":
			_send_http_json(peer, 200, {"ok": true, "restarting": true})
			if HotReloader != null:
				HotReloader.call_deferred("fast_restart")
		_:
			_send_http_json(peer, 404, {"ok": false, "error": "Rota não encontrada: %s" % path})


func _parse_query(qs: String) -> Dictionary:
	var out: Dictionary = {}
	for pair in qs.split("&", false):
		var eq := pair.find("=")
		if eq >= 0:
			var k := pair.substr(0, eq).uri_decode()
			var v := pair.substr(eq + 1).uri_decode()
			out[k] = v
		else:
			out[pair.uri_decode()] = "1"
	return out


func _send_http_json(peer: StreamPeerTCP, status_code: int, payload: Dictionary) -> void:
	var status_text := "OK"
	if status_code == 400:
		status_text = "Bad Request"
	elif status_code == 404:
		status_text = "Not Found"
	var body := JSON.stringify(payload)
	var body_bytes := body.to_utf8_buffer()
	var header := (
		"HTTP/1.1 %d %s\r\n" % [status_code, status_text]
		+ "Content-Type: application/json; charset=utf-8\r\n"
		+ "Access-Control-Allow-Origin: *\r\n"
		+ "Access-Control-Allow-Methods: GET, POST, OPTIONS\r\n"
		+ "Access-Control-Allow-Headers: Content-Type\r\n"
		+ "Content-Length: %d\r\n" % body_bytes.size()
		+ "Connection: close\r\n\r\n"
	)
	var resp := header.to_utf8_buffer()
	resp.append_array(body_bytes)
	peer.put_data(resp)


# ==============================================================================
# Telemetria JSONL & Handlers
# ==============================================================================

func _on_ws_sent(msg_type: String, seq: int, _payload: Dictionary) -> void:
	var rec := {
		"t_ms": Time.get_ticks_msec(),
		"kind": "ws_send",
		"type": msg_type,
		"seq": seq,
	}
	_ws_log.append(rec)
	if _ws_log.size() > MAX_WS_LOG:
		_ws_log.pop_front()
	if msg_type != "player.move" and msg_type != "ping" and msg_type != "pong":
		_write_telemetry(rec)


func _on_ws_received(msg_type: String, seq: int, _payload: Dictionary) -> void:
	var rec := {
		"t_ms": Time.get_ticks_msec(),
		"kind": "ws_recv",
		"type": msg_type,
		"seq": seq,
	}
	_ws_log.append(rec)
	if _ws_log.size() > MAX_WS_LOG:
		_ws_log.pop_front()
	if msg_type != "player.move" and msg_type != "mob.move" and msg_type != "ping" and msg_type != "pong":
		_write_telemetry(rec)


func _on_audio_event(kind: String, id: String, meta: Dictionary) -> void:
	_write_telemetry({
		"t_ms": Time.get_ticks_msec(),
		"kind": "audio",
		"event": kind,
		"id": id,
		"meta": meta,
	})


func _on_hmr_reloaded(target: String, files: Array) -> void:
	_write_telemetry({
		"t_ms": Time.get_ticks_msec(),
		"kind": "hmr",
		"target": target,
		"files": files,
	})


func _write_telemetry(entry: Dictionary) -> void:
	var f := FileAccess.open(TELEMETRY_PATH, FileAccess.READ_WRITE)
	if f == null:
		f = FileAccess.open(TELEMETRY_PATH, FileAccess.WRITE)
	if f == null:
		return
	f.seek_end()
	f.store_line(JSON.stringify(entry))
	f.close()


func _write_json_file(abs_path: String, obj: Dictionary) -> void:
	var f := FileAccess.open(abs_path, FileAccess.WRITE)
	if f == null:
		return
	f.store_string(JSON.stringify(obj, "  ") + "\n")
	f.close()

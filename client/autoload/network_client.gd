extends Node

## Cliente WebSocket autoritativo (envelope JSON {type, seq, payload}) alinhado 1:1 com shared/protocol/messages.json.

signal connected
signal disconnected(reason: String)
signal connection_error(message: String)
signal message_received(msg_type: String, seq: int, payload: Dictionary)
signal message_sent(msg_type: String, seq: int, payload: Dictionary)

# Sinais tipados para todas as mensagens S->C do protocolo congelado v1.0.0
signal auth_login_ok(payload: Dictionary)
signal auth_error(payload: Dictionary)
signal channel_list_received(payload: Dictionary)
signal channel_selected(payload: Dictionary)
signal char_list_received(payload: Dictionary)
signal char_check_name_result(payload: Dictionary)
signal char_created(payload: Dictionary)
signal char_deleted(payload: Dictionary)
signal char_selected(payload: Dictionary)
signal world_snapshot_received(payload: Dictionary)
signal player_appear(payload: Dictionary)
signal player_leave(payload: Dictionary)
signal player_move(payload: Dictionary)
signal player_jump(payload: Dictionary)
signal player_dash(payload: Dictionary)
signal player_attack(payload: Dictionary)
signal player_exp(payload: Dictionary)
signal map_changed(payload: Dictionary)
signal npc_dialog(payload: Dictionary)
signal quest_state(payload: Dictionary)
signal mob_damaged(payload: Dictionary)
signal mob_die(payload: Dictionary)
signal mob_respawn(payload: Dictionary)
signal chat_message(payload: Dictionary)
signal tutorial_state(payload: Dictionary)
signal notice_received(payload: Dictionary)
signal pong_received(payload: Dictionary)

# Sinais tipados v1.1.0 / v1.2.0 (Inventário, Stats, Skills, Buffs, Drops, Livro de Monstros)
signal inventory_update(payload: Dictionary)
signal player_stats_update(payload: Dictionary)
signal player_skill(payload: Dictionary)
signal player_buff_update(payload: Dictionary)
signal player_death(payload: Dictionary)
signal player_revived(payload: Dictionary)
signal drop_spawn(payload: Dictionary)
signal drop_pickup(payload: Dictionary)
signal drop_disappear(payload: Dictionary)
signal monsterbook_state(payload: Dictionary)

# Sinais tipados v1.2.1 (Quickslots persistidos, Mob AI combate/movimento)
signal player_quickslots_update(payload: Dictionary)
signal mob_move(payload: Dictionary)
signal mob_attack(payload: Dictionary)

const DEFAULT_SERVER_URL := "ws://127.0.0.1:8081/ws"
const PING_INTERVAL_SEC := 20.0
const CONNECT_TIMEOUT_SEC := 8.0

var server_url: String = DEFAULT_SERVER_URL
var _peer: WebSocketPeer = WebSocketPeer.new()
var _seq: int = 0
var _was_open: bool = false
var _connecting: bool = false
var _connect_elapsed: float = 0.0
var _ping_elapsed: float = 0.0
var _pending_queue: Array[String] = []


func _ready() -> void:
	var env_url := OS.get_environment("WK_SERVER_URL").strip_edges()
	if not env_url.is_empty():
		server_url = env_url


func get_server_url() -> String:
	return server_url


func is_ws_connected() -> bool:
	return _peer.get_ready_state() == WebSocketPeer.STATE_OPEN


func is_ws_connecting() -> bool:
	return _peer.get_ready_state() == WebSocketPeer.STATE_CONNECTING


func connect_to_server(url: String = "") -> int:
	if not url.is_empty():
		server_url = url
	var state := _peer.get_ready_state()
	if state == WebSocketPeer.STATE_OPEN or state == WebSocketPeer.STATE_CONNECTING:
		return OK

	_peer = WebSocketPeer.new()
	_peer.inbound_buffer_size = 1024 * 1024
	_peer.outbound_buffer_size = 256 * 1024
	var err := _peer.connect_to_url(server_url)
	if err != OK:
		_connecting = false
		connection_error.emit("Não foi possível iniciar conexão com %s (erro %d)." % [server_url, err])
		return err

	_connecting = true
	_was_open = false
	_connect_elapsed = 0.0
	_ping_elapsed = 0.0
	return OK


func disconnect_from_server(code: int = 1000, reason: String = "Encerrado pelo jogador") -> void:
	_pending_queue.clear()
	_connecting = false
	var state := _peer.get_ready_state()
	if state == WebSocketPeer.STATE_OPEN or state == WebSocketPeer.STATE_CONNECTING:
		_peer.close(code, reason)
	_was_open = false


func _process(delta: float) -> void:
	var state := _peer.get_ready_state()
	if state == WebSocketPeer.STATE_CLOSED and not _connecting and not _was_open:
		return

	_peer.poll()
	state = _peer.get_ready_state()

	match state:
		WebSocketPeer.STATE_CONNECTING:
			_connect_elapsed += delta
			if _connect_elapsed >= CONNECT_TIMEOUT_SEC:
				_connecting = false
				_pending_queue.clear()
				_peer.close(1001, "Timeout")
				connection_error.emit("Tempo esgotado ao conectar ao servidor (%s)." % server_url)
		WebSocketPeer.STATE_OPEN:
			if not _was_open:
				_was_open = true
				_connecting = false
				_ping_elapsed = 0.0
				_flush_queue()
				connected.emit()

			_ping_elapsed += delta
			if _ping_elapsed >= PING_INTERVAL_SEC:
				_ping_elapsed = 0.0
				send_ping()

			while _peer.get_available_packet_count() > 0:
				var pkt := _peer.get_packet()
				if _peer.was_string_packet():
					_handle_raw_message(pkt.get_string_from_utf8())
				else:
					_handle_raw_message(pkt.get_string_from_utf8())
		WebSocketPeer.STATE_CLOSING:
			pass
		WebSocketPeer.STATE_CLOSED:
			var close_code := _peer.get_close_code()
			var close_reason := _peer.get_close_reason()
			var was_trying := _connecting
			var had_open := _was_open
			_connecting = false
			_was_open = false
			_pending_queue.clear()
			if was_trying and not had_open:
				connection_error.emit("Servidor indisponível em %s. Verifique se o servidor Go está em execução." % server_url)
			elif had_open:
				var msg := close_reason if not close_reason.is_empty() else "Conexão encerrada (código %d)." % close_code
				disconnected.emit(msg)


func _flush_queue() -> void:
	while not _pending_queue.is_empty() and _peer.get_ready_state() == WebSocketPeer.STATE_OPEN:
		var raw: String = _pending_queue.pop_front()
		_peer.send_text(raw)


func send_message(msg_type: String, payload: Dictionary = {}) -> int:
	_seq += 1
	var envelope := {
		"type": msg_type,
		"seq": _seq,
		"payload": payload,
	}
	var raw := JSON.stringify(envelope)
	message_sent.emit(msg_type, _seq, payload)
	var state := _peer.get_ready_state()
	if state == WebSocketPeer.STATE_OPEN:
		_peer.send_text(raw)
	else:
		_pending_queue.append(raw)
		if state == WebSocketPeer.STATE_CLOSED:
			connect_to_server()
	return _seq


func _handle_raw_message(raw: String) -> void:
	var parsed: Variant = JSON.parse_string(raw)
	if not (parsed is Dictionary):
		push_warning("NetworkClient: frame JSON inválido recebido: %s" % raw.left(120))
		return

	var msg_type := str(parsed.get("type", ""))
	var seq := int(parsed.get("seq", 0))
	var payload_var: Variant = parsed.get("payload", {})
	var payload: Dictionary = payload_var if payload_var is Dictionary else {}

	message_received.emit(msg_type, seq, payload)

	match msg_type:
		"auth.login_ok":
			GameState.set_auth_session(payload)
			auth_login_ok.emit(payload)
		"auth.error":
			auth_error.emit(payload)
		"channel.list":
			var srv: Variant = payload.get("servers", [])
			if srv is Array:
				GameState.set_servers(srv)
			channel_list_received.emit(payload)
		"channel.selected":
			GameState.set_channel_selected(payload)
			channel_selected.emit(payload)
		"char.list":
			GameState.set_character_list(payload)
			char_list_received.emit(payload)
		"char.check_name_result":
			char_check_name_result.emit(payload)
		"char.created":
			if bool(payload.get("ok", false)) and payload.get("character") is Dictionary:
				GameState.add_or_update_character(payload["character"])
			char_created.emit(payload)
		"char.deleted":
			if bool(payload.get("ok", false)):
				GameState.remove_character_slot(int(payload.get("slot", -1)))
			char_deleted.emit(payload)
		"char.selected":
			if bool(payload.get("ok", false)):
				GameState.active_char_id = int(payload.get("char_id", 0))
				GameState.active_char_name = str(payload.get("name", ""))
				GameState.pending_map_id = int(payload.get("map_id", 300))
			char_selected.emit(payload)
		"world.snapshot":
			GameState.apply_world_snapshot(payload)
			world_snapshot_received.emit(payload)
		"player.appear":
			var igid := int(payload.get("in_game_id", 0))
			if igid != 0 and igid != GameState.get_self_in_game_id():
				GameState.remote_players[igid] = payload
			player_appear.emit(payload)
		"player.leave":
			var igid := int(payload.get("in_game_id", 0))
			GameState.remote_players.erase(igid)
			player_leave.emit(payload)
		"player.move":
			player_move.emit(payload)
		"player.jump":
			player_jump.emit(payload)
		"player.dash":
			player_dash.emit(payload)
		"player.attack":
			player_attack.emit(payload)
		"player.exp":
			GameState.apply_player_exp(payload)
			player_exp.emit(payload)
		"map.changed":
			GameState.apply_map_changed(payload)
			map_changed.emit(payload)
		"npc.dialog":
			npc_dialog.emit(payload)
		"quest.state":
			GameState.apply_quest_state(payload)
			quest_state.emit(payload)
		"mob.damaged":
			mob_damaged.emit(payload)
		"mob.die":
			mob_die.emit(payload)
		"mob.respawn":
			mob_respawn.emit(payload)
		"mob.move":
			mob_move.emit(payload)
		"mob.attack":
			GameState.apply_mob_attack(payload)
			mob_attack.emit(payload)
		"chat.message":
			var line := str(payload.get("text", ""))
			if not line.is_empty():
				GameState.append_chat(line)
			chat_message.emit(payload)
		"tutorial.state":
			GameState.apply_tutorial_state(payload)
			tutorial_state.emit(payload)
		"inventory.update":
			GameState.apply_inventory_update(payload)
			inventory_update.emit(payload)
		"player.stats_update":
			GameState.apply_stats_update(payload)
			player_stats_update.emit(payload)
		"player.skill":
			GameState.apply_player_skill(payload)
			player_skill.emit(payload)
		"player.buff_update":
			GameState.apply_buff_update(payload)
			player_buff_update.emit(payload)
		"player.death":
			GameState.apply_player_death(payload)
			player_death.emit(payload)
		"player.revived":
			GameState.apply_player_revived(payload)
			player_revived.emit(payload)
		"player.quickslots_update":
			GameState.apply_quickslots_update(payload)
			player_quickslots_update.emit(payload)
		"drop.spawn":
			GameState.apply_drop_spawn(payload)
			drop_spawn.emit(payload)
		"drop.pickup":
			GameState.apply_drop_pickup(payload)
			drop_pickup.emit(payload)
		"drop.disappear":
			GameState.apply_drop_disappear(payload)
			drop_disappear.emit(payload)
		"monsterbook.state":
			GameState.apply_monsterbook_state(payload, seq)
			monsterbook_state.emit(payload)
		"notice":
			var lvl := str(payload.get("level", "info"))
			var msg := str(payload.get("message", ""))
			var lines: Variant = payload.get("lines", [])
			if lines is Array and not lines.is_empty():
				for l in lines:
					GameState.append_notice(lvl, str(l))
			elif not msg.is_empty():
				GameState.append_notice(lvl, msg)
			notice_received.emit(payload)
		"pong":
			pong_received.emit(payload)
		"ping":
			send_message("pong", {"timestamp_ms": int(payload.get("timestamp_ms", Time.get_ticks_msec()))})
		_:
			push_warning("NetworkClient: tipo de mensagem desconhecido: %s" % msg_type)


# ==============================================================================
# Métodos tipados C->S (alinhados 1:1 com shared/protocol/messages.json)
# ==============================================================================

func send_auth_login(username: String, password: String) -> int:
	return send_message("auth.login", {
		"username": username,
		"password": password,
	})


func send_channel_list() -> int:
	return send_message("channel.list", {})


func send_channel_select(world_id: int, channel_id: int) -> int:
	return send_message("channel.select", {
		"world_id": world_id,
		"channel_id": channel_id,
	})


func send_channel_leave() -> int:
	return send_message("channel.leave", {})


func send_char_list() -> int:
	return send_message("char.list", {})


func send_char_check_name(char_name: String) -> int:
	return send_message("char.check_name", {
		"name": char_name,
	})


func send_char_create(
	slot: int,
	char_name: String,
	class_id: int,
	gender: int,
	hair_index: int,
	face_index: int,
	shirt_index: int,
	bottom_index: int
) -> int:
	return send_message("char.create", {
		"slot": slot,
		"name": char_name,
		"class_id": class_id,
		"gender": gender,
		"hair_index": hair_index,
		"face_index": face_index,
		"shirt_index": shirt_index,
		"bottom_index": bottom_index,
	})


func send_char_delete(slot: int, char_name: String) -> int:
	return send_message("char.delete", {
		"slot": slot,
		"name": char_name,
	})


func send_char_select(slot: int, char_name: String) -> int:
	return send_message("char.select", {
		"slot": slot,
		"name": char_name,
	})


func send_world_enter(char_name: String = "") -> int:
	var target_name := char_name if not char_name.is_empty() else GameState.active_char_name
	return send_message("world.enter", {
		"char_name": target_name,
	})


func send_player_move(
	x: float,
	y: float,
	vx: float,
	vy: float,
	facing: int,
	state: String,
	is_sit: bool = false
) -> int:
	return send_message("player.move", {
		"in_game_id": GameState.get_self_in_game_id(),
		"x": x,
		"y": y,
		"vx": vx,
		"vy": vy,
		"facing": facing,
		"state": state,
		"is_sit": is_sit,
	})


func send_player_jump(x: float, y: float, facing: int, double_jump: bool = false) -> int:
	return send_message("player.jump", {
		"in_game_id": GameState.get_self_in_game_id(),
		"x": x,
		"y": y,
		"facing": facing,
		"double_jump": double_jump,
	})


func send_player_dash(direction: int, x: float, y: float, flag: int = 1) -> int:
	return send_message("player.dash", {
		"in_game_id": GameState.get_self_in_game_id(),
		"direction": direction,
		"x": x,
		"y": y,
		"flag": flag,
	})


func send_player_attack(x: float, y: float, facing: int, attack_type: String = "melee") -> int:
	return send_message("player.attack", {
		"in_game_id": GameState.get_self_in_game_id(),
		"x": x,
		"y": y,
		"facing": facing,
		"attack_type": attack_type,
	})


func send_map_change(target_map_id: int) -> int:
	return send_message("map.change", {
		"target_map_id": target_map_id,
	})


func send_npc_talk(npc_id: int, object_id: int = 0) -> int:
	return send_message("npc.talk", {
		"npc_id": npc_id,
		"object_id": object_id,
	})


func send_quest_accept(quest_id: int, npc_id: int) -> int:
	return send_message("quest.accept", {
		"quest_id": quest_id,
		"npc_id": npc_id,
	})


func send_quest_complete(quest_id: int, npc_id: int) -> int:
	return send_message("quest.complete", {
		"quest_id": quest_id,
		"npc_id": npc_id,
	})


func send_mob_damage(object_id: int, skill_id: int = 0) -> int:
	return send_message("mob.damage", {
		"object_id": object_id,
		"skill_id": skill_id,
	})


func send_chat(raw_text: String, sender_prefix: String = "") -> int:
	var trimmed := raw_text.strip_edges()
	if trimmed.is_empty():
		return 0
	var final_text := trimmed
	if not final_text.contains(" : "):
		var nick := sender_prefix if not sender_prefix.is_empty() else GameState.get_self_name()
		if nick.is_empty():
			nick = GameState.username if not GameState.username.is_empty() else "Aventureiro"
		final_text = "%s : %s" % [nick, trimmed]
	return send_message("chat.send", {
		"text": final_text,
	})


func send_tutorial_progress(step: int) -> int:
	return send_message("tutorial.progress", {
		"step": step,
	})


func send_ping() -> int:
	return send_message("ping", {
		"timestamp_ms": Time.get_ticks_msec(),
	})


# ==============================================================================
# Métodos tipados C->S v1.1.0 / v1.2.0 (Inventário, Drops, Stats, Skills, MonsterBook, Loja)
# ==============================================================================

func send_inventory_move(container: int, from_slot: int, to_slot: int) -> int:
	return send_message("inventory.move", {
		"container": container,
		"from_slot": from_slot,
		"to_slot": to_slot,
	})


func send_inventory_use(container: int, slot: int, uid: int = 0, item_id: int = 0) -> int:
	var payload: Dictionary = {
		"container": container,
		"slot": slot,
	}
	if uid > 0:
		payload["uid"] = uid
	if item_id > 0:
		payload["item_id"] = item_id
	return send_message("inventory.use", payload)


func send_inventory_equip(
	from_container: int,
	from_slot: int,
	target_slot: int,
	uid: int = 0,
	cosmetic: bool = false
) -> int:
	var payload: Dictionary = {
		"from_container": from_container,
		"from_slot": from_slot,
		"target_slot": target_slot,
		"cosmetic": cosmetic,
	}
	if uid > 0:
		payload["uid"] = uid
	return send_message("inventory.equip", payload)


func send_inventory_unequip(
	from_container: int,
	from_slot: int,
	target_slot: int = -1,
	uid: int = 0
) -> int:
	var payload: Dictionary = {
		"from_container": from_container,
		"from_slot": from_slot,
		"target_slot": target_slot,
	}
	if uid > 0:
		payload["uid"] = uid
	return send_message("inventory.unequip", payload)


func send_inventory_drop(
	container: int,
	slot: int,
	amount: int,
	uid: int = 0,
	zed_amount: int = 0
) -> int:
	var payload: Dictionary = {
		"container": container,
		"slot": slot,
		"amount": amount,
	}
	if uid > 0:
		payload["uid"] = uid
	if zed_amount > 0:
		payload["zed_amount"] = zed_amount
	return send_message("inventory.drop", payload)


func send_player_alloc_stat(stat_index: int, amount: int = 1) -> int:
	return send_message("player.alloc_stat", {
		"stat_index": stat_index,
		"amount": maxi(1, amount),
	})


func send_player_alloc_skill(skill_id: int) -> int:
	return send_message("player.alloc_skill", {
		"skill_id": skill_id,
	})


func send_player_skill(
	skill_id: int,
	skill_level: int,
	facing: int,
	x: float,
	y: float,
	target_object_id: int = 0,
	target_in_game_id: int = 0
) -> int:
	var payload: Dictionary = {
		"in_game_id": GameState.get_self_in_game_id(),
		"skill_id": skill_id,
		"skill_level": skill_level,
		"facing": facing,
		"x": x,
		"y": y,
	}
	if target_object_id > 0:
		payload["target_object_id"] = target_object_id
	if target_in_game_id > 0:
		payload["target_in_game_id"] = target_in_game_id
	return send_message("player.skill", payload)


func send_player_rest(resting: bool) -> int:
	return send_message("player.rest", {
		"resting": resting,
	})


func send_player_revive() -> int:
	return send_message("player.revive", {})


func send_player_set_quickslot(slot: int, kind: String, id: int) -> int:
	return send_message("player.set_quickslot", {
		"slot": slot,
		"kind": kind,
		"id": id,
	})


func send_drop_pickup(object_id: int) -> int:
	return send_message("drop.pickup", {
		"object_id": object_id,
	})


func send_monsterbook_list() -> int:
	return send_message("monsterbook.list", {})


func send_monsterbook_transform(mob_id: int) -> int:
	return send_message("monsterbook.transform", {
		"mob_id": mob_id,
	})


func send_shop_buy(npc_id: int, shop_index: int, quantity: int = 1) -> int:
	return send_message("shop.buy", {
		"npc_id": npc_id,
		"shop_index": shop_index,
		"quantity": maxi(1, quantity),
	})


func send_shop_sell(
	npc_id: int,
	container: int,
	slot: int,
	quantity: int = 1,
	uid: int = 0
) -> int:
	var payload: Dictionary = {
		"npc_id": npc_id,
		"container": container,
		"slot": slot,
		"quantity": maxi(1, quantity),
	}
	if uid > 0:
		payload["uid"] = uid
	return send_message("shop.sell", payload)


func send_warper_use(npc_id: int, route_index: int) -> int:
	return send_message("warper.use", {
		"npc_id": npc_id,
		"route_index": route_index,
	})

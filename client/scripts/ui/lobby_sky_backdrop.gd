extends Control

## Fundo clássico das telas de Lobby (Login, Canal, Seleção e Criação de Personagem):
## 1) Céu limpo + Castelo de Elgale + Aeronaves (sky_x_1b original 2010)
## 2) Camada contínua de nuvens em parallax (da direita para a esquerda, sincronizada pelo relógio global)
## 3) Vila em primeiro plano recortada (nuvens deslizam atrás dos telhados e do logo)

const CLOUD_TEXTURES: Array[Texture2D] = [
	preload("res://assets/ui/login/kit/login_cloud_01.png"),
	preload("res://assets/ui/login/kit/login_cloud_02.png"),
	preload("res://assets/ui/login/kit/login_cloud_03.png"),
	preload("res://assets/ui/login/kit/login_cloud_04.png"),
	preload("res://assets/ui/login/kit/login_cloud_05.png"),
]

# Configuração calibrada pela captura 2010 (~22-26 px/s da direita para a esquerda)
const CLOUD_SPECS := [
	{"tex_idx": 0, "y": 42.0, "scale": 0.96, "speed": 24.0, "phase": 740.0, "alpha": 0.80},
	{"tex_idx": 3, "y": 135.0, "scale": 0.84, "speed": 18.5, "phase": 190.0, "alpha": 0.72},
	{"tex_idx": 1, "y": -14.0, "scale": 0.82, "speed": 21.0, "phase": 40.0, "alpha": 0.74},
	{"tex_idx": 4, "y": 64.0, "scale": 0.80, "speed": 26.5, "phase": 1160.0, "alpha": 0.76},
	{"tex_idx": 2, "y": 195.0, "scale": 0.72, "speed": 14.5, "phase": 560.0, "alpha": 0.66},
	{"tex_idx": 1, "y": 112.0, "scale": 0.68, "speed": 16.0, "phase": 930.0, "alpha": 0.64},
]

const VIEWPORT_WIDTH := 1024.0
const WRAP_MARGIN := 140.0

@onready var clouds_layer: Control = %CloudsLayer

var _cloud_entries: Array[Dictionary] = []


func _ready() -> void:
	_build_clouds()
	_update_cloud_positions()


func _process(_delta: float) -> void:
	_update_cloud_positions()


func _build_clouds() -> void:
	for child in clouds_layer.get_children():
		child.queue_free()
	_cloud_entries.clear()

	for i in range(CLOUD_SPECS.size()):
		var spec: Dictionary = CLOUD_SPECS[i]
		var tex: Texture2D = CLOUD_TEXTURES[int(spec["tex_idx"]) % CLOUD_TEXTURES.size()]
		var sc: float = float(spec["scale"])
		var sprite := Sprite2D.new()
		sprite.name = "Cloud_%02d" % i
		sprite.centered = false
		sprite.texture = tex
		sprite.texture_filter = CanvasItem.TEXTURE_FILTER_LINEAR
		sprite.scale = Vector2(sc, sc)
		sprite.modulate = Color(1.0, 1.0, 1.0, float(spec["alpha"]))
		clouds_layer.add_child(sprite)

		var drawn_w: float = float(tex.get_width()) * sc
		var span: float = VIEWPORT_WIDTH + drawn_w + WRAP_MARGIN * 2.0
		_cloud_entries.append({
			"sprite": sprite,
			"y": float(spec["y"]),
			"speed": float(spec["speed"]),
			"phase": float(spec["phase"]),
			"drawn_w": drawn_w,
			"span": span,
		})


func _update_cloud_positions() -> void:
	var t_sec: float = float(Time.get_ticks_msec()) * 0.001
	for entry in _cloud_entries:
		var sprite: Sprite2D = entry["sprite"]
		var speed: float = entry["speed"]
		var phase: float = entry["phase"]
		var drawn_w: float = entry["drawn_w"]
		var span: float = entry["span"]
		# Deslocamento contínuo direita -> esquerda com wrap suave fora da viewport
		var wrapped: float = fposmod(phase - t_sec * speed, span)
		sprite.position = Vector2(wrapped - drawn_w - WRAP_MARGIN, float(entry["y"]))

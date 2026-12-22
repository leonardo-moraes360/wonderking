#!/usr/bin/env python3
"""Export Wonder King classic Skills catalog, 32x32 real icons, 2x HD UI kit & VFX.

Strict Anti-P2W / Classic policy:
  - Source of truth: shared/data/skills.json (wk-us-2010-01 basemagicdata.dat)
    + shared/data/steam_wk3_ptbr.json (official PT-BR localization).
  - ZERO 4th job skills (req_job > 20 strictly rejected).
  - ZERO Cash / Auto-Battle / P2W skills.
  - Real 32x32 pixel-art icons extracted 1:1 from render/extracted-2010/magicpic_{1,2,3}_ARGB1555.png.
  - Real additive combat/buff VFX strips extracted from render/extracted-2010/*_effectpic_*.png.
  - Clean 2x HD Wonder King 2007-2010 glossy Skill Window UI kit (ZERO baked text).

Outputs:
  - wonder-world/shared/data/skills_catalog.json
  - wonder-world/client/assets/ui/skills/*.png + *.tres
  - wonder-world/client/assets/ui/skills/icons/skill_<id>.png
  - wonder-world/client/assets/ui/skills/fx/vfx_<style>.png + vfx_<style>.tres
"""

from __future__ import annotations

import json
import math
import os
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw, ImageFilter

GAME_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("WK_RESEARCH_ROOT", str(GAME_ROOT.parent / "wonder-king")))
SKILLS_RAW_PATH = REPO_ROOT / "shared" / "data" / "skills.json"
PTBR_PATH = REPO_ROOT / "shared" / "data" / "steam_wk3_ptbr.json"
RENDER_2010 = REPO_ROOT / "render" / "extracted-2010"

OUT_CATALOG = GAME_ROOT / "shared" / "data" / "skills_catalog.json"
OUT_UI_DIR = GAME_ROOT / "client" / "assets" / "ui" / "skills"
OUT_ICONS_DIR = OUT_UI_DIR / "icons"
OUT_FX_DIR = OUT_UI_DIR / "fx"

# Canonical class definitions (Job 1..4 + Basic 0 + Classic Job 2 5..12; ZERO Job 4)
CLASSES_META: list[dict[str, Any]] = [
    {"class_id": 0, "name_ptbr": "Básico", "name_en": "Basic", "job2_ids": []},
    {"class_id": 1, "name_ptbr": "Espadachim", "name_en": "Swordsman", "job2_ids": [5, 6]},
    {"class_id": 2, "name_ptbr": "Mago", "name_en": "Mage", "job2_ids": [7, 8]},
    {"class_id": 3, "name_ptbr": "Ladino", "name_en": "Thief", "job2_ids": [9, 10]},
    {"class_id": 4, "name_ptbr": "Batedor", "name_en": "Scout", "job2_ids": [11, 12]},
]

JOB_NAMES_PTBR: dict[int, str] = {
    0: "Básico",
    1: "Espadachim",
    2: "Mago",
    3: "Ladino",
    4: "Batedor",
    5: "Guerreiro",
    6: "Cavaleiro",
    7: "Sacerdote",
    8: "Feiticeiro",
    9: "Renegado",
    10: "Assassino",
    11: "Arqueiro",
    12: "Pistoleiro",
}

JOB2_TO_CLASS1: dict[int, int] = {
    5: 1, 6: 1,
    7: 2, 8: 2,
    9: 3, 10: 3,
    11: 4, 12: 4,
}

# Curated classic playable skill tree definitions (100% present in US-2010 basemagicdata.dat).
# Tuple fields:
#   skill_id, class_id, job_tier, kind_override(None|active|buff|passive),
#   is_starter, prereq_id, prereq_lv, range_px, aoe_radius_px, max_targets,
#   vfx_style, sfx_key, tree_col, tree_row, fallback_ptbr_name, fallback_ptbr_desc
SKILL_SPECS: list[tuple[Any, ...]] = [
    # --- Basic (Tier 0, all classes) ---
    (41, 0, 0, "buff", True, 0, 0, 0, 0, 0, "buff_heal", "ui_popup_open", 0, 0,
     "Descansar", "Senta-se para recuperar PV e PM rapidamente fora de combate."),

    # --- Espadachim (Class 1, Tier 1) ---
    (10, 1, 1, "active", True, 0, 0, 118, 0, 1, "sword_fire", "attack_melee", 0, 0,
     "Espada Flamejante", "Imbui a lâmina com fogo e desfere um golpe ardente no inimigo à frente."),
    (565, 1, 1, "active", False, 0, 0, 124, 0, 1, "sword_slash", "attack_melee", 1, 0,
     "Corte Ascendente", "Desfere um corte ascendente rápido que lança o inimigo ao ar."),
    (566, 1, 1, "passive", False, 0, 0, 0, 0, 0, "buff_sword", "ui_click", 2, 0,
     "Maestria em Armadura", "Aumenta permanentemente sua Defesa Física."),

    (585, 1, 1, "active", False, 10, 1, 150, 96, 3, "sword_fire", "attack_melee", 0, 1,
     "Ruptura de Chamas", "Carrega a arma com chamas e dispara uma onda de corte em área à frente."),
    (600, 1, 1, "active", False, 565, 1, 165, 64, 2, "sword_shock", "attack_melee", 1, 1,
     "Ferrão de Choque", "Gira a espada em alta velocidade e perfura os inimigos à frente."),
    (567, 1, 1, "passive", False, 0, 0, 0, 0, 0, "buff_sword", "ui_click", 2, 1,
     "Maestria em Armas", "Aumenta permanentemente seu Poder de Ataque Físico."),

    (597, 1, 1, "active", False, 585, 1, 170, 145, 4, "sword_slam", "attack_melee", 0, 2,
     "Queda Esmagadora", "Gira no ar e golpeia o chão com força devastadora, atingindo inimigos ao redor."),
    (568, 1, 1, "buff", False, 0, 0, 0, 0, 0, "buff_sword", "ui_popup_open", 1, 2,
     "Defesa", "Assume postura defensiva e reduz drasticamente o dano recebido."),
    (569, 1, 1, "buff", False, 568, 1, 0, 0, 0, "buff_sword", "level_up", 2, 2,
     "Fortalecer", "Eleva sua força combativa e PV máximo por um período prolongado."),

    # --- Mago (Class 2, Tier 1) ---
    (6, 2, 1, "active", True, 0, 0, 240, 0, 1, "mage_fire", "attack_magic", 0, 0,
     "Bola de Fogo", "Conjura e lança uma bola de fogo flamejante contra o inimigo à frente."),
    (573, 2, 1, "active", False, 0, 0, 250, 0, 1, "mage_holy", "attack_magic", 1, 0,
     "Estrela Cadente", "Dispara um projétil estelar arcano que explode ao atingir o alvo."),
    (148, 2, 1, "active", False, 0, 0, 240, 72, 2, "mage_lightning", "attack_magic", 2, 0,
     "Chamado do Raio", "Invoca um relâmpago celeste que atinge inimigos à frente."),

    (577, 2, 1, "active", False, 6, 1, 220, 120, 3, "mage_fire", "attack_magic", 0, 1,
     "Pilar de Fogo", "Ergue um pilar de chamas intensas que queima múltiplos inimigos."),
    (19, 2, 1, "active", False, 0, 0, 240, 84, 2, "mage_holy", "attack_magic", 1, 1,
     "Raio Sagrado", "Dispara uma esfera de luz sagrada que causa dano e restaura PV."),
    (579, 2, 1, "active", False, 0, 0, 250, 90, 2, "mage_ice", "attack_magic", 2, 1,
     "Míssil de Gelo", "Dispara cristais de gelo perfurantes que congelam e causam dano mágico."),

    (665, 2, 1, "active", False, 148, 1, 250, 140, 4, "mage_lightning", "attack_magic", 0, 2,
     "Choque Relâmpago", "Canaliza descargas elétricas no cajado e perfura inimigos em linha."),
    (575, 2, 1, "buff", False, 0, 0, 0, 0, 0, "buff_mage", "ui_popup_open", 1, 2,
     "Manto Mágico", "Envolve o conjurador em uma barreira arcana que converte parte do dano em PM."),
    (578, 2, 1, "buff", False, 575, 1, 0, 0, 0, "buff_mage", "level_up", 2, 2,
     "Sentido Mágico", "Amplia sua reserva máxima de PM e sintonia arcana temporariamente."),

    (605, 2, 1, "passive", False, 0, 0, 0, 0, 0, "buff_mage", "ui_click", 0, 3,
     "Convergência de Mana", "Aumenta permanentemente seu Poder de Ataque Mágico."),
    (606, 2, 1, "passive", False, 0, 0, 0, 0, 0, "buff_mage", "ui_click", 1, 3,
     "Treinamento Mental", "Aumenta permanentemente seu Espírito e regeneração de PM."),

    # --- Ladino (Class 3, Tier 1) ---
    (64, 3, 1, "active", True, 0, 0, 110, 0, 1, "thief_fire", "attack_dagger", 0, 0,
     "Brasa Ardente", "Imbui a adaga com chamas rápidas para um golpe veloz."),
    (609, 3, 1, "active", False, 0, 0, 118, 0, 1, "thief_slash", "attack_dagger", 1, 0,
     "Arranhão do Vendaval", "Executa um corte ascendente veloz que ergue o inimigo no ar."),
    (25, 3, 1, "buff", False, 0, 0, 0, 0, 0, "buff_thief", "dash", 2, 0,
     "Ocultação", "Esconde-se nas sombras aumentando evasão e furtividade temporariamente."),

    (613, 3, 1, "active", False, 0, 0, 145, 96, 3, "thief_shadow", "attack_dagger", 0, 1,
     "Dispersão de Areia", "Arremessa uma nuvem cortante à frente atingindo múltiplos inimigos."),
    (587, 3, 1, "active", False, 609, 1, 130, 64, 2, "thief_slash", "attack_dagger", 1, 1,
     "Chute Giratório", "Desfere uma sequência giratória veloz contra inimigos próximos."),
    (152, 3, 1, "buff", False, 0, 0, 0, 0, 0, "buff_thief", "level_up", 2, 1,
     "Taxa Crítica Aumentada", "Eleva significativamente a chance de acerto crítico por um tempo."),

    (607, 3, 1, "active", False, 587, 1, 155, 130, 4, "thief_shadow", "attack_dagger", 0, 2,
     "Corte do Redemoinho", "Gira velozmente cortando todos os inimigos ao redor em um tufão sombrio."),
    (581, 3, 1, "active", False, 607, 1, 165, 70, 2, "thief_shadow", "attack_dagger", 1, 2,
     "Ferroada Afiada", "Investe em postura de Lâmina Dupla com uma estocada perfurante letal."),
    (582, 3, 1, "active", False, 0, 0, 210, 110, 3, "thief_fire", "attack_dagger", 2, 2,
     "Shuriken Giratório", "Arremessa uma rajada giratória de shurikens nos inimigos à frente."),

    (611, 3, 1, "passive", False, 0, 0, 0, 0, 0, "buff_thief", "ui_click", 0, 3,
     "Movimento Mortal", "Aumenta permanentemente sua Agilidade e Esquiva."),
    (584, 3, 1, "passive", False, 0, 0, 0, 0, 0, "buff_thief", "ui_click", 1, 3,
     "Olho do Ladrão", "Aumenta permanentemente sua Esquiva e reflexos em combate."),
    (610, 3, 1, "passive", False, 0, 0, 0, 0, 0, "buff_thief", "ui_click", 2, 3,
     "Movimento Rápido", "Aumenta permanentemente sua Velocidade de Movimento."),

    # --- Batedor / Arqueiro (Class 4, Tier 1) ---
    (87, 4, 1, "active", True, 0, 0, 260, 0, 1, "archer_fire", "attack_bow", 0, 0,
     "Disparo Flamejante", "Imbui a flecha com fogo e dispara um tiro incendiário."),
    (121, 4, 1, "active", False, 0, 0, 260, 0, 1, "archer_multi", "attack_bow", 1, 0,
     "Disparo Duplo", "Dispara duas flechas consecutivas com alta precisão."),
    (593, 4, 1, "active", False, 0, 0, 165, 110, 3, "archer_wind", "attack_bow", 2, 0,
     "Força do Vento", "Cria uma rajada de vento cortante que empurra inimigos próximos."),

    (590, 4, 1, "active", False, 121, 1, 275, 72, 2, "archer_multi", "attack_bow", 0, 1,
     "Tiro Triplo", "Dispara três flechas rápidas em sequência contra os alvos à frente."),
    (592, 4, 1, "active", False, 593, 1, 210, 125, 3, "archer_wind", "attack_bow", 1, 1,
     "Martelo de Pedra", "Ergue pilares de pedra do solo à frente, repelindo inimigos."),
    (591, 4, 1, "buff", False, 0, 0, 0, 0, 0, "buff_archer", "dash", 2, 1,
     "Passo para Trás", "Recua com agilidade aumentando drasticamente sua esquiva."),

    (617, 4, 1, "active", False, 590, 1, 285, 80, 3, "archer_multi", "attack_bow", 0, 2,
     "Tiros Rápidos", "Saca o arco em velocidade extrema disparando uma saraivada penetrante."),
    (596, 4, 1, "active", False, 617, 1, 290, 140, 4, "archer_fire", "attack_bow", 1, 2,
     "Metralhadora Negra", "Dispara uma rajada pesada de múltiplos projéteis à frente."),
    (594, 4, 1, "buff", False, 0, 0, 0, 0, 0, "buff_archer", "level_up", 2, 2,
     "Alma do Atirador de Elite", "Aumenta sua Agilidade e dano crítico temporariamente."),

    (615, 4, 1, "passive", False, 0, 0, 0, 0, 0, "buff_archer", "ui_click", 0, 3,
     "Vento do Oceano", "Aumenta permanentemente sua Precisão de ataque."),
    (616, 4, 1, "passive", False, 0, 0, 0, 0, 0, "buff_archer", "ui_click", 1, 3,
     "Treino de Pontaria", "Aumenta permanentemente seu Poder de Ataque à Distância."),

    # --- Classic 2nd Job Preview (Tier 2, Lv 30, ZERO 4th job!) ---
    # Espadachim -> Guerreiro (5) / Cavaleiro (6)
    (125, 1, 2, "active", False, 0, 0, 145, 70, 2, "sword_slash", "attack_melee", 0, 0,
     "Combo de Espada", "Sequência veloz de múltiplos cortes de Guerreiro."),
    (248, 1, 2, "buff", False, 0, 0, 0, 0, 0, "buff_sword", "level_up", 1, 0,
     "Grito de Guerra", "Grito inspirador que amplia o poder ofensivo do Guerreiro."),
    (11, 1, 2, "active", False, 0, 0, 130, 80, 2, "sword_shock", "attack_melee", 0, 1,
     "Ataque de Escudo", "Investe com o escudo repelindo e atordoando inimigos à frente."),
    (161, 1, 2, "active", False, 0, 0, 155, 95, 3, "sword_slam", "attack_melee", 1, 1,
     "Corte Sagrado", "Golpe poderoso de Cavaleiro que rasga as defesas inimigas."),

    # Mago -> Sacerdote (7) / Feiticeiro (8)
    (18, 2, 2, "buff", False, 0, 0, 0, 0, 0, "buff_heal", "ui_popup_open", 0, 0,
     "Pressa", "Bênção de Sacerdote que acelera a velocidade de movimento."),
    (112, 2, 2, "buff", False, 0, 0, 0, 0, 0, "buff_mage", "level_up", 1, 0,
     "Proteção Divina", "Escudo sagrado que fortalece a defesa contra ataques."),
    (15, 2, 2, "active", False, 0, 0, 260, 120, 3, "mage_lightning", "attack_magic", 0, 1,
     "Choque Sombrio", "Esfera elétrica sombria do Feiticeiro que explode em área."),
    (17, 2, 2, "buff", False, 0, 0, 0, 0, 0, "buff_mage", "attack_magic", 1, 1,
     "Extração de Alma", "Converte vitalidade em mana pura para continuar conjurando."),

    # Ladino -> Renegado (9) / Assassino (10)
    (26, 3, 2, "active", False, 0, 0, 130, 0, 1, "thief_slash", "attack_dagger", 0, 0,
     "Furto", "Golpe ágil de Renegado com chance de saquear Zed adicional."),
    (86, 3, 2, "active", False, 0, 0, 165, 100, 3, "thief_fire", "attack_dagger", 1, 0,
     "Rompimento", "Corte explosivo que atinge múltiplos alvos em sequência."),
    (59, 3, 2, "buff", False, 0, 0, 0, 0, 0, "buff_thief", "jump", 0, 1,
     "Salto Alto", "Impulso acrobático de Assassino que amplia alcance de salto."),
    (288, 3, 2, "active", False, 0, 0, 230, 90, 3, "thief_shadow", "attack_dagger", 1, 1,
     "Rajada de Lanças", "Dispara um leque de shurikens sombrias à frente."),

    # Batedor -> Arqueiro (11) / Pistoleiro (12)
    (56, 4, 2, "active", False, 0, 0, 280, 110, 3, "archer_multi", "attack_bow", 0, 0,
     "Rajada de Flechas", "Chuva concentrada de flechas contra inimigos à frente."),
    (37, 4, 2, "active", False, 0, 0, 280, 90, 2, "mage_lightning", "attack_bow", 1, 0,
     "Flecha de Choque", "Flecha eletrificada que causa dano e paralisa o alvo."),
    (70, 4, 2, "active", False, 0, 0, 180, 120, 3, "archer_wind", "attack_bow", 0, 1,
     "Mina Venenosa", "Instala uma armadilha tóxica que explode ao contato."),
    (302, 4, 2, "active", False, 0, 0, 180, 120, 3, "mage_ice", "attack_bow", 1, 1,
     "Mina de Gelo", "Instala uma mina congelante que explode em estilhaços de gelo."),
]

# VFX extraction map: vfx_style -> (source_file, list_of_crop_boxes(x0,y0,x1,y1), target_frame_size(w,h), fps, loop)
VFX_SPECS: dict[str, tuple[str, list[tuple[int, int, int, int]], tuple[int, int], float, bool]] = {
    "sword_slash": (
        "swordman_effectpic_15_8b_DXT5.png",
        [(0, 0, 148, 215), (148, 0, 296, 215), (296, 0, 444, 215),
         (0, 255, 148, 425), (148, 255, 296, 425), (296, 255, 444, 425)],
        (144, 160), 16.0, False,
    ),
    "sword_fire": (
        "swordman_effectpic_13_8b_DXT5.png",
        [(0, 0, 170, 170), (170, 0, 340, 170), (340, 0, 510, 170),
         (0, 172, 170, 340), (170, 172, 340, 340), (340, 172, 510, 340)],
        (152, 152), 16.0, False,
    ),
    "sword_shock": (
        "swordman_effectpic_9_8b_DXT5.png",
        [(0, 0, 360, 86), (0, 96, 360, 176), (0, 180, 360, 260),
         (0, 264, 360, 346), (0, 350, 360, 434)],
        (192, 72), 15.0, False,
    ),
    "sword_slam": (
        "swordman_effectpic_16_8b_DXT5.png",
        [(0, 16, 256, 144), (256, 16, 512, 144), (0, 148, 256, 276), (256, 148, 512, 276)],
        (192, 112), 14.0, False,
    ),
    "mage_fire": (
        "magician_effectpic_7_8b_DXT5.png",
        [(0, 8, 152, 228), (152, 8, 304, 228), (304, 8, 456, 228),
         (0, 234, 152, 440), (152, 234, 304, 440)],
        (128, 168), 14.0, False,
    ),
    "mage_holy": (
        "magician_effectpic_2_8b_DXT5.png",
        [(0, 355, 112, 445), (112, 355, 224, 445), (224, 355, 336, 445),
         (336, 355, 448, 445), (0, 445, 112, 512)],
        (112, 112), 15.0, False,
    ),
    "mage_lightning": (
        "magician_effectpic_11_8b_DXT5.png",
        [(0, 134, 92, 358), (92, 134, 184, 358), (184, 134, 276, 358),
         (276, 134, 368, 358), (368, 134, 460, 358)],
        (96, 192), 16.0, False,
    ),
    "mage_ice": (
        "magician_effectpic_8_8b_DXT5.png",
        [(0, 6, 170, 164), (170, 6, 340, 164), (340, 6, 510, 164),
         (0, 168, 170, 336), (170, 168, 340, 336), (340, 168, 510, 336)],
        (144, 144), 15.0, False,
    ),
    "archer_wind": (
        "archer_effectpic_10_8b_DXT5.png",
        [(0, 8, 170, 88), (170, 8, 340, 88), (340, 8, 510, 88),
         (0, 90, 170, 172), (170, 90, 340, 172), (340, 90, 510, 172)],
        (168, 84), 16.0, False,
    ),
    "archer_multi": (
        "archer_effectpic_12_8b_DXT5.png",
        [(16, 0, 96, 115), (96, 0, 170, 115), (170, 0, 248, 115),
         (248, 0, 330, 115), (110, 340, 320, 415)],
        (160, 96), 16.0, False,
    ),
    "archer_fire": (
        "archer_effectpic_4_8b_DXT5.png",
        [(0, 4, 170, 170), (170, 4, 340, 170), (340, 4, 510, 170),
         (0, 170, 170, 340), (170, 170, 340, 340), (340, 170, 510, 340)],
        (144, 144), 15.0, False,
    ),
    "thief_slash": (
        "thief_effectpic_5_8b_DXT5.png",
        [(0, 4, 118, 204), (118, 4, 236, 204), (236, 4, 354, 204),
         (354, 4, 472, 204), (0, 206, 118, 382), (118, 206, 236, 382)],
        (120, 168), 18.0, False,
    ),
    "thief_shadow": (
        "thief_effectpic_15_8b_DXT5.png",
        [(0, 0, 256, 256), (256, 0, 512, 256), (0, 256, 256, 512), (256, 256, 512, 512)],
        (168, 168), 15.0, False,
    ),
    "thief_fire": (
        "thief_effectpic_11_8b_DXT5.png",
        [(0, 0, 320, 86), (0, 94, 320, 190), (0, 192, 320, 290),
         (0, 292, 320, 388), (0, 392, 320, 488)],
        (184, 80), 16.0, False,
    ),
    "buff_sword": (
        "swordman_effectpic_14_8b_DXT5.png",
        [(0, 0, 128, 142), (128, 0, 256, 142), (256, 0, 384, 142), (384, 0, 512, 142),
         (0, 142, 128, 284), (128, 142, 256, 284)],
        (128, 128), 12.0, False,
    ),
    "buff_mage": (
        "magician_effectpic_3_8b_DXT5.png",
        [(0, 0, 128, 142), (128, 0, 256, 142), (256, 0, 384, 142), (384, 0, 512, 142),
         (0, 142, 128, 284), (128, 142, 256, 284)],
        (128, 128), 12.0, False,
    ),
    "buff_archer": (
        "archer_effectpic_8_8b_DXT5.png",
        [(0, 0, 128, 142), (128, 0, 256, 142), (256, 0, 384, 142), (384, 0, 512, 142),
         (0, 142, 128, 284), (128, 142, 256, 284)],
        (128, 128), 12.0, False,
    ),
    "buff_thief": (
        "thief_effectpic_6_8b_DXT5.png",
        [(16, 168, 118, 232), (118, 168, 224, 232), (224, 168, 330, 232), (330, 168, 436, 232)],
        (128, 84), 12.0, False,
    ),
    "buff_heal": (
        "magician_effectpic_15_8b_DXT5.png",
        [(20, 0, 118, 108), (124, 0, 232, 108), (236, 0, 352, 108), (354, 0, 474, 108)],
        (120, 120), 10.0, False,
    ),
}


def clean_ptbr_desc(raw: str, fallback: str) -> str:
    if not raw:
        return fallback
    txt = raw.replace("^", " ").replace("  ", " ").strip()
    # Replace legacy placeholder tokens like "ww%", "jj!", "xx" with clean PT-BR phrasing
    if any(tok in txt for tok in ("ww%", "jj!", "xx%", "yy%", "~")):
        return fallback
    return txt


def get_scaling_list(sc: dict[str, list[float]], key: str, max_lv: int, default: float = 0.0) -> list[float]:
    arr = sc.get(key)
    if not arr:
        return [default] * max_lv
    out: list[float] = []
    for i in range(max_lv):
        idx = min(i, len(arr) - 1)
        out.append(arr[idx])
    return out


def compute_damage_mult_by_lv(sk: dict[str, Any], max_lv: int, kind: str) -> list[float]:
    if kind != "active":
        return [0.0] * max_lv
    sc = sk.get("level_scaling", {})
    keys = [
        "attack_power_pct", "attack_power2", "attack_power1",
        "magic_dmg_pct",
        "fire_dmg_pct3", "water_dmg_pct3", "holy_dmg_pct3", "dark_dmg_pct3",
        "fire_dmg_pct2", "water_dmg_pct2", "holy_dmg_pct2", "dark_dmg_pct2",
        "fire_dmg_pct1", "water_dmg_pct1", "holy_dmg_pct1", "dark_dmg_pct1",
    ]
    out: list[float] = []
    for lv in range(max_lv):
        best = 0.0
        for k in keys:
            arr = sc.get(k)
            if arr:
                v = float(arr[min(lv, len(arr) - 1)])
                if v > best:
                    best = v
        # Match server cqCalcSkillDamage semantics: >=100 -> scale/100, else 1.0 + scale/100
        if best >= 100.0:
            mult = round(best / 100.0, 2)
        elif best > 0.0:
            mult = round(1.0 + best / 100.0, 2)
        else:
            mult = round(1.15 + lv * 0.08, 2)
        out.append(mult)
    return out


def build_catalog() -> dict[str, Any]:
    raw_skills = json.loads(SKILLS_RAW_PATH.read_text(encoding="utf-8"))["skills"]
    by_id: dict[int, dict[str, Any]] = {int(s["id"]): s for s in raw_skills}

    pt_raw = json.loads(PTBR_PATH.read_text(encoding="utf-8"))["skills"]
    pt_by_id: dict[int, dict[str, Any]] = {int(s["skill_id"]): s for s in pt_raw}

    catalog_skills: list[dict[str, Any]] = []
    for spec in SKILL_SPECS:
        (
            sid, class_id, job_tier, kind_override, is_starter,
            prereq_id, prereq_lv, range_px, aoe_radius_px, max_targets,
            vfx_style, sfx_key, tree_col, tree_row, fb_name, fb_desc,
        ) = spec

        sk = by_id.get(sid)
        if sk is None:
            raise RuntimeError(f"Skill {sid} not found in shared/data/skills.json!")
        req_job = int(sk.get("req_job", 0))
        if req_job > 20:
            raise RuntimeError(f"Anti-P2W violation: skill {sid} has req_job={req_job} > 20")

        max_lv = max(1, int(sk.get("max_level", 1)))
        sc = sk.get("level_scaling", {})

        # Determine type
        if kind_override:
            sk_type = kind_override
        elif sk.get("is_passive"):
            sk_type = "passive"
        elif any(v > 0 for v in sc.get("duration", [])):
            sk_type = "buff"
        else:
            sk_type = "active"

        rl_arr = sc.get("required_level", [])
        req_lv = int(rl_arr[0]) if rl_arr and rl_arr[0] > 0 else (30 if job_tier == 2 else 1)

        sp_by_lv = [max(1, int(round(v))) for v in get_scaling_list(sc, "sp_cost", max_lv, 1.0)]
        mp_by_lv = [max(0, int(round(v))) for v in get_scaling_list(sc, "mp_cost", max_lv, 0.0)]
        cd_sec_by_lv = [max(0, int(round(v))) for v in get_scaling_list(sc, "cooldown", max_lv, 0.0)]
        cd_ms_by_lv = [v * 1000 for v in cd_sec_by_lv]
        dur_sec_by_lv = [max(0, int(round(v))) for v in get_scaling_list(sc, "duration", max_lv, 0.0)]
        if sk_type == "buff" and all(v == 0 for v in dur_sec_by_lv):
            dur_sec_by_lv = [10 + i * 2 for i in range(max_lv)]
        dur_ms_by_lv = [v * 1000 for v in dur_sec_by_lv]

        dmg_mult_by_lv = compute_damage_mult_by_lv(sk, max_lv, sk_type)

        pt = pt_by_id.get(sid, {})
        name_ptbr = (pt.get("name_ptbr") or fb_name).strip()
        if not name_ptbr or "(x)" in name_ptbr:
            name_ptbr = fb_name
        desc_ptbr = clean_ptbr_desc(pt.get("desc_ptbr", ""), fb_desc)

        icon_rel = f"res://assets/ui/skills/icons/skill_{sid}.png"

        catalog_skills.append({
            "skill_id": sid,
            "name_ptbr": name_ptbr,
            "name_en": sk.get("name", ""),
            "class_id": class_id,
            "req_job": req_job,
            "job_tier": job_tier,
            "job_name_ptbr": JOB_NAMES_PTBR.get(req_job, "Básico"),
            "type": sk_type,
            "is_starter": bool(is_starter),
            "max_level": max_lv,
            "req_level": req_lv,
            "prereq_skill_id": prereq_id,
            "prereq_skill_level": prereq_lv,
            "sp_cost_by_lv": sp_by_lv,
            "mp_cost_by_lv": mp_by_lv,
            "cooldown_ms": cd_ms_by_lv[0] if cd_ms_by_lv else 0,
            "cooldown_ms_by_lv": cd_ms_by_lv,
            "duration_ms": dur_ms_by_lv[0] if dur_ms_by_lv else 0,
            "duration_ms_by_lv": dur_ms_by_lv,
            "range_px": range_px,
            "aoe_radius_px": aoe_radius_px,
            "max_targets": max_targets,
            "damage_mult_by_lv": dmg_mult_by_lv,
            "description_ptbr": desc_ptbr,
            "icon_path": icon_rel,
            "vfx_style": vfx_style,
            "sfx_key": sfx_key,
            "tree_col": tree_col,
            "tree_row": tree_row,
        })

    return {
        "version": "1.0.0",
        "policy": "classic_anti_p2w_zero_job4",
        "generated_by": "wonder-world/tools/export_skills.py",
        "classes": CLASSES_META,
        "skills": catalog_skills,
    }


def extract_skill_icons(catalog: dict[str, Any]) -> list[str]:
    OUT_ICONS_DIR.mkdir(parents=True, exist_ok=True)
    atlases = [
        Image.open(RENDER_2010 / "magicpic_1_ARGB1555.png").convert("RGBA"),
        Image.open(RENDER_2010 / "magicpic_2_ARGB1555.png").convert("RGBA"),
        Image.open(RENDER_2010 / "magicpic_3_ARGB1555.png").convert("RGBA"),
    ]
    exported: list[str] = []
    for sk in catalog["skills"]:
        sid = int(sk["skill_id"])
        atlas_idx = sid // 256
        local_idx = sid % 256
        row = local_idx // 16
        col = local_idx % 16
        crop = atlases[atlas_idx].crop((col * 32, row * 32, col * 32 + 32, row * 32 + 32))
        out_path = OUT_ICONS_DIR / f"skill_{sid}.png"
        crop.save(out_path, "PNG")
        exported.append(f"res://assets/ui/skills/icons/skill_{sid}.png")
    return exported


def write_spriteframes_atlas_tres(
    tres_path: Path,
    sheet_res_path: str,
    frame_w: int,
    frame_h: int,
    frame_count: int,
    fps: float,
    loop: bool,
    anim_name: str = "default",
) -> None:
    lines: list[str] = [
        f'[gd_resource type="SpriteFrames" load_steps={frame_count + 2} format=3]',
        "",
        f'[ext_resource type="Texture2D" path="{sheet_res_path}" id="1"]',
        "",
    ]
    for i in range(frame_count):
        lines.append(f'[sub_resource type="AtlasTexture" id="AtlasTexture_{i}"]')
        lines.append('atlas = ExtResource("1")')
        lines.append(f"region = Rect2({i * frame_w}, 0, {frame_w}, {frame_h})")
        lines.append("")

    frames_entries = ", ".join(
        f'{{\n"duration": 1.0,\n"texture": SubResource("AtlasTexture_{i}")\n}}'
        for i in range(frame_count)
    )
    loop_str = "true" if loop else "false"
    lines.append("[resource]")
    lines.append(
        f'animations = [{{\n"frames": [{frames_entries}],\n"loop": {loop_str},\n"name": &"{anim_name}",\n"speed": {fps:.1f}\n}}]'
    )
    lines.append("")
    tres_path.write_text("\n".join(lines), encoding="utf-8")


def write_states_tres(tres_path: Path, res_paths: list[str], state_names: list[str]) -> None:
    lines = [f'[gd_resource type="SpriteFrames" load_steps={len(res_paths) + 1} format=3]', ""]
    for i, rp in enumerate(res_paths, start=1):
        lines.append(f'[ext_resource type="Texture2D" path="{rp}" id="{i}"]')
    lines.append("")
    lines.append("[resource]")
    anims = []
    for i, st in enumerate(state_names, start=1):
        anims.append(
            f'{{\n"frames": [{{\n"duration": 1.0,\n"texture": ExtResource("{i}")\n}}],\n"loop": false,\n"name": &"{st}",\n"speed": 5.0\n}}'
        )
    lines.append("animations = [" + ", ".join(anims) + "]")
    lines.append("")
    tres_path.write_text("\n".join(lines), encoding="utf-8")


def extract_vfx_sprites() -> list[str]:
    OUT_FX_DIR.mkdir(parents=True, exist_ok=True)
    exported: list[str] = []
    for style, (src_name, boxes, target_size, fps, loop) in VFX_SPECS.items():
        src = Image.open(RENDER_2010 / src_name).convert("RGBA")
        fw, fh = target_size
        frames: list[Image.Image] = []
        for x0, y0, x1, y1 in boxes:
            crop = src.crop((x0, y0, x1, y1))
            # Trim dark/near-transparent fringe so additive blending has zero box edges
            px = crop.load()
            cw, ch = crop.size
            for yy in range(ch):
                for xx in range(cw):
                    r, g, b, a = px[xx, yy]
                    if a < 10 or (r < 6 and g < 6 and b < 6):
                        px[xx, yy] = (0, 0, 0, 0)
            bbox = crop.getbbox()
            frame = Image.new("RGBA", (fw, fh), (0, 0, 0, 0))
            if bbox is not None:
                trimmed = crop.crop(bbox)
                scale = min((fw - 8) / max(1, trimmed.width), (fh - 8) / max(1, trimmed.height))
                nw = max(1, int(round(trimmed.width * scale)))
                nh = max(1, int(round(trimmed.height * scale)))
                resized = trimmed.resize((nw, nh), Image.Resampling.LANCZOS)
                frame.alpha_composite(resized, ((fw - nw) // 2, (fh - nh) // 2))
            frames.append(frame)

        sheet = Image.new("RGBA", (fw * len(frames), fh), (0, 0, 0, 0))
        for i, fr in enumerate(frames):
            sheet.alpha_composite(fr, (i * fw, 0))
        png_path = OUT_FX_DIR / f"vfx_{style}.png"
        tres_path = OUT_FX_DIR / f"vfx_{style}.tres"
        sheet.save(png_path, "PNG")
        sheet_res = f"res://assets/ui/skills/fx/vfx_{style}.png"
        write_spriteframes_atlas_tres(tres_path, sheet_res, fw, fh, len(frames), fps, loop)
        exported.append(sheet_res)
        exported.append(f"res://assets/ui/skills/fx/vfx_{style}.tres")
    return exported


# --- 2x HD Glossy Wonder King 2007-2010 Skill Window UI Kit (ZERO baked text) ---

def _draw_vertical_gradient(
    size: tuple[int, int], top_rgb: tuple[int, int, int], bot_rgb: tuple[int, int, int], alpha: int = 255
) -> Image.Image:
    w, h = size
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(im)
    for y in range(h):
        t = y / max(1, h - 1)
        r = int(round(top_rgb[0] + (bot_rgb[0] - top_rgb[0]) * t))
        g = int(round(top_rgb[1] + (bot_rgb[1] - top_rgb[1]) * t))
        b = int(round(top_rgb[2] + (bot_rgb[2] - top_rgb[2]) * t))
        draw.line([(0, y), (w - 1, y)], fill=(r, g, b, alpha))
    return im


def _rounded_mask(size: tuple[int, int], radius: int, inset: int = 0) -> Image.Image:
    w, h = size
    m = Image.new("L", (w, h), 0)
    d = ImageDraw.Draw(m)
    d.rounded_rectangle([inset, inset, w - 1 - inset, h - 1 - inset], radius=radius, fill=255)
    return m


def _apply_gloss_band(im: Image.Image, radius: int, height_ratio: float = 0.45, strength: int = 92) -> None:
    w, h = im.size
    gloss = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    gd = ImageDraw.Draw(gloss)
    gh = max(4, int(h * height_ratio))
    for y in range(3, gh):
        t = (y - 3) / max(1, gh - 3)
        a = int(round(strength * (1.0 - t * 0.82)))
        gd.line([(6, y), (w - 7, y)], fill=(255, 255, 255, a))
    mask = _rounded_mask((w, h), max(2, radius - 2), inset=3)
    gloss.putalpha(Image.composite(gloss.getchannel("A"), Image.new("L", (w, h), 0), mask))
    im.alpha_composite(gloss)


def _make_glossy_pill(
    size: tuple[int, int],
    top_rgb: tuple[int, int, int],
    bot_rgb: tuple[int, int, int],
    border_rgb: tuple[int, int, int],
    inner_border_rgb: tuple[int, int, int],
    radius: int,
    gloss_strength: int = 96,
) -> Image.Image:
    w, h = size
    base = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    grad = _draw_vertical_gradient((w, h), top_rgb, bot_rgb)
    mask = _rounded_mask((w, h), radius, inset=2)
    base.paste(grad, (0, 0), mask)
    _apply_gloss_band(base, radius, height_ratio=0.46, strength=gloss_strength)
    d = ImageDraw.Draw(base)
    d.rounded_rectangle([3, 3, w - 4, h - 4], radius=max(2, radius - 2), outline=(*inner_border_rgb, 210), width=2)
    d.rounded_rectangle([1, 1, w - 2, h - 2], radius=radius, outline=(*border_rgb, 255), width=3)
    return base


def build_ui_kit() -> list[str]:
    OUT_UI_DIR.mkdir(parents=True, exist_ok=True)
    exported: list[str] = []

    # Sample authentic parchment texture from original 1_popup_skillbase_ARGB1555.png (clean interior region)
    orig = Image.open(RENDER_2010 / "1_popup_skillbase_ARGB1555.png").convert("RGBA")
    parchment_tile = orig.crop((36, 108, 292, 468))  # clean parchment well without text

    # 1. Main Skill Window Frame (960x1040 @ 2x HD -> displayed at 480x520)
    fw, fh = 960, 1040
    win = Image.new("RGBA", (fw, fh), (0, 0, 0, 0))
    # Outer glossy silver-white chrome body (Wonder King 2007-2010 classic)
    chrome = _draw_vertical_gradient((fw, fh), (248, 250, 255), (206, 216, 232))
    win.paste(chrome, (0, 0), _rounded_mask((fw, fh), 28, inset=4))
    _apply_gloss_band(win, 28, height_ratio=0.08, strength=120)

    # Top header accent band
    hdr = _draw_vertical_gradient((fw - 20, 82), (255, 255, 255), (226, 233, 245))
    hdr_mask = _rounded_mask((fw - 20, 82), 20, inset=0)
    win.paste(hdr, (10, 10), hdr_mask)

    # Warm parchment tree well (interior)
    well_rect = (26, 152, fw - 26, fh - 26)
    ww, wh = well_rect[2] - well_rect[0], well_rect[3] - well_rect[1]
    well_tex = parchment_tile.resize((ww, wh), Image.Resampling.LANCZOS)
    # Subtle warm vignette inside parchment well
    vig = Image.new("RGBA", (ww, wh), (0, 0, 0, 0))
    vd = ImageDraw.Draw(vig)
    for step in range(22):
        a = int(115 * ((22 - step) / 22.0) ** 1.8)
        vd.rounded_rectangle([step, step, ww - 1 - step, wh - 1 - step], radius=max(4, 16 - step // 2), outline=(66, 36, 12, a), width=2)
    well_tex.alpha_composite(vig)
    win.paste(well_tex, (well_rect[0], well_rect[1]), _rounded_mask((ww, wh), 16, inset=0))

    # Carved mahogany border around parchment well + crisp dark outer outline
    wd = ImageDraw.Draw(win)
    wd.rounded_rectangle([well_rect[0] - 4, well_rect[1] - 4, well_rect[2] + 4, well_rect[3] + 4], radius=18, outline=(102, 54, 18, 255), width=6)
    wd.rounded_rectangle([well_rect[0], well_rect[1], well_rect[2], well_rect[3]], radius=16, outline=(196, 138, 66, 210), width=2)
    # Tab shelf groove
    wd.rounded_rectangle([24, 96, fw - 24, 150], radius=12, fill=(92, 58, 32, 235), outline=(58, 32, 14, 255), width=3)
    # Outer chrome strokes
    wd.rounded_rectangle([6, 6, fw - 7, fh - 7], radius=26, outline=(255, 255, 255, 220), width=3)
    wd.rounded_rectangle([2, 2, fw - 3, fh - 3], radius=28, outline=(42, 48, 62, 255), width=4)

    win.save(OUT_UI_DIR / "skill_window_frame.png", "PNG")
    exported.append("res://assets/ui/skills/skill_window_frame.png")

    # 2. Title pill (260x64, glossy Wonder King amber-orange, zero text)
    title_pill = _make_glossy_pill((260, 64), (255, 198, 52), (235, 122, 16), (92, 42, 8), (255, 236, 168), 18, 118)
    title_pill.save(OUT_UI_DIR / "skill_title_pill.png", "PNG")
    exported.append("res://assets/ui/skills/skill_title_pill.png")

    # 3. SP Capsule (280x50, dark glossy obsidian pill with golden inner rim, zero text)
    sp_cap = _make_glossy_pill((280, 50), (52, 58, 74), (22, 26, 36), (168, 126, 48), (112, 124, 152), 20, 68)
    sp_cap.save(OUT_UI_DIR / "skill_sp_capsule.png", "PNG")
    exported.append("res://assets/ui/skills/skill_sp_capsule.png")

    # 4. Tab pills (180x54, 3 states: normal, hover, selected)
    tab_specs = [
        ("normal", (126, 134, 148), (74, 80, 94), (36, 40, 50), (176, 184, 198), 72),
        ("hover", (255, 212, 84), (232, 146, 26), (96, 48, 10), (255, 240, 178), 108),
        ("selected", (255, 182, 34), (218, 102, 8), (82, 34, 6), (255, 232, 146), 122),
    ]
    tab_frames = []
    tab_res = []
    for st_name, c_top, c_bot, c_out, c_in, g_str in tab_specs:
        im = _make_glossy_pill((180, 54), c_top, c_bot, c_out, c_in, 12, g_str)
        im.save(OUT_UI_DIR / f"skill_tab_{st_name}.png", "PNG")
        tab_frames.append(im)
        rp = f"res://assets/ui/skills/skill_tab_{st_name}.png"
        tab_res.append(rp)
        exported.append(rp)
    tab_sheet = Image.new("RGBA", (180 * 3, 54), (0, 0, 0, 0))
    for i, fr in enumerate(tab_frames):
        tab_sheet.alpha_composite(fr, (i * 180, 0))
    tab_sheet.save(OUT_UI_DIR / "skill_tab_sheet.png", "PNG")
    write_states_tres(OUT_UI_DIR / "skill_tab.tres", tab_res, ["normal", "hover", "selected"])
    exported.extend(["res://assets/ui/skills/skill_tab_sheet.png", "res://assets/ui/skills/skill_tab.tres"])

    # 5. Skill Icon Slot Frames (88x88 @ 2x HD: normal, learned, locked)
    slot_specs = [
        ("frame", (58, 62, 74), (28, 32, 40), (38, 24, 12), (176, 142, 86)),
        ("learned", (74, 58, 26), (34, 24, 10), (132, 76, 12), (255, 212, 92)),
        ("locked", (42, 44, 52), (24, 26, 32), (32, 32, 38), (92, 96, 108)),
    ]
    for suffix, c_top, c_bot, c_out, c_in in slot_specs:
        sl = _make_glossy_pill((88, 88), c_top, c_bot, c_out, c_in, 14, 55)
        d = ImageDraw.Draw(sl)
        d.rounded_rectangle([10, 10, 77, 77], radius=8, fill=(18, 20, 26, 220), outline=(*c_in, 160), width=2)
        sl.save(OUT_UI_DIR / f"skill_slot_{suffix}.png", "PNG")
        exported.append(f"res://assets/ui/skills/skill_slot_{suffix}.png")

    # 6. Skill Card Background (424x128 @ 2x HD: warm parchment card with bevel)
    card = _make_glossy_pill((424, 128), (246, 224, 178), (218, 184, 126), (104, 62, 24), (255, 244, 216), 16, 48)
    card.save(OUT_UI_DIR / "skill_card_bg.png", "PNG")
    exported.append("res://assets/ui/skills/skill_card_bg.png")

    # 7. Plus (+) Level-Up Button (48x48 @ 2x HD: normal, hover, disabled)
    plus_specs = [
        ("normal", (255, 206, 62), (232, 124, 16), (92, 40, 8), (255, 242, 180), (255, 255, 255)),
        ("hover", (255, 232, 108), (250, 152, 26), (112, 52, 10), (255, 252, 212), (255, 255, 255)),
        ("disabled", (124, 128, 138), (82, 86, 96), (48, 52, 60), (156, 160, 170), (180, 184, 194)),
    ]
    plus_frames = []
    plus_res = []
    for st_name, c_top, c_bot, c_out, c_in, sym_col in plus_specs:
        btn = _make_glossy_pill((48, 48), c_top, c_bot, c_out, c_in, 12, 102)
        bd = ImageDraw.Draw(btn)
        # Crisp '+' symbol with dark shadow outline
        for ox, oy, col in [(0, 2, (48, 22, 6, 190)), (0, 0, (*sym_col, 255))]:
            bd.rounded_rectangle([20 + ox, 11 + oy, 27 + ox, 36 + oy], radius=2, fill=col)
            bd.rounded_rectangle([11 + ox, 20 + oy, 36 + ox, 27 + oy], radius=2, fill=col)
        btn.save(OUT_UI_DIR / f"skill_btn_plus_{st_name}.png", "PNG")
        plus_frames.append(btn)
        rp = f"res://assets/ui/skills/skill_btn_plus_{st_name}.png"
        plus_res.append(rp)
        exported.append(rp)
    plus_sheet = Image.new("RGBA", (48 * 3, 48), (0, 0, 0, 0))
    for i, fr in enumerate(plus_frames):
        plus_sheet.alpha_composite(fr, (i * 48, 0))
    plus_sheet.save(OUT_UI_DIR / "skill_btn_plus_sheet.png", "PNG")
    write_states_tres(OUT_UI_DIR / "skill_btn_plus.tres", plus_res, ["normal", "hover", "disabled"])
    exported.extend(["res://assets/ui/skills/skill_btn_plus_sheet.png", "res://assets/ui/skills/skill_btn_plus.tres"])

    # 8. Close (X) Button (48x48 @ 2x HD: normal, hover, pressed)
    close_specs = [
        ("normal", (255, 174, 48), (220, 92, 18), (86, 30, 8), (255, 228, 162)),
        ("hover", (255, 202, 82), (242, 118, 28), (104, 38, 10), (255, 244, 196)),
        ("pressed", (206, 98, 18), (156, 56, 10), (66, 22, 6), (224, 166, 96)),
    ]
    close_frames = []
    close_res = []
    for st_name, c_top, c_bot, c_out, c_in in close_specs:
        cb = _make_glossy_pill((48, 48), c_top, c_bot, c_out, c_in, 22, 105)
        cd = ImageDraw.Draw(cb)
        for dy, col in [(2, (58, 20, 6, 200)), (0, (255, 255, 255, 255))]:
            cd.line([(15, 15 + dy), (32, 32 + dy)], fill=col, width=5)
            cd.line([(32, 15 + dy), (15, 32 + dy)], fill=col, width=5)
        cb.save(OUT_UI_DIR / f"skill_btn_close_{st_name}.png", "PNG")
        close_frames.append(cb)
        rp = f"res://assets/ui/skills/skill_btn_close_{st_name}.png"
        close_res.append(rp)
        exported.append(rp)
    close_sheet = Image.new("RGBA", (48 * 3, 48), (0, 0, 0, 0))
    for i, fr in enumerate(close_frames):
        close_sheet.alpha_composite(fr, (i * 48, 0))
    close_sheet.save(OUT_UI_DIR / "skill_btn_close_sheet.png", "PNG")
    write_states_tres(OUT_UI_DIR / "skill_btn_close.tres", close_res, ["normal", "hover", "pressed"])
    exported.extend(["res://assets/ui/skills/skill_btn_close_sheet.png", "res://assets/ui/skills/skill_btn_close.tres"])

    # 9. Tooltip Frame (520x340 @ 2x HD: deep obsidian glass with golden border)
    tt = _make_glossy_pill((520, 340), (34, 40, 56), (18, 22, 32), (218, 164, 62), (96, 114, 148), 18, 42)
    tt.save(OUT_UI_DIR / "skill_tooltip_frame.png", "PNG")
    exported.append("res://assets/ui/skills/skill_tooltip_frame.png")

    return exported


def main() -> None:
    catalog = build_catalog()
    OUT_CATALOG.parent.mkdir(parents=True, exist_ok=True)
    OUT_CATALOG.write_text(json.dumps(catalog, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    icons = extract_skill_icons(catalog)
    ui_assets = build_ui_kit()
    fx_assets = extract_vfx_sprites()

    by_class: dict[int, int] = {}
    for sk in catalog["skills"]:
        cid = int(sk["class_id"])
        by_class[cid] = by_class.get(cid, 0) + 1

    print(f"[OK] Generated {OUT_CATALOG} ({len(catalog['skills'])} skills; by_class={by_class})")
    print(f"[OK] Extracted {len(icons)} real 32x32 skill icons -> {OUT_ICONS_DIR}")
    print(f"[OK] Built {len(ui_assets)} 2x HD UI kit assets -> {OUT_UI_DIR}")
    print(f"[OK] Extracted {len(fx_assets)} additive VFX sheets & .tres -> {OUT_FX_DIR}")


if __name__ == "__main__":
    main()

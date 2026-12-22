#!/usr/bin/env python3
"""Deterministic canonical data exporter for Wonder World (Godot 4 + Go).

Parses original Wonder King US 2010 binary value/*.dat files (XOR 0xC5),
extracted wk3r JSON tables, canonical shared/data/shops.json, and decoded
pixel-art atlases under render/extracted-2010/, emitting canonical JSON files
under `wonder-world/shared/data/`:
  - map_300.json
  - map_301.json
  - map_302.json  (Campo de Treinamento II)
  - map_303.json  (Vila de Elgale / Elgaill Town)
  - npcs_tutorial.json
  - npcs_elgale.json
  - starter_items.json
  - tutorial_steps.json

Also extracts pixel-art map atlases, mob SpriteFrames (.png + .tres), and NPC
SpriteFrames + portraits for Maps 302 and 303 into `wonder-world/client/assets/`.
"""

from __future__ import annotations

import json
import os
import shutil
import struct
from pathlib import Path
from typing import Any

from PIL import Image

WONDER_WORLD = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("WK_RESEARCH_ROOT", str(WONDER_WORLD.parent / "wonder-king")))
VALUE_DIR = REPO_ROOT / "arquivos" / "clients" / "wk-us-2010-01" / "value"
RENDER_2010_DIR = REPO_ROOT / "render" / "extracted-2010"
WK3R_DATA_DIR = REPO_ROOT / "arquivos" / "rage-2016" / "wk3r-data"
CANONICAL_SHARED_DIR = REPO_ROOT / "shared" / "data"
CLIENT_ASSETS_DIR = WONDER_WORLD / "client" / "assets"
OUT_DIR = WONDER_WORLD / "shared" / "data"

XOR_KEY = 0xC5

FOOTHOLD_DIRECTIONS = {
    1: "bl_to_tr",
    2: "tl_to_br",
    3: "tl_to_tr",
    6: "ceiling",
}

MAP_PTBR_NAMES = {
    300: "Floresta de Elgale (Tutorial)",
    301: "Casa de Mooke (Campo de Treinamento)",
    302: "Campo de Treinamento II",
}

# Mapping from original mappic file_id to exported Godot assets under res://assets/maps/elgaill/
# trim_offset_x / trim_offset_y reflect exact crop/trim offsets from prepare_tutorial_pixelart.py
# so AtlasTexture crops match (tileset_x - trim_offset_x, tileset_y - trim_offset_y).
MAPPIC_ASSETS: dict[int, dict[str, Any]] = {
    236: {
        "asset": "res://assets/maps/elgaill/bg_elgaill_forest_far.png",
        "trim_offset_x": 0,
        "trim_offset_y": 0,
        "width": 1024,
        "height": 1024,
    },
    234: {
        "asset": "res://assets/maps/elgaill/bg_elgaill_forest_mid.png",
        "trim_offset_x": 560,
        "trim_offset_y": 0,
        "width": 464,
        "height": 1024,
    },
    17: {
        "asset": "res://assets/maps/elgaill/tiles_elgaill_ground_statue.png",
        "trim_offset_x": 1,
        "trim_offset_y": 1,
        "width": 971,
        "height": 741,
    },
    238: {
        "asset": "res://assets/maps/elgaill/tiles_elgaill_cliffs_tree.png",
        "trim_offset_x": 0,
        "trim_offset_y": 0,
        "width": 1024,
        "height": 1024,
    },
    15: {
        "asset": "res://assets/maps/elgaill/tiles_elgaill_flora_vines.png",
        "trim_offset_x": 1,
        "trim_offset_y": 1,
        "width": 1021,
        "height": 1013,
    },
    235: {
        "asset": "res://assets/maps/elgaill/tiles_elgaill_canopy_props.png",
        "trim_offset_x": 0,
        "trim_offset_y": 0,
        "width": 1024,
        "height": 960,
    },
    26: {
        "asset": "res://assets/maps/elgaill/tiles_elgaill_training_camp.png",
        "trim_offset_x": 1,
        "trim_offset_y": 1,
        "width": 967,
        "height": 740,
    },
    49: {
        "asset": "res://assets/maps/elgaill/fx_sunbeam_1.png",
        "trim_offset_x": 61,
        "trim_offset_y": 0,
        "width": 896,
        "height": 967,
    },
    50: {
        "asset": "res://assets/maps/elgaill/fx_sunbeam_2.png",
        "trim_offset_x": 17,
        "trim_offset_y": 0,
        "width": 1006,
        "height": 869,
    },
    8: {
        "asset": "res://assets/maps/elgaill/fx_elgaill_signs_wisps.png",
        "trim_offset_x": 0,
        "trim_offset_y": 0,
        "width": 1024,
        "height": 1024,
    },
    200: {
        "asset": "res://assets/maps/elgaill/fx_forest_sparkles_houses.png",
        "trim_offset_x": 1,
        "trim_offset_y": 3,
        "width": 985,
        "height": 1006,
    },
}


def dexor_file(path: Path) -> bytes:
    """Read a binary .dat file and XOR every byte with 0xC5 (RoundDataReader.Dexor)."""
    raw = path.read_bytes()
    return bytes(b ^ XOR_KEY for b in raw)


def read_cstr(buf: bytes) -> str:
    nul = buf.find(b"\x00")
    if nul != -1:
        buf = buf[:nul]
    return buf.decode("cp1252", errors="replace").strip()


def load_map_names() -> dict[int, str]:
    """Parse basemapdata.dat (RoundDataReader.LoadMapNames, lines 1805-1823)."""
    path = VALUE_DIR / "basemapdata.dat"
    if not path.exists():
        return {300: "Tutorial", 301: "Mooke's House", 302: "Training Field"}
    data = dexor_file(path)
    (count,) = struct.unpack_from("<I", data, 5)
    names: dict[int, str] = {}
    for i in range(count):
        base = 13 + 40 * i
        if base + 36 > len(data):
            break
        (map_id,) = struct.unpack_from("<I", data, base)
        name = read_cstr(data[base + 9 : base + 36])
        names[map_id] = name
    return names


def classify_foothold(fh: dict[str, Any], all_fhs: list[dict[str, Any]]) -> None:
    """Enrich foothold with segment endpoints (x1, y1, x2, y2), kind, and one-way flag."""
    ox = fh["origin_x"]
    oy = fh["origin_y"]
    ix = fh["inc_x"]
    iy = fh["inc_y"]
    d_raw = fh["direction_raw"]

    if d_raw == 6:
        fh["kind"] = "ceiling"
        fh["x1"], fh["y1"], fh["x2"], fh["y2"] = ox, oy, ox + ix, oy
        fh["is_one_way"] = False
        return

    # Thin vertical strips act as walls / obstacle sides
    if ix <= 12 and iy > 40:
        fh["kind"] = "wall"
        fh["x1"], fh["y1"], fh["x2"], fh["y2"] = ox, oy, ox + ix, oy + iy
        fh["is_one_way"] = False
        return

    if d_raw == 1:  # bl_to_tr (upward slope left->right)
        fh["kind"] = "slope"
        fh["x1"], fh["y1"], fh["x2"], fh["y2"] = ox, oy + iy, ox + ix, oy
        fh["is_one_way"] = False
        return

    if d_raw == 2:  # tl_to_br (downward slope left->right)
        fh["kind"] = "slope"
        fh["x1"], fh["y1"], fh["x2"], fh["y2"] = ox, oy, ox + ix, oy + iy
        fh["is_one_way"] = False
        return

    # d_raw == 3 (tl_to_tr): horizontal walkable surface at y = origin_y
    fh["kind"] = "floor"
    fh["x1"], fh["y1"], fh["x2"], fh["y2"] = ox, oy, ox + ix, oy

    # One-way platform if another horizontal floor overlaps in X strictly below this one
    has_floor_below = False
    for other in all_fhs:
        if other is fh:
            continue
        if other["direction_raw"] != 3:
            continue
        o_ox, o_oy, o_ix = other["origin_x"], other["origin_y"], other["inc_x"]
        if o_oy > oy + 20:
            overlap = min(ox + ix, o_ox + o_ix) - max(ox, o_ox)
            if overlap >= 60:
                has_floor_below = True
                break
    fh["is_one_way"] = has_floor_below


def snap_y_to_foothold(x: int, y_hint: int, footholds: list[dict[str, Any]]) -> int:
    """Find the nearest walkable floor/slope surface Y for a given X."""
    candidates: list[tuple[int, int]] = []
    for fh in footholds:
        if fh["kind"] not in ("floor", "slope"):
            continue
        x1, y1, x2, y2 = fh["x1"], fh["y1"], fh["x2"], fh["y2"]
        lo_x, hi_x = (x1, x2) if x1 <= x2 else (x2, x1)
        if lo_x <= x <= hi_x:
            if hi_x == lo_x:
                surf_y = y1
            else:
                t = (x - x1) / (x2 - x1)
                surf_y = int(round(y1 + t * (y2 - y1)))
            candidates.append((abs(surf_y - y_hint), surf_y))
    if candidates:
        candidates.sort()
        return candidates[0][1]
    return y_hint


def parse_map(
    map_id: int,
    map_names: dict[int, str],
    npc_lookup: dict[int, dict[str, Any]],
) -> dict[str, Any]:
    """Parse mapdata_<id>.dat and MopRejenData_<id>.dat per RoundDataReader.cs:1845-2158."""
    # --- 1. Parse MopRejenData_<id>.dat ---
    rejen_path = VALUE_DIR / f"MopRejenData_{map_id}.dat"
    rejen = dexor_file(rejen_path)
    off = 0
    _unk0, _unk1, rejen_map_id, spawn_count = struct.unpack_from("<IBHH", rejen, off)
    off += 9
    assert rejen_map_id == map_id, f"MopRejenData map_id mismatch: {rejen_map_id} != {map_id}"

    spawns: list[dict[str, Any]] = []
    for _ in range(spawn_count):
        raw_x, y, raw_w, h, sid, unk = struct.unpack_from("<iiiiii", rejen, off)
        off += 24
        # RoundDataReader.cs lines 1873-1879: x = ReadInt32() + 58; width = ReadInt32() + 58
        x = raw_x + 58
        w = raw_w + 58
        npc_info = npc_lookup.get(sid, {})
        spawns.append(
            {
                "id": sid,
                "name": npc_info.get("Name", f"NPC_{sid}"),
                "x": x,
                "y": y,
                "w": w,
                "h": h,
                "unk": unk,
                "raw_x": raw_x,
                "raw_w": raw_w,
                "is_hostile": (
                    npc_info.get("MType", 3) != 3
                    if map_id in (300, 301)
                    else npc_info.get("MType", 3) in (0, 1, 9)
                ),
            }
        )

    (portal_count,) = struct.unpack_from("<H", rejen, off)
    off += 2
    portals: list[dict[str, Any]] = []
    for _ in range(portal_count):
        px, py, pw, ph = struct.unpack_from("<iiii", rejen, off)
        off += 16
        flag, _u1, _u2, _u3, end_id = struct.unpack_from("<hhQIh", rejen, off)
        off += 18
        off += 34  # padding
        (quest_cond,) = struct.unpack_from("<h", rejen, off)
        off += 2
        off += 10  # padding
        is_mission = rejen[off] != 0
        off += 1
        off += 7  # padding
        portals.append(
            {
                "x": px,
                "y": py,
                "w": pw,
                "h": ph,
                "end_id": end_id,
                "quest_cond": quest_cond,
                "flag": flag,
                "is_mission_map": is_mission,
                "target_name": MAP_PTBR_NAMES.get(
                    end_id, map_names.get(end_id, f"Mapa {end_id}")
                ),
            }
        )

    respawn_zones: list[dict[str, int]] = []
    if off + 2 <= len(rejen):
        (rz_count,) = struct.unpack_from("<H", rejen, off)
        off += 2
        for _ in range(rz_count):
            if off + 16 > len(rejen):
                break
            rx, ry, rw, rh = struct.unpack_from("<iiii", rejen, off)
            off += 16
            respawn_zones.append({"x": rx, "y": ry, "w": rw, "h": rh})

    # --- 2. Parse mapdata_<id>.dat ---
    map_path = VALUE_DIR / f"mapdata_{map_id}.dat"
    raw = dexor_file(map_path)
    off = 0
    (
        checksum,
        flag1,
        hdr_map_id,
        flag2,
        flag3,
        width,
        height,
        unk1_0,
        unk1_1,
        unk1_2,
        respawn_map_id,
        bg_count_1,
        tile_count_1,
        anim_count_1,
        foothold_count_1,
        tile_count_2,
        anim_count_2,
    ) = struct.unpack_from("<IIIIIiiiiiiiiiiii", raw, off)
    off += 68
    assert hdr_map_id == map_id, f"mapdata map_id mismatch: {hdr_map_id} != {map_id}"

    # Background tiles (each record has 3 ints + 7 arrays of 10 ints = 73 ints = 292 B)
    bg_tiles: list[dict[str, Any]] = []
    for _ in range(bg_count_1):
        unk_x, unk_y, tile_count = struct.unpack_from("<iii", raw, off)
        off += 12
        origin_x = list(struct.unpack_from("<10i", raw, off))
        off += 40
        origin_y = list(struct.unpack_from("<10i", raw, off))
        off += 40
        widths = list(struct.unpack_from("<10i", raw, off))
        off += 40
        heights = list(struct.unpack_from("<10i", raw, off))
        off += 40
        tileset_x = list(struct.unpack_from("<10i", raw, off))
        off += 40
        tileset_y = list(struct.unpack_from("<10i", raw, off))
        off += 40
        file_ids = list(struct.unpack_from("<10i", raw, off))
        off += 40
        layers = []
        for idx in range(min(tile_count, 10)):
            if file_ids[idx] == 0 and widths[idx] == 0 and heights[idx] == 0:
                continue
            layers.append(
                {
                    "origin_x": origin_x[idx],
                    "origin_y": origin_y[idx],
                    "width": widths[idx],
                    "height": heights[idx],
                    "tileset_x": tileset_x[idx],
                    "tileset_y": tileset_y[idx],
                    "file_id": file_ids[idx],
                }
            )
        bg_tiles.append(
            {
                "unk_x": unk_x,
                "unk_y": unk_y,
                "tile_count": tile_count,
                "layers": layers,
            }
        )

    def read_tiles(count: int) -> list[dict[str, Any]]:
        nonlocal off
        out = []
        for _ in range(count):
            ox, oy, w, h, tx, ty, fmt_raw, fid = struct.unpack_from("<iiiiIIiI", raw, off)
            off += 32
            out.append(
                {
                    "origin_x": ox,
                    "origin_y": oy,
                    "width": w,
                    "height": h,
                    "tileset_x": tx,
                    "tileset_y": ty,
                    "format": "8b" if fmt_raw == 1 else "1b",
                    "file_id": fid,
                }
            )
        return out

    def read_animations(count: int) -> list[dict[str, Any]]:
        nonlocal off
        out = []
        for _ in range(count):
            unk1, ox, oy, w, h, frame_count, unk2 = struct.unpack_from("<iiiIIII", raw, off)
            off += 28
            an_x = struct.unpack_from("<40i", raw, off)
            off += 160
            an_y = struct.unpack_from("<40i", raw, off)
            off += 160
            delay = struct.unpack_from("<40i", raw, off)
            off += 160
            file_id = struct.unpack_from("<40i", raw, off)
            off += 160
            frames = []
            for fidx in range(min(frame_count, 40)):
                frames.append(
                    {
                        "an_x": an_x[fidx],
                        "an_y": an_y[fidx],
                        "delay": delay[fidx],
                        "file_id": file_id[fidx],
                    }
                )
            out.append(
                {
                    "unk1": unk1,
                    "origin_x": ox,
                    "origin_y": oy,
                    "width": w,
                    "height": h,
                    "frame_count": frame_count,
                    "unk2": unk2,
                    "frames": frames,
                }
            )
        return out

    tiles = read_tiles(tile_count_1)
    animations = read_animations(anim_count_1)

    footholds: list[dict[str, Any]] = []
    for _ in range(foothold_count_1):
        ox, oy, ix, iy, d_raw = struct.unpack_from("<iiiii", raw, off)
        off += 20
        off += 60  # 15 * uint32 empty padding
        footholds.append(
            {
                "origin_x": ox,
                "origin_y": oy,
                "inc_x": ix,
                "inc_y": iy,
                "direction": FOOTHOLD_DIRECTIONS.get(d_raw, f"dir_{d_raw}"),
                "direction_raw": d_raw,
            }
        )

    for fh in footholds:
        classify_foothold(fh, footholds)

    tiles2 = read_tiles(tile_count_2)
    animations2 = read_animations(anim_count_2)

    assert off == len(raw), f"mapdata_{map_id}.dat trailing bytes: read {off} of {len(raw)}"

    # Snap spawns to real footholds (prevents wk3r X=0 / uninitialized foothold bug)
    for sp in spawns:
        foot_y = snap_y_to_foothold(sp["x"], sp["y"] + sp["h"], footholds)
        sp["foothold_y"] = foot_y

    # Compute deterministic default player spawn point from respawn_zones + foothold snap
    if respawn_zones:
        rz = respawn_zones[0]
        def_x = rz["x"] + rz["w"] // 2
        def_y = snap_y_to_foothold(def_x, rz["y"] + rz["h"], footholds)
    else:
        def_x = 150
        def_y = snap_y_to_foothold(def_x, 500, footholds)

    # Collect referenced tileset assets for Godot rendering
    used_fids: set[int] = set()
    for bg in bg_tiles:
        for layer in bg["layers"]:
            used_fids.add(layer["file_id"])
    for t in tiles + tiles2:
        used_fids.add(t["file_id"])
    for a in animations + animations2:
        for fr in a["frames"]:
            if fr["file_id"] > 0:
                used_fids.add(fr["file_id"])

    tileset_assets = {
        str(fid): {
            **MAPPIC_ASSETS[fid],
            "atlas_uncropped": f"res://assets/maps/elgaill/mappic/mappic_{fid}.png",
        }
        for fid in sorted(used_fids)
        if fid in MAPPIC_ASSETS
    }

    return {
        "map_id": map_id,
        "name": MAP_PTBR_NAMES.get(map_id, map_names.get(map_id, f"Mapa {map_id}")),
        "name_en": map_names.get(map_id, ""),
        "width": width,
        "height": height,
        "respawn_map_id": respawn_map_id,
        "default_spawn": {"x": def_x, "y": def_y},
        "respawn_zones": respawn_zones,
        "tileset_assets": tileset_assets,
        "bg_tiles": bg_tiles,
        "tiles": tiles,
        "tiles2": tiles2,
        "animations": animations,
        "animations2": animations2,
        "footholds": footholds,
        "portals": portals,
        "spawns": spawns,
    }


def build_npcs_tutorial(
    npc_lookup: dict[int, dict[str, Any]], item_lookup: dict[int, dict[str, Any]]
) -> dict[str, Any]:
    """Export tutorial NPCs/mobs (16 Mooke, 17 Eddie, 20 Scarecrow) + PT-BR dialogues & quests."""
    mooke = npc_lookup[16]
    eddie = npc_lookup[17]
    scarecrow = npc_lookup[20]
    item_4414 = item_lookup[4414]

    npcs = [
        {
            "id": 16,
            "name_en": mooke["Name"],
            "name_ptbr": "Mooke",
            "role": "npc",
            "map_id": 301,
            "mtype": mooke["MType"],
            "level": mooke["Level"],
            "hp": mooke["HP"],
            "mp": mooke["MP"],
            "exp": mooke["EXP"],
            "speed": mooke["Speed"],
            "npc_talk_id": mooke["NPCTalkID"],
            "greeting_en": mooke["Text"].strip(),
            "greeting_ptbr": "Bem-vindo à Ilha de Elgale! Hora de começar a aventura!",
            "dialogues_ptbr": [
                "Ah! Você é um aventureiro novato?",
                "Parece que há cada vez mais aventureiros chegando à Ilha de Elgale.",
                "Antes de partir, aprenda a aceitar e concluir missões comigo!",
            ],
            "quest_ids": [1, 4],
            "sprite_idle": "res://assets/npcs/npc_mooke_idle.tres",
            "sprite_yell": "res://assets/npcs/npc_mooke_yell.tres",
            "portrait": "res://assets/npcs/npc_mooke_portrait.png",
        },
        {
            "id": 17,
            "name_en": eddie["Name"],
            "name_ptbr": "Eddie",
            "role": "npc",
            "map_id": 301,
            "mtype": eddie["MType"],
            "level": eddie["Level"],
            "hp": eddie["HP"],
            "mp": eddie["MP"],
            "exp": eddie["EXP"],
            "speed": eddie["Speed"],
            "npc_talk_id": eddie["NPCTalkID"],
            "greeting_en": eddie["Text"].strip(),
            "greeting_ptbr": "Dedicação sem descanso é o caminho para ser o melhor.",
            "dialogues_ptbr": [
                "Nada de preguiça na hora de treinar!",
                "Você ainda não pode caçar demônios sem prática. Use [Ctrl] para atacar os Espantalhos ali na frente.",
            ],
            "quest_ids": [2],
            "sprite_idle": "res://assets/npcs/npc_eddie_idle.tres",
            "portrait": "res://assets/npcs/npc_eddie_portrait.png",
        },
        {
            "id": 20,
            "name_en": scarecrow["Name"],
            "name_ptbr": "Espantalho",
            "role": "mob",
            "map_id": 301,
            "mtype": scarecrow["MType"],
            "level": scarecrow["Level"],
            "hp": scarecrow["HP"],
            "mp": scarecrow["MP"],
            "exp": 10,
            "exp_raw": scarecrow["EXP"],
            "speed": scarecrow["Speed"],
            "min_attack": scarecrow["MinimalAttackDamage"],
            "max_attack": scarecrow["MaximalAttackDamage"],
            "money_min": scarecrow["MoneyMinimum"],
            "money_max": scarecrow["MoneyMaximum"],
            "money_drop_chance": scarecrow["MoneyDropChance"],
            "respawn_seconds": 10,
            "sprite": "res://assets/npcs/mob_scarecrow_anim.tres",
        },
    ]

    quests = [
        {
            "quest_id": 1,
            "name_en": "Let's start a quest!",
            "name_ptbr": "Aceite a missão!",
            "map_id": 301,
            "giver_npc_id": 16,
            "turnin_npc_id": 16,
            "summary_ptbr": "Mooke está ensinando como aceitar e concluir missões em Elgale. Fale com ele novamente para concluir.",
            "dialog_offer_ptbr": [
                "Certo! Para receber missões, primeiro clique no nome da missão desejada.",
                "Depois, clique em [Aceitar Missão] para começar!",
            ],
            "dialog_progress_ptbr": [
                "Você já aceitou a missão! Agora clique em [Concluir] para receber sua recompensa.",
            ],
            "dialog_complete_ptbr": [
                "Muito bem! É assim que se conclui uma missão.",
                "Agora siga para o campo de treinamento à direita e fale com o Eddie. Também separei um pouco de Zed para a viagem!",
            ],
            "objective": {
                "type": "talk",
                "npc_id": 16,
                "required_count": 1,
            },
            "rewards": {
                "zed": 200,
                "exp": 15,
                "items": [],
            },
        },
        {
            "quest_id": 2,
            "name_en": "Let's hunt some scarecrows!",
            "name_ptbr": "Derrote os espantalhos!",
            "map_id": 301,
            "giver_npc_id": 17,
            "turnin_npc_id": 17,
            "summary_ptbr": "Eddie quer ensinar você a caçar monstros. Derrote 3 Espantalhos na Área do Tutorial usando [Ctrl] e volte até ele.",
            "dialog_offer_ptbr": [
                "Parece que ainda falta prática para enfrentar monstros de verdade.",
                "Derrote 3 Espantalhos ali à direita e volte para falar comigo. Pressione [Ctrl] para atacar!",
            ],
            "dialog_progress_ptbr": [
                "Os Espantalhos são fracos — use [Ctrl] para derrubar 3 deles!",
            ],
            "dialog_complete_ptbr": [
                "Você está se saindo bem melhor do que eu esperava! Aqui está um presente pelo bom treino.",
            ],
            "objective": {
                "type": "kill_mob",
                "mob_id": 20,
                "target_name_ptbr": "Espantalho",
                "required_count": 3,
            },
            "rewards": {
                "zed": 300,
                "exp": 30,
                "items": [
                    {"item_id": 380, "amount": 10, "name_ptbr": "Poção de PV (P)"},
                    {"item_id": 381, "amount": 10, "name_ptbr": "Poção de PM (P)"},
                ],
            },
        },
        {
            "quest_id": 4,
            "name_en": "Let's look at the info!",
            "name_ptbr": "Confirmação de Loa",
            "map_id": 301,
            "giver_npc_id": 16,
            "turnin_npc_id": 16,
            "summary_ptbr": "Receba a Confirmação de Loa (item 4414) ao concluir o treinamento básico em Elgale e confirme seu preparo como aventureiro.",
            "dialog_offer_ptbr": [
                "Excelente progresso! Antes de seguir para a Vila de Elgale, precisamos registrar sua Confirmação de Loa.",
                "Aceite esta missão para receber o selo de confirmação do tutorial!",
            ],
            "dialog_progress_ptbr": [
                "Confirme seus dados de aventureiro falando comigo novamente para receber a Confirmação de Loa.",
            ],
            "dialog_complete_ptbr": [
                "Parabéns! Você recebeu a Confirmação de Loa e está pronto para explorar o continente de Esior!",
            ],
            "objective": {
                "type": "tutorial_confirm",
                "item_id": 4414,
                "required_count": 1,
            },
            "rewards": {
                "zed": 100,
                "exp": 15,
                "items": [
                    {"item_id": 4414, "amount": 1, "name_ptbr": "Confirmação de Loa"},
                ],
            },
        },
    ]

    quest_items = {
        "4414": {
            "item_id": 4414,
            "name_en": item_4414["Name"].strip(),
            "name_ptbr": "Confirmação de Loa",
            "item_type": item_4414["ItemType"],
            "max_stack": item_4414["MaxNumber"],
            "description_ptbr": "Certificado de conclusão do treinamento básico de Loa em Elgale.",
        }
    }

    return {
        "npcs": npcs,
        "quests": quests,
        "quest_items": quest_items,
    }


def build_starter_items(item_lookup: dict[int, dict[str, Any]]) -> dict[str, Any]:
    """Export the 4 starter classes and starter items from baseitemdata.dat.json + Handling.cs + Player.cs."""
    # Canonical WK Job IDs from Job.cs & baseitemdata.dat.json ClassNo1:
    #   1 = Swordsman (Espadachim) -> weapon 70 (ClassNo1=1), hairs 1..6, faces 25..30
    #   2 = Mage (Mago)            -> weapon 150 (ClassNo1=2), hairs 7..12, faces 31..36
    #   3 = Thief (Ladino)         -> weapon 218 (ClassNo1=3), hairs 13..18, faces 37..42
    #   4 = Scout (Batedor)        -> weapon 299 + 305 (ClassNo1=4), hairs 19..24, faces 43..48
    classes = [
        {
            "id": 1,
            "key": "swordsman",
            "name_en": "Swordsman",
            "name_ptbr": "Espadachim",
            "description_ptbr": (
                "Guerreiros resistentes capazes de suportar grandes golpes sem recuar. "
                "Especialistas em combate corpo a corpo com espadas de uma mão e escudo ou armas de duas mãos."
            ),
            "base_stats": {
                "str": 13,
                "dex": 9,
                "int": 3,
                "vit": 17,
                "luck": 5,
                "wis": 5,
            },
            "base_hp": 117,
            "base_mp": 25,
            "starter_weapon_id": 70,
            "starter_extras": [],
            "hair_ids": {"male": [1, 2, 3], "female": [4, 5, 6]},
            "face_ids": {"male": [25, 26, 27], "female": [28, 29, 30]},
            "assets": {
                "class_card": "res://assets/ui/charcreate/class_card_swordsman.png",
                "portrait_male": "res://assets/ui/charcreate/portrait_swordsman_m.png",
                "portrait_female": "res://assets/ui/charcreate/portrait_swordsman_f.png",
                "weapon_icon": "res://assets/items/starter_wooden_club.png",
            },
        },
        {
            "id": 2,
            "key": "mage",
            "name_en": "Mage",
            "name_ptbr": "Mago",
            "description_ptbr": (
                "Estudiosos das artes arcanas dotados de grande inteligência e magias poderosas à distância. "
                "Empunham cajados para controlar o campo de batalha com feitiços elementais e de suporte."
            ),
            "base_stats": {
                "str": 6,
                "dex": 6,
                "int": 14,
                "vit": 15,
                "luck": 3,
                "wis": 11,
            },
            "base_hp": 64,
            "base_mp": 55,
            "starter_weapon_id": 150,
            "starter_extras": [],
            "hair_ids": {"male": [7, 8, 9], "female": [10, 11, 12]},
            "face_ids": {"male": [31, 32, 33], "female": [34, 35, 36]},
            "assets": {
                "class_card": "res://assets/ui/charcreate/class_card_mage.png",
                "portrait_male": "res://assets/ui/charcreate/portrait_mage_m.png",
                "portrait_female": "res://assets/ui/charcreate/portrait_mage_f.png",
                "weapon_icon": "res://assets/items/starter_shabby_staff.png",
            },
        },
        {
            "id": 3,
            "key": "thief",
            "name_en": "Thief",
            "name_ptbr": "Ladino",
            "description_ptbr": (
                "Ágeis e furtivos, confiam em esquivas precisas, velocidade e golpes críticos letais. "
                "Usam adagas gêmeas e estrelas ninja para desequilibrar qualquer oponente."
            ),
            "base_stats": {
                "str": 7,
                "dex": 11,
                "int": 5,
                "vit": 15,
                "luck": 9,
                "wis": 6,
            },
            "base_hp": 84,
            "base_mp": 39,
            "starter_weapon_id": 218,
            "starter_extras": [],
            "hair_ids": {"male": [13, 14, 15], "female": [16, 17, 18]},
            "face_ids": {"male": [37, 38, 39], "female": [40, 41, 42]},
            "assets": {
                "class_card": "res://assets/ui/charcreate/class_card_thief.png",
                "portrait_male": "res://assets/ui/charcreate/portrait_thief_m.png",
                "portrait_female": "res://assets/ui/charcreate/portrait_thief_f.png",
                "weapon_icon": "res://assets/items/starter_rusty_dagger.png",
            },
        },
        {
            "id": 4,
            "key": "scout",
            "name_en": "Scout",
            "name_ptbr": "Batedor",
            "description_ptbr": (
                "Atiradores de visão aguçada que dominam o combate à distância com arcos e armas de fogo. "
                "Rápidos e precisos, mantêm inimigos sob pressão constante com flechas certeiras."
            ),
            "base_stats": {
                "str": 6,
                "dex": 13,
                "int": 8,
                "vit": 15,
                "luck": 6,
                "wis": 7,
            },
            "base_hp": 80,
            "base_mp": 39,
            "starter_weapon_id": 299,
            "starter_extras": [{"item_id": 305, "amount": 1000}],
            "hair_ids": {"male": [19, 20, 21], "female": [22, 23, 24]},
            "face_ids": {"male": [43, 44, 45], "female": [46, 47, 48]},
            "assets": {
                "class_card": "res://assets/ui/charcreate/class_card_scout.png",
                "portrait_male": "res://assets/ui/charcreate/portrait_scout_m.png",
                "portrait_female": "res://assets/ui/charcreate/portrait_scout_f.png",
                "weapon_icon": "res://assets/items/starter_shabby_bow.png",
            },
        },
    ]

    clothing_by_gender = {
        "male": {
            "gender_id": 1,
            "label_ptbr": "Masculino",
            "shirt_ids": [49, 50, 51],
            "bottom_ids": [58, 59, 60],
            "shoe_ids": [61, 62, 63],
        },
        "female": {
            "gender_id": 2,
            "label_ptbr": "Feminino",
            "shirt_ids": [52, 53, 54],
            "bottom_ids": [55, 56, 57],
            "shoe_ids": [61, 62, 63],
        },
    }

    ptbr_names = {
        49: "Camiseta Inicial (Cinza)",
        50: "Camiseta Inicial (Verde)",
        51: "Camiseta Inicial (Branca)",
        52: "Camiseta Inicial (Amarela)",
        53: "Camiseta Inicial (Rosa)",
        54: "Camiseta Inicial (Azul)",
        55: "Saia Curta (A)",
        56: "Saia Curta (B)",
        57: "Saia Curta (C)",
        58: "Short de Algodão (Oliva)",
        59: "Short de Algodão (Marrom)",
        60: "Short de Algodão (Azul)",
        61: "Chinelo de Couro",
        62: "Chinelo de Couro (B)",
        63: "Chinelo de Couro (C)",
        70: "Clava de Madeira",
        150: "Cajado Gasto",
        218: "Adaga Enferrujada",
        299: "Arco Gasto",
        305: "Flecha",
        380: "Poção de PV (P)",
        381: "Poção de PM (P)",
        435: "Zed",
        763: "Chapéu de Uniforme GM",
        764: "Camisa de Uniforme GM",
        766: "Calça de Uniforme GM",
        767: "Sapatos de Uniforme GM",
        4414: "Confirmação de Loa",
    }

    icon_assets = {
        49: "res://assets/items/starter_tshirt_grey.png",
        51: "res://assets/items/starter_tshirt_white.png",
        52: "res://assets/items/starter_tshirt_yellow.png",
        58: "res://assets/items/starter_cotton_shorts.png",
        60: "res://assets/items/starter_cotton_shorts_blue.png",
        61: "res://assets/items/starter_leather_slippers.png",
        70: "res://assets/items/starter_wooden_club.png",
        150: "res://assets/items/starter_shabby_staff.png",
        218: "res://assets/items/starter_rusty_dagger.png",
        299: "res://assets/items/starter_shabby_bow.png",
    }

    item_ids = sorted(
        list(range(1, 64)) + [70, 150, 218, 299, 305, 380, 381, 435, 763, 764, 766, 767, 4414]
    )
    items: dict[str, dict[str, Any]] = {}
    for iid in item_ids:
        raw = item_lookup[iid]
        items[str(iid)] = {
            "item_id": iid,
            "name_en": raw["Name"].strip(),
            "name_ptbr": ptbr_names.get(iid, raw["Name"].strip()),
            "description_en": raw["Description"].strip(),
            "item_type": raw["ItemType"],
            "slot": raw["SlotNo1"],
            "sex": raw["SexNo"],
            "class_id": raw["ClassNo1"],
            "physical_damage": raw["PhysicalDamage"],
            "magical_damage": raw["MagicalDamage"],
            "min_attack": raw["MinimalAttackDamage"],
            "max_attack": raw["MaximalAttackDamage"],
            "defense": raw["StatDefense"],
            "price": raw["Price"],
            "max_stack": raw["MaxNumber"],
            "icon": icon_assets.get(iid, ""),
        }

    return {
        "schema_note": (
            "Canonical WK Job IDs from Job.cs & baseitemdata.dat.json ClassNo1: "
            "1=Espadachim (Swordsman), 2=Mago (Mage), 3=Ladino (Thief), 4=Batedor (Scout). "
            "Genders: 1=Masculino, 2=Feminino."
        ),
        "stat_labels_ptbr": {
            "str": "Força",
            "dex": "Agilidade",
            "int": "Inteligência",
            "vit": "Vitalidade",
            "luck": "Sorte",
            "wis": "Espírito",
        },
        "classes": classes,
        "clothing_by_gender": clothing_by_gender,
        "gm_kit_item_ids": [763, 764, 766, 767],
        "items": items,
    }


def build_tutorial_steps() -> dict[str, Any]:
    """Export the 7 exact PT-BR tutorial steps from docs/glossario-ptbr.md mapped to Maps 300 & 301."""
    steps = [
        {
            "step": 1,
            "map_id": 300,
            "trigger_type": "map_enter",
            "zone": {"x_min": 0, "x_max": 350, "y_min": 0, "y_max": 825},
            "text_en": "This is the land of elves, Elpan.",
            "text_ptbr": "Esta é a terra dos elfos, Elgale.",
            "text_ptbr_glossary": "Esta é a terra dos elfos, Elpan.",
            "hint_keys": [],
        },
        {
            "step": 2,
            "map_id": 300,
            "trigger_type": "move_horizontal",
            "zone": {"x_min": 220, "x_max": 870, "y_min": 0, "y_max": 825},
            "text_en": "Please use [←][→] key to follow the road.",
            "text_ptbr": "Use as teclas [←][→] para seguir o caminho.",
            "hint_keys": ["←", "→"],
        },
        {
            "step": 3,
            "map_id": 300,
            "trigger_type": "jump",
            "zone": {"x_min": 870, "x_max": 1226, "y_min": 0, "y_max": 825},
            "text_en": "Press [↑] to jump.",
            "text_ptbr": "Pressione [↑] para pular.",
            "hint_keys": ["↑"],
        },
        {
            "step": 4,
            "map_id": 300,
            "trigger_type": "double_jump",
            "zone": {"x_min": 1226, "x_max": 1705, "y_min": 0, "y_max": 825},
            "text_en": "Press [↑] key twice to jump over the obstacle.",
            "text_ptbr": "Pressione [↑] duas vezes para pular o obstáculo.",
            "hint_keys": ["↑", "↑"],
        },
        {
            "step": 5,
            "map_id": 300,
            "trigger_type": "drop_down",
            "zone": {"x_min": 1820, "x_max": 2456, "y_min": 0, "y_max": 480},
            "text_en": "Press [↓] to go down.",
            "text_ptbr": "Pressione [↓] para descer.",
            "hint_keys": ["↓"],
        },
        {
            "step": 6,
            "map_id": 300,
            "trigger_type": "portal",
            "zone": {"x_min": 2050, "x_max": 2456, "y_min": 480, "y_max": 825},
            "target_map_id": 301,
            "text_en": "Press [↑] key to use the portal.",
            "text_ptbr": "Pressione [↑] para usar o portal.",
            "hint_keys": ["↑"],
        },
        {
            "step": 7,
            "map_id": 301,
            "trigger_type": "npc_interact",
            "npc_id": 16,
            "zone": {"x_min": 0, "x_max": 1400, "y_min": 0, "y_max": 900},
            "text_en": "Double click on the NPC to receive a quest.",
            "text_ptbr": "Clique duas vezes no NPC para receber uma missão.",
            "hint_keys": ["Duplo Clique / E"],
        },
    ]
    return {
        "total_steps": len(steps),
        "steps": steps,
    }


def write_json(path: Path, data: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")


# ==============================================================================
# Post-Tutorial Elgale Expansion (Maps 302 & 303, Mobs, NPCs, Shops & Assets)
# ==============================================================================

ELGALE_MAP_PTBR_NAMES = {
    300: "Floresta de Elgale (Tutorial)",
    301: "Casa de Mooke (Campo de Treinamento)",
    302: "Campo de Treinamento II",
    303: "Vila de Elgale",
    304: "Arredores de Elgale I",
    305: "Arredores de Elgale II",
    306: "Arredores de Elgale III",
    307: "Fazenda de Elgale I",
    399: "Campo de Batalha",
    890: "Mina de Elgale",
    901: "Mapa de Eventos",
    994: "Mercado Aberto",
}

# Mappics newly extracted for Map 302 and Map 303 (those already in elgaill/mappic are reused)
MAP_302_NEW_MAPPICS = [5, 237]
MAP_303_NEW_MAPPICS = [1, 2, 3, 4, 5, 6, 7, 16, 163, 209, 237, 239, 244, 245, 392]

# Mob animation extraction specs from npcdataSum.dat:
#   anim[7] f30.. = idle, anim[0] f10.. = walk, anim[1] f0.. = attack,
#   anim[4] f20.. = hit,  anim[4] f30.. = die
ELGALE_MOB_SPECS: list[dict[str, Any]] = [
    {
        "id": 21,
        "slug": "mob_yellow_puma",
        "name_ptbr": "Puma Amarelo",
        "map_id": 302,
        "patrol_enabled": True,
        "patrol_speed": 48.0,
        "patrol_range": 140.0,
        "respawn_seconds": 8,
        "exp_override": 14,
        "tracks": {
            "idle": (7, 30, 1, 2.0, True),
            "walk": (0, 10, 4, 7.0, True),
            "attack": (1, 0, 3, 8.0, False),
            "hit": (4, 20, 1, 8.0, False),
            "die": (4, 30, 2, 6.0, False),
        },
    },
    {
        "id": 74,
        "slug": "mob_leaf_puma",
        "name_ptbr": "Puma Folha",
        "map_id": 304,
        "patrol_enabled": True,
        "patrol_speed": 52.0,
        "patrol_range": 150.0,
        "respawn_seconds": 9,
        "exp_override": 20,
        "tracks": {
            "idle": (7, 30, 1, 2.0, True),
            "walk": (0, 10, 6, 8.0, True),
            "attack": (1, 0, 3, 8.0, False),
            "hit": (4, 20, 1, 8.0, False),
            "die": (4, 30, 2, 6.0, False),
        },
    },
    {
        "id": 63,
        "slug": "mob_blue_puma",
        "name_ptbr": "Puma Azul",
        "map_id": 305,
        "patrol_enabled": True,
        "patrol_speed": 56.0,
        "patrol_range": 160.0,
        "respawn_seconds": 10,
        "exp_override": 26,
        "tracks": {
            "idle": (7, 30, 1, 2.0, True),
            "walk": (0, 10, 4, 7.5, True),
            "attack": (1, 0, 3, 8.0, False),
            "hit": (4, 20, 1, 8.0, False),
            "die": (4, 30, 2, 6.0, False),
        },
    },
    {
        "id": 64,
        "slug": "mob_red_puma",
        "name_ptbr": "Puma Vermelho",
        "map_id": 306,
        "patrol_enabled": True,
        "patrol_speed": 60.0,
        "patrol_range": 170.0,
        "respawn_seconds": 10,
        "exp_override": 34,
        "tracks": {
            "idle": (7, 30, 1, 2.0, True),
            "walk": (0, 10, 4, 8.0, True),
            "attack": (1, 0, 3, 8.0, False),
            "hit": (4, 20, 1, 8.0, False),
            "die": (4, 30, 2, 6.0, False),
        },
    },
    {
        "id": 510,
        "slug": "mob_tiger_statue",
        "name_ptbr": "Estátua do Tigre",
        "map_id": 303,
        "patrol_enabled": False,
        "patrol_speed": 0.0,
        "patrol_range": 0.0,
        "respawn_seconds": 25,
        "exp_override": 5,
        "tracks": {
            "idle": (7, 30, 1, 2.0, True),
            "hit": (4, 20, 2, 8.0, False),
            "die": (4, 30, 5, 7.0, False),
        },
    },
]

ELGALE_NPC_SPECS: list[dict[str, Any]] = [
    # --- Map 302: Campo de Treinamento II ---
    {
        "id": 524,
        "slug": "npc_robby",
        "name_ptbr": "Robby",
        "map_id": 302,
        "sub_role": "quest",
        "talk_id": 81,
        "tracks": {"idle": (7, 30, 9, 6.0, True)},
        "greeting_ptbr": "Pressione [Enter] para abrir o chat e conversar com outros aventureiros!",
        "dialogues_ptbr": [
            "Ei, novato! Sobreviver contra monstros de verdade exige poções na bolsa.",
            "Fale com a Jena logo à direita — ela vende Poções de PV (P) por apenas 50 Zed!",
            "Compre uma poção com ela e traga para mim que eu te dou Poções Verdes de presente.",
        ],
        "quest_ids": [3],
    },
    {
        "id": 529,
        "slug": "npc_jena",
        "name_ptbr": "Jena",
        "map_id": 302,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 84,
        "tracks": {"idle": (7, 30, 9, 6.0, True), "talk": (1, 0, 9, 7.0, True)},
        "greeting_ptbr": "Eu vendo poções fresquinhas! Clique duas vezes em mim para abrir a loja.",
        "dialogues_ptbr": [
            "Bem-vindo à minha banca de poções no Campo de Treinamento II!",
            "Mantenha sempre Poções de PV nos atalhos [A] [S] [D] [F] antes de enfrentar os Pumas Amarelos.",
        ],
        "quest_ids": [],
    },
    {
        "id": 18,
        "slug": "npc_aru",
        "name_ptbr": "Aru",
        "map_id": 302,
        "sub_role": "quest",
        "talk_id": 82,
        "tracks": {"idle": (7, 30, 4, 5.0, True)},
        "greeting_ptbr": "Você pode formar um [Grupo] clicando com o botão direito em outro jogador!",
        "dialogues_ptbr": [
            "Os Pumas Amarelos aqui embaixo são ótimos para testar suas habilidades de combate.",
            "Se derrotar 3 Pumas Amarelos, volte falar comigo antes de seguir pelo portal para a Vila de Elgale!",
        ],
        "quest_ids": [3021],
    },
    {
        "id": 523,
        "slug": "npc_loa",
        "name_ptbr": "Loa",
        "map_id": 302,
        "sub_role": "quest",
        "talk_id": 0,
        "tracks": {"idle": (7, 30, 8, 6.0, True)},
        "greeting_ptbr": "Heh... Você chegou até aqui! O portal à direita leva direto à Vila de Elgale.",
        "dialogues_ptbr": [
            "Muito bem! Você já domina os controles, o comércio com a Jena e o combate contra os Pumas.",
            "Atravesse o portal à direita para conhecer a Vila de Elgale — lá você encontrará ferreiros, lojas e o Warper Wapi!",
        ],
        "quest_ids": [],
    },
    {
        "id": 231,
        "slug": "npc_jumpboard",
        "name_ptbr": "Trampolim de Videira",
        "map_id": 302,
        "sub_role": "prop",
        "talk_id": 0,
        "tracks": {"idle": (7, 30, 1, 2.0, True), "bounce": (5, 30, 4, 10.0, False)},
        "greeting_ptbr": "Um trampolim elástico de videira que impulsiona aventureiros para a plataforma superior!",
        "dialogues_ptbr": [
            "Use o pulo duplo [↑][↑] nas plataformas para subir até Aru, Loa e o portal para a Vila de Elgale!",
        ],
        "quest_ids": [],
    },
    # --- Map 303: Vila de Elgale ---
    {
        "id": 7,
        "slug": "npc_james",
        "name_ptbr": "James",
        "map_id": 303,
        "sub_role": "npc",
        "talk_id": 7,
        "tracks": {"idle": (7, 30, 5, 5.0, True)},
        "greeting_ptbr": "Ahaha! Bem-vindo à Vila de Elgale! *Hic*!",
        "dialogues_ptbr": [
            "Ahaha! Nada como descansar na taverna depois de caçar nos arredores de Elgale.",
        ],
        "quest_ids": [],
    },
    {
        "id": 8,
        "slug": "npc_andy",
        "name_ptbr": "Andy",
        "map_id": 303,
        "sub_role": "npc",
        "talk_id": 10,
        "tracks": {"idle": (7, 30, 4, 5.0, True)},
        "greeting_ptbr": "Saudações! O que traz você à nossa vila? Precisa de um guia?",
        "dialogues_ptbr": [
            "Esta é a Vila de Elgale, o coração dos elfos em Esior.",
            "Visite Shue para poções, Adell Schmit para armas, Affalo Schmit para armaduras e Wapi para viajar rápido!",
        ],
        "quest_ids": [],
    },
    {
        "id": 9,
        "slug": "npc_adell",
        "name_ptbr": "Adell Schmit",
        "map_id": 303,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 6,
        "tracks": {"idle": (7, 30, 10, 6.0, True)},
        "greeting_ptbr": "Procurando armas novas? Você veio à forja certa!",
        "dialogues_ptbr": [
            "Forjo espadas, machados, cajados, adagas e arcos para todas as classes clássicas.",
            "Confira meu estoque e venda equipamentos antigos que não estiver usando!",
        ],
        "quest_ids": [],
    },
    {
        "id": 10,
        "slug": "npc_affalo",
        "name_ptbr": "Affalo Schmit",
        "map_id": 303,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 8,
        "tracks": {"idle": (7, 30, 8, 6.0, True)},
        "greeting_ptbr": "Acabei de receber uma remessa de ótimas armaduras! Que tal dar uma olhada?",
        "dialogues_ptbr": [
            "Uma boa armadura faz toda a diferença quando você sair dos campos de treino.",
        ],
        "quest_ids": [],
    },
    {
        "id": 11,
        "slug": "npc_shue",
        "name_ptbr": "Shue",
        "map_id": 303,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 5,
        "tracks": {"idle": (7, 30, 7, 6.0, True)},
        "greeting_ptbr": "Bem-vindo! Vendo poções de PV/PM, flechas, estrelas e Pergaminhos da Cidade!",
        "dialogues_ptbr": [
            "Tenho tudo o que um aventureiro precisa na mochila: poções acessíveis e munição.",
            "Aproveite e venda aqui os itens coletados dos monstros para juntar Zed!",
        ],
        "quest_ids": [136],
    },
    {
        "id": 12,
        "slug": "npc_rio",
        "name_ptbr": "Rio",
        "map_id": 303,
        "sub_role": "quest",
        "talk_id": 9,
        "tracks": {"idle": (7, 30, 6, 5.0, True)},
        "greeting_ptbr": "Mééé! Sobrou algum papel ou suprimento de viagem aí?",
        "dialogues_ptbr": [
            "Sou o Rio, viajante na Ilha de Elgale. Estou preparando kits de viagem para novos aventureiros!",
        ],
        "quest_ids": [13],
    },
    {
        "id": 13,
        "slug": "npc_draff",
        "name_ptbr": "Draff",
        "map_id": 303,
        "sub_role": "quest",
        "talk_id": 1,
        "tracks": {"idle": (7, 30, 8, 6.0, True)},
        "greeting_ptbr": "Tantos visitantes... Fico feliz em ver novos heróis chegando à Vila de Elgale!",
        "dialogues_ptbr": [
            "Você parece saber empunhar sua arma com destreza.",
            "Se quiser aprender sobre mineração, desça até a entrada da mina e fale com o Dozer!",
        ],
        "quest_ids": [8],
    },
    {
        "id": 14,
        "slug": "npc_serin",
        "name_ptbr": "Serin",
        "map_id": 303,
        "sub_role": "warehouse",
        "talk_id": 12,
        "tracks": {"idle": (7, 30, 9, 6.0, True)},
        "greeting_ptbr": "Sou Serin do Armazém Lora. Guardo seus itens com segurança!",
        "dialogues_ptbr": [
            "Se sua bolsa ficar cheia durante a caçada, traga seus itens extras ao Armazém de Elgale.",
        ],
        "quest_ids": [],
    },
    {
        "id": 201,
        "slug": "npc_benson",
        "name_ptbr": "Benson",
        "map_id": 303,
        "sub_role": "npc",
        "talk_id": 79,
        "tracks": {"idle": (7, 30, 6, 5.0, True)},
        "greeting_ptbr": "Apenas as guildas mais fortes se reúnem aqui!",
        "dialogues_ptbr": [
            "Quando alcançar nível mais alto, forme uma guilda com seus aliados para defender Esior.",
        ],
        "quest_ids": [],
    },
    {
        "id": 287,
        "slug": "npc_moa",
        "name_ptbr": "Moa",
        "map_id": 303,
        "sub_role": "npc",
        "talk_id": 0,
        "tracks": {"idle": (7, 30, 4, 4.5, True)},
        "greeting_ptbr": "Sempre há algo especial acontecendo na Vila de Elgale!",
        "dialogues_ptbr": [
            "Explore os arredores, complete seu Livro de Monstros e evolua suas habilidades!",
        ],
        "quest_ids": [],
    },
    {
        "id": 298,
        "slug": "npc_chef_tom",
        "name_ptbr": "Chef Tom",
        "map_id": 303,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 16,
        "tracks": {"idle": (7, 30, 9, 6.0, True)},
        "greeting_ptbr": "Miau! Sucos frescos e pão quentinho saindo agora!",
        "dialogues_ptbr": [
            "Meus sucos de uva, morango e maçã são feitos com frutas frescas da fazenda de Elgale!",
        ],
        "quest_ids": [73],
    },
    {
        "id": 442,
        "slug": "npc_wapi",
        "name_ptbr": "Wapi",
        "map_id": 303,
        "sub_role": "warper",
        "talk_id": 0,
        "tracks": {"idle": (7, 30, 9, 6.0, True)},
        "greeting_ptbr": "Aqui é o Wapi da Vila de Elgale! O \"Relâmpago\" leva você a qualquer lugar!",
        "dialogues_ptbr": [
            "Precisa viajar rápido pelo continente? Por uma pequena taxa em Zed, meu transporte leva você em instantes!",
        ],
        "quest_ids": [],
    },
    {
        "id": 445,
        "slug": "npc_lightning",
        "name_ptbr": "Relâmpago",
        "map_id": 303,
        "sub_role": "prop",
        "talk_id": 0,
        "tracks": {"idle": (7, 30, 1, 2.0, True)},
        "greeting_ptbr": "O veículo veloz do Wapi, pronto para partir!",
        "dialogues_ptbr": [
            "Fale com o Wapi ao lado para embarcar nas rotas de transporte.",
        ],
        "quest_ids": [],
    },
    {
        "id": 537,
        "slug": "npc_dozer",
        "name_ptbr": "Dozer",
        "map_id": 303,
        "sub_role": "merchant",
        "is_shop": True,
        "talk_id": 87,
        "tracks": {"idle": (7, 30, 5, 5.0, True)},
        "greeting_ptbr": "Picaretas em promoção! Compre uma antes de entrar na Mina de Elgale!",
        "dialogues_ptbr": [
            "Com uma picareta na mão, você pode extrair minérios preciosos na Mina logo ao lado.",
        ],
        "quest_ids": [9],
    },
    {
        "id": 587,
        "slug": "npc_ira",
        "name_ptbr": "Ira",
        "map_id": 303,
        "sub_role": "npc",
        "talk_id": 70,
        "tracks": {"idle": (7, 30, 10, 6.0, True)},
        "greeting_ptbr": "Se tiver itens para negociar, visite-me no Mercado Aberto!",
        "dialogues_ptbr": [
            "O portal para o Mercado Aberto fica logo acima, na praça central de Elgale.",
        ],
        "quest_ids": [],
    },
]

# Authentic PT-BR item names for Elgale shop items (fallback to canonical EN name if unlisted)
SHOP_ITEM_PTBR_NAMES: dict[int, str] = {
    70: "Clava de Madeira",
    71: "Espada de Madeira",
    72: "Sabre",
    73: "Espada de Ferro",
    75: "Sabre [Pre]",
    77: "Jaqueta Verde",
    80: "Calça de Couro Escura",
    89: "Armadura de Couro",
    92: "Armadura de Couro (F)",
    95: "Calça de Couro",
    98: "Saia de Couro",
    101: "Armadura de Placas",
    104: "Armadura de Placas (F)",
    146: "Escudo de Couro",
    150: "Cajado Gasto",
    151: "Cajado de Madeira",
    218: "Adaga Enferrujada",
    219: "Adaga Curta",
    224: "Estrela Ninja",
    250: "Livro de Receitas",
    299: "Arco Gasto",
    300: "Arco Curto",
    305: "Flecha",
    380: "Poção de PV (P)",
    381: "Poção de PM (P)",
    382: "Poção Verde (P)",
    383: "Poção de PV (M)",
    384: "Poção de PM (M)",
    385: "Poção Verde (M)",
    432: "Pergaminho da Cidade",
    436: "Picareta",
    591: "Espada de Ferro [Pre]",
    602: "Armadura de Pele [Pre]",
    604: "Armadura de Pele [Pre] (F)",
    610: "Calça de Pele [Pre]",
    612: "Saia de Pele [Pre]",
    910: "Espada de Madeira (2M)",
    913: "Maça",
    916: "Machado Antigo",
    917: "Maça [Pre]",
    925: "Machado [Pre]",
    2261: "Munição (Bala)",
    3944: "Combustível de Montaria",
    4413: "Poção de PV (Tutorial)",
    4483: "Suco de Uva",
    4486: "Suco de Morango",
    4489: "Suco de Maçã",
}


def resolve_mappic_source(file_id: int) -> Path | None:
    """Pick the cleanest decoded PNG for a mappic file_id (preferring ARGB1555 > 8b_DXT5 > 1b_DXT1)."""
    for suffix in ("_ARGB1555.png", "_8b_DXT5.png", "_1b_DXT1.png"):
        cand = RENDER_2010_DIR / f"mappic_{file_id}{suffix}"
        if cand.exists():
            return cand
    return None


def extract_mappics_for_dir(file_ids: list[int], out_dir: Path) -> dict[int, tuple[int, int]]:
    """Copy clean decoded mappic PNGs into out_dir/mappic_<id>.png and return their sizes."""
    out_dir.mkdir(parents=True, exist_ok=True)
    sizes: dict[int, tuple[int, int]] = {}
    for fid in file_ids:
        src = resolve_mappic_source(fid)
        if src is None:
            raise FileNotFoundError(f"Decoded mappic_{fid} not found under {RENDER_2010_DIR}")
        dst = out_dir / f"mappic_{fid}.png"
        shutil.copy2(src, dst)
        with Image.open(dst) as im:
            sizes[fid] = im.size
    return sizes


def _extract_npc_track_frames(
    npc_sum_raw: bytes,
    npc_id: int,
    anim_idx: int,
    start_frame: int,
    count: int,
    pic_cache: dict[int, Image.Image],
) -> list[Image.Image]:
    """Extract raw RGBA frames from npcdataSum.dat + npcpic_<fid>_ARGB1555.png."""
    rec = npc_sum_raw[npc_id * 17768 : (npc_id + 1) * 17768]
    if len(rec) < 17768:
        return []

    def get_arr(arr_i: int, a_idx: int) -> tuple[int, ...]:
        return struct.unpack_from("<40i", rec, 8 + arr_i * 1600 + a_idx * 160)

    xs = get_arr(4, anim_idx)
    ys = get_arr(5, anim_idx)
    ws = get_arr(6, anim_idx)
    hs = get_arr(7, anim_idx)
    fids = get_arr(10, anim_idx + 1)

    frames: list[Image.Image] = []
    for fi in range(start_frame, min(40, start_frame + count)):
        fid = fids[fi]
        w, h = ws[fi], hs[fi]
        if fid <= 0 or w <= 0 or h <= 0:
            continue
        if fid not in pic_cache:
            pic_path = RENDER_2010_DIR / f"npcpic_{fid}_ARGB1555.png"
            if not pic_path.exists():
                continue
            pic_cache[fid] = Image.open(pic_path).convert("RGBA")
        im = pic_cache[fid]
        x, y = xs[fi], ys[fi]
        x2 = min(im.width, x + w)
        y2 = min(im.height, y + h)
        if x2 > x and y2 > y:
            frames.append(im.crop((x, y, x2, y2)))
    return frames


def write_spriteframes_sheet(
    slug: str,
    tracks_frames: dict[str, tuple[list[Image.Image], float, bool]],
    out_dir: Path,
    res_dir: str,
) -> tuple[int, int]:
    """Pack named animation tracks into one horizontal PNG spritesheet + Godot 4 SpriteFrames .tres."""
    out_dir.mkdir(parents=True, exist_ok=True)
    all_frames: list[Image.Image] = []
    track_slices: list[tuple[str, int, int, float, bool]] = []

    for anim_name, (frames, fps, loop) in tracks_frames.items():
        if not frames:
            continue
        start_idx = len(all_frames)
        all_frames.extend(frames)
        track_slices.append((anim_name, start_idx, len(frames), fps, loop))

    if not all_frames:
        raise ValueError(f"No frames extracted for {slug}")

    cell_w = max(f.width for f in all_frames)
    cell_h = max(f.height for f in all_frames)
    sheet = Image.new("RGBA", (cell_w * len(all_frames), cell_h), (0, 0, 0, 0))
    for i, fr in enumerate(all_frames):
        # Bottom-center align so character/mob feet stay planted on the foothold
        ox = i * cell_w + (cell_w - fr.width) // 2
        oy = cell_h - fr.height
        sheet.paste(fr, (ox, oy), fr)

    png_path = out_dir / f"{slug}.png"
    sheet.save(png_path, "PNG")

    res_png = f"{res_dir}/{slug}.png"
    load_steps = len(all_frames) + 2
    lines: list[str] = [
        f'[gd_resource type="SpriteFrames" load_steps={load_steps} format=3]',
        "",
        f'[ext_resource type="Texture2D" path="{res_png}" id="1_sheet"]',
        "",
    ]
    for i in range(len(all_frames)):
        lines.extend(
            [
                f'[sub_resource type="AtlasTexture" id="AtlasTexture_{i + 1}"]',
                'atlas = ExtResource("1_sheet")',
                f"region = Rect2({i * cell_w}, 0, {cell_w}, {cell_h})",
                "",
            ]
        )

    anim_blocks: list[str] = []
    # Include a default alias pointing to the first animation (idle)
    first_name, first_start, first_count, first_fps, first_loop = track_slices[0]
    ordered_tracks = list(track_slices)
    if all(t[0] != "default" for t in ordered_tracks):
        ordered_tracks.insert(0, ("default", first_start, first_count, first_fps, first_loop))

    for anim_name, start_idx, count, fps, loop in ordered_tracks:
        frame_entries = []
        for fi in range(start_idx, start_idx + count):
            frame_entries.append(
                "{\n"
                '"duration": 1.0,\n'
                f'"texture": SubResource("AtlasTexture_{fi + 1}")\n'
                "}"
            )
        frames_str = ", ".join(frame_entries)
        loop_str = "true" if loop else "false"
        anim_blocks.append(
            "{\n"
            f'"frames": [{frames_str}],\n'
            f'"loop": {loop_str},\n'
            f'"name": &"{anim_name}",\n'
            f'"speed": {fps:.1f}\n'
            "}"
        )

    lines.append("[resource]")
    lines.append("animations = [" + ", ".join(anim_blocks) + "]")
    tres_path = out_dir / f"{slug}.tres"
    tres_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return cell_w, cell_h


def extract_elgale_visual_assets() -> dict[str, Any]:
    """Extract all Map 302/303 mappics, mob spritesheets, NPC spritesheets & portraits."""
    map302_dir = CLIENT_ASSETS_DIR / "maps" / "map_302"
    map303_dir = CLIENT_ASSETS_DIR / "maps" / "map_303"
    mobs_dir = CLIENT_ASSETS_DIR / "mobs"
    npcs_dir = CLIENT_ASSETS_DIR / "npcs"

    m302_sizes = extract_mappics_for_dir(MAP_302_NEW_MAPPICS, map302_dir)
    m303_sizes = extract_mappics_for_dir(MAP_303_NEW_MAPPICS, map303_dir)

    npc_sum_raw = (VALUE_DIR / "npcdataSum.dat").read_bytes()
    pic_cache: dict[int, Image.Image] = {}

    mob_cell_sizes: dict[int, tuple[int, int]] = {}
    for spec in ELGALE_MOB_SPECS:
        tracks_frames: dict[str, tuple[list[Image.Image], float, bool]] = {}
        for anim_name, (a_idx, start_f, cnt, fps, loop) in spec["tracks"].items():
            frs = _extract_npc_track_frames(npc_sum_raw, spec["id"], a_idx, start_f, cnt, pic_cache)
            if frs:
                tracks_frames[anim_name] = (frs, fps, loop)
        mob_cell_sizes[spec["id"]] = write_spriteframes_sheet(
            spec["slug"], tracks_frames, mobs_dir, "res://assets/mobs"
        )

    npc_cell_sizes: dict[int, tuple[int, int]] = {}
    npc_portraits: dict[int, str] = {}
    for spec in ELGALE_NPC_SPECS:
        tracks_frames = {}
        for anim_name, (a_idx, start_f, cnt, fps, loop) in spec["tracks"].items():
            frs = _extract_npc_track_frames(npc_sum_raw, spec["id"], a_idx, start_f, cnt, pic_cache)
            # Filter out completely transparent dummy frames (e.g. Lightning warp trigger 445)
            frs = [fr for fr in frs if fr.getbbox() is not None]
            if frs:
                tracks_frames[anim_name] = (frs, fps, loop)
        if not tracks_frames:
            # Clean pixel-art fallback beacon (cyan warp sigil from npcpic_3) for invisible trigger props
            npc3_path = RENDER_2010_DIR / "npcpic_3_ARGB1555.png"
            sigil = Image.open(npc3_path).convert("RGBA").crop((224, 224, 336, 336))
            bbox = sigil.getbbox()
            if bbox:
                sigil = sigil.crop(bbox)
            tracks_frames["idle"] = ([sigil], 2.0, True)
        npc_cell_sizes[spec["id"]] = write_spriteframes_sheet(
            f"{spec['slug']}_idle", tracks_frames, npcs_dir, "res://assets/npcs"
        )
        talk_id = int(spec.get("talk_id", 0))
        if talk_id > 0:
            src_port = RENDER_2010_DIR / f"npctalk_{talk_id:03d}_ARGB1555.png"
            if src_port.exists():
                im = Image.open(src_port).convert("RGBA")
                bbox = im.getbbox()
                if bbox:
                    im = im.crop(bbox)
                dst_port = npcs_dir / f"{spec['slug']}_portrait.png"
                im.save(dst_port, "PNG")
                npc_portraits[spec["id"]] = f"res://assets/npcs/{spec['slug']}_portrait.png"

    return {
        "m302_sizes": m302_sizes,
        "m303_sizes": m303_sizes,
        "mob_cell_sizes": mob_cell_sizes,
        "npc_cell_sizes": npc_cell_sizes,
        "npc_portraits": npc_portraits,
    }


def _collect_used_mappic_ids(map_data: dict[str, Any]) -> list[int]:
    used: set[int] = set()
    for bg in map_data.get("bg_tiles", []):
        for layer in bg.get("layers", []):
            if layer.get("file_id", 0) > 0:
                used.add(int(layer["file_id"]))
    for t in map_data.get("tiles", []) + map_data.get("tiles2", []):
        if t.get("file_id", 0) > 0:
            used.add(int(t["file_id"]))
    for a in map_data.get("animations", []) + map_data.get("animations2", []):
        for fr in a.get("frames", []):
            if fr.get("file_id", 0) > 0:
                used.add(int(fr["file_id"]))
    return sorted(used)


def build_map_302(
    map_names: dict[int, str],
    npc_lookup: dict[int, dict[str, Any]],
    m302_sizes: dict[int, tuple[int, int]],
) -> dict[str, Any]:
    """Export Map 302 (Campo de Treinamento II) with full tiles/footholds/animations and 301<->302<->303 portals."""
    m = parse_map(302, map_names, npc_lookup)
    m["name"] = ELGALE_MAP_PTBR_NAMES[302]
    m["name_ptbr"] = ELGALE_MAP_PTBR_NAMES[302]

    # Normalize portals: add return portal to 301 on the left entry foothold (y=562)
    # and connect the right exit portal directly to Vila de Elgale (303) while keeping canonical_end_id=304.
    updated_portals: list[dict[str, Any]] = [
        {
            "x": 48,
            "y": 437,
            "w": 96,
            "h": 125,
            "end_id": 301,
            "quest_cond": 0,
            "flag": 1,
            "is_mission_map": False,
            "target_name": ELGALE_MAP_PTBR_NAMES[301],
        }
    ]
    for p in m["portals"]:
        p_copy = dict(p)
        if p_copy["end_id"] == 304:
            p_copy["canonical_end_id"] = 304
            p_copy["end_id"] = 303
            p_copy["target_name"] = ELGALE_MAP_PTBR_NAMES[303]
        else:
            p_copy["target_name"] = ELGALE_MAP_PTBR_NAMES.get(
                p_copy["end_id"], p_copy.get("target_name", f"Mapa {p_copy['end_id']}")
            )
        updated_portals.append(p_copy)
    m["portals"] = updated_portals

    # Complete tileset_assets for every file_id referenced by Map 302
    assets: dict[str, dict[str, Any]] = dict(m.get("tileset_assets", {}))
    for fid in _collect_used_mappic_ids(m):
        key = str(fid)
        if key not in assets:
            w, h = m302_sizes.get(fid, (1024, 1024))
            res_path = f"res://assets/maps/map_302/mappic_{fid}.png"
            assets[key] = {
                "asset": res_path,
                "trim_offset_x": 0,
                "trim_offset_y": 0,
                "width": w,
                "height": h,
                "atlas_uncropped": res_path,
            }
    m["tileset_assets"] = dict(sorted(assets.items(), key=lambda kv: int(kv[0])))
    return m


def build_map_303(
    map_names: dict[int, str],
    npc_lookup: dict[int, dict[str, Any]],
    m303_sizes: dict[int, tuple[int, int]],
) -> dict[str, Any]:
    """Export Map 303 (Elgaill Town / Vila de Elgale) preserving Go wave3_test.go invariants + 302 return portal."""
    m = parse_map(303, map_names, npc_lookup)
    # Keep canonical English "name" == "Elgaill Town" to satisfy server/internal/data/wave3_test.go!
    m["name"] = map_names.get(303, "Elgaill Town")
    m["name_ptbr"] = ELGALE_MAP_PTBR_NAMES[303]

    # Localize target_name on existing portals and append a clean return portal to 302 near town center spawn.
    portals: list[dict[str, Any]] = []
    for p in m["portals"]:
        p_copy = dict(p)
        p_copy["target_name"] = ELGALE_MAP_PTBR_NAMES.get(
            p_copy["end_id"], p_copy.get("target_name", f"Mapa {p_copy['end_id']}")
        )
        portals.append(p_copy)

    portals.append(
        {
            "x": 2760,
            "y": 1138,
            "w": 100,
            "h": 125,
            "end_id": 302,
            "quest_cond": 0,
            "flag": 1,
            "is_mission_map": False,
            "target_name": ELGALE_MAP_PTBR_NAMES[302],
        }
    )
    m["portals"] = portals

    assets: dict[str, dict[str, Any]] = dict(m.get("tileset_assets", {}))
    for fid in _collect_used_mappic_ids(m):
        key = str(fid)
        if key not in assets:
            w, h = m303_sizes.get(fid, (1024, 1024))
            res_path = f"res://assets/maps/map_303/mappic_{fid}.png"
            assets[key] = {
                "asset": res_path,
                "trim_offset_x": 0,
                "trim_offset_y": 0,
                "width": w,
                "height": h,
                "atlas_uncropped": res_path,
            }
    m["tileset_assets"] = dict(sorted(assets.items(), key=lambda kv: int(kv[0])))
    return m


def _load_canonical_shops_by_npc() -> dict[int, dict[str, Any]]:
    shops_path = CANONICAL_SHARED_DIR / "shops.json"
    if not shops_path.exists():
        return {}
    raw = json.loads(shops_path.read_text(encoding="utf-8"))
    return {int(s["id"]): s for s in raw.get("shops", [])}


def build_npcs_elgale(
    npc_lookup: dict[int, dict[str, Any]],
    item_lookup: dict[int, dict[str, Any]],
    asset_info: dict[str, Any],
) -> dict[str, Any]:
    """Export post-tutorial Elgale NPCs, field mobs, PT-BR dialogues, quests, and anti-P2W shops."""
    canon_shops = _load_canonical_shops_by_npc()
    mob_sizes = asset_info["mob_cell_sizes"]
    npc_sizes = asset_info["npc_cell_sizes"]
    npc_portraits = asset_info["npc_portraits"]

    npcs_out: list[dict[str, Any]] = []
    shops_out: list[dict[str, Any]] = []
    mobs_catalog: dict[str, dict[str, Any]] = {}

    for spec in ELGALE_NPC_SPECS:
        nid = spec["id"]
        raw = npc_lookup.get(nid, {})
        cw, ch = npc_sizes.get(nid, (64, 96))
        sprite_idle = f"res://assets/npcs/{spec['slug']}_idle.tres"
        portrait = npc_portraits.get(nid, "")

        entry: dict[str, Any] = {
            "id": nid,
            "name_en": raw.get("Name", spec["name_ptbr"]).strip(),
            "name_ptbr": spec["name_ptbr"],
            "role": "npc",
            "sub_role": spec.get("sub_role", "npc"),
            "is_shop": bool(spec.get("is_shop", False)),
            "map_id": spec["map_id"],
            "mtype": raw.get("MType", 3),
            "level": raw.get("Level", 0),
            "hp": raw.get("HP", 0),
            "mp": raw.get("MP", 0),
            "exp": raw.get("EXP", 0),
            "speed": raw.get("Speed", 0),
            "npc_talk_id": raw.get("NPCTalkID", spec.get("talk_id", 0)),
            "greeting_en": str(raw.get("Text", "")).strip(),
            "greeting_ptbr": spec["greeting_ptbr"],
            "dialogues_ptbr": spec["dialogues_ptbr"],
            "quest_ids": spec.get("quest_ids", []),
            "sprite_idle": sprite_idle,
            "portrait": portrait,
            "sprite_size": {"w": cw, "h": ch},
        }

        if spec.get("is_shop") and nid in canon_shops:
            sh = canon_shops[nid]
            shop_items = []
            for idx, it in enumerate(sh.get("items", [])):
                iid = int(it["item_id"])
                item_raw = item_lookup.get(iid, {})
                shop_items.append(
                    {
                        "shop_index": idx,
                        "item_id": iid,
                        "name_en": str(it.get("item_name", item_raw.get("Name", f"Item {iid}"))).strip(),
                        "name_ptbr": SHOP_ITEM_PTBR_NAMES.get(
                            iid, str(it.get("item_name", item_raw.get("Name", f"Item {iid}"))).strip()
                        ),
                        "amount": int(it.get("amount", 1)),
                        "cost": int(it.get("cost", item_raw.get("Price", 10))),
                    }
                )
            shop_obj = {
                "npc_id": nid,
                "name_ptbr": f"Loja de {spec['name_ptbr']}",
                "merchant_name_ptbr": spec["name_ptbr"],
                "map_id": spec["map_id"],
                "greeting_ptbr": spec["greeting_ptbr"],
                "portrait": portrait,
                "items": shop_items,
            }
            entry["shop"] = shop_obj
            shops_out.append(shop_obj)

        npcs_out.append(entry)

    # Field mobs (Yellow Puma 21, Leaf Puma 74, Blue Puma 63, Red Puma 64, Tiger Statue 510)
    for spec in ELGALE_MOB_SPECS:
        mid = spec["id"]
        raw = npc_lookup.get(mid, {})
        cw, ch = mob_sizes.get(mid, (48, 40))
        sprite_res = f"res://assets/mobs/{spec['slug']}.tres"
        mob_entry = {
            "id": mid,
            "name_en": raw.get("Name", spec["name_ptbr"]).strip(),
            "name_ptbr": spec["name_ptbr"],
            "role": "mob",
            "map_id": spec["map_id"],
            "mtype": raw.get("MType", 0),
            "level": max(1, int(raw.get("Level", 1))),
            "hp": max(10, int(raw.get("HP", 35))),
            "mp": int(raw.get("MP", 0)),
            "exp": int(spec.get("exp_override", max(1, int(raw.get("EXP", 1))))),
            "exp_raw": int(raw.get("EXP", 0)),
            "speed": float(raw.get("Speed", spec.get("patrol_speed", 48.0))),
            "min_attack": int(raw.get("MinimalAttackDamage", 5)),
            "max_attack": int(raw.get("MaximalAttackDamage", 10)),
            "money_min": int(raw.get("MoneyMinimum", 2)),
            "money_max": int(raw.get("MoneyMaximum", 6)),
            "money_drop_chance": int(raw.get("MoneyDropChance", 30)),
            "respawn_seconds": int(spec.get("respawn_seconds", 8)),
            "patrol_enabled": bool(spec.get("patrol_enabled", True)),
            "patrol_speed": float(spec.get("patrol_speed", 48.0)),
            "patrol_range": float(spec.get("patrol_range", 140.0)),
            "sprite": sprite_res,
            "sprite_size": {"w": cw, "h": ch},
            "hitbox_w": max(44, cw + 12),
            "hitbox_h": max(40, ch + 10),
        }
        npcs_out.append(mob_entry)
        mobs_catalog[str(mid)] = mob_entry

    # Also include Scarecrow (20) in mobs_catalog for FieldMob backward compatibility
    scare_raw = npc_lookup.get(20, {})
    mobs_catalog["20"] = {
        "id": 20,
        "name_en": scare_raw.get("Name", "Scarecrow").strip(),
        "name_ptbr": "Espantalho",
        "role": "mob",
        "map_id": 301,
        "mtype": scare_raw.get("MType", 9),
        "level": 1,
        "hp": int(scare_raw.get("HP", 40)),
        "exp": 10,
        "patrol_enabled": False,
        "patrol_speed": 0.0,
        "patrol_range": 0.0,
        "respawn_seconds": 10,
        "sprite": "res://assets/npcs/mob_scarecrow_anim.tres",
        "sprite_size": {"w": 104, "h": 112},
        "hitbox_w": 68,
        "hitbox_h": 98,
    }

    # Post-tutorial PT-BR quests (no ID collision with npcs_tutorial.json quests 1, 2, 4)
    quests_out = [
        {
            "quest_id": 3,
            "name_en": "Let's buy a potion!",
            "name_ptbr": "Vamos comprar uma poção!",
            "map_id": 302,
            "giver_npc_id": 524,
            "turnin_npc_id": 524,
            "summary_ptbr": "Robby ensina como comprar itens em uma loja NPC. Compre 1 Poção de PV (Tutorial) com a Jena logo à direita e volte até Robby.",
            "dialog_offer_ptbr": [
                "Você sabe que precisa de poções para sobreviver contra monstros de verdade, certo?",
                "Vá até a Jena sob a árvore à direita e compre 1 Poção de PV (Tutorial) por 50 Zed!",
            ],
            "dialog_progress_ptbr": [
                "Clique duas vezes na Jena para abrir a loja e compre 1 Poção de PV (Tutorial)!",
            ],
            "dialog_complete_ptbr": [
                "Ótimo! Comprar e vender itens nas lojas vai te ajudar muito em toda a aventura.",
                "Fique com estas 10 Poções Verdes (P) como recompensa!",
            ],
            "objective": {
                "type": "collect_item",
                "item_id": 4413,
                "target_name_ptbr": "Poção de PV (Tutorial)",
                "required_count": 1,
            },
            "rewards": {
                "zed": 100,
                "exp": 25,
                "items": [
                    {"item_id": 382, "amount": 10, "name_ptbr": "Poção Verde (P)"},
                ],
            },
        },
        {
            "quest_id": 3021,
            "name_en": "Yellow Puma Hunt",
            "name_ptbr": "Caça ao Puma Amarelo",
            "map_id": 302,
            "giver_npc_id": 18,
            "turnin_npc_id": 18,
            "summary_ptbr": "Aru quer ver você enfrentar monstros reais. Derrote 3 Pumas Amarelos no Campo de Treinamento II e volte até ela.",
            "dialog_offer_ptbr": [
                "Espantalhos não revidam, mas os Pumas Amarelos lá embaixo já são adversários reais!",
                "Derrote 3 Pumas Amarelos no Campo de Treinamento II — fique de olho nos drops e nas cartas do Livro de Monstros!",
            ],
            "dialog_progress_ptbr": [
                "Os Pumas Amarelos ficam no centro do Campo de Treinamento II. Derrote 3 deles e volte!",
            ],
            "dialog_complete_ptbr": [
                "Incrível! Você já está pronto para cruzar o portal e conhecer a Vila de Elgale!",
            ],
            "objective": {
                "type": "kill_mob",
                "mob_id": 21,
                "target_name_ptbr": "Puma Amarelo",
                "required_count": 3,
            },
            "rewards": {
                "zed": 350,
                "exp": 40,
                "items": [
                    {"item_id": 380, "amount": 5, "name_ptbr": "Poção de PV (P)"},
                    {"item_id": 432, "amount": 3, "name_ptbr": "Pergaminho da Cidade"},
                ],
            },
        },
        {
            "quest_id": 8,
            "name_en": "Pickaxe Usage Instructions",
            "name_ptbr": "Instruções da Picareta",
            "map_id": 303,
            "giver_npc_id": 13,
            "turnin_npc_id": 537,
            "summary_ptbr": "Draff, na Vila de Elgale, pede que você procure Dozer próximo à entrada da Mina de Elgale para aprender a minerar.",
            "dialog_offer_ptbr": [
                "Você parece saber usar bem sua arma, mas sabe usar uma picareta?",
                "Desça até a entrada da Mina de Elgale e fale com o Dozer para aprender a coletar minérios!",
            ],
            "dialog_progress_ptbr": [
                "Dozer está próximo à entrada da Mina na parte inferior direita da Vila de Elgale.",
            ],
            "dialog_complete_ptbr": [
                "O Draff te mandou aqui? Seja bem-vindo! Minerar é ótimo para forjar equipamentos.",
            ],
            "objective": {
                "type": "talk",
                "npc_id": 537,
                "required_count": 1,
            },
            "rewards": {
                "zed": 250,
                "exp": 30,
                "items": [],
            },
        },
        {
            "quest_id": 9,
            "name_en": "Mining Guide II",
            "name_ptbr": "Guia de Mineração II",
            "map_id": 303,
            "giver_npc_id": 537,
            "turnin_npc_id": 537,
            "summary_ptbr": "Compre uma Picareta com Dozer e prepare-se para coletar minérios na Mina de Elgale.",
            "dialog_offer_ptbr": [
                "Para minerar na Mina de Elgale, primeiro compre uma Picareta na minha loja por 100 Zed!",
            ],
            "dialog_progress_ptbr": [
                "Abra minha loja clicando duas vezes em mim e compre uma Picareta!",
            ],
            "dialog_complete_ptbr": [
                "Perfeito! Agora você já tem o equipamento essencial de todo bom minerador.",
            ],
            "objective": {
                "type": "collect_item",
                "item_id": 436,
                "target_name_ptbr": "Picareta",
                "required_count": 1,
            },
            "rewards": {
                "zed": 300,
                "exp": 35,
                "items": [
                    {"item_id": 380, "amount": 5, "name_ptbr": "Poção de PV (P)"},
                ],
            },
        },
    ]

    return {
        "schema_note": (
            "Post-tutorial Elgale NPCs, field mobs, authentic PT-BR dialogues, quests, and anti-P2W NPC shops "
            "for Map 302 (Campo de Treinamento II) and Map 303 (Vila de Elgale). "
            "Non-destructive companion to npcs_tutorial.json."
        ),
        "maps": [302, 303],
        "npcs": npcs_out,
        "mobs_catalog": mobs_catalog,
        "shops": shops_out,
        "quests": quests_out,
    }


def main() -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)

    with (WK3R_DATA_DIR / "basenpcstatdata.dat.json").open(encoding="utf-8") as f:
        npc_list = json.load(f)
    npc_lookup = {entry["ID"]: entry for entry in npc_list}

    with (WK3R_DATA_DIR / "baseitemdata.dat.json").open(encoding="utf-8") as f:
        item_list = json.load(f)
    item_lookup = {entry["ItemID"]: entry for entry in item_list}

    map_names = load_map_names()

    # Preserve tutorial outputs 100% identically
    map_300 = parse_map(300, map_names, npc_lookup)
    map_301 = parse_map(301, map_names, npc_lookup)
    npcs_tutorial = build_npcs_tutorial(npc_lookup, item_lookup)
    starter_items = build_starter_items(item_lookup)
    tutorial_steps = build_tutorial_steps()

    # Extract post-tutorial pixel-art assets & build Map 302, Map 303, npcs_elgale
    asset_info = extract_elgale_visual_assets()
    map_302 = build_map_302(map_names, npc_lookup, asset_info["m302_sizes"])
    map_303 = build_map_303(map_names, npc_lookup, asset_info["m303_sizes"])
    npcs_elgale = build_npcs_elgale(npc_lookup, item_lookup, asset_info)

    outputs = {
        "map_300.json": map_300,
        "map_301.json": map_301,
        "map_302.json": map_302,
        "map_303.json": map_303,
        "npcs_tutorial.json": npcs_tutorial,
        "npcs_elgale.json": npcs_elgale,
        "starter_items.json": starter_items,
        "tutorial_steps.json": tutorial_steps,
    }

    for filename, payload in outputs.items():
        out_path = OUT_DIR / filename
        write_json(out_path, payload)
        print(f"[ok] {out_path} ({out_path.stat().st_size} bytes)")

    print(
        f"Summary: map_300(fh={len(map_300['footholds'])}, portals={len(map_300['portals'])}, tiles={len(map_300['tiles'])}); "
        f"map_301(fh={len(map_301['footholds'])}, spawns={len(map_301['spawns'])}, portals={len(map_301['portals'])}, tiles={len(map_301['tiles'])}); "
        f"map_302(fh={len(map_302['footholds'])}, spawns={len(map_302['spawns'])}, portals={len(map_302['portals'])}, tiles={len(map_302['tiles'])}, anims={len(map_302['animations'])}); "
        f"map_303(fh={len(map_303['footholds'])}, spawns={len(map_303['spawns'])}, portals={len(map_303['portals'])}, tiles={len(map_303['tiles'])+len(map_303['tiles2'])}, anims={len(map_303['animations'])+len(map_303['animations2'])}); "
        f"npcs_elgale(npcs={len(npcs_elgale['npcs'])}, shops={len(npcs_elgale['shops'])}, quests={len(npcs_elgale['quests'])}); "
        f"classes={len(starter_items['classes'])}, items={len(starter_items['items'])}; "
        f"tutorial_steps={tutorial_steps['total_steps']}"
    )


if __name__ == "__main__":
    main()

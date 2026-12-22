#!/usr/bin/env python3
"""Export Wonder King Paprika pixel-art catalog assets into Godot 4 format.

Reads the canonical Paprika tutorial catalog manifest
(`shared/data/paprika_tutorial_manifest.json`) and its 1:1 pixel-identical
source files imported into the 3 published Paprika libraries:
  - 3lk3649nm9 ("Wonder King — Itens" v5)
  - 69zeroxvou ("Wonder King — Telas" v9, incl. UI Kit — Login)
  - 6a2rq3egab ("Wonder King — Tutorial Elgaill" v1)

Optionally, if `--paprika-exports-dir` is passed (pointing to a directory
populated by Paprika MCP `export_sprite(format="sheet", json="godot", scale=1)`),
any matching exported `<name>-sheet.png` and `<name>.tres` are ingested directly
and their `ext_resource` paths rewritten cleanly to `res://assets/<subdir>/<name>.png`.
Otherwise, horizontal scale=1 sprite sheets and Godot 4 `SpriteFrames` (`format=3`)
`.tres` resources are built deterministically with 1:1 pixel fidelity directly from
the Paprika catalog frames, matching Paprika's `export_sprite(json="godot", scale=1)`
layout.

Also exports full uncropped 1024x1024 `mappic_<id>.png` atlases into
`maps/elgaill/mappic/` so `TutorialWorld.tscn` can address exact UV rectangles
from `map_300.json` and `map_301.json` without trim-offset drift.

Outputs:
  - `wonder-world/client/assets/<subdir>/*.png`
  - `wonder-world/client/assets/<subdir>/*.tres`
  - `wonder-world/client/assets/manifest.json`
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shutil
import sys
from pathlib import Path
from typing import Any

from PIL import Image

GAME_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("WK_RESEARCH_ROOT", str(GAME_ROOT.parent / "wonder-king")))
PAPRIKA_MANIFEST = REPO_ROOT / "shared" / "data" / "paprika_tutorial_manifest.json"
PAPRIKA_LOGIN_KIT_DIR = (
    Path.home()
    / ".local/share/org.paprikaspice.desktop/import/wk_catalog/telas/00_login/kit"
)
RENDER_2010 = REPO_ROOT / "render" / "extracted-2010"
ASSETS_ROOT = GAME_ROOT / "client" / "assets"

LIB_ITEMS = "3lk3649nm9"
LIB_TELAS = "69zeroxvou"
LIB_TUTORIAL = "6a2rq3egab"

# Maps each manifest section -> (target subdir under client/assets, paprika_library_id)
SECTION_MAP: dict[tuple[str, str | None], tuple[str, str]] = {
    ("starterItems", None): ("items", LIB_ITEMS),
    ("telas", "login"): ("ui/login", LIB_TELAS),
    ("telas", "canal"): ("ui/channel", LIB_TELAS),
    ("telas", "selecao"): ("ui/charselect", LIB_TELAS),
    ("telas", "criacao"): ("ui/charcreate", LIB_TELAS),
    ("telas", "loading"): ("ui/loading", LIB_TELAS),
    ("telas", "hud"): ("ui/hud", LIB_TELAS),
    ("tutorial", "player"): ("player", LIB_TUTORIAL),
    ("tutorial", "npcs"): ("npcs", LIB_TUTORIAL),
    ("tutorial", "map_tiles"): ("maps/elgaill", LIB_TUTORIAL),
}

# Exact 11 mappic source files used by Maps 300 & 301 (matching scripts/prepare_tutorial_pixelart.py)
MAPPIC_SOURCES: list[tuple[int, str, str]] = [
    (8, "mappic_8_ARGB1555.png", "fx_elgaill_signs_wisps"),
    (15, "mappic_15_ARGB1555.png", "tiles_elgaill_flora_vines"),
    (17, "mappic_17_ARGB1555.png", "tiles_elgaill_ground_statue"),
    (26, "mappic_26_ARGB1555.png", "tiles_elgaill_training_camp"),
    (49, "mappic_49_ARGB1555.png", "fx_sunbeam_1"),
    (50, "mappic_50_ARGB1555.png", "fx_sunbeam_2"),
    (200, "mappic_200_1b_DXT1.png", "fx_forest_sparkles_houses"),
    (234, "mappic_234_1b_DXT1.png", "bg_elgaill_forest_mid"),
    (235, "mappic_235_8b_DXT5.png", "tiles_elgaill_canopy_props"),
    (236, "mappic_236_1b_DXT1.png", "bg_elgaill_forest_far"),
    (238, "mappic_238_1b_DXT1.png", "tiles_elgaill_cliffs_tree"),
]

# Animation definitions for every multi-frame sprite.
# Always includes "default" covering all frames (compatible with Paprika's default export)
# plus semantic named animations for convenient playback in Godot 4.
ANIMATION_SPECS: dict[str, list[dict[str, Any]]] = {
    "channel_tab_f1_windus": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_tab_f2_kadopan": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_tab_f3_soon": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_tab_f4_soon": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_slot_states": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_status_pills": [
        {"name": "default", "frames": [0, 1, 2], "loop": False, "speed": 1.0},
        {"name": "busy", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "excellent", "frames": [2], "loop": False, "speed": 1.0},
    ],
    "channel_badge_new": [
        {"name": "default", "frames": [0, 1, 2], "loop": True, "speed": 6.0},
    ],
    "charcreate_gender_male": [
        {"name": "default", "frames": [0, 1, 2, 3], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "pressed", "frames": [2], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [3], "loop": False, "speed": 1.0},
    ],
    "charcreate_gender_female": [
        {"name": "default", "frames": [0, 1, 2, 3], "loop": False, "speed": 1.0},
        {"name": "normal", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "hover", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "pressed", "frames": [2], "loop": False, "speed": 1.0},
        {"name": "selected", "frames": [3], "loop": False, "speed": 1.0},
    ],
    "loading_ship_anim": [
        {"name": "default", "frames": [0, 1], "loop": True, "speed": 4.0},
    ],
    "hud_quest_markers": [
        {"name": "default", "frames": [0, 1], "loop": False, "speed": 1.0},
        {"name": "question", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "turnin", "frames": [0], "loop": False, "speed": 1.0},
        {"name": "exclamation", "frames": [1], "loop": False, "speed": 1.0},
        {"name": "available", "frames": [1], "loop": False, "speed": 1.0},
    ],
    "player_body_walk": [
        {"name": "default", "frames": [0, 1, 2, 3, 4], "loop": True, "speed": 8.0},
        {"name": "idle", "frames": [0], "loop": True, "speed": 4.0},
        {"name": "walk", "frames": [1, 2, 3, 4], "loop": True, "speed": 8.0},
    ],
    "player_body_stance": [
        {"name": "default", "frames": [0, 1, 2], "loop": True, "speed": 6.0},
        {"name": "stance", "frames": [0, 1, 2], "loop": True, "speed": 6.0},
    ],
    "player_body_run": [
        {"name": "default", "frames": [0, 1, 2, 3, 4, 5], "loop": True, "speed": 12.0},
        {"name": "run", "frames": [0, 1, 2, 3, 4, 5], "loop": True, "speed": 12.0},
    ],
    "player_body_jump": [
        {"name": "default", "frames": [0, 1, 2, 3, 4], "loop": False, "speed": 10.0},
        {"name": "jump", "frames": [0, 1, 2, 3, 4], "loop": False, "speed": 10.0},
    ],
    "player_body_crouch": [
        {"name": "default", "frames": [0, 1, 2, 3, 4], "loop": False, "speed": 8.0},
        {"name": "crouch", "frames": [0, 1, 2, 3, 4], "loop": False, "speed": 8.0},
    ],
    "npc_mooke_idle": [
        {"name": "default", "frames": [0, 1], "loop": True, "speed": 3.0},
        {"name": "idle", "frames": [0, 1], "loop": True, "speed": 3.0},
    ],
    "npc_mooke_yell": [
        {"name": "default", "frames": [0, 1], "loop": True, "speed": 5.0},
        {"name": "yell", "frames": [0, 1], "loop": True, "speed": 5.0},
    ],
    "npc_eddie_idle": [
        {"name": "default", "frames": [0, 1, 2, 3], "loop": True, "speed": 4.0},
        {"name": "idle", "frames": [0, 1, 2, 3], "loop": True, "speed": 4.0},
    ],
    "mob_scarecrow_anim": [
        {"name": "default", "frames": [0, 1, 2, 3], "loop": True, "speed": 6.0},
        {"name": "idle", "frames": [0], "loop": True, "speed": 2.0},
        {"name": "hit", "frames": [1, 2, 3], "loop": False, "speed": 10.0},
    ],
    "anim_portal_waterfall": [
        {"name": "default", "frames": [0, 1, 2], "loop": True, "speed": 6.0},
    ],
    "anim_portal_glow_orbs": [
        {"name": "default", "frames": [0, 1, 2, 3], "loop": True, "speed": 6.0},
    ],
}

# Required deliverable paths from the project specification (used for self-check)
REQUIRED_PATHS: list[str] = [
    # ui/login
    "ui/login/login_screen_us2010.png",
    "ui/login/login_panel_us2010.png",
    "ui/login/login_screen_kr2007.png",
    # ui/login/kit (Wonder King Login UI Kit — Telas v9)
    "ui/login/kit/login_bg_clean_1024x768.png",
    "ui/login/kit/login_logo_wk.png",
    "ui/login/kit/login_panel_frame.png",
    "ui/login/kit/login_label_pill.png",
    "ui/login/kit/login_input_pill.png",
    "ui/login/kit/login_input_pill_normal.png",
    "ui/login/kit/login_input_pill_focused.png",
    "ui/login/kit/login_input_pill_sheet.png",
    "ui/login/kit/login_input_pill.tres",
    "ui/login/kit/login_checkbox_unchecked.png",
    "ui/login/kit/login_checkbox_checked.png",
    "ui/login/kit/login_checkbox_sheet.png",
    "ui/login/kit/login_checkbox.tres",
    "ui/login/kit/login_btn_ok_normal.png",
    "ui/login/kit/login_btn_ok_hover.png",
    "ui/login/kit/login_btn_ok_pressed.png",
    "ui/login/kit/login_btn_ok_sheet.png",
    "ui/login/kit/login_btn_ok.tres",
    "ui/login/kit/login_btn_yellow_normal.png",
    "ui/login/kit/login_btn_yellow_hover.png",
    "ui/login/kit/login_btn_yellow_pressed.png",
    "ui/login/kit/login_btn_yellow_sheet.png",
    "ui/login/kit/login_btn_yellow.tres",
    "ui/login/kit/login_popup_dialog.png",
    "ui/login/kit/login_btn_close_normal.png",
    "ui/login/kit/login_btn_close_hover.png",
    "ui/login/kit/login_btn_close_pressed.png",
    "ui/login/kit/login_btn_close_sheet.png",
    "ui/login/kit/login_btn_close.tres",
    # ui/channel
    "ui/channel/channel_screen_us2010.png",
    "ui/channel/channel_base_us2009.png",
    "ui/channel/channel_bg_clean_800x600.png",
    "ui/channel/channel_tab_f1_windus.tres",
    "ui/channel/channel_tab_f2_kadopan.tres",
    "ui/channel/channel_tab_f3_soon.tres",
    "ui/channel/channel_tab_f4_soon.tres",
    "ui/channel/channel_slot_states.tres",
    "ui/channel/channel_status_pills.tres",
    "ui/channel/channel_badge_new.tres",
    # ui/charselect
    "ui/charselect/charselect_screen_us2010.png",
    "ui/charselect/charselect_title_create.png",
    # ui/charcreate
    "ui/charcreate/charcreate_screen_us2010.png",
    "ui/charcreate/class_card_swordsman.png",
    "ui/charcreate/class_card_mage.png",
    "ui/charcreate/class_card_thief.png",
    "ui/charcreate/class_card_scout.png",
    "ui/charcreate/portrait_swordsman_m.png",
    "ui/charcreate/portrait_swordsman_f.png",
    "ui/charcreate/portrait_mage_m.png",
    "ui/charcreate/portrait_mage_f.png",
    "ui/charcreate/portrait_thief_m.png",
    "ui/charcreate/portrait_thief_f.png",
    "ui/charcreate/portrait_scout_m.png",
    "ui/charcreate/portrait_scout_f.png",
    "ui/charcreate/charcreate_gender_male.tres",
    "ui/charcreate/charcreate_gender_female.tres",
    # ui/loading
    "ui/loading/loading_elgaill_map.png",
    "ui/loading/loading_splash_controls.png",
    "ui/loading/loading_splash_welcome.png",
    "ui/loading/loading_dialog_overlay.png",
    "ui/loading/loading_ship_anim.tres",
    # ui/hud
    "ui/hud/hud_bottom_bar_800.png",
    "ui/hud/hud_bottom_bar_1024.png",
    "ui/hud/hud_status_lv_hp_mp.png",
    "ui/hud/hud_exp_hp_mp_zed_box.png",
    "ui/hud/hud_menu_icons_bar.png",
    "ui/hud/hud_area_elgaill.png",
    "ui/hud/hud_prompt_click.png",
    "ui/hud/ui_quest_available_list.png",
    "ui/hud/ui_quest_detail_dialog.png",
    "ui/hud/ui_quest_complete_banner.png",
    "ui/hud/hud_quest_markers.tres",
    # player
    "player/player_body_walk.tres",
    "player/player_body_stance.tres",
    "player/player_body_run.tres",
    "player/player_body_jump.tres",
    "player/player_body_crouch.tres",
    "player/player_body_sheet_1.png",
    "player/wear_starter_clothes.png",
    "player/wear_starter_hair_a.png",
    "player/wear_starter_hair_b.png",
    "player/wear_starter_faces.png",
    # npcs
    "npcs/npc_mooke_idle.tres",
    "npcs/npc_mooke_yell.tres",
    "npcs/npc_eddie_idle.tres",
    "npcs/mob_scarecrow_anim.tres",
    "npcs/npc_mooke_portrait.png",
    "npcs/npc_eddie_portrait.png",
    # maps/elgaill
    "maps/elgaill/bg_elgaill_forest_far.png",
    "maps/elgaill/bg_elgaill_forest_mid.png",
    "maps/elgaill/tiles_elgaill_ground_statue.png",
    "maps/elgaill/tiles_elgaill_cliffs_tree.png",
    "maps/elgaill/tiles_elgaill_flora_vines.png",
    "maps/elgaill/tiles_elgaill_canopy_props.png",
    "maps/elgaill/tiles_elgaill_training_camp.png",
    "maps/elgaill/prop_sign_down_alt.png",
    "maps/elgaill/prop_portal_arch.png",
    "maps/elgaill/prop_portal_ring_purple.png",
    "maps/elgaill/prop_portal_ring_cyan.png",
    "maps/elgaill/prop_training_tent.png",
    "maps/elgaill/prop_training_banner.png",
    "maps/elgaill/fx_sunbeam_1.png",
    "maps/elgaill/fx_sunbeam_2.png",
    "maps/elgaill/fx_elgaill_signs_wisps.png",
    "maps/elgaill/fx_forest_sparkles_houses.png",
    "maps/elgaill/anim_portal_waterfall.tres",
    "maps/elgaill/anim_portal_glow_orbs.tres",
    # items
    "items/starter_tshirt_grey.png",
    "items/starter_tshirt_white.png",
    "items/starter_tshirt_yellow.png",
    "items/starter_cotton_shorts.png",
    "items/starter_cotton_shorts_blue.png",
    "items/starter_leather_slippers.png",
    "items/starter_wooden_club.png",
    "items/starter_shabby_staff.png",
    "items/starter_rusty_dagger.png",
    "items/starter_shabby_bow.png",
]


def format_godot_sprite_frames(
    res_sheet_path: str,
    frame_w: int,
    frame_h: int,
    frame_count: int,
    animations: list[dict[str, Any]],
) -> str:
    """Generate a valid Godot 4 SpriteFrames (.tres, format=3) resource."""
    load_steps = frame_count + 2  # 1 ext_resource + N AtlasTexture sub_resources + 1 resource
    lines: list[str] = [
        f'[gd_resource type="SpriteFrames" load_steps={load_steps} format=3]',
        "",
        f'[ext_resource type="Texture2D" path="{res_sheet_path}" id="1_sheet"]',
        "",
    ]

    for idx in range(frame_count):
        sub_id = f"AtlasTexture_{idx + 1}"
        x = idx * frame_w
        lines.extend(
            [
                f'[sub_resource type="AtlasTexture" id="{sub_id}"]',
                'atlas = ExtResource("1_sheet")',
                f"region = Rect2({x}, 0, {frame_w}, {frame_h})",
                "",
            ]
        )

    lines.append("[resource]")
    anim_blocks: list[str] = []
    for anim in animations:
        frame_entries = []
        for f_idx in anim["frames"]:
            frame_entries.append(
                '{\n"duration": 1.0,\n'
                f'"texture": SubResource("AtlasTexture_{f_idx + 1}")\n'
                "}"
            )
        loop_str = "true" if anim.get("loop", True) else "false"
        speed_val = float(anim.get("speed", 10.0))
        block = (
            "{\n"
            f'"frames": [{", ".join(frame_entries)}],\n'
            f'"loop": {loop_str},\n'
            f'"name": &"{anim["name"]}",\n'
            f'"speed": {speed_val:.1f}\n'
            "}"
        )
        anim_blocks.append(block)

    lines.append("animations = [" + ", ".join(anim_blocks) + "]")
    lines.append("")
    return "\n".join(lines)


def build_horizontal_sheet(frame_paths: list[Path], out_png: Path) -> tuple[int, int, int, int]:
    """Pack equal-size frames horizontally at scale=1 into a lossless RGBA PNG."""
    images = [Image.open(p).convert("RGBA") for p in frame_paths]
    frame_w = max(im.width for im in images)
    frame_h = max(im.height for im in images)
    sheet_w = frame_w * len(images)
    sheet_h = frame_h

    sheet = Image.new("RGBA", (sheet_w, sheet_h), (0, 0, 0, 0))
    for i, im in enumerate(images):
        ox = i * frame_w + (frame_w - im.width) // 2
        oy = frame_h - im.height
        sheet.paste(im, (ox, oy))

    out_png.parent.mkdir(parents=True, exist_ok=True)
    sheet.save(out_png, "PNG")
    return frame_w, frame_h, sheet_w, sheet_h


def ingest_paprika_export(
    exports_dir: Path, name: str, subdir: str, out_dir: Path
) -> tuple[Path, Path] | None:
    """If Paprika MCP `export_sprite(format='sheet', json='godot', scale=1)` output exists, ingest & rewrite path."""
    cand_tres = exports_dir / f"{name}.tres"
    cand_png = exports_dir / f"{name}-sheet.png"
    if not cand_png.exists():
        cand_png = exports_dir / f"{name}.png"
    if not (cand_tres.exists() and cand_png.exists()):
        return None

    out_dir.mkdir(parents=True, exist_ok=True)
    dest_png = out_dir / f"{name}.png"
    dest_tres = out_dir / f"{name}.tres"
    shutil.copy2(cand_png, dest_png)

    res_png = f"res://assets/{subdir}/{name}.png"
    tres_text = cand_tres.read_text(encoding="utf-8")
    rewritten = re.sub(
        r'(\[ext_resource\s+type="Texture2D"\s+path=")[^"]+(")',
        rf"\g<1>{res_png}\g<2>",
        tres_text,
    )
    dest_tres.write_text(rewritten, encoding="utf-8")
    return dest_png, dest_tres


def export_mappic_atlases(assets_root: Path) -> tuple[list[dict[str, Any]], dict[str, dict[str, Any]]]:
    """Export full 1024x1024 uncropped mappic PNGs for exact Map 300/301 tile UVs."""
    out_dir = assets_root / "maps" / "elgaill" / "mappic"
    out_dir.mkdir(parents=True, exist_ok=True)

    atlas_entries: list[dict[str, Any]] = []
    trim_meta_by_slug: dict[str, dict[str, Any]] = {}

    for mappic_id, fname, slug in MAPPIC_SOURCES:
        src = RENDER_2010 / fname
        if not src.exists():
            raise FileNotFoundError(f"Missing mappic source: {src}")
        im = Image.open(src).convert("RGBA")
        bbox = im.getbbox() or (0, 0, im.width, im.height)
        dest = out_dir / f"mappic_{mappic_id}.png"
        im.save(dest, "PNG")

        res_path = f"res://assets/maps/elgaill/mappic/mappic_{mappic_id}.png"
        atlas_entries.append(
            {
                "name": f"mappic_{mappic_id}",
                "mappic_id": mappic_id,
                "path": res_path,
                "type": "texture",
                "category": "maps/elgaill/mappic",
                "width": im.width,
                "height": im.height,
                "paprika_alias": slug,
                "paprika_library_id": LIB_TUTORIAL,
                "tags": ["map", "mappic", "atlas", "elgaill", f"mappic_{mappic_id}"],
            }
        )
        trim_offset = [560, 0] if mappic_id == 234 else [bbox[0], bbox[1]]
        trim_meta_by_slug[slug] = {
            "mappic_id": mappic_id,
            "uncropped_atlas": res_path,
            "trim_offset": trim_offset,
        }

    return atlas_entries, trim_meta_by_slug


def export_login_uikit(assets_root: Path) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    """Run/sync the Wonder King Login UI Kit extractor and index all kit assets for manifest.json."""
    scripts_dir = str(REPO_ROOT / "scripts")
    if scripts_dir not in sys.path:
        sys.path.insert(0, scripts_dir)
    import extract_login_uikit  # type: ignore

    godot_kit_dir = assets_root / "ui" / "login" / "kit"
    kit_manifest = extract_login_uikit.run_extraction(
        paprika_kit_dir=PAPRIKA_LOGIN_KIT_DIR,
        godot_kit_dir=godot_kit_dir,
        overview_out=None,
    )

    entries: list[dict[str, Any]] = []
    login_uikit_section: dict[str, Any] = {
        "paprika_library_id": LIB_TELAS,
        "paprika_library_version": "v9",
        "paprika_page_id": "qtkeobfjyh",
        "paprika_group_name": "UI Kit — Login",
        "reference_viewport": kit_manifest["reference_viewport"],
        "source_dat": kit_manifest["source_dat"],
        "components": {},
    }

    for comp in kit_manifest["components"]:
        name = comp["name"]
        base_tags = ["ui", "login", "kit", name]
        comp_meta = {k: v for k, v in comp.items() if k not in ("paprika_src", "paprika_frames")}
        login_uikit_section["components"][name] = comp_meta

        if comp["kind"] == "single":
            entries.append(
                {
                    "name": name,
                    "path": comp["godot_path"],
                    "type": "texture",
                    "category": "ui/login/kit",
                    "width": comp["width"],
                    "height": comp["height"],
                    "paprika_library_id": LIB_TELAS,
                    "tags": base_tags,
                }
            )
        else:
            # Primary alias PNG if present (e.g. login_input_pill.png)
            if "godot_primary" in comp:
                entries.append(
                    {
                        "name": name,
                        "path": comp["godot_primary"],
                        "type": "texture",
                        "category": "ui/login/kit",
                        "width": comp["width"],
                        "height": comp["height"],
                        "paprika_library_id": LIB_TELAS,
                        "tags": base_tags + ["primary"],
                    }
                )
            # Individual state PNGs for Godot TextureButton / StyleBoxTexture
            for sname, spath in comp["godot_states"].items():
                entries.append(
                    {
                        "name": f"{name}_{sname}",
                        "path": spath,
                        "type": "texture",
                        "category": "ui/login/kit",
                        "width": comp["width"],
                        "height": comp["height"],
                        "state": sname,
                        "paprika_library_id": LIB_TELAS,
                        "tags": base_tags + [sname],
                    }
                )
            # Horizontal sheet + SpriteFrames .tres
            entries.append(
                {
                    "name": f"{name}_sheet",
                    "path": comp["godot_sheet"],
                    "type": "spritesheet_texture",
                    "category": "ui/login/kit",
                    "width": comp["sheet_width"],
                    "height": comp["sheet_height"],
                    "frame_width": comp["width"],
                    "frame_height": comp["height"],
                    "frame_count": comp["frame_count"],
                    "sprite_frames_path": comp["godot_tres"],
                    "paprika_library_id": LIB_TELAS,
                    "tags": base_tags + ["spritesheet"],
                }
            )
            entries.append(
                {
                    "name": name,
                    "path": comp["godot_tres"],
                    "type": "sprite_frames",
                    "category": "ui/login/kit",
                    "width": comp["width"],
                    "height": comp["height"],
                    "sheet_width": comp["sheet_width"],
                    "sheet_height": comp["sheet_height"],
                    "frame_count": comp["frame_count"],
                    "sheet_path": comp["godot_sheet"],
                    "animations": ["default"] + list(comp["states"]),
                    "paprika_library_id": LIB_TELAS,
                    "tags": base_tags + ["animated", "sprite_frames"] + list(comp["states"]),
                }
            )

    return entries, login_uikit_section


def export_all(
    manifest_path: Path,
    assets_root: Path,
    paprika_exports_dir: Path | None = None,
) -> dict[str, Any]:
    raw = json.loads(manifest_path.read_text(encoding="utf-8"))
    assets_root.mkdir(parents=True, exist_ok=True)

    mappic_entries, trim_meta_by_slug = export_mappic_atlases(assets_root)
    indexed_assets: list[dict[str, Any]] = []

    def process_items(items: list[dict[str, Any]], subdir: str, lib_id: str) -> None:
        out_dir = assets_root / subdir
        out_dir.mkdir(parents=True, exist_ok=True)

        for entry in items:
            name = entry["name"]
            base_tags = [t for t in subdir.split("/") if t]

            if "frames" in entry:
                frame_paths = [Path(p) for p in entry["frames"]]
                for fp in frame_paths:
                    if not fp.exists():
                        raise FileNotFoundError(f"Missing catalog frame: {fp}")

                dest_png = out_dir / f"{name}.png"
                dest_tres = out_dir / f"{name}.tres"
                res_png = f"res://assets/{subdir}/{name}.png"
                res_tres = f"res://assets/{subdir}/{name}.tres"

                used_paprika_direct = False
                if paprika_exports_dir is not None:
                    ingested = ingest_paprika_export(paprika_exports_dir, name, subdir, out_dir)
                    if ingested is not None:
                        used_paprika_direct = True

                anims = ANIMATION_SPECS.get(
                    name,
                    [
                        {
                            "name": "default",
                            "frames": list(range(len(frame_paths))),
                            "loop": True,
                            "speed": 10.0,
                        }
                    ],
                )

                if used_paprika_direct:
                    sheet_im = Image.open(dest_png)
                    sheet_w, sheet_h = sheet_im.size
                    frame_count = len(frame_paths)
                    frame_w = sheet_w // frame_count
                    frame_h = sheet_h
                else:
                    frame_w, frame_h, sheet_w, sheet_h = build_horizontal_sheet(
                        frame_paths, dest_png
                    )
                    frame_count = len(frame_paths)
                    tres_content = format_godot_sprite_frames(
                        res_sheet_path=res_png,
                        frame_w=frame_w,
                        frame_h=frame_h,
                        frame_count=frame_count,
                        animations=anims,
                    )
                    dest_tres.write_text(tres_content, encoding="utf-8")

                anim_names = [a["name"] for a in anims]
                indexed_assets.append(
                    {
                        "name": f"{name}_sheet",
                        "path": res_png,
                        "type": "spritesheet_texture",
                        "category": subdir,
                        "width": sheet_w,
                        "height": sheet_h,
                        "frame_width": frame_w,
                        "frame_height": frame_h,
                        "frame_count": frame_count,
                        "sprite_frames_path": res_tres,
                        "paprika_library_id": lib_id,
                        "tags": base_tags + ["spritesheet", name],
                    }
                )
                indexed_assets.append(
                    {
                        "name": name,
                        "path": res_tres,
                        "type": "sprite_frames",
                        "category": subdir,
                        "width": frame_w,
                        "height": frame_h,
                        "sheet_width": sheet_w,
                        "sheet_height": sheet_h,
                        "frame_count": frame_count,
                        "sheet_path": res_png,
                        "animations": anim_names,
                        "paprika_library_id": lib_id,
                        "tags": base_tags + ["animated", "sprite_frames", name] + anim_names,
                    }
                )
            else:
                src_path = Path(entry["path"])
                if not src_path.exists():
                    raise FileNotFoundError(f"Missing catalog PNG: {src_path}")
                dest_png = out_dir / f"{name}.png"
                shutil.copy2(src_path, dest_png)
                im = Image.open(dest_png)
                w, h = im.size
                res_png = f"res://assets/{subdir}/{name}.png"

                rec: dict[str, Any] = {
                    "name": name,
                    "path": res_png,
                    "type": "texture",
                    "category": subdir,
                    "width": w,
                    "height": h,
                    "paprika_library_id": lib_id,
                    "tags": base_tags + [name],
                }
                if "itemId" in entry:
                    rec["item_id"] = entry["itemId"]
                    rec["label"] = entry["label"]
                    rec["tags"].append(f"item_{entry['itemId']}")
                if name in trim_meta_by_slug:
                    rec.update(trim_meta_by_slug[name])
                indexed_assets.append(rec)

    process_items(raw["starterItems"], *SECTION_MAP[("starterItems", None)])
    for subkey, items in raw["telas"].items():
        subdir, lib_id = SECTION_MAP[("telas", subkey)]
        process_items(items, subdir, lib_id)
    for subkey, items in raw["tutorial"].items():
        subdir, lib_id = SECTION_MAP[("tutorial", subkey)]
        process_items(items, subdir, lib_id)

    indexed_assets.extend(mappic_entries)
    login_kit_entries, login_uikit_section = export_login_uikit(assets_root)
    indexed_assets.extend(login_kit_entries)

    # Sort deterministically by path
    indexed_assets.sort(key=lambda a: a["path"])

    by_path = {a["path"]: a for a in indexed_assets}
    mappic_map = {str(m["mappic_id"]): m["path"] for m in mappic_entries}

    manifest_out = {
        "version": 2,
        "source": "paprika_wk_catalog",
        "paprika_libraries": {
            "items": {"id": LIB_ITEMS, "version": "v5"},
            "telas": {"id": LIB_TELAS, "version": "v9"},
            "tutorial_elgaill": {"id": LIB_TUTORIAL, "version": "v1"},
        },
        "summary": {
            "total_entries": len(indexed_assets),
            "textures": sum(1 for a in indexed_assets if a["type"] == "texture"),
            "spritesheets": sum(1 for a in indexed_assets if a["type"] == "spritesheet_texture"),
            "sprite_frames": sum(1 for a in indexed_assets if a["type"] == "sprite_frames"),
            "mappic_atlases": len(mappic_entries),
            "login_uikit_components": len(login_uikit_section["components"]),
        },
        "mappic_atlases": mappic_map,
        "login_uikit": login_uikit_section,
        "assets": indexed_assets,
        "by_path": by_path,
    }

    out_manifest = assets_root / "manifest.json"
    out_manifest.write_text(
        json.dumps(manifest_out, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    return manifest_out


def verify_exports(assets_root: Path, manifest: dict[str, Any]) -> list[str]:
    """Validate every manifest entry, required path, and .tres ext_resource/Rect2."""
    errors: list[str] = []

    # 1. Verify required deliverable paths exist
    for rel in REQUIRED_PATHS:
        p = assets_root / rel
        if not p.exists() or p.stat().st_size == 0:
            errors.append(f"Missing required deliverable: {rel}")

    # 2. Verify every manifest entry exists on disk and dimensions match
    for entry in manifest["assets"]:
        res_path: str = entry["path"]
        if not res_path.startswith("res://assets/"):
            errors.append(f"Invalid res:// prefix: {res_path}")
            continue
        disk_path = assets_root / res_path.removeprefix("res://assets/")
        if not disk_path.exists() or disk_path.stat().st_size == 0:
            errors.append(f"Manifest path missing on disk: {res_path}")
            continue
        if disk_path.suffix == ".png":
            w, h = Image.open(disk_path).size
            if (w, h) != (entry["width"], entry["height"]):
                errors.append(
                    f"Dimension mismatch for {res_path}: disk={w}x{h} vs manifest={entry['width']}x{entry['height']}"
                )

    # 3. Verify every .tres file on disk references a valid res://assets/... PNG & in-bounds Rect2
    ext_re = re.compile(r'^\[ext_resource\s+type="Texture2D"\s+path="(res://assets/[^"]+)"\s+id="([^"]+)"\]', re.M)
    rect_re = re.compile(r"region = Rect2\((\d+),\s*(\d+),\s*(\d+),\s*(\d+)\)")
    steps_re = re.compile(r'^\[gd_resource type="SpriteFrames" load_steps=(\d+) format=3\]', re.M)

    tres_files = sorted(assets_root.rglob("*.tres"))
    for tf in tres_files:
        text = tf.read_text(encoding="utf-8")
        m_ext = ext_re.search(text)
        if not m_ext:
            errors.append(f"{tf}: missing valid res://assets/ Texture2D ext_resource")
            continue
        tex_res = m_ext.group(1)
        tex_disk = assets_root / tex_res.removeprefix("res://assets/")
        if not tex_disk.exists():
            errors.append(f"{tf}: referenced PNG does not exist: {tex_res}")
            continue
        tw, th = Image.open(tex_disk).size
        rects = rect_re.findall(text)
        if not rects:
            errors.append(f"{tf}: no AtlasTexture regions found")
        for rx, ry, rw, rh in rects:
            x, y, w, h = int(rx), int(ry), int(rw), int(rh)
            if x < 0 or y < 0 or x + w > tw or y + h > th:
                errors.append(
                    f"{tf}: Rect2({x},{y},{w},{h}) out of bounds for {tex_res} ({tw}x{th})"
                )
        m_steps = steps_re.search(text)
        expected_steps = len(rects) + 2
        if not m_steps or int(m_steps.group(1)) != expected_steps:
            errors.append(
                f"{tf}: load_steps mismatch (got {m_steps.group(1) if m_steps else None}, expected {expected_steps})"
            )

    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description="Export Paprika pixel-art assets to Godot 4.")
    parser.add_argument(
        "--manifest",
        type=Path,
        default=PAPRIKA_MANIFEST,
        help="Path to shared/data/paprika_tutorial_manifest.json",
    )
    parser.add_argument(
        "--out",
        type=Path,
        default=ASSETS_ROOT,
        help="Output assets directory (wonder-world/client/assets)",
    )
    parser.add_argument(
        "--paprika-exports-dir",
        type=Path,
        default=None,
        help="Optional directory containing Paprika export_sprite(json='godot', scale=1) outputs",
    )
    args = parser.parse_args()

    manifest = export_all(
        manifest_path=args.manifest,
        assets_root=args.out,
        paprika_exports_dir=args.paprika_exports_dir,
    )
    errors = verify_exports(args.out, manifest)
    s = manifest["summary"]
    print(
        f"Exported {s['total_entries']} entries "
        f"({s['textures']} textures, {s['spritesheets']} sheets, "
        f"{s['sprite_frames']} SpriteFrames .tres, {s['mappic_atlases']} full mappic atlases) "
        f"-> {args.out}"
    )
    if errors:
        print(f"VERIFICATION FAILED ({len(errors)} errors):", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1
    print("Verification PASSED: all required deliverables, PNGs, .tres ext_resources, and Rect2 regions valid.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

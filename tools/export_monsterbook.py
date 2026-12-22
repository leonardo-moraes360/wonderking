#!/usr/bin/env python3
"""Export Wonder King Monster Book (Livro de Monstros / Bestiário) catalog & 2x HD UI assets.

Strictly anti-P2W / anti-idle:
  - Excludes all 6 legacy Cash Boss Cards (4506-4508, 4833-4835 / cashcardpic_*).
  - Excludes the legacy "Cash" tab from the MonsterBook UI.
  - Zero baked English text in UI widgets (all labels rendered cleanly in PT-BR by Godot).

Sources:
  - render/media/containers/monsterbook_us_13cards_b0566fc6.json (CollectionClientData.ccb)
  - render/extracted-2010/subdirs/MonsterBook/cardpic_*.png (ARGB1555 decoded card atlases)
  - render/extracted-2010/subdirs/MonsterBook/monsterbook_UI_01..02_ARGB1555.png
  - shared/data/npcs.json (authoritative mob stats)
  - arquivos/clients/wk-us-2010-01/value/npcdataSum.dat + render/extracted-2010/npcpic_*.png

Outputs:
  - wonder-world/shared/data/monsterbook_catalog.json
  - wonder-world/client/assets/ui/monsterbook/*.png
  - wonder-world/client/assets/ui/monsterbook/cards/*.png
  - ~/.local/share/org.paprikaspice.desktop/import/wk_catalog/telas/10_monsterbook/kit/
    (Paprika staging kit for workspace 69zeroxvou, page "10 · Livro de Monstros")
"""

from __future__ import annotations

import json
import math
import os
import shutil
import struct
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw, ImageFilter

GAME_ROOT = Path(__file__).resolve().parents[1]
REPO_ROOT = Path(os.environ.get("WK_RESEARCH_ROOT", str(GAME_ROOT.parent / "wonder-king")))
SHARED_DATA_ROOT = REPO_ROOT / "shared" / "data"
WW_SHARED_DATA = GAME_ROOT / "shared" / "data"
RENDER_2010 = REPO_ROOT / "render" / "extracted-2010"
MB_RENDER_DIR = RENDER_2010 / "subdirs" / "MonsterBook"
CCB_US_JSON = REPO_ROOT / "render" / "media" / "containers" / "monsterbook_us_13cards_b0566fc6.json"
NPCDATA_SUM = REPO_ROOT / "arquivos" / "clients" / "wk-us-2010-01" / "value" / "npcdataSum.dat"

OUT_ASSETS_DIR = GAME_ROOT / "client" / "assets" / "ui" / "monsterbook"
OUT_CARDS_DIR = OUT_ASSETS_DIR / "cards"
OUT_CATALOG_JSON = WW_SHARED_DATA / "monsterbook_catalog.json"

PAPRIKA_STAGE_DIR = (
    Path.home()
    / ".local/share/org.paprikaspice.desktop/import/wk_catalog/telas/10_monsterbook/kit"
)

# Banned legacy Cash Boss Cards (anti-P2W guard).
BANNED_CASH_CARD_IDS = {4506, 4507, 4508, 4833, 4834, 4835}

# Canonical bestiary entries ordered by progression (Elgale Tutorial -> Elgale Fields -> Classic World).
# All 7 classic non-cash .ccb card sets + 7 early Elgale / Farm monsters = 14 monsters.
BESTIARY_SPECS: list[dict[str, Any]] = [
    {
        "mob_id": 20,
        "name_ptbr": "Espantalho",
        "name_en": "Scarecrow",
        "region_ptbr": "Elgale",
        "maps": [301],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 10,
        "cardpic": None,
        "card_bg_palette": ((118, 178, 92), (62, 114, 58), (235, 206, 132)),
        "lore_ptbr": (
            "Boneco de palha erguido no quintal da Casa de Mooke para testar "
            "novos aventureiros. Embora não contra-ataque, sua estrutura firme "
            "marca o primeiro passo de todo herói em Elgale."
        ),
    },
    {
        "mob_id": 21,
        "name_ptbr": "Puma Amarelo",
        "name_en": "Yellow Puma",
        "region_ptbr": "Elgale",
        "maps": [302, 304, 305, 306, 308, 309],
        "card_item_ids": [4480, 4481, 4482],
        "transform_skill_id": 40,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_1_ARGB1555.png",
        "lore_ptbr": (
            "Na verdade, é o monstro mais fraco além dos Espantalhos. É a criatura "
            "mais observada nos campos ao redor da Vila de Elgale, saltitando em "
            "bandos animados pela grama."
        ),
    },
    {
        "mob_id": 74,
        "name_ptbr": "Puma Folha",
        "name_en": "Leaf Puma",
        "region_ptbr": "Elgale",
        "maps": [304, 305, 306, 308],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 15,
        "cardpic": None,
        "card_bg_palette": ((76, 168, 98), (34, 96, 56), (174, 232, 138)),
        "lore_ptbr": (
            "Um Puma camuflado com uma folha fresca no topo da cabeça. Costuma "
            "se esconder entre os arbustos dos Arredores de Elgale para surpreender "
            "viajantes distraídos."
        ),
    },
    {
        "mob_id": 63,
        "name_ptbr": "Puma Azul",
        "name_en": "Blue Puma",
        "region_ptbr": "Elgale",
        "maps": [305, 306, 307, 308, 309],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 15,
        "cardpic": None,
        "card_bg_palette": ((76, 146, 214), (36, 78, 142), (168, 222, 255)),
        "lore_ptbr": (
            "Mais ágil e resistente que o Puma Amarelo, sua coloração azulada "
            "brilha sob a luz do sol nos caminhos entre a floresta e a Fazenda de Elgale."
        ),
    },
    {
        "mob_id": 64,
        "name_ptbr": "Puma Vermelho",
        "name_en": "Red Puma",
        "region_ptbr": "Elgale",
        "maps": [306, 307, 308, 309],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 20,
        "cardpic": None,
        "card_bg_palette": ((214, 92, 74), (132, 38, 32), (255, 198, 138)),
        "lore_ptbr": (
            "O mais temperamental da família dos Pumas em Elgale. Avança com "
            "saltos ferozes e dropa pigmentos rubros valorizados por artesãos locais."
        ),
    },
    {
        "mob_id": 521,
        "name_ptbr": "Wriggly",
        "name_en": "Wriggly",
        "region_ptbr": "Fazenda de Elgale",
        "maps": [307, 309],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 20,
        "cardpic": None,
        "card_bg_palette": ((168, 134, 86), (92, 66, 38), (242, 218, 152)),
        "lore_ptbr": (
            "Criatura escavadora que infesta os canteiros da Fazenda de Elgale. "
            "Seus túneis dão dor de cabeça aos fazendeiros, mas seus rastros "
            "revelam raízes raras."
        ),
    },
    {
        "mob_id": 545,
        "name_ptbr": "Homem-Cenoura",
        "name_en": "Carrot Man",
        "region_ptbr": "Fazenda de Elgale",
        "maps": [307, 308, 309],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 20,
        "cardpic": None,
        "card_bg_palette": ((228, 146, 68), (144, 72, 26), (134, 212, 108)),
        "lore_ptbr": (
            "Uma cenoura gigante que ganhou vida própria nas plantações encantadas "
            "de Elgale. Apesar da aparência divertida, seus golpes são surpreendentemente "
            "pesados para iniciantes."
        ),
    },
    {
        "mob_id": 22,
        "name_ptbr": "Coelho Amarelo",
        "name_en": "Yellow Easter",
        "region_ptbr": "Fazenda de Elgale",
        "maps": [308],
        "card_item_ids": [],
        "transform_skill_id": 0,
        "transform_duration": 1800,
        "required_count": 20,
        "cardpic": None,
        "card_bg_palette": ((228, 198, 86), (148, 114, 34), (255, 242, 178)),
        "lore_ptbr": (
            "Saltitante e travesso, aparece nos campos ensolarados da Fazenda II "
            "carregando ovos coloridos e fugindo velozmente de aventureiros lentos."
        ),
    },
    {
        "mob_id": 115,
        "name_ptbr": "Abelha",
        "name_en": "Bee",
        "region_ptbr": "Circo Paviola",
        "maps": [332, 333],
        "card_item_ids": [4503, 4504, 4505],
        "transform_skill_id": 69,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_2_ARGB1555.png",
        "lore_ptbr": (
            "Monstros que habitam uma grande colmeia após o Circo Paviola. "
            "Ocupam o posto mais baixo entre as vespas, mas sempre atacam em bando "
            "usando seus ferrões afiados."
        ),
    },
    {
        "mob_id": 531,
        "name_ptbr": "Pônei",
        "name_en": "Pony",
        "region_ptbr": "Elgale",
        "maps": [315, 316],
        "card_item_ids": [4500, 4501, 4502],
        "transform_skill_id": 71,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_3_ARGB1555.png",
        "lore_ptbr": (
            "Habitam o Penhasco do Vento em Elgale. À primeira vista lembram "
            "filhotes simpáticos, mas carregam desentupidores presos à cauda e "
            "investem sem hesitar."
        ),
    },
    {
        "mob_id": 24,
        "name_ptbr": "Chups",
        "name_en": "Chups",
        "region_ptbr": "Praia de Francis",
        "maps": [345, 346],
        "card_item_ids": [4797, 4798, 4799],
        "transform_skill_id": 512,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_13_ARGB1555.png",
        "lore_ptbr": (
            "Costumam ser muito amigáveis com os viajantes na Praia de Francis, "
            "mas quando ficam irritados arremessam as maracas que agitavam e "
            "aplicam voadoras certeiras."
        ),
    },
    {
        "mob_id": 106,
        "name_ptbr": "Chubby",
        "name_en": "Chubby",
        "region_ptbr": "Praia de Francis",
        "maps": [348, 350],
        "card_item_ids": [4836, 4837, 4838],
        "transform_skill_id": 355,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_7_ARGB1555.png",
        "lore_ptbr": (
            "Gaivotas ladras que furtam peixes no Mercado de Peixes de Francis. "
            "São tão gananciosas que carregam sacos cheios de peixes nas costas e "
            "atacam usando a própria barriga gigante."
        ),
    },
    {
        "mob_id": 127,
        "name_ptbr": "Louca",
        "name_en": "Mad Woman",
        "region_ptbr": "Floresta dos Cogumelos",
        "maps": [356, 357],
        "card_item_ids": [4800, 4801, 4802],
        "transform_skill_id": 511,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_11_ARGB1555.png",
        "lore_ptbr": (
            "Transformou-se em monstro pelos efeitos colaterais de uma poção "
            "duvidosa que tomou na juventude. Confunde aventureiros com seu "
            "olhar hipnótico — evite enfrentá-las em grupo."
        ),
    },
    {
        "mob_id": 421,
        "name_ptbr": "Hafen",
        "name_en": "Hafen",
        "region_ptbr": "Cratera de Hellen",
        "maps": [410],
        "card_item_ids": [4518, 4519, 4520],
        "transform_skill_id": 106,
        "transform_duration": 1800,
        "required_count": 30,
        "cardpic": "cardpic_4_ARGB1555.png",
        "lore_ptbr": (
            "O simpático pinguim de cachecol azul que vive na Cratera Gelada, "
            "além do Acampamento Yafkun em Hellen. Apesar do ar sonolento, é um "
            "oponente de alto nível muito respeitado."
        ),
    },
]


def load_canonical_npcs() -> dict[int, dict[str, Any]]:
    npcs_path = SHARED_DATA_ROOT / "npcs.json"
    with npcs_path.open("r", encoding="utf-8") as f:
        data = json.load(f)
    return {int(n["id"]): n for n in data.get("npcs", [])}


def extract_mob_idle_sprite(npc_id: int) -> Image.Image | None:
    """Extract the crisp idle sprite frame for npc_id from npcdataSum.dat + npcpic_<id>."""
    if not NPCDATA_SUM.exists():
        return None
    raw = NPCDATA_SUM.read_bytes()
    off = npc_id * 17768
    if off + 17768 > len(raw):
        return None
    rec = raw[off : off + 17768]

    def get_arr(arr_i: int, a_idx: int) -> tuple[int, ...]:
        return struct.unpack_from("<40i", rec, 8 + arr_i * 1600 + a_idx * 160)

    preferred_anims = [7, 1, 0, 2, 3, 4] if npc_id == 20 else [1, 0, 7, 2, 3, 4]
    for a_idx in preferred_anims:
        if a_idx + 1 >= 10:
            continue
        xs = get_arr(4, a_idx)
        ys = get_arr(5, a_idx)
        ws = get_arr(6, a_idx)
        hs = get_arr(7, a_idx)
        fids = get_arr(10, a_idx + 1)
        for fi in range(40):
            fid = fids[fi]
            if fid > 0 and ws[fi] > 10 and hs[fi] > 10:
                p = RENDER_2010 / f"npcpic_{fid}_ARGB1555.png"
                if p.exists():
                    atlas = Image.open(p).convert("RGBA")
                    crop = atlas.crop((xs[fi], ys[fi], xs[fi] + ws[fi], ys[fi] + hs[fi]))
                    bbox = crop.getbbox()
                    if bbox:
                        crop = crop.crop(bbox)
                    return crop
    return None


def make_gradient_card_bg(w: int, h: int, top_rgb: tuple[int, int, int], bot_rgb: tuple[int, int, int], accent_rgb: tuple[int, int, int]) -> Image.Image:
    """Create a rich Wonder King illustrated card background (262x367) with radial glow and dark rim."""
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    px = img.load()
    cx, cy = w * 0.5, h * 0.44
    max_r = math.hypot(w * 0.55, h * 0.55)
    for y in range(h):
        t = y / max(1, h - 1)
        br = top_rgb[0] * (1.0 - t) + bot_rgb[0] * t
        bg = top_rgb[1] * (1.0 - t) + bot_rgb[1] * t
        bb = top_rgb[2] * (1.0 - t) + bot_rgb[2] * t
        for x in range(w):
            dist = math.hypot(x - cx, y - cy) / max_r
            glow = max(0.0, 1.0 - dist * 1.18) ** 2.0 * 0.45
            # Subtle sunburst rays from center
            angle = math.atan2(y - cy, x - cx)
            ray = 0.06 * (0.5 + 0.5 * math.sin(angle * 12.0)) * max(0.0, 1.0 - dist * 0.9)
            r = int(min(255, br * (1.0 - glow) + accent_rgb[0] * glow + 255 * ray))
            g = int(min(255, bg * (1.0 - glow) + accent_rgb[1] * glow + 255 * ray))
            b = int(min(255, bb * (1.0 - glow) + accent_rgb[2] * glow + 255 * ray))
            px[x, y] = (r, g, b, 255)

    draw = ImageDraw.Draw(img)
    # Soft rolling ground hill at bottom
    draw.ellipse((-40, int(h * 0.68), w + 40, h + 90), fill=(
        max(0, int(bot_rgb[0] * 0.72)),
        max(0, int(bot_rgb[1] * 0.78)),
        max(0, int(bot_rgb[2] * 0.72)),
        255,
    ))
    # Subtle meadow shadow ellipse under monster
    draw.ellipse((int(w * 0.2), int(h * 0.71), int(w * 0.8), int(h * 0.81)), fill=(22, 16, 12, 110))

    # Rounded mask & dark brown classic Wonder King card outline (matching cardpic_*.dat)
    mask = Image.new("L", (w, h), 0)
    md = ImageDraw.Draw(mask)
    md.rounded_rectangle((0, 0, w - 1, h - 1), radius=14, fill=255)
    img.putalpha(mask)

    rim = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    rd = ImageDraw.Draw(rim)
    rd.rounded_rectangle((1, 1, w - 2, h - 2), radius=13, outline=(62, 22, 14, 255), width=5)
    rd.rounded_rectangle((6, 6, w - 7, h - 7), radius=9, outline=(255, 240, 200, 115), width=2)
    return Image.alpha_composite(img, rim)


def build_sprite_card_portrait(mob_id: int, palette: tuple[tuple[int, int, int], tuple[int, int, int], tuple[int, int, int]]) -> Image.Image:
    """Compose a 262x367 illustrated bestiary card from the mob's real pixel-art sprite."""
    w, h = 262, 367
    card = make_gradient_card_bg(w, h, palette[0], palette[1], palette[2])
    sprite = extract_mob_idle_sprite(mob_id)
    if sprite is not None:
        # Scale with integer/crisp nearest upscale so pixel art stays razor sharp inside the card.
        sw, sh = sprite.size
        max_w, max_h = 188, 220
        scale = min(max_w / max(1, sw), max_h / max(1, sh))
        int_scale = max(1, int(scale))
        if int_scale < 2 and scale >= 1.5:
            nw, nh = int(sw * scale), int(sh * scale)
        else:
            nw, nh = sw * min(4, int_scale), sh * min(4, int_scale)
            if nw > max_w or nh > max_h:
                nw, nh = int(sw * scale), int(sh * scale)
        up = sprite.resize((max(1, nw), max(1, nh)), Image.Resampling.NEAREST)

        # Crisp drop shadow behind monster sprite
        shadow_alpha = up.getchannel("A").point(lambda a: int(a * 0.42))
        shadow = Image.new("RGBA", up.size, (26, 14, 10, 255))
        shadow.putalpha(shadow_alpha)
        shadow = shadow.filter(ImageFilter.GaussianBlur(radius=3))

        ox = (w - up.width) // 2
        oy = int(h * 0.74) - up.height
        oy = max(36, min(h - up.height - 28, oy))
        card.alpha_composite(shadow, (ox + 4, oy + 6))
        card.alpha_composite(up, (ox, oy))
    return card


def build_unknown_silhouette_card() -> Image.Image:
    """Generate mystery dark-indigo silhouette card for undiscovered monsters."""
    w, h = 262, 367
    img = make_gradient_card_bg(w, h, (42, 48, 76), (20, 24, 42), (92, 106, 158))
    draw = ImageDraw.Draw(img)
    # Subtle ornamental inner diamond crest (no text baked; Godot renders "?" cleanly in BMFont/TTF)
    cx, cy = w // 2, h // 2 - 6
    draw.ellipse((cx - 64, cy - 64, cx + 64, cy + 64), fill=(18, 22, 38, 180), outline=(112, 128, 178, 160), width=3)
    draw.ellipse((cx - 50, cy - 50, cx + 50, cy + 50), outline=(188, 164, 102, 130), width=2)
    # Stylized creature silhouette shadow
    draw.ellipse((cx - 32, cy - 18, cx + 32, cy + 34), fill=(10, 12, 24, 210))
    draw.polygon([(cx - 24, cy - 8), (cx - 16, cy - 36), (cx - 2, cy - 16)], fill=(10, 12, 24, 210))
    draw.polygon([(cx + 24, cy - 8), (cx + 16, cy - 36), (cx + 2, cy - 16)], fill=(10, 12, 24, 210))
    return img


def make_glossy_pill(w: int, h: int, top_col: tuple[int, int, int], bot_col: tuple[int, int, int], border_col: tuple[int, int, int], outer_col: tuple[int, int, int]) -> Image.Image:
    """Create a 2x HD Wonder King glossy pill button with zero baked text."""
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    rad = h // 2
    # Fill gradient
    grad = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    gpx = grad.load()
    for y in range(h):
        t = y / max(1, h - 1)
        r = int(top_col[0] * (1 - t) + bot_col[0] * t)
        g = int(top_col[1] * (1 - t) + bot_col[1] * t)
        b = int(top_col[2] * (1 - t) + bot_col[2] * t)
        for x in range(w):
            gpx[x, y] = (r, g, b, 255)
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle((3, 3, w - 4, h - 4), radius=rad - 2, fill=255)
    grad.putalpha(mask)
    img.alpha_composite(grad)

    # Top specular highlight band
    shine = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shine)
    sd.rounded_rectangle((10, 7, w - 11, int(h * 0.46)), radius=max(4, rad // 2), fill=(255, 255, 255, 92))
    img.alpha_composite(shine)

    # Borders
    bd = ImageDraw.Draw(img)
    bd.rounded_rectangle((1, 1, w - 2, h - 2), radius=rad, outline=outer_col + (255,), width=3)
    bd.rounded_rectangle((4, 4, w - 5, h - 5), radius=max(4, rad - 3), outline=border_col + (235,), width=2)
    return img


def make_card_slot_frame(w: int, h: int, bg_top: tuple[int, int, int], bg_bot: tuple[int, int, int], border_col: tuple[int, int, int], inner_col: tuple[int, int, int], glow: bool = False) -> Image.Image:
    """Create a 2x HD Monster Book card cell frame (zero baked text)."""
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    grad = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    px = grad.load()
    for y in range(h):
        t = y / max(1, h - 1)
        r = int(bg_top[0] * (1 - t) + bg_bot[0] * t)
        g = int(bg_top[1] * (1 - t) + bg_bot[1] * t)
        b = int(bg_top[2] * (1 - t) + bg_bot[2] * t)
        for x in range(w):
            px[x, y] = (r, g, b, 245)
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle((2, 2, w - 3, h - 3), radius=14, fill=255)
    grad.putalpha(mask)
    img.alpha_composite(grad)

    d = ImageDraw.Draw(img)
    if glow:
        d.rounded_rectangle((1, 1, w - 2, h - 2), radius=15, outline=(255, 212, 86, 255), width=5)
        d.rounded_rectangle((6, 6, w - 7, h - 7), radius=11, outline=inner_col + (255,), width=2)
    else:
        d.rounded_rectangle((2, 2, w - 3, h - 3), radius=14, outline=border_col + (255,), width=3)
        d.rounded_rectangle((6, 6, w - 7, h - 7), radius=11, outline=inner_col + (180,), width=2)
    return img


def build_book_frame_2x(ui01: Image.Image) -> tuple[Image.Image, Image.Image]:
    """Generate a clean 2x HD open spiral-bound Monster Book frame (zero baked English/Cash text).

    Dimensions: 960x660 (kept <=1024x1024 for Paprika + Godot 2x Linear crispness).
    """
    w, h = 960, 660
    img = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    # Outer drop shadow
    shadow = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle((12, 34, w - 8, h - 6), radius=24, fill=(10, 12, 24, 155))
    shadow = shadow.filter(ImageFilter.GaussianBlur(radius=6))
    img.alpha_composite(shadow)

    # Outer glossy golden-amber leather cover (matching Wonder King open book aesthetic)
    cover = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cpx = cover.load()
    for y in range(28, h - 10):
        t = (y - 28) / max(1, h - 38)
        r = int(244 * (1 - t) + 194 * t)
        g = int(174 * (1 - t) + 114 * t)
        b = int(52 * (1 - t) + 28 * t)
        for x in range(10, w - 10):
            cpx[x, y] = (r, g, b, 255)
    cmask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(cmask).rounded_rectangle((10, 28, w - 10, h - 10), radius=22, fill=255)
    cover.putalpha(cmask)
    img.alpha_composite(cover)

    # Dark outer cover border + warm inner highlight
    draw = ImageDraw.Draw(img)
    draw.rounded_rectangle((10, 28, w - 10, h - 10), radius=22, outline=(58, 28, 12, 255), width=4)
    draw.rounded_rectangle((15, 33, w - 15, h - 15), radius=19, outline=(255, 228, 146, 220), width=2)

    # Top header ribbon bar (clean dark indigo/amber glossy header bar, ZERO baked text)
    draw.rounded_rectangle((22, 38, w - 22, 86), radius=14, fill=(44, 54, 92, 255), outline=(28, 34, 62, 255), width=2)
    draw.rounded_rectangle((26, 41, w - 26, 60), radius=10, fill=(92, 114, 174, 110))

    # Left page (cream-parchment glossy rounded page for monster grid)
    draw.rounded_rectangle((22, 94, 594, h - 22), radius=16, fill=(246, 242, 232, 255), outline=(146, 116, 76, 255), width=3)
    draw.rounded_rectangle((26, 98, 590, h - 26), radius=13, outline=(255, 255, 255, 220), width=2)

    # Center spine crease shadow between left & right pages
    draw.rectangle((595, 96, 605, h - 24), fill=(96, 64, 34, 185))
    draw.line((600, 96, 600, h - 24), fill=(52, 30, 14, 220), width=2)

    # Right page (cream-parchment detail page for card portrait, stats & transform)
    draw.rounded_rectangle((606, 94, w - 22, h - 22), radius=16, fill=(248, 244, 235, 255), outline=(146, 116, 76, 255), width=3)
    draw.rounded_rectangle((610, 98, w - 26, h - 26), radius=13, outline=(255, 255, 255, 220), width=2)

    # Draw crisp 3D metallic spiral binder rings with true alpha transparency (zero background box!)
    ring_count = 14
    ring_spacing = 28
    rings_w = ring_count * ring_spacing + 24
    rings_h = 64
    r_clean = Image.new("RGBA", (rings_w, rings_h), (0, 0, 0, 0))
    rd = ImageDraw.Draw(r_clean)
    for i in range(ring_count):
        rx = 16 + i * ring_spacing
        # Punched binder hole at bottom of ring
        rd.ellipse((rx - 7, 42, rx + 9, 58), fill=(36, 26, 18, 225), outline=(120, 96, 68, 200), width=1)
        # Drop shadow of ring
        rd.arc((rx - 8, 6, rx + 12, 54), start=110, end=350, fill=(24, 28, 44, 155), width=7)
        # Metallic silver ring body
        rd.arc((rx - 10, 4, rx + 10, 52), start=110, end=350, fill=(142, 152, 170, 255), width=7)
        rd.arc((rx - 9, 5, rx + 9, 50), start=120, end=340, fill=(224, 232, 246, 255), width=4)
        # Top specular glint
        rd.arc((rx - 8, 6, rx + 8, 44), start=190, end=310, fill=(255, 255, 255, 240), width=2)
    img.alpha_composite(r_clean, (w // 2 - rings_w // 2 + 120, 2))

    return img, r_clean


def extract_ui_controls(ui02: Image.Image) -> dict[str, Image.Image]:
    """Extract clean icon-only controls from monsterbook_UI_02 (close X & nav arrows) + build clean 2x buttons."""
    out: dict[str, Image.Image] = {}

    # 1. Close X button (3 states at x=944..974, y=0..30 / 30..60 / 60..90), upscale 2x -> 60x60
    close_states = [
        ("mb_btn_close_normal", (944, 0, 974, 30)),
        ("mb_btn_close_hover", (944, 30, 974, 60)),
        ("mb_btn_close_pressed", (944, 60, 974, 90)),
    ]
    for name, rect in close_states:
        crop = ui02.crop(rect).convert("RGBA")
        out[name] = crop.resize((52, 52), Image.Resampling.LANCZOS)

    # 2. Circular nav buttons (row1 y=180..220: << [norm,hov,dis], > [norm,hov,dis]; row2 y=220..260: <, >>)
    # Each circle is 40x40 starting at x=673
    nav_specs = [
        ("mb_btn_nav_first", (673, 180, 713, 220)),
        ("mb_btn_nav_first_hover", (713, 180, 753, 220)),
        ("mb_btn_nav_next", (793, 180, 833, 220)),
        ("mb_btn_nav_next_hover", (833, 180, 873, 220)),
        ("mb_btn_nav_prev", (673, 220, 713, 260)),
        ("mb_btn_nav_prev_hover", (713, 220, 753, 260)),
        ("mb_btn_nav_last", (793, 220, 833, 260)),
        ("mb_btn_nav_last_hover", (833, 220, 873, 260)),
    ]
    for name, rect in nav_specs:
        crop = ui02.crop(rect).convert("RGBA")
        out[name] = crop.resize((56, 56), Image.Resampling.LANCZOS)

    # 3. Clean 2x HD glossy action buttons (ZERO baked English text)
    out["mb_btn_action_normal"] = make_glossy_pill(220, 56, (255, 198, 52), (224, 128, 18), (255, 240, 176), (78, 36, 8))
    out["mb_btn_action_hover"] = make_glossy_pill(220, 56, (255, 222, 92), (242, 152, 32), (255, 250, 206), (92, 44, 10))
    out["mb_btn_action_pressed"] = make_glossy_pill(220, 56, (216, 132, 22), (176, 92, 12), (242, 202, 118), (62, 28, 6))
    out["mb_btn_action_disabled"] = make_glossy_pill(220, 56, (132, 138, 152), (96, 102, 116), (178, 184, 196), (52, 56, 66))

    out["mb_btn_revert_normal"] = make_glossy_pill(180, 56, (88, 112, 172), (48, 66, 118), (186, 206, 248), (24, 34, 64))
    out["mb_btn_revert_hover"] = make_glossy_pill(180, 56, (112, 138, 204), (64, 86, 146), (214, 230, 255), (30, 42, 78))
    out["mb_btn_revert_pressed"] = make_glossy_pill(180, 56, (56, 74, 124), (36, 48, 88), (146, 168, 214), (18, 26, 50))

    # 4. Card slot frames (locked / unlocked / selected)
    out["mb_card_slot_locked"] = make_card_slot_frame(240, 148, (72, 78, 96), (44, 48, 64), (32, 36, 52), (124, 132, 156), glow=False)
    out["mb_card_slot_unlocked"] = make_card_slot_frame(240, 148, (64, 86, 146), (38, 52, 98), (28, 38, 74), (156, 182, 238), glow=False)
    out["mb_card_slot_selected"] = make_card_slot_frame(240, 148, (116, 86, 42), (76, 48, 22), (255, 208, 72), (255, 242, 182), glow=True)

    # 5. Portrait bezel frame
    out["mb_portrait_frame"] = make_card_slot_frame(280, 386, (34, 38, 56), (22, 24, 36), (72, 42, 20), (226, 184, 98), glow=False)

    # 6. Clean filter tab pills (zero Cash tab!)
    out["mb_tab_active"] = make_glossy_pill(170, 44, (252, 188, 46), (218, 126, 18), (255, 242, 178), (74, 36, 10))
    out["mb_tab_inactive"] = make_glossy_pill(170, 44, (84, 96, 132), (56, 66, 96), (158, 172, 212), (28, 34, 56))

    return out


def main() -> None:
    OUT_ASSETS_DIR.mkdir(parents=True, exist_ok=True)
    OUT_CARDS_DIR.mkdir(parents=True, exist_ok=True)
    WW_SHARED_DATA.mkdir(parents=True, exist_ok=True)
    PAPRIKA_STAGE_DIR.mkdir(parents=True, exist_ok=True)

    canonical_npcs = load_canonical_npcs()

    # 1. Load source UI atlases and build clean 2x HD UI kit (zero baked English text, zero Cash tab).
    ui01 = Image.open(MB_RENDER_DIR / "monsterbook_UI_01_ARGB1555.png").convert("RGBA")
    ui02 = Image.open(MB_RENDER_DIR / "monsterbook_UI_02_ARGB1555.png").convert("RGBA")

    book_frame, spiral_rings = build_book_frame_2x(ui01)
    ui_assets: dict[str, Image.Image] = {
        "mb_book_frame": book_frame,
        "mb_spiral_rings": spiral_rings,
    }
    ui_assets.update(extract_ui_controls(ui02))

    paprika_components: list[dict[str, Any]] = []
    px_cursor_x = 0
    px_cursor_y = 0
    row_max_h = 0

    def save_ui_asset(name: str, im: Image.Image, dest_dir: Path, subdir_label: str) -> str:
        nonlocal px_cursor_x, px_cursor_y, row_max_h
        out_path = dest_dir / f"{name}.png"
        im.save(out_path, "PNG", optimize=True)
        # Stage copy for Paprika workspace 69zeroxvou page "10 · Livro de Monstros"
        stage_path = PAPRIKA_STAGE_DIR / f"{name}.png"
        shutil.copy2(out_path, stage_path)
        if px_cursor_x + im.width > 2400:
            px_cursor_x = 0
            px_cursor_y += row_max_h + 48
            row_max_h = 0
        paprika_components.append({
            "name": name,
            "component": True,
            "file": str(stage_path),
            "size": [im.width, im.height],
            "pos": [px_cursor_x, px_cursor_y],
            "group": subdir_label,
        })
        px_cursor_x += im.width + 40
        row_max_h = max(row_max_h, im.height)
        rel = out_path.relative_to(GAME_ROOT / "client")
        return f"res://{rel.as_posix()}"

    exported_ui_paths: dict[str, str] = {}
    for name, im in ui_assets.items():
        exported_ui_paths[name] = save_ui_asset(name, im, OUT_ASSETS_DIR, "UI Kit — Livro de Monstros")

    # Mystery silhouette card back
    unknown_card = build_unknown_silhouette_card()
    unknown_res_path = save_ui_asset("card_unknown_silhouette", unknown_card, OUT_CARDS_DIR, "Cartas — Livro de Monstros")

    # 2. Extract all 14 monster card portraits & 21 classic A/B/C card pieces + build monsterbook_catalog.json.
    monsters_out: list[dict[str, Any]] = []
    card_sets_out: list[dict[str, Any]] = []
    regions_seen: list[str] = []

    for spec in BESTIARY_SPECS:
        mob_id = int(spec["mob_id"])
        card_item_ids: list[int] = [int(cid) for cid in spec["card_item_ids"]]
        # Anti-P2W assertion
        for cid in card_item_ids:
            if cid in BANNED_CASH_CARD_IDS:
                raise RuntimeError(f"Anti-P2W violation: banned cash card {cid} in bestiary spec")

        npc = canonical_npcs.get(mob_id, {})
        level = int(npc.get("level", 1)) or 1
        hp = int(npc.get("hp", 40)) or 40
        exp = int(npc.get("exp", 0))
        min_atk = int(npc.get("min_attack", 0))
        max_atk = int(npc.get("max_attack", 0))

        card_piece_paths: dict[str, str] = {}
        cardpic_file = spec.get("cardpic")
        if cardpic_file:
            atlas = Image.open(MB_RENDER_DIR / cardpic_file).convert("RGBA")
            # Official CollectionClientData.ccb rects:
            # portrait: [1, 1, 262, 367], drop_item_1..3: [264, 1/100/199, 98, 98]
            portrait = atlas.crop((1, 1, 1 + 262, 1 + 367))
            card_art_res = save_ui_asset(
                f"card_{mob_id}_portrait", portrait, OUT_CARDS_DIR, "Cartas — Livro de Monstros"
            )
            for slot_letter, y0 in [("A", 1), ("B", 100), ("C", 199)]:
                piece = atlas.crop((264, y0, 264 + 98, y0 + 98))
                piece_res = save_ui_asset(
                    f"card_{mob_id}_{slot_letter.lower()}", piece, OUT_CARDS_DIR, "Cartas — Livro de Monstros"
                )
                card_piece_paths[slot_letter] = piece_res
        else:
            portrait = build_sprite_card_portrait(mob_id, spec["card_bg_palette"])
            card_art_res = save_ui_asset(
                f"card_{mob_id}_portrait", portrait, OUT_CARDS_DIR, "Cartas — Livro de Monstros"
            )

        region_ptbr = str(spec["region_ptbr"])
        if region_ptbr not in regions_seen:
            regions_seen.append(region_ptbr)

        # Deterministic fair non-P2W passive bonus matching Go server MonsterBookPassiveBonus
        bonus_stats = {
            "max_hp": 5,
            "max_mp": 2,
            "phys_def": 1,
            "mastery_tier1_kills": 5,
            "mastery_tier1_bonus": {"melee": 1, "magic_power": 1},
            "mastery_full_kills": int(spec["required_count"]),
            "mastery_full_bonus": {"max_hp": 10, "phys_def": 2},
        }
        if len(card_item_ids) == 3:
            bonus_stats["set_complete_bonus"] = {
                "max_hp": 15,
                "max_mp": 5,
                "melee": 2,
                "magic_power": 2,
            }
            card_sets_out.append({
                "mob_id": mob_id,
                "name_ptbr": spec["name_ptbr"],
                "transform_skill_id": int(spec["transform_skill_id"]),
                "card_item_ids": card_item_ids,
                "card_piece_paths": card_piece_paths,
            })

        monsters_out.append({
            "mob_id": mob_id,
            "name_ptbr": spec["name_ptbr"],
            "name_en": spec["name_en"],
            "region_ptbr": region_ptbr,
            "maps": spec["maps"],
            "level": level,
            "hp": hp,
            "exp": exp,
            "min_attack": min_atk,
            "max_attack": max_atk,
            "card_item_id": card_item_ids[0] if card_item_ids else 0,
            "card_item_ids": card_item_ids,
            "has_card_set": len(card_item_ids) == 3,
            "transform_skill_id": int(spec["transform_skill_id"]),
            "transform_duration": int(spec["transform_duration"]),
            "required_count": int(spec["required_count"]),
            "lore_ptbr": spec["lore_ptbr"],
            "bonus_stats": bonus_stats,
            "card_art_path": card_art_res,
            "card_piece_paths": card_piece_paths,
            "is_cash_card": False,
        })

    catalog_payload = {
        "schema_version": "1.0.0",
        "anti_p2w_policy": "zero_cash_cards_strict",
        "unknown_card_path": unknown_res_path,
        "ui_assets": exported_ui_paths,
        "regions_ptbr": regions_seen,
        "total_monsters": len(monsters_out),
        "classic_3card_sets_count": len(card_sets_out),
        "card_sets": card_sets_out,
        "monsters": monsters_out,
    }

    with OUT_CATALOG_JSON.open("w", encoding="utf-8") as f:
        json.dump(catalog_payload, f, indent=2, ensure_ascii=False)
        f.write("\n")

    paprika_manifest = {
        "workspaceId": "69zeroxvou",
        "pageName": "10 · Livro de Monstros",
        "componentMode": "native_sprite_component_true_no_frame_wrapper",
        "anti_p2w": True,
        "total_components": len(paprika_components),
        "components": paprika_components,
    }
    with (PAPRIKA_STAGE_DIR / "paprika_page_10_manifest.json").open("w", encoding="utf-8") as f:
        json.dump(paprika_manifest, f, indent=2, ensure_ascii=False)
        f.write("\n")

    print(
        f"[export_monsterbook] OK: {len(monsters_out)} monsters, {len(card_sets_out)} 3-card sets, "
        f"{len(paprika_components)} PNG assets exported -> {OUT_CATALOG_JSON}"
    )


if __name__ == "__main__":
    main()

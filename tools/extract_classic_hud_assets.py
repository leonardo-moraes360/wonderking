#!/usr/bin/env python3
"""
Extract and remaster the Authentic Wonder King Online (2009-2010 Renewal) 2x HD HUD UI Kit.
Strictly Anti-P2W (zero Gift Box, Item Mall, or Attendance mechanics) and 100% zero baked text
so all PT-BR labels are rendered natively in Godot 4.

Sources:
- render/extracted-2010/1_UIsource_148_ARGB1555.png (Status Orb, HP/MP, Top Ticker, Chat, 8-slot Hotkey Bar, Bottom EXP & White Pill Menu + 9 authentic pixel-art icons)
- render/extracted-2010/m_minimap_ui_01_8b_DXT5.png (Minimap frame + -/+ buttons)
- render/extracted-2010/1_uisource_195_8b_DXT5.png (Quest Tracker header + translucent body)
- render/extracted-2010/W_tutorial_UI_02_ARGB4444.png & 03 (Dialogue / Tutorial horizontal popup)
- render/extracted-2010/1_uisource_196_ARGB1555.png (Target / Boss HP bar)

Outputs:
- wonder-world/client/assets/ui/hud/classic/   (2x HD RGBA PNGs for Godot 4)
- referencias/uikit_masters/hud_classic/       (archival masters)
- ~/.local/share/org.paprikaspice.desktop/import/wk_catalog/telas/07_hud_classic/ (Paprika SoT import staging)
- Visual QA overview sheet matching the 8-module reference layout
"""
import math
import os
import shutil
from collections import deque
from PIL import Image, ImageDraw, ImageFilter

GAME_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ROOT = os.environ.get("WK_RESEARCH_ROOT", os.path.join(os.path.dirname(GAME_ROOT), "wonder-king"))
ATLAS_148 = os.path.join(ROOT, "render", "extracted-2010", "1_UIsource_148_ARGB1555.png")
OUT_DIR = os.path.join(GAME_ROOT, "client", "assets", "ui", "hud", "classic")
MASTERS_DIR = os.path.join(ROOT, "referencias", "uikit_masters", "hud_classic")
PAPRIKA_STAGE = "/home/leonardo/.local/share/org.paprikaspice.desktop/import/wk_catalog/telas/07_hud_classic"
QA_PATH = "/home/leonardo/.gemini/antigravity/brain/08810160-1add-430c-ad3e-a32253373431/classic_hud_v2_qa.png"

for d in (OUT_DIR, MASTERS_DIR, PAPRIKA_STAGE, os.path.dirname(QA_PATH)):
    os.makedirs(d, exist_ok=True)


def lerp(a: float, b: float, t: float) -> float:
    return a + (b - a) * t


def lerp_rgba(c1, c2, t: float):
    return tuple(int(round(lerp(a, b, t))) for a, b in zip(c1, c2))


def vertical_gradient(size, stops):
    w, h = size
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    px = im.load()
    for y in range(h):
        t = y / max(1, h - 1)
        c = stops[-1][1]
        for i in range(len(stops) - 1):
            p0, c0 = stops[i]
            p1, c1 = stops[i + 1]
            if p0 <= t <= p1:
                lt = (t - p0) / max(1e-6, p1 - p0)
                c = lerp_rgba(c0, c1, lt)
                break
        for x in range(w):
            px[x, y] = c
    return im


def horizontal_gradient(size, stops):
    w, h = size
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    px = im.load()
    row = []
    for x in range(w):
        t = x / max(1, w - 1)
        c = stops[-1][1]
        for i in range(len(stops) - 1):
            p0, c0 = stops[i]
            p1, c1 = stops[i + 1]
            if p0 <= t <= p1:
                lt = (t - p0) / max(1e-6, p1 - p0)
                c = lerp_rgba(c0, c1, lt)
                break
        row.append(c)
    for y in range(h):
        for x in range(w):
            px[x, y] = row[x]
    return im


def rounded_mask(size, radius, inset=0):
    w, h = size
    m = Image.new("L", (w, h), 0)
    r = min(radius, (w - 2 * inset) // 2, (h - 2 * inset) // 2)
    ImageDraw.Draw(m).rounded_rectangle(
        [inset, inset, w - 1 - inset, h - 1 - inset], radius=max(0, r), fill=255
    )
    return m


def multiply_alpha(im: Image.Image, mask: Image.Image) -> Image.Image:
    out = im.copy()
    ia = out.getchannel("A")
    comb = Image.new("L", im.size, 0)
    cpx, ipx, mpx = comb.load(), ia.load(), mask.load()
    w, h = im.size
    for y in range(h):
        for x in range(w):
            cpx[x, y] = (ipx[x, y] * mpx[x, y]) // 255
    out.putalpha(comb)
    return out


def fill_rounded(base: Image.Image, box, radius, stops, border_color=None, border_width=0):
    x0, y0, x1, y1 = [int(round(v)) for v in box]
    w, h = x1 - x0, y1 - y0
    if w <= 0 or h <= 0:
        return
    grad = vertical_gradient((w, h), stops)
    mask = rounded_mask((w, h), radius)
    grad = multiply_alpha(grad, mask)
    base.alpha_composite(grad, (x0, y0))
    if border_color and border_width > 0:
        ov = Image.new("RGBA", base.size, (0, 0, 0, 0))
        r = min(radius, w // 2, h // 2)
        ImageDraw.Draw(ov).rounded_rectangle(
            [x0, y0, x1 - 1, y1 - 1], radius=max(0, r), outline=border_color, width=border_width
        )
        base.alpha_composite(ov)


def add_top_gloss(base: Image.Image, box, radius, alpha_top=145, alpha_bot=8, height_ratio=0.46):
    x0, y0, x1, y1 = [int(round(v)) for v in box]
    w, h = x1 - x0, y1 - y0
    if w <= 2 or h <= 2:
        return
    gh = max(2, int(round(h * height_ratio)))
    grad = vertical_gradient((w, gh), [
        (0.0, (255, 255, 255, alpha_top)),
        (0.62, (255, 255, 255, int(alpha_top * 0.45))),
        (1.0, (255, 255, 255, alpha_bot)),
    ])
    mask = Image.new("L", (w, gh), 0)
    r = min(radius, w // 2, gh)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, w - 1, gh + r], radius=r, fill=255)
    grad = multiply_alpha(grad, mask)
    base.alpha_composite(grad, (x0, y0))


def draw_metallic_pill(w, h, s=2, dark_inner=True, inner_alpha=245, silver_bright=True):
    """Draw the signature Wonder King 2010 black-outer + bright silver-bevel + dark glossy pill."""
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    r_out = h // 2
    # Crisp black outer contour
    fill_rounded(im, (0, 0, w, h), r_out, [(0.0, (12, 12, 14, 255)), (1.0, (6, 6, 8, 255))])
    # Bright chrome-silver ring
    b1 = 2 * s
    if silver_bright:
        silver_stops = [
            (0.0, (242, 245, 248, 255)),
            (0.28, (206, 212, 220, 255)),
            (0.55, (146, 152, 162, 255)),
            (0.85, (198, 204, 212, 255)),
            (1.0, (234, 238, 244, 255)),
        ]
    else:
        silver_stops = [
            (0.0, (198, 204, 212, 255)),
            (0.5, (124, 130, 140, 255)),
            (1.0, (176, 182, 192, 255)),
        ]
    fill_rounded(im, (b1, b1, w - b1, h - b1), max(2, r_out - b1), silver_stops)
    # Inner black outline separating chrome from recessed interior
    b2 = 5 * s
    fill_rounded(im, (b2, b2, w - b2, h - b2), max(2, r_out - b2), [
        (0.0, (10, 10, 12, 255)), (1.0, (18, 18, 22, 255))
    ])
    # Glossy interior
    b3 = 6 * s
    if dark_inner:
        fill_rounded(im, (b3, b3, w - b3, h - b3), max(2, r_out - b3), [
            (0.0, (44, 46, 52, inner_alpha)),
            (0.42, (20, 22, 26, inner_alpha)),
            (0.52, (10, 11, 14, inner_alpha)),
            (1.0, (22, 24, 28, inner_alpha)),
        ])
        add_top_gloss(im, (b3 + 2 * s, b3, w - b3 - 2 * s, h - b3), max(2, r_out - b3 - s),
                      alpha_top=76, alpha_bot=4, height_ratio=0.44)
    return im


# ==============================================================================
# MODULE 1 — PLAYER STATUS MODULE (Exact match to 1_UIsource_148 & Reference)
# ==============================================================================
def make_hud_lv_orb(tw=244, th=240) -> Image.Image:
    """
    Signature Wonder King 2010 corner orange-gold LV orb:
    Flush to top-left corner, sweeping thick black crescent + crisp white-silver rim at bottom-right,
    vibrant sunny-yellow top fading to rich fiery-orange bottom.
    """
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    px = im.load()

    # Center sits up-left so orb fills top-left quadrant like 1_UIsource_148 (0,0)-(122,120)
    cx = w * 0.25
    cy = h * 0.14
    r_outer_silver = w * 0.865
    r_outer_black = w * 0.835
    r_inner_orange = w * 0.725
    # Offset inner orange sphere slightly up-left to create the iconic thicker black bottom crescent
    ocx = w * 0.30
    ocy = h * 0.08
    r_o_sphere = w * 0.72

    for y in range(h):
        for x in range(w):
            d_main = math.hypot(x - cx, y - cy)
            if d_main > r_outer_silver:
                continue
            d_orb = math.hypot(x - ocx, y - ocy)
            if d_orb <= r_o_sphere and d_main <= r_outer_black:
                # Vibrant Wonder King sunny-yellow -> warm orange -> deep fiery orange
                ty = min(1.0, max(0.0, y / (h * 0.84)))
                if ty < 0.35:
                    col = lerp_rgba((255, 212, 18, 255), (255, 152, 8, 255), ty / 0.35)
                elif ty < 0.75:
                    col = lerp_rgba((255, 152, 8, 255), (252, 92, 6, 255), (ty - 0.35) / 0.40)
                else:
                    col = lerp_rgba((252, 92, 6, 255), (235, 58, 4, 255), (ty - 0.75) / 0.25)
                # Subtle radial top-left sunshine glow
                dg = math.hypot(x - w * 0.22, y - h * 0.12) / (w * 0.65)
                if dg < 1.0:
                    col = lerp_rgba(col, (255, 232, 82, 255), (1.0 - dg) * 0.24)
                # Anti-aliased edge into black crescent
                edge = r_o_sphere - d_orb
                if edge < 2.2:
                    t = max(0.0, min(1.0, edge / 2.2))
                    col = lerp_rgba((10, 10, 12, 255), col, t)
                px[x, y] = col
            elif d_main <= r_outer_black:
                # Deep solid black crescent base
                col = (10, 10, 12, 255)
                edge = r_outer_black - d_main
                if edge < 2.0:
                    t = max(0.0, min(1.0, edge / 2.0))
                    col = lerp_rgba((232, 236, 242, 255), col, t)
                px[x, y] = col
            else:
                # Clean white/silver outer sweep rim
                edge_out = r_outer_silver - d_main
                a = int(255 * max(0.0, min(1.0, edge_out / 2.2)))
                px[x, y] = (238, 241, 246, a)

    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_name_pill(tw=248, th=56) -> Image.Image:
    s = 2
    im = draw_metallic_pill(tw * s, th * s, s=s, dark_inner=True, inner_alpha=246, silver_bright=True)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_stat_bar_frame(kind: str, tw=312, th=52) -> Image.Image:
    """Silver-chrome pill bar track with recessed dark track + left colored badge slot (zero text baked)."""
    s = 2
    w, h = tw * s, th * s
    im = draw_metallic_pill(w, h, s=s, dark_inner=False, silver_bright=True)
    r_out = h // 2
    b3 = 6 * s
    # Recessed metallic grey/dark track interior (matching 1_UIsource_148 HP/MP tracks)
    fill_rounded(im, (b3, b3, w - b3, h - b3), max(2, r_out - b3), [
        (0.0, (58, 60, 66, 245)),
        (0.35, (108, 112, 120, 245)),
        (0.55, (84, 88, 96, 245)),
        (1.0, (48, 50, 56, 245)),
    ], border_color=(24, 26, 30, 240), border_width=s)
    # Subtle inner track groove
    b4 = 9 * s
    fill_rounded(im, (b4, b4, w - b4, h - b4), max(2, r_out - b4), [
        (0.0, (24, 26, 30, 238)),
        (0.5, (36, 39, 44, 238)),
        (1.0, (28, 30, 34, 238)),
    ])
    # Left colored capsule recess for PV/PM tag (no baked letters!)
    tag_x1 = b4 + 44 * s
    if kind == "hp":
        rim_col = (242, 72, 34, 245)
        bg_stops = [(0.0, (36, 12, 10, 250)), (1.0, (18, 6, 6, 250))]
    else:
        rim_col = (44, 168, 255, 245)
        bg_stops = [(0.0, (10, 24, 42, 250)), (1.0, (6, 14, 26, 250))]
    fill_rounded(im, (b4 + s, b4 + s, tag_x1, h - b4 - s), max(2, (h - 2 * b4) // 2),
                 bg_stops, border_color=rim_col, border_width=2 * s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_bar_fill(kind: str, tw=264, th=26) -> Image.Image:
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    if kind == "hp":
        stops = [
            (0.0, (255, 164, 124, 255)),
            (0.32, (255, 86, 34, 255)),
            (0.56, (238, 42, 18, 255)),
            (1.0, (188, 20, 10, 255)),
        ]
        rim = (128, 16, 8, 255)
    elif kind == "mp":
        stops = [
            (0.0, (164, 232, 255, 255)),
            (0.34, (44, 178, 255, 255)),
            (0.58, (18, 134, 238, 255)),
            (1.0, (10, 88, 188, 255)),
        ]
        rim = (10, 54, 126, 255)
    else:  # exp solid fallback
        stops = [
            (0.0, (255, 240, 132, 255)),
            (0.45, (252, 174, 24, 255)),
            (1.0, (214, 108, 8, 255)),
        ]
        rim = (126, 56, 4, 255)
    r = max(4, (h // 2) - s)
    fill_rounded(im, (0, 0, w, h), r, stops, border_color=rim, border_width=s)
    add_top_gloss(im, (3 * s, s, w - 3 * s, h - s), max(2, r - 2 * s), alpha_top=165, alpha_bot=8, height_ratio=0.48)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 2 — TOP TICKER & CHANNEL BAR + GOLDEN UTILITY TRAY
# ==============================================================================
def make_hud_top_pill_bar(tw=640, th=48) -> Image.Image:
    s = 2
    im = draw_metallic_pill(tw * s, th * s, s=s, dark_inner=True, inner_alpha=240, silver_bright=True)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_top_utility_tray(tw=272, th=64) -> Image.Image:
    """Soft cream-gold luminous pill tray under the Channel bar holding the 4 round buttons."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    r = h // 2
    # Warm golden outer border
    fill_rounded(im, (0, 0, w, h), r, [
        (0.0, (238, 198, 102, 235)),
        (1.0, (196, 152, 64, 235)),
    ])
    # Cream-gold luminous interior
    b = 3 * s
    fill_rounded(im, (b, b, w - b, h - b), max(4, r - b), [
        (0.0, (255, 252, 234, 232)),
        (0.45, (252, 240, 198, 228)),
        (1.0, (242, 214, 134, 232)),
    ], border_color=(255, 255, 246, 200), border_width=s)
    add_top_gloss(im, (b + 4 * s, b, w - b - 4 * s, h - b), max(2, r - b), alpha_top=90, alpha_bot=0, height_ratio=0.45)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_top_round_btn(kind: str, tw=48, th=48) -> Image.Image:
    """Glossy black round button with fiery gold rim and crisp yellow icon (?, gear, -, X)."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0

    # Gold outer ring
    gold_grad = vertical_gradient((w, h), [
        (0.0, (255, 224, 88, 255)),
        (0.5, (242, 162, 18, 255)),
        (1.0, (255, 212, 48, 255)),
    ])
    m_out = Image.new("L", (w, h), 0)
    r_out = w * 0.47
    ImageDraw.Draw(m_out).ellipse([cx - r_out, cy - r_out, cx + r_out, cy + r_out], fill=255)
    im.alpha_composite(multiply_alpha(gold_grad, m_out))

    # Crisp dark rim + glossy black interior
    ov = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(ov)
    r_in = w * 0.39
    d.ellipse([cx - r_out, cy - r_out, cx + r_out, cy + r_out], outline=(112, 62, 6, 235), width=s)
    d.ellipse([cx - r_in, cy - r_in, cx + r_in, cy + r_in], fill=(14, 16, 20, 255))
    # Subtle glass specular crescent near very top (never obscuring glyph)
    d.ellipse([cx - r_in * 0.65, cy - r_in * 0.90, cx + r_in * 0.65, cy - r_in * 0.25], fill=(255, 255, 255, 42))
    im.alpha_composite(ov)

    # Crisp bold yellow-gold glyph on top
    gly = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    gd = ImageDraw.Draw(gly)
    yel = (255, 208, 38, 255)
    yel_hi = (255, 234, 96, 255)
    if kind == "help":
        # Bold classic '?' question mark
        gd.arc([cx - 6.5 * s, cy - 11.5 * s, cx + 6.5 * s, cy + 0.5 * s], 185, 35, fill=yel_hi, width=3 * s + 2)
        gd.line([(cx + 4.8 * s, cy - 4.2 * s), (cx, cy + 0.5 * s), (cx, cy + 4.0 * s)], fill=yel, width=3 * s + 1)
        gd.ellipse([cx - 2.3 * s, cy + 7.0 * s, cx + 2.3 * s, cy + 11.6 * s], fill=yel_hi)
    elif kind == "settings":
        # Crisp 8-tooth gear icon
        for i in range(8):
            ang = i * math.pi / 4.0
            tx = cx + math.cos(ang) * 9.6 * s
            ty = cy + math.sin(ang) * 9.6 * s
            gd.ellipse([tx - 2.7 * s, ty - 2.7 * s, tx + 2.7 * s, ty + 2.7 * s], fill=yel)
        gd.ellipse([cx - 8.2 * s, cy - 8.2 * s, cx + 8.2 * s, cy + 8.2 * s], fill=yel_hi)
        gd.ellipse([cx - 3.8 * s, cy - 3.8 * s, cx + 3.8 * s, cy + 3.8 * s], fill=(14, 16, 20, 255))
    elif kind == "minimize":
        gd.rounded_rectangle([cx - 8.8 * s, cy - 2.5 * s, cx + 8.8 * s, cy + 2.5 * s], radius=2 * s, fill=yel_hi)
    elif kind == "close":
        gd.line([(cx - 7.0 * s, cy - 7.0 * s), (cx + 7.0 * s, cy + 7.0 * s)], fill=yel_hi, width=3 * s + 2)
        gd.line([(cx + 7.0 * s, cy - 7.0 * s), (cx - 7.0 * s, cy + 7.0 * s)], fill=yel_hi, width=3 * s + 2)
    im.alpha_composite(gly)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 3 — MINIMAP INTERFACE (Exact match to m_minimap_ui_01 & Reference)
# ==============================================================================
def make_hud_minimap_frame(tw=440, th=176) -> Image.Image:
    """Rounded dark-green/black bordered minimap frame with crisp white hairline inside."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    # Outer dark emerald-black shell (like the reference minimap border)
    fill_rounded(im, (0, 0, w, h), 22 * s, [
        (0.0, (14, 34, 16, 248)),
        (1.0, (8, 22, 10, 252)),
    ])
    # Bright white/silver hairline bezel (exact match to m_minimap_ui_01_8b_DXT5.png)
    b1 = 3 * s
    fill_rounded(im, (b1, b1, w - b1, h - b1), 19 * s, [
        (0.0, (240, 246, 240, 245)),
        (0.5, (206, 218, 208, 240)),
        (1.0, (228, 236, 228, 245)),
    ])
    # Inner crisp black border
    b2 = 5 * s
    fill_rounded(im, (b2, b2, w - b2, h - b2), 17 * s, [
        (0.0, (12, 20, 14, 246)),
        (1.0, (8, 14, 10, 248)),
    ])
    # Semi-transparent dark forest interior so live map geometry pops cleanly
    b3 = 8 * s
    fill_rounded(im, (b3, b3, w - b3, h - b3), 14 * s, [
        (0.0, (14, 28, 18, 196)),
        (0.6, (10, 20, 14, 206)),
        (1.0, (8, 14, 10, 214)),
    ])
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_minimap_zoom_btn(sign: str, tw=40, th=40) -> Image.Image:
    """Translucent silver-grey circular - / + buttons overlaid in bottom-right of minimap."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0
    r = w * 0.44
    ov = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(ov)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(120, 128, 134, 182), outline=(238, 242, 246, 235), width=2 * s)
    d.ellipse([cx - r + 2 * s, cy - r + 2 * s, cx + r - 2 * s, cy + r - 2 * s], outline=(36, 40, 44, 165), width=s)
    # Crisp dark-charcoal/white symbol
    d.rounded_rectangle([cx - 6.5 * s, cy - 1.6 * s, cx + 6.5 * s, cy + 1.6 * s], radius=s, fill=(246, 248, 252, 248))
    if sign == "+":
        d.rounded_rectangle([cx - 1.6 * s, cy - 6.5 * s, cx + 1.6 * s, cy + 6.5 * s], radius=s, fill=(246, 248, 252, 248))
    im.alpha_composite(ov)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 4 — QUEST TRACKER PANEL (Exact match to 1_uisource_195 & Reference)
# ==============================================================================
def make_hud_quest_tracker_header(tw=360, th=56) -> Image.Image:
    """Black glossy pill header with metallic border and subtle center divider (My Quest | New Quest)."""
    s = 2
    w, h = tw * s, th * s
    im = draw_metallic_pill(w, h, s=s, dark_inner=True, inner_alpha=246, silver_bright=False)
    # Subtle vertical silver divider separating the two tabs (leaving right ~48px for collapse circle)
    div_x = int((tw - 44) * 0.5) * s
    d = ImageDraw.Draw(im)
    d.line([(div_x, 10 * s), (div_x, h - 10 * s)], fill=(182, 188, 198, 210), width=2 * s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_quest_tracker_body(tw=360, th=220) -> Image.Image:
    """Translucent charcoal rounded rectangle below the Quest Tracker header."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    fill_rounded(im, (0, 0, w, h), 18 * s, [
        (0.0, (192, 196, 202, 200)),
        (1.0, (150, 154, 162, 195)),
    ])
    b = 3 * s
    fill_rounded(im, (b, b, w - b, h - b), 15 * s, [
        (0.0, (74, 76, 80, 208)),
        (0.5, (64, 66, 70, 212)),
        (1.0, (56, 58, 62, 218)),
    ])
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_quest_toggle_btn(sign: str, tw=44, th=44) -> Image.Image:
    """Black circular - / + button with silver ring on right of Quest Tracker header."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0
    r = w * 0.45
    d = ImageDraw.Draw(im)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(20, 22, 26, 255), outline=(218, 224, 232, 255), width=2 * s)
    d.ellipse([cx - r + 3 * s, cy - r + 3 * s, cx + r - 3 * s, cy + r - 3 * s], outline=(48, 52, 58, 220), width=s)
    d.rounded_rectangle([cx - 6.5 * s, cy - 1.8 * s, cx + 6.5 * s, cy + 1.8 * s], radius=s, fill=(246, 248, 252, 255))
    if sign == "+":
        d.rounded_rectangle([cx - 1.8 * s, cy - 6.5 * s, cx + 1.8 * s, cy + 6.5 * s], radius=s, fill=(246, 248, 252, 255))
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 5 — DIALOGUE / TUTORIAL POPUP & TARGET BAR
# ==============================================================================
def make_hud_tutorial_banner(tw=760, th=128) -> Image.Image:
    """Wide horizontal charcoal translucent banner with crisp black+silver border (W_tutorial_UI_02/03)."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    fill_rounded(im, (0, 0, w, h), 14 * s, [(0.0, (12, 12, 14, 248)), (1.0, (6, 6, 8, 252))])
    b1 = 4 * s
    fill_rounded(im, (b1, b1, w - b1, h - b1), 11 * s, [
        (0.0, (126, 130, 136, 235)),
        (1.0, (86, 90, 96, 235)),
    ])
    b2 = 6 * s
    fill_rounded(im, (b2, b2, w - b2, h - b2), 9 * s, [
        (0.0, (66, 68, 72, 222)),
        (0.5, (50, 52, 56, 226)),
        (1.0, (42, 44, 48, 232)),
    ])
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_speech_bubble(tw=240, th=112) -> Image.Image:
    """Crisp white rounded speech bubble with thin black outline and bottom-right pointer tail."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    body_h = h - 20 * s
    # Outer black stroke
    d.rounded_rectangle([2 * s, 2 * s, w - 2 * s, body_h], radius=12 * s, fill=(252, 253, 255, 248), outline=(28, 30, 34, 255), width=3 * s)
    # Speech tail pointing down-right toward NPC
    tail = [(w - 58 * s, body_h - 3 * s), (w - 30 * s, body_h - 3 * s), (w - 22 * s, h - 2 * s)]
    d.polygon(tail, fill=(252, 253, 255, 248))
    d.line([tail[0], tail[2], tail[1]], fill=(28, 30, 34, 255), width=3 * s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_target_bar(tw=520, th=68) -> Image.Image:
    """Classic Wonder King 2010 black+silver+gold monster/boss HP frame (matching 1_uisource_196)."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    fill_rounded(im, (0, 0, w, h), 14 * s, [(0.0, (12, 12, 14, 250)), (1.0, (6, 6, 8, 252))])
    b1 = 2 * s
    fill_rounded(im, (b1, b1, w - b1, h - b1), 12 * s, [
        (0.0, (242, 212, 114, 250)),
        (0.5, (194, 144, 48, 250)),
        (1.0, (226, 182, 84, 250)),
    ])
    b2 = 5 * s
    fill_rounded(im, (b2, b2, w - b2, h - b2), 9 * s, [
        (0.0, (34, 36, 42, 240)),
        (0.5, (20, 22, 26, 244)),
        (1.0, (14, 16, 20, 248)),
    ])
    # Recessed HP groove
    fill_rounded(im, (14 * s, 38 * s, w - 14 * s, h - 10 * s), 6 * s, [
        (0.0, (10, 11, 14, 248)), (1.0, (22, 24, 28, 248))
    ], border_color=(164, 134, 72, 190), border_width=s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 6 — CHAT WINDOW (Exact match to 1_UIsource_148 & Reference)
# ==============================================================================
def make_hud_chat_body(tw=760, th=216) -> Image.Image:
    """Translucent charcoal chat frame with crisp black outer + thin silver inner border."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    fill_rounded(im, (0, 0, w, h), 12 * s, [(0.0, (14, 15, 18, 242)), (1.0, (8, 9, 12, 248))])
    b1 = 2 * s
    fill_rounded(im, (b1, b1, w - b1, h - b1), 10 * s, [
        (0.0, (168, 174, 182, 215)),
        (1.0, (112, 118, 126, 210)),
    ])
    b2 = 4 * s
    fill_rounded(im, (b2, b2, w - b2, h - b2), 8 * s, [
        (0.0, (58, 60, 64, 198)),
        (0.5, (48, 50, 54, 204)),
        (1.0, (42, 44, 48, 212)),
    ])
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_chat_tab(active: bool, tw=116, th=36) -> Image.Image:
    """Black pill tab with left glowing gold dot (active) or silver dot (inactive), zero text baked."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    r = 10 * s
    if active:
        rim = [(0.0, (238, 242, 248, 255)), (1.0, (168, 174, 184, 255))]
        body = [(0.0, (36, 38, 44, 252)), (0.5, (14, 16, 20, 252)), (1.0, (24, 26, 30, 252))]
    else:
        rim = [(0.0, (164, 170, 178, 220)), (1.0, (108, 114, 122, 220))]
        body = [(0.0, (30, 32, 36, 218)), (1.0, (14, 16, 20, 224))]
    fill_rounded(im, (0, 0, w, h), r, [(0.0, (8, 8, 10, 250)), (1.0, (8, 8, 10, 250))])
    fill_rounded(im, (2 * s, 2 * s, w - 2 * s, h - 2 * s), r - 2 * s, rim)
    fill_rounded(im, (4 * s, 4 * s, w - 4 * s, h - 4 * s), r - 4 * s, body)
    # Signature left dot orb (golden if active, bright silver if inactive)
    ov = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(ov)
    cx, cy = 15 * s, h // 2
    dr = 7.5 * s
    if active:
        d.ellipse([cx - dr, cy - dr, cx + dr, cy + dr], fill=(255, 198, 46, 255), outline=(112, 62, 6, 255), width=s)
        d.ellipse([cx - dr * 0.55, cy - dr * 0.65, cx + dr * 0.35, cy - dr * 0.05], fill=(255, 250, 210, 220))
    else:
        d.ellipse([cx - dr, cy - dr, cx + dr, cy + dr], fill=(176, 182, 190, 240), outline=(58, 62, 68, 240), width=s)
        d.ellipse([cx - dr * 0.5, cy - dr * 0.6, cx + dr * 0.3, cy - dr * 0.05], fill=(242, 246, 250, 180))
    im.alpha_composite(ov)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_chat_scroll_btn(direction: str, tw=40, th=40) -> Image.Image:
    """Black circular button with silver rim and bright yellow up/down triangle."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0
    r = w * 0.45
    d = ImageDraw.Draw(im)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(16, 18, 22, 252), outline=(218, 224, 232, 255), width=2 * s)
    d.ellipse([cx - r + 2.5 * s, cy - r + 2.5 * s, cx + r - 2.5 * s, cy + r - 2.5 * s], outline=(48, 52, 58, 220), width=s)
    if direction == "up":
        pts = [(cx, cy - 6.5 * s), (cx + 6.5 * s, cy + 4.5 * s), (cx - 6.5 * s, cy + 4.5 * s)]
    else:
        pts = [(cx, cy + 6.5 * s), (cx + 6.5 * s, cy - 4.5 * s), (cx - 6.5 * s, cy - 4.5 * s)]
    d.polygon(pts, fill=(255, 206, 38, 255))
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_chat_input_bar(tw=760, th=44) -> Image.Image:
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    fill_rounded(im, (0, 0, w, h), 8 * s, [(0.0, (14, 15, 18, 245)), (1.0, (8, 9, 12, 250))])
    b = 2 * s
    fill_rounded(im, (b, b, w - b, h - b), 6 * s, [
        (0.0, (28, 30, 34, 232)), (1.0, (16, 18, 22, 240))
    ], border_color=(148, 154, 164, 185), border_width=s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_chat_micro_icon(kind: str, tw=36, th=36) -> Image.Image:
    """The 3 tiny circular utility icons on top-left of the chat header (speech, scroll/J, info)."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0
    r = w * 0.44
    d = ImageDraw.Draw(im)
    if kind == "msg":
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(42, 68, 94, 255), outline=(218, 228, 238, 255), width=2 * s)
        d.rounded_rectangle([cx - 6 * s, cy - 5 * s, cx + 6 * s, cy + 3 * s], radius=3 * s, fill=(138, 212, 255, 255))
        d.polygon([(cx - 2 * s, cy + 3 * s), (cx + 2 * s, cy + 3 * s), (cx - 4 * s, cy + 7 * s)], fill=(138, 212, 255, 255))
    elif kind == "log":
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(38, 32, 22, 255), outline=(228, 210, 156, 255), width=2 * s)
        d.arc([cx - 4.5 * s, cy - 1 * s, cx + 3.5 * s, cy + 6.5 * s], 10, 175, fill=(255, 212, 62, 255), width=2 * s + 2)
        d.line([(cx + 3 * s, cy - 6 * s), (cx + 3 * s, cy + 3 * s)], fill=(255, 212, 62, 255), width=2 * s + 2)
    else:  # info
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(22, 26, 32, 255), outline=(218, 224, 232, 255), width=2 * s)
        d.ellipse([cx - 1.8 * s, cy - 7 * s, cx + 1.8 * s, cy - 3.4 * s], fill=(246, 248, 252, 255))
        d.rounded_rectangle([cx - 1.8 * s, cy - 1.5 * s, cx + 1.8 * s, cy + 7 * s], radius=s, fill=(246, 248, 252, 255))
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 7 — ACTION & SKILL HOTKEY BAR (Exact match to 1_UIsource_148 & Ref)
# ==============================================================================
def make_hud_hotkey_bar_frame(tw=848, th=120) -> Image.Image:
    """
    Signature Wonder King 2010 horizontal 8-slot metallic pill bar + right shield/wing cluster.
    Proportional 2x HD remaster of 1_UIsource_148 (0, 756)-(415, 804).
    """
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))

    # Left main 8-slot pill section (occupies x=0..726 @2x, vertically centered h_bar=92 @2x)
    bar_x0 = 2 * s
    bar_x1 = 726 * s
    bar_y0 = 14 * s
    bar_y1 = h - 14 * s
    r_bar = 22 * s
    fill_rounded(im, (bar_x0, bar_y0, bar_x1, bar_y1), r_bar, [(0.0, (10, 10, 12, 255)), (1.0, (6, 6, 8, 255))])
    fill_rounded(im, (bar_x0 + 3 * s, bar_y0 + 3 * s, bar_x1 - 3 * s, bar_y1 - 3 * s), r_bar - 3 * s, [
        (0.0, (238, 242, 248, 255)),
        (0.28, (186, 192, 202, 255)),
        (0.55, (118, 124, 134, 255)),
        (0.85, (176, 182, 192, 255)),
        (1.0, (224, 228, 234, 255)),
    ])
    fill_rounded(im, (bar_x0 + 7 * s, bar_y0 + 7 * s, bar_x1 - 7 * s, bar_y1 - 7 * s), r_bar - 7 * s, [
        (0.0, (32, 34, 38, 250)),
        (0.5, (16, 18, 22, 252)),
        (1.0, (24, 26, 30, 252)),
    ])

    # Right integrated wing/teardrop cluster housing Up, Down, and Swap buttons
    wing = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    wd = ImageDraw.Draw(wing)
    c_top = (748 * s, 32 * s, 30 * s)
    c_bot = (748 * s, h - 32 * s, 30 * s)
    c_rgt = (808 * s, h // 2, 34 * s)
    for cx, cy, r in (c_top, c_bot, c_rgt):
        wd.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(10, 10, 12, 255))
    wd.polygon([
        (748 * s, 2 * s), (818 * s, h // 2 - 31 * s),
        (818 * s, h // 2 + 31 * s), (748 * s, h - 2 * s),
        (718 * s, h - 32 * s), (718 * s, 32 * s),
    ], fill=(10, 10, 12, 255))
    silver_mask = Image.new("L", (w, h), 0)
    sd = ImageDraw.Draw(silver_mask)
    for cx, cy, r in (c_top, c_bot, c_rgt):
        ri = r - 3 * s
        sd.ellipse([cx - ri, cy - ri, cx + ri, cy + ri], fill=255)
    sd.polygon([
        (748 * s, 5 * s), (815 * s, h // 2 - 28 * s),
        (815 * s, h // 2 + 28 * s), (748 * s, h - 5 * s),
        (721 * s, h - 32 * s), (721 * s, 32 * s),
    ], fill=255)
    sgrad = vertical_gradient((w, h), [
        (0.0, (244, 248, 252, 255)),
        (0.32, (194, 200, 210, 255)),
        (0.60, (128, 134, 144, 255)),
        (1.0, (216, 222, 232, 255)),
    ])
    wing.alpha_composite(multiply_alpha(sgrad, silver_mask))
    im.alpha_composite(wing)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_hotkey_slot(hover: bool, tw=76, th=76) -> Image.Image:
    """Rounded dark glossy hotkey square matching 1_UIsource_148 8-slot bar."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    if hover:
        rim = [(0.0, (255, 232, 124, 255)), (0.5, (246, 172, 32, 255)), (1.0, (255, 220, 96, 255))]
        inner = [(0.0, (44, 48, 58, 242)), (0.5, (20, 22, 28, 246)), (1.0, (26, 30, 38, 246))]
    else:
        rim = [(0.0, (212, 218, 226, 250)), (0.5, (124, 130, 140, 245)), (1.0, (186, 192, 202, 250))]
        inner = [(0.0, (36, 38, 44, 240)), (0.48, (14, 16, 20, 246)), (1.0, (20, 22, 26, 246))]
    fill_rounded(im, (0, 0, w, h), 14 * s, [(0.0, (8, 9, 12, 252)), (1.0, (8, 9, 12, 252))])
    fill_rounded(im, (2 * s, 2 * s, w - 2 * s, h - 2 * s), 12 * s, rim)
    fill_rounded(im, (5 * s, 5 * s, w - 5 * s, h - 5 * s), 9 * s, inner)
    add_top_gloss(im, (6 * s, 6 * s, w - 6 * s, h - 6 * s), 8 * s, alpha_top=74 if not hover else 102, alpha_bot=4, height_ratio=0.44)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_hotkey_nav_btn(kind: str, tw=44, th=44) -> Image.Image:
    """Black glossy circular cluster button with bold yellow up/down/swap arrows."""
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w / 2.0, h / 2.0
    r = w * 0.45
    d = ImageDraw.Draw(im)
    d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(12, 14, 18, 255), outline=(42, 46, 52, 255), width=2 * s)
    d.ellipse([cx - r * 0.72, cy - r * 0.84, cx + r * 0.72, cy - r * 0.02], fill=(255, 255, 255, 52))
    yel = (255, 204, 24, 255)
    if kind == "up":
        pts = [(cx, cy - 8.5 * s), (cx + 8 * s, cy + 5.5 * s), (cx - 8 * s, cy + 5.5 * s)]
        d.polygon(pts, fill=yel)
    elif kind == "down":
        pts = [(cx, cy + 8.5 * s), (cx + 8 * s, cy - 5.5 * s), (cx - 8 * s, cy - 5.5 * s)]
        d.polygon(pts, fill=yel)
    else:  # swap (bold opposing golden arrows)
        d.line([(cx - 7 * s, cy - 4 * s), (cx + 4 * s, cy - 4 * s)], fill=yel, width=3 * s)
        d.polygon([(cx + 9 * s, cy - 4 * s), (cx + 2 * s, cy - 9 * s), (cx + 2 * s, cy + 1 * s)], fill=yel)
        d.line([(cx - 4 * s, cy + 4 * s), (cx + 7 * s, cy + 4 * s)], fill=yel, width=3 * s)
        d.polygon([(cx - 9 * s, cy + 4 * s), (cx - 2 * s, cy - 1 * s), (cx - 2 * s, cy + 9 * s)], fill=yel)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# MODULE 8 — BOTTOM EXP BAR & SYSTEM MENU (Exact match to 1_UIsource_148 & Ref)
# ==============================================================================
def make_hud_bottom_dock_bar(tw=1024, th=96) -> Image.Image:
    """
    Signature Wonder King 2010 Bottom Dock Bar:
    - Top black strip (y=0..22 @2x) housing the segmented EXP bar across the screen
    - Sweeping black curved shoulder on the left (x=0..90 @2x) framing the 'XX.XX% / EXP' label
    - Clean bright white-silver glossy dock shelf (y=22..96 @2x) for the white pill System Menu buttons
    """
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))

    # Full bright white-silver lower dock background
    dock_y = 22 * s
    dock_grad = vertical_gradient((w, h - dock_y), [
        (0.0, (254, 255, 255, 252)),
        (0.32, (244, 247, 251, 252)),
        (0.75, (226, 231, 238, 254)),
        (1.0, (204, 210, 220, 255)),
    ])
    im.alpha_composite(dock_grad, (0, dock_y))

    # Top black EXP strip + curved left EXP badge block (matching 1_UIsource_148 y=118..166)
    top_blk = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    td = ImageDraw.Draw(top_blk)
    # Full top black band
    td.rectangle([0, 0, w - 1, dock_y + 2 * s], fill=(10, 11, 14, 255))
    # Left black shoulder block for "EXP" (x=0..76 @2x) with smooth curved inner corner
    td.rectangle([0, 0, 72 * s, h - 1], fill=(10, 11, 14, 255))
    # Curved concave transition at (72*s..98*s, dock_y..h)
    # Draw black square then cut a rounded corner of white-silver dock into it
    td.rectangle([72 * s, dock_y, 98 * s, dock_y + 26 * s], fill=(10, 11, 14, 255))
    # Cut out rounded corner on white dock
    cut_mask = Image.new("L", (w, h), 255)
    cd = ImageDraw.Draw(cut_mask)
    cd.rounded_rectangle([76 * s, dock_y + 2 * s, w + 40 * s, h + 40 * s], radius=24 * s, fill=0)
    top_blk = multiply_alpha(top_blk, cut_mask)
    im.alpha_composite(top_blk)

    # Crisp subtle hairline shadow along top of white dock & bottom border
    d = ImageDraw.Draw(im)
    d.line([(0, 0), (w - 1, 0)], fill=(6, 6, 8, 255), width=2 * s)
    d.line([(0, h - s), (w - 1, h - s)], fill=(128, 136, 148, 255), width=s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_exp_bar(filled: bool, tw=880, th=20, segments=20) -> Image.Image:
    """Segmented EXP track or fiery orange-yellow glossy segmented EXP fill."""
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    if filled:
        grad = horizontal_gradient((w, h), [
            (0.0, (255, 112, 16, 255)),
            (0.45, (255, 168, 24, 255)),
            (1.0, (255, 224, 58, 255)),
        ])
        mask = rounded_mask((w, h), 3 * s)
        im.alpha_composite(multiply_alpha(grad, mask))
        add_top_gloss(im, (0, 0, w, h), 3 * s, alpha_top=140, alpha_bot=10, height_ratio=0.48)
    else:
        fill_rounded(im, (0, 0, w, h), 3 * s, [
            (0.0, (56, 58, 62, 255)),
            (0.5, (38, 40, 44, 255)),
            (1.0, (52, 54, 58, 255)),
        ], border_color=(14, 15, 18, 255), border_width=s)
    # Crisp vertical black segment dividers matching the original 2010 segmented EXP bar
    d = ImageDraw.Draw(im)
    for i in range(1, segments):
        sx = int(round((w * i) / segments))
        d.rectangle([sx - s, 0, sx, h - 1], fill=(10, 11, 14, 245))
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_hud_menu_pill(state: str, tw=184, th=56) -> Image.Image:
    """
    Signature Wonder King 2010 white glossy rounded pill button for System Menu.
    States: normal (clean bright white-silver), hover (soft sky-blue luminous tint), pressed (recessed).
    Zero text baked!
    """
    s = 2
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    r = h // 2

    if state == "hover":
        outer = [(0.0, (116, 156, 224, 245)), (1.0, (72, 112, 192, 250))]
        bezel = [(0.0, (255, 255, 255, 255)), (0.55, (230, 240, 255, 255)), (1.0, (192, 212, 246, 255))]
        body = [(0.0, (255, 255, 255, 255)), (0.45, (244, 248, 255, 255)), (1.0, (216, 228, 248, 255))]
    elif state == "pressed":
        outer = [(0.0, (96, 104, 118, 245)), (1.0, (124, 132, 146, 245))]
        bezel = [(0.0, (182, 188, 198, 255)), (1.0, (226, 230, 238, 255))]
        body = [(0.0, (210, 216, 226, 255)), (0.5, (226, 231, 238, 255)), (1.0, (238, 242, 248, 255))]
    else:  # normal
        outer = [(0.0, (158, 166, 178, 235)), (1.0, (108, 116, 128, 245))]
        bezel = [(0.0, (255, 255, 255, 255)), (0.5, (236, 240, 246, 255)), (1.0, (196, 202, 212, 255))]
        body = [(0.0, (255, 255, 255, 255)), (0.52, (246, 248, 252, 255)), (0.85, (226, 230, 238, 255)), (1.0, (206, 212, 222, 255))]

    fill_rounded(im, (0, 0, w, h), r, outer)
    fill_rounded(im, (2 * s, 2 * s, w - 2 * s, h - 2 * s), r - 2 * s, bezel)
    fill_rounded(im, (5 * s, 5 * s, w - 5 * s, h - 5 * s), r - 5 * s, body)
    add_top_gloss(im, (8 * s, 4 * s, w - 8 * s, h - 4 * s), max(4, r - 6 * s),
                  alpha_top=145 if state != "pressed" else 60, alpha_bot=6, height_ratio=0.45)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


# ==============================================================================
# AUTHENTIC PIXEL ART ICONS EXTRACTED DIRECTLY FROM 1_UIsource_148_ARGB1555.png
# ==============================================================================
def extract_authentic_menu_icons(atlas: Image.Image) -> dict:
    """
    Surgically extract the 9 authentic pixel-art menu icons from 1_UIsource_148_ARGB1555.png
    with clean transparent backgrounds (zero text remnants, zero white pill halo),
    centered cleanly at 44x44 (@2x crisp nearest).
    """
    # Exact tight bounding boxes excluding English letters on the right
    specs = {
        "icon_character.png":   ((5, 173, 21, 192), 168),
        "icon_skill.png":       ((269, 173, 286, 193), 168),
        "icon_quest.png":       ((522, 173, 539, 193), 168),
        "icon_item.png":        ((10, 203, 27, 222), 198),
        "icon_community.png":   ((262, 204, 276, 222), 198),
        "icon_pet.png":         ((521, 203, 538, 222), 198),
        "icon_party_forum.png": ((8, 234, 23, 253), 228),
        "icon_monsterbook.png": ((519, 233, 536, 253), 228),
        "icon_menu.png":        ((668, 759, 687, 777), 754),
    }

    out = {}
    for fname, (box, row_y0) in specs.items():
        x0, y0, x1, y1 = box
        crop = atlas.crop(box).copy()
        px = crop.load()
        w, h = crop.size

        # Sample neutral white/silver pill background per y from clean blank pill zone (x=293, row 1)
        bg_prof = {}
        for ry in range(h):
            py_in_pill = (y0 + ry) - row_y0
            sy = min(197, max(168, 168 + py_in_pill))
            bg_prof[ry] = atlas.getpixel((293, sy))[:3]

        vis = [[False] * w for _ in range(h)]
        q = deque()

        def is_pill_bg(r, g, b, ry):
            br, bg_, bb = bg_prof[ry]
            sat = max(r, g, b) - min(r, g, b)
            diff = abs(r - br) + abs(g - bg_) + abs(b - bb)
            return sat <= 18 and (
                diff <= 56
                or (r > 212 and g > 212 and b > 212)
                or (r > 152 and g > 152 and b > 152 and abs(r - b) <= 10)
            )

        for x in range(w):
            for y in (0, h - 1):
                r, g, b, a = px[x, y]
                if a == 0 or is_pill_bg(r, g, b, y):
                    vis[y][x] = True
                    q.append((x, y))
        for y in range(h):
            for x in (0, w - 1):
                if not vis[y][x]:
                    r, g, b, a = px[x, y]
                    if a == 0 or is_pill_bg(r, g, b, y):
                        vis[y][x] = True
                        q.append((x, y))

        while q:
            x, y = q.popleft()
            for nx, ny in ((x - 1, y), (x + 1, y), (x, y - 1), (x, y + 1)):
                if 0 <= nx < w and 0 <= ny < h and not vis[ny][nx]:
                    r, g, b, a = px[nx, ny]
                    if a == 0 or is_pill_bg(r, g, b, ny):
                        vis[ny][nx] = True
                        q.append((nx, ny))

        for y in range(h):
            for x in range(w):
                if vis[y][x]:
                    px[x, y] = (0, 0, 0, 0)

        # Clean stray lower-left corner shadow pixel on character icon
        if fname == "icon_character.png":
            for y in range(h - 3, h):
                for x in range(0, 3):
                    px[x, y] = (0, 0, 0, 0)

        # Clean micro-text "MENU" strip on bottom-right of menu icon
        if fname == "icon_menu.png":
            for y in range(h - 4, h):
                for x in range(4, w):
                    r, g, b, a = px[x, y]
                    if a > 0 and r > 175 and g > 195:
                        px[x, y] = (0, 0, 0, 0)

        # Trim tight and scale 2x crisp NEAREST centered in 44x44
        bb = crop.getbbox()
        if bb:
            crop = crop.crop(bb)
        up = crop.resize((crop.width * 2, crop.height * 2), Image.Resampling.NEAREST)
        canvas = Image.new("RGBA", (44, 44), (0, 0, 0, 0))
        ox = (44 - up.width) // 2
        oy = (44 - up.height) // 2
        canvas.alpha_composite(up, (max(0, ox), max(0, oy)))
        out[fname] = canvas

    return out


# ==============================================================================
# SOUND & QUICKSLOT ACTION ICONS (40x40 @2x — Clean RPG Icons)
# ==============================================================================
def make_icon_sound(enabled: bool, tw=44, th=44) -> Image.Image:
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    cx, cy = w // 2, h // 2
    d = ImageDraw.Draw(im)
    r = w * 0.42
    if enabled:
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(42, 146, 232, 255), outline=(18, 48, 98, 255), width=2 * s)
    else:
        d.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(112, 120, 134, 255), outline=(36, 42, 52, 255), width=2 * s)
    spk = [
        (cx - 10 * s, cy - 4 * s), (cx - 4 * s, cy - 4 * s),
        (cx + 2 * s, cy - 10 * s), (cx + 2 * s, cy + 10 * s),
        (cx - 4 * s, cy + 4 * s), (cx - 10 * s, cy + 4 * s),
    ]
    d.polygon(spk, fill=(248, 250, 255, 255), outline=(20, 28, 44, 255))
    d.line(spk + [spk[0]], fill=(20, 28, 44, 255), width=2 * s)
    if enabled:
        d.arc([cx - 2 * s, cy - 7 * s, cx + 9 * s, cy + 7 * s], 305, 55, fill=(255, 232, 96, 255), width=2 * s + 2)
        d.arc([cx, cy - 11 * s, cx + 14 * s, cy + 11 * s], 305, 55, fill=(255, 212, 64, 255), width=2 * s + 2)
    else:
        d.line([(cx - 10 * s, cy - 10 * s), (cx + 11 * s, cy + 11 * s)], fill=(48, 10, 12, 240), width=5 * s)
        d.line([(cx - 10 * s, cy - 10 * s), (cx + 11 * s, cy + 11 * s)], fill=(255, 76, 76, 255), width=3 * s)
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def make_action_icon(kind: str, tw=44, th=44) -> Image.Image:
    s = 4
    w, h = tw * s, th * s
    im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    cx, cy = w // 2, h // 2
    dark = (22, 24, 34, 255)
    if kind == "attack":
        blade = [(cx + 14 * s, cy - 14 * s), (cx + 7 * s, cy - 14 * s), (cx - 7 * s, cy + 1 * s), (cx - 1 * s, cy + 7 * s), (cx + 14 * s, cy - 7 * s)]
        d.polygon(blade, fill=(236, 244, 255, 255))
        d.polygon([(cx + 14 * s, cy - 14 * s), (cx - 4 * s, cy + 4 * s), (cx - 1 * s, cy + 7 * s), (cx + 14 * s, cy - 7 * s)], fill=(168, 190, 220, 255))
        d.line(blade + [blade[0]], fill=dark, width=2 * s)
        d.line([(cx - 11 * s, cy - 2 * s), (cx + 2 * s, cy + 11 * s)], fill=dark, width=5 * s)
        d.line([(cx - 10 * s, cy - 1 * s), (cx + 1 * s, cy + 10 * s)], fill=(255, 206, 54, 255), width=3 * s)
        d.line([(cx - 5 * s, cy + 5 * s), (cx - 12 * s, cy + 12 * s)], fill=dark, width=5 * s)
        d.line([(cx - 5 * s, cy + 5 * s), (cx - 12 * s, cy + 12 * s)], fill=(138, 76, 36, 255), width=3 * s)
        d.ellipse([cx - 15 * s, cy + 9 * s, cx - 9 * s, cy + 15 * s], fill=(242, 66, 66, 255), outline=dark, width=2 * s)
    elif kind == "dash":
        for oy, lx0, lx1 in ((-7, -15, -4), (0, -17, -6), (7, -14, -4)):
            d.line([(cx + lx0 * s, cy + oy * s), (cx + lx1 * s, cy + oy * s)], fill=(20, 56, 98, 230), width=4 * s)
            d.line([(cx + lx0 * s, cy + oy * s), (cx + lx1 * s, cy + oy * s)], fill=(104, 234, 255, 255), width=2 * s)
        boot = [(cx - 2 * s, cy - 11 * s), (cx + 8 * s, cy - 11 * s), (cx + 8 * s, cy + 3 * s), (cx + 15 * s, cy + 6 * s), (cx + 15 * s, cy + 12 * s), (cx - 4 * s, cy + 12 * s)]
        d.polygon(boot, fill=(64, 152, 246, 255))
        d.line(boot + [boot[0]], fill=dark, width=2 * s)
        d.rectangle([cx - 2 * s, cy - 11 * s, cx + 8 * s, cy - 6 * s], fill=(255, 208, 62, 255), outline=dark, width=2 * s)
        wing = [(cx - 2 * s, cy - 3 * s), (cx - 10 * s, cy - 10 * s), (cx - 8 * s, cy - 1 * s), (cx - 2 * s, cy + 2 * s)]
        d.polygon(wing, fill=(255, 248, 214, 255))
        d.line(wing + [wing[0]], fill=dark, width=2 * s)
    elif kind == "jump":
        d.ellipse([cx - 12 * s, cy + 6 * s, cx + 12 * s, cy + 14 * s], outline=(112, 236, 255, 240), width=2 * s + 2)
        arrow = [(cx, cy - 15 * s), (cx + 12 * s, cy - 2 * s), (cx + 5 * s, cy - 2 * s), (cx + 5 * s, cy + 10 * s), (cx - 5 * s, cy + 10 * s), (cx - 5 * s, cy - 2 * s), (cx - 12 * s, cy - 2 * s)]
        d.polygon(arrow, fill=(92, 232, 118, 255))
        d.polygon([(cx, cy - 14 * s), (cx + 9 * s, cy - 3 * s), (cx, cy - 5 * s), (cx - 9 * s, cy - 3 * s)], fill=(196, 255, 168, 230))
        d.line(arrow + [arrow[0]], fill=dark, width=2 * s)
    elif kind == "interact":
        d.ellipse([cx - 13 * s, cy - 13 * s, cx + 13 * s, cy + 13 * s], fill=(32, 148, 224, 175), outline=dark, width=2 * s)
        d.ellipse([cx - 10 * s, cy - 10 * s, cx + 10 * s, cy + 10 * s], outline=(128, 240, 255, 255), width=2 * s + 2)
        star = [(cx, cy - 10 * s), (cx + 3 * s, cy - 3 * s), (cx + 10 * s, cy), (cx + 3 * s, cy + 3 * s), (cx, cy + 10 * s), (cx - 3 * s, cy + 3 * s), (cx - 10 * s, cy), (cx - 3 * s, cy - 3 * s)]
        d.polygon(star, fill=(255, 234, 112, 255))
        d.line(star + [star[0]], fill=(120, 64, 10, 255), width=s + 1)
    elif kind == "rest":
        d.ellipse([cx - 13 * s, cy - 12 * s, cx + 13 * s, cy + 13 * s], fill=(42, 166, 92, 195), outline=dark, width=2 * s)
        d.line([(cx - 9 * s, cy + 9 * s), (cx + 9 * s, cy + 4 * s)], fill=(122, 68, 28, 255), width=3 * s)
        d.line([(cx - 9 * s, cy + 4 * s), (cx + 9 * s, cy + 9 * s)], fill=(154, 88, 38, 255), width=3 * s)
        flame_out = [(cx, cy - 11 * s), (cx + 8 * s, cy + 2 * s), (cx + 4 * s, cy + 7 * s), (cx - 4 * s, cy + 7 * s), (cx - 8 * s, cy + 2 * s)]
        d.polygon(flame_out, fill=(255, 148, 28, 255))
        d.line(flame_out + [flame_out[0]], fill=dark, width=2 * s)
        d.polygon([(cx, cy - 5 * s), (cx + 4 * s, cy + 3 * s), (cx, cy + 6 * s), (cx - 4 * s, cy + 3 * s)], fill=(255, 240, 128, 255))
    return im.resize((tw, th), Image.Resampling.LANCZOS)


def save_asset(name: str, im: Image.Image, registry: dict, stage_paprika: bool = True):
    im.save(os.path.join(OUT_DIR, name), "PNG")
    im.save(os.path.join(MASTERS_DIR, name), "PNG")
    if stage_paprika:
        im.save(os.path.join(PAPRIKA_STAGE, name), "PNG")
    registry[name] = im


def main():
    # Clean staging dir to ensure zero stale sprites
    for f in os.listdir(PAPRIKA_STAGE):
        p = os.path.join(PAPRIKA_STAGE, f)
        if os.path.isfile(p):
            os.remove(p)

    atlas_148 = Image.open(ATLAS_148).convert("RGBA")
    reg = {}

    # --- Module 1: Player Status ---
    lv_orb = make_hud_lv_orb(244, 240)
    name_pill = make_hud_name_pill(248, 56)
    hp_frame = make_hud_stat_bar_frame("hp", 312, 52)
    mp_frame = make_hud_stat_bar_frame("mp", 312, 52)
    bar_hp = make_hud_bar_fill("hp", 264, 26)
    bar_mp = make_hud_bar_fill("mp", 264, 26)
    save_asset("hud_lv_orb.png", lv_orb, reg)
    save_asset("hud_name_pill.png", name_pill, reg)
    save_asset("hud_hp_bar_frame.png", hp_frame, reg)
    save_asset("hud_mp_bar_frame.png", mp_frame, reg)
    save_asset("hud_bar_fill_hp.png", bar_hp, reg)
    save_asset("hud_bar_fill_mp.png", bar_mp, reg)

    # --- Module 2: Top Ticker & Channel Bar ---
    top_pill = make_hud_top_pill_bar(640, 48)
    util_tray = make_hud_top_utility_tray(272, 64)
    save_asset("hud_top_pill_bar.png", top_pill, reg)
    save_asset("hud_top_utility_tray.png", util_tray, reg)
    save_asset("hud_top_btn_help.png", make_hud_top_round_btn("help", 48, 48), reg)
    save_asset("hud_top_btn_settings.png", make_hud_top_round_btn("settings", 48, 48), reg)
    save_asset("hud_top_btn_minimize.png", make_hud_top_round_btn("minimize", 48, 48), reg)
    save_asset("hud_top_btn_close.png", make_hud_top_round_btn("close", 48, 48), reg)

    # --- Module 3: Minimap Interface ---
    save_asset("hud_minimap_frame.png", make_hud_minimap_frame(440, 176), reg)
    save_asset("hud_minimap_btn_minus.png", make_hud_minimap_zoom_btn("-", 40, 40), reg)
    save_asset("hud_minimap_btn_plus.png", make_hud_minimap_zoom_btn("+", 40, 40), reg)

    # --- Module 4: Quest Tracker Panel ---
    save_asset("hud_quest_tracker_header.png", make_hud_quest_tracker_header(360, 56), reg)
    save_asset("hud_quest_tracker_body.png", make_hud_quest_tracker_body(360, 220), reg)
    save_asset("hud_quest_btn_minus.png", make_hud_quest_toggle_btn("-", 44, 44), reg)
    save_asset("hud_quest_btn_plus.png", make_hud_quest_toggle_btn("+", 44, 44), reg)

    # --- Module 5: Dialogue / Tutorial Popup & Target Bar ---
    save_asset("hud_tutorial_banner.png", make_hud_tutorial_banner(760, 128), reg)
    save_asset("hud_speech_bubble.png", make_hud_speech_bubble(240, 112), reg)
    save_asset("hud_target_bar.png", make_hud_target_bar(520, 68), reg)

    # --- Module 6: Chat Window ---
    save_asset("hud_chat_body.png", make_hud_chat_body(760, 216), reg)
    save_asset("hud_chat_tab_active.png", make_hud_chat_tab(True, 116, 36), reg)
    save_asset("hud_chat_tab_inactive.png", make_hud_chat_tab(False, 116, 36), reg)
    save_asset("hud_chat_scroll_up.png", make_hud_chat_scroll_btn("up", 40, 40), reg)
    save_asset("hud_chat_scroll_down.png", make_hud_chat_scroll_btn("down", 40, 40), reg)
    save_asset("hud_chat_input_bar.png", make_hud_chat_input_bar(760, 44), reg)
    save_asset("hud_chat_icon_msg.png", make_hud_chat_micro_icon("msg", 36, 36), reg)
    save_asset("hud_chat_icon_log.png", make_hud_chat_micro_icon("log", 36, 36), reg)
    save_asset("hud_chat_icon_info.png", make_hud_chat_micro_icon("info", 36, 36), reg)

    # --- Module 7: Action & Skill Hotkey Bar ---
    save_asset("hud_hotkey_bar_frame.png", make_hud_hotkey_bar_frame(848, 120), reg)
    save_asset("hud_hotkey_slot_normal.png", make_hud_hotkey_slot(False, 76, 76), reg)
    save_asset("hud_hotkey_slot_hover.png", make_hud_hotkey_slot(True, 76, 76), reg)
    save_asset("hud_hotkey_btn_up.png", make_hud_hotkey_nav_btn("up", 44, 44), reg)
    save_asset("hud_hotkey_btn_down.png", make_hud_hotkey_nav_btn("down", 44, 44), reg)
    save_asset("hud_hotkey_btn_swap.png", make_hud_hotkey_nav_btn("swap", 44, 44), reg)

    # --- Module 8: Bottom EXP Bar & System Menu ---
    save_asset("hud_bottom_dock_bar.png", make_hud_bottom_dock_bar(1024, 96), reg)
    save_asset("hud_exp_bar_track.png", make_hud_exp_bar(False, 880, 20, 20), reg)
    save_asset("hud_exp_bar_fill.png", make_hud_exp_bar(True, 880, 20, 20), reg)
    save_asset("hud_menu_pill_normal.png", make_hud_menu_pill("normal", 184, 56), reg)
    save_asset("hud_menu_pill_hover.png", make_hud_menu_pill("hover", 184, 56), reg)
    save_asset("hud_menu_pill_pressed.png", make_hud_menu_pill("pressed", 184, 56), reg)

    # 9 authentic pixel-art icons from 1_UIsource_148 (ZERO Gift Box / Item Mall)
    menu_icons = extract_authentic_menu_icons(atlas_148)
    for fname, im in menu_icons.items():
        save_asset(fname, im, reg)

    # Sound & Quickslot action icons (also saved to Godot classic dir + Paprika)
    save_asset("icon_sound_on.png", make_icon_sound(True, 44, 44), reg)
    save_asset("icon_sound_off.png", make_icon_sound(False, 44, 44), reg)
    save_asset("icon_action_attack.png", make_action_icon("attack", 44, 44), reg)
    save_asset("icon_action_dash.png", make_action_icon("dash", 44, 44), reg)
    save_asset("icon_action_jump.png", make_action_icon("jump", 44, 44), reg)
    save_asset("icon_action_interact.png", make_action_icon("interact", 44, 44), reg)
    save_asset("icon_action_rest.png", make_action_icon("rest", 44, 44), reg)

    # Keep backwards-compatible alias files in Godot OUT_DIR so no legacy reference breaks
    aliases = {
        "classic_lv_orb.png": "hud_lv_orb.png",
        "classic_bar_hp.png": "hud_bar_fill_hp.png",
        "classic_bar_mp.png": "hud_bar_fill_mp.png",
        "classic_bar_exp.png": "hud_exp_bar_fill.png",
        "classic_bottom_bar.png": "hud_bottom_dock_bar.png",
        "classic_quickslot_cell.png": "hud_hotkey_slot_normal.png",
        "classic_quickslot_hover.png": "hud_hotkey_slot_hover.png",
        "classic_target_bar.png": "hud_target_bar.png",
        "classic_minimap_frame.png": "hud_minimap_frame.png",
        "classic_minimap_header.png": "hud_top_pill_bar.png",
        "classic_status_plate.png": "hud_hp_bar_frame.png",
    }
    for alias, target in aliases.items():
        shutil.copyfile(os.path.join(OUT_DIR, target), os.path.join(OUT_DIR, alias))

    # ==========================================================================
    # Build Visual QA Showcase Sheet matching the exact 8-module Reference Layout
    # ==========================================================================
    W, H = 1600, 960
    qa = Image.new("RGBA", (W, H), (248, 250, 252, 255))
    d = ImageDraw.Draw(qa)

    def draw_caption(cx, y, text):
        tw_est = len(text) * 7 + 28
        d.rounded_rectangle([cx - tw_est // 2, y, cx + tw_est // 2, y + 22], radius=11, fill=(22, 42, 68, 255))
        d.text((cx - len(text) * 3, y + 5), text, fill=(246, 250, 255, 255))

    def paste_half(name, x, y, w=None, h=None):
        im = reg[name]
        tw_ = w or (im.width // 2)
        th_ = h or (im.height // 2)
        disp = im.resize((tw_, th_), Image.Resampling.LANCZOS)
        qa.alpha_composite(disp, (int(x), int(y)))

    # 1. Player Status Module (Top-Left)
    sx, sy = 100, 54
    paste_half("hud_lv_orb.png", sx, sy, 122, 120)
    paste_half("hud_name_pill.png", sx + 102, sy + 2, 124, 28)
    paste_half("hud_hp_bar_frame.png", sx + 88, sy + 34, 156, 26)
    paste_half("hud_bar_fill_hp.png", sx + 114, sy + 40, 120, 13)
    paste_half("hud_mp_bar_frame.png", sx + 88, sy + 64, 156, 26)
    paste_half("hud_bar_fill_mp.png", sx + 114, sy + 70, 120, 13)
    draw_caption(sx + 130, sy + 132, "PLAYER STATUS MODULE")

    # 2. Top Ticker & Channel Bar (Top-Center)
    tx, ty = 580, 56
    paste_half("hud_top_pill_bar.png", tx, ty, 320, 24)
    paste_half("hud_top_pill_bar.png", tx, ty + 32, 320, 24)
    paste_half("hud_top_utility_tray.png", tx + 92, ty + 62, 136, 32)
    paste_half("hud_top_btn_help.png", tx + 104, ty + 66, 24, 24)
    paste_half("hud_top_btn_settings.png", tx + 134, ty + 66, 24, 24)
    paste_half("hud_top_btn_minimize.png", tx + 164, ty + 66, 24, 24)
    paste_half("hud_top_btn_close.png", tx + 194, ty + 66, 24, 24)
    draw_caption(tx + 160, ty + 128, "TOP TICKER & CHANNEL BAR")

    # 3. Minimap Interface (Top-Right)
    mx, my = 1080, 56
    paste_half("hud_minimap_frame.png", mx, my, 290, 108)
    paste_half("hud_minimap_btn_minus.png", mx + 236, my + 80, 20, 20)
    paste_half("hud_minimap_btn_plus.png", mx + 260, my + 80, 20, 20)
    draw_caption(mx + 145, my + 128, "MINIMAP INTERFACE")

    # 4. Quest Tracker Panel (Middle-Left)
    qx, qy = 140, 290
    paste_half("hud_quest_tracker_header.png", qx, qy, 180, 28)
    paste_half("hud_quest_btn_minus.png", qx + 154, qy + 3, 22, 22)
    paste_half("hud_quest_tracker_body.png", qx, qy + 30, 180, 100)
    draw_caption(qx + 90, qy + 142, "QUEST TRACKER PANEL")

    # 5. Dialogue / Tutorial Popup (Middle-Center)
    dx, dy = 500, 260
    paste_half("hud_speech_bubble.png", dx + 45, dy, 130, 62)
    paste_half("hud_tutorial_banner.png", dx, dy + 60, 460, 74)
    paste_half("hud_target_bar.png", dx + 520, dy + 60, 260, 34)
    draw_caption(dx + 230, dy + 148, "DIALOGUE / TUTORIAL POPUP")

    # 6. Chat Window (Lower-Left)
    cx_, cy_ = 120, 530
    paste_half("hud_chat_icon_msg.png", cx_, cy_, 18, 18)
    paste_half("hud_chat_icon_log.png", cx_ + 20, cy_, 18, 18)
    paste_half("hud_chat_icon_info.png", cx_ + 40, cy_, 18, 18)
    for i in range(6):
        paste_half("hud_chat_tab_active.png" if i == 0 else "hud_chat_tab_inactive.png", cx_ + 66 + i * 54, cy_, 52, 18)
    paste_half("hud_chat_body.png", cx_, cy_ + 20, 390, 108)
    paste_half("hud_chat_scroll_up.png", cx_ + 8, cy_ + 30, 20, 20)
    paste_half("hud_chat_scroll_down.png", cx_ + 8, cy_ + 96, 20, 20)
    paste_half("hud_chat_input_bar.png", cx_, cy_ + 130, 390, 22)
    draw_caption(cx_ + 195, cy_ + 162, "CHAT WINDOW")

    # 7. Action & Skill Hotkey Bar (Lower-Right)
    hx, hy = 860, 570
    paste_half("hud_hotkey_bar_frame.png", hx, hy, 424, 60)
    for i in range(8):
        paste_half("hud_hotkey_slot_hover.png" if i == 0 else "hud_hotkey_slot_normal.png", hx + 11 + i * 43, hy + 11, 38, 38)
    paste_half("hud_hotkey_btn_up.png", hx + 363, hy + 5, 22, 22)
    paste_half("hud_hotkey_btn_down.png", hx + 363, hy + 33, 22, 22)
    paste_half("hud_hotkey_btn_swap.png", hx + 393, hy + 19, 22, 22)
    draw_caption(hx + 212, hy + 78, "ACTION & SKILL HOTKEY BAR")

    # 8. Bottom EXP Bar & System Menu (Footer — Anti-P2W: 9 clean pills)
    bx, by = 140, 816
    paste_half("hud_bottom_dock_bar.png", bx, by, 1320, 56)
    paste_half("hud_exp_bar_track.png", bx + 96, by + 2, 1210, 10)
    paste_half("hud_exp_bar_fill.png", bx + 96, by + 2, 460, 10)
    menu_names = [
        ("icon_character.png", "Personagem"),
        ("icon_skill.png", "Skills"),
        ("icon_quest.png", "Missões"),
        ("icon_item.png", "Itens"),
        ("icon_community.png", "Comunidade"),
        ("icon_pet.png", "Pet"),
        ("icon_party_forum.png", "Grupo"),
        ("icon_monsterbook.png", "Livro"),
        ("icon_menu.png", "Menu"),
    ]
    for i, (ic_name, lbl) in enumerate(menu_names):
        px_ = bx + 114 + i * 130
        paste_half("hud_menu_pill_hover.png" if i == 0 else "hud_menu_pill_normal.png", px_, by + 20, 122, 30)
        paste_half(ic_name, px_ + 8, by + 24, 22, 22)
        d.text((px_ + 36, by + 30), lbl, fill=(32, 36, 44, 255))
    draw_caption(W // 2, by - 28, "BOTTOM EXP BAR & SYSTEM MENU (ANTI-P2W PT-BR)")

    qa.convert("RGB").save(QA_PATH, "PNG")
    print(f"[OK] Generated {len(reg)} authentic 2x HD HUD assets in {OUT_DIR}")
    print(f"[OK] Staged {len(os.listdir(PAPRIKA_STAGE))} Paprika sprites in {PAPRIKA_STAGE}")
    print(f"[OK] Visual QA sheet saved to {QA_PATH}")


if __name__ == "__main__":
    main()

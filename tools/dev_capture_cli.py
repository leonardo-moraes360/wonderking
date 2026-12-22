#!/usr/bin/env python3
"""
CLI de Captura, Telemetria e Análise de Vídeo/Áudio para o Wonder King DevInspector.

Comunica-se com o servidor HTTP local do DevInspector (Godot 4.7.2, padrão 127.0.0.1:19876),
gera contact sheets numerados com Pillow e analisa arquivos WAV + metadados de frames/estado
sem depender de ffmpeg.

Uso:
  python3 tools/dev_capture_cli.py health [--pretty]
  python3 tools/dev_capture_cli.py state [--pretty]
  python3 tools/dev_capture_cli.py tree [--pretty]
  python3 tools/dev_capture_cli.py audio [--pretty]
  python3 tools/dev_capture_cli.py screenshot [--out /tmp/wk_live_frame.png]
  python3 tools/dev_capture_cli.py reload [auto|scene|catalogs|inventory|skills|monsterbook|shop]
  python3 tools/dev_capture_cli.py restart
  python3 tools/dev_capture_cli.py record [--seconds 5] [--fps 12] [--no-audio]
  python3 tools/dev_capture_cli.py dump
  python3 tools/dev_capture_cli.py analyze [capture_dir | --last]
  python3 tools/dev_capture_cli.py tail [--lines 40] [--errors-only]
  python3 tools/dev_capture_cli.py pw-audio [--seconds 5] [--out /tmp/wk_pw_audio.wav]
"""

from __future__ import annotations

import argparse
import json
import math
import os
import shutil
import signal
import struct
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import wave
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw, ImageFont

DEFAULT_DEV_URL = os.environ.get("WK_DEV_URL", "http://127.0.0.1:19876").rstrip("/")
LAST_CAPTURE_POINTER = Path("/tmp/wk_last_capture.txt")
TELEMETRY_LOG_DEFAULT = Path("/tmp/wk_live_telemetry.jsonl")
REPO_ROOT = Path(__file__).resolve().parents[1]
FONT_BOLD_CANDIDATES = [
    REPO_ROOT / "client" / "assets" / "fonts" / "ui" / "NotoSans-Bold.ttf",
    Path("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"),
]
FONT_REG_CANDIDATES = [
    REPO_ROOT / "client" / "assets" / "fonts" / "ui" / "NotoSans-Regular.ttf",
    Path("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"),
]

SILENCE_THRESHOLD_DB = -55.0
CLIP_THRESHOLD_16BIT = 32700
STUTTER_RENDER_MS = 33.3
STUTTER_DT_FALLBACK_MS = 50.0
STUTTER_DT_RATIO = 1.6


# ---------------------------------------------------------------------------
# HTTP client helpers (stdlib urllib only)
# ---------------------------------------------------------------------------

def http_request(
    base_url: str,
    method: str,
    path: str,
    body: dict[str, Any] | None = None,
    query: dict[str, str] | None = None,
    timeout: float = 15.0,
) -> tuple[int, Any]:
    url = base_url.rstrip("/") + path
    if query:
        url += "?" + urllib.parse.urlencode(query)
    data_bytes = None
    headers = {"Accept": "application/json"}
    if body is not None:
        data_bytes = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"

    req = urllib.request.Request(url, data=data_bytes, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode("utf-8", errors="replace")
            try:
                return resp.status, json.loads(raw) if raw.strip() else {}
            except json.JSONDecodeError:
                return resp.status, {"raw": raw}
    except urllib.error.HTTPError as exc:
        raw = exc.read().decode("utf-8", errors="replace") if exc.fp else ""
        try:
            parsed = json.loads(raw) if raw.strip() else {"error": str(exc)}
        except json.JSONDecodeError:
            parsed = {"error": str(exc), "raw": raw}
        return exc.code, parsed
    except urllib.error.URLError as exc:
        raise RuntimeError(
            f"Não foi possível conectar ao DevInspector em {url}: {exc.reason}\n"
            "Dica: inicie o client com WK_DEV_TOOLS=1 (ou ./tools/dev_run.sh)."
        ) from exc


def print_json(obj: Any) -> None:
    print(json.dumps(obj, indent=2, ensure_ascii=False))


# ---------------------------------------------------------------------------
# WAV analysis (pure stdlib: wave + struct + math)
# ---------------------------------------------------------------------------

def _decode_pcm_samples(raw_bytes: bytes, sampwidth: int) -> list[int]:
    """Decode interleaved PCM samples into signed integer amplitudes + fullscale."""
    if not raw_bytes:
        return []
    if sampwidth == 1:
        # 8-bit WAV is unsigned [0..255], centered at 128 -> shift to signed [-128..127]
        return [b - 128 for b in raw_bytes]
    if sampwidth == 2:
        count = len(raw_bytes) // 2
        return list(struct.unpack(f"<{count}h", raw_bytes[: count * 2]))
    if sampwidth == 3:
        out: list[int] = []
        n = len(raw_bytes) - (len(raw_bytes) % 3)
        for i in range(0, n, 3):
            b0, b1, b2 = raw_bytes[i], raw_bytes[i + 1], raw_bytes[i + 2]
            val = b0 | (b1 << 8) | (b2 << 16)
            if val & 0x800000:
                val -= 0x1000000
            out.append(val)
        return out
    if sampwidth == 4:
        count = len(raw_bytes) // 4
        return list(struct.unpack(f"<{count}i", raw_bytes[: count * 4]))
    raise ValueError(f"Largura de amostra WAV não suportada: {sampwidth} bytes")


def _fullscale_for_width(sampwidth: int) -> float:
    return float(1 << (sampwidth * 8 - 1))


def _amp_to_db(val: float, fullscale: float) -> float:
    if val <= 0.0 or fullscale <= 0.0:
        return -120.0
    return round(20.0 * math.log10(val / fullscale), 2)


def analyze_wav(wav_path: Path, window_sec: float = 0.5) -> dict[str, Any]:
    if not wav_path.is_file():
        return {"exists": False, "path": str(wav_path)}

    size_bytes = wav_path.stat().st_size
    if size_bytes < 44:
        return {
            "exists": True,
            "valid": False,
            "path": str(wav_path),
            "size_bytes": size_bytes,
            "error": "Arquivo WAV vazio ou truncado (< 44 bytes)",
        }

    try:
        with wave.open(str(wav_path), "rb") as wf:
            channels = wf.getnchannels()
            sampwidth = wf.getsampwidth()
            sample_rate = wf.getframerate()
            total_frames = wf.getnframes()
            comptype = wf.getcomptype()
            if comptype != "NONE":
                return {
                    "exists": True,
                    "valid": False,
                    "path": str(wav_path),
                    "error": f"Compressão WAV não suportada: {comptype}",
                }

            duration_sec = (total_frames / float(sample_rate)) if sample_rate > 0 else 0.0
            fullscale = _fullscale_for_width(sampwidth)
            clip_threshold = int(round((CLIP_THRESHOLD_16BIT / 32768.0) * fullscale))

            frames_per_window = max(1, int(round(sample_rate * window_sec)))
            windows: list[dict[str, Any]] = []
            total_sq = 0.0
            total_samples = 0
            overall_peak = 0
            total_clipped = 0

            frame_cursor = 0
            while frame_cursor < total_frames:
                chunk_frames = min(frames_per_window, total_frames - frame_cursor)
                raw = wf.readframes(chunk_frames)
                samples = _decode_pcm_samples(raw, sampwidth)
                if not samples:
                    break

                win_sq = 0.0
                win_peak = 0
                win_clipped = 0
                for s in samples:
                    a = abs(s)
                    win_sq += float(s) * float(s)
                    if a > win_peak:
                        win_peak = a
                    if a >= clip_threshold:
                        win_clipped += 1

                win_rms = math.sqrt(win_sq / len(samples))
                win_rms_db = _amp_to_db(win_rms, fullscale)
                win_peak_db = _amp_to_db(float(win_peak), fullscale)

                start_s = round(frame_cursor / float(sample_rate), 3) if sample_rate > 0 else 0.0
                end_s = round((frame_cursor + chunk_frames) / float(sample_rate), 3) if sample_rate > 0 else 0.0
                windows.append({
                    "start_sec": start_s,
                    "end_sec": end_s,
                    "rms_db": win_rms_db,
                    "peak_db": win_peak_db,
                    "silent": win_rms_db < SILENCE_THRESHOLD_DB,
                    "clipped_samples": win_clipped,
                })

                total_sq += win_sq
                total_samples += len(samples)
                if win_peak > overall_peak:
                    overall_peak = win_peak
                total_clipped += win_clipped
                frame_cursor += chunk_frames
    except (wave.Error, ValueError, OSError) as exc:
        return {
            "exists": True,
            "valid": False,
            "path": str(wav_path),
            "size_bytes": size_bytes,
            "error": str(exc),
        }

    overall_rms = math.sqrt(total_sq / total_samples) if total_samples > 0 else 0.0
    overall_rms_db = _amp_to_db(overall_rms, fullscale)
    overall_peak_db = _amp_to_db(float(overall_peak), fullscale)

    # Agrupa trechos contíguos de silêncio (< -55 dB)
    silence_segments: list[dict[str, float]] = []
    cur_start: float | None = None
    cur_end: float = 0.0
    silent_win_count = 0
    for w in windows:
        if w["silent"]:
            silent_win_count += 1
            if cur_start is None:
                cur_start = w["start_sec"]
            cur_end = w["end_sec"]
        else:
            if cur_start is not None:
                silence_segments.append({
                    "start_sec": cur_start,
                    "end_sec": cur_end,
                    "duration_sec": round(cur_end - cur_start, 3),
                })
                cur_start = None
    if cur_start is not None:
        silence_segments.append({
            "start_sec": cur_start,
            "end_sec": cur_end,
            "duration_sec": round(cur_end - cur_start, 3),
        })

    silence_ratio_pct = round((silent_win_count / len(windows)) * 100.0, 1) if windows else 100.0
    clip_ratio_pct = round((total_clipped / total_samples) * 100.0, 4) if total_samples > 0 else 0.0

    is_muted = (total_samples == 0) or (overall_rms_db < SILENCE_THRESHOLD_DB and overall_peak_db < SILENCE_THRESHOLD_DB)
    has_clipping = total_clipped > 0

    warnings: list[str] = []
    if is_muted:
        warnings.append("ÁUDIO MUDO detectado (RMS e pico abaixo de -55 dB)")
    elif silence_ratio_pct >= 80.0:
        warnings.append(f"Alta taxa de silêncio ({silence_ratio_pct}% das janelas < -55 dB)")
    if has_clipping:
        warnings.append(f"CLIPPING detectado ({total_clipped} amostras >= {clip_threshold}, {clip_ratio_pct}%)")

    return {
        "exists": True,
        "valid": True,
        "path": str(wav_path),
        "size_bytes": size_bytes,
        "sample_rate": sample_rate,
        "channels": channels,
        "bits_per_sample": sampwidth * 8,
        "total_frames": total_frames,
        "duration_sec": round(duration_sec, 3),
        "overall_rms_db": overall_rms_db,
        "peak_db": overall_peak_db,
        "peak_abs": overall_peak,
        "clipped_samples": total_clipped,
        "clip_ratio_pct": clip_ratio_pct,
        "silence_ratio_pct": silence_ratio_pct,
        "silence_segments": silence_segments,
        "is_muted": is_muted,
        "has_clipping": has_clipping,
        "warnings": warnings,
        "windows_500ms": windows,
    }


# ---------------------------------------------------------------------------
# Contact Sheet Generator (Pillow)
# ---------------------------------------------------------------------------

def _load_font(candidates: list[Path], size: int) -> ImageFont.FreeTypeFont | ImageFont.ImageFont:
    for path in candidates:
        if path.is_file():
            try:
                return ImageFont.truetype(str(path), size=size)
            except OSError:
                pass
    return ImageFont.load_default()


def build_contact_sheet(
    capture_dir: Path,
    frame_paths: list[Path],
    meta_by_index: dict[int, dict[str, Any]],
    stutter_indices: set[int],
    summary_line: str,
    cols: int = 4,
    thumb_width: int = 320,
    max_frames: int = 64,
) -> Path | None:
    if not frame_paths:
        return None

    selected = frame_paths
    if len(frame_paths) > max_frames:
        # Subamostra uniformemente preservando primeiro e último frame
        step = (len(frame_paths) - 1) / float(max_frames - 1)
        selected = [frame_paths[int(round(i * step))] for i in range(max_frames)]

    with Image.open(selected[0]) as first_img:
        src_w, src_h = first_img.size
    thumb_w = max(160, thumb_width)
    thumb_h = max(90, int(round(thumb_w * (src_h / float(max(1, src_w))))))

    cols = max(1, min(cols, len(selected)))
    rows = int(math.ceil(len(selected) / float(cols)))

    pad = 10
    label_h = 24
    banner_h = 44
    cell_w = thumb_w + 4
    cell_h = thumb_h + label_h + 4
    canvas_w = pad + cols * (cell_w + pad)
    canvas_h = banner_h + pad + rows * (cell_h + pad)

    sheet = Image.new("RGB", (canvas_w, canvas_h), (18, 20, 28))
    draw = ImageDraw.Draw(sheet)
    font_title = _load_font(FONT_BOLD_CANDIDATES, 15)
    font_cell = _load_font(FONT_REG_CANDIDATES, 11)

    # Banner superior
    draw.rectangle([(0, 0), (canvas_w, banner_h)], fill=(28, 32, 46))
    draw.line([(0, banner_h - 1), (canvas_w, banner_h - 1)], fill=(214, 136, 50), width=2)
    draw.text((pad, 13), summary_line, fill=(248, 238, 208), font=font_title)

    t0_ms: float | None = None
    for idx_in_meta in sorted(meta_by_index.keys()):
        raw_t = meta_by_index[idx_in_meta].get("t_ms")
        if isinstance(raw_t, (int, float)):
            t0_ms = float(raw_t)
            break

    for pos_i, fpath in enumerate(selected):
        r = pos_i // cols
        c = pos_i % cols
        x0 = pad + c * (cell_w + pad)
        y0 = banner_h + pad + r * (cell_h + pad)

        # Extrai índice real do nome frame_0000.png
        fidx = pos_i
        stem = fpath.stem
        if "_" in stem:
            tail = stem.rsplit("_", 1)[-1]
            if tail.isdigit():
                fidx = int(tail)

        meta = meta_by_index.get(fidx, {})
        t_ms = meta.get("t_ms")
        if isinstance(t_ms, (int, float)) and t0_ms is not None:
            rel_s = (float(t_ms) - t0_ms) / 1000.0
        else:
            rel_s = 0.0
        fps_val = meta.get("fps")
        peak_l = meta.get("audio_peak_l_db")
        peak_r = meta.get("audio_peak_r_db")

        parts = [f"F{fidx:03d}", f"{rel_s:.2f}s"]
        if isinstance(fps_val, (int, float)):
            parts.append(f"{fps_val:.0f}fps")
        if isinstance(peak_l, (int, float)) or isinstance(peak_r, (int, float)):
            pl = float(peak_l) if isinstance(peak_l, (int, float)) else -120.0
            pr = float(peak_r) if isinstance(peak_r, (int, float)) else pl
            parts.append(f"{max(pl, pr):.1f}dB")

        is_stutter = fidx in stutter_indices
        border_col = (235, 72, 68) if is_stutter else (76, 86, 114)
        header_bg = (88, 26, 28) if is_stutter else (34, 38, 54)

        draw.rectangle([(x0, y0), (x0 + cell_w, y0 + cell_h)], fill=(24, 26, 36), outline=border_col, width=2)
        draw.rectangle([(x0 + 2, y0 + 2), (x0 + cell_w - 2, y0 + label_h)], fill=header_bg)
        label_txt = " | ".join(parts) + (" [STUTTER]" if is_stutter else "")
        draw.text((x0 + 6, y0 + 6), label_txt, fill=(245, 246, 250), font=font_cell)

        try:
            with Image.open(fpath) as im:
                rgb = im.convert("RGB")
                if rgb.size != (thumb_w, thumb_h):
                    rgb = rgb.resize((thumb_w, thumb_h), Image.Resampling.BILINEAR)
                sheet.paste(rgb, (x0 + 2, y0 + label_h + 2))
        except OSError:
            draw.text((x0 + 12, y0 + label_h + 20), "Erro ao abrir PNG", fill=(255, 110, 110), font=font_cell)

    out_path = capture_dir / "contact_sheet.png"
    sheet.save(out_path, format="PNG", optimize=True)
    return out_path


# ---------------------------------------------------------------------------
# Capture Directory Analyzer
# ---------------------------------------------------------------------------

def _load_json_safe(path: Path) -> Any:
    if not path.is_file():
        return None
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return None


def analyze_capture_dir(
    capture_dir: Path,
    force_sheet: bool = False,
    cols: int = 4,
    thumb_width: int = 320,
) -> dict[str, Any]:
    if not capture_dir.is_dir():
        raise FileNotFoundError(f"Diretório de captura não encontrado: {capture_dir}")

    # 1. Frames PNG
    frames_subdir = capture_dir / "frames"
    if frames_subdir.is_dir():
        frame_paths = sorted(frames_subdir.glob("frame_*.png"))
        if not frame_paths:
            frame_paths = sorted(frames_subdir.glob("*.png"))
    else:
        frame_paths = sorted(p for p in capture_dir.glob("*.png") if p.name != "contact_sheet.png")

    # 2. frames_meta.json
    raw_meta = _load_json_safe(capture_dir / "frames_meta.json")
    meta_list: list[dict[str, Any]] = []
    fps_target: float | None = None
    if isinstance(raw_meta, list):
        meta_list = [m for m in raw_meta if isinstance(m, dict)]
    elif isinstance(raw_meta, dict):
        if isinstance(raw_meta.get("fps_target"), (int, float)):
            fps_target = float(raw_meta["fps_target"])
        inner = raw_meta.get("frames", [])
        if isinstance(inner, list):
            meta_list = [m for m in inner if isinstance(m, dict)]

    meta_by_index: dict[int, dict[str, Any]] = {}
    fps_values: list[float] = []
    stutter_frames: list[dict[str, Any]] = []
    stutter_indices: set[int] = set()
    maps_visited: list[int] = []

    prev_t: float | None = None
    for i, m in enumerate(meta_list):
        idx = int(m.get("index", i))
        meta_by_index[idx] = m
        fps = m.get("fps")
        if isinstance(fps, (int, float)) and fps > 0:
            fps_values.append(float(fps))
        mid = m.get("map_id")
        if isinstance(mid, int) and mid not in maps_visited:
            maps_visited.append(mid)

        dt_ms = m.get("dt_ms")
        t_ms = m.get("t_ms")
        if not isinstance(dt_ms, (int, float)) and isinstance(t_ms, (int, float)):
            if prev_t is not None:
                dt_ms = float(t_ms) - prev_t
            prev_t = float(t_ms)
        elif isinstance(t_ms, (int, float)):
            prev_t = float(t_ms)

        render_ms = m.get("render_frame_ms", m.get("frame_ms"))
        if isinstance(render_ms, (int, float)) and float(render_ms) > 0:
            if float(render_ms) > STUTTER_RENDER_MS:
                stutter_indices.add(idx)
                stutter_frames.append({"index": idx, "render_frame_ms": round(float(render_ms), 2), "t_ms": t_ms})
        elif isinstance(fps, (int, float)) and float(fps) > 0:
            est_ms = 1000.0 / float(fps)
            if est_ms > STUTTER_RENDER_MS:
                stutter_indices.add(idx)
                stutter_frames.append({"index": idx, "fps": round(float(fps), 2), "est_frame_ms": round(est_ms, 2), "t_ms": t_ms})
        elif isinstance(dt_ms, (int, float)) and float(dt_ms) > 0:
            if fps_target is not None and fps_target > 0:
                dt_limit = (1000.0 / fps_target) * STUTTER_DT_RATIO
            else:
                dt_limit = STUTTER_DT_FALLBACK_MS
            if float(dt_ms) > dt_limit:
                stutter_indices.add(idx)
                stutter_frames.append({"index": idx, "dt_ms": round(float(dt_ms), 2), "t_ms": t_ms})

    duration_sec = 0.0
    if len(meta_list) >= 2:
        t_first = meta_list[0].get("t_ms")
        t_last = meta_list[-1].get("t_ms")
        if isinstance(t_first, (int, float)) and isinstance(t_last, (int, float)) and t_last >= t_first:
            duration_sec = round((float(t_last) - float(t_first)) / 1000.0, 3)

    avg_fps = round(sum(fps_values) / len(fps_values), 2) if fps_values else None
    min_fps = round(min(fps_values), 2) if fps_values else None
    max_fps = round(max(fps_values), 2) if fps_values else None

    # 3. state.json (schema #47: errors, ws_recent, open_windows, game_state, network, audio)
    state_doc = _load_json_safe(capture_dir / "state.json") or {}
    raw_errors = state_doc.get("errors", state_doc.get("recent_errors", []))
    raw_warnings = state_doc.get("warnings", state_doc.get("recent_warnings", []))
    ws_events = state_doc.get(
        "ws_recent",
        state_doc.get("ws_packets", state_doc.get("recent_ws", state_doc.get("last_ws_packets", []))),
    )
    if not isinstance(raw_errors, list):
        raw_errors = []
    if not isinstance(raw_warnings, list):
        raw_warnings = []
    if not isinstance(ws_events, list):
        ws_events = []

    errors_list: list[Any] = []
    warnings_list: list[Any] = list(raw_warnings)
    for item in raw_errors:
        if isinstance(item, dict) and str(item.get("kind", item.get("level", ""))).lower() in ("warning", "warn"):
            warnings_list.append(item)
        else:
            errors_list.append(item)

    # 4. audio.wav
    wav_path = capture_dir / "audio.wav"
    audio_report = analyze_wav(wav_path)

    # 5. contact_sheet.png
    sheet_path = capture_dir / "contact_sheet.png"
    fps_txt = f"FPS avg={avg_fps} min={min_fps}" if avg_fps is not None else "FPS n/a"
    audio_txt = (
        f"Audio {audio_report['duration_sec']}s RMS={audio_report['overall_rms_db']}dB Peak={audio_report['peak_db']}dB"
        if audio_report.get("valid")
        else "Sem áudio WAV"
    )
    summary_banner = f"{capture_dir.name}  |  {len(frame_paths)} frames ({duration_sec}s)  |  {fps_txt}  |  {audio_txt}"

    generated_sheet: str | None = None
    if frame_paths:
        if force_sheet or not sheet_path.is_file():
            out_s = build_contact_sheet(
                capture_dir=capture_dir,
                frame_paths=frame_paths,
                meta_by_index=meta_by_index,
                stutter_indices=stutter_indices,
                summary_line=summary_banner,
                cols=cols,
                thumb_width=thumb_width,
            )
            generated_sheet = str(out_s) if out_s else None
        else:
            generated_sheet = str(sheet_path)

    report = {
        "capture_dir": str(capture_dir),
        "contact_sheet": generated_sheet,
        "frames": {
            "png_count": len(frame_paths),
            "meta_count": len(meta_list),
            "fps_target": fps_target,
            "duration_sec": duration_sec,
            "avg_fps": avg_fps,
            "min_fps": min_fps,
            "max_fps": max_fps,
            "stutter_count": len(stutter_frames),
            "stutter_frames": stutter_frames[:25],
            "maps_visited": maps_visited,
        },
        "audio": audio_report,
        "telemetry": {
            "errors_count": len(errors_list),
            "warnings_count": len(warnings_list),
            "recent_errors": errors_list[-10:],
            "recent_warnings": warnings_list[-10:],
            "ws_events_count": len(ws_events),
            "recent_ws_events": ws_events[-10:],
        },
    }

    report_path = capture_dir / "report.json"
    report_path.write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    report["report_path"] = str(report_path)
    return report


def print_analysis_summary(report: dict[str, Any]) -> None:
    fr = report["frames"]
    au = report["audio"]
    tl = report["telemetry"]
    print(f"=== Análise da Captura: {report['capture_dir']} ===")
    print(
        f"Frames : {fr['png_count']} PNGs (meta={fr['meta_count']}), "
        f"duração={fr['duration_sec']}s, FPS médio={fr['avg_fps']} (mín={fr['min_fps']}, máx={fr['max_fps']}), "
        f"stutters={fr['stutter_count']}"
    )
    if fr["maps_visited"]:
        print(f"Mapas  : {fr['maps_visited']}")
    if report.get("contact_sheet"):
        print(f"Sheet  : {report['contact_sheet']}")

    if au.get("valid"):
        flags = []
        if au.get("is_muted"):
            flags.append("MUDO")
        if au.get("has_clipping"):
            flags.append(f"CLIPPING({au['clipped_samples']})")
        flag_str = ", ".join(flags) if flags else "OK"
        print(
            f"Áudio  : {au['duration_sec']}s @ {au['sample_rate']}Hz {au['channels']}ch {au['bits_per_sample']}bit | "
            f"RMS={au['overall_rms_db']} dB | Pico={au['peak_db']} dB | Silêncio={au['silence_ratio_pct']}% | Status={flag_str}"
        )
        for w in au.get("warnings", []):
            print(f"  [!] {w}")
    elif au.get("exists"):
        print(f"Áudio  : inválido ({au.get('error', 'erro desconhecido')})")
    else:
        print("Áudio  : não encontrado (audio.wav ausente)")

    print(f"Estado : erros={tl['errors_count']}, warnings={tl['warnings_count']}, pacotes WS={tl['ws_events_count']}")
    for err in tl.get("recent_errors", [])[-5:]:
        print(f"  [ERR] {err}")
    print(f"Report : {report.get('report_path')}")


# ---------------------------------------------------------------------------
# Subcommand handlers
# ---------------------------------------------------------------------------

def cmd_simple_get(args: argparse.Namespace, endpoint: str, kind: str) -> int:
    status, data = http_request(args.url, "GET", endpoint, timeout=args.timeout)
    if args.pretty and isinstance(data, dict):
        if kind == "health":
            print(
                f"DevInspector OK={data.get('ok')} pid={data.get('pid')} fps={data.get('fps')} "
                f"frame_ms={data.get('frame_ms')} map={data.get('map_id')} scene={data.get('scene')} "
                f"recording={data.get('recording')} hmr={data.get('hmr_enabled')} headless={data.get('headless')}"
            )
        elif kind == "audio":
            print(
                f"Áudio ({data.get('driver')}): muted={data.get('muted')} L={data.get('peak_l_db')} dB | "
                f"R={data.get('peak_r_db')} dB | clips={data.get('clip_count')} | rec={data.get('recording')} | "
                f"bgm={data.get('bgm')} (playing={data.get('bgm_playing')}) | sfx={data.get('active_sfx')}/{data.get('sfx_pool_size')}"
            )
        elif kind == "state":
            gs = data.get("game_state", data)
            ws_list = data.get("ws_recent", data.get("ws_packets", data.get("recent_ws", [])))
            print(
                f"Mapa={gs.get('current_map_id')} ({gs.get('current_map_name')}) | "
                f"Player={gs.get('active_char_name')} | Janelas={data.get('open_windows', [])} | "
                f"Erros={len(data.get('errors', []))} | WS={len(ws_list)}"
            )
        elif kind == "tree":
            nodes = data.get("nodes", [])
            print(f"Árvore de nós visíveis ({len(nodes)}):")
            for n in nodes[:60]:
                if isinstance(n, dict):
                    print(f"  {n.get('path')} [{n.get('class')}] vis={n.get('visible')} z={n.get('z_index')} pos={n.get('pos', n.get('rect'))}")
        else:
            print_json(data)
    else:
        print_json(data)
    return 0 if 200 <= status < 300 else 1


def cmd_screenshot(args: argparse.Namespace) -> int:
    query = {"path": args.out} if args.out else None
    status, data = http_request(args.url, "GET", "/screenshot", query=query, timeout=args.timeout)
    if args.pretty and isinstance(data, dict) and data.get("ok"):
        print(f"Screenshot salvo: {data.get('path')} ({data.get('width')}x{data.get('height')})")
    else:
        print_json(data)
    return 0 if 200 <= status < 300 else 1


def cmd_reload(args: argparse.Namespace) -> int:
    status, data = http_request(args.url, "POST", "/reload", body={"target": args.target}, timeout=args.timeout)
    print_json(data)
    return 0 if 200 <= status < 300 else 1


def cmd_restart(args: argparse.Namespace) -> int:
    status, data = http_request(args.url, "POST", "/restart", body={}, timeout=args.timeout)
    print_json(data)
    return 0 if 200 <= status < 300 else 1


def cmd_dump(args: argparse.Namespace) -> int:
    status, data = http_request(args.url, "POST", "/capture/dump", body={}, timeout=args.timeout)
    if not (200 <= status < 300):
        print_json(data)
        return 1
    cap_dir_str = data.get("dir") if isinstance(data, dict) else None
    if cap_dir_str and Path(cap_dir_str).is_dir():
        report = analyze_capture_dir(Path(cap_dir_str), force_sheet=True)
        print_analysis_summary(report)
    else:
        print_json(data)
    return 0


def cmd_record(args: argparse.Namespace) -> int:
    max_sec = args.max_seconds if args.max_seconds else max(args.seconds + 5.0, 15.0)
    payload = {
        "fps": args.fps,
        "max_seconds": max_sec,
        "audio": not args.no_audio,
    }
    status, start_resp = http_request(args.url, "POST", "/capture/start", body=payload, timeout=args.timeout)
    if not (200 <= status < 300):
        print_json(start_resp)
        return 1

    print(f"[record] Gravando {args.seconds:.1f}s @ {args.fps} FPS (audio={not args.no_audio})...")
    time.sleep(max(0.1, args.seconds))

    status, dump_resp = http_request(args.url, "POST", "/capture/stop", body={}, timeout=max(args.timeout, 30.0))
    if status in (404, 405):
        status, dump_resp = http_request(args.url, "POST", "/capture/dump", body={}, timeout=max(args.timeout, 30.0))

    if not (200 <= status < 300):
        print_json(dump_resp)
        return 1

    cap_dir_str = dump_resp.get("dir") if isinstance(dump_resp, dict) else None
    if not cap_dir_str and LAST_CAPTURE_POINTER.is_file():
        cap_dir_str = LAST_CAPTURE_POINTER.read_text(encoding="utf-8").strip()

    if cap_dir_str and Path(cap_dir_str).is_dir():
        report = analyze_capture_dir(Path(cap_dir_str), force_sheet=True)
        print_analysis_summary(report)
        return 0

    print_json(dump_resp)
    return 0


def cmd_analyze(args: argparse.Namespace) -> int:
    target_dir: Path | None = None
    if args.capture_dir and not args.last:
        target_dir = Path(args.capture_dir)
    else:
        if not LAST_CAPTURE_POINTER.is_file():
            print(f"Erro: {LAST_CAPTURE_POINTER} não encontrado. Passe um diretório explicitamente.", file=sys.stderr)
            return 1
        pointed = LAST_CAPTURE_POINTER.read_text(encoding="utf-8").strip()
        if not pointed:
            print(f"Erro: {LAST_CAPTURE_POINTER} está vazio.", file=sys.stderr)
            return 1
        target_dir = Path(pointed)

    report = analyze_capture_dir(
        target_dir,
        force_sheet=args.force_sheet,
        cols=args.cols,
        thumb_width=args.thumb_width,
    )
    if args.json:
        print_json(report)
    else:
        print_analysis_summary(report)
    return 0


def cmd_tail(args: argparse.Namespace) -> int:
    log_path = Path(args.file)
    if not log_path.is_file():
        print(f"Arquivo de telemetria ainda não existe: {log_path}", file=sys.stderr)
        return 1

    lines = log_path.read_text(encoding="utf-8", errors="replace").splitlines()
    if args.errors_only:
        filtered: list[str] = []
        for ln in lines:
            try:
                ev = json.loads(ln)
                lvl = str(ev.get("level", ev.get("kind", ev.get("type", "")))).lower()
                if any(tok in lvl for tok in ("err", "warn", "fail", "exception", "script_error")):
                    filtered.append(ln)
            except json.JSONDecodeError:
                if "error" in ln.lower() or "warn" in ln.lower():
                    filtered.append(ln)
        lines = filtered

    tail_lines = lines[-max(1, args.lines):]
    for ln in tail_lines:
        if args.pretty:
            try:
                ev = json.loads(ln)
                ts = ev.get("ts", ev.get("t_ms", ""))
                kind = ev.get("kind", ev.get("type", ev.get("level", "event")))
                msg = ev.get("message", ev.get("msg", ev.get("detail", "")))
                if not msg:
                    msg = json.dumps({k: v for k, v in ev.items() if k not in ("ts", "t_ms", "kind", "type")}, ensure_ascii=False)
                print(f"[{ts}] {kind}: {msg}")
            except json.JSONDecodeError:
                print(ln)
        else:
            print(ln)
    return 0


def cmd_pw_audio(args: argparse.Namespace) -> int:
    pw_bin = shutil.which("pw-record") or "/usr/bin/pw-record"
    if not Path(pw_bin).is_file():
        print("Erro: /usr/bin/pw-record não encontrado neste sistema.", file=sys.stderr)
        return 1

    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    sample_count = max(1, int(round(args.seconds * args.rate)))

    cmd = [
        pw_bin,
        "-P", "stream.capture.sink=true",
        "--rate", str(args.rate),
        "--channels", str(args.channels),
        "--format", "s16",
        "--container", "wav",
        "--sample-count", str(sample_count),
    ]
    if args.target:
        cmd.extend(["--target", args.target])
    cmd.append(str(out_path))

    print(f"[pw-audio] Capturando {args.seconds:.1f}s do sink PipeWire -> {out_path} ...")
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        _, stderr_txt = proc.communicate(timeout=args.seconds + 3.0)
    except subprocess.TimeoutExpired:
        proc.send_signal(signal.SIGINT)
        try:
            _, stderr_txt = proc.communicate(timeout=3.0)
        except subprocess.TimeoutExpired:
            proc.kill()
            _, stderr_txt = proc.communicate()

    if not out_path.is_file() or out_path.stat().st_size < 44:
        print(f"Erro ao gravar áudio via PipeWire (rc={proc.returncode}): {stderr_txt.strip()}", file=sys.stderr)
        return 1

    audio_report = analyze_wav(out_path)
    if args.json:
        print_json(audio_report)
    else:
        print(f"=== Análise PipeWire WAV: {out_path} ===")
        if audio_report.get("valid"):
            print(
                f"Duração={audio_report['duration_sec']}s @ {audio_report['sample_rate']}Hz "
                f"{audio_report['channels']}ch {audio_report['bits_per_sample']}bit"
            )
            print(
                f"RMS={audio_report['overall_rms_db']} dB | Pico={audio_report['peak_db']} dB | "
                f"Silêncio={audio_report['silence_ratio_pct']}% | Clipping={audio_report['clipped_samples']}"
            )
            for w in audio_report.get("warnings", []):
                print(f"  [!] {w}")
        else:
            print(f"Erro: {audio_report.get('error')}")
    return 0


# ---------------------------------------------------------------------------
# Argument parser
# ---------------------------------------------------------------------------

def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="dev_capture_cli.py",
        description="CLI de captura e análise (frames/áudio/telemetria/HMR) para o Wonder King DevInspector.",
    )
    parser.add_argument("--url", default=DEFAULT_DEV_URL, help=f"URL base do DevInspector (padrão: {DEFAULT_DEV_URL})")
    parser.add_argument("--timeout", type=float, default=15.0, help="Timeout HTTP em segundos (padrão: 15)")
    parser.add_argument("--pretty", action="store_true", help="Exibe resumo legível em vez de JSON bruto")

    sub = parser.add_subparsers(dest="command", required=True)

    sub.add_parser("health", help="Consulta GET /health")
    sub.add_parser("state", help="Consulta GET /state")
    sub.add_parser("tree", help="Consulta GET /tree")
    sub.add_parser("audio", help="Consulta GET /audio/status")

    p_shot = sub.add_parser("screenshot", help="Captura frame atual via GET /screenshot")
    p_shot.add_argument("--out", default="/tmp/wk_live_frame.png", help="Caminho de saída dentro de /tmp/")

    p_rel = sub.add_parser("reload", help="Aciona Hot Module Reload via POST /reload")
    p_rel.add_argument(
        "target",
        nargs="?",
        default="auto",
        choices=["auto", "scene", "catalogs", "inventory", "skills", "monsterbook", "shop"],
        help="Alvo do HMR (padrão: auto)",
    )

    sub.add_parser("restart", help="Executa Fast Restart do client via POST /restart")
    sub.add_parser("dump", help="Salva dump instantâneo via POST /capture/dump e analisa")

    p_rec = sub.add_parser("record", help="Grava frames + áudio sincronizados, gera contact sheet e analisa")
    p_rec.add_argument("--seconds", type=float, default=5.0, help="Duração da gravação em segundos (padrão: 5)")
    p_rec.add_argument("--fps", type=int, default=12, help="Taxa de captura de frames (padrão: 12)")
    p_rec.add_argument("--max-seconds", type=float, default=0.0, help="Teto de segurança enviado ao servidor")
    p_rec.add_argument("--no-audio", action="store_true", help="Desativa captura de áudio durante a gravação")

    p_ana = sub.add_parser("analyze", help="Analisa um diretório de captura (gera contact_sheet.png + report.json)")
    p_ana.add_argument("capture_dir", nargs="?", help="Diretório de captura (ex.: /tmp/wk_capture_...)")
    p_ana.add_argument("--last", action="store_true", help="Lê o último diretório salvo em /tmp/wk_last_capture.txt")
    p_ana.add_argument("--force-sheet", action="store_true", help="Regenera contact_sheet.png mesmo se já existir")
    p_ana.add_argument("--cols", type=int, default=4, help="Colunas no contact sheet (padrão: 4)")
    p_ana.add_argument("--thumb-width", type=int, default=320, help="Largura de cada miniatura em px (padrão: 320)")
    p_ana.add_argument("--json", action="store_true", help="Imprime report.json completo no stdout")

    p_tail = sub.add_parser("tail", help="Lê as últimas linhas do log JSONL de telemetria")
    p_tail.add_argument("--lines", type=int, default=40, help="Quantidade de linhas (padrão: 40)")
    p_tail.add_argument("--errors-only", action="store_true", help="Mostra apenas erros e warnings")
    p_tail.add_argument("--file", default=str(TELEMETRY_LOG_DEFAULT), help="Caminho do arquivo JSONL")

    p_pw = sub.add_parser("pw-audio", help="Captura áudio direto do sink PipeWire via pw-record e analisa")
    p_pw.add_argument("--seconds", type=float, default=5.0, help="Duração em segundos (padrão: 5)")
    p_pw.add_argument("--out", default="/tmp/wk_pw_audio.wav", help="Arquivo WAV de saída")
    p_pw.add_argument("--rate", type=int, default=48000, help="Taxa de amostragem (padrão: 48000)")
    p_pw.add_argument("--channels", type=int, default=2, help="Número de canais (padrão: 2)")
    p_pw.add_argument("--target", default="", help="Target opcional do PipeWire (serial ou nome do nó)")
    p_pw.add_argument("--json", action="store_true", help="Imprime análise em JSON")

    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        if args.command == "health":
            return cmd_simple_get(args, "/health", "health")
        if args.command == "state":
            return cmd_simple_get(args, "/state", "state")
        if args.command == "tree":
            return cmd_simple_get(args, "/tree", "tree")
        if args.command == "audio":
            return cmd_simple_get(args, "/audio/status", "audio")
        if args.command == "screenshot":
            return cmd_screenshot(args)
        if args.command == "reload":
            return cmd_reload(args)
        if args.command == "restart":
            return cmd_restart(args)
        if args.command == "dump":
            return cmd_dump(args)
        if args.command == "record":
            return cmd_record(args)
        if args.command == "analyze":
            return cmd_analyze(args)
        if args.command == "tail":
            return cmd_tail(args)
        if args.command == "pw-audio":
            return cmd_pw_audio(args)
    except RuntimeError as exc:
        print(f"Erro: {exc}", file=sys.stderr)
        return 1
    except FileNotFoundError as exc:
        print(f"Erro: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

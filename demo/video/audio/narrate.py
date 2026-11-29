#!/usr/bin/env python3
"""Narration for the film: script -> one audio clip per chapter -> one timed track.

    python3 narrate.py --dry                              show every line against its chapter window (no network)
    ELEVENLABS_API_KEY=... python3 narrate.py --list-voices
    ELEVENLABS_API_KEY=... python3 narrate.py --voice <voice_id> [--speed 1.0] [--only 3,4]
    python3 narrate.py --from-dir ~/takes                 use YOUR recordings, named 01.wav ... 27.wav (or .mp3/.m4a)

Every number a line speaks is filled from data.js (the same file the film reads), so the voice and the picture
cannot disagree. A clip that does not fit its chapter is reported by name and the track is not built.
Output: narration/NN.<ext>, narration/track.wav (180 s, each line placed at its chapter start + 0.45 s).

NOTE: the ElevenLabs request follows their public API (text-to-speech, mp3_44100_128, eleven_multilingual_v2,
previous_text/next_text for continuity between lines). It has not been run against the live service from here:
no key was available. A rejected request prints the service's own error.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = HERE / "narration"
LEAD, TAIL, WORDS_PER_SEC = 0.45, 0.25, 2.4
TOTAL = 180.0


def load_script() -> list[dict]:
    data = json.loads((HERE.parent / "data.js").read_text().split("=", 1)[1].rstrip(";\n"))
    values = {"before": data["before"].get("bold-cta-v2", 0), "after": data["after"].get("bold-cta-v2", 0), "users": data["users"]}
    lines = json.loads((HERE / "narration.json").read_text())
    for line in lines:
        line["say"] = line["text"].format(**values)
    return lines


def duration(path: Path) -> float:
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", str(path)],
                         capture_output=True, text=True, check=True).stdout
    return float(out)


def room(line: dict) -> float:
    return (line["t"][1] - line["t"][0]) - LEAD - TAIL


def dry(lines: list[dict]) -> int:
    bad, chars = 0, 0
    print(f"{'#':>2} {'window':>11} {'room':>5} {'words':>5} {'est':>5}  text")
    for line in lines:
        words = len(line["say"].split())
        est = words / WORDS_PER_SEC
        ok = est <= room(line)
        bad += not ok
        chars += len(line["say"])
        print(f"{line['n']:>2} {line['t'][0]:>4}-{line['t'][1]:<4}s {room(line):>5.1f} {words:>5} {est:>5.1f}  {'' if ok else '!! TOO LONG  '}{line['say']}")
    print(f"\n{len(lines)} lines, {sum(len(l['say'].split()) for l in lines)} words, {chars} characters"
          f"{'' if not bad else f', {bad} too long'}")
    return 1 if bad else 0


def elevenlabs(path: Path, text: str, voice: str, key: str, prev: str, nxt: str, speed: float) -> None:
    body = {"text": text, "model_id": "eleven_multilingual_v2",
            "voice_settings": {"stability": 0.55, "similarity_boost": 0.75, "style": 0.15, "use_speaker_boost": True}}
    if speed != 1.0:
        body["voice_settings"]["speed"] = speed
    if prev:
        body["previous_text"] = prev
    if nxt:
        body["next_text"] = nxt
    req = urllib.request.Request(
        f"https://api.elevenlabs.io/v1/text-to-speech/{voice}?output_format=mp3_44100_128",
        data=json.dumps(body).encode(), method="POST",
        headers={"xi-api-key": key, "Content-Type": "application/json", "Accept": "audio/mpeg"})
    try:
        with urllib.request.urlopen(req, timeout=90) as r:
            path.write_bytes(r.read())
    except urllib.error.HTTPError as e:
        sys.exit(f"ElevenLabs refused line {path.stem}: HTTP {e.code} {e.read().decode(errors='replace')[:300]}")


def list_voices(key: str) -> None:
    req = urllib.request.Request("https://api.elevenlabs.io/v1/voices", headers={"xi-api-key": key})
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            voices = json.load(r)["voices"]
    except urllib.error.HTTPError as e:
        sys.exit(f"HTTP {e.code} {e.read().decode(errors='replace')[:300]}")
    for v in voices:
        labels = v.get("labels") or {}
        print(f"{v['voice_id']}  {v['name']:<22} {v.get('category', ''):<10} {labels.get('accent', '')} {labels.get('description', '')} {labels.get('gender', '')}")


def build_track(lines: list[dict], clips: dict[int, Path]) -> Path:
    inputs, chains, labels = [], [], []
    for k, line in enumerate(lines):
        inputs += ["-i", str(clips[line["n"]])]
        ms = int((line["t"][0] + LEAD) * 1000)
        chains.append(f"[{k}:a]aresample=44100,aformat=channel_layouts=mono,adelay={ms}[a{k}]")
        labels.append(f"[a{k}]")
    chains.append(f"{''.join(labels)}amix=inputs={len(lines)}:normalize=0:dropout_transition=0,apad=whole_dur={TOTAL},atrim=0:{TOTAL}[v]")
    track = OUT / "track.wav"
    subprocess.run(["ffmpeg", "-y", "-v", "error", *inputs, "-filter_complex", ";".join(chains), "-map", "[v]", "-ar", "44100", "-ac", "1", str(track)], check=True)
    return track


def api_key() -> str:
    """The ElevenLabs key: the environment first, then ELEVENLABS_API_KEY= in the project's own .env (git-ignored).
    It is read here and handed to the request header; it is never printed or logged."""
    if os.environ.get("ELEVENLABS_API_KEY"):
        return os.environ["ELEVENLABS_API_KEY"].strip()
    env_file = HERE.parents[2] / ".env"
    if env_file.is_file():
        for line in env_file.read_text().splitlines():
            if line.startswith("ELEVENLABS_API_KEY="):
                return line.split("=", 1)[1].strip().strip("'\"")
    return ""


def main() -> int:
    global OUT
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--dry", action="store_true")
    ap.add_argument("--list-voices", action="store_true")
    ap.add_argument("--voice")
    ap.add_argument("--speed", type=float, default=1.0)
    ap.add_argument("--only", help="comma separated line numbers to (re)generate")
    ap.add_argument("--from-dir", type=Path)
    ap.add_argument("--out-dir", type=Path, default=OUT, help="where clips and track.wav go (default: narration/)")
    args = ap.parse_args()
    OUT = args.out_dir
    lines = load_script()
    if args.dry:
        return dry(lines)
    OUT.mkdir(exist_ok=True)
    key = api_key()
    if args.list_voices:
        if not key:
            sys.exit("set ELEVENLABS_API_KEY first")
        list_voices(key)
        return 0
    clips: dict[int, Path] = {}
    if args.from_dir:
        for line in lines:
            found = next((p for ext in ("wav", "mp3", "m4a", "flac", "ogg") if (p := args.from_dir / f"{line['n']:02d}.{ext}").exists()), None)
            if not found:
                sys.exit(f"missing recording for line {line['n']}: {args.from_dir}/{line['n']:02d}.wav (or .mp3/.m4a)")
            clips[line["n"]] = found
    else:
        if not key or not args.voice:
            sys.exit("need ELEVENLABS_API_KEY and --voice <id> (see --list-voices), or --from-dir with your own recordings")
        only = {int(x) for x in args.only.split(",")} if args.only else None
        for i, line in enumerate(lines):
            path = OUT / f"{line['n']:02d}.mp3"
            if (only is None and not path.exists()) or (only and line["n"] in only):
                prev = lines[i - 1]["say"] if i else ""
                nxt = lines[i + 1]["say"] if i + 1 < len(lines) else ""
                print(f"line {line['n']:>2}: {line['say'][:60]}")
                elevenlabs(path, line["say"], args.voice, key, prev, nxt, args.speed)
            clips[line["n"]] = path
    over = []
    print(f"\n{'#':>2} {'room':>5} {'clip':>5}")
    for line in lines:
        d = duration(clips[line["n"]])
        flag = "" if d <= room(line) else "  !! LONGER THAN ITS CHAPTER"
        print(f"{line['n']:>2} {room(line):>5.1f} {d:>5.1f}{flag}")
        if flag:
            over.append(line["n"])
    if over:
        print(f"\nlines {over} do not fit. Re-run with --only {','.join(map(str, over))} --speed 1.1, or shorten them in narration.json.")
        return 1
    print("\ntrack:", build_track(lines, clips))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

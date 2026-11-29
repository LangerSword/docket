#!/usr/bin/env python3
"""Compose the film: the recorded HTML timeline, with the real TUI recording overlaid in its chapters, plus the bed.

    python3 compose.py [out.mp4]

The overlay windows come from the chapter table in film.html (video chapters) so a retime there moves them here.
"""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = Path(sys.argv[1]) if len(sys.argv) > 1 else HERE / "docket-demo.mp4"
TOTAL = 180
RECT = (110, 235, 1700, 700)  # x, y, w, h of the .vid panel in film.html
offset = json.loads((HERE / "raw" / "offset.json").read_text())["offset"]

# (film start, duration, clip start, crop (x,y,w,h) in the 1700x940 TUI frame or None for the whole frame, freeze extra seconds)
SEGMENTS = [
    (122.0, 4.0, 2.0, (0, 70, 1264, 520), 2.0),     # the demo release: every experiment on one axis (holds the last frame)
    (128.0, 7.0, 14.0, (336, 70, 1364, 561), 0.0),   # the live workspace: case detail and the audit matrix
    (141.0, 4.5, 22.0, (500, 10, 700, 288), 0.0),    # the ship dialog, SHIP typed
    (145.5, 5.5, 27.0, None, 0.0),                   # "Release shipped. Signed record saved", whole screen
]

inputs = ["-ss", f"{offset:.3f}", "-t", str(TOTAL), "-i", str(HERE / "raw" / "film.webm")]
chains, last = [], "[0:v]fps=30,format=yuv420p[base]"
chains.append(last)
prev = "base"
x, y, w, h = RECT
for k, (start, dur, ss, crop, freeze) in enumerate(SEGMENTS, start=1):
    inputs += ["-ss", str(ss), "-t", str(dur), "-i", str(HERE / "ship" / "tui.mp4")]
    f = "fps=30"
    if crop:
        cx, cy, cw, ch = crop
        f += f",crop={cw}:{ch}:{cx}:{cy},scale={w}:{h}:flags=lanczos"
    else:
        f += f",scale=-2:{h}:flags=lanczos,pad={w}:{h}:(ow-iw)/2:0:color=0x0b0c0f"
    if freeze:
        f += f",tpad=stop_mode=clone:stop_duration={freeze}"
    f += f",setpts=PTS-STARTPTS+{start}/TB,format=yuv420p"
    chains.append(f"[{k}:v]{f}[s{k}]")
    end = start + dur + freeze
    chains.append(f"[{prev}][s{k}]overlay={x}:{y}:enable='between(t,{start},{end})':eof_action=pass[o{k}]")
    prev = f"o{k}"

inputs += ["-t", str(TOTAL + 1), "-i", str(HERE / "bed.wav")]
audio_idx = len(SEGMENTS) + 1
chains.append(f"[{audio_idx}:a]atrim=0:{TOTAL},afade=t=in:st=0:d=0.6,afade=t=out:st={TOTAL - 3}:d=3,"
              f"loudnorm=I=-16:TP=-1.5:LRA=11[a]")
cmd = ["ffmpeg", "-y", "-v", "error", *inputs, "-filter_complex", ";".join(chains), "-map", f"[{prev}]", "-map", "[a]",
       "-t", str(TOTAL), "-c:v", "libx264", "-crf", "19", "-preset", "medium", "-pix_fmt", "yuv420p", "-r", "30",
       "-movflags", "+faststart", "-c:a", "aac", "-b:a", "192k", str(OUT)]
print("composing", OUT)
subprocess.run(cmd, check=True)
print("done")

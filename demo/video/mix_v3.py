#!/usr/bin/env python3
"""Build the live narration track and mux it under the recorded v3 film."""
from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
RAW = HERE / "raw-v3" / "film.webm"
OUT = Path.home() / "Videos" / "docket" / "docket-demo-v3.mp4"
BED = HERE / "bed.wav"
TOTAL = 180.0
VOICE_GAIN = "1.0"
BED_GAIN = "0.18"

meta = json.loads((HERE / "narration.json").read_text())
offset = json.loads((HERE / "raw-v3" / "offset.json").read_text())["offset"]

cmd = ["ffmpeg", "-y", "-v", "error", "-ss", f"{offset:.3f}", "-t", str(TOTAL), "-i", str(RAW),
       "-t", str(TOTAL + 1), "-i", str(BED)]
inputs = 2
chains = [
    f"[1:a]atrim=0:{TOTAL},volume={BED_GAIN},afade=t=in:st=0:d=0.8,afade=t=out:st={TOTAL - 3}:d=3[bed]",
]
mixes = ["[bed]"]
for item in meta:
    idx = inputs
    cmd += ["-i", str(HERE / "narration" / f"{item['i']:02d}.mp3")]
    start_ms = int(round((item["start"] + 0.15) * 1000))
    chains.append(f"[{idx}:a]aresample=48000,aformat=channel_layouts=stereo,volume={VOICE_GAIN},"
                  f"adelay={start_ms}|{start_ms}[n{item['i']}]")
    mixes.append(f"[n{item['i']}]")
    inputs += 1

chains.append("".join(mixes) + f"amix=inputs={len(mixes)}:duration=first:normalize=0,"
              "alimiter=limit=0.94,loudnorm=I=-16:TP=-1.5:LRA=11[a]")
chains.append("[0:v]fps=30,format=yuv420p[v]")
cmd += ["-filter_complex", ";".join(chains), "-map", "[v]", "-map", "[a]", "-t", str(TOTAL),
        "-c:v", "libx264", "-crf", "19", "-preset", "medium", "-pix_fmt", "yuv420p", "-r", "30",
        "-movflags", "+faststart", "-c:a", "aac", "-b:a", "192k", "-ar", "48000", str(OUT)]
print("muxing", OUT)
subprocess.run(cmd, check=True)
print("done", OUT, OUT.stat().st_size)
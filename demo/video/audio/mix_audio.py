#!/usr/bin/env python3
"""Put the score and the narration under a video: music ducks while the voice speaks, then loudness is set.

    python3 mix_audio.py in.mp4 out.mp4 [--score score.wav] [--narration narration/track.wav]

The video stream is copied untouched; only the audio is replaced. With no narration track the score plays alone.
The narration is levelled to -16 LUFS first, the music sits 4 dB under it and is pushed down a further amount by a
sidechain compressor while the voice is present. The mix is then set to -16 LUFS in two passes (measure, then apply)
and limited, because a single pass overshot: this score's kick and impact peaks encoded to +0.2 dBTP, which clips.
The decoded output is measured again at the end and the script fails if it is over -1.0 dBTP.
"""
from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
TOTAL = 180

ap = argparse.ArgumentParser()
ap.add_argument("video", type=Path)
ap.add_argument("out", type=Path)
ap.add_argument("--score", type=Path, default=HERE / "score.wav")
ap.add_argument("--narration", type=Path, default=None)
ap.add_argument("--limit", type=float, default=0.7, help="sample-peak ceiling before AAC (0.7 = -3 dBFS)")
ap.add_argument("--duck-threshold", type=float, default=0.05)
ap.add_argument("--duck-ratio", type=float, default=4.0)
ap.add_argument("--duck-release", type=int, default=900, help="ms; long, so the music does not pump between phrases")
args = ap.parse_args()


def run(cmd: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(cmd, check=True, capture_output=True, text=True)


tmp = Path(tempfile.mkdtemp(prefix="docket-mix-"))
raw = tmp / "mix.wav"

# 1. the mix, not yet normalised
cmd = ["ffmpeg", "-y", "-v", "error", "-i", str(args.score)]
if args.narration:
    cmd += ["-i", str(args.narration)]
    fc = (f"[1:a]loudnorm=I=-16:TP=-2:LRA=7,asplit=2[n1][n2];"
          f"[0:a]atrim=0:{TOTAL},volume=-4dB[m];"
          f"[m][n1]sidechaincompress=threshold={args.duck_threshold}:ratio={args.duck_ratio}:attack=40:release={args.duck_release}:makeup=1[md];"
          f"[md][n2]amix=inputs=2:normalize=0:duration=longest,atrim=0:{TOTAL}[a]")
else:
    fc = f"[0:a]atrim=0:{TOTAL}[a]"
run(cmd + ["-filter_complex", fc, "-map", "[a]", "-ar", "48000", "-c:a", "pcm_f32le", str(raw)])

# 2. measure, 3. apply the measured values linearly, then limit below the codec's overshoot
probe = subprocess.run(["ffmpeg", "-hide_banner", "-i", str(raw), "-af", "loudnorm=I=-16:TP=-2:LRA=11:print_format=json", "-f", "null", "-"],
                       capture_output=True, text=True).stderr
m = json.loads(re.search(r"\{[^{}]*\"input_i\"[^{}]*\}", probe, re.S).group(0))
norm = (f"loudnorm=I=-16:TP=-2:LRA=11:measured_I={m['input_i']}:measured_TP={m['input_tp']}:measured_LRA={m['input_lra']}"
        f":measured_thresh={m['input_thresh']}:offset={m['target_offset']}:linear=true,aresample=48000,alimiter=limit={args.limit}:level=false")
run(["ffmpeg", "-y", "-v", "error", "-i", str(args.video), "-i", str(raw), "-filter_complex", f"[1:a]{norm}[a]",
     "-map", "0:v:0", "-map", "[a]", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-t", str(TOTAL), "-movflags", "+faststart", str(args.out)])

# 4. verify what was actually written
check = subprocess.run(["ffmpeg", "-hide_banner", "-i", str(args.out), "-af", "loudnorm=I=-16:print_format=json", "-f", "null", "-"],
                       capture_output=True, text=True).stderr
got = json.loads(re.search(r"\{[^{}]*\"input_i\"[^{}]*\}", check, re.S).group(0))
print(f"wrote {args.out}: {float(got['input_i']):.1f} LUFS, true peak {float(got['input_tp']):.1f} dBTP")
if float(got["input_tp"]) > -1.0:
    sys.exit("true peak is over -1.0 dBTP after encoding: the file would clip on some players")

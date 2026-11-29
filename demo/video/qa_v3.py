#!/usr/bin/env python3
"""QA for the 3:00 narrated cut."""
from __future__ import annotations

import json
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = Path.home() / "Videos" / "docket" / "docket-demo-v3.mp4"
EXPECTED = 180.0


def run(cmd: list[str]) -> str:
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


def runerr(cmd: list[str]) -> str:
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stderr


def main() -> int:
    if not OUT.exists():
        raise SystemExit(f"missing {OUT}")
    probe = json.loads(run(["ffprobe", "-v", "error", "-show_entries",
                            "format=duration,size:stream=index,codec_name,width,height,avg_frame_rate,channels",
                            "-of", "json", str(OUT)]))
    dur = float(probe["format"]["duration"])
    print("file", OUT, "duration", dur, "size", probe["format"]["size"])
    for s in probe["streams"]:
        print("stream", s)
    if abs(dur - EXPECTED) > 0.15:
        raise SystemExit(f"duration {dur} is not {EXPECTED}")
    if not any(s["codec_name"] == "h264" for s in probe["streams"]):
        raise SystemExit("missing h264")
    if not any(s["codec_name"] == "aac" for s in probe["streams"]):
        raise SystemExit("missing aac")

    loud = runerr(["ffmpeg", "-hide_banner", "-i", str(OUT), "-af", "volumedetect", "-f", "null", "-"])
    mean = next(l.split("mean_volume:")[1].strip() for l in loud.splitlines() if "mean_volume:" in l)
    peak = next(l.split("max_volume:")[1].strip() for l in loud.splitlines() if "max_volume:" in l)
    print("mean", mean, "peak", peak)
    if float(peak.split()[0]) > -0.2:
        raise SystemExit("audio clipping")
    if float(mean.split()[0]) < -24:
        raise SystemExit("audio too quiet")

    silent = runerr(["ffmpeg", "-hide_banner", "-i", str(OUT), "-af", "silencedetect=noise=-38dB:d=0.7",
                     "-f", "null", "-"])
    for line in silent.splitlines():
        if "silence_duration" in line:
            print("silence", line.split("]")[-1].strip())

    meta = json.loads((HERE / "narration.json").read_text())
    print("narration lines", len(meta), "last", meta[-1]["text"])
    if len(meta) != 40:
        raise SystemExit("expected 40 narration lines")
    print("QA PASS")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
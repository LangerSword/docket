#!/usr/bin/env python3
"""Generate one narration line per 4.5 s chapter, then build a full 180 s voice track."""
from __future__ import annotations

import json
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
AUDIO = HERE / "narration"
AUDIO.mkdir(exist_ok=True)
EDGE = Path.home() / ".local/bin/edge-tts"
VOICE = "en-IN-PrabhatNeural"
STEP = 4.5

LINES = [
 "The dashboard calls this release safe.",
 "Refunds go from two percent to ten. Five times.",
 "Docket refuses. The guardrail moved.",
 "Flagsmith gives a probability. Not a decision.",
 "The console puts the whole release on one screen.",
 "One blocked case. The reason is attached.",
 "The guardrail metric sits on the same screen.",
 "Fix the rollout. The case clears.",
 "Ship needs a cleared release and a typed word.",
 "The record is signed. You can verify it later.",
 "Bad wiring lies quietly.",
 "One typo erases every conversion.",
 "The wrong events URL sends data nowhere.",
 "Free Flagsmith has no approval step.",
 "Flagsmith runs the experiment.",
 "Docket reads the result.",
 "Seven states. One exit code.",
 "Audit. Gate. Ship. Sign.",
 "A coin flip is not a win.",
 "A real loss is not a launch.",
 "Lost traffic voids the result.",
 "One bad case blocks the release.",
 "Ship refuses. Nothing is written.",
 "Sixteen scenarios. Sixteen right.",
 "The terminal release room.",
 "The audit, as a matrix.",
 "Press s. Type SHIP.",
 "Before, half the users get the winner.",
 "After, all of them do.",
 "REST said done. Users said no.",
 "Edit one digit. The signature fails.",
 "Install it your way.",
 "Download the record. Verify it.",
 "One release. Every experiment.",
 "No approval. No record.",
 "Docket is the record.",
 "CLI, TUI, desktop, API.",
 "Docket.",
 "Release decisions for Flagsmith experiments.",
 "github dot com slash LangerSword slash docket.",
]


def duration(path: Path) -> float:
    out = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(path)],
                         capture_output=True, text=True, check=True)
    return float(out.stdout.strip())


def main() -> int:
    meta = []
    for i, text in enumerate(LINES, 1):
        out = AUDIO / f"{i:02d}.mp3"
        rate = "+14%" if len(text.split()) > 9 else "+10%"
        subprocess.run([str(EDGE), "--voice", VOICE, f"--rate={rate}", "--pitch=-2Hz",
                        "--text", text, "--write-media", str(out)], check=True, capture_output=True)
        d = duration(out)
        meta.append({"i": i, "start": round((i - 1) * STEP, 3), "duration": round(d, 3), "text": text})
        print(f"{i:02d} {d:5.2f}s  {text}")
    (HERE / "narration.json").write_text(json.dumps(meta, indent=1) + "\n")
    print("total speech", round(sum(x["duration"] for x in meta), 1), "s across", len(meta), "chapters")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
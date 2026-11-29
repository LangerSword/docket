#!/usr/bin/env python3
"""A score that goes somewhere: pure Python, no samples, no numpy, no voice.

    python3 make_score.py score.wav [film.html]

Ten sections follow the film's acts (alarm, problem, build, dark refusals, lift, pull-back, the ship, payoff,
resolve). Each section changes key, density and which layers play, so the bed never sits on one loop. A tick lands
on every chapter cut, read from the chapter table in film.html, and risers and impacts mark the big turns.
Deterministic: the same inputs give the same file.
"""
from __future__ import annotations

import math
import random
import re
import struct
import sys
import wave
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = sys.argv[1] if len(sys.argv) > 1 else "score.wav"
FILM = Path(sys.argv[2]) if len(sys.argv) > 2 else HERE.parent / "film.html"
SR, TAU = 44100, 2 * math.pi
TOTAL = 180.0
N = int(SR * TOTAL)
BPM = 112.0
BEAT = 60.0 / BPM
rng = random.Random(7)
buf = [0.0] * N

NOTE = {"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}


def hz(name: str) -> float:
    """'A2', 'Bb3', 'F#4' -> frequency."""
    letter, rest = name[0], name[1:]
    shift = 0
    while rest and rest[0] in "b#":
        shift += -1 if rest[0] == "b" else 1
        rest = rest[1:]
    midi = 12 * (int(rest) + 1) + NOTE[letter] + shift
    return 440.0 * 2 ** ((midi - 69) / 12)


def mix(start: float, samples: list[float], gain: float = 1.0, div: int = 1) -> None:
    """Add samples into the buffer. div>1 means they were rendered at SR/div and are upsampled linearly."""
    i0 = int(start * SR)
    if div == 1:
        end = min(N, i0 + len(samples))
        for k in range(max(0, -i0), end - i0):
            buf[i0 + k] += samples[k] * gain
        return
    for k in range(len(samples) - 1):
        a, b = samples[k], samples[k + 1]
        base = i0 + k * div
        for j in range(div):
            idx = base + j
            if 0 <= idx < N:
                buf[idx] += (a + (b - a) * j / div) * gain


# ---- voices -------------------------------------------------------------------------------------------------------

def pad(freqs, dur, amp=0.1, div=4):
    n, sr = int(dur * SR / div), SR / div
    a, r = min(2.0, dur / 3), min(2.5, dur / 3)
    out = []
    for i in range(n):
        t = i / sr
        e = min(t / a, 1.0) * min((dur - t) / r, 1.0)
        v = 0.0
        for f in freqs:
            v += math.sin(TAU * f * t) + 0.45 * math.sin(TAU * f * 1.004 * t + 0.7) + 0.2 * math.sin(TAU * f * 2 * t)
        out.append(v * e * amp / len(freqs))
    return out


def sub(freq, dur, amp=0.5, div=4):
    n, sr = int(dur * SR / div), SR / div
    out = []
    for i in range(n):
        t = i / sr
        e = min(t / 0.01, 1.0) * math.exp(-t * (2.4 / dur))
        out.append(math.tanh(1.8 * math.sin(TAU * freq * t)) * e * amp)
    return out


def kick(amp=0.9):
    n, out = int(0.2 * SR), []
    for i in range(n):
        t = i / SR
        p = t / 0.2
        f = 46 + 130 * (1 - p) ** 3
        out.append(math.sin(TAU * f * t) * (1 - p) ** 2.1 * amp)
    return out


def clap(amp=0.35):
    n, out = int(0.16 * SR), []
    for i in range(n):
        t = i / SR
        e = math.exp(-t * 26) + 0.6 * math.exp(-((t - 0.012) ** 2) * 9000)
        out.append((rng.random() * 2 - 1) * e * amp)
    return out


def hat(amp=0.12, dur=0.045):
    n, out, last = int(dur * SR), [], 0.0
    for i in range(n):
        x = rng.random() * 2 - 1
        hp = x - last  # crude high-pass
        last = x
        out.append(hp * math.exp(-i / SR * 70) * amp)
    return out


def pluck(freq, dur=0.3, amp=0.16):
    n, out = int(dur * SR), []
    for i in range(n):
        t = i / SR
        e = min(t / 0.003, 1.0) * math.exp(-t * 11)
        out.append((math.sin(TAU * freq * t) + 0.5 * math.sin(TAU * freq * 2 * t + 0.4) + 0.2 * math.sin(TAU * freq * 3 * t)) * e * amp)
    return out


def tick(amp=0.1):
    n, out = int(0.03 * SR), []
    for i in range(n):
        t = i / SR
        out.append(math.sin(TAU * 1900 * t) * math.exp(-t * 130) * amp)
    return out


def riser(dur, amp=0.2):
    n, out, ph = int(dur * SR), [], 0.0
    for i in range(n):
        t = i / SR
        p = t / dur
        ph += TAU * (180 + 2600 * p * p) / SR
        out.append((math.sin(ph) * 0.5 + (rng.random() * 2 - 1) * 0.5) * (p ** 2.2) * amp)
    return out


def impact(amp=0.8, dur=1.6):
    n, out = int(dur * SR), []
    for i in range(n):
        t = i / SR
        out.append((math.sin(TAU * (52 - 14 * min(t, 1)) * t) * math.exp(-t * 2.4) + (rng.random() * 2 - 1) * 0.35 * math.exp(-t * 9)) * amp)
    return out


# ---- arrangement ------------------------------------------------------------------------------------------------------

CH = {  # chord -> (root for bass, pad voicing, arp tones)
    "Am": ("A1", ["A2", "E3", "A3", "C4"], ["A3", "C4", "E4", "A4", "C5", "E5"]),
    "F": ("F1", ["F2", "C3", "F3", "A3"], ["F3", "A3", "C4", "F4", "A4", "C5"]),
    "C": ("C2", ["C3", "G3", "C4", "E4"], ["C4", "E4", "G4", "C5", "E5", "G5"]),
    "G": ("G1", ["G2", "D3", "G3", "B3"], ["G3", "B3", "D4", "G4", "B4", "D5"]),
    "Dm": ("D2", ["D3", "A3", "D4", "F4"], ["D4", "F4", "A4", "D5", "F5", "A5"]),
    "Bb": ("Bb1", ["Bb2", "F3", "Bb3", "D4"], ["Bb3", "D4", "F4", "Bb4", "D5", "F5"]),
    "Gm": ("G1", ["G2", "D3", "G3", "Bb3"], ["G3", "Bb3", "D4", "G4", "Bb4", "D5"]),
    "E": ("E2", ["E2", "B2", "E3", "G#3"], ["E3", "G#3", "B3", "E4", "G#4", "B4"]),
    "A": ("A1", ["A2", "E3", "A3", "C#4"], ["A3", "C#4", "E4", "A4", "C#5", "E5"]),
}

# (start, end, chords, layers). Layers: pad, bass, heart, kick, kick_half, clap, hat8, hat16, arp8, arp16, arp_slow
SECTIONS = [
    (0, 15,    ["Am", "Am"],              {"pad": .7, "heart": 1}),
    (15, 43,   ["Am", "F", "Dm", "E"],    {"pad": .8, "bassroot": 1, "arp8": .7, "hat8": .5}),
    (43, 78,   ["C", "G", "Am", "F"],     {"pad": .6, "kick": 1, "bass8": 1, "arp16": .8, "hat16": .8, "clap": .6}),
    (78, 98,   ["Dm", "Bb", "Gm", "A"],   {"pad": .9, "kick_half": 1, "bassroot": 1, "arp_slow": 1}),
    (98, 122,  ["Am", "F", "C", "G"],     {"pad": .5, "kick": 1, "bass8": 1, "arp16": 1, "hat16": 1, "clap": 1}),
    (122, 141, ["Am", "F", "C", "G"],     {"pad": 1, "arp8": .8, "hat8": .35}),
    (141, 151, ["Am", "Am"],              {"pad": .6, "heart": 1.2}),
    (151, 165, ["C", "G", "Am", "F"],     {"pad": .6, "kick": 1, "bass8": 1, "arp16": 1, "hat16": 1, "clap": 1}),
    (165, 180, ["C", "G", "F", "C"],      {"pad": 1, "arp_slow": .9, "bassroot": 1}),
]
IMPACTS = [0.0, 43.0, 78.0, 98.0, 151.0, 177.0]   # big turns (sections that open on a hit)
RISERS = [(39.0, 43.0), (94.0, 98.0), (137.0, 141.0), (146.5, 151.0)]


def chapter_cuts() -> list[float]:
    text = FILM.read_text()
    return sorted({float(a) for a, _ in re.findall(r"\{t:\[(\d+(?:\.\d+)?),(\d+(?:\.\d+)?)\]", text)})


def section_events(s0, s1, chords, layers) -> None:
    clen = BEAT * 16 if len(chords) > 2 else (s1 - s0)   # four bars per chord
    ci, t = 0, s0
    while t < s1 - 1e-6:
        name = chords[ci % len(chords)]
        ci += 1
        c_end = min(s1, t + clen)
        root, voicing, arp = CH[name]
        dur = c_end - t
        if "pad" in layers:
            mix(t, pad([hz(x) for x in voicing], dur + 0.8, 0.085 * layers["pad"]), 1.0, div=4)
        # bass
        beat_t = t
        k = 0
        while beat_t < c_end - 0.05:
            if "bass8" in layers:
                mix(beat_t, sub(hz(root) * (2 if k % 4 == 3 else 1), BEAT / 2.2, 0.5), 1.0, div=4)
            elif "bassroot" in layers and k % 8 == 0:
                mix(beat_t, sub(hz(root), BEAT * 4, 0.55), 1.0, div=4)
            if "kick" in layers:
                mix(beat_t, kick(0.85 * layers["kick"]))
                if "clap" in layers and k % 2 == 1:
                    mix(beat_t, clap(0.32 * layers["clap"]))
            if "kick_half" in layers and k % 2 == 0:
                mix(beat_t, kick(0.75))
            if "heart" in layers and k % 2 == 0:
                mix(beat_t, sub(hz("A1"), 0.5, 0.7 * layers["heart"]), 1.0, div=4)
                mix(beat_t + BEAT * 0.5, sub(hz("A1"), 0.35, 0.4 * layers["heart"]), 1.0, div=4)
            if "hat8" in layers:
                mix(beat_t + BEAT * 0.5, hat(0.1 * layers["hat8"]))
            if "hat16" in layers:
                for q in (0.25, 0.5, 0.75):
                    mix(beat_t + BEAT * q, hat((0.13 if q == 0.5 else 0.07) * layers["hat16"]))
            if "arp8" in layers:
                for q in (0, 0.5):
                    idx = (k * 2 + int(q * 2)) % len(arp)
                    mix(beat_t + BEAT * q, pluck(hz(arp[idx]), 0.34, 0.15 * layers["arp8"]))
            if "arp16" in layers:
                for q in range(4):
                    idx = [0, 2, 4, 2, 5, 4, 2, 3][(k * 4 + q) % 8] % len(arp)
                    mix(beat_t + BEAT * q / 4, pluck(hz(arp[idx]) * 2, 0.2, 0.1 * layers["arp16"]))
            if "arp_slow" in layers and k % 2 == 0:
                idx = (k // 2 * 2 + (3 if name in ("Dm", "Bb", "Gm", "A") else 1)) % len(arp)
                mix(beat_t, pluck(hz(arp[idx]) / (2 if name in ("Dm", "Bb", "Gm", "A") else 1), 0.9, 0.15 * layers["arp_slow"]))
            beat_t += BEAT
            k += 1
        t = c_end


for s0, s1, chords, layers in SECTIONS:
    section_events(s0, s1, chords, layers)
for a, b in RISERS:
    mix(a, riser(b - a, 0.22))
for t in IMPACTS:
    mix(t, impact(0.7 if t < 100 else 0.9))
for t in chapter_cuts():
    mix(t, tick(0.09))
# the dropout right before the ship: a held breath, then everything returns on the hit at 151
for i in range(int(141 * SR), int(142.2 * SR)):
    buf[i] *= 0.15

# ---- master -----------------------------------------------------------------------------------------------------------
peak = max(abs(x) for x in buf) or 1.0
fade_in, fade_out = int(0.4 * SR), int(3.0 * SR)
pcm = []
for i, x in enumerate(buf):
    g = min(1.0, i / fade_in) * min(1.0, (N - i) / fade_out)
    pcm.append(int(max(-1.0, min(1.0, math.tanh(1.15 * x / peak * 1.1))) * 0.9 * g * 32767))
with wave.open(OUT, "wb") as w:
    w.setnchannels(1)
    w.setsampwidth(2)
    w.setframerate(SR)
    w.writeframes(struct.pack("<%dh" % len(pcm), *pcm))
print(f"wrote {OUT}  {TOTAL:.0f}s  chapter ticks: {len(chapter_cuts())}")

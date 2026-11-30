"""Offline voice-over with Kokoro (kokoro-onnx). No key, no cost.

python voiceover.py narration.json out/vo.wav --model=... --voices=...

Each line is synthesized, sped up (at most 1.18x) only if it would run past
its window, and placed at its start time. Writes out/vo.wav, out/vo.srt and
prints a fit report. Fails if any line still overflows its window.
"""
import json
import sys

import numpy as np
import soundfile as sf
from kokoro_onnx import Kokoro

args = [a for a in sys.argv[1:] if not a.startswith("--")]
opts = dict(a[2:].split("=", 1) for a in sys.argv[1:] if a.startswith("--"))
spec = json.load(open(args[0]))
out = args[1]
kokoro = Kokoro(opts["model"], opts["voices"])
voice = spec.get("voice", "af_heart")
SR = 24000
DUR = float(opts.get("dur", 80))
track = np.zeros(int(DUR * SR), dtype=np.float32)
srt, ok = [], True


def ts(x):
    h, m = int(x // 3600), int(x % 3600 // 60)
    s = x % 60
    return f"{h:02d}:{m:02d}:{int(s):02d},{int(round((s % 1) * 1000)):03d}"


for n, line in enumerate(spec["lines"], 1):
    window = line["end"] - line["t"]
    speed = 1.0
    while True:
        samples, sr = kokoro.create(line["text"], voice=voice, speed=speed, lang="en-us")
        assert sr == SR
        # trim leading and trailing near-silence so placement is exact
        nz = np.where(np.abs(samples) > 0.01)[0]
        if len(nz):
            samples = samples[max(0, nz[0] - 240): nz[-1] + 2400]
        length = len(samples) / SR
        if length <= window or speed >= 1.18:
            break
        speed = round(min(1.18, speed * length / window * 1.03), 3)
    fits = length <= window
    ok &= fits
    print(f"{n:2d} t={line['t']:5.1f} len={length:4.2f}s window={window:4.2f}s speed={speed} {'ok' if fits else 'OVERFLOW'}")
    start = int(line["t"] * SR)
    end = min(len(track), start + len(samples))
    track[start:end] += samples[: end - start]
    srt.append(f"{n}\n{ts(line['t'])} --> {ts(line['t'] + length)}\n{line['text']}\n")

peak = np.max(np.abs(track)) or 1
track = track / peak * 0.89
sf.write(out, track, SR)
open(out.rsplit(".", 1)[0] + ".srt", "w").write("\n".join(srt))
print("wrote", out, "and", out.rsplit(".", 1)[0] + ".srt")
sys.exit(0 if ok else 1)

import json, subprocess, numpy as np
SR = 48000
tl = json.load(open("/tmp/rec/v3/timeline.json"))
SPEED = tl.get("speed", 1.0)
total = tl["total"] / SPEED
n = int((total + 0.5) * SR)
out = np.zeros(n, dtype=np.float32)
def load(p):
    raw = subprocess.check_output(["ffmpeg", "-v", "error", "-i", p, "-f", "f32le", "-ac", "1", "-ar", str(SR), "-"])
    return np.frombuffer(raw, dtype=np.float32)
for s in tl["scenes"]:
    for l in s["lines"]:
        a = load(l["audio"]); i = int(l["start"] / SPEED * SR)
        out[i:i+len(a)] += a[:max(0, n-i)]
# 点击音：短促柔和的"嗒"
t = np.arange(int(0.045 * SR)) / SR
clk = (np.sin(2*np.pi*1900*t) * 0.6 + np.sin(2*np.pi*3100*t) * 0.25) * np.exp(-t * 140)
clk = (clk * 0.16).astype(np.float32)
for c in json.load(open("/tmp/rec/v3/out/clicks.json")):
    for t0 in ([c["t"] / SPEED, (c["t"] + 0.2) / SPEED] if c["kind"] == "double" else [c["t"] / SPEED]):
        i = int(t0 * SR); out[i:i+len(clk)] += clk[:max(0, n-i)]
out = np.clip(out, -1, 1)
open("/tmp/rec/v3/out/mix.f32", "wb").write(out.tobytes())
print("audio", len(out)/SR)

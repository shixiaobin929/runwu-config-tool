import asyncio, json, subprocess, os, sys
import edge_tts
sys.path.insert(0, "/tmp/rec/v3")
from spec import SCENES, GAP, VOICE, RATE, SPEED
A = "/tmp/rec/v3/audio"
def dur(p): return float(subprocess.check_output(["ffprobe","-v","error","-show_entries","format=duration","-of","csv=p=0",p]).decode())
async def main():
    t = 0.0; out = []
    for s in SCENES:
        sc = dict(id=s["id"], start=round(t,3), lines=[])
        cur = t + s["lead"]
        for i, text in enumerate(s["lines"]):
            p = f"{A}/{s['id']}_{i}.mp3"
            if not os.path.exists(p) or os.path.getsize(p) < 1000:
                for k in range(5):
                    try:
                        await edge_tts.Communicate(text, VOICE, rate=RATE).save(p); break
                    except Exception as e:
                        print("retry", p, type(e).__name__); await asyncio.sleep(3)
            d = dur(p) * SPEED   # 故事时间 = 实际时长 × SPEED
            sc["lines"].append(dict(text=text, start=round(cur,3), dur=round(d,3), audio=p))
            cur += d + GAP
        cur = cur - GAP + s["tail"]
        sc["dur"] = round(cur - t, 3)
        out.append(sc); t = cur
    json.dump(dict(total=round(t,3), speed=SPEED, scenes=out), open("/tmp/rec/v3/timeline.json","w"), ensure_ascii=False, indent=1)
    for s in out: print(s["id"], s["start"], s["dur"], [l["dur"] for l in s["lines"]])
    print("total", round(t,2))
asyncio.run(main())

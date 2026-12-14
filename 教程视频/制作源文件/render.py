# 用法：
#   python3 render.py shots 3.5 20 41.2      # 渲染指定时刻的预览图（PNG）
#   python3 render.py frames 0 1800          # 渲染第 [0,1800) 帧为 JPEG
#   python3 render.py cover 6.5              # 导出封面 PNG
import asyncio, json, os, sys, threading, time, functools
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from playwright.async_api import async_playwright

ROOT = "/tmp/rec/v3/site"
OUT = "/tmp/rec/v3/out"
FPS = 30
SPEED = json.load(open("/tmp/rec/v3/timeline.json")).get("speed", 1.0)   # 故事时间 / 实际时间
PORT = 8790

class Quiet(SimpleHTTPRequestHandler):
    def log_message(self, *a): pass

def serve():
    h = functools.partial(Quiet, directory=ROOT)
    srv = ThreadingHTTPServer(("127.0.0.1", PORT), h)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv

async def main():
    mode = sys.argv[1]
    args = [float(x) for x in sys.argv[2:]]
    os.makedirs(OUT + "/frames", exist_ok=True)
    os.makedirs(OUT + "/shots", exist_ok=True)
    srv = serve()
    async with async_playwright() as p:
        b = await p.chromium.launch(args=["--force-device-scale-factor=1", "--font-render-hinting=none"])
        ctx = await b.new_context(viewport={"width": 1920, "height": 1080}, device_scale_factor=1, locale="zh-CN")
        await ctx.add_init_script(path="/tmp/rec/v3/mock.js")
        page = await ctx.new_page()
        errs = []
        page.on("console", lambda m: errs.append(m.text) if m.type == "error" else None)
        page.on("pageerror", lambda e: errs.append(str(e)))
        await page.goto(f"http://127.0.0.1:{PORT}/stage/index.html")
        try:
            await page.wait_for_function("window.STAGE_READY !== undefined", timeout=20000)
        except Exception:
            for e in errs: print("ERR", e)
            raise SystemExit(1)
        await page.evaluate("window.STAGE_READY")
        await page.clock.install()
        total = await page.evaluate("window.TOTAL")
        nframes = int(total / SPEED * FPS) + 1
        if mode == "frames":
            start, end = int(args[0]), min(int(args[1]), nframes)
            targets = set(range(start, end))
            last = end
        elif mode in ("shots", "cover"):
            targets = {int(round(x / SPEED * FPS)): x for x in args}   # 参数为故事时间
            last = max(targets) + 1
        else:
            raise SystemExit("unknown mode")
        t0 = time.time()
        for f in range(0, last):
            t = f * SPEED / FPS
            await page.evaluate("t => window.renderAt(t)", t)
            await page.clock.run_for(round((f + 1) * 1000 * SPEED / FPS) - round(f * 1000 * SPEED / FPS))
            if f in targets:
                if mode == "frames":
                    await page.screenshot(path=f"{OUT}/frames/{f:06d}.jpg", type="jpeg", quality=92)
                elif mode == "cover":
                    await page.evaluate("document.getElementById('subs').style.visibility='hidden'")
                    await page.screenshot(path=f"{OUT}/cover.png")
                else:
                    await page.screenshot(path=f"{OUT}/shots/t{t:07.2f}.png")
        print(f"done {mode} frames<{last} total={total:.2f}s nframes={nframes} in {time.time()-t0:.1f}s")
        if mode == "frames" and start == 0:
            json.dump(await page.evaluate("window.getClicks()"), open(OUT + "/clicks.json", "w"))
        for e in errs[:15]: print("ERR", e)
        await b.close()
    srv.shutdown()

asyncio.run(main())

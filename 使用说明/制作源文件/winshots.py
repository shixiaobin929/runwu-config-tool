import asyncio, json, functools, threading
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from playwright.async_api import async_playwright
ROOT="/tmp/rec/v3/site"; OUT="/tmp/rec/doc/img"; PORT=8792
class Q(SimpleHTTPRequestHandler):
    def log_message(self,*a): pass
srv=ThreadingHTTPServer(("127.0.0.1",PORT),functools.partial(Q,directory=ROOT))
threading.Thread(target=srv.serve_forever,daemon=True).start()
tl=json.load(open("/tmp/rec/v3/timeline.json")); SC={s["id"]:s for s in tl["scenes"]}
L=lambda sid,i: SC[sid]["lines"][i]["start"]
SHOTS=[("w01_ctx",L("unzip",1)+2.0),("w02_extract",L("unzip",2)+0.85),("w03_folder",L("open",1)+1.0),
       ("w04_smart",L("open",3)+0.45),("w05_run",L("open",3)+1.95)]
CLIP={"x":100,"y":140,"width":1000,"height":700}
async def main():
    async with async_playwright() as p:
        b=await p.chromium.launch()
        ctx=await b.new_context(viewport={"width":1920,"height":1080},device_scale_factor=2,locale="zh-CN")
        await ctx.add_init_script(path="/tmp/rec/v3/mock.js")
        pg=await ctx.new_page()
        await pg.goto(f"http://127.0.0.1:{PORT}/stage/index.html")
        await pg.wait_for_function("window.STAGE_READY !== undefined"); await pg.evaluate("window.STAGE_READY")
        await pg.add_style_tag(content="#subs,#panel,#hdr,#spot,#fast,#keys{visibility:hidden!important} #bg{background:#fff!important} #bg .blob{display:none}")
        t=0.0
        for name,target in SHOTS:
            while t < target:
                t=min(target,t+1/30); await pg.evaluate("t=>window.renderAt(t)",t)
            await pg.screenshot(path=f"{OUT}/{name}.png",clip=CLIP)
        await b.close()
    srv.shutdown()
asyncio.run(main())

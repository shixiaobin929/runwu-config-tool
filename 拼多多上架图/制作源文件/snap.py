import asyncio, sys
from playwright.async_api import async_playwright
# 用法：snap.py main.html 1.5   → out/<id>.jpg
async def m():
    f, dsf = sys.argv[1], float(sys.argv[2])
    async with async_playwright() as p:
        b=await p.chromium.launch()
        pg=await b.new_page(viewport={"width":900,"height":1600},device_scale_factor=dsf)
        await pg.goto("file:///tmp/rec/pdd/"+f); await pg.wait_for_timeout(700)
        for el in await pg.query_selector_all(".pg"):
            i=await el.get_attribute("id")
            await el.screenshot(path=f"/tmp/rec/pdd/out/{i}.png")
            print(i)
        await b.close()
asyncio.run(m())

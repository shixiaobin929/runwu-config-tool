import asyncio
from playwright.async_api import async_playwright
async def m():
    async with async_playwright() as p:
        b=await p.chromium.launch()
        pg=await b.new_page(viewport={"width":750,"height":1000},device_scale_factor=1.44)
        await pg.goto("file:///tmp/rec/doc/long/index.html"); await pg.wait_for_timeout(600)
        await pg.screenshot(path="/tmp/rec/doc/long/long.png",full_page=True)
        await b.close()
asyncio.run(m())

import asyncio, json, time
from playwright.async_api import async_playwright
OUT = "/tmp/rec/v3/stage/site"
NOW = int(time.time())
USER = {"id": 1024, "username": "13812345678", "display_name": "13812345678", "role": 1, "status": 1, "email": "", "group": "default",
        "quota": 4382500, "used_quota": 617500, "request_count": 37, "aff_code": "a1b2", "aff_count": 0, "aff_quota": 0, "aff_history_quota": 0,
        "inviter_id": 0, "setting": "{}", "sidebar_modules": ""}
AUTH = {"on": False}
def logs():
    items = []; models = ["deepseek-chat", "deepseek-reasoner", "deepseek-chat", "deepseek-chat"]
    for i in range(12):
        q = [31200, 58400, 27650, 44100, 61800, 35900, 29300, 52700, 47600, 33800, 69400, 25150][i]
        items.append({"id": 900+i, "user_id": 1024, "created_at": NOW - 60 - i*611, "type": 2, "content": "", "username": "13812345678",
                      "token_name": "runwu-auto", "model_name": models[i % 4], "quota": q, "prompt_tokens": 1800 + i*173,
                      "completion_tokens": 520 + i*61, "use_time": 2 + i % 5, "is_stream": True, "channel": 1, "token_id": 7, "group": "default", "other": "{}"})
    return items
async def handle(route):
    url = route.request.url
    path = url.split("runwuai.com")[1].split("?")[0]
    if path in ("/api/status", "/api/setup"):
        return await route.continue_()
    if path.startswith("/api/notice"):
        return await route.fulfill(json={"success": True, "message": "", "data": ""})
    if path.startswith("/api/user/auth/refresh"):
        if not AUTH["on"]:
            return await route.fulfill(status=401, json={"success": False, "message": "未登录", "code": "AUTH_REQUIRED"})
        return await route.fulfill(json={"success": True, "message": "", "data": {"access_token":"demo","token_type":"Bearer","access_expires_at":NOW+86400,
            "session":{"sid":"s1","current":True,"login_method":"password","ip":"1.1.1.1","user_agent":"x","created_at":NOW-100,"last_active_at":NOW,"expires_at":NOW+86400*7},"user":USER}})
    if path.startswith("/api/user/self/groups"):
        return await route.fulfill(json={"success": True, "message": "", "data": {"default": {"ratio": 1, "desc": "默认分组"}}})
    if path.startswith("/api/user/self"):
        return await route.fulfill(json={"success": True, "message": "", "data": USER})
    if path.startswith("/api/user/models"):
        return await route.fulfill(json={"success": True, "message": "", "data": ["deepseek-chat", "deepseek-reasoner"]})
    if path.startswith("/api/log/self/stat"):
        return await route.fulfill(json={"success": True, "message": "", "data": {"quota": 617500, "rpm": 0, "tpm": 0}})
    if path.startswith("/api/log/self"):
        it = logs()
        return await route.fulfill(json={"success": True, "message": "", "data": {"items": it, "total": len(it), "page": 1, "page_size": 10}})
    if path.startswith("/api/token"):
        tk = [{"id": 7, "user_id": 1024, "key": "Xk9QmR2vT7bLp4sN8cWd3FhJ6gYz1aEu5oPi0rSt", "status": 1, "name": "runwu-auto", "created_time": NOW-86400*3,
               "accessed_time": NOW-60, "expired_time": -1, "remain_quota": 0, "unlimited_quota": True, "used_quota": 617500, "model_limits_enabled": False,
               "model_limits": "", "allow_ips": "", "group": "default"}]
        return await route.fulfill(json={"success": True, "message": "", "data": {"items": tk, "total": 1, "page": 1, "page_size": 10}})
    if path.startswith("/api/data/self"):
        d = [{"model_name": "deepseek-chat", "count": 6, "quota": 300000, "token_used": 21000, "created_at": NOW - 3600*h} for h in range(1, 6)]
        return await route.fulfill(json={"success": True, "message": "", "data": d})
    return await route.fulfill(json={"success": True, "message": "", "data": []})

async def boxes(pg, sels):
    r = {}
    for k, s in sels.items():
        el = await pg.query_selector(s)
        if el: r[k] = await el.bounding_box()
    return r

async def m():
    meta = {}
    async with async_playwright() as p:
        b = await p.chromium.launch()
        ctx = await b.new_context(viewport={"width":1120,"height":770}, device_scale_factor=2, locale="zh-CN", timezone_id="Asia/Shanghai")
        await ctx.route("**/api/**", handle)
        pg = await ctx.new_page()
        await pg.goto("https://www.runwuai.com/sign-in", wait_until="networkidle", timeout=45000)
        await pg.wait_for_timeout(1200)
        await pg.mouse.move(5, 5)
        meta["signin"] = await boxes(pg, {"user": "input >> nth=0", "pw": "input >> nth=1", "submit": "button[type=submit]"})
        await pg.screenshot(path=f"{OUT}/signin_00.png")
        n = 1
        await pg.click("input >> nth=0")
        for ch in "13812345678":
            await pg.keyboard.type(ch); await pg.wait_for_timeout(60)
            await pg.screenshot(path=f"{OUT}/signin_{n:02d}.png"); n += 1
        await pg.click("input >> nth=1")
        for ch in "12345678":
            await pg.keyboard.type(ch); await pg.wait_for_timeout(60)
            await pg.screenshot(path=f"{OUT}/signin_{n:02d}.png"); n += 1
        meta["signin_frames"] = n
        AUTH["on"] = True
        for path, name in [("/usage-logs/common", "logs"), ("/dashboard/overview", "dash"), ("/keys", "keys"), ("/wallet", "wallet")]:
            await pg.goto("https://www.runwuai.com"+path, wait_until="networkidle", timeout=45000)
            await pg.wait_for_timeout(2000)
            await pg.mouse.move(5, 5)
            meta[name+"_url"] = pg.url
            await pg.screenshot(path=f"{OUT}/{name}.png")
        await b.close()
    json.dump(meta, open(f"{OUT}/meta.json","w"), ensure_ascii=False, indent=1)
    print(json.dumps(meta, ensure_ascii=False))
asyncio.run(m())

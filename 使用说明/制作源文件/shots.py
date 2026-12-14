import asyncio, json, functools, threading
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from playwright.async_api import async_playwright
ROOT="/tmp/rec/v3/site"; OUT="/tmp/rec/doc/img"; PORT=8791
class Q(SimpleHTTPRequestHandler):
    def log_message(self,*a): pass
srv=ThreadingHTTPServer(("127.0.0.1",PORT),functools.partial(Q,directory=ROOT))
threading.Thread(target=srv.serve_forever,daemon=True).start()
BASE=f"http://127.0.0.1:{PORT}"
OLD = """(()=>{ if(window.__S && /old=1/.test(location.search)) Object.assign(window.__S,{authed:true,installed:true,bal:4382500,used:617500}); })();"""
MARK = """
window.__mark = (items) => {
  document.querySelectorAll('.__mk').forEach(e=>e.remove());
  for (const [sel, n, pad] of items) {
    const [q, ix] = sel.split('::'); const el = ix ? document.querySelectorAll(q)[+ix] : document.querySelector(q); if (!el) { console.error('nomark', sel); continue; }
    const r = el.getBoundingClientRect(); const p = pad ?? 5;
    const b = document.createElement('div'); b.className='__mk';
    Object.assign(b.style,{position:'fixed',left:(r.left-p)+'px',top:(r.top-p)+'px',width:(r.width+2*p)+'px',height:(r.height+2*p)+'px',
      border:'2.5px solid #F59E0B',borderRadius:'10px',zIndex:9998,pointerEvents:'none',boxShadow:'0 0 0 3px rgba(245,158,11,.18)'});
    document.body.appendChild(b);
    if (n) { const c=document.createElement('div'); c.className='__mk'; c.textContent=n;
      Object.assign(c.style,{position:'fixed',left:(r.left-p-11)+'px',top:(r.top-p-11)+'px',width:'22px',height:'22px',borderRadius:'50%',
        background:'#F59E0B',color:'#fff',font:'700 13px/22px sans-serif',textAlign:'center',zIndex:9999,boxShadow:'0 2px 5px rgba(0,0,0,.25)'});
      document.body.appendChild(c); }
  }
};"""
async def main():
    async with async_playwright() as p:
        b=await p.chromium.launch()
        ctx=await b.new_context(viewport={"width":850,"height":700},device_scale_factor=2,locale="zh-CN")
        await ctx.add_init_script(path="/tmp/rec/v3/mock.js")
        await ctx.add_init_script(OLD)
        await ctx.add_init_script(MARK)
        pg=await ctx.new_page()
        errs=[]; pg.on("console",lambda m: errs.append(m.text) if m.type=="error" else None); pg.on("pageerror",lambda e: errs.append(str(e)))
        async def shot(name, marks=None, wait=500):
            await pg.wait_for_timeout(wait)
            await pg.evaluate("m=>window.__mark(m)", marks or [])
            await pg.screenshot(path=f"{OUT}/{name}.png")
            await pg.evaluate("()=>window.__mark([])")
        E = lambda n,pl: pg.evaluate("([n,pl])=>window.__emit(n,pl)",[n,pl])
        # ---- 新用户
        await pg.goto(BASE+"/index.html"); await pg.wait_for_selector("#p1.show")
        await pg.fill("#in-code","7f3c9e21b4d84a6f9c0e5b2a1d7e8f40")
        await pg.fill("#in-phone","13812345678")
        await pg.evaluate("()=>document.activeElement.blur()")
        await shot("t01_p1",[["#in-code","1"],["#in-phone","2"],["#btn-start","3"]])
        await pg.click("#btn-start"); await shot("t02_phone",[["#cf-phone",None,3],["#cf-pw",None,3]])
        await pg.click("#m-phone .btn:not(.gray)"); await pg.wait_for_selector("#p3.show")
        for s,st,d in [(1,'done','已连接'),(2,'done','138****5678 · 新账号已注册，密码已保存本机'),(3,'done','兑换成功 · 到账 {amount:5000000}'),(8,'active','正在下载 DSH…')]:
            await E('flow:step',{'step':s,'st':st,'detail':d})
        await E('flow:dl',{'pct':45,'label':'67 / 148 MB'})
        await shot("t03_progress",[["#nd-install",None,4]],800)
        await E('flow:confirm',{'name':'DSH'}); await shot("t05_running")
        await pg.evaluate("()=>document.getElementById('m-running').classList.remove('show')")
        await E('flow:dl',{'pct':100,'label':'下载完成'})
        for s,st,d in [(8,'done','DSH 已安装'),(4,'done','已生成密钥'),(5,'done','2 个模型'),(6,'done','DSH 配置已写入'),(7,'done','已保存')]:
            await E('flow:step',{'step':s,'st':st,'detail':d})
        await pg.evaluate("""()=>{ Object.assign(window.__S,{authed:true,installed:true,bal:5000000,used:0});
          window.__S.result={mode:'new',username:'13812345678',amountQuota:5000000,balanceQuota:5000000,usedQuota:0,sk:'sk-Xk9QmR2vT7bLp4sN8cWd3FhJ6gYz1aEu5oPi0rSt',models:['deepseek-chat','deepseek-reasoner']}; }""")
        await E('flow:done',{}); await pg.wait_for_selector("#p4.show")
        await shot("t04_done",[["#btn-open4","1"]],800)
        # ---- 出错 / 密码 / 请先解压
        await pg.goto(BASE+"/index.html"); await pg.wait_for_selector("#p1.show")
        await E('flow:error',{'kind':'code','credited':False,'message':'','step':3}); await shot("f01_code_err")
        await pg.goto(BASE+"/index.html"); await pg.wait_for_selector("#p1.show")
        await E('flow:needpw',{'reason':'这个手机号以前注册过，请输入它的密码','phone':'13812345678'})
        await pg.fill("#pw-input","12345678"); await shot("f02_pw")
        await pg.goto(BASE+"/index.html"); await pg.wait_for_selector("#p1.show")
        await E('flow:error',{'kind':'install','credited':True,'message':'下载超时','step':8,'copy':'https://download.deepseek.com/desktop/dsh-latest-windows-x64.exe'}); await shot("f03_install_err")
        await pg.goto(BASE+"/index.html?p6=1"); await pg.wait_for_selector("#p6.show"); await shot("f04_p6")
        # ---- 老用户
        await pg.goto(BASE+"/index.html?old=1"); await pg.wait_for_selector("#p2.show")
        await shot("o01_home",[["#p2 .card.acct","1",4],["#in-code2","2",4],["#btn-open2","3",4]],800)
        await pg.fill("#in-code2","c41d8e07a9b34f2e8d6a5b1c9e3f7a20")
        await pg.evaluate("()=>document.getElementById('in-code2').dispatchEvent(new Event('input',{bubbles:true}))")
        await pg.evaluate("()=>document.activeElement.blur()")
        await shot("o02_code",[["#in-code2","1",4],["#btn-redeem","2",4]])
        await pg.click("#btn-redeem")
        await pg.evaluate("""()=>{ window.__S.bal=9382500; window.__S.result={mode:'redeemagain',username:'13812345678',amountQuota:5000000,balanceQuota:9382500,usedQuota:617500,check:'ok',sk:'sk-Xk9QmR2vT7bLp4sN8cWd3FhJ6gYz1aEu5oPi0rSt',models:['deepseek-chat','deepseek-reasoner']}; }""")
        await E('flow:done',{}); await shot("o03_done",[["#p2-bal",None,6],["#toast",None,4]],700)
        # 体检不一致
        await pg.goto(BASE+"/index.html?old=1"); await pg.wait_for_selector("#p2.show")
        await pg.fill("#in-code2","c41d8e07a9b34f2e8d6a5b1c9e3f7a20"); await pg.evaluate("()=>document.getElementById('in-code2').dispatchEvent(new Event('input',{bubbles:true}))")
        await pg.click("#btn-redeem")
        await pg.evaluate("""()=>{ window.__S.result={mode:'redeemagain',username:'13812345678',amountQuota:5000000,balanceQuota:9382500,usedQuota:617500,check:'mismatch',sk:'sk-x',models:['deepseek-chat']}; }""")
        await E('flow:done',{}); await pg.wait_for_selector("#m-update.show"); await shot("o04_update",[["#m-update .btn:not(.gray)",None,4]],400)
        # 更多 / 高级信息 / 客服
        await pg.goto(BASE+"/index.html?old=1"); await pg.wait_for_selector("#p2.show"); await pg.wait_for_timeout(500)
        await pg.click("#p2 >> text=更多 ▾"); await shot("o05_more",[["#more-menu",None,3]],300)
        await pg.click("#more-menu >> text=高级信息"); await shot("o06_adv",[],400)
        await pg.click("#m-adv .btn.gray")
        await shot("o07_links",[[".tbar .tb-help::0","1",2],[".tbar .tb-help::1","2",2]],300)
        await pg.evaluate("()=>window.openSupport()"); await shot("o08_support",[["#m-support .sup-diag .btn",None,4]],900)
        await pg.click("#m-support .btn.gray")
        await shot("o09_foot",[["#p2 .foot-links",None,4]],300)
        for e in errs: print("ERR",e)
        await b.close()
    srv.shutdown()
asyncio.run(main())

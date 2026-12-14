// 教程视频舞台：renderAt(t) 按时间确定性地摆好每一帧（鼠标、高亮、字幕、面板），并按顺序触发界面动作。
const $ = id => document.getElementById(id);
const TL = await (await fetch('timeline.json')).json();
const META = await (await fetch('site/meta.json')).json();
const SC = {};
TL.scenes.forEach(s => {
  SC[s.id] = { id: s.id, s0: s.start, s1: s.start + s.dur, L: s.lines.map(l => l.start), E: s.lines.map(l => l.start + l.dur) };
});
const LINES = TL.scenes.flatMap(s => s.lines.map(l => ({ text: l.text, t0: l.start, t1: l.start + l.dur })));
const TOTAL = TL.total;

const clamp = (v, a = 0, b = 1) => Math.max(a, Math.min(b, v));
const ease = x => { x = clamp(x); return x < .5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2; };
const easeOut = x => 1 - Math.pow(1 - clamp(x), 3);

/* ---------- 尺寸与位置 ---------- */
const APP = { x: 120, y: 146, s: 1.12 };
Object.assign($('explorer').style, { width: '980px', height: '680px' });

/* ---------- 目标定位 ---------- */
const appW = () => $('app').contentWindow;
const appD = () => appW().document;
const aq = s => appD().querySelector(s);
function frameRect(frameId, el) {
  if (!el) return null;
  const fr = $(frameId).getBoundingClientRect();
  const k = fr.width / 850;
  const r = el.getBoundingClientRect();
  return { x: fr.left + r.left * k, y: fr.top + r.top * k, w: r.width * k, h: r.height * k };
}
function siteRect(b) {
  const ir = $('br-view').getBoundingClientRect();
  const k = ir.width / 1120;
  return { x: ir.left + b[0] * k, y: ir.top + b[1] * k, w: b[2] * k, h: b[3] * k };
}
const box = o => [o.x, o.y, o.width, o.height];
function rectOf(t) {
  if (!t) return null;
  if (Array.isArray(t)) {
    const rs = t.map(rectOf).filter(Boolean);
    if (!rs.length) return null;
    const x = Math.min(...rs.map(r => r.x)), y = Math.min(...rs.map(r => r.y));
    const x2 = Math.max(...rs.map(r => r.x + r.w)), y2 = Math.max(...rs.map(r => r.y + r.h));
    return { x, y, w: x2 - x, h: y2 - y };
  }
  if (typeof t === 'function') return t();
  if (t.site) return siteRect(t.site);
  if (t.xy) return { x: t.xy[0], y: t.xy[1], w: 0, h: 0 };
  if (t.startsWith('app:')) return frameRect('app', aq(t.slice(4)));
  if (t.startsWith('p6:')) return frameRect('p6frame', $('p6frame').contentDocument.querySelector(t.slice(3)));
  const el = document.querySelector(t);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return { x: r.left, y: r.top, w: r.width, h: r.height };
}
const center = r => ({ x: r.x + r.w / 2, y: r.y + r.h / 2 });
const appEl = fn => () => frameRect('app', fn(appD()));
const byText = (sel, txt) => d => [...d.querySelectorAll(sel)].find(e => e.textContent.includes(txt));

/* ---------- 注册表 ---------- */
const ACTS = [];          // { t, fn }
const VIS = {};           // id -> [{ t0, t1, fi, fo, pop, base, z }]
const MOVES = [];         // { t, dur, to, from?, toPt? }
const CLICKS = [];        // { t, kind, p? }
const SPOTS = [], RINGS = [], CALLS = [], KEYS = [], FAST = [], REVEALS = [], TYPES = [], SEQS = [], DLS = [], PFILL = [];
const at = (t, fn) => ACTS.push({ t, fn, i: ACTS.length });
function vis(id, t0, t1, o = {}) {
  (VIS[id] = VIS[id] || []).push({ t0, t1, fi: o.fi ?? .35, fo: o.fo ?? .35, pop: o.pop ?? true, base: o.base, z: o.z, tf: o.tf ?? true });
}
const move = (t, to, dur = .6) => MOVES.push({ t, dur, to });
function click(t, fn, kind = 'left') { CLICKS.push({ t, kind }); if (fn) at(t + .02, fn); }
const spot = (t0, t1, target, pad = 10) => SPOTS.push({ t0, t1, target, pad });
const ring = (t0, t1, target, pad = 10) => RINGS.push({ t0, t1, target, pad });
const call = (t0, t1, target, text, side = 'below') => CALLS.push({ t0, t1, target, text, side });
const keys = (t0, t1) => KEYS.push({ t0, t1 });
const fast = (t0, t1) => FAST.push({ t0, t1 });
const reveal = (sel, t, dur = .6, dy = 36) => REVEALS.push({ sel, t, dur, dy });
const type = (t0, t1, sel, text) => TYPES.push({ t0, t1, sel, text, last: -1 });
const siteSeq = (t0, t1, a, b) => SEQS.push({ t0, t1, a, b, last: -1 });
const dl = (t0, t1, total) => DLS.push({ t0, t1, total, last: -1 });
/* ---------- 界面操作 ---------- */
const S = () => appW().__S;
const emit = (n, p) => appW().__emit(n, p);
const step = (s, st, detail) => emit('flow:step', { step: s, st, detail });
function setVal(el, v) { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); }
function appPage(id) { appD().querySelectorAll('main > section').forEach(s => s.classList.toggle('show', s.id === id)); }
const CODE1 = '7f3c9e21b4d84a6f9c0e5b2a1d7e8f40';
const CODE2 = 'c41d8e07a9b34f2e8d6a5b1c9e3f7a20';
const PHONE = '13812345678';
const ROWS = {
  dl: [
    { k: 'zip', ico: 'zip', n: '润物AI配置工具-DSH版（请先解压）.zip', d: '2026/12/11 14:20', t: '压缩(zipped)文件夹', s: '6,412 KB' },
    { k: 'x1', ico: 'xlsx', n: '采购清单.xlsx', d: '2026/12/09 10:05', t: 'Microsoft Excel 工作表', s: '18 KB' },
    { k: 'x2', ico: 'png', n: '微信图片_20261208.png', d: '2026/12/08 21:47', t: 'PNG 文件', s: '236 KB' },
  ],
  folder: [
    { k: 'png', ico: 'png', n: '打不开先看这张图.png', d: '2026/12/10 19:28', t: 'PNG 文件', s: '96 KB' },
    { k: 'exe', img: 'appicon.png', n: '润物AI-配置工具-DSH版.exe', d: '2026/12/11 16:00', t: '应用程序', s: '11,875 KB' },
    { k: 'json', ico: 'json', n: '润物AI配置.json', d: '2026/12/10 19:28', t: 'JSON 文件', s: '1 KB' },
  ],
};
function exRows(kind) {
  $('ex-rows').innerHTML = ROWS[kind].map(r => `<div class="ex-row" data-k="${r.k}"><span class="c1">${r.img ? `<img src="${r.img}">` : `<span class="w-ico ${r.ico}"></span>`}<span class="nm">${r.n}</span></span><span class="c2">${r.d}</span><span class="c3">${r.t}</span><span class="c4">${r.s}</span></div>`).join('');
  const folder = kind === 'folder';
  $('ex-title').textContent = folder ? '润物AI配置工具-DSH版（请先解压）' : '下载';
  $('ex-path').innerHTML = '<span class="w-ico fold sm"></span>' + (folder ? '此电脑 › 下载 › 润物AI配置工具-DSH版（请先解压）' : '此电脑 › 下载');
  $('ex-search').textContent = folder ? '搜索"润物AI配置工具-D..."' : '搜索"下载"';
  $('ex-status').textContent = '3 个项目';
}
const row = k => `#ex-rows .ex-row[data-k="${k}"] .nm`;
const selRow = k => document.querySelectorAll('#ex-rows .ex-row').forEach(r => r.classList.toggle('sel', r.dataset.k === k));
const hov = (sel, on = true) => { const e = document.querySelector(sel); if (e) e.classList.toggle('hov', on); };

/* 浏览器里的网站截图：全部叠放预先解码，切换只改透明度，避免闪烁 */
const SITE_IMGS = [...Array(META.signin_frames).keys()].map(i => 'signin_' + String(i).padStart(2, '0')).concat(['logs', 'dash', 'keys', 'wallet']);
$('br-view').innerHTML = SITE_IMGS.map(n => `<img data-n="${n}" src="site/${n}.png" style="position:absolute;left:0;top:0;opacity:0">`).join('');
$('br-view').style.position = 'relative';
const SITE_URL = { signin: 'https://www.runwuai.com/sign-in?redirect=%2Fusage-logs', logs: 'https://www.runwuai.com/usage-logs/common',
  dash: 'https://www.runwuai.com/dashboard/overview', keys: 'https://www.runwuai.com/keys', wallet: 'https://www.runwuai.com/wallet' };
function setSite(n) {
  document.querySelectorAll('#br-view img').forEach(i => { i.style.opacity = i.dataset.n === n ? 1 : 0; });
  $('br-url').textContent = SITE_URL[n.startsWith('signin') ? 'signin' : n];
}
const SB = META.signin;

/* ---------- 章节与面板 ---------- */
const CHAPTERS = ['解压', '打开', '填写', '自动配置', '日常使用'];
const SCENE_CH = { unzip: 0, open: 1, fill: 2, confirm: 2, progress: 3, done: 3, home: 4, usage: 4, system: 4, support: 4 };
const PANELS = [
  { num: '01', title: '解压压缩包', tips: ['右键压缩包 →<em>「全部解压缩」</em>', '点<em>「提取」</em>，文件夹自动打开', '<b class="no">不要</b>在压缩包里直接双击'] },
  { num: '02', title: '打开配置工具', tips: ['双击<em>「润物AI-配置工具-DSH版」</em>', '蓝色提示：先点<em>「更多信息」</em>', '再点<em>「仍要运行」</em>'] },
  { num: '03', title: '填写兑换码和手机号', tips: ['兑换码：<em>粘贴</em>商家发的码', '手机号：<em>11 位</em>，就是账号', '密码：手机号<em>后 8 位</em>'] },
  { num: '04', title: '自动配置', tips: ['注册账号、兑换额度', '自动下载安装 <em>DSH</em>', '写入配置，<em>不要关闭窗口</em>'] },
  { num: '05', title: '日常使用', tips: ['<em>查看用量</em>：每次调用明细', '<em>访问润物AI系统</em>：余额和密钥', '<em>联系客服</em>：扫码 + 诊断信息'] },
];
const ACTIVE = [];  // [t, chapterIdx, tipIdx]
const act = (t, tip) => ACTIVE.push({ t, tip });
/* ================= 分镜 ================= */
const T = {};
['cover', 'prep', 'unzip', 'open', 'fill', 'confirm', 'progress', 'done', 'home', 'usage', 'system', 'support', 'outro'].forEach(k => { T[k] = SC[k]; });

// 封面：左侧标题，右侧是真实的工具窗口
{
  const s = T.cover;
  vis('cover', 0, T.prep.s0 + .5, { fi: 0, fo: .6, pop: false });
  vis('appwin', .25, T.prep.s0 + .3, { base: { x: 1000, y: 200, s: .98 }, z: 30, fi: .8, fo: .5 });
}
// 准备
{
  const s = T.prep;
  vis('prep', s.s0, T.unzip.s0 + .5, { fi: .5, fo: .5, pop: false });
  reveal('#pp-h', s.s0 + .1); reveal('#pp-c1', s.L[1]); reveal('#pp-c2', s.L[1] + 1.9); reveal('#pp-f', s.E[1] - .2);
}
// 第 1 步：解压
{
  const s = T.unzip;
  vis('hdr', s.s0, T.outro.s0 + .4, { pop: false });
  vis('panel', s.s0, T.outro.s0 + .4, { pop: false, tf: false });
  at(s.s0, () => { exRows('dl'); selRow(''); });
  vis('explorer', s.s0 + .2, s.L[2] + 2.0, { base: { x: 110, y: 150, s: 1 }, fo: .15 });
  vis('cursor', s.s0 + .6, T.progress.s0 + .8, { pop: false, tf: false, fi: .3 });
  vis('cursor', T.done.L[1] - .8, T.outro.s0 + .2, { pop: false, tf: false, fi: .3 });
  act(s.s0, -1);
  // 右键 → 全部解压缩
  act(s.L[1], 0);
  move(s.L[1] - .5, row('zip'), .6);
  at(s.L[1] + .2, () => selRow('zip'));
  let ctxAt = null;
  click(s.L[1] + .4, () => { ctxAt = curPos(); }, 'right');
  vis('ctx', s.L[1] + .45, s.L[1] + 2.5, { fi: .1, fo: .1, pop: false, base: () => ({ x: ctxAt.x + 4, y: ctxAt.y + 4, s: 1 }) });
  move(s.L[1] + 1.1, '#ctx-extract', .6);
  at(s.L[1] + 1.7, () => hov('#ctx-extract'));
  click(s.L[1] + 2.35, null);
  vis('extract', s.L[1] + 2.6, s.L[2] + 2.0, { base: { x: 240, y: 240, s: 1 }, fo: .2 });
  // 提取
  act(s.L[2], 1);
  move(s.L[2] + .1, '#ex-ok', .7);
  at(s.L[2] + .8, () => hov('#ex-ok'));
  click(s.L[2] + 1.1, () => { $('ex-step1').hidden = true; $('ex-step2').hidden = false; });
  PFILL.push({ t0: s.L[2] + 1.15, t1: s.L[2] + 1.8 });
  at(s.L[2] + 2.02, () => { exRows('folder'); selRow(''); });
  vis('explorer', s.L[2] + 2.1, T.open.L[3] + 3.1, { base: { x: 110, y: 150, s: 1 }, fi: .3 });
}
// 第 2 步：打开 + SmartScreen
{
  const s = T.open;
  act(s.s0, -1);
  spot(s.L[0] + .1, s.E[0] + .2, '#ex-rows', 6);
  act(s.L[1], 0);
  move(s.L[1], row('exe'), .7);
  at(s.L[1] + .75, () => selRow('exe'));
  ring(s.L[1] + .6, s.L[1] + 1.6, `#ex-rows .ex-row[data-k="exe"]`, 4);
  click(s.L[1] + 1.5, null, 'double');
  vis('smart', s.L[1] + 2.1, s.L[3] + 2.4, { base: { x: 280, y: 190, s: 1 }, fo: .2 });
  act(s.L[3], 1);
  move(s.L[3], '#ss-more', .55);
  at(s.L[3] + .5, () => hov('#ss-more'));
  click(s.L[3] + .65, () => { $('ss-more').hidden = true; $('ss-info').hidden = false; $('ss-run').hidden = false; });
  move(s.L[3] + 1.25, '#ss-run', .6);
  at(s.L[3] + 1.85, () => hov('#ss-run'));
  click(s.L[3] + 2.05, null);
  act(s.L[3] + 1.4, 2);
  at(s.L[3] + 2.3, () => appPage('p0'));
  vis('appwin', s.L[3] + 2.5, T.home.s0 + .3, { base: APP, fo: .25 });
  at(s.L[4] + 1.0, () => appPage('p1'));
}
// 第 3 步：填写
{
  const s = T.fill;
  act(s.s0, -1);
  ring(s.L[0], s.E[0] + .2, ['app:#p1 .field-label', 'app:#in-phone'], 14);
  act(s.L[1], 0);
  move(s.L[1], 'app:#in-code', .6);
  click(s.L[1] + .65, () => aq('#in-code').focus());
  spot(s.L[1], s.E[1] + .25, 'app:#in-code', 10);
  keys(s.L[1] + .95, s.L[1] + 1.9);
  at(s.L[1] + 1.3, () => setVal(aq('#in-code'), CODE1));
  act(s.L[2], 1);
  move(s.L[2], 'app:#in-phone', .5);
  click(s.L[2] + .55, () => aq('#in-phone').focus());
  type(s.L[2] + .75, s.L[2] + 2.1, '#in-phone', PHONE);
  spot(s.L[2], s.E[3] + .3, 'app:#in-phone', 10);
  call(s.L[3] + .1, s.E[3] + .3, 'app:#in-phone', '账号 = 手机号', 'below');
}
// 确认手机号
{
  const s = T.confirm;
  move(s.s0 + .05, 'app:#btn-start', .55);
  click(s.L[0] + .45, () => aq('#btn-start').click());
  ring(s.L[0] + 1.0, s.E[0] + .25, 'app:#cf-phone', 8);
  act(s.L[1], 2);
  ring(s.L[1], s.E[1] + .25, 'app:#cf-pw', 8);
  call(s.L[1] + .2, s.E[1] + .3, 'app:#cf-pw', '密码 = 手机号后 8 位', 'right');
  move(s.L[2], 'app:#m-phone .btn:not(.gray)', .6);
  ring(s.L[2] + .3, s.L[2] + 1.25, 'app:#m-phone .btn:not(.gray)', 6);
  click(s.L[2] + 1.25, () => aq('#m-phone .btn:not(.gray)').click());
}
// 第 4 步：自动配置
{
  const s = T.progress;
  act(s.s0, -1);
  move(s.s0 + .1, { xy: [1085, 900] }, .9);
  at(s.s0 + .25, () => step(1, 'active', '正在连接服务器…'));
  at(s.L[0] + 1.0, () => step(1, 'done', '已连接 · https://www.runwuai.com（润物AI）'));
  at(s.L[0] + 1.2, () => step(2, 'active', '正在注册…'));
  act(s.L[1], 0);
  ring(s.L[1], s.E[1] + .3, ['app:#nd-conn', 'app:#nd-redeem'], 6);
  at(s.L[1] + .3, () => step(2, 'done', '138****5678 · 新账号已注册，密码已保存本机'));
  at(s.L[1] + .5, () => step(3, 'active', '正在兑换，请稍候…'));
  at(s.L[1] + 1.9, () => step(3, 'done', '兑换成功 · 到账 {amount:5000000}'));
  act(s.L[2], 1);
  at(s.L[2] + .1, () => step(8, 'active', '正在下载 DSH…'));
  ring(s.L[2], s.L[3] + 2.7, 'app:#nd-install', 6);
  fast(s.L[2] + .25, s.L[3] + 2.5);
  dl(s.L[2] + .3, s.L[3] + 1.6, 148);
  at(s.L[3] + 1.7, () => { emit('flow:dl', { pct: 100, label: '下载完成' }); step(8, 'active', '正在安装，请稍候…'); });
  at(s.L[3] + 2.6, () => step(8, 'done', 'DSH 已安装'));
  act(s.L[3] + 2.6, 2);
  ring(s.L[3] + 2.75, s.s1 - .1, 'app:#nd-config', 6);
  at(s.L[3] + 2.8, () => step(4, 'active', '正在生成密钥…'));
  at(s.L[3] + 3.1, () => step(4, 'done', '已生成密钥 runwu-auto'));
  at(s.L[3] + 3.3, () => step(5, 'done', '2 个模型可用 · 默认 deepseek-chat'));
  at(s.L[3] + 3.5, () => step(6, 'active', '正在写入 DSH 配置…'));
  at(s.L[3] + 4.0, () => step(6, 'done', 'DSH 配置已写入 · 原配置已备份'));
  at(s.L[3] + 4.2, () => step(7, 'done', '已保存 · 下次打开自动登录'));
  at(s.L[3] + 4.3, () => {
    Object.assign(S(), { installed: true, authed: true, bal: 5000000, used: 0 });
    S().result = { mode: 'new', username: PHONE, amountQuota: 5000000, balanceQuota: 5000000, usedQuota: 0, sk: 'sk-Xk9QmR2vT7bLp4sN8cWd3FhJ6gYz1aEu5oPi0rSt', models: ['deepseek-chat', 'deepseek-reasoner'] };
  });
  at(s.s1 - .15, () => emit('flow:done', {}));
}
// 完成
{
  const s = T.done;
  ring(s.L[0] + .1, s.E[0] + .3, ['app:#p4 .badge', 'app:#p4-money'], 12);
  move(s.L[1] - .6, 'app:#btn-open4', .7);
  ring(s.L[1] + .1, s.L[1] + 1.4, 'app:#btn-open4', 6);
  click(s.L[1] + .7, () => aq('#btn-open4').click());
  at(s.s1 - .1, () => { S().running = false; });
}
// 第 5 步：日常使用 · 再次打开工具（首页）
{
  const s = T.home;
  act(s.s0, -1);
  at(s.s0 + .35, () => {
    Object.assign(S(), { authed: true, installed: true, running: false, bal: 4382500, used: 617500 });
    appD().querySelectorAll('.toast').forEach(t => t.classList.remove('show'));
    appPage('p0');
  });
  at(s.s0 + .45, () => appW().goHome());
  vis('appwin', s.s0 + .85, T.outro.s0 + .4, { base: APP, fi: .35 });
  ring(s.L[0] + .3, s.s1 - .05, 'app:#p2 .card.acct', 8);
}
// 查看用量
{
  const s = T.usage;
  act(s.s0, 0);
  const link = appEl(byText('#p2 .foot-links .link', '查看用量'));
  move(s.s0 + .1, link, .7);
  click(s.L[0] + .9, () => byText('#p2 .foot-links .link', '查看用量')(appD()).click());
  at(s.L[0] + 1.1, () => setSite('signin_00'));
  vis('browser', s.L[0] + 1.3, s.s1, { base: { x: 104, y: 144, s: 1.04 }, fo: .3 });
  move(s.L[1], { site: box(SB.user) }, .6);
  click(s.L[1] + .65, null);
  siteSeq(s.L[1] + .85, s.L[1] + 2.3, 1, 11);
  call(s.L[1] + .5, s.E[1] + .3, { site: box(SB.user) }, '账号 = 手机号', 'right');
  move(s.L[2], { site: box(SB.pw) }, .4);
  click(s.L[2] + .45, null);
  siteSeq(s.L[2] + .6, s.L[2] + 1.7, 12, 19);
  call(s.L[2] + .2, s.E[2] + .3, { site: box(SB.pw) }, '手机号后 8 位', 'right');
  move(s.L[3] - .25, { site: box(SB.submit) }, .4);
  click(s.L[3] + .25, () => setSite('logs'));
  ring(s.L[3] + .7, s.E[3] + .3, { site: [224, 272, 872, 330] }, 4);
}
// 访问润物AI系统
{
  const s = T.system;
  act(s.s0, 1);
  move(s.s0 + .1, appEl(d => d.querySelectorAll('.tbar .tb-help')[0]), .7);
  click(s.L[0] + .9, () => appD().querySelectorAll('.tbar .tb-help')[0].click());
  at(s.L[0] + 1.1, () => setSite('dash'));
  vis('browser', s.L[0] + 1.3, s.s1, { base: { x: 104, y: 144, s: 1.04 }, fo: .3 });
  move(s.L[0] + 2.0, { site: [16, 172, 176, 32] }, .6);
  click(s.L[1] + .1, () => setSite('keys'));
  ring(s.L[1] + .4, s.L[1] + 1.7, { site: [224, 166, 872, 84] }, 4);
  move(s.L[1] + 1.4, { site: [16, 280, 176, 32] }, .5);
  click(s.L[1] + 2.05, () => setSite('wallet'));
  ring(s.L[1] + 2.3, s.L[1] + 3.5, { site: [224, 122, 872, 124] }, 4);
  ring(s.L[1] + 3.5, s.s1 - .1, { site: [244, 466, 832, 68] }, 4);
}
// 联系客服
{
  const s = T.support;
  act(s.s0, 2);
  move(s.s0 + .1, appEl(d => d.querySelectorAll('.tbar .tb-help')[1]), .7);
  click(s.L[0] + 1.1, () => appD().querySelectorAll('.tbar .tb-help')[1].click());
  ring(s.L[1], s.E[1] + .3, 'app:#sup-qr', 8);
  move(s.L[2], 'app:#m-support .sup-diag .btn', .6);
  ring(s.L[2] + .3, s.E[2] + .4, 'app:#m-support .sup-diag .btn', 6);
  click(s.L[2] + 1.0, () => aq('#m-support .sup-diag .btn').click());
}
// 结尾
{
  const s = T.outro;
  vis('outro', s.s0, TOTAL + 5, { fi: .6, pop: false });
  at(s.s0 + .7, () => aq('#m-support').classList.remove('show'));
  reveal('#ot-h', s.s0 + .2); reveal('#ot-c1', s.L[0] + .3); reveal('#ot-c2', s.L[0] + 1.3); reveal('#ot-c3', s.L[0] + 2.4);
  reveal('#ot-r2', s.L[1]);
}
/* ================= 渲染引擎 ================= */
ACTS.sort((a, b) => a.t - b.t || a.i - b.i);
MOVES.sort((a, b) => a.t - b.t);
CLICKS.sort((a, b) => a.t - b.t);
ACTIVE.sort((a, b) => a.t - b.t);
let ai = 0, mi = -1, ci = 0, CUR = { x: 960, y: 760 }, curCh = -2, chT = 0;
const curPos = () => ({ ...CUR });
$('chapters').innerHTML = CHAPTERS.map((c, i) => `${i ? '<span class="sep"></span>' : ''}<span class="ch" data-i="${i}"><b>${i + 1}</b>${c}</span>`).join('');

function env(iv, t) {
  if (t < iv.t0 || t > iv.t1) return 0;
  const a = iv.fi ? clamp((t - iv.t0) / iv.fi) : 1;
  const b = iv.fo ? clamp((iv.t1 - t) / iv.fo) : 1;
  return Math.min(a, b);
}
function pick(list, t, fade = .25) {
  let best = null, e = 0;
  for (const it of list) {
    const v = env({ t0: it.t0, t1: it.t1, fi: fade, fo: fade }, t);
    if (v > 0 && (!best || it.t0 >= best.t0)) { best = it; e = v; }
  }
  return [best, e];
}
function place(el, r, op) {
  el.style.opacity = op;
  if (!r || op <= 0) return;
  el.style.transform = `translate(${r.x}px,${r.y}px)`;
  el.style.width = r.w + 'px'; el.style.height = r.h + 'px';
}
const pad = (r, p) => r && ({ x: r.x - p, y: r.y - p, w: r.w + 2 * p, h: r.h + 2 * p });

function renderAt(t) {
  // 1 动作
  while (ai < ACTS.length && ACTS[ai].t <= t) { try { ACTS[ai].fn(); } catch (e) { console.error('act', ACTS[ai].t, e); } ai++; }
  // 2 鼠标
  while (mi + 1 < MOVES.length && MOVES[mi + 1].t <= t) {
    mi++;
    const m = MOVES[mi];
    m.from = { ...CUR };
    const r = rectOf(m.to);
    m.toPt = r ? center(r) : { ...CUR };
  }
  if (mi >= 0) {
    const m = MOVES[mi], k = ease((t - m.t) / m.dur);
    CUR = { x: m.from.x + (m.toPt.x - m.from.x) * k, y: m.from.y + (m.toPt.y - m.from.y) * k };
  }
  while (ci < CLICKS.length && CLICKS[ci].t <= t) { CLICKS[ci].p = { ...CUR }; ci++; }
  let press = 1, rip = null, ripK = 0;
  for (const c of CLICKS) {
    if (!c.p) continue;
    const starts = c.kind === 'double' ? [c.t, c.t + .2] : [c.t];
    for (const s0 of starts) {
      const d = t - s0;
      if (d >= 0 && d < .12) press = .84;
      if (d >= 0 && d < .5) { rip = c; ripK = d / .5; }
    }
  }
  $('cursor').style.transform = `translate(${CUR.x - 2}px,${CUR.y - 2}px) scale(${press})`;
  const rp = $('ripple');
  if (rip) {
    rp.style.opacity = 1 - ripK;
    rp.style.borderColor = rip.kind === 'right' ? 'rgba(59,130,246,.95)' : 'rgba(255,176,32,.95)';
    rp.style.transform = `translate(${rip.p.x}px,${rip.p.y}px) scale(${.3 + ripK})`;
  } else rp.style.opacity = 0;
  // 3 图层
  for (const id in VIS) {
    const el = $(id);
    let best = null, e = 0;
    for (const iv of VIS[id]) { const v = env(iv, t); if (v > e) { e = v; best = iv; } }
    if (id === 'panel') { el.dataset.env = e; continue; }
    el.style.opacity = e;
    if (best && best.tf) {
      if (typeof best.base === 'function') best.base = best.base();
      const b = best.base || { x: 0, y: 0, s: 1 };
      const inK = best.fi ? clamp((t - best.t0) / best.fi) : 1;
      const ps = best.pop ? .965 + .035 * easeOut(inK) : 1;
      el.style.transform = `translate(${b.x}px,${b.y}px) scale(${b.s * ps})`;
    }
    el.style.zIndex = best && best.z ? best.z : '';
  }
  // 4 顶栏与面板
  const sc = TL.scenes.find(s => t >= s.start && t < s.start + s.dur) || TL.scenes[TL.scenes.length - 1];
  const ch = SCENE_CH[sc.id];
  if (ch !== undefined && ch !== curCh) {
    curCh = ch; chT = t;
    const P = PANELS[ch];
    $('panel').innerHTML = `<div class="pn-num">${P.num}</div><div class="pn-step">STEP ${ch + 1}</div><div class="pn-title">${P.title}</div>
      <div class="pn-tips">${P.tips.map((x, i) => `<div class="pn-tip" data-i="${i}"><i>${i + 1}</i><span>${x}</span></div>`).join('')}</div>`;
  }
  const f = easeOut((t - chT) / .5);
  $('panel').style.opacity = (+$('panel').dataset.env || 0) * f;
  $('panel').style.transform = `translateX(${40 * (1 - f)}px)`;
  let tip = -1;
  for (const a of ACTIVE) if (a.t <= t) tip = a.tip;
  document.querySelectorAll('#panel .pn-tip').forEach(el => el.classList.toggle('on', +el.dataset.i === tip));
  document.querySelectorAll('#chapters .ch').forEach(el => {
    const i = +el.dataset.i;
    el.classList.toggle('on', i === curCh); el.classList.toggle('ok', i < curCh);
    el.querySelector('b').textContent = i < curCh ? '✓' : String(i + 1);
  });
  // 5 高亮与标注
  { const [it, e] = pick(SPOTS, t); place($('spot'), it && pad(rectOf(it.target), it.pad), e); }
  { const [it, e] = pick(RINGS, t);
    const p = it ? it.pad + 2.5 * Math.sin((t - it.t0) * Math.PI * 2 / 1.1) : 0;
    place($('ring'), it && pad(rectOf(it.target), p), e); }
  { const [it, e] = pick(CALLS, t), el = $('callout');
    el.style.opacity = e;
    if (it && e > 0) {
      if (el.textContent !== it.text) el.textContent = it.text;
      el.className = 'layer ' + it.side;
      const r = rectOf(it.target), h = el.offsetHeight, k = easeOut(e);
      let x = r.x, y = r.y + r.h + 20;
      if (it.side === 'right') { x = r.x + r.w + 24; y = r.y + r.h / 2 - h / 2; }
      if (it.side === 'above') { y = r.y - 20 - h; }
      el.style.transform = `translate(${x}px,${y + 10 * (1 - k)}px)`;
    } }
  { const [it, e] = pick(KEYS, t, .15); $('keys').style.opacity = e; $('keys').style.transform = `translate(${CUR.x + 28}px,${CUR.y + 30}px)`; }
  { const [, e] = pick(FAST, t); $('fast').style.opacity = e; }
  for (const r of REVEALS) {
    const el = document.querySelector(r.sel), k = easeOut((t - r.t) / r.dur);
    el.style.opacity = t < r.t ? 0 : k;
    el.style.transform = (r.sel === '#ot-r2' ? 'translateX(-50%) ' : '') + `translateY(${r.dy * (1 - k)}px)`;
  }
  // 6 输入、网页、下载进度
  for (const o of TYPES) {
    if (t < o.t0) continue;
    const n = Math.round(clamp((t - o.t0) / (o.t1 - o.t0)) * o.text.length);
    if (n !== o.last) { o.last = n; setVal(aq(o.sel), o.text.slice(0, n)); }
  }
  for (const o of SEQS) {
    if (t < o.t0) continue;
    const n = o.a + Math.floor(clamp((t - o.t0) / (o.t1 - o.t0)) * (o.b - o.a) + 1e-6);
    if (n !== o.last) { o.last = n; setSite('signin_' + String(n).padStart(2, '0')); }
  }
  for (const o of DLS) {
    if (t < o.t0 || t > o.t1 + .05) continue;
    const pct = Math.floor(clamp((t - o.t0) / (o.t1 - o.t0)) * 100);
    if (pct !== o.last && pct < 100) { o.last = pct; emit('flow:dl', { pct, label: `${Math.round(o.total * pct / 100)} / ${o.total} MB` }); }
  }
  for (const o of PFILL) $('ex-pfill').style.width = (t < o.t0 ? 0 : clamp((t - o.t0) / (o.t1 - o.t0)) * 100) + '%';
  // 7 字幕
  let line = null;
  for (let i = 0; i < LINES.length; i++) {
    const l = LINES[i], next = LINES[i + 1];
    const end = Math.min(l.t1 + .25, next ? next.t0 : 1e9);
    if (t >= l.t0 - .05 && t < end) { line = l; break; }
  }
  const sub = $('subs');
  if (line) {
    if ($('sub-t').textContent !== line.text) $('sub-t').textContent = line.text;
    sub.style.opacity = Math.min(clamp((t - line.t0 + .05) / .15), 1);
  } else sub.style.opacity = 0;
}

async function ready() {
  const wait = (fn, ms = 15000) => new Promise((res, rej) => {
    const t0 = Date.now();
    (function poll() { try { if (fn()) return res(); } catch (e) { /* 继续等 */ } if (Date.now() - t0 > ms) return rej(new Error('timeout')); requestAnimationFrame(poll); })();
  });
  await wait(() => aq('#p1.show'));
  await wait(() => $('p6frame').contentDocument.querySelector('#p6.show'));
  await Promise.all([...document.images].map(i => i.decode().catch(() => {})));
  renderAt(0);
  return true;
}
window.renderAt = renderAt;
window.TOTAL = TOTAL;
window.getClicks = () => CLICKS.map(c => ({ t: c.t, kind: c.kind }));
window.STAGE_READY = ready();

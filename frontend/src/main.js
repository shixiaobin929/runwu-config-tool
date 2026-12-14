// 润物AI 配置工具 v0.3 前端：P0 启动 / P1 首次使用 / P2 欢迎回来 / P3 执行中 / P4 完成 / P6 请先解压，
// P5 出错以弹窗覆盖在当前页上。版本（客户端）由后端读 exe 旁的配置文件决定，前端只展示。
import { ICONS } from './icons-two.js';
import * as B from '../wailsjs/go/main/App.js';

/* ============ 状态 ============ */
let ED = { ok: false, clientId: '', clientName: '', clientShort: '' }; // GetEdition
let APP = { server: '', apiBase: '', display: null };                // GetAppInfo
let ACCT = null;      // 本机账号（GetSavedAccount）
let CST = null;       // 客户端状态（GetClientStatus）
let RES = null;       // 最近一次流程结果
let RUN = null;       // 当前 / 上一次运行参数 { mode, code, phone }
let busy = false;
let ERRP = null;      // 当前出错信息（flow:error 载荷）
let SUPPORT = null;   // 客服二维码与话术（GetSupport 缓存）

const $ = id => document.getElementById(id);
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const mask = p => (p && p.length === 11) ? p.slice(0, 3) + '****' + p.slice(7) : (p || '—');
const fmt344 = p => (p && p.length === 11) ? `${p.slice(0, 3)} ${p.slice(3, 7)} ${p.slice(7)}` : p;
const short = () => ED.clientShort || ED.clientName || '客户端';
const fullName = () => ED.clientName || short();

/* ============ toast / 复制 ============ */
let toastTimer = null;
function toast(msg, ms) {
  const t = $('toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('show'), ms || 2200);
}
async function copyText(text, label) {
  let ok = false;
  try { ok = await window.runtime.ClipboardSetText(text); } catch (e) { /* 退回浏览器剪贴板 */ }
  if (!ok) { try { await navigator.clipboard.writeText(text); ok = true; } catch (e) { /* 忽略 */ } }
  toast(ok ? '已复制' + (label ? label : '') : '复制失败，请手动选中复制');
}

/* ============ 额度展示：与 new-api 控制台一致 ============ */
// 展示规则（符号 / 汇率 / 类型）由 GetAppInfo().display 从 /api/status 透传；后端只给原始 quota。
const USD_FALLBACK = { quotaPerUnit: 500000, quotaDisplayType: 'USD', customCurrencySymbol: '¤', customCurrencyExchangeRate: 1, usdExchangeRate: 1 };
function quotaMeta() {
  const d = APP.display || USD_FALLBACK;
  switch (d.quotaDisplayType) {
    case 'CNY':    return { kind: 'currency', symbol: '¥', rate: d.usdExchangeRate };
    case 'CUSTOM': return { kind: 'custom', symbol: d.customCurrencySymbol, rate: d.customCurrencyExchangeRate };
    case 'TOKENS': return { kind: 'tokens' };
    default:       return { kind: 'currency', symbol: '$', rate: 1 };
  }
}
const trimZeros = s => s.includes('.') ? s.replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '') : s;
// fmtQuota(原始 quota) → "TOKEN- 10" / "$ 10.5" / "¥ 72" / "1.2k"（取整规则照搬 new-api 前端）
function fmtQuota(quota) {
  if (quota === null || quota === undefined || Number.isNaN(quota)) return '—';
  const m = quotaMeta();
  if (m.kind === 'tokens') {
    if (Math.abs(quota) >= 1000) return trimZeros((quota / 1000).toFixed(1)) + 'k';
    return String(quota);
  }
  const d = APP.display || USD_FALLBACK;
  const qpu = d.quotaPerUnit > 0 ? d.quotaPerUnit : 500000;
  const rate = (m.rate > 0) ? m.rate : 1;
  const v = quota / qpu * rate;
  const digits = Math.abs(v) >= 1 ? 2 : 4;
  const num = new Intl.NumberFormat(undefined, { minimumFractionDigits: 0, maximumFractionDigits: digits }).format(v);
  return `${m.symbol} ${num}`;
}
// 后端进度文案里的占位符 "到账 {amount:5000000}" → 按展示规则替换
const fillAmount = text => String(text || '').replace(/\{amount:([\d.eE+-]+)\}/g, (_, n) => fmtQuota(Number(n)));
const amountOf = text => { const m = /\{amount:([\d.eE+-]+)\}/.exec(String(text || '')); return m ? Number(m[1]) : null; };

/* ============ 窗口按钮 ============ */
$('btn-min').onclick = () => window.runtime.WindowMinimise();
$('btn-max').onclick = async () => {
  let maxed = false;
  try { maxed = await window.runtime.WindowIsMaximised(); } catch (e) { /* 忽略 */ }
  $('btn-max').classList.toggle('maxed', !maxed);
  window.runtime.WindowToggleMaximise();
};
$('btn-close').onclick = () => window.runtime.Quit();
function quitApp() { window.runtime.Quit(); }
setInterval(async () => {
  try { $('btn-max').classList.toggle('maxed', !!(await window.runtime.WindowIsMaximised())); } catch (e) { /* 忽略 */ }
}, 3000);

/* ============ 页面与弹窗 ============ */
const PAGES = ['p0', 'p1', 'p2', 'p3', 'p4', 'p6'];
function show(id) {
  PAGES.forEach(p => $(p).classList.toggle('show', p === id));
  $('main').scrollTop = 0;
}
const shown = id => $(id).classList.contains('show');
function openModal(id) { $(id).classList.add('show'); }
function closeModal(id) { $(id).classList.remove('show'); }
// 点空白处可关闭的弹窗（密码框 / 运行确认 / 出错面板不行：后端在等答复或必须做选择）
['m-support', 'm-help', 'm-adv', 'm-phone', 'm-update'].forEach(id => {
  $(id).addEventListener('click', e => { if (e.target.id === id) id === 'm-help' ? closeHelp() : closeModal(id); });
});
document.addEventListener('click', e => { if (!e.target.closest('.more')) $('more-menu').hidden = true; });

/* ============ 客户端名称（标题、按钮、说明） ============ */
function applyNames() {
  const t = '润物AI 配置工具' + (ED.ok ? ' · ' + short() + ' 版' : '');
  $('win-title').textContent = t;
  document.title = t;
  document.querySelectorAll('.cname').forEach(el => { el.textContent = short(); });
  $('btn-open4').textContent = '打开 ' + short();
  $('p2-cname').textContent = fullName();
  if (ICONS[ED.clientId]) $('p2-clogo').src = ICONS[ED.clientId];
}

/* ============ P6 请先解压 ============ */
function renderP6() {
  $('p6-why').textContent = ED.inArchive
    ? '你是直接在压缩包里打开的，工具缺少必要的文件。'
    : `工具旁边缺少「${ED.fileName || '润物AI配置.json'}」文件，请重新解压完整的压缩包。`;
}

/* ============ P1 首次使用 ============ */
// 兑换码原样提交：只去掉复制带进来的空白，不改大小写、不删其它字符
const cleanCode = v => String(v || '').replace(/[\s　]/g, '');
const validPhone = v => /^1[3-9]\d{9}$/.test(v);
function digitsOnly(el) {
  const v = el.value.replace(/\D/g, '').slice(0, 11);
  if (v !== el.value) el.value = v;
}
$('in-phone').addEventListener('input', e => { digitsOnly(e.target); setErr('phone', false); });
$('in-code').addEventListener('input', () => setErr('code', false));
$('in-code').addEventListener('keydown', e => { if (e.key === 'Enter') $('in-phone').focus(); });
$('in-phone').addEventListener('keydown', e => { if (e.key === 'Enter') startNew(); });
function setErr(which, on) {
  $('in-' + which).classList.toggle('err', on);
  $(which + '-err').classList.toggle('show', on);
}
function renderP1() {
  const st = CST && CST.installed
    ? `${short()}：<span class="ok">已安装 ✓</span>`
    : `${short()}：未安装，将自动下载安装`;
  $('p1-cst').innerHTML = st;
  $('p1-back').hidden = !(ACCT && ACCT.authed);
}
function startNew() {
  if (busy) { toast('已有任务在执行中'); return; }
  const code = cleanCode($('in-code').value);
  const phone = $('in-phone').value.replace(/\D/g, '');
  setErr('code', !code);
  setErr('phone', !validPhone(phone));
  if (!code) { $('in-code').focus(); return; }
  if (!validPhone(phone)) { $('in-phone').focus(); return; }
  $('cf-phone').textContent = fmt344(phone);
  $('cf-pw').textContent = phone.slice(-8);
  openModal('m-phone');
}
function confirmPhone() {
  closeModal('m-phone');
  run('new', cleanCode($('in-code').value), $('in-phone').value.replace(/\D/g, ''));
}
/* ============ P2 欢迎回来（复购主页） ============ */
let CFGCHK = '';      // 本地配置体检结论（CheckConfig）：ok 时显示"已配置 ✓"
let launching = false;
function renderP2() {
  if (!ACCT) return;
  $('p2-phone').textContent = mask(ACCT.username);
  const on = !!ACCT.online;
  $('p2-login').textContent = on ? '已登录 ✓' : '离线';
  $('p2-login').classList.toggle('off', !on);
  $('p2-bal').textContent = on ? fmtQuota(ACCT.balanceQuota) : '—';
  $('p2-offline').hidden = on;
  $('p2-offline').textContent = {
    limited: '登录太频繁，服务器暂时限制了，约 10 分钟后重新打开即可（不影响已配置的客户端）',
    auth: '本机保存的密码已失效，兑换时会让你重新输入密码',
  }[ACCT.offline] || '暂时连不上服务器，请检查网络';
  const total = on ? (ACCT.balanceQuota + ACCT.usedQuota) : 0;
  $('p2-usage').hidden = !(total > 0);
  if (total > 0) {
    $('p2-ufill').style.width = Math.max(0, Math.min(100, ACCT.usedQuota / total * 100)).toFixed(1) + '%';
    $('p2-utxt').textContent = '已用 ' + fmtQuota(ACCT.usedQuota);
  }
  renderClientRow();
}
function renderClientRow() {
  const btn = $('btn-open2');
  const hasCode = !!cleanCode($('in-code2').value);
  $('btn-redeem').disabled = !hasCode || busy;
  btn.className = 'btn' + (hasCode ? ' gray' : '');   // 没填码时「打开」是视觉主按钮
  btn.disabled = launching;
  const installed = !!(CST && CST.installed);
  if (!installed) {
    $('p2-cst').textContent = '未安装';
    btn.textContent = '安装并配置';
    btn.dataset.act = 'install';
  } else if (CST.running) {
    $('p2-cst').innerHTML = '<span class="ok">正在运行</span>';
    btn.textContent = '已打开';
    btn.disabled = true;
    btn.dataset.act = '';
  } else if (CFGCHK === 'missing' || CFGCHK === 'mismatch') {
    // 体检发现没配置 / 配置和账号对不上（如上次配置中途失败）：直接给配置入口，不消耗兑换码
    $('p2-cst').textContent = CFGCHK === 'missing' ? '还没配置润物AI' : '配置需要更新';
    btn.textContent = '配置 ' + short();
    btn.dataset.act = 'install';
  } else {
    $('p2-cst').innerHTML = CFGCHK === 'ok' ? '<span class="ok">已配置 ✓</span>' : '已安装';
    btn.textContent = launching ? '正在启动…' : '打开 ' + short();
    btn.dataset.act = 'open';
  }
}
$('in-code2').addEventListener('input', renderClientRow);
$('in-code2').addEventListener('keydown', e => { if (e.key === 'Enter') redeem(); });
function clientAction(btn) {
  if (btn.dataset.act === 'install') run('fixconfig', '', '');
  else if (btn.dataset.act === 'open') launchClient(btn);
}
function redeem() {
  const code = cleanCode($('in-code2').value);
  if (!code || busy) return;
  run('redeemagain', code, '');
}
function toggleMore(e) { e.stopPropagation(); $('more-menu').hidden = !$('more-menu').hidden; }
function switchPhone() {
  $('more-menu').hidden = true;
  $('in-code').value = ''; $('in-phone').value = '';
  setErr('code', false); setErr('phone', false);
  renderP1();
  show('p1');
  $('in-code').focus();
}
async function openUsage() { await B.OpenUsage(); toast('已在浏览器打开用量页面'); }
async function openSystem() { await B.OpenSystem(); toast('已在浏览器打开润物AI 系统'); }
/* ============ 打开客户端（P2 / P4 共用） ============ */
async function launchClient(btn) {
  if (launching) return;
  launching = true;
  btn.disabled = true;
  btn.textContent = '正在启动…';
  const err = await B.LaunchClient();
  if (err) { launching = false; btn.disabled = false; btn.textContent = '打开 ' + short(); toast(err, 3500); renderClientRow(); return; }
  const ok = await B.WaitClientWindow(45);
  launching = false;
  btn.disabled = false;
  btn.textContent = '打开 ' + short();
  if (ok) {
    if (CST) CST.running = true;
    toast(short() + ' 已打开');
  } else {
    toast(short() + ' 还在启动（首次打开较慢），再等几秒；一直没出现就再点一次', 4200);
  }
  renderClientRow();
}

/* ============ 高级信息（P2 弹窗 / P4 折叠区） ============ */
// 模型列表显示：默认模型（后端已排在第一个）后面标「（默认）」
const modelsText = ms => (ms && ms.length) ? ms.map((m, i) => i === 0 ? m + '（默认）' : m).join('、') : '';
// d: { username, sk, models }；extras=true 时附「复制全部」「保存到桌面」（P4）
function advHTML(d, extras) {
  const sk = d.sk ? d.sk.slice(0, 6) + '…' + d.sk.slice(-4) : '—';
  const models = modelsText(d.models) || '—';
  const row = (k, v, act, cls) => `<div class="adv-row"><span class="k">${k}</span><span class="v ${cls || ''}">${esc(v)}</span>${act ? `<span class="link" onclick="${act}">复制</span>` : ''}</div>`;
  let h = row('系统网址', APP.server, "advCopy('server')")
    + (d.username ? row('用户名', d.username, "advCopy('user')") : '')
    + (d.username ? row('默认密码', '••••••••（手机号后 8 位）', "advCopy('pw')") : '')
    + row('API 地址', APP.apiBase, "advCopy('api')")
    + row('API 密钥', sk, d.sk ? "advCopy('sk')" : '')
    + row('支持模型', models, d.models && d.models.length ? "advCopy('models')" : '', 'wrap');
  if (extras) h += `<div class="adv-acts"><button class="btn ghost" onclick="advCopy('all')">复制全部</button><button class="btn ghost" onclick="saveDesktop()">保存到桌面</button></div>`;
  return h;
}
let ADV = null;  // 当前高级信息数据源
function advCopy(what) {
  const d = ADV || {};
  const map = {
    server: [APP.server, '系统网址'], user: [d.username, '用户名'], pw: [(d.username || '').slice(-8), '默认密码'],
    api: [APP.apiBase, 'API 地址'], sk: [d.sk, 'API 密钥'], models: [(d.models || []).join('\n'), '支持模型'],
  };
  if (what === 'all') {
    copyText([
      '系统网址：' + APP.server, '用户名：' + (d.username || ''), '密码：手机号后 8 位',
      'API 地址：' + APP.apiBase, 'API 密钥：' + (d.sk || ''), '支持模型：' + modelsText(d.models),
    ].join('\n'), '全部信息');
    return;
  }
  const [v, label] = map[what] || [];
  if (v) copyText(v, label); else toast('暂无' + (label || ''));
}
function openAdv() {
  $('more-menu').hidden = true;
  ADV = { username: ACCT && ACCT.username, sk: ACCT && ACCT.sk, models: ACCT && ACCT.models };
  $('adv-body').innerHTML = advHTML(ADV, false);
  openModal('m-adv');
}
function toggleAdv4() {
  const box = $('p4-adv');
  box.hidden = !box.hidden;
  $('p4-adv-tg').textContent = '高级信息 ' + (box.hidden ? '▾' : '▴');
  if (!box.hidden) { ADV = { username: RES && RES.username, sk: RES && RES.sk, models: RES && RES.models }; box.innerHTML = advHTML(ADV, true); }
}
async function saveDesktop() { const err = await B.SaveAccountToDesktop(); toast(err || '已保存到桌面'); }
/* ============ 启动流程 ============ */
async function run(mode, code, phone) {
  if (busy) { toast('已有任务在执行中'); return; }
  closeModal('m-error'); closeModal('m-update');
  // 是否显示「安装客户端」节点：按点击时的检测结果决定（后端真要安装时也会补出来）
  if (mode !== 'redeemagain') { try { CST = await B.GetClientStatus(); } catch (e) { /* 忽略 */ } }
  const err = await B.StartFlow(mode, code, phone);
  if (err) { toast(err, 3500); return; }
  busy = true;
  RUN = { mode, code, phone };
  ERRP = null;
  $('detail-list').innerHTML = '';
  if (mode === 'redeemagain') {   // 复购：留在 P2，按钮原地转圈，几秒完成
    $('btn-redeem').disabled = true;
    $('btn-redeem').innerHTML = '<span class="spin"></span> 兑换中…';
    return;
  }
  renderNodes(mode, !(CST && CST.installed));
  $('p3-title').textContent = mode === 'fixconfig' ? '正在重新配置，请不要关闭窗口' : '正在为你配置，请不要关闭窗口';
  show('p3');
}

/* ============ P3 进度节点 ============ */
// 显示节点 ← 后端步骤：连接账号 1、2；兑换额度 3；安装客户端 8（仅未安装时）；配置客户端 4~7
const NODES = {
  conn:    { name: () => '连接账号', steps: [1, 2] },
  redeem:  { name: () => '兑换额度', steps: [3] },
  install: { name: () => '安装 ' + short(), steps: [8] },
  config:  { name: () => '配置客户端', steps: [4, 5, 6, 7] },
};
let stepNode = {};
function renderNodes(mode, withInstall) {
  const order = mode === 'fixconfig' ? ['conn', 'install', 'config'] : ['conn', 'redeem', 'install', 'config'];
  stepNode = {};
  $('nodes').innerHTML = order.map(k => {
    NODES[k].steps.forEach(s => { stepNode[s] = k; });
    const dl = k === 'install' ? `<div class="dl" id="dl" hidden><div class="dl-row"><div class="ubar"><i id="dl-fill"></i></div><span id="dl-mb"></span></div><div class="hint" id="dl-hint"></div></div>` : '';
    return `<div class="node pending" id="nd-${k}"${k === 'install' && !withInstall ? ' hidden' : ''}>
      <div class="ic" id="ndi-${k}"></div>
      <div class="nm"><div class="nt"><span class="nn">${esc(NODES[k].name())}</span><span class="nd" id="ndd-${k}"></span></div>${dl}</div></div>`;
  }).join('');
}
function setNode(k, st, text) {
  const el = $('nd-' + k);
  if (!el) return;
  el.className = 'node ' + st;
  $('ndi-' + k).innerHTML = st === 'active' ? '<span class="spin"></span>' : st === 'done' ? '✓' : st === 'error' ? '✕' : '';
  if (text !== undefined) $('ndd-' + k).textContent = text;
}
function addDetail(text, kind) {
  const box = $('detail-list');
  const t = new Date().toTimeString().slice(0, 8);
  box.insertAdjacentHTML('beforeend', `<div class="${kind === 'bad' ? 'bad' : ''}"><span class="t">${t}</span>${esc(text)}</div>`);
  box.scrollTop = box.scrollHeight;
}
function toggleDetail() {
  const d = $('detail-list');
  d.hidden = !d.hidden;
  $('detail-tg').textContent = '查看详细过程 ' + (d.hidden ? '▾' : '▴');
}
function onStep(p) {
  if (p.st === 'active' || p.st === 'done') addDetail(fillAmount(p.detail), p.st === 'done' ? 'ok' : '');
  if (!RUN || RUN.mode === 'redeemagain') return;
  const k = stepNode[p.step];
  if (!k) return;
  if (k === 'install') $('nd-install').hidden = false;   // 后端检测到未安装：补出安装节点
  if (p.st === 'active') {
    if (k === 'install') { installPhase(p.detail); return; }
    setNode(k, 'active', fillAmount(p.detail));
    return;
  }
  if (p.st !== 'done') return;
  const steps = NODES[k].steps;
  if (p.step !== steps[steps.length - 1]) return;      // 节点里最后一个后端步骤完成才算节点完成
  const phone = RUN.phone || (ACCT && ACCT.username) || '';
  const text = {
    conn: '已登录 ' + mask(phone),
    redeem: amountOf(p.detail) !== null ? '到账 ' + fmtQuota(amountOf(p.detail)) : '兑换成功',
    install: short() + ' 已安装',
    config: '已写入 ' + short() + ' 配置',
  }[k];
  setNode(k, 'done', text);
  if (k === 'install') $('dl').hidden = true;
}
// 安装节点两段文案：下载时显示百分比、进度条和 MB；安装时显示"正在安装"
function installPhase(detail) {
  const downloading = /下载/.test(detail || '');
  setNode('install', 'active', downloading ? '正在下载 0%' : '正在安装，请稍候…');
  $('dl').hidden = false;
  $('dl-hint').textContent = downloading ? '首次使用需要下载安装，约 2~5 分钟' : '正在静默安装，大约需要 1 分钟';
  if (!downloading) { $('dl-fill').style.width = '100%'; $('dl-mb').textContent = ''; }
}
function onDownload(p) {
  if (!$('dl')) return;
  const pct = Math.max(0, Math.min(100, p.pct || 0));
  $('dl-fill').style.width = pct.toFixed(1) + '%';
  if (pct < 100) {
    $('ndd-install').textContent = '正在下载 ' + Math.floor(pct) + '%';
    $('dl-mb').textContent = p.label || '';
  }
}

/* ============ P5 出错面板 ============ */
// 四部分：标题、一句话原因、额度状态（后端 credited 给出）、主按钮 + 联系客服
const ERR = {
  limited:  { title: '操作太频繁', reason: () => '短时间内登录次数太多，服务器暂时限制了登录。这不是密码错误，等大约 10 分钟再试就好。', btn: '重试', act: 'retry' },
  net:      { title: '连不上服务器', reason: () => '工具连不上润物AI 服务器，可能是网络断了，或被公司网络 / 代理拦截。', btn: '重试', act: 'retry' },
  auth:     { title: '登录失败', reason: () => '密码不正确，或者你取消了输入。密码为手机号后 8 位；被客服重置过的，以客服告知的为准。', btn: '输入密码', act: 'retry' },
  exists:   { title: '这个手机号已注册', reason: () => '这个手机号以前注册过润物AI，需要输入它的密码才能继续。', btn: '输入密码', act: 'retry' },
  register: { title: '注册失败', reason: () => '服务器暂时拒绝了注册，稍后重试一般就好。', btn: '重试', act: 'retry' },
  code:     { title: '兑换码无效', reason: () => '服务器没有接受这个兑换码：可能不存在、已经用过或已过期。请核对商家发给你的兑换码；确认无误的话，联系客服核查。', btn: '重新输入兑换码', act: 'recode' },
  install:  { title: '客户端安装失败', reason: () => `自动下载或安装 ${short()} 没有成功，多半是网络不稳定。`, btn: '重试安装', act: 'fix' },
  av:       { title: '被杀毒软件拦截', reason: () => `安装 ${short()} 时被杀毒软件拦截了。在杀毒软件里恢复并信任后，点「重试安装」。`, btn: '查看解决办法', act: 'avhelp', btn2: '重试安装', act2: 'fix' },
  token:    { title: '生成密钥失败', reason: () => '服务器暂时繁忙，没能生成密钥。', btn: '重新配置', act: 'fix' },
  models:   { title: '获取模型失败', reason: () => '服务器暂时没有返回可用模型。', btn: '重新配置', act: 'fix' },
  config:   { title: '客户端配置失败', reason: () => `没能把配置写进 ${short()}。请先完全退出 ${short()}，再点重新配置。`, btn: '重新配置', act: 'fix' },
  cancel:   { title: '已取消', reason: () => `${short()} 正在运行，本次已停下。`, btn: '返回', act: 'home' },
};
function onError(p) {
  busy = false;
  ERRP = p;
  addDetail((p.title || '失败') + (p.message ? '：' + p.message : ''), 'bad');
  const def = ERR[p.kind] || { title: p.title || '出错了', reason: () => '执行没有完成。', btn: '返回', act: 'home' };
  const k = stepNode[p.step];
  if (RUN && RUN.mode !== 'redeemagain' && k) setNode(k, 'error', def.title);
  if (RUN && RUN.mode === 'redeemagain') resetRedeemBtn();
  // 已到账时，"重试 / 返回"都改成重新配置（不消耗兑换码），避免用户卡在半路
  let btn = def.btn, act = def.act;
  if (p.credited && (act === 'retry' || act === 'home')) { btn = '重新配置'; act = 'fix'; }
  $('er-title').textContent = def.title;
  $('er-reason').textContent = def.reason();
  $('er-quota').textContent = p.credited ? '额度已到账，不会丢。' : '你的账号和余额没有任何变化。';
  $('er-detail').textContent = p.message ? '详细原因：' + p.message : '';
  $('er-btn').textContent = btn;
  $('er-btn').onclick = () => errAct(act);
  $('er-btn2').hidden = !def.btn2;
  if (def.btn2) { $('er-btn2').textContent = def.btn2; $('er-btn2').onclick = () => errAct(def.act2); }
  $('er-home').hidden = act === 'home';
  $('er-extra').hidden = !((p.kind === 'install' || p.kind === 'av') && /^https?:\/\//i.test(p.copy || ''));
  openModal('m-error');
}
function errAct(act) {
  const r = RUN || { mode: 'new' };
  switch (act) {
    case 'retry': run(r.mode, r.code, r.phone); break;
    case 'fix': run('fixconfig', '', ''); break;
    case 'recode':
      closeModal('m-error');
      if (r.mode === 'redeemagain') { show('p2'); $('in-code2').value = ''; renderClientRow(); $('in-code2').focus(); }
      else { show('p1'); $('in-code').value = ''; setErr('code', true); $('in-code').focus(); }
      break;
    case 'avhelp': closeModal('m-error'); openHelp('faq-av'); break;
    default: errHome();
  }
}
function errHome() { closeModal('m-error'); ERRP = null; goHome(); }
function openDownload() { if (ERRP && ERRP.copy) B.OpenURL(ERRP.copy); }

/* ============ 完成 ============ */
async function onDone() {
  busy = false;
  try { RES = await B.GetResult(); } catch (e) { RES = null; }
  if (!RES) { goHome(); return; }
  if (RES.mode === 'redeemagain') {   // 复购：原地刷新余额，不跳页
    resetRedeemBtn();
    $('in-code2').value = '';
    if (ACCT) { ACCT.online = true; ACCT.balanceQuota = RES.balanceQuota; ACCT.usedQuota = RES.usedQuota; if (RES.sk) ACCT.sk = RES.sk; if (RES.models && RES.models.length) ACCT.models = RES.models; }
    renderP2();
    toast(RES.amountQuota > 0 ? '已到账 ' + fmtQuota(RES.amountQuota) : '兑换成功，余额已更新', 3000);
    if (['mismatch', 'missing', 'notinstalled'].includes(RES.check)) {
      $('up-txt').textContent = RES.check === 'notinstalled'
        ? `本机没有检测到 ${short()}，是否现在下载安装并配置？不会消耗兑换码。`
        : `${short()} 里的润物AI 配置和当前账号不一致，是否现在更新？不会消耗兑换码。`;
      setTimeout(() => openModal('m-update'), 600);
    }
    return;
  }
  renderP4(RES);
  show('p4');
  refreshHome();   // 后台刷新首页数据，「返回首页」时直接可用
}
function resetRedeemBtn() { $('btn-redeem').textContent = '兑换'; renderClientRow(); }
function doUpdate() { closeModal('m-update'); run('fixconfig', '', ''); }
function renderP4(r) {
  const fix = r.mode === 'fixconfig';
  $('p4-title').textContent = fix ? '配置已更新，可以用了' : '配置完成，可以用了';
  $('p4-money').innerHTML = fix
    ? `当前余额 <b>${esc(fmtQuota(r.balanceQuota))}</b>`
    : r.amountQuota > 0
      ? `本次到账 <b>${esc(fmtQuota(r.amountQuota))}</b> · 当前余额 <b>${esc(fmtQuota(r.balanceQuota))}</b>`
      : `兑换成功 · 当前余额 <b>${esc(fmtQuota(r.balanceQuota))}</b>`;
  $('p4-acct').textContent = `你的账号：${fmt344(r.username)} · 密码为手机号后 8 位`;
  $('btn-open4').textContent = '打开 ' + short();
  $('btn-open4').disabled = false;
  $('p4-adv').hidden = true;
  $('p4-adv-tg').textContent = '高级信息 ▾';
}

/* ============ 首页（P2 / P1） ============ */
async function refreshHome() {
  const [acct, cst, chk] = await Promise.all([
    B.GetSavedAccount().catch(() => null), B.GetClientStatus().catch(() => null), B.CheckConfig().catch(() => ''),
  ]);
  if (acct) ACCT = acct;
  if (cst) CST = cst;
  CFGCHK = chk || '';
}
async function goHome() {
  if (busy) { toast('任务执行中，请稍候'); return; }
  await refreshHome();
  if (ACCT && ACCT.authed) { renderP2(); show('p2'); }
  else { renderP1(); show('p1'); }
}

/* ============ 弹窗：客户端正在运行 ============ */
function onConfirm(p) {
  document.querySelectorAll('.rn-name').forEach(el => { el.textContent = p.name || short(); });
  $('rn-ask').hidden = false;
  $('rn-wait').hidden = true;
  openModal('m-running');
}
function runningAnswer(act) {
  B.ConfirmFlow(act);
  if (act === 'cancel') { closeModal('m-running'); return; }
  $('rn-ask').hidden = true;
  $('rn-wait').hidden = false;
  const name = $('m-running').querySelector('.rn-name').textContent;
  $('rn-wait-t').textContent = act === 'kill' ? `正在关闭 ${name}…` : `等待 ${name} 关闭…`;
}

/* ============ 弹窗：手动输入密码 ============ */
function onNeedPw(p) {
  $('pw-reason').textContent = p.reason || '自动登录失败，请输入账号密码';
  $('pw-phone').textContent = p.phone || '—';
  $('pw-input').value = '';
  $('pw-input').type = 'password';
  $('pw-eye').textContent = '显示';
  openModal('m-pw');
  setTimeout(() => $('pw-input').focus(), 60);
}
function togglePw() {
  const i = $('pw-input');
  i.type = i.type === 'password' ? 'text' : 'password';
  $('pw-eye').textContent = i.type === 'password' ? '显示' : '隐藏';
}
function answerPw(ok) {
  const v = ok ? $('pw-input').value.trim() : '';
  if (ok && !v) { $('pw-input').focus(); return; }
  closeModal('m-pw');
  B.PasswordAnswer(v);
}
$('pw-input').addEventListener('keydown', e => { if (e.key === 'Enter') answerPw(true); });
/* ============ 联系客服 ============ */
// 二维码地址走后台「客服二维码」条目（后端下载并缓存）；没有图片时显示客服话术
async function openSupport(autoCopy) {
  openModal('m-support');
  if (autoCopy) copyDiag();
  if (!SUPPORT || !SUPPORT.qr) {   // 上次没取到图片（如刚打开时断网）就再取一次
    $('sup-qr').className = 'qr-box';
    $('sup-qr').innerHTML = '<span class="spin"></span>';
    try { SUPPORT = await B.GetSupport(); } catch (e) { SUPPORT = { qr: '', text: '请通过拼多多订单页联系商家客服' }; }
  }
  if (SUPPORT.qr) {
    $('sup-qr').className = 'qr-box';
    $('sup-qr').innerHTML = `<img src="${SUPPORT.qr}" alt="客服微信二维码">`;
    $('sup-cap').textContent = '微信扫码添加客服';
  } else {
    $('sup-qr').className = 'qr-box text';
    $('sup-qr').textContent = SUPPORT.text || '请通过拼多多订单页联系商家客服';
    $('sup-cap').textContent = '';
  }
}
async function copyDiag() {
  let err = '';
  try { err = await B.CopyDiagnostics(); } catch (e) { err = '复制失败'; }
  toast(err || '诊断信息已复制，发给客服就能更快解决', 3000);
}

/* ============ 使用说明 ============ */
let helpFromErr = false;
function openHelp(anchor) {
  helpFromErr = !!(anchor && ERRP);
  openModal('m-help');
  $('help-body').scrollTop = 0;
  if (anchor && $(anchor)) {
    const el = $(anchor);
    setTimeout(() => { el.scrollIntoView({ block: 'center' }); el.classList.remove('flash'); void el.offsetWidth; el.classList.add('flash'); }, 50);
  }
}
function closeHelp() {
  closeModal('m-help');
  if (helpFromErr && ERRP && !busy) openModal('m-error');   // 从出错面板来的，看完回到出错面板
  helpFromErr = false;
}

/* ============ 客户端运行状态轮询（P2 卡片用） ============ */
let polling = false;
setInterval(async () => {
  if (polling || busy || launching || !ED.ok || !shown('p2')) return;
  polling = true;
  try {
    const r = !!(await B.IsClientRunning());
    if (CST && CST.running !== r) { CST.running = r; renderClientRow(); }
  } catch (e) { /* 忽略 */ }
  polling = false;
}, 3000);
/* ============ 事件订阅 ============ */
function bindEvents() {
  const R = window.runtime;
  R.EventsOn('flow:step', onStep);
  R.EventsOn('flow:dl', onDownload);
  R.EventsOn('flow:clientstate', p => { if (p && p.txt) addDetail(p.txt, ''); });
  R.EventsOn('flow:error', onError);
  R.EventsOn('flow:done', onDone);
  R.EventsOn('flow:confirm', onConfirm);
  R.EventsOn('flow:confirmwait', p => { $('rn-ask').hidden = true; $('rn-wait').hidden = false; $('rn-wait-t').textContent = p.msg || '等待关闭…'; });
  R.EventsOn('flow:confirmclose', () => closeModal('m-running'));
  R.EventsOn('flow:needpw', onNeedPw);
}

/* ============ 启动（P0，最长约 6 秒） ============ */
async function boot() {
  try { ED = await B.GetEdition(); } catch (e) { console.error('GetEdition', e); }
  applyNames();
  if (!ED.ok) { renderP6(); show('p6'); return; }   // 读不到配置文件：只显示「请先解压」
  bindEvents();
  const [info] = await Promise.all([B.GetAppInfo().catch(() => null), refreshHome()]);
  if (info) APP = info;
  if (ACCT && ACCT.authed) { renderP2(); show('p2'); }
  else { renderP1(); show('p1'); $('in-code').focus(); }
  B.GetSupport().then(s => { SUPPORT = s; }).catch(() => {});   // 预取客服二维码，点开即显示
}
boot().catch(e => { console.error('boot failed', e); renderP1(); show('p1'); });

/* ============ 暴露给 index.html 内联 onclick ============ */
Object.assign(window, {
  quitApp, closeModal, startNew, confirmPhone, redeem, clientAction, launchClient,
  toggleMore, switchPhone, openUsage, openSystem, openAdv, toggleAdv4, advCopy, saveDesktop,
  toggleDetail, errHome, openDownload, doUpdate, runningAnswer, togglePw, answerPw,
  openSupport, copyDiag, openHelp, closeHelp, goHome,
});

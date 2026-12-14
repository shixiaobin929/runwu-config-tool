// 只在配置工具页面（/index.html）里生效：替换 Wails 后端绑定，数据由舞台页通过 window.__S / window.__emit 驱动。
(() => {
  if (!/\/index\.html$/.test(location.pathname)) return;
  const p6 = /p6=1/.test(location.search);
  const S = {
    authed: false, installed: false, running: false,
    username: '13812345678', bal: 0, used: 0,
    result: null,
  };
  const cbs = {};
  window.__S = S;
  window.__emit = (name, payload) => (cbs[name] || []).forEach(f => f(payload));
  const on = (n, f) => { (cbs[n] = cbs[n] || []).push(f); return () => {}; };
  window.runtime = {
    EventsOn: on, EventsOnMultiple: on, EventsOff() {}, EventsEmit() {},
    ClipboardSetText: async () => true,
    WindowMinimise() {}, WindowToggleMaximise() {}, WindowIsMaximised: async () => false, Quit() {},
  };
  const acct = () => S.authed
    ? { authed: true, online: true, username: S.username, balanceQuota: S.bal, usedQuota: S.used, sk: 'sk-Xk9QmR2vT7bLp4sN8cWd3FhJ6gYz1aEu5oPi0rSt', models: ['deepseek-chat', 'deepseek-reasoner'], offline: '' }
    : { authed: false };
  window.go = { main: { App: {
    GetEdition: async () => p6
      ? { ok: false, clientId: 'dsh', clientName: 'DeepSeek Harness', clientShort: 'DSH', fileName: '润物AI配置.json', inArchive: true }
      : { ok: true, clientId: 'dsh', clientName: 'DeepSeek Harness', clientShort: 'DSH', fileName: '润物AI配置.json', inArchive: false },
    GetAppInfo: async () => ({ server: 'https://www.runwuai.com', apiBase: 'https://www.runwuai.com/v1',
      display: { quotaDisplayType: 'CUSTOM', customCurrencySymbol: 'TOKEN-', customCurrencyExchangeRate: 1000000, quotaPerUnit: 500000, usdExchangeRate: 1 } }),
    GetSavedAccount: async () => acct(),
    GetClientStatus: async () => ({ installed: S.installed, running: S.running }),
    CheckConfig: async () => (S.installed ? 'ok' : ''),
    IsClientRunning: async () => S.running,
    GetSupport: async () => ({ qr: '/stage/qr.png', text: '' }),
    StartFlow: async () => '',
    GetResult: async () => S.result,
    LaunchClient: async () => '',
    WaitClientWindow: () => new Promise(r => setTimeout(() => r(true), 1500)),
    OpenURL() {}, OpenUsage: async () => {}, OpenSystem: async () => {},
    Diagnostics: async () => '', CopyDiagnostics: async () => '',
    RequestPassword() {}, PasswordAnswer() {}, ConfirmFlow() {}, ConfirmRunning() {},
    SaveAccountToDesktop: async () => '',
  } } };
})();

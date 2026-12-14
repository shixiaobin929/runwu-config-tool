const fs = require('fs');
const L = require('./build.js');
const { P, bullet, num, H1, H2, H3, pageBreak, stepTitle, img, box, gap, table, FONT, GREEN, GREEN_D, TX, TX2 } = L;
const { Document, Packer, Paragraph, TextRun, AlignmentType, LevelFormat, Footer, Header, PageNumber, BorderStyle } = L;

const ONE = 320, PAIR = 600, WIN = 400, FAQ = 250, WEB = 470;
const body = [];
const add = (...xs) => xs.flat().forEach(x => body.push(x));

/* ================= 封面 ================= */
add(
  new Paragraph({ spacing: { before: 1600, after: 200 }, children: [new TextRun({ text: '润物AI 配置工具', bold: true, color: GREEN, size: 36, font: FONT })] }),
  new Paragraph({ spacing: { after: 240 }, children: [new TextRun({ text: '使用说明', bold: true, color: TX, size: 72, font: FONT })] }),
  new Paragraph({ spacing: { after: 600 }, border: { bottom: { style: BorderStyle.SINGLE, size: 12, color: GREEN, space: 12 } },
    children: [new TextRun({ text: '新用户首次配置 · 老用户充值 · 常用功能 · 常见问题', color: TX2, size: 26, font: FONT })] }),
  P('适用版本：DSH（DeepSeek Harness）版、WorkBuddy 版', { run: { size: 22 } }),
  P('两个版本的界面和操作完全相同，只是客户端名称不同。本说明的截图以 DSH 版为例，WorkBuddy 版把文中的「DSH」换成「WorkBuddy」即可。', { run: { size: 22, color: TX2 } }),
  gap(400),
  table([2600, 4700, 2338], [
    ['你的情况', '看哪里', '大约用时'],
    ['第一次使用', '一、开始前准备 → 二、新用户首次配置', '3～5 分钟'],
    ['已经配置过，要充值', '三、老用户：充值与日常使用', '不到 1 分钟'],
    ['查用量、看余额、找客服', '四、常用功能', '—'],
    ['遇到报错', '五、常见问题', '—'],
  ]),
  pageBreak(),
);

/* ================= 一、准备 ================= */
add(
  H1('一、开始前准备'),
  P('开始前，请准备好下面几样东西：'),
  table([2200, 7438], [
    ['准备什么', '说明'],
    ['兑换码', '拼多多下单后，商家发给你的一串字符，例如 7f3c9e21b4d84a6f9c0e5b2a1d7e8f40。直接复制粘贴，不用手动输入。'],
    ['手机号', '11 位国内手机号。它就是你的登录账号，换电脑时也用它登录。'],
    ['电脑', 'Windows 10 或 Windows 11，能正常上网。'],
    ['配置工具', '商家发的网盘链接里的压缩包，例如「润物AI配置工具-DSH版（请先解压）.zip」。'],
  ]),
  gap(),
  box('tip', '记住这条规则', ['**账号 = 手机号，密码 = 手机号后 8 位。**', '例如手机号 13812345678，密码就是 12345678。工具会自动登录，一般不用你输入密码，但登录网站查看用量时会用到。']),
);

/* ================= 二、新用户 ================= */
add(
  H1('二、新用户：首次配置'),
  P('整个过程只需要你操作四次：解压、打开、填写、确认。注册账号、兑换额度、安装客户端、写入配置都由工具自动完成。'),

  stepTitle(1, '解压压缩包'),
  num('在下载好的压缩包上点**鼠标右键**，选择「全部解压缩」。', 's1'),
  num('在弹出的窗口里点「提取」，解压好的文件夹会自动打开。', 's1'),
  img('x_unzip.png', PAIR, '右键压缩包 →「全部解压缩」→「提取」'),
  box('warn', '不要在压缩包里直接双击打开', [
    '如果没解压就双击里面的程序，工具会显示「请先解压再打开」，无法继续。关掉它，按上面的方法解压后再打开。',
    '用 360 压缩、好压等软件的，选「解压到当前文件夹」也可以。',
  ]),

  stepTitle(2, '打开配置工具'),
  num('在解压好的文件夹里，双击「润物AI-配置工具-DSH版.exe」。', 's2'),
  img('b_w03_folder.png', WIN, '解压后的文件夹里有 3 个文件，双击绿色图标的程序'),
  num('如果弹出蓝色窗口「Windows 已保护你的电脑」，先点「更多信息」，再点「仍要运行」。', 's2'),
  img('x_smart.png', PAIR, '先点「更多信息」，再点「仍要运行」'),
  box('tip', null, ['这是 Windows 对新软件的常规提示，不是病毒警告，可以放心运行。压缩包里的「打不开先看这张图.png」也画了这一步。']),

  stepTitle(3, '填写兑换码和手机号'),
  img('b_t01_p1.png', ONE, '首次使用页'),
  table([900, 8738], [
    ['标注', '操作'],
    ['1', '**兑换码**：粘贴商家发给你的兑换码。'],
    ['2', '**手机号**：输入 11 位手机号，以后用它登录。'],
    ['3', '点「开始配置」。'],
  ]),
  P('页面底部会显示本机有没有安装 DSH。没安装也没关系，工具会自动下载安装。', { run: { color: TX2, size: 20 }, spacing: { before: 120 } }),

  stepTitle(4, '核对手机号'),
  img('b_t02_phone.png', ONE, '确认手机号'),
  P('弹窗会显示完整的手机号和对应的密码（手机号后 8 位）。核对无误后点「确认，开始」；填错了点「返回修改」。'),

  stepTitle(5, '等待自动配置', '首次约 3～5 分钟'),
  img('b_t03_progress.png', ONE, '工具依次完成：连接账号 → 兑换额度 → 安装 DSH → 配置客户端'),
  P('这一步不需要任何操作，**请不要关闭窗口**。首次使用需要下载安装 DSH，进度条会显示下载进度；本机已经装好 DSH 的，不会出现「安装 DSH」这一行。'),
  P('如果 DSH 正在运行，工具会弹窗提示：'),
  img('b_t05_running.png', ONE, '客户端正在运行时的提示'),
  bullet('「帮我关闭并继续」：工具帮你关掉 DSH 后自动继续。有没保存的内容，请先保存。'),
  bullet('「我自己关闭」：你手动关闭 DSH，工具检测到关闭后自动继续，不用回来点按钮。'),
  bullet('「取消」：本次停止，兑换码不会被使用。'),

  stepTitle(6, '配置完成'),
  img('b_t04_done.png', ONE, '配置完成页'),
  P('看到「配置完成，可以用了」就一切就绪。页面会显示本次到账的额度和当前余额，点「打开 DSH」就可以开始使用。以后要充值，不用再走一遍上面的步骤，见下一章。'),
);

/* ================= 三、老用户 ================= */
add(
  pageBreak(),
  H1('三、老用户：充值与日常使用'),
  P('配置过一次之后，再打开工具会直接进入首页，显示你的账号和余额，不用再填手机号。'),
  img('b_o01_home.png', ONE, '老用户首页'),
  table([900, 8738], [
    ['标注', '内容'],
    ['1', '**账号和余额**：手机号（中间 4 位隐藏）、当前余额、已用额度。'],
    ['2', '**充值额度**：粘贴新的兑换码，点「兑换」。'],
    ['3', '**打开 DSH**：直接启动客户端。DSH 已经打开时，这里显示「已打开」。'],
  ]),

  H2('3.1 充值（再次兑换）'),
  num('打开配置工具，把新的兑换码粘贴到「充值额度」框里。', 's3'),
  num('点「兑换」，几秒钟就到账，余额会当场刷新。', 's3'),
  img('x_redeem.png', PAIR, '粘贴兑换码 →「兑换」→ 提示「已到账」'),
  P('充值时不用关闭 DSH，也不会改动客户端配置，正在进行的对话不受影响。'),

  H2('3.2 提示「客户端配置需要更新」'),
  img('b_o04_update.png', ONE, '配置需要更新'),
  P('兑换后，工具会顺便检查 DSH 里的润物AI 配置。如果发现配置缺失或和当前账号不一致（例如商家更新了推荐模型），会弹出这个提示。点「现在更新」即可，**不会再消耗兑换码**。'),

  H2('3.3 换电脑'),
  P('在新电脑上按「二、新用户首次配置」操作一遍，手机号填**原来的手机号**。工具会自动登录你原来的账号，原有余额保留，新兑换的额度会累加上去。'),
  box('warn', null, ['首次配置页需要填兑换码。如果换电脑时手上没有新的兑换码，请联系客服处理。']),

  H2('3.4 换一个手机号'),
  P('首页底部点「更多」→「换一个手机号」，会回到首次使用页，用新手机号重新配置。原手机号账号里的余额不会转移到新账号。'),
);

/* ================= 四、常用功能 ================= */
add(
  H1('四、常用功能'),
  img('b_o07_links.png', ONE, '窗口顶部：1 访问润物AI系统，2 遇到问题？联系客服'),

  H2('4.1 查看用量'),
  P('首页底部点「查看用量」，会在浏览器里打开润物AI 网站的使用日志。第一次打开需要登录：'),
  bullet('**用户名**：手机号'),
  bullet('**密码**：手机号后 8 位'),
  img('b_signin.png', 300, '网站登录页'),
  P('登录后可以看到每一次调用的时间、模型、Token 数和费用。'),
  img('b_logs.png', WEB, '使用日志'),

  H2('4.2 访问润物AI系统'),
  P('点窗口顶部的「访问润物AI系统」，会在浏览器里打开网站后台。常用的页面有：'),
  bullet('**钱包**：当前余额、总用量；页面下方「有兑换码吗？」也可以兑换额度。'),
  bullet('**API 密钥**：工具自动创建的密钥名为 runwu-auto，请不要删除或禁用，否则 DSH 会无法使用。'),
  bullet('**使用日志**：和「查看用量」是同一个页面。'),
  img('b_wallet.png', WEB, '钱包页面'),

  H2('4.3 高级信息'),
  P('首页底部点「更多」→「高级信息」，可以看到系统网址、用户名、API 地址、API 密钥和支持的模型，每一项都能单独复制。这些信息一般用不到，在其他软件里手动配置润物AI 时才需要。'),
  img('x_adv.png', PAIR, '「更多」→「高级信息」'),
  box('warn', null, ['API 密钥相当于你的账户凭证，不要发给别人或贴到公开的地方。']),

  H2('4.4 联系客服'),
  P('任何页面右上角都有「遇到问题？联系客服」，点开后用微信扫码添加客服。'),
  img('b_o08_support.png', ONE, '联系客服'),
  P('联系客服前，先点「复制诊断信息」，再把复制的内容粘贴发给客服。诊断信息包含工具版本、服务器连接状态、客户端安装情况和最近的错误记录，客服能更快找到原因。手机号会打码，不包含密码和完整密钥。'),
);

/* ================= 五、常见问题 ================= */
const qa = (q, ...a) => [H3(q), ...a.map(x => typeof x === 'string' ? P(x) : x)];
add(
  pageBreak(),
  H1('五、常见问题'),
  ...qa('打开工具显示「请先解压再打开」',
    img('b_f04_p6.png', FAQ, '请先解压页面'),
    '说明你是在压缩包里直接打开的，或者只拷走了程序文件。关闭窗口，在压缩包上右键「全部解压缩」，再打开解压出来的文件夹里的程序。'),
  ...qa('双击程序没反应，或被 360、火绒拦截',
    '刚下载完立即双击，可能被杀毒软件扫描时拦住，等一两秒再双击一次。如果被杀毒软件拦截，打开杀毒软件的隔离区或拦截记录，找到本工具，点「恢复」并「添加信任」。'),
  ...qa('提示「兑换码无效」',
    img('b_f01_code_err.png', FAQ, '兑换码无效'),
    '兑换码可能复制错了、已经用过或已过期。请重新复制商家发的兑换码再试；确认无误仍然失败，联系客服核查。出现这个提示时，你的账号和余额没有任何变化。'),
  ...qa('提示「这个手机号已注册」，要输入密码',
    img('b_f02_pw.png', FAQ, '输入密码'),
    '说明这个手机号以前注册过润物AI。输入密码（手机号后 8 位）后点「登录」。如果被客服重置过密码，以客服告知的为准；还是登录不上，联系客服。'),
  ...qa('中途失败了，额度会丢吗？',
    img('b_f03_install_err.png', FAQ, '出错提示会写明额度状态'),
    '不会。出错提示里会写明额度状态：「你的账号和余额没有任何变化」或「额度已到账，不会丢」。兑换成功之后的失败（例如安装失败、写入配置失败），按提示点「重试安装」或「重新配置」即可，**不会再消耗兑换码**。安装一直失败时，可以点「打开下载地址」手动下载安装 DSH，再回到工具点「重新配置」。'),
  ...qa('提示「连不上服务器」',
    '检查电脑能否正常上网。公司网络或开了代理、VPN 的，可能拦截了连接，换个网络或关闭代理后点「重试」。'),
  ...qa('提示「操作太频繁」',
    '短时间内登录次数太多，服务器暂时限制了登录。这不是密码错误，等大约 10 分钟再打开工具即可，不影响已经配置好的 DSH。'),
  ...qa('首页余额显示「—」',
    '暂时连不上服务器，所以查不到余额。DSH 照常可以用，网络恢复后重新打开工具就会显示。'),
  ...qa('提示「客户端配置失败」',
    '工具没能把配置写进 DSH，常见原因是 DSH 没有完全退出。请先完全退出 DSH，再点「重新配置」。'),
  ...qa('工具安全吗？',
    '工具只连接润物AI 服务器；写入客户端配置前会自动备份原配置；账号密码只保存在你自己的电脑上。'),
  gap(200),
  box('tip', '还是没解决？', ['点工具右上角「遇到问题？联系客服」，先「复制诊断信息」，再扫码添加客服，把诊断信息发过去。']),
);

/* ================= 文档 ================= */
const numCfg = ref => ({ reference: ref, levels: [{ level: 0, format: LevelFormat.DECIMAL, text: '%1.', alignment: AlignmentType.LEFT,
  style: { paragraph: { indent: { left: 420, hanging: 300 } }, run: { bold: true, color: GREEN_D } } }] });
const doc = new Document({
  creator: '润物AI', title: '润物AI 配置工具 使用说明',
  styles: {
    default: { document: { run: { font: FONT, size: 22, color: TX } } },
    paragraphStyles: [
      { id: 'Heading1', name: 'Heading 1', basedOn: 'Normal', next: 'Normal', quickFormat: true,
        run: { font: FONT, size: 36, bold: true, color: GREEN },
        paragraph: { spacing: { before: 240, after: 240 }, keepNext: true, outlineLevel: 0,
          border: { bottom: { style: BorderStyle.SINGLE, size: 8, color: 'CFE6D7', space: 6 } } } },
      { id: 'Heading2', name: 'Heading 2', basedOn: 'Normal', next: 'Normal', quickFormat: true,
        run: { font: FONT, size: 28, bold: true, color: TX }, paragraph: { spacing: { before: 360, after: 160 }, keepNext: true, outlineLevel: 1 } },
      { id: 'Heading3', name: 'Heading 3', basedOn: 'Normal', next: 'Normal', quickFormat: true,
        run: { font: FONT, size: 24, bold: true, color: GREEN_D }, paragraph: { spacing: { before: 280, after: 100 }, keepNext: true, outlineLevel: 2 } },
    ],
  },
  numbering: { config: [
    { reference: 'dot', levels: [{ level: 0, format: LevelFormat.BULLET, text: '●', alignment: AlignmentType.LEFT,
      style: { paragraph: { indent: { left: 420, hanging: 260 } }, run: { color: GREEN, size: 14 } } }] },
    numCfg('s1'), numCfg('s2'), numCfg('s3'),
  ] },
  sections: [{
    properties: { page: { size: { width: 11906, height: 16838 }, margin: { top: 1134, bottom: 1134, left: 1134, right: 1134 } }, titlePage: true },
    headers: { default: new Header({ children: [new Paragraph({ alignment: AlignmentType.RIGHT, children: [new TextRun({ text: '润物AI 配置工具 使用说明', color: '9AA5AF', size: 18, font: FONT })] })] }) },
    footers: { default: new Footer({ children: [new Paragraph({ alignment: AlignmentType.CENTER, children: [
      new TextRun({ text: '第 ', color: '9AA5AF', size: 18, font: FONT }), new TextRun({ children: [PageNumber.CURRENT], color: '9AA5AF', size: 18, font: FONT }),
      new TextRun({ text: ' 页', color: '9AA5AF', size: 18, font: FONT })] })] }) },
    children: body,
  }],
});
Packer.toBuffer(doc).then(b => { fs.writeFileSync(process.argv[2], b); console.log('ok', b.length); });

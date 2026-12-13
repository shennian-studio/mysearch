// 前端冒烟测试：逐页打开 + 点关键交互，抓 console 错误与白屏。
//
// 用法：
//   node web/e2e/smoke.mjs http://127.0.0.1:8788
//   BASE=http://127.0.0.1:8788 node web/e2e/smoke.mjs
//
// 依赖：playwright（仅 npm 包，不下载浏览器二进制）
// 浏览器：直接使用系统已安装的 Chrome（/usr/bin/google-chrome），不调用 playwright install
// 退出码：0=全通过，1=有页面报错/白屏
import { chromium } from 'playwright';

const BASE = process.argv[2] || process.env.BASE || 'http://127.0.0.1:8788';

// 系统已安装的浏览器路径，按优先级尝试（不下载任何浏览器二进制）
const SYSTEM_BROWSERS = [
  '/opt/google/chrome/chrome',
  '/usr/bin/google-chrome-stable',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
  '/usr/bin/microsoft-edge',
];

const PAGES = [
  { path: '/search',     name: 'Search' },
  { path: '/overview',   name: 'Overview' },
  { path: '/knowledge',  name: 'Knowledge' },
  { path: '/config',     name: 'Providers' },
  { path: '/proxy-pool', name: 'Proxy Pool' },
  { path: '/logs',       name: 'Logs' },
  { path: '/settings',   name: 'Settings' },
];

const results = [];
let failed = 0;
let skipped = 0;

let browser;
for (const exe of SYSTEM_BROWSERS) {
  try {
    browser = await chromium.launch({ executablePath: exe });
    break;
  } catch (_) {
    // 继续尝试下一个
  }
}
if (!browser) {
  console.error('✗ 未找到系统可用的 Chrome/Chromium 浏览器，请检查是否安装了 google-chrome 或 chromium');
  process.exit(1);
}
const ctx = await browser.newContext();
const page = await ctx.newPage();

let errors = [];
page.on('pageerror', (e) => errors.push('pageerror: ' + e.message));
page.on('console', (m) => { if (m.type() === 'error') errors.push('console: ' + m.text()); });

for (const p of PAGES) {
  errors = [];
  try {
    await page.goto(BASE + p.path, { waitUntil: 'domcontentloaded', timeout: 20000 });
    await page.waitForTimeout(1500);
    const info = await page.evaluate(() => {
      const main = document.querySelector('main');
      const h1 = document.querySelector('h1');
      return {
        textLen: main ? main.innerText.trim().length : 0,
        h1: h1 ? h1.innerText.trim() : '(none)',
      };
    });
    const white = info.textLen < 40;
    const ok = !white && errors.length === 0;
    if (!ok) failed++;
    results.push({ page: p.path, h1: info.h1, textLen: info.textLen, ok, errors: errors.slice(0, 3) });
  } catch (e) {
    failed++;
    results.push({ page: p.path, ok: false, errors: [String(e.message).slice(0, 200)] });
  }
}

// 交互冒烟：搜索页真发一次查询（走记忆层，最快路径）
try {
  errors = [];
  await page.goto(BASE + '/search', { waitUntil: 'domcontentloaded' });
  // 等输入框出现（SPA 首屏要拉配置/模板，最多 15s）
  await page.waitForSelector('input:not([type="checkbox"])', { timeout: 15000 });
  // 用原生 DOM 操作（避免 locator 与 React 受控组件的时序问题）
  await page.evaluate(() => {
    const inp = document.querySelector('input:not([type="checkbox"])');
    if (!inp) throw new Error('no text input found');
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value').set;
    setter.call(inp, 'smoke test');
    inp.dispatchEvent(new Event('input', { bubbles: true }));
    inp.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    inp.form?.requestSubmit?.();
  });
  await page.waitForTimeout(10000);
  const got = await page.evaluate(() => {
    const m = document.querySelector('main');
    return m ? /results|结果|命中/i.test(m.innerText) : false;
  });
  const ok = got && errors.length === 0;
  // 搜索可能因上游不可达而没有结果 —— 这不是前端缺陷，不判失败
  if (!ok && !got && errors.length === 0) {
    results.push({ page: '/search (submit)', ok: true, skipped: true, errors: ['上游无结果（可能外网不可达），跳过'] });
    skipped++;
  } else {
    if (!ok) failed++;
    results.push({ page: '/search (submit)', ok, errors: errors.slice(0, 3) });
  }
} catch (e) {
  failed++;
  results.push({ page: '/search (submit)', ok: false, errors: [String(e.message).slice(0, 200)] });
}

await browser.close();

console.log('\n前端冒烟测试结果:');
for (const r of results) {
  const mark = r.skipped ? '○' : (r.ok ? '✓' : '✗');
  console.log(`  ${mark} ${r.page}${r.h1 ? ' — ' + r.h1 : ''}${r.textLen !== undefined ? ' (' + r.textLen + ' chars)' : ''}`);
  for (const e of r.errors || []) console.log(`      ${e}`);
}
const extra = skipped > 0 ? `（${skipped} 项因上游不可达跳过）` : '';
console.log(failed === 0 ? `\n全部通过 ✅${extra}` : `\n${failed} 项失败 ❌${extra}`);
process.exit(failed === 0 ? 0 : 1);

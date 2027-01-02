// Tests the page in a real browser with made-up data: node frontend/test/ui.mjs [folder for screenshots]
// It needs only Node and Chrome or Chromium (or its path in CHROME). It talks to the browser by the DevTools protocol.
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { delimiter, join } from 'node:path'
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { stub } from './stub.mjs'
import { untranslated } from './texts.mjs'

const dist = fileURLToPath(new URL('../dist', import.meta.url)), shots = process.argv[2]
if (shots) mkdirSync(shots, { recursive: true })

// --- The browser
const names = ['google-chrome', 'google-chrome-stable', 'chromium', 'chromium-browser']
const chrome = process.env.CHROME || [...process.env.PATH.split(delimiter).flatMap(d => names.map(n => join(d, n))), '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'].find(existsSync)
if (!chrome) { console.error('Chrome or Chromium not found: give its path in CHROME'); process.exit(1) }
const TYPES = { html: 'text/html', css: 'text/css', js: 'text/javascript', png: 'image/png', svg: 'image/svg+xml' }
const server = createServer((req, res) => {
  const path = req.url === '/' ? '/index.html' : req.url
  try { res.setHeader('content-type', TYPES[path.split('.').pop()] || 'text/plain'); res.end(readFileSync(dist + path)) } catch { res.statusCode = 404; res.end() }
})
await new Promise(ok => server.listen(0, '127.0.0.1', ok))
const profile = mkdtempSync(join(tmpdir(), 'maestro-ui-'))
const browser = spawn(chrome, ['--headless=new', '--remote-debugging-pipe', `--user-data-dir=${profile}`, '--no-first-run', '--disable-gpu', ...(process.env.CI ? ['--no-sandbox'] : [])], { stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })
const waiting = new Map(), crashes = []
let lastId = 0, buffer = ''
browser.stdio[4].setEncoding('utf8').on('data', text => {
  const parts = (buffer + text).split('\0')
  buffer = parts.pop()
  for (const m of parts.map(p => JSON.parse(p))) {
    if (m.method === 'Runtime.exceptionThrown') crashes.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text)
    const call = waiting.get(m.id)
    waiting.delete(m.id)
    m.error ? call?.no(Error(m.error.message)) : call?.ok(m.result)
  }
})
const send = (method, params = {}, sessionId) => new Promise((ok, no) => {
  waiting.set(++lastId, { ok, no })
  browser.stdio[3].write(JSON.stringify({ id: lastId, method, params, sessionId }) + '\0')
})
const stuck = setTimeout(() => { console.error('timed out'); browser.kill('SIGKILL'); process.exit(1) }, 90000)

async function open(options = {}, width = 1100, height = 760) {
  const { browserContextId } = await send('Target.createBrowserContext')
  const { targetId } = await send('Target.createTarget', { url: 'about:blank', browserContextId })
  const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
  const cdp = (method, params) => send(method, params, sessionId)
  const page = {
    size: (width, height) => cdp('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false }),
    // Code of the page, as text or as a function without outside variables other than its arguments.
    async run(code, ...args) {
      const expression = typeof code === 'function' ? `(${code})(${args.map(a => JSON.stringify(a)).join()})` : code
      const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
      if (r.exceptionDetails) throw Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
      return r.result.value
    },
    async until(code) {
      for (const end = Date.now() + 5000; Date.now() < end; await new Promise(r => setTimeout(r, 20))) if (await page.run(code)) return
      throw Error('never happened: ' + code)
    },
    click: async selector => { await page.until(`(e => e && !e.disabled && e.checkVisibility({ visibilityProperty: true }))(document.querySelector(${JSON.stringify(selector)}))`); await page.run(s => document.querySelector(s).click(), selector) },
    async key(key) {
      const text = key === 'Enter' ? '\r' : undefined, windowsVirtualKeyCode = { Tab: 9, Enter: 13, Escape: 27, End: 35 }[key]
      await cdp('Input.dispatchKeyEvent', { type: 'keyDown', key, code: key, text, windowsVirtualKeyCode })
      await cdp('Input.dispatchKeyEvent', { type: 'keyUp', key, code: key, windowsVirtualKeyCode })
    },
    type: text => cdp('Input.insertText', { text }),
    calls: name => page.run(n => window.calls.filter(c => c[0] === n).map(c => c.slice(1)), name),
    async shot(name) { if (shots) writeFileSync(join(shots, name + '.png'), Buffer.from((await cdp('Page.captureScreenshot')).data, 'base64')) },
    close: () => send('Target.disposeBrowserContext', { browserContextId }),
  }
  await cdp('Runtime.enable'); await cdp('Page.enable')
  await cdp('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }, { name: 'prefers-color-scheme', value: 'dark' }] })
  await page.size(width, height)
  await cdp('Page.addScriptToEvaluateOnNewDocument', { source: `(${stub})(${JSON.stringify(options)})` })
  await cdp('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/` })
  await page.until(options.welcome ? `document.readyState === 'complete' && !document.querySelector('#welcome').hidden` : `document.readyState === 'complete' && document.querySelector('#log .assistant') && document.querySelector('#doclist button')`)
  return page
}

// --- What each test found
const failed = []
let tests = 0
const same = (what, got, want) => { if (JSON.stringify(got) !== JSON.stringify(want)) throw Error(`${what}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`) }
async function test(name, run) {
  tests++
  try { await run() } catch (e) { failed.push(`${name}: ${e.message}`) }
}

// --- Layout: nothing sticks out of the window, or is cut by a box that does not scroll
function measure() {
  const bad = [], W = innerWidth, H = innerHeight, page = document.documentElement
  if (Math.max(page.scrollWidth, document.body.scrollWidth) > W) bad.push(`the page scrolls to ${Math.max(page.scrollWidth, document.body.scrollWidth)}`)
  const top = document.querySelector('dialog[open]') || document.body
  const scrolls = e => { for (let p = e.parentElement; p; p = p.parentElement) if (p.matches('pre, table, #tabs, #settingsnav') && p.scrollWidth > p.clientWidth + 1) return true }
  for (const e of top.querySelectorAll('button, input, select, textarea, h1, h2, label, form, #hint, .box')) {
    const r = e.getBoundingClientRect()
    if (r.width && r.height && getComputedStyle(e).visibility !== 'hidden' && !scrolls(e) && (r.left < -1 || r.right > W + 1)) bad.push(`${e.tagName.toLowerCase()}#${e.id || e.textContent.slice(0, 20)} goes from ${Math.round(r.left)} to ${Math.round(r.right)}`)
  }
  for (const s of ['#log', '#doc', '#foot', '#side', '#request', '#check', '#commit', '#push', '#settingsbox', '#inboxlist', '#marketbox', '#marketlist', '#find', 'main > header', '.bar'])
    for (const e of document.querySelectorAll(s)) if (e.clientWidth && e.scrollWidth > e.clientWidth + 1) bad.push(`inside ${s}: ${e.scrollWidth} in ${e.clientWidth}`)
  const send = document.querySelector('#send').getBoundingClientRect()
  if (send.height && send.bottom > H + 1) bad.push(`the send button is at ${Math.round(send.bottom)}`)
  const log = document.querySelector('#log')
  if (log.clientHeight && log.clientHeight < 60) bad.push(`the conversation is only ${log.clientHeight} high`)
  return bad
}
const SIZES = [[320, 640], [390, 800], [480, 700], [598, 1392], [719, 700], [720, 700], [960, 600], [1100, 760], [1100, 420]]
const BUSY = { busy: true }
const SCREENS = {
  chat: [{}], busy: [BUSY], request: [{ request: 'question' }], permission: [{ request: 'tool' }], welcome: [{ welcome: true }],
  changes: [BUSY, 'openChanges()'], history: [{}, 'openHistory()'], commit: [{}, `openCommit('a').then(() => { $('commitview').querySelector('details').open = true })`], branch: [BUSY, `(openChanges(), $('branchhere').click())`], document: [{}, `openDoc('README.md')`], file: [{}, `openFile('main.go')`], tree: [{}, `openFile('main.go').then(() => { $('tree').open = true; openTreeMenu('main.go', 9999, 9999) })`], grep: [{}, `openGrep('x')`], sessions: [{}, `(document.body.classList.add('menu'), $('sessionmenu').showPopover())`], tabs: [{}, `openFile('main.go').then(() => openFile('src/um_nome_de_arquivo_bem_comprido_mesmo_para_caber.ts')).then(() => openFile('a.ts'))`], newfile: [{}, `askNew('src/', false)`], find: [{}, 'openFind()'],
  settings: [BUSY, 'openSettings()'], tasks: [BUSY, `(() => { const p = projectDir; window.reply.Projects = () => [{ dir: p, status: '', sid: 's1', count: 0, parent: '' }, { dir: '/home/x/b', status: '', sid: '', count: 0, parent: '' }, { dir: p + '-tarefas/cupom', status: 'running', sid: '', count: 0, parent: p }, { dir: p + '-tarefas/uma-tarefa-com-nome-bem-comprido-mesmo', status: 'waiting', sid: 's9', count: 1, parent: p }]; return refreshProjects() })()`], taskbar: [{}, `(() => { const p = projectDir; window.reply.Projects = () => [{ dir: '/h/loja', status: '', sid: '', count: 0, parent: '' }, { dir: p, status: '', sid: '', count: 0, parent: '/h/loja' }]; window.reply.JoinState = () => ({ into: 'uma-branch-de-nome-comprido', from: 'main', worked: true, branch: 'x', commits: 3, behind: 1 }); window.reply.JoinTask = () => ['pasta/um_arquivo_de_nome_bem_comprido.go', 'b.go']; window.reply.SuggestMessage = () => 'Aceita cupom'; return refreshProjects().then(refreshJoin) })()`], joined: [{}, `(() => { const p = projectDir; window.reply.Projects = () => [{ dir: '/h/loja', status: '', sid: '', count: 0, parent: '' }, { dir: p, status: '', sid: '', count: 0, parent: '/h/loja' }]; window.reply.JoinState = () => ({ into: 'uma-branch-de-nome-comprido', from: 'main', worked: true, branch: 'x', commits: 3, behind: 1 }); window.reply.JoinTask = () => ['pasta/um_arquivo_de_nome_bem_comprido.go', 'b.go']; window.reply.SuggestMessage = () => 'Aceita cupom'; return refreshProjects().then(refreshJoin).then(openChanges) })()`], finish: [{}, `(() => { const p = projectDir; window.reply.Projects = () => [{ dir: '/h/loja', status: '', sid: '', count: 0, parent: '' }, { dir: p, status: '', sid: '', count: 0, parent: '/h/loja' }]; window.reply.JoinState = () => ({ into: 'uma-branch-de-nome-comprido', from: 'main', worked: true, branch: 'x', commits: 3, behind: 1 }); window.reply.JoinTask = () => ['pasta/um_arquivo_de_nome_bem_comprido.go', 'b.go']; window.reply.SuggestMessage = () => 'Aceita cupom'; return refreshProjects().then(refreshJoin).then(() => joinGo.onclick()).then(() => { finishSure.checked = true; renderFinish(); return $('finishform').onsubmit(new Event('submit')) }) })()`],
  prepare: [{}, `(() => { const p = projectDir; window.reply.Projects = () => [{ dir: '/h/loja', status: '', sid: '', count: 0, parent: '' }, { dir: p, status: '', sid: '', count: 0, parent: '/h/loja' }]; window.reply.PrepareState = () => ({ status: 'failed', command: 'npm install --um-comando-bem-comprido', output: 'npm ERR! ' + 'x'.repeat(200), at: 5 }); return refreshProjects().then(refreshPrepare).then(() => { prepareBox.firstElementChild.open = true }) })()`],
  newtask: [{}, `refreshBranch().then(() => { files.push('.env'); $('newtask').click() })`],
  setsedit: [{}, `openSettings().then(() => showPane('editor'))`], looks: [{}, `openSettings().then(() => showPane('looks'))`], team: [BUSY, `openSettings().then(() => showPane('team'))`], auto: [{}, `openSettings().then(() => showPane('auto'))`], inbox: [{}, 'openInbox()'], prompts: [{}, 'openPrompts()'], market: [{}, 'openMarket()'], teambox: [{}, 'askTeam()'], installed: [{}, `openMarket().then(() => { $('markettabs').children[1].click() }).then(() => new Promise(r => setTimeout(r, 50)))`], updating: [{}, `openMarket().then(() => { $('markettabs').children[1].click() }).then(() => new Promise(r => setTimeout(r, 50))).then(() => { jobs.set('lazy@outrauser', { text: 'Atualizando lazy…', row: 'Atualizando…' }); drawMarket() })`], stores: [{}, `openMarket().then(() => $('markettabs').lastElementChild.click())`], palette: [{}, 'openPalette()'],
  english: [{ ...BUSY, storage: { lang: 'en' } }, 'openChanges()'], englishsettings: [{ storage: { lang: 'en' } }, 'openSettings()'], englishwelcome: [{ welcome: true, storage: { lang: 'en' } }],
  mac: [{ ...BUSY, mac: true }], right: [{ storage: { fileside: 'right' } }],
}
const layout = async ([name, [options, go]]) => {
  const page = await open(options)
  if (go) await page.run(`Promise.resolve(${go}).then(() => {})`)
  for (const [w, h] of SIZES) await test(`${name} at ${w}x${h}`, async () => {
    await page.size(w, h)
    await page.until(`innerWidth === ${w} && innerHeight === ${h}`)
    await page.run('new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)))')
    const check = async where => { await page.shot(`${name}${where}-${w}x${h}`); const bad = await page.run(measure); if (bad.length) throw Error(where + bad.join('; ')) }
    await check('')
    if (w < 720 && name === 'busy') { await page.click('#menu'); await check('-menu'); await page.key('Escape') }
  })
  await page.close()
}

// --- Actions: what the page asks of the app
const ACTIONS = {
  async 'every text has a translation'() { same('missing or with other values', untranslated(), []) },
  async 'skills are found, installed, updated and removed'() {
    const page = await open(), names = () => page.run(`[...$('marketlist').querySelectorAll('b')].map(b => b.textContent)`), said = () => page.run(`$('marketcount').textContent`)
    await page.click('#marketopen'); await page.until(`$('marketlist').children.length === 25`)
    same('pages', await page.run(`[$('marketcount').textContent, $('marketpages').querySelector('span').textContent, $('marketprev').disabled]`), ['63 itens', 'Página 1 de 3', true])
    await page.click('#marketnext'); await page.click('#marketnext'); same('the last page', [(await names()).length, await page.run(`$('marketnext').disabled`)], [13, true])
    await page.run(`$('markettext').value = 'LAZY'; $('markettext').oninput()`); same('by name first, back on the first page', await names(), ['lazy', 'p40'])
    await page.run(`$('marketskills').click()`); same('only skills', await names(), ['p40'])
    await page.run(`$('marketskills').click(); $('marketstore').value = 'outra'; $('marketstore').onchange()`); same('one store', await names(), ['lazy'])
    await page.run(`$('marketstore').value = ''; $('markettext').value = 'p40'; $('markettext').oninput()`)
    await page.click('#marketlist button'); same('asks first', [await page.calls('InstallPlugin'), await page.run(`$('discardtext').textContent.includes('anthropics/claude-plugins-official')`)], [[], true])
    await page.click('#discardyes'); await page.until(`!jobs.size && $('marketcount').textContent.startsWith('p40 instalado')`); same('installed', await page.calls('InstallPlugin'), [['p40@claude-plugins-official']])
    await page.run(`$('markettext').value = ''; window.reply.UpdatePlugin = () => '2.0.0'`)
    await page.click('#markettabs [data-tab=installed]'); await page.until(`!jobs.size`); same('looks for new versions once', [await names(), (await page.calls('CheckUpdates')).length], [['lazy', 'novo', 'mudo'], 1])
    same('the versions', await page.run(`[...$('marketlist').children].map(li => [li.querySelector('small').textContent.split(' · ').at(-1), li.querySelectorAll('button').length])`), [['versão 1.0.0 → 2.0.0', 2], ['versão 3.1.0, a mais nova', 1], ['versão 0.1.0-60f1a033fb09, a loja não informa a nova', 2]])
    await page.click('#marketupdate'); await page.until(`!jobs.size`); same('updated', [await page.calls('UpdatePlugin'), await said()], [[['lazy@outra', 'user']], 'lazy atualizado para 2.0.0. Vale a partir da próxima mensagem com o PM parado.'])
    await page.run(`market.plugins.find(p => p.name === 'lazy').latest = '1.0.0'; drawMarket()`); same('nothing to update', await page.run(`$('marketupdate').textContent`), 'Procurar atualizações')
    await page.run(`window.reply.RemovePlugin = () => { throw 'não deu' }`)
    await page.click('#marketlist .quiet'); await page.click('#discardyes'); await page.until(`!$('marketfault').hidden && !jobs.size`); same('a failure shows', await page.run(`$('marketfault').textContent`), 'lazy: não deu')
    await page.click('#markettabs [data-tab=stores]'); same('the official store stays', await page.run(`$('marketlist').querySelectorAll('button').length`), 1)
    await page.click('#marketlist button'); same('tells what goes with it', await page.run(`$('discardtext').textContent`), 'O que veio dela também é desinstalado: lazy, novo, mudo.')
    await page.click('#discardyes'); await page.until(`!jobs.size && $('marketcount').textContent === 'outra removida.'`); same('removed', await page.calls('RemoveStore'), [['outra']])
    await page.run(`$('storesource').value = ' a/b '`); await page.click('#storeadd'); await page.until(`$('storesource').value === ''`); same('added', await page.calls('AddStore'), [['a/b']])
    await page.close()
  },
  async 'several skills change at once'() {
    const page = await open(), rows = () => page.run(`[...$('marketlist').children].slice(0, 3).map(li => li.querySelector('.doing .spin') ? li.querySelector('.doing').textContent : li.querySelectorAll('button:enabled').length)`)
    const top = () => page.run(`[$('marketspin').hidden, $('marketcount').textContent]`)
    await page.run(`window.ends = {}; window.held = id => new Promise((ok, no) => { ends[id] = [ok, no] })
      const change = changeMarket; changeMarket = (key, job, go) => change(key, job, async () => { const text = await go(); if (key !== 'load') await held(key); return text })
      openMarket()`)
    await page.until(`!jobs.size && $('marketlist').children.length`)
    await page.run(`$('markettext').value = 'p1'; $('markettext').oninput()`)
    await page.click('#marketlist li:nth-child(1) button'); await page.click('#discardyes'); await page.until(`ends['p1@claude-plugins-official']`)
    same('one', [await rows(), await top()], [['Instalando…', 1, 1], [false, 'Instalando p1…']])
    await page.click('#marketlist li:nth-child(2) button'); await page.click('#discardyes'); await page.until(`ends['p10@claude-plugins-official']`)
    same('two', [await rows(), await top()], [['Instalando…', 'Instalando…', 1], [false, '2 em andamento…']])
    await page.click('#markettabs [data-tab=stores]'); same('no store leaves meanwhile', await page.run(`$('marketlist').querySelector('button').disabled`), true); await page.click('#markettabs [data-tab=catalog]')
    await page.run(`$('marketlist').children[2].querySelector('button').focus(); ends['p1@claude-plugins-official'][0]()`); await page.until(`jobs.size === 1`)
    same('the other goes on, and the focus stays', [await rows(), await page.run(`document.activeElement.ariaLabel`)], [[1, 'Instalando…', 1], 'Instalar p11'])
    await page.run(`ends['p10@claude-plugins-official'][1]('sem rede')`); await page.until(`!jobs.size`)
    same('both are told', [await top(), await page.run(`$('marketfault').textContent`)], [[true, 'p1 instalado. Vale a partir da próxima mensagem com o PM parado.'], 'p10: sem rede'])
    await page.close()
  },
  async 'a team is built for a goal'() {
    const page = await open(), sent = async () => (await page.calls('Send')).map(c => c.find(x => typeof x === 'string' && x.length > 200))
    await page.run(`openPalette()`); same('by name', await page.run(`$('palettelist').textContent.includes('Montar uma equipe')`), true); await page.key('Escape')
    await page.run('askTeam()'); await page.click('#teamideas button'); same('an example', (await page.run(`$('teamgoal').value`)).startsWith('Fazer o lançamento'), true)
    await page.run(`$('teamgoal').value = ' Lançar o \${app} '`); await page.click('#teamform .primary'); await page.until(`window.calls.some(c => c[0] === 'Send')`)
    const [text] = await sent(); same('the goal goes', [text.includes('\n\nLançar o ${app}\n\n'), text.includes('--scope local'), await page.run(`$('teambox').open`)], [true, true, false])
    await page.until(`$('teamgoal').value === ''`)
    await page.run(`window.calls.length = 0; askTeam()`); await page.click('#teamform .primary'); await page.until(`window.calls.some(c => c[0] === 'Send')`)
    same('without one, for the project', (await sent())[0].startsWith('Analise este projeto'), true)
    await page.close()
  },
  async 'the language is chosen in the settings'() {
    const page = await open()
    await page.run(`$('text').value = 'por enviar'; unsent.set('/b', { text: 'de outro', attached: [] }); window.before = true; openSettings()`)
    const choose = () => page.run(() => { const s = document.getElementById('lang'); s.value = 'en'; s.onchange({ target: s }) })
    await page.run('risk = true'); await choose(); same('an .env is not lost', await page.run(`[$('lang').value, $('settingserror').hidden, localStorage.getItem('lang')]`), ['pt-BR', false, 'pt-BR'])
    await page.run('risk = false'); await choose(); await page.until(`!window.before && document.readyState === 'complete' && document.querySelector('#log .assistant')`)
    same('in English', await page.run(`[document.documentElement.lang, $('send').textContent.trim(), $('settings').ariaLabel, $('text').placeholder, tr\`há \${3} min\`]`), ['en', 'Send', 'Settings', 'Message Claude', '3 min ago'])
    await page.run('openChanges()'); same('a file in the root', await page.run(`[...$('doc').querySelectorAll('.file summary > span:first-of-type')].at(-1).textContent`), 'main.go')
    same('told to the app', await page.calls('SetLanguage'), [['en']])
    same('what was not sent stays', await page.run(`[$('text').value, unsent.get('/b').text]`), ['por enviar', 'de outro'])
    await page.close()
  },
  async 'the sidebar opens over a narrow window'() {
    const page = await open({}, 598, 800), now = () => page.run(`[document.body.classList.contains('menu'), document.activeElement.id, $('main').inert, getComputedStyle($('side')).visibility]`)
    await page.click('#menu'); same('open', await now(), [true, 'project', true, 'visible'])
    await page.key('Escape'); same('Esc', await now(), [false, 'menu', false, 'hidden'])
    await page.click('#menu'); await page.click('#shade'); same('outside', (await now())[0], false)
    await page.click('#menu'); await page.click('#doclist button'); await page.until(`$('title').textContent === 'README.md'`); same('choice', (await now())[0], false)
    await page.click('#menu'); await page.size(1100, 760); await page.until(`!$('main').inert`); same('wide', (await now())[3], 'visible')
    await page.close()
  },
  async 'a message is sent, and kept if that fails'() {
    const page = await open()
    await page.run(`$('text').focus()`); await page.type('oi'); await page.key('Enter')
    await page.until(`!$('text').value`)
    same('sent', await page.calls('Send'), [['s1', 'oi']])
    await page.run(() => { window.reply.Send = () => { throw 'caiu' } })
    await page.type('de novo'); await page.key('Enter')
    await page.until(`$('error').textContent === 'caiu' && !$('error').hidden`)
    same('kept', await page.run(`$('text').value`), 'de novo')
    await page.close()
  },
  async 'a permission shows the whole command'() {
    for (const [button, allow] of [['button.primary', true], ['button[type=button]', false]]) {
      const page = await open({ request: 'tool' })
      await page.click(`#request ${button}`); await page.until(`window.calls.some(c => c[0] === 'Answer')`)
      same('answer', await page.calls('Answer'), [['s1', 'r1', allow, {}]])
      same('command', await page.run(`$('request').querySelector('pre').textContent.endsWith('--fim')`), true)
      await page.close()
    }
  },
  async 'questions are answered step by step'() {
    const page = await open({ request: 'question' })
    same('nothing chosen', await page.run(`$('request').querySelector('.primary').disabled`), true)
    await page.click('#request input'); await page.click('#request .primary')
    await page.click('#request input'); await page.click('#request .primary')
    await page.click('#request .primary'); await page.until(`window.calls.some(c => c[0] === 'Answer')`)
    same('answers', (await page.calls('Answer'))[0].slice(2), [true, { 'Qual caminho seguir para a responsividade?': 'Gaveta', 'Outra?': 'Sim' }])
    await page.close()
  },
  async 'permissions are chosen in the settings'() {
    const page = await open()
    await page.click('#settings'); await page.until(`$('settingsbox').open`)
    const choose = value => page.run(v => { const s = document.getElementById('permission'); s.value = v; s.onchange({ target: s }) }, value)
    await choose('default'); await page.until(`window.calls.some(c => c[0] === 'SaveSettings')`)
    same('saved', (await page.calls('SaveSettings'))[0][0], { model: '', autoResume: false, permission: 'default' })
    await page.run(() => { window.reply.SaveSettings = () => { throw 'não deu' }; window.reply.Settings = () => ({ model: '', permission: 'default' }) })
    await page.run('openSettings()'); await choose('acceptEdits')
    await page.until(`!$('settingserror').hidden`)
    same('still the old one', await page.run(`$('permission').value`), 'default')
    await page.close()
  },
  async 'tasks run beside the project'() {
    const page = await open()
    await page.run(() => {
      const p = projectDir, list = [{ dir: p, status: '', sid: '', count: 0, parent: '' }, { dir: '/home/x/b', status: '', sid: '', count: 0, parent: '' }]
      window.reply.Projects = () => list
      window.reply.NewTask = (dir, name) => { if (name === 'ruim') throw 'a branch já existe'; list.push({ dir: '/t/' + name, status: 'running', sid: '', count: 0, parent: p }); return '/t/' + name }
      window.reply.EndTask = () => { if (window.busy) throw 'há alguém trabalhando'; list.pop(); return p }
      window.reply.Prompts = () => [{ name: 'daqui', text: 'x', project: p }]
      window.p = p; localStorage.setItem('format:' + p, '1')
      return Promise.all([refreshProjects(), refreshBranch(), refreshChanges()]).then(() => { files.push('.env', '.env.example') })
    })
    same('none yet', await page.run(`$('tasks').hidden && !$('newtask').hidden`), true)
    await page.click('#project'); await page.shot('projects'); await page.click('#project'); await page.click('#newtask'); same('what stays', await page.run(`[$('taskfrom').textContent.includes('2 arquivos não commitados'), $('taskenv').checked, $('taskenvrow').textContent.trim()]`), [true, false, 'Copiar o arquivo .env para lá'])
    await page.click('#taskyes'); same('needs a request', (await page.calls('NewTask')).length, 0)
    await page.run(`$('taskmore').open = true; $('taskname').focus()`); await page.type('ruim'); await page.key('Enter'); await page.until(`!$('taskfault').hidden`)
    await page.run(`$('taskname').select()`); await page.type('meu cupom'); await page.click('#taskenv'); await page.run(`$('taskname').focus()`); await page.key('Enter')
    await page.until(`projectDir === '/t/meu-cupom' && !$('tasks').hidden && $('project').textContent.includes('›')`)
    same('asked', (await page.calls('NewTask')).at(-1).slice(1), ['meu-cupom', true])
    same('listed', await page.run(`[...$('tasks').children].map(x => x.querySelector('span').textContent + (x.querySelector('[aria-current]') ? '*' : ''))`), [await page.run(`base(p)`), 'meu-cupom*'])
    await page.until(`promptsHere().length === 1`); same('of the project too', await page.run(`formats()`), true)
    await page.run(`window.reply.NameTask = () => 'cupom'; $('newtask').click(); $('tasktext').focus()`); await page.type('Aceitar cupom'); await page.click('#taskyes')
    await page.until(`projectDir === '/t/cupom' && window.calls.some(c => c[0] === 'Send')`)
    same('named and started', [(await page.calls('NewTask')).at(-1)[1], (await page.calls('Send')).at(-1)[1], await page.run(`sid === window.calls.filter(c => c[0] === 'Send').at(-1)[1]`)], ['cupom', 'Aceitar cupom', true])
    await page.run(`window.reply.EndTask = () => { if (window.busy) throw 'há alguém trabalhando'; window.reply.Projects = () => [{ dir: p, status: '', sid: '', count: 0, parent: '' }]; return p }`)
    await page.run(`window.busy = true`); await page.click('#tasks [title^=Encerrar]'); await page.click('#discardyes'); await page.until(`!$('discardfault').hidden && !$('discardyes').disabled`)
    await page.run(`window.busy = false`); await page.click('#discardyes'); await page.until(`projectDir === p && $('tasks').hidden && !$('discard').open`)
    await page.close()
  },
  async 'a task is made ready and joined'() {
    const page = await open()
    await page.run(() => {
      const p = projectDir; window.p = p
      window.join = { into: 'main', branch: 'x', commits: 2, behind: 0 }; window.ready = { status: 'running', command: 'npm install', output: '', at: 1 }
      window.reply.Projects = () => [{ dir: '/h/loja', status: '', sid: '', count: 0, parent: '' }, { dir: p, status: '', sid: '', count: 0, parent: '/h/loja' }]
      window.reply.JoinState = () => window.join; window.reply.PrepareState = () => window.ready; window.reply.PrepareCommand = () => 'npm install'
      window.reply.JoinTask = () => { if (window.clash) return ['a.go']; window.join = { ...window.join, commits: 0, behind: 1, worked: true }; return null }
      return refreshProjects().then(refreshJoin).then(refreshPrepare)
    })
    same('at work', await page.run(`[prepareBox.hidden, $('preparego').textContent, $('prepareask').hidden]`), [false, 'Parar', true])
    await page.run(`window.ready = { ...window.ready, status: 'failed', output: 'sem rede' }`); await page.until(`!$('prepareask').hidden`)
    await page.click('#preparego'); same('again', (await page.calls('Prepare')).length, 1)
    await page.click('#prepareask'); await page.until(`prepareBox.hidden`); same('asked', (await page.calls('Send')).at(-1)[1].includes('sem rede'), true)
    const bar = () => page.run(`[joinText.textContent, joinSee.hidden, joinGo.hidden, joinEnd.hidden]`), n = await page.run(`changes.length`)
    same('only here', await bar(), [`${n} arquivos mudados e 2 commits, só nesta tarefa. Ainda não estão em main.`, false, false, true])
    await page.run(`state.busy = true; renderJoin()`); same('busy', (await bar()).slice(1), [true, true, true]); await page.run(`state.busy = false; renderJoin()`)
    await page.run(() => { window.clash = true; window.reply.SuggestMessage = () => 'Aceita cupom'; window.reply.Commit = () => { window.reply.Changes = () => []; window.join = { ...window.join, commits: 3, worked: true } }; window.join.from = 'dev'; return refreshJoin() })
    await page.click('#joingo'); await page.until(`finishMsg.value === 'Aceita cupom'`)
    same('to another branch only if sure', await page.run(`[finishYes.disabled, $('finishother').textContent.includes('saiu de dev')]`), [true, true])
    await page.shot('finish'); await page.click('#finishsure'); await page.click('#finishyes'); await page.until(`!finishAsk.hidden && !finishing.step`)
    same('conflict', [await page.run(`[finishFault.textContent.includes('a.go'), finishFault.textContent.startsWith('O commit foi feito'), finishYes.hidden, $('finishwork').hidden]`), (await page.calls('Commit')).at(-1)[2], (await page.calls('JoinTask')).at(-1)[1].commits], [[true, true, true, true], 'Aceita cupom', 3])
    await page.click('#finishask'); await page.until(`window.calls.filter(c => c[0] === 'Send').length === 2`); same('to the PM', [(await page.calls('Send')).at(-1)[1].includes('"main"'), await page.run(`$('finish').open`)], [true, false])
    await page.run(`window.clash = false; window.join.from = 'main'; refreshJoin()`); await page.click('#joingo'); await page.click('#finishyes'); await page.until(`!$('finish').open && !joinEnd.hidden`)
    same('joined', [await bar(), (await page.calls('Commit')).length], [['O trabalho já está em main.', true, true, false], 1])
    await page.run(`window.join = { ...window.join, into: 'outra', commits: 1, inFrom: true }; refreshJoin()`)
    same('in the other one', await page.run(`[joinText.textContent, joinGo.textContent, joinEnd.hidden]`), ['O trabalho já está em main. O projeto está em outra, que ainda não tem.', 'Juntar também em outra…', false])
    await page.run(`openSettings().then(() => showPane('auto'))`); await page.run(`$('setpreparecommand').select()`); await page.type('make deps'); await page.key('Enter')
    await page.until(`$('setpreparesaved').textContent.includes('salvo')`); same('of the project', (await page.calls('SetPrepare')).at(-1), ['/h/loja', 'make deps'])
    await page.close()
  },
  async 'a file is opened by its name'() {
    const page = await open()
    await page.run(() => { window.reply.Files = () => ['auth/run/main.go', 'cmd/prerun.go', 'internal/run.go', 'internal/run_test.go', 'web/Ação.ts']; window.reply.EditFile = () => 'x\n'; window.reply.ReadFile = () => ({ updated: 5, lines: [] }); return refreshFiles() })
    await page.run(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', ctrlKey: true, metaKey: false, bubbles: true }))`)
    await page.until(`$('palette').open`)
    const names = () => page.run(`[...$('palettelist').children].map(x => x.querySelector('small').textContent + '/' + x.querySelector('b').textContent)`)
    await page.type('run'); same('only the name', await names(), ['internal/run.go', 'internal/run_test.go', 'cmd/prerun.go'])
    await page.shot('byname')
    await page.run(`$('palettetext').select()`); await page.type('auth/ main'); same('with the folder', await names(), ['auth/run/main.go'])
    await page.run(`$('palettetext').select()`); await page.type('acao'); await page.key('Enter'); await page.until(`doc === 'web/Ação.ts' && !$('palette').open`)
    await page.run(`openPalette()`); same('the other one is as before', await page.run(`$('palettelist').textContent.includes('Prompts salvos')`), true)
    await page.close()
  },
  async 'the settings are in sections'() {
    const page = await open()
    const seen = () => page.run(`[...document.querySelectorAll('#settingspanes section')].filter(s => s.offsetHeight).map(s => s.id)`)
    await page.click('#settings'); await page.until(`$('settingsbox').open`); same('first', await seen(), ['pane-general'])
    const size = await page.run(`$('settingsbox').offsetHeight`)
    await page.click('#settingsnav [data-pane=auto]'); same('one at a time', await seen(), ['pane-auto'])
    same('same size', await page.run(`$('settingsbox').offsetHeight`), size)
    same('the command of now', await page.run(`$('setcheckcommand').value`), 'go test ./...')
    await page.run(`$('setcheckcommand').select()`); await page.type('make test'); await page.key('Enter')
    await page.until(`$('setchecksaved').textContent.includes('salvo')`)
    same('saved', [(await page.calls('SetCheck'))[0][1], await page.run(`$('settingsbox').open`)], ['make test', true])
    await page.click('#settingsnav [data-pane=editor]'); await page.click('#setformat'); same('format', await page.run('formats()'), true)
    await page.click('#setwrap'); same('wrap', await page.run('wraps()'), true)
    await page.click('#settingsnav [data-pane=team]'); same('no team', await page.run(`$('propose').offsetHeight > 0`), true)
    await page.click('#settingsclose'); await page.click('#settings'); await page.until(`$('settingsbox').open`); same('the last one', await seen(), ['pane-team'])
    await page.close()
  },
  async 'commits are sent, then a pull request'() {
    const page = await open({ clean: true })
    await page.until(`$('changes').lastElementChild.textContent === '2 para enviar'`)
    await page.click('#changes')
    same('button', await page.run(`$('pushgo').textContent`), 'Enviar para origin/feat/x')
    same('commits', await page.run(`$('pushlist').textContent`), 'Enviar: Muda aEnviar: Muda b')
    same('request', await page.run(`$('pushrequest').hidden`), true)
    await page.run(() => { window.reply.Push = () => { throw 'recusado' } })
    await page.click('#pushgo'); await page.until(`!$('pushfault').hidden && !$('pushgo').disabled`)
    await page.run(() => { delete window.reply.Push; window.sent = remoteWork; window.reply.Branch = () => ({ ...window.sent, ahead: 0, commits: [], request: 'https://github.com/o/r/compare/feat/x' }) })
    await page.click('#pushgo'); await page.until(`!$('pushrequest').hidden`)
    same('fault', await page.run(`$('pushfault').hidden`), true)
    same('sent as shown', (await page.calls('Push'))[1].map(x => x.head || x), ['/home/x/projeto-com-nome-bem-comprido', 'abc'])
    await page.click('#pushrequest')
    same('page', await page.calls('BrowserOpenURL'), [['https://github.com/o/r/compare/feat/x']])
    await page.close()
  },
  async 'commits are received, or joined by Claude'() {
    const page = await open({ clean: true })
    await page.run(() => { window.reply.Branch = () => ({ name: 'main', remote: 'origin', head: 'abc', there: 'def', ahead: 0, behind: 3, commits: [], incoming: ['Um', 'Dois'], new: false, request: '' }); return refreshBranch() })
    same('sidebar', await page.run(`$('changes').lastElementChild.textContent`), '3 para receber')
    same('asked the remote', (await page.calls('Fetch')).length, 1)
    await page.click('#changes')
    same('buttons', await page.run(`[$('pullgo').textContent, $('pullask').hidden, $('pushgo').hidden]`), ['Receber de origin/main', true, true])
    same('commits', await page.run(`[...$('pushlist').children].map(x => x.textContent)`), ['Receber: Um', 'Receber: Dois', 'e mais 1 para receber'])
    await page.run(() => { window.reply.Pull = () => { throw 'alguém trabalhando' } })
    await page.click('#pullgo'); await page.until(`$('pushfault').textContent === 'alguém trabalhando' && !$('pullgo').disabled`)
    same('received as shown', (await page.calls('Pull'))[0][1].there, 'def')
    await page.run(() => { window.reply.Fetch = () => { throw 'sem rede' } })
    await page.click('#fetchgo'); await page.until(`$('pushfault').textContent === 'sem rede' && $('pushtext').textContent.includes('não consegui consultar origin')`)
    await page.run(() => { const b = window.reply.Branch(); window.reply.Branch = () => ({ ...b, ahead: 1, commits: ['Meu'] }); return refreshBranch() })
    same('both sides', await page.run(`[$('pullgo').hidden, $('pushgo').hidden]`), [true, true])
    await page.click('#pullask'); await page.until(`window.calls.some(c => c[0] === 'Send')`)
    same('request', (await page.calls('Send'))[0][1].includes('não faça push'), true)
    await page.close()
  },
  async 'a branch is created or chosen'() {
    const page = await open({ clean: true })
    await page.run(() => { window.at = { name: 'main', remote: 'origin', head: 'abc', there: 'abc', ahead: 0, behind: 0, commits: [], incoming: [], new: false, request: '' }; window.reply.Branch = () => window.at; return refreshBranch() })
    same('always there', await page.run(`[$('changes').hidden, $('changes').lastElementChild.textContent]`), [false, 'em dia'])
    await page.run(() => { window.reply.SwitchBranch = (dir, name) => { window.at = { ...window.at, name, new: true } } })
    await page.click('#changes'); await page.click('#branchhere'); await page.type('feat/minha ideia'); await page.key('Enter')
    await page.until(`!$('branchmenu').matches(':popover-open') && !$('pushgo').hidden`)
    same('can be sent', await page.run(`[doc === CHANGES, $('pushgo').textContent]`), [true, 'Enviar para origin/feat/minha-ideia'])
    await page.run(() => { window.at = { name: 'main', remote: '', head: 'abc' }; return refreshBranch() })
    same('no remote', await page.run(`[$('push').hidden, $('branchhere').hidden, $('changes').hidden]`), [true, false, false])
    await page.run(() => { window.at = { name: '', remote: '', head: '' }; return refreshBranch() })
    await page.run(`open('')`); await page.run('refreshBranch()')
    same('not a repository', await page.run(`$('changes').hidden`), true)
    await page.close()
  },
  async 'a file is edited, and nothing typed is lost'() {
    const page = await open()
    await page.run(() => { window.reply.ReadFile = () => ({ updated: 5, hidden: true, lines: null }); window.reply.SaveFile = () => { throw 'mudou no disco' }; return openFile('.env') })
    same('hidden', await page.run(`[$('editopen').textContent, !!edited, $('editsave').hidden]`), ['Mostrar e editar', false, true])
    await page.click('#editopen'); await page.until(`document.activeElement.matches('.cm-content')`)
    await page.type('X')
    await page.run(`open('')`); same('elsewhere', await page.run(`[!!edited, everyFile().filter(f => f.dirty).length]`), [false, 1])
    await page.run(`openPath('.env')`); await page.until(`edited`)
    same('kept', await page.run(`edited.box.text()`), 'XURL=a\n')
    await page.click('#editsave'); await page.until(`$('editfault').textContent === 'mudou no disco'`)
    same('still kept', await page.run(`edited.box.text()`), 'XURL=a\n')
    await page.run(() => { window.reply.SaveFile = () => 'XURL=a\r\n'; edited.box.focus() })
    await page.run(`document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: !mac, metaKey: mac, bubbles: true, cancelable: true }))`)
    await page.until(`$('editsave').hidden && !edited.dirty`)
    same('saved', (await page.calls('SaveFile')).at(-1).slice(1), ['.env', 'URL=a\r\n', 'XURL=a\n'])
    same('free to quit', await page.calls('SetEditing'), [[true], [false]])
    await page.run(`open('')`); same('forgotten', await page.run(`document.querySelectorAll('.cm-editor').length`), 0)
    await page.close()
  },
  async 'a change made by an agent never replaces what is typed'() {
    const page = await open()
    await page.run(() => { window.reply.EditFile = () => 'a\nb\n'; return openFile('main.go') })
    await page.until(`edited`)
    await page.run(() => { window.reply.ReadFile = () => ({ updated: 2, lines: [] }); window.reply.EditFile = () => 'a\nnovo\nb\n'; return openFile('main.go', 0, 1) })
    same('followed', await page.run(`[edited.box.text(), edited.dirty]`), ['a\nnovo\nb\n', false])
    await page.type('X')
    await page.run(() => { window.reply.ReadFile = () => ({ updated: 3, lines: [] }); window.reply.EditFile = () => 'c\n'; return openFile('main.go', 0, 2) })
    same('warned', await page.run(`[edited.box.text(), $('editfault').hidden]`), ['Xa\nnovo\nb\n', false])
    await page.click('#editdrop'); await page.until(`!edited.dirty`)
    same('dropped', await page.run(`[edited.box.text(), $('editfault').hidden, $('editsave').hidden]`), ['c\n', true, true])
    await page.close()
  },
  async 'the editor knows the language, the line and the selection'() {
    const page = await open()
    await page.run(() => { window.reply.EditFile = () => 'export const env = {\n    url: "a",\n}\n'; return openFile('src/environment.ts') })
    await page.until(`$('doc').querySelector('.t-key')?.textContent === 'export'`)
    await page.key('Tab'); same('Tab', await page.run(`edited.box.text().slice(0, 10)`), '    export')
    await page.key('End'); await page.key('Enter'); await page.type('b')
    same('Enter', await page.run(`edited.box.text().split('\\n')[1]`), '        b')
    await page.shot('editor-code')
    await page.key('Escape'); same('Esc stays', await page.run(`doc`), 'src/environment.ts')
    await page.key('Tab'); same('Esc and Tab leave the text', await page.run(`document.activeElement.id`), 'editsave')
    await page.run(`openPath('src/environment.ts', 3)`)
    await page.run(`document.execCommand('selectAll')`); await page.until(`edited.box.lines()`)
    await page.click('#askdoc')
    same('asked', await page.run(`$('text').value`), 'Sobre o arquivo src/environment.ts, linhas 1 a 5: ')
    await page.close()
  },
  async 'a file that can not be edited says why'() {
    const page = await open()
    await page.run(() => { window.reply.EditFile = () => { throw 'este arquivo é só para leitura' }; return openFile('main.go') })
    same('reason', await page.run(`[$('doc').textContent.includes('só para leitura'), $('doc').textContent.includes('package main'), !!edited]`), [true, true, false])
    await page.close()
  },
  async 'a document is read first, then edited'() {
    const page = await open()
    await page.run(`openPath('README.md')`); await page.until(`$('doc').querySelector('h1')`)
    await page.click('#editopen'); await page.until(`edited?.path === 'README.md' && $('editopen').textContent === 'Ver formatado'`)
    await page.click('#editopen'); await page.until(`!edited && $('doc').querySelector('h1')`)
    await page.close()
  },
  async 'files and folders are created, renamed and removed'() {
    const page = await open()
    await page.run(() => { $('tree').open = true; window.reply.Folders = () => ['vazia/'] })
    await page.click('#treerefresh'); await page.until(`$('treelist').querySelector('[data-path="vazia/"]')`)
    await page.run(() => { window.reply.Files = () => ['main.go', 'src/novo.ts'] })
    await page.click('#newfile'); await page.type('src/novo.ts'); await page.key('Enter')
    await page.until(`!$('pathbox').open && edited?.path === 'src/novo.ts' && $('treelist').querySelector('[data-path="src/novo.ts"]')`)
    same('created', (await page.calls('Create'))[0].slice(1), ['src/novo.ts', false])
    await page.type('x'); await page.run(`askRename('src/')`)
    same('not with something unsaved inside', await page.run(`[$('pathbox').open, $('error').textContent.includes('src/novo.ts')]`), [false, true])
    await page.click('#editdrop'); await page.until(`!edited.dirty`)
    await page.run(() => { window.reply.Files = () => ['lib/novo.ts', 'main.go'] })
    await page.run(`askRename('src/')`); same('selected', await page.run(`getSelection().toString()`), 'src')
    await page.type('lib'); await page.key('Enter'); await page.until(`!$('pathbox').open && edited?.path === 'lib/novo.ts'`)
    same('renamed', (await page.calls('Rename'))[0].slice(1), ['src', 'lib'])
    await page.run(() => { window.reply.Remove = () => { throw 'sem permissão' }; $('treelist').querySelector('[data-path="lib/novo.ts"]').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true })) })
    await page.run(`[...$('treemenu').children].at(-1).click()`)
    await page.click('#discardyes'); await page.until(`$('discardfault').textContent === 'sem permissão'`)
    await page.run(() => { window.reply.Remove = () => null })
    await page.click('#discardyes'); await page.until(`!$('discard').open && doc === ''`)
    same('removed', (await page.calls('Remove'))[0].slice(1), ['lib/novo.ts'])
    await page.close()
  },
  async 'the branch is on every screen and is changed from there'() {
    const page = await open({ clean: true })
    await page.run(() => { window.at = { name: 'main', remote: 'origin', head: 'abc', ahead: 0, behind: 0, commits: [], incoming: [] }; window.reply.Branch = () => window.at; return refreshBranch() })
    same('shown', await page.run(`[$('branchhere').hidden, $('branchhere').textContent]`), [false, 'main'])
    await page.run(`openFile('main.go')`); await page.until(`edited`)
    await page.run(() => { window.reply.SwitchBranch = (dir, name) => { if (name === 'delas') throw 'não commitou'; window.at = { ...window.at, name } }; window.reply.Files = () => ['outro.go'] })
    await page.click('#branchhere'); await page.until(`$('branchoptions').children.length === 3`)
    await page.shot('branch-menu')
    await page.run(() => { window.reply.Branches = () => [{ name: 'main' }, { name: 'a/delas-2' }, { name: 'main-delas' }, { name: 'delas', remote: 'origin' }]; return refreshBranch() })
    await page.type('delas'); await page.key('Enter') // the exact name wins
    await page.until(`$('branchmenufault').textContent === 'não commitou' && !$('branchmenufault').hidden`)
    same('stays', await page.run(`[$('branchhere').textContent, $('branchmenu').matches(':popover-open'), doc]`), ['main', true, 'main.go'])
    await page.run(`$('branchfind').select()`); await page.type('feat/minha ideia'); await page.key('Enter')
    await page.until(`!$('branchmenu').matches(':popover-open') && $('branchhere').textContent === 'feat/minha-ideia' && doc === ''`)
    same('asked', (await page.calls('SwitchBranch')).map(c => c.slice(1)), [['delas', false], ['feat/minha-ideia', true]])
    await page.close()
  },
  async 'the name of the file stays on screen'() {
    const page = await open({ busy: true }, 480, 500)
    await page.run(() => { window.reply.DiffLines = () => Array.from({ length: 200 }, (_, i) => ({ kind: 'add', line: i + 1, parts: [{ text: 'x' }] })); openChanges() })
    await page.click('#doc .file summary'); await page.until(`$('doc').querySelector('.file[open] .add .ln, .file[open] pre > span')`)
    await page.run(`$('doc').scrollTop += $('doc').querySelector('.file[open]').getBoundingClientRect().top - $('doc').getBoundingClientRect().top + 150`)
    same('diff', await page.run(`Math.abs(Math.round($('doc').querySelector('.file[open] summary').getBoundingClientRect().top - $('doc').getBoundingClientRect().top))`), 0)
    await page.shot('diff-name')
    await page.run(`openFile('src/uma/pasta/bem/comprida/que/nao/cabe/environment.ts')`)
    same('title', await page.run(`(n => [n.textContent, n.scrollWidth <= n.clientWidth])(document.querySelector('#title .name'))`), ['environment.ts', true])
    await page.shot('long-title')
    await page.close()
  },
  async 'two clicks on the title bar zoom the window'() {
    const page = await open()
    const zooms = async s => { await page.run(s => document.querySelector(s).dispatchEvent(new MouseEvent('dblclick', { bubbles: true })), s); return (await page.calls('WindowToggleMaximise')).length }
    await page.run(`document.body.classList.remove('notmac')`)
    same('bar', [await zooms('#side'), await zooms('main > header'), await zooms('#title')], [1, 2, 3])
    same('not the rest', [await zooms('#log'), await zooms('#project'), await zooms('#findopen')], [3, 3, 3])
    await page.run(`document.body.classList.add('notmac')`)
    same('Linux has its own', await zooms('main > header'), 3)
    await page.close()
  },
  async 'the title of a list stays while it scrolls'() {
    const page = await open()
    await page.run(() => { window.reply.Files = () => Array.from({ length: 90 }, (_, i) => `f${i}.go`); window.reply.Docs = () => Array.from({ length: 60 }, (_, i) => ({ path: `d${i}.md`, updated: 1 })); $('tree').open = true; return refreshTree() })
    for (const side of ['left', 'right']) {
      await page.run(side => { localStorage.setItem('fileside', side); placeFiles() }, side)
      same(side, await page.run(() => ['docs', 'tree'].map(id => {
        const list = $(id), title = list.querySelector('summary')
        list.scrollTop = 300
        const r = title.getBoundingClientRect(), edge = list.getBoundingClientRect().top + list.clientTop
        return [list.scrollTop, Math.round(r.top - edge), title.contains(document.elementFromPoint(r.left + 40, r.top + 8))]
      })), [[300, 0, true], [300, 0, true]])
      await page.shot('tree-title-' + side)
    }
    await page.close()
  },
  async 'each file opens in its own tab'() {
    const page = await open()
    const names = () => page.run(`[...$('tabs').children].map(t => t.title + (t.querySelector('.unsaved') ? '*' : '') + (t.querySelector('[aria-current]') ? '<' : ''))`)
    await page.run(() => { window.reply.EditFile = (d, p) => Array.from({ length: 300 }, (_, i) => p + i).join('\n'); return openPath('a/x.ts') }); await page.until(`edited`)
    await page.run(() => { document.querySelector('.cm-scroller').scrollTop = 2000 })
    await page.run(`openPath('b/x.ts')`); await page.until(`edited?.path === 'b/x.ts'`); await page.type('Z')
    await page.run(`openPath('README.md')`); await page.until(`doc === 'README.md'`)
    await page.run(`openPath('a/x.ts')`); await page.until(`edited?.path === 'a/x.ts'`)
    same('one for each', await names(), ['a/x.ts<', 'b/x.ts*', 'README.md'])
    await page.until(`Math.abs(document.querySelector('.cm-scroller').scrollTop - 2000) < 30`)
    await page.shot('tabs')
    await page.run(`open('')`); same('over the conversation', await names(), ['a/x.ts', 'b/x.ts*', 'README.md'])
    const key = (key, more) => page.run((key, more) => { document.body.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more })) }, key, more)
    await key('Tab', { ctrlKey: true }); await page.until(`doc === 'a/x.ts'`)
    await key('Tab', { ctrlKey: true, shiftKey: true }); await page.until(`doc === 'README.md'`)
    await page.run(`closeTab('README.md')`); await page.until(`edited?.path === 'b/x.ts'`)
    await page.run(`closeTab('b/x.ts')`); same('asks', await page.run(`$('discard').open`), true)
    await page.click('#discardyes'); await page.until(`edited?.path === 'a/x.ts'`)
    same('left', await names(), ['a/x.ts<'])
    same('remembered', await page.run(`localStorage.getItem('tabs:' + projectDir)`), '["a/x.ts"]')
    await page.run(`closeTab('a/x.ts')`); same('none', await page.run(`[$('tabs').hidden, doc, document.querySelectorAll('.cm-editor').length]`), [true, '', 0])
    await page.close()
  },
  async 'what is not saved comes back when the app opens again'() {
    const page = await open()
    await page.run(() => openPath('main.go')); await page.until(`edited`); await page.type('X')
    await page.until(`window.calls.some(c => c[0] === 'KeepDraft') && !edited.waiting`)
    same('kept', (await page.calls('KeepDraft')).at(-1)[0], { dir: await page.run('projectDir'), path: 'main.go', before: 'URL=a\r\n', text: 'XURL=a\n' })
    same('quitting does not ask', (await page.calls('SetEditing')).at(-1), [false])
    await page.run(() => { openTabs.clear(); open(''); window.reply.Drafts = dir => [{ dir, path: 'main.go', before: 'URL=a\r\n', text: 'VOLTOU' }]; return restoreTabs(projectDir) })
    same('marked', await page.run(`[...$('tabs').querySelectorAll('.unsaved')].length`), 1)
    await page.run(`openPath('main.go')`); await page.until(`edited?.box`)
    same('back', await page.run(`[edited.box.text(), edited.dirty]`), ['VOLTOU', true])
    await page.run(`edited.box.focus()`); await page.click('#editdrop'); await page.until(`window.calls.some(c => c[0] === 'DropDraft') && !edited.dirty`)
    await page.close()
  },
  async 'two versions of a file are compared and joined'() {
    const page = await open()
    await page.run(() => { window.disk = 'a\nb\nc\n'; window.reply.EditFile = () => window.disk; window.reply.SaveFile = (d, p, before, text) => { if (before !== window.disk) throw 'mudou'; return window.disk = text }; return openPath('main.go') })
    await page.until(`edited`); await page.type('meu ')
    await page.run(() => { window.disk = 'a\nb\nc do agente\n' })
    await page.click('#editsave'); await page.until(`!$('editcompare').hidden`)
    same('one way to save', await page.run(`$('editsave').hidden`), true)
    await page.click('#editcompare'); await page.until(`comparing && $('comparebox').querySelectorAll('.cm-merge-revert button').length === 2`)
    await page.shot('compare')
    await page.run(`$('comparebox').querySelectorAll('.cm-merge-revert button')[1].dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))`)
    await page.click('#compareyes'); await page.until(`window.disk === 'meu a\\nb\\nc do agente\\n'`)
    await page.until(`!edited.dirty && $('editcompare').hidden && $('editfault').hidden`)
    await page.close()
  },
  async 'undoing everything in a file that changed shows the new version'() {
    const page = await open()
    await page.run(() => { window.disk = 'a\n'; window.reply.ReadFile = () => ({ updated: 5, lines: [] }); window.reply.EditFile = () => window.disk; return openPath('main.go') }); await page.until(`edited`); await page.type('x')
    await page.run(() => { window.disk = 'novo\n'; edited.stale = true; edited.box.put('a\n', true); return openFile(doc, 0, shown.updated) })
    await page.until(`edited.box.text() === 'novo\\n' && !edited.dirty`)
    await page.close()
  },
  async 'a file is formatted when saved, if asked'() {
    const page = await open()
    await page.run(() => { window.reply.Formatter = () => 'Prettier'; window.reply.Format = (d, p, text) => text.toUpperCase(); window.reply.SaveFile = (d, p, b, text) => text; window.reply.EditFile = () => 'abc\n'; return openPath('main.go') })
    await page.until(`edited?.formatter && !$('editmore').hidden`); await page.type('x'); await page.click('#editsave'); await page.until(`!edited.dirty && !edited.saving`)
    same('off', (await page.calls('SaveFile')).at(-1)[3], 'xabc\n')
    await page.click('#editmore'); await page.shot('editmore')
    same('off or on', await page.run(`[...$('treemenu').children].map(b => b.ariaPressed)`), [null])
    await page.run(() => { $('treemenu').hidePopover(); $('setformat').click() }); await page.run(`edited.box.focus()`); await page.type('y'); await page.click('#editsave'); await page.until(`!edited.dirty && !edited.saving`)
    same('on', (await page.calls('SaveFile')).at(-1)[3], 'XYABC\n')
    await page.run(() => { window.reply.Format = () => { throw 'Prettier: erro' }; edited.box.focus() }); await page.type('z'); await page.click('#editsave'); await page.until(`!edited.dirty && !edited.saving`)
    same('saved anyway', [(await page.calls('SaveFile')).at(-1)[3], await page.run(`$('edithint').textContent.includes('Prettier: erro')`)], ['zXYABC\n', true])
    await page.close()
  },
  async 'changes since the commit are marked'() {
    const page = await open()
    await page.run(() => { const lines = ['primeira linha', 'segunda linha', 'terceira linha', 'quarta linha', 'quinta linha', 'sexta linha']; window.reply.Committed = () => lines.join('\n'); window.reply.EditFile = () => lines.map((l, i) => i === 2 ? 'outra coisa' : l).filter((_, i) => i !== 4).join('\n'); return openPath('notas.txt') })
    await page.until(`document.querySelector('.cm-marks .cm-changed')`)
    const marks = () => page.run(`['added', 'changed', 'removed'].map(c => document.querySelectorAll('.cm-marks .cm-' + c).length)`)
    same('marks', await marks(), [0, 1, 1])
    await page.type('novo'); await page.key('Enter'); await page.until(`document.querySelector('.cm-marks .cm-added')`)
    same('while typing', await marks(), [1, 1, 1])
    await page.close()
  },
  async 'each line tells who wrote it'() {
    const page = await open()
    await page.run(async () => { window.reply.Branch = () => ({ name: 'main', head: 'h1', remote: '' }); const lines = ['um', 'dois', 'tres', 'quatro', 'cinco'].map(l => 'const ' + l + ' = 1')
      window.reply.EditFile = window.reply.Committed = () => lines.join('\n') + '\n'; window.reply.ReadFile = () => ({ updated: 5, lines: [] })
      window.reply.Blame = () => ({ commits: [{ hash: 'a'.repeat(40), author: 'Ana Maria de Nome Comprido', at: Date.now() - 9e9, subject: 'Primeiro commit' }, { hash: 'b'.repeat(40), author: 'Bia', at: Date.now() - 4e6, subject: 'Muda duas linhas' }], lines: [0, 0, 1, 1, 0] })
      await refreshBranch(); return openPath('nota.ts') })
    const line = () => page.run(`document.querySelector('.cm-byline')?.textContent ?? ''`)
    await page.until(`!!document.querySelector('.cm-byline')`)
    same('first line', [(await line()).startsWith('Ana, '), (await line()).includes('Primeiro commit')], [true, true])
    same('no column yet', await page.run(`document.querySelectorAll('.cm-blame').length`), 0)
    await page.click('#editmore'); await page.run(`[...$('treemenu').children].find(b => b.textContent === 'Mostrar quem mudou cada linha').click()`)
    const column = () => page.run(`[...document.querySelectorAll('.cm-blame .cm-author')].filter(x => x.offsetHeight).map(x => x.querySelector('span')?.textContent.slice(0, 3) ?? '')`)
    const lit = () => page.run(`[...document.querySelectorAll('.cm-line')].flatMap((x, i) => x.classList.contains('cm-lit') ? [i + 1] : [])`), card = () => page.run(`$('blamecard').matches(':popover-open')`)
    await page.until(`document.querySelectorAll('.cm-author').length >= 5`)
    same('grouped', await column(), ['AM', '', 'BI', '', 'AM'])
    same('not twice', await line(), ''); same('of the cursor', await lit(), [1, 2, 5])
    await page.run(() => { window.reply.ShowCommit = () => ({ hash: 'b'.repeat(40), parents: [], refs: [], files: [], author: 'Bia', at: 1, subject: 'Muda duas linhas', message: 'Porque o preço mudou.' }); const r = document.querySelectorAll('.cm-author')[2].getBoundingClientRect(); document.querySelectorAll('.cm-author')[2].dispatchEvent(new MouseEvent('mousemove', { bubbles: true, clientX: r.left + 20, clientY: r.top + 5 })) })
    same('under the mouse', await lit(), [3, 4])
    await page.until(`$('blamecard').textContent.includes('Porque o preço mudou.')`); await page.shot('blamecard')
    await page.run(`document.querySelector('.cm-blame').dispatchEvent(new MouseEvent('mouseleave'))`); await page.until(`!$('blamecard').matches(':popover-open')`)
    same('back to the cursor', await lit(), [1, 2, 5])
    await page.run(`edited.box.goTo(3); edited.box.peek()`); await page.until(`$('blamecard').contains(document.activeElement)`)
    await page.key('Escape'); same('closed, in the text', [await card(), await page.run(`doc + !!document.activeElement.closest('.cm-editor')`)], [false, 'nota.tstrue'])
    await page.shot('blame')
    await page.run(`edited.box.goTo(2)`); await page.key('Enter'); await page.type('novo')
    await page.until(`document.querySelectorAll('.cm-author').length >= 6`)
    same('while typing', await column(), ['AM', 'não', '', 'BI', '', 'AM'])
    await page.run(`setBlames('blamecolumn', false)`); await page.until(`document.querySelector('.cm-byline')?.textContent === 'ainda não commitada'`)
    same('asked once', (await page.calls('Blame')).length, 1)
    await page.run(`edited.box.goTo(4)`); await page.until(`document.querySelector('.cm-byline')?.textContent.startsWith('Bia')`)
    await page.click('.cm-byline'); await page.until(`doc === COMMIT`)
    same('the commit', (await page.calls('ShowCommit')).at(-1)[1], 'b'.repeat(40))
    await page.key('Escape'); await page.until(`doc === 'nota.ts' && edited?.dirty`)
    await page.run(`edited.box.peek()`); await page.until(`$('blamecard').matches(':popover-open')`); await page.run(`[...$('blamecard').querySelectorAll('button')].at(-1).click()`)
    same('asks', await page.run(`[doc, $('text').value]`), ['', 'Sobre a linha 4 de nota.ts, mudada no commit bbbbbbbbbb: por que ela mudou?'])
    await page.run(`$('text').value = ''; openPath('nota.ts')`); await page.until(`doc === 'nota.ts'`)
    await page.run(`setBlames('blame', false)`); same('off', await line(), '')
    await page.run(`setBlames('blamecolumn', true)`)
    await page.run(() => { window.reply.Blame = () => { throw 'longo demais' }; window.reply.Branch = () => ({ name: 'main', head: 'h2', remote: '' }); return refreshBranch() })
    await page.until(`edited.blamed === 'failed'`); same('quiet when it fails by itself', await page.run(`sendError`), '')
    await page.run(`setBlames('blame', true)`); await page.until(`sendError.includes('longo demais')`)
    await page.run(`localStorage.removeItem('blame'); localStorage.removeItem('blamecolumn')`)
    await page.close()
  },
  async 'a text is found in the files'() {
    const page = await open()
    await page.run(() => { window.reply.EditFile = () => 'a\nb\nconst url\n'; window.reply.SearchText = (d, text) => text === 'url' ? { cut: false, hits: [{ path: '.env', line: 2, text: 'API_URL=••••' }, { path: 'src/a.ts', line: 1, text: 'x' }, { path: 'src/a.ts', line: 3, text: 'const URL = 1' }] } : { hits: [], cut: false } })
    await page.run(`$('tree').open = true`); await page.click('#grepopen'); await page.type('url')
    await page.until(`$('grepstatus').textContent === '3 linhas em 2 arquivos'`)
    same('marked', await page.run(`[...$('greplist').querySelectorAll('mark')].map(m => m.textContent)`), ['URL'])
    await page.shot('grep')
    await page.run(() => { for (let i = 0; i < 2; i++) $('greptext').onkeydown(new KeyboardEvent('keydown', { key: 'ArrowDown' })) }); await page.key('Enter')
    await page.until(`edited?.path === 'src/a.ts' && edited.box.line() === 3`)
    await page.close()
  },
  async 'the code comes first in the changes'() {
    const page = await open()
    await page.run('openChanges()')
    same('file in view', await page.run(`$('doc').querySelector('.file').getBoundingClientRect().top < innerHeight / 2`), true)
    same('commit below, always', await page.run(`[$('foot').contains($('commit')), $('commitarea').hidden, $('commit').hidden]`), [true, false, false])
    await page.run(`open('')`); same('only there', await page.run(`$('commitarea').hidden`), true)
    await page.close()
  },
  async 'a conversation is found by its name'() {
    const page = await open()
    same('on screen', await page.run(`$('sessions').textContent`), 'Atualização e instalação do app')
    await page.click('#sessions'); await page.until(`$('sessionlist').children.length === 2`)
    await page.shot('sessions')
    same('running', await page.run(`$('sessionlist').lastChild.querySelector('.running:last-child').textContent`), 'trabalhando')
    await page.type('nada disso'); same('none', await page.run(`[$('sessionnone').hidden, $('sessionsearch').textContent]`), [false, 'Buscar “nada disso” dentro das conversas'])
    await page.run(`$('sessionfind').select()`); await page.type('outr'); await page.key('Enter')
    await page.until(`sid === 's2' && $('sessions').textContent === 'Outra' && !sessionMenu.matches(':popover-open')`)
    await page.run('newSession()'); same('new', await page.run(`[$('sessions').textContent, sessions.length]`), ['Nova conversa', 3])
    await page.run(`openSession('s1')`); await page.run('refreshSessions()'); same('unused is forgotten', await page.run('sessions.length'), 2)
    await page.close()
  },
  async 'why nothing can be sent is said in the changes too'() {
    const page = await open()
    await page.run(() => { openChanges(); state = { ...state, owner: 'outside' }; render() })
    same('said', await page.run(`[$('blocked').hidden, $('blocked').offsetHeight > 0, checkFix.disabled]`), [false, true, true])
    await page.close()
  },
  async 'the history is a tree of commits'() {
    const page = await open()
    await page.click('#changes'); await page.click('#gittabs button:last-child'); await page.until(`$('historylist').children.length === 4`)
    same('columns', await page.run(`graph(past.commits).map(r => [r.at, r.up, r.through, r.down])`), [[0, [], [], [0, 1]], [1, [1], [0], [1]], [0, [0], [1], [0]], [0, [0, 1], [], [0]]])
    await page.shot('history')
    await page.click('#historymore'); await page.until(`window.calls.some(c => c[0] === 'History' && c[2].limit === 200)`)
    await page.run(`$('historytext').focus()`); await page.type('lado'); await page.until(`window.calls.some(c => c[0] === 'History' && c[2].text === 'lado' && c[2].limit === 100)`)
    same('no lines in a search', await page.run(`$('historylist').querySelectorAll('path').length`), 0)
    await page.click('#historylist button'); await page.until(`doc === COMMIT`)
    same('files', await page.run(`[...$('commitview').querySelectorAll('.file')].map(d => d.dataset.path)`), ['main.go', 'pasta/um_nome_de_arquivo_bem_comprido_mesmo.go'])
    await page.click('#commitview summary'); await page.until(`$('commitview').querySelector('.add > .ln')`)
    same('no comments here', await page.run(`$('commitview').querySelectorAll('button.ln').length`), 0)
    await page.shot('commit')
    await page.key('Escape'); await page.until(`doc === HISTORY`)
    same('back to the same', await page.run(`[document.activeElement.dataset.hash?.[0], $('historytext').value]`), ['a', 'lado'])
    await page.run(`openCommit('a')`); await page.until(`doc === COMMIT`); await page.click('#askdoc')
    same('asked', await page.run(`$('text').value.startsWith('Sobre o commit aaaaaaaaaa (Junta')`), true)
    await page.run(`openFile('main.go')`); await page.until(`edited && !$('editmore').hidden`); await page.click('#editmore'); await page.click('#treemenu button')
    await page.until(`doc === HISTORY && window.calls.some(c => c[0] === 'History' && c[2].path === 'main.go')`)
    same('of the file', await page.run(`$('historyfile').textContent.includes('Só main.go')`), true)
    await page.click('#historyfile button'); await page.until(`window.calls.findLast(c => c[0] === 'History')[2].path === '' && $('historyfile').hidden`)
    await page.close()
  },
  async 'the other tabs, or all of them, are closed at once'() {
    const page = await open()
    await page.run(() => { window.reply.EditFile = () => 'a\n'; window.reply.ReadFile = () => ({ updated: 5, lines: [] }) })
    const names = () => page.run(`[...$('tabs').children].map(t => t.title)`)
    const fill = async () => { for (const p of ['a.ts', 'b.ts', 'c.ts']) { await page.run(p => { openPath(p) }, p); await page.until(`edited?.path === '${p}'`) } }
    const menu = async (tab, item) => {
      await page.run(tab => { [...$('tabs').children].find(t => t.title === tab).firstChild.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 400, clientY: 70 })) }, tab)
      if (item === 'Fechar') await page.shot('tab-menu')
      await page.run(item => { [...$('treemenu').children].find(b => b.textContent === item).click() }, item)
    }
    await fill()
    await menu('c.ts', 'Fechar'); same('one', await names(), ['a.ts', 'b.ts']); await page.until(`edited?.path === 'b.ts'`)
    await menu('a.ts', 'Fechar as outras abas'); same('others', await names(), ['a.ts']); await page.until(`edited?.path === 'a.ts'`)
    await fill()
    await page.run(() => { // as macOS does: the menu opens with the button down, and letting go is not a click outside
      const tab = $('tabs').children[0].firstChild, at = { bubbles: true, cancelable: true, button: 2, clientX: 400, clientY: 70 }
      tab.focus()
      for (const [type, Kind] of [['pointerdown', PointerEvent], ['contextmenu', MouseEvent], ['pointerup', PointerEvent]]) tab.dispatchEvent(new Kind(type, at))
    })
    same('still open', await page.run(`$('treemenu').matches(':popover-open')`), true)
    await page.key('Escape'); same('closed, and only it', await page.run(`[$('treemenu').matches(':popover-open'), doc, document.activeElement.parentElement.title]`), [false, 'c.ts', 'a.ts'])
    for (const away of [`$('title').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }))`, `openPalette()`]) {
      await page.click('#editmore'); same('open', await page.run(`$('treemenu').matches(':popover-open')`), true)
      await page.run(away); same('closed by ' + away, await page.run(`$('treemenu').matches(':popover-open')`), false)
    }
    await page.run(`$('palette').close()`)
    await page.run(`edited.box.focus()`); await page.type('x'); await page.until(`edited.dirty`)
    await menu('a.ts', 'Fechar todas as abas')
    same('asks once', await page.run(`$('discard').open && $('discardtext').textContent.includes('c.ts')`), true)
    await page.click('#discardno'); same('nothing closed', await names(), ['a.ts', 'b.ts', 'c.ts'])
    await menu('c.ts', 'Fechar as outras abas'); same('kept, not saved', await page.run(`[$('discard').open, doc, edited.dirty]`), [false, 'c.ts', true])
    await page.run(`openPath('a.ts')`); await page.until(`edited?.path === 'a.ts'`)
    await page.click('#editmore'); await page.run(`[...$('treemenu').children].find(b => b.textContent === 'Fechar todas as abas').click()`)
    await page.click('#discardyes'); await page.until(`!$('discard').open`)
    same('none', await page.run(`[$('tabs').hidden, doc, tabs().length, document.querySelectorAll('.cm-editor').length]`), [true, '', 0, 0])
    await page.close()
  },
  async 'no link or script of a document takes over the window'() {
    const page = await open()
    await page.run(() => {
      window.went = []; window.runtime.BrowserOpenURL = u => went.push(u)
      $('doc').hidden = false; $('doc').replaceChildren(richText('<p><a href="https://x.y/">fora</a></p>', 'a.md'))
      document.body.append(el('a', { id: 'loose', href: '/nada', textContent: 'x' }))
      const s = document.createElement('script'); s.textContent = 'window.inline = 1'; document.body.append(s)
    })
    const stopped = await page.run(() => [['auxclick', 1, '#doc a'], ['click', 0, '#doc a'], ['auxclick', 1, '#loose'], ['click', 0, '#loose']]
      .map(([type, button, at]) => !document.querySelector(at).dispatchEvent(new MouseEvent(type, { button, bubbles: true, cancelable: true }))))
    same('stopped', stopped, [true, true, true, true])
    same('to the browser', await page.run(`went`), ['https://x.y/', 'https://x.y/'])
    same('inline scripts do not run', await page.run(`window.inline ?? null`), null)
    await page.close()
  },
  async 'every icon has its drawing'() {
    const page = await open()
    await page.run(`openCommit('a')`); await page.until(`doc === COMMIT`); await page.run(`openPalette()`); await page.until(`$('palettelist').children.length > 5`)
    same('without one', await page.run(async () => {
      const missing = []
      for (const b of document.querySelectorAll('[data-icon]')) {
        const url = /url\("(.+)"\)/.exec(getComputedStyle(b, '::before').webkitMaskImage)?.[1]
        if (!url || !(await fetch(url)).ok) missing.push(b.dataset.icon + ': ' + b.textContent)
      }
      return missing
    }), [])
    await page.close()
  },
  async 'another project opens after each page of git was left'() {
   for (const go of ['openChanges()', 'openHistory()', `openCommit('a')`]) {
    const page = await open()
    await page.run(go); await page.until(`inGit()`); await page.run(`openHistory()`); await page.until(`$('historylist').children.length === 4`)
    await page.run(`$('historytext').focus()`); await page.type('lado'); await page.run(go); await page.run(`openDoc('README.md')`); await page.until(`doc === 'README.md' && !$('gittabs')`)
    same('the branch is still read', await page.run(`refreshBranch().then(() => 'ok', String)`), 'ok')
    await page.run(() => { window.fault = ''; loadProject('/outro/projeto').then(() => { window.fault = 'ok' }, e => { window.fault = String(e) }) })
    await page.until(`window.fault`)
    same('loads to the end after ' + go, await page.run(`window.fault`), 'ok')
    await new Promise(done => setTimeout(done, 400)) // the search waits 300 ms
    same('no error', await page.run(`sendError`), '')
    await page.run(`openHistory()`)
    same('the search did not come along', await page.run(`[$('historytext').value, asking.text]`), ['', ''])
    await page.close()
   }
  },
  async 'a branch starts at a commit, and a commit is undone'() {
    const page = await open()
    const press = name => page.run(name => { [...$('commitview').querySelectorAll('.row button')].find(b => b.textContent.startsWith(name)).click() }, name)
    await page.run(`openHistory()`); await page.run(`openCommit('a')`); await page.until(`doc === COMMIT`)
    await page.run(() => { window.reply.BranchAt = (d, name) => { if (name === 'main') throw 'a branch main já existe' } })
    await press('Criar branch'); await page.type('main'); await page.key('Enter')
    await page.until(`!$('pathfault').hidden && $('pathfault').textContent.includes('já existe')`)
    await page.run(`$('pathtext').select()`); await page.type('feat/volta atras'); await page.key('Enter')
    await page.until(`!$('pathbox').open && doc === HISTORY`)
    same('created', (await page.calls('BranchAt')).at(-1).slice(1), ['feat/volta-atras', 'a'.repeat(40)])
    await page.run(`openCommit('a')`); await page.until(`doc === COMMIT`)
    await page.run(() => { window.reply.Revert = () => { throw 'não dá para desfazer sozinho' } })
    await press('Desfazer'); same('asks', await page.run(`$('discard').open && $('discardtext').textContent.includes('merge')`), true)
    same('not before', (await page.calls('Revert')).length, 0)
    await page.click('#discardyes'); await page.until(`$('discardfault').textContent.includes('não dá')`)
    await page.run(() => { window.reply.Revert = () => {} }); await page.click('#discardyes'); await page.until(`!$('discard').open && doc === HISTORY`)
    await page.run(() => { window.reply.ShowCommit = () => ({ hash: 'c', parents: [], refs: [], files: [], author: 'x', at: 1, subject: 's', here: false, page: '' }) })
    await page.run(`openCommit('c')`); await page.until(`doc === COMMIT && seen.hash === 'c'`)
    same('of another branch, not sent', await page.run(`[...$('commitview').querySelectorAll('.row button')].map(b => b.textContent)`), ['Criar branch aqui…', 'Copiar código'])
    await page.run(`open('')`); await page.run(`askNew('', false)`); same('the hint of files is back', await page.run(`$('pathhint').textContent.startsWith('Caminho')`), true)
    await page.close()
  },
  async 'the limit and the queue are one notice'() {
    const page = await open({ busy: true })
    same('one', await page.run(`[$('limited').hidden, $('big').hidden, $('queue').hidden, $('queuego').textContent, /volta às .* Na fila \\(1\\)$/.test($('queue').querySelector('span').textContent)]`), [true, true, false, 'Tentar agora', true])
    await page.run(() => { window.reply.SaveSettings = () => {}; $('queueauto').click() }); await page.until(`$('queueauto').hidden && $('queue').textContent.includes('vai continuar sozinho')`)
    await page.run(`openFile('main.go')`); await page.until(`edited`)
    same('one line over a file', await page.run(`$('queue').offsetHeight < 40`), true)
    await page.close()
  },
  async 'an empty repository can have its first file'() {
    const page = await open()
    await page.run(() => { window.reply.Files = () => []; window.reply.Folders = () => []; return refreshFiles() })
    same('shown', await page.run(`$('tree').hidden`), false)
    await page.run(() => { window.reply.Folders = () => null; return refreshFiles() })
    same('not without git', await page.run(`$('tree').hidden`), true)
    await page.close()
  },
  async 'the list of files is refreshed'() {
    const page = await open()
    await page.run(() => { $('tree').open = true })
    await page.until(`$('treelist').querySelector('[data-path="main.go"]')`)
    await page.run(() => { window.reply.Files = () => ['.env', 'main.go'] })
    await page.click('#treerefresh'); await page.until(`$('treelist').querySelector('[data-path=".env"]')`)
    same('still open', await page.run(`$('tree').open`), true)
    await page.until(`$('treerefresh').ariaBusy === 'false'`)
    await page.close()
  },
  async 'an update that fails says why'() {
    const page = await open()
    await page.run(() => { window.reply.NewVersion = () => '9.0.0'; window.reply.Update = () => { throw 'sem rede' }; return refreshUpdate() })
    await page.click('#updateyes'); await page.until(`$('error').textContent === 'sem rede'`)
    await page.until(`!$('updateyes').disabled && $('update').textContent.includes('Versão 9.0.0 disponível')`)
    same('draft', await page.run(`localStorage.getItem('draft')`), null)
    await page.close()
  },
}

const jobs = [...Object.entries(SCREENS).map(s => () => layout(s)), ...Object.entries(ACTIONS).map(([name, run]) => () => test(name, run))]
const work = async () => { for (let job; job = jobs.shift();) await job().catch(e => failed.push(String(e))) }
await Promise.all([work(), work(), work(), work()])
for (const c of new Set(crashes)) failed.push('error in the page: ' + c)
clearTimeout(stuck)
await Promise.race([new Promise(ok => { browser.once('exit', ok); send('Browser.close').catch(() => {}) }), new Promise(ok => setTimeout(ok, 3000))])
browser.kill('SIGKILL'); server.close()
rmSync(profile, { recursive: true, force: true, maxRetries: 5 })
console.log(failed.length ? 'FAILED\n' + failed.join('\n') : 'ok', `\n${tests} tests, ${failed.length} failures`)
if (process.env.GITHUB_ACTIONS) for (const f of failed) console.log('::error::' + f.replaceAll('%', '%25').replaceAll('\n', '%0A')) // shown in the page of the run, without opening the log
process.exit(failed.length ? 1 : 0)

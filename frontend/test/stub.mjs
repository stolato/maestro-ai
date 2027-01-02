// stub runs in the page before main.js, in the place of the Go side: made-up answers, chosen to be long and hard to fit.
// window.calls keeps what the page asked for; a test changes an answer in window.reply.
export function stub(o) {
  if (o.mac) Object.defineProperty(navigator, 'platform', { get: () => 'MacIntel' })
  else Object.defineProperty(navigator, 'platform', { get: () => 'Linux x86_64' })
  if (!localStorage.getItem('lang')) localStorage.setItem('lang', 'pt-BR') // what the tests read; a page loaded again keeps its own
  for (const k in o.storage) localStorage.setItem(k, o.storage[k])
  const now = Date.now(), project = '/home/x/projeto-com-nome-bem-comprido'
  const html = '<p>Resposta com <code>internal/app/process_linux_nome_comprido.go:123</code> e tabela:</p><table><tr><th>Coluna um</th><th>Coluna dois</th><th>Coluna três</th><th>Coluna quatro</th></tr><tr><td>valor comprido</td><td>valor</td><td>valor</td><td>valor</td></tr></table><pre><code>go build -tags desktop,production,webkit2_41 -trimpath -ldflags "-s -w" -o build/bin/maestro .</code></pre>'
  const requests = {
    question: { id: 'r1', agentId: '', tool: 'AskUserQuestion', input: { questions: [
      { question: 'Qual caminho seguir para a responsividade?', options: [{ label: 'Gaveta', description: 'A lateral abre por cima da conversa' }, { label: 'Colapsar', description: 'Só ícones' }] },
      { question: 'Outra?', options: [{ label: 'Sim' }] }] } },
    tool: { id: 'r1', agentId: '', tool: 'Bash', input: { command: 'rsync ' + 'pasta/arquivo '.repeat(80) + '--fim' } },
  }
  const time = '2026-01-02T12:00:00Z'
  const answers = {
    Setup: { claude: '2.0.0', loggedIn: !o.welcome, project: o.welcome ? '' : project }, Settings: { model: '', autoResume: false }, Version: '1.0.0', CanNotify: true, NewVersion: '',
    AgentModels: o.busy ? [{ name: 'desenvolvedor-frontend', model: 'opus' }] : [],
    State: {
      owner: 'app', busy: !!o.busy, cost: 1, context: o.busy ? 250000 : 1000, model: 'claude-opus-4-5', error: '', pending: o.request ? [requests[o.request]] : [],
      limited: o.busy ? now + 1e6 : 0, held: o.busy ? 'o limite acabou' : '', queue: o.busy ? [{ id: '1', text: 'Mensagem na fila que é bem comprida para caber' }] : [],
      agents: o.busy ? [{ id: 'a', type: 'desenvolvedor-frontend', description: 'Ajustar o layout', status: 'running', cost: 1, context: 10, updated: now }] : [],
    },
    Sessions: [{ id: 's1', title: 'Atualização e instalação do app', updated: now, status: '' }, { id: 's2', title: 'Outra', updated: now - 9e7, status: 'running' }], OtherSessions: {}, Since: { finished: [], commits: [] },
    Projects: [{ dir: project, sid: 's1', status: '', count: 0 }, { dir: '/home/x/b', sid: 's9', status: 'waiting', count: 2 }],
    Docs: ['README.md', 'BACKLOG.md', 'docs/a.md'].map(path => ({ path, updated: now })), Files: ['main.go', 'internal/app/run.go'],
    Changes: o.clean ? [] : [{ path: 'internal/app/um_nome_de_arquivo_bem_comprido.go', status: 'new', added: 120, removed: 33 }, { path: 'main.go', status: 'changed', added: 1, removed: 2 }],
    Branch: { name: o.clean ? 'feat/x' : 'feat/um-nome-de-branch-bem-comprido-mesmo', remote: 'origin', head: 'abc', ahead: 2, behind: o.clean ? 0 : 1, commits: ['Muda a', 'Muda b'], there: 'def', incoming: o.clean ? [] : ['Uma mudança de outra pessoa com um assunto comprido'], new: false, request: '' },
    Branches: [{ name: o.clean ? 'feat/x' : 'feat/um-nome-de-branch-bem-comprido-mesmo', remote: '' }, { name: 'main', remote: '' }, { name: 'delas', remote: 'origin' }],
    CheckState: o.clean ? {} : { command: 'go test ./...', status: 'failed', at: now, output: 'FAIL x' }, Prompts: [], Commands: [],
    Market: { stores: [{ name: 'claude-plugins-official', source: 'anthropics/claude-plugins-official' }, { name: 'outra', source: 'dono/repositorio-de-nome-bem-comprido-mesmo' }], plugins: [
      { id: 'lazy@outra', name: 'lazy', text: 'Faz só o que precisa', store: 'outra', source: '', installs: 0, installed: true, scope: 'user', version: '1.0.0', latest: '2.0.0' },
      { id: 'novo@outra', name: 'novo', text: 'Já em dia', store: 'outra', source: '', installs: 0, installed: true, scope: 'user', version: '3.1.0', latest: '3.1.0' },
      { id: 'mudo@outra', name: 'mudo', text: 'Sem versão na loja', store: 'outra', source: '', installs: 0, installed: true, scope: 'local', version: '0.1.0-60f1a033fb09', latest: '' },
      ...Array.from({ length: 60 }, (_, i) => ({ id: `p${i}@claude-plugins-official`, name: i ? `p${i}` : 'um-plugin-de-nome-bem-comprido-mesmo-para-caber', text: i === 40 ? 'Skill de revisão do lazy' : 'Uma descrição comprida '.repeat(12), store: 'claude-plugins-official', source: '', installs: 900 - i, installed: false, scope: '', version: '' }))] },
    Usage: { updated: now, session: { percent: 57, resetsAt: now + 9e6 }, week: { percent: 87, resetsAt: now + 4e8 } },
    ReadDoc: '<h1>Título</h1>' + html, DiffLines: [{ kind: 'add', line: 1, parts: [{ text: 'x := 1 // ' + 'abc '.repeat(40) }] }],
    EditFile: 'URL=a\r\n', History: { more: true, commits: [
      { hash: 'a'.repeat(40), parents: ['b'.repeat(40), 'c'.repeat(40)], author: 'Ana', at: now, subject: 'Junta a branch com um assunto bem comprido para caber na linha', refs: [{ name: 'feat/um-nome-de-branch-bem-comprido-mesmo', kind: 'head' }], unsent: true },
      { hash: 'c'.repeat(40), parents: ['d'.repeat(40)], author: 'Bia', at: now - 4e6, subject: 'No lado', refs: [{ name: 'lado', kind: 'branch' }], unsent: false },
      { hash: 'b'.repeat(40), parents: ['d'.repeat(40)], author: 'Ana', at: now - 9e6, subject: 'Na principal', refs: [], unsent: true },
      { hash: 'd'.repeat(40), parents: ['e'.repeat(40)], author: 'Ana', at: now - 9e8, subject: 'Primeiro', refs: [{ name: 'origin/main', kind: 'remote' }, { name: 'v1.0.0', kind: 'tag' }], unsent: false }] },
    ShowCommit: { hash: 'a'.repeat(40), parents: ['b'.repeat(40), 'c'.repeat(40)], author: 'Ana', at: now, subject: 'Junta a branch com um assunto bem comprido para caber na linha', message: 'Por que mudou.\n\nMais uma linha.', refs: [{ name: 'main', kind: 'head' }], unsent: true, here: true, page: 'https://github.com/o/r/commit/aaa',
      files: [{ path: 'main.go', status: 'changed', added: 3, removed: 1 }, { path: 'pasta/um_nome_de_arquivo_bem_comprido_mesmo.go', status: 'new', added: 120, removed: 0 }] },
    CommitDiff: [{ kind: 'hunk', line: 0, parts: [{ text: '@@ -1 +1 @@' }] }, { kind: 'del', line: 1, parts: [{ text: 'antes' }] }, { kind: 'add', line: 1, parts: [{ text: 'depois ' + 'x'.repeat(150) }] }],
    Folders: [], Drafts: [], Formatter: '', IDEs: [], SearchText: { hits: [], cut: false }, ReadFile: { updated: 1, cut: false, lines: [[{ text: 'package main ' + 'x'.repeat(150) }]] },
    Inbox: [{ sid: 's9', project: '/home/x/projeto-b', title: 'Uma conversa de título comprido', at: now, news: true, boss: 'PM', html, held: 'parada', queued: 2 }],
  }
  const thread = [{ role: 'user', text: 'pode reiniciar o app', time }, { role: 'assistant', text: 'x', html, time }, { role: 'tool', text: 'Bash: Check the running app and its window with a long line' }, { role: 'assistant', text: 'y', html, time }]
  window.calls = []
  window.reply = { Thread: (sid, agent, offset) => ({ offset: 9, entries: offset ? [] : thread }) }
  const call = name => async (...args) => { window.calls.push(structuredClone([name, ...args])); return structuredClone(window.reply[name] ? window.reply[name](...args) : answers[name] ?? null) }
  window.go = { app: { App: new Proxy({}, { get: (_, name) => call(name) }) } }
  window.runtime = { EventsOn() {}, Hide() {}, ClipboardSetText: async () => true, BrowserOpenURL: call('BrowserOpenURL'), WindowToggleMaximise: call('WindowToggleMaximise') }
}

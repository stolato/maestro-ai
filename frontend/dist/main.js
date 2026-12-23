const $ = id => document.getElementById(id)
const api = window.go.app.App
// macOS uses ⌘ and has the window buttons on the sidebar; Linux uses Ctrl and a normal title bar.
const mac = /Mac/.test(navigator.platform)
const mod = e => mac ? e.metaKey : e.ctrlKey
if (!mac) {
  document.body.classList.add('notmac')
  for (const b of document.querySelectorAll('[title*="⌘"]')) b.title = b.title.replace('⌘', 'Ctrl+')
  $('jump').textContent = 'Ctrl K'
}
const LABEL = { running: 'rodando', done: 'terminou', interrupted: 'interrompido', stopped: 'parado', waiting: 'precisa de você' }

let sid = '', agent = '', offset = 0, loaded = false, state = { agents: [], pending: [] }
let view = 0        // bumped on every thread switch, so late replies are dropped
let echoes = []     // messages of this conversation the PM has not read: they are not in the transcript yet
const unread = new Map() // echoes of each conversation, so they are still there when the user comes back
let requestId = ''
let sendError = ''
let attached = [], uploading = 0   // files waiting to go with the next message
let projectDir = '', docs = [], doc = ''   // doc: path of the document on screen, empty while a thread is
let lastTool = ''   // what the open thread is doing right now

const el = (tag, props = {}, ...kids) => {
  const e = Object.assign(document.createElement(tag), props)
  e.append(...kids)
  return e
}

const isAtEnd = () => { const l = $('log'); return l.scrollHeight - l.scrollTop - l.clientHeight < 60 }
const scrollToEnd = () => { $('log').scrollTop = $('log').scrollHeight }

function ago(ms) {
  const min = Math.floor((Date.now() - ms) / 60000)
  if (min < 1) return 'agora'
  if (min < 60) return `há ${min} min`
  if (min < 1440) return `há ${Math.floor(min / 60)} h`
  return new Date(ms).toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' })
}

function append(entries) {
  const atEnd = isAtEnd()
  for (const e of entries) {
    lastTool = e.role === 'tool' ? e.text : ''
    if (e.role === 'tool') appendTool(e.text)
    else if (e.role === 'note') place(el('p', { className: 'note', textContent: e.text.replace(/^Agent "(.*)" finished$/s, 'Agente terminou: $1') }))
    else if (e.text.startsWith('[Request interrupted by user')) place(el('p', { className: 'note', textContent: 'Você interrompeu' }))
    else {
      const who = e.role === 'user' ? (agent ? boss() : 'Você') : agent ? current().type : boss()
      const time = new Date(e.time || e.at).toLocaleString('pt-BR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
      const box = el('div', { className: e.role }, el('div', { className: 'meta' }, el('b', { textContent: who }), el('span', { textContent: ' · ' }), time, ...(e.html ? [copyButton('Copiar resposta', () => e.text)] : [])),
        e.html ? el('div', { className: 'body md' }, sections(richText(e.html, ''))) : messageBody(e.text))
      place(box, !!e.at)
      if (e.at) { e.node = box; box.firstChild.append(el('span', { className: 'receipt', role: 'status' })); markReceipt(e) }
    }
  }
  if (atEnd) scrollToEnd()
}

const icon = d => { const t = el('template', { innerHTML: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>` }); return t.content }
const COPY = '<rect x="8" y="8" width="13" height="13" rx="2"/><path d="M4 16a2 2 0 0 1-1-1.7V5a2 2 0 0 1 2-2h9.3a2 2 0 0 1 1.7 1"/>', COPIED = '<path d="m5 12.5 4.5 4.5L19 7.5"/>'
function copyButton(label, text) {
  const b = el('button', { type: 'button', className: 'copy', title: label, ariaLabel: label }, icon(COPY))
  b.onclick = async () => {
    try { if (!await window.runtime.ClipboardSetText(text())) throw 'Não consegui copiar.' } catch (e) { return fail(e) }
    b.replaceChildren(icon(COPIED)); b.classList.add('copied'); b.title = b.ariaLabel = 'Copiado'
    clearTimeout(b.timer)
    b.timer = setTimeout(() => { b.replaceChildren(icon(COPY)); b.classList.remove('copied'); b.title = b.ariaLabel = label }, 1500)
  }
  return b
}

// Subjects of an answer are often marked only by bold text: give them the look of a title.
function sections(html) {
  for (const x of html.children) {
    const bold = x.tagName === 'P' && x.firstChild?.nodeName === 'STRONG' && x.firstChild
    if (/^H[1-4]$/.test(x.tagName) || (bold && bold.textContent === x.textContent.trim())) x.classList.add('section')
    else if (bold) x.classList.add('lead')
  }
  return html
}

// What the PM has not read stays at the end, under what it goes on saying: that is also its place in the transcript.
const firstUnread = () => echoes.map(e => e.node).find(n => n?.isConnected) || null
const place = (node, last) => $('log').insertBefore(node, last ? null : firstUnread())

function markReceipt(e, read = false) {
  const lost = !read && state.owner === '' && Date.now() - e.at > 8000 // the process ended before reading it
  const text = read ? `✓ ${boss()} recebeu` : lost ? `não chegou ao ${boss()}` : `aguardando o ${boss()} ler`
  const s = e.node?.querySelector('.receipt')
  if (!s || s.textContent === text) return
  s.textContent = text
  s.className = 'receipt ' + (read ? 'read' : lost ? 'lost' : 'waiting')
  s.title = read ? '' : lost ? 'O processo terminou antes de ler esta mensagem. Envie de novo.' : 'Já foi enviada. Ele lê quando terminar o passo atual.'
}

// take removes the echoes an entry of the transcript stands for. Messages read together become one entry.
function take(e) {
  const plain = s => s.replace(/\s+/g, ' ').trim(), text = plain(e.text)
  for (let i = 0; i < echoes.length; i++) {
    if (!(Date.parse(e.time) >= echoes[i].at)) continue
    for (let j = i, sum = ''; j < echoes.length && sum.length < text.length; j++) {
      sum = plain(sum + ' ' + echoes[j].text)
      if (sum === text) return echoes.splice(i, j - i + 1)
    }
  }
  return []
}

// Consecutive tool calls share one collapsed line, so the answers stay readable.
function appendTool(text) {
  const next = firstUnread()
  let box = next ? next.previousElementSibling : $('log').lastElementChild
  if (!box?.matches('.tools')) place(box = el('details', { className: 'tools' }, el('summary')))
  box.append(el('div', { textContent: text }))
  const n = box.children.length - 1
  box.firstChild.replaceChildren(n === 1 ? '1 ação' : `${n} ações`, el('span', { textContent: ' · ' + text }))
}

function open(id) {
  agent = id; doc = ''; offset = 0; loaded = false; view++; lastTool = ''
  closeFind()
  $('log').replaceChildren()
  render()
  renderDocs()
  refresh()
}

function openSession(id) {
  $('away').hidden = true
  if (notice?.sid === id) showNotice(null)
  sid = id; echoes = unread.get(id) || []; unread.set(id, echoes); sendError = ''; state = { agents: [], pending: [] }
  open('')
}

function threads() {
  const waiting = new Set(state.pending.map(r => r.agentId))
  return [{ id: '', type: boss(), description: state.owner === 'outside' ? 'aberto no terminal ou IDE' : 'conversa principal', status: state.busy ? 'running' : '', cost: state.cost, context: state.context, model: state.model }, ...state.agents]
    .map(a => waiting.has(a.id) ? { ...a, status: 'waiting' } : a)
}
const current = () => threads().find(a => a.id === agent) || threads()[0]

// Update in place: rebuilding every second would drop keyboard focus.
function fillThreads(nav, items) {
  items.forEach((a, i) => {
    let b = nav.children[i]
    if (!b) nav.append(b = el('button', { type: 'button' }, el('b', {}, el('i'), el('span'), el('span')), el('small')))
    b.onclick = () => open(a.id)
    a.id === agent && !doc ? b.setAttribute('aria-current', 'true') : b.removeAttribute('aria-current')
    const [dot, name, st] = b.firstChild.children
    dot.className = 'dot ' + a.status
    name.textContent = a.type
    st.textContent = a.status === 'done' ? ago(a.updated) : LABEL[a.status] || 'aguardando'
    st.className = a.status
    b.lastChild.textContent = a.description
    b.title = `${a.description} (${LABEL[a.status] || 'aguardando'})\n${percent(a.cost)} do gasto desta conversa · contexto de ${thousands(a.context)} tokens${a.model ? ' · ' + a.model : ''}`
  })
  while (nav.children.length > items.length) nav.lastChild.remove()
}

const thousands = n => n >= 1000 ? `${Math.round(n / 1000)} mil` : String(n || 0)
const totalCost = () => state.agents.reduce((n, a) => n + a.cost, state.cost || 0)
const percent = cost => { const p = 100 * (cost || 0) / (totalCost() || 1); return p > 0 && p < 1 ? '<1%' : Math.round(p) + '%' }

// Who spends the most in this conversation, all runs of an agent added together.
function renderShare() {
  const byType = new Map([[boss(), state.cost || 0]])
  for (const a of state.agents) byType.set(a.type, (byType.get(a.type) || 0) + a.cost)
  const rows = [...byType].filter(([, c]) => c > 0).sort((a, b) => b[1] - a[1])
  $('share').hidden = !rows.length
  if (!rows.length) return
  $('share').title = 'Estimativa pelos tokens de cada agente, com os preços de tabela de cada modelo'
  $('share').firstElementChild.textContent = `Nesta conversa: ${rows[0][0]} ${percent(rows[0][1])}`
  $('share').lastElementChild.replaceChildren(...rows.flatMap(([type, c]) => [el('dt', { textContent: type }), el('dd', { textContent: percent(c) })]))
}

// Every request sends the whole conversation again. Claude Code only compacts by itself near 367 thousand tokens.
const BIG = 200000
const bigDismissed = new Set()
function renderBig() {
  $('big').hidden = !$('away').hidden || !!agent || !!doc || !(state.context > BIG) || bigDismissed.has(sid) || state.pending.length > 0
  const text = `Conversa grande: ${thousands(state.context)} tokens relidos a cada passo. Ao mudar de assunto, vale começar outra.`
  if ($('big').firstElementChild.textContent !== text) $('big').firstElementChild.textContent = text
}

// --- Usage limit reached
let autoResume = false
function renderLimited() {
  $('limited').hidden = !state.limited
  if (!state.limited) return
  const time = new Date(state.limited).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  const text = `O limite de uso acabou e volta às ${time}. ${autoResume ? boss() + ' vai continuar sozinho.' : ''}`
  if ($('limited').firstElementChild.textContent !== text) $('limited').firstElementChild.textContent = text
  $('limitedauto').hidden = autoResume
}

// --- A project without agents is a plain chat with Claude, which can propose a team
let team = true
const boss = () => team ? 'PM' : 'Claude'
const inviteKey = () => 'noInvite:' + projectDir

async function refreshTeam() {
  const dir = projectDir, has = !dir || (await api.AgentModels()).length > 0
  if (dir !== projectDir) return
  const changed = has !== team
  team = has
  $('text').placeholder = $('text').ariaLabel = `Mensagem para o ${boss()}`
  $('back').textContent = `← ${boss()}`
  $('back').title = `Voltar ao ${boss()} (Esc)`
  $('empty').textContent = team ? 'Diga ao PM o que você precisa. Os agentes que ele chamar aparecem na lateral.' : 'Diga ao Claude o que você precisa.'
  if (changed && sid) doc ? render() : open(agent) // the names in the thread change too
}
setInterval(() => refreshTeam().catch(() => {}), 5000)

function renderInvite() {
  $('invite').hidden = team || !sid || !!agent || !!doc || state.busy || state.pending.length > 0 || !$('away').hidden || !!localStorage.getItem(inviteKey())
}

const TEAM_PROMPT = `Analise este projeto e proponha uma equipe de agentes para ele. Eu falo só com você, que fica no papel de PM e delega.

1. Leia a estrutura, as linguagens e os documentos (README, CLAUDE.md, backlog). Não altere nada ainda.
2. Diga com franqueza se vale a pena. Agentes compensam quando há partes bem separadas; em projeto pequeno gastam mais e atrapalham. Se não valer, explique em poucas linhas e pare.
3. Se valer, proponha o menor número de agentes que resolva. Pergunte com AskUserQuestion, em múltipla escolha, quais eu quero: na descrição de cada um, a parte do projeto que ele cuida e o modelo sugerido (opus, sonnet ou haiku). No máximo 4 opções por pergunta.
4. Só depois da minha resposta, crie .claude/agents/<nome>.md para cada escolhido, com name, description e model no cabeçalho e, no corpo, as pastas que ele pode alterar, as regras do projeto e como testar. Não sobrescreva arquivos que já existem.
5. Acrescente ao CLAUDE.md da raiz uma seção curta "Equipe de agentes": você é o PM, não altera a parte de um agente, delega a ele e confere o resultado. Crie o arquivo se não existir e preserve o que já está nele.
6. Não faça commit. No fim, liste o que criou e avise que os agentes entram na minha próxima mensagem.`

async function proposeTeam() {
  $('settingsbox').close()
  if (offset > 0 || state.busy || state.owner === 'outside') newSession()
  else open('')
  if (await sendText(TEAM_PROMPT)) localStorage.setItem(inviteKey(), '1')
  render()
}

// --- Backlog items can be handed to the PM
function addAskButtons() {
  for (const box of $('doc').querySelectorAll('li > input[type=checkbox]:not(:checked)')) {
    const li = box.parentElement, copy = li.cloneNode(true)
    copy.querySelectorAll('ul, ol, input').forEach(x => x.remove())
    const text = copy.textContent.trim().replace(/\s+/g, ' ')
    const b = el('button', { type: 'button', className: 'ask', textContent: 'Pedir ao ' + boss(), ariaLabel: `Pedir ao ${boss()}: ` + text.slice(0, 80), onclick: () => {
      open('')
      const item = `Vamos fazer este item do backlog: "${text.length > 500 ? text.slice(0, 500) + '…' : text}"`
      $('text').value = [$('text').value.trim(), item].filter(Boolean).join('\n\n')
      render(); $('text').focus()
    } })
    li.insertBefore(b, li.querySelector(':scope > ul, :scope > ol'))
  }
}

// --- While you were away
const AWAY_MS = 10 * 60000
const seenAt = () => Number(localStorage.getItem('seenAt')) || 0
const markSeen = () => { if (document.hasFocus()) localStorage.setItem('seenAt', Date.now()) }
async function showAway() {
  const since = seenAt()
  if (!sid || !since || Date.now() - since < AWAY_MS) return markSeen()
  markSeen()
  const [a, now] = await Promise.all([api.Since(sid, since), api.State(sid)]), lines = []
  if (now.pending.length) lines.push(el('li', {}, el('b', { textContent: 'Uma decisão espera por você.' })))
  for (const g of a.finished.slice(0, 5)) lines.push(el('li', {}, el('b', { textContent: g.type }), ' terminou: ' + g.description))
  if (a.finished.length > 5) lines.push(el('li', { textContent: `e mais ${a.finished.length - 5} agentes` }))
  for (const c of a.commits.slice(0, 5)) lines.push(el('li', { textContent: 'Commit: ' + c }))
  if (a.commits.length > 5) lines.push(el('li', { textContent: `e mais ${a.commits.length - 5} commits` }))
  $('away').hidden = !lines.length
  render()
  $('away').replaceChildren(el('header', {}, el('b', { textContent: `Enquanto você estava fora (${ago(since)})` }),
    el('button', { className: 'quiet', textContent: '×', ariaLabel: 'Dispensar resumo', onclick: () => { $('away').hidden = true; render() } })), el('ul', {}, ...lines))
}

// --- Settings
const MODELS = [['opus', 'Opus'], ['sonnet', 'Sonnet'], ['haiku', 'Haiku'], ['fable', 'Fable']]
async function openSettings() {
  const fault = e => { $('settingserror').hidden = !e; $('settingserror').textContent = e ? String(e) : '' }
  fault('')
  const [s, agents] = await Promise.all([api.Settings(), api.AgentModels()])
  const total = type => state.agents.filter(a => a.type === type).reduce((n, a) => n + a.cost, 0)
  const row = (name, model, none, cost, save) => {
    const known = !model || MODELS.some(([v]) => v === model)
    const select = el('select', {}, new Option(none, ''), ...(known ? [] : [new Option(model, model)]), ...MODELS.map(([v, t]) => new Option(t, v)))
    select.value = model
    select.onchange = () => { fault(''); save(select.value).catch(e => { fault(e); select.value = model }) }
    return el('label', {}, el('span', { textContent: name }), el('small', { textContent: cost ? percent(cost) + ' do gasto' : '' }), select)
  }
  const saveSettings = change => api.SaveSettings(Object.assign(s, change))
  $('models').replaceChildren(row(boss(), s.model, 'Padrão', state.cost, model => saveSettings({ model })),
    ...agents.map(a => row(a.name, a.model, 'Igual ao do PM', total(a.name), model => api.SetAgentModel(a.name, model))))
  $('propose').hidden = agents.length > 0
  $('modelshint').hidden = !agents.length
  $('autoresume').checked = s.autoResume
  $('autoresume').onchange = e => saveSettings({ autoResume: e.target.checked }).then(() => { autoResume = s.autoResume; render() }, fault)
  if (!$('settingsbox').open) $('settingsbox').showModal()
}

function render() {
  const items = threads(), active = a => !a.id || a.status === 'running' || a.status === 'waiting'
  const over = items.filter(a => !active(a))
  fillThreads($('threads'), items.filter(active))
  fillThreads($('finishedlist'), over)
  $('finished').hidden = !over.length
  $('finished').firstElementChild.textContent = `Terminados (${over.length})`
  renderShare()

  const cur = current()
  const running = state.agents.filter(a => a.status === 'running').length
  $('log').hidden = !!doc
  $('doc').hidden = !doc
  $('title').textContent = doc === CHANGES ? 'Mudanças não commitadas' : doc || (agent ? `${cur.type}: ${cur.description}` : boss())
  $('title').title = $('title').textContent
  $('back').hidden = !agent && !doc
  const status = running === 0 ? 'nenhum agente rodando' : running === 1 ? '1 agente rodando' : `${running} agentes rodando`
  if ($('status').textContent !== status) $('status').textContent = status
  const agentRunning = agent && !doc && cur.status !== 'done' && state.agents.find(a => a.id === agent)?.status === 'running'
  $('stop').hidden = state.owner !== 'app' || !(agentRunning || (state.busy && (!agent || doc)))
  $('stop').lastChild.textContent = agentRunning ? `Parar ${cur.type}` : 'Interromper ' + boss()
  $('stop').onclick = () => (agentRunning ? api.StopAgent(sid, cur.id) : api.Interrupt(sid)).then(refresh, fail)
  $('working').hidden = !!doc || cur.status !== 'running'
  $('working').lastChild.textContent = `${cur.type} está trabalhando${lastTool ? ' · ' + lastTool : '…'}`
  $('empty').hidden = !sid || !!doc || !!agent || offset > 0 || echoes.length > 0
  $('blocked').hidden = state.owner !== 'outside'
  $('send').disabled = !sid || state.owner === 'outside' || uploading > 0 || (!$('text').value.trim() && !attached.length)
  renderQueue()
  const error = sendError || state.error || ''
  $('error').hidden = !error
  if ($('error').textContent !== error) $('error').textContent = error
  const atEnd = isAtEnd()
  renderBig(); renderLimited(); renderInvite()
  renderRequest(state.pending[0])
  if (atEnd && $('bottom').hidden) scrollToEnd()
}

// --- Messages for when the PM finishes what it is doing
const canQueue = () => state.owner === 'app' && (state.busy || state.agents.some(a => a.status === 'running') || !!state.queue?.length)
function renderQueue() {
  const items = state.queue || [], can = canQueue(), box = $('queue')
  $('enqueue').hidden = !can
  $('enqueue').disabled = $('send').disabled
  const hint = can ? `Enter envia agora · ${mac ? '⌘' : 'Ctrl+'}Enter põe na fila` : 'Enter envia · Shift+Enter quebra linha'
  if ($('hint').textContent !== hint) $('hint').textContent = hint
  box.hidden = !items.length
  box.className = state.held ? 'held' : ''
  const text = `Na fila (${items.length})` + (state.held ? `, pausada: ${state.held}` : '')
  const [label, go] = box.firstElementChild.children
  if (label.textContent !== text) label.textContent = text
  go.hidden = !state.held || state.owner === 'outside'
  const key = JSON.stringify([sid, items])
  if (box.dataset.key === key) return // rebuilding would drop keyboard focus
  box.dataset.key = key
  box.lastElementChild.replaceChildren(...items.map(q => {
    const text = q.text.split(ATTACHED)[0].trim() || 'Anexos', take = () => api.Unqueue(sid, q.id).then(refresh)
    return el('li', {}, el('span', { textContent: text, title: q.text }),
      el('button', { type: 'button', className: 'quiet', textContent: 'Editar', ariaLabel: 'Editar: ' + text.slice(0, 80), onclick: () => take().then(() => {
        const [message, files] = q.text.split(ATTACHED)
        $('text').value = [$('text').value.trim(), message.trim()].filter(Boolean).join('\n\n')
        if (files) { attached.push(...files.trim().split('\n')); renderAttached() }
        render(); $('text').focus()
      }).catch(fail) }),
      el('button', { type: 'button', className: 'quiet', textContent: '×', ariaLabel: 'Tirar da fila: ' + text.slice(0, 80), onclick: () => take().catch(fail) }))
  }))
}
$('queue').querySelector('header button').onclick = () => { sendError = ''; api.SendQueued(sid).then(refresh, fail) }

function renderRequest(r) {
  const form = $('request')
  form.hidden = !r
  if (!r) { requestId = ''; return }
  if (r.id === requestId) return
  requestId = r.id
  const who = state.agents.find(a => a.id === r.agentId)?.type || boss()
  const answer = (allow, answers = {}) => api.Answer(sid, r.id, allow, answers).then(refresh, fail)
  requestForm(form, r, who, answer, () => $('text').focus())
}

// chat is where to go when the user prefers to answer by writing.
function requestForm(form, r, who, answer, chat) {
  const questions = r.tool === 'AskUserQuestion' ? r.input.questions : null
  if (questions) {
    questionSteps(form, r.id, who, questions, answer, chat)
  } else {
    form.replaceChildren(el('strong', { textContent: `${who} quer usar ${r.tool}` }),
      el('pre', { textContent: r.input.command || JSON.stringify(r.input, null, 2) }),
      el('button', { className: 'primary', textContent: 'Permitir' }), ' ',
      el('button', { type: 'button', textContent: 'Negar', onclick: () => answer(false) }))
    form.onsubmit = ev => { ev.preventDefault(); answer(true) }
  }
}

// One question per step, then a review. Answers survive switching conversations.
const drafts = new Map()

function questionSteps(form, id, who, questions, answer, chat) {
  if (!drafts.has(id)) drafts.set(id, { step: 0, picks: questions.map(() => ({ labels: [], other: false, text: '' })) })
  const d = drafts.get(id)
  const reply = i => [...d.picks[i].labels, d.picks[i].other ? d.picks[i].text.trim() : ''].filter(Boolean).join(', ')
  const answered = i => d.picks[i].other ? !!d.picks[i].text.trim() : d.picks[i].labels.length > 0
  const go = step => { d.step = step; draw(); form.querySelector('input:checked, input, button.primary')?.focus() }
  const finish = (allow, answers) => { drafts.delete(id); return answer(allow, answers) }

  function draw() {
    const i = d.step, review = i === questions.length, many = questions.length > 1
    const next = el('button', { className: 'primary', textContent: review ? 'Enviar respostas' : !many ? 'Responder' : i === questions.length - 1 ? 'Revisar' : 'Próxima' })
    next.disabled = !review && !answered(i)
    form.replaceChildren(
      el('div', { className: 'steps' }, el('strong', { textContent: many ? `${who} precisa de ${questions.length} decisões` : `${who} precisa de uma decisão` }),
        many ? el('span', { textContent: review ? 'Revisão' : `${i + 1} de ${questions.length}` }) : ''),
      review ? summary() : question(questions[i], d.picks[i], next, () => answered(i)),
      el('div', { className: 'row' },
        ...(i > 0 ? [el('button', { type: 'button', textContent: 'Voltar', onclick: () => go(i - 1) })] : []), next,
        el('button', { type: 'button', className: 'quiet', textContent: 'Responder no chat', title: 'Dispensa as perguntas para você responder escrevendo', onclick: () => finish(false).then(chat) })))
    form.scrollTop = 0
    form.onsubmit = ev => {
      ev.preventDefault()
      if (next.disabled) return
      if (review || !many) finish(true, Object.fromEntries(questions.map((q, n) => [q.question, reply(n)])))
      else go(i + 1)
    }
  }

  function summary() {
    return el('ol', { className: 'review' }, ...questions.map((q, n) => el('li', {}, el('span', { textContent: q.question }), el('b', { textContent: reply(n) }),
      el('button', { type: 'button', className: 'quiet', textContent: 'Alterar', ariaLabel: 'Alterar: ' + q.question, onclick: () => go(n) }))))
  }

  function question(q, pick, next, ok) {
    const type = q.multiSelect ? 'checkbox' : 'radio'
    const text = el('input', { type: 'text', value: pick.text, ariaLabel: 'Outra resposta', placeholder: 'Escreva a sua' })
    const other = el('input', { type, name: 'q', checked: pick.other })
    const inputs = q.options.map(o => el('input', { type, name: 'q', value: o.label, checked: pick.labels.includes(o.label) }))
    const save = () => {
      pick.labels = inputs.filter(x => x.checked).map(x => x.value)
      pick.other = other.checked; pick.text = text.value
      next.disabled = !ok()
    }
    text.oninput = () => { other.checked = true; save() }
    other.onchange = () => { save(); if (other.checked) text.focus() }
    inputs.forEach(x => { x.onchange = save })
    return el('fieldset', {}, el('legend', { textContent: q.question }), ...(q.multiSelect ? [el('small', { textContent: 'Pode marcar mais de uma' })] : []),
      ...q.options.map((o, n) => el('label', { className: 'option' }, inputs[n], el('span', {}, el('b', { textContent: o.label }), el('small', { textContent: o.description || '' })))),
      el('label', { className: 'option' }, other, el('span', {}, el('b', { textContent: 'Outra' }), text)))
  }
  draw()
}

function fail(e) { sendError = String(e); render() }

let refreshing = false
async function refresh() {
  if (!sid || refreshing) return
  refreshing = true
  // Not offset === 0: a new conversation has no transcript for a few seconds, and every poll would show the echoes again.
  const v = view, first = !loaded
  try {
    const [s, t] = await Promise.all([api.State(sid), api.Thread(sid, agent, offset)])
    if (v === view) {
      state = s; offset = t.offset; loaded = true
      if (offset > 0) nameNewSession()
      const mine = e => !agent && e.role === 'user' ? take(e) : []
      if (first) {
        t.entries.forEach(mine)
        append(t.entries)
        if (!agent) append(echoes)
      } else for (const e of t.entries) { // one by one: what comes after a message goes below it
        const read = mine(e)
        if (read.some(m => m.node?.isConnected)) read.forEach(m => markReceipt(m, true))
        else append([e])
      }
      echoes.forEach(m => markReceipt(m))
      render()
    }
  } catch (e) { fail(e) }
  refreshing = false
  if (v !== view) refresh()
}

// A new conversation is listed as "Nova conversa" until its transcript can name it.
let lastNaming = 0
async function nameNewSession() {
  const opt = [...$('sessions').options].find(o => o.value === sid)
  if (!opt || opt.text !== 'Nova conversa' || Date.now() - lastNaming < 10000) return
  lastNaming = Date.now()
  const found = (await api.Sessions()).find(x => x.id === sid)
  if (found) opt.text = found.title
}

// id is the conversation to open, the latest one if empty.
async function loadProject(dir, id = '') {
  if (projectDir && dir !== projectDir) {
    // What was being written stays with its project.
    unsent.set(projectDir, { text: $('text').value, attached })
    const kept = unsent.get(dir)
    $('text').value = kept?.text || ''; attached = kept?.attached || []; renderAttached()
  }
  // No conversation until the list arrives: the old one must not be read, or written to, in the new project.
  sid = ''; agent = ''; doc = ''; echoes = []; sendError = ''; state = { agents: [], pending: [] }; view++
  $('log').replaceChildren(); $('sessions').replaceChildren(); $('away').hidden = true
  closeFind()
  $('project').textContent = dir ? dir.split('/').pop() : 'Escolher projeto…'
  projectDir = dir; docs = []
  if (!dir) return
  render()
  refreshProjects().catch(() => {})
  await refreshTeam()
  refreshDocs(); refreshChanges()
  const list = await api.Sessions()
  if (dir !== projectDir) return
  $('sessions').replaceChildren(...list.map(s => new Option(s.title, s.id)))
  id ? showSession(id) : list.length ? openSession(list[0].id) : newSession()
  showAway().catch(() => {})
}

function showSession(id) {
  // Not listed: older than the latest ones, or too new to have a transcript.
  if (![...$('sessions').options].some(o => o.value === id)) $('sessions').prepend(new Option('Nova conversa', id))
  $('sessions').value = id
  openSession(id)
}

// --- Other projects go on working while this one is on screen
const unsent = new Map()
const PROJECT = { waiting: 'precisa de você', news: 'terminou', running: 'trabalhando' }

async function visit(dir, id) {
  if ($('projects').matches(':popover-open')) $('projects').hidePopover()
  $('inbox').close()
  if (dir && dir !== projectDir) {
    await api.OpenProject(dir)
    return loadProject(dir, id)
  }
  if (id && id !== sid) showSession(id)
}

async function refreshProjects() {
  const list = await api.Projects(sid)
  const others = list.filter(p => p.dir !== projectDir)
  const call = others.find(p => p.status === 'waiting') || others.find(p => p.status === 'news')
  $('project').className = call?.status || ''
  $('project').title = [projectDir, call ? `${call.dir.split('/').pop()}: ${PROJECT[call.status]}` : 'Trocar de projeto'].filter(Boolean).join('\n')
  const count = list.reduce((n, p) => n + p.count, 0)
  $('inboxopen').hidden = !count
  $('inboxopen').lastElementChild.textContent = count
  const nav = $('projectlist'), key = JSON.stringify([projectDir, list])
  if (nav.dataset.key === key) return // rebuilding would drop keyboard focus
  const focused = [...nav.children].find(b => b === document.activeElement)?.dataset.dir
  nav.dataset.key = key
  nav.replaceChildren(...list.map(p => {
    const b = el('button', { type: 'button', title: p.dir, onclick: () => visit(p.dir, p.sid).catch(fail) },
      el('b', {}, el('i', { className: 'dot ' + p.status }), el('span', { textContent: p.dir.split('/').pop() }), el('span', { className: p.status, textContent: PROJECT[p.status] || '' })),
      el('small', { textContent: p.dir }))
    b.dataset.dir = p.dir
    if (p.dir === projectDir) b.setAttribute('aria-current', 'true')
    return b
  }))
  if (focused) [...nav.children].find(b => b.dataset.dir === focused)?.focus()
}
setInterval(() => refreshProjects().catch(() => {}), 3000)

// --- Images open large over the window, with zoom by wheel, click, buttons or keys
document.addEventListener('click', e => {
  const img = e.target.closest?.('.md img, .files img')
  if (img && !img.closest('a')) openImage(img)
})
document.addEventListener('keydown', e => {
  if ((e.key === 'Enter' || e.key === ' ') && e.target.matches?.('.md img')) { e.preventDefault(); openImage(e.target) }
})
const picture = $('viewer').querySelector('img'), frame = $('viewer').firstElementChild
let zoom = null // width now and wanted, the limits, and the part of the image (u, v) kept at a point of the window (x, y)
function openImage(from) {
  if (!from.naturalWidth) return // did not load
  picture.src = from.src; picture.alt = from.alt
  $('viewer').showModal()
  frame.focus()
  const real = from.naturalWidth, fit = Math.min(real, frame.clientWidth, frame.clientHeight * real / from.naturalHeight)
  zoom = { real, fit, max: Math.max(real * 4, fit * 8), width: fit, goal: fit, x: -1, y: -1, u: .5, v: .5, moving: false }
  drawZoom(fit)
}
function drawZoom(width) {
  zoom.width = width
  picture.style.width = width + 'px'
  const r = picture.getBoundingClientRect()
  frame.scrollLeft += r.left + zoom.u * r.width - zoom.x
  frame.scrollTop += r.top + zoom.v * r.height - zoom.y
  $('zoomfit').textContent = Math.round(100 * width / zoom.real) + '%'
}
// zoomBy goes smoothly to the new size, around a point or the middle of the window.
function zoomBy(factor, x = innerWidth / 2, y = innerHeight / 2) {
  if (!zoom) return
  zoom.goal = Math.max(zoom.fit, Math.min(zoom.max, zoom.goal * factor))
  // The same point again keeps its part of the image, even if it could not be held while the image was small.
  if (x !== zoom.x || y !== zoom.y) {
    const r = picture.getBoundingClientRect()
    Object.assign(zoom, { x, y, u: (x - r.left) / r.width, v: (y - r.top) / r.height })
  }
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return drawZoom(zoom.goal)
  if (zoom.moving) return
  zoom.moving = true
  const z = zoom, step = () => {
    if (zoom !== z) return // closed, or another image
    const left = z.goal - z.width
    z.moving = Math.abs(left) > .5
    drawZoom(z.moving ? z.width + left * .22 : z.goal)
    if (z.moving) requestAnimationFrame(step)
  }
  requestAnimationFrame(step)
}
const STEP = 1.4
frame.addEventListener('wheel', e => {
  e.preventDefault()
  const pixels = e.deltaY * (e.deltaMode === 1 ? 30 : e.deltaMode === 2 ? 300 : 1)
  zoomBy(Math.exp(-Math.max(-120, Math.min(120, pixels)) * .002), e.clientX, e.clientY)
}, { passive: false })
let drag = null, dragged = false
picture.onpointerdown = e => { if (e.button === 0) { drag = { x: e.clientX, y: e.clientY }; dragged = false; picture.setPointerCapture(e.pointerId) } }
picture.onpointermove = e => {
  if (!drag || (!dragged && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 5)) return
  dragged = true; picture.classList.add('dragging')
  frame.scrollBy(drag.x - e.clientX, drag.y - e.clientY)
  drag = { x: e.clientX, y: e.clientY }
  if (zoom) zoom.x = -1 // another part of the image is there now
}
picture.onpointerup = picture.onpointercancel = () => { drag = null; picture.classList.remove('dragging') }
picture.onclick = e => { if (!dragged) zoomBy(STEP, e.clientX, e.clientY); dragged = false }
frame.onclick = e => { if (e.target === frame) $('viewer').close() }
$('zoomin').onclick = () => zoomBy(STEP)
$('zoomout').onclick = () => zoomBy(1 / STEP)
$('zoomfit').onclick = () => zoomBy(0)
$('viewerclose').onclick = () => $('viewer').close()
$('viewer').onkeydown = e => {
  const factor = { '+': STEP, '=': STEP, '-': 1 / STEP, 0: 0 }[e.key]
  if (factor !== undefined) { e.preventDefault(); zoomBy(factor) }
}
$('viewer').onclick = e => { if (e.target === $('viewer')) $('viewer').close() }
$('viewer').onclose = () => { zoom = null; picture.removeAttribute('src'); picture.style.width = '' }

// --- Inbox: what waits for the user in all projects, answered without leaving this one
function openInbox() {
  $('inbox').showModal()
  return refreshInbox()
}
$('inboxopen').onclick = () => openInbox().catch(fail)
$('inbox').querySelector('header button').onclick = () => $('inbox').close()
$('inbox').onclick = e => {
  if (e.target === $('inbox')) return $('inbox').close()
  const a = e.target.closest('a')
  if (!a) return
  e.preventDefault() // following a link would replace the app itself
  if (/^(https?|mailto):/.test(a.getAttribute('href'))) window.runtime.BrowserOpenURL(a.href)
}
setInterval(() => { if ($('inbox').open) refreshInbox().catch(() => {}) }, 2000)

let inboxCall = 0
async function refreshInbox() {
  const call = ++inboxCall, items = await api.Inbox()
  if (call !== inboxCall) return // a later one knows better
  const list = $('inboxlist'), old = new Map([...list.children].map(x => [x.dataset.sid, x]))
  const cards = items.map(g => {
    const key = JSON.stringify([g.request?.id, g.at, g.held, g.queued, g.title]), before = old.get(g.sid)
    if (before?.dataset.key === key) { // untouched: keeps what is being answered
      before.querySelector('.state').textContent = inboxState(g)
      return before
    }
    const card = inboxCard(g), typed = before?.querySelector('textarea'), field = card.querySelector('textarea')
    card.dataset.sid = g.sid; card.dataset.key = key
    if (typed && field) { field.value = typed.value; card.refocus = typed === document.activeElement }
    return card
  })
  // Only what changed is moved: putting a card back in place would drop its focus and scroll.
  for (const x of [...list.children]) if (!cards.includes(x)) x.remove()
  cards.forEach((x, i) => { if (list.children[i] !== x) list.insertBefore(x, list.children[i] || null) })
  for (const x of cards) if (x.refocus) { x.refocus = false; x.querySelector('textarea').focus() }
  $('inboxempty').hidden = items.length > 0
  refreshProjects().catch(() => {})
}

const inboxState = g => [g.request ? 'precisa de você' : g.failed ? 'parou com erro' : g.news ? g.boss + ' respondeu' : 'fila parada', g.at ? ago(g.at) : ''].filter(Boolean).join(' · ')

function inboxCard(g) {
  const r = g.request, card = el('article'), fault = el('p', { className: 'fault', role: 'alert', hidden: true })
  const act = async call => {
    fault.hidden = true
    try { await call } catch (e) { fault.textContent = String(e); fault.hidden = false; return false }
    await refreshInbox()
    return true
  }
  const go = () => visit(g.project, g.sid).catch(fail)
  const state = r ? 'waiting' : g.failed ? 'failed' : ''
  card.append(el('header', {}, el('b', { textContent: base(g.project) }), el('span', { textContent: g.title, title: g.title }),
    el('i', { className: 'state ' + state, textContent: inboxState(g) }),
    el('button', { type: 'button', textContent: 'Abrir conversa', onclick: go })))
  if (g.html) {
    const t = el('template', { innerHTML: g.html }) // already made safe by Goldmark
    // Images are only served for the project on screen.
    for (const img of t.content.querySelectorAll('img')) img.replaceWith(`[imagem: ${img.alt || 'abra a conversa para ver'}]`)
    codeCopies(t.content)
    card.append(el('div', { className: 'md', tabIndex: 0 }, t.content))
  }
  if (r) {
    const form = el('form', { className: 'request', ariaLabel: 'Pedido do agente' })
    requestForm(form, r, g.who, (allow, answers = {}) => act(api.Answer(g.sid, r.id, allow, answers)), () => go().then(() => $('text').focus()))
    card.append(form)
  } else if (g.news) {
    const text = el('textarea', { rows: 1, placeholder: 'Responder', ariaLabel: `Responder em ${base(g.project)}` })
    const form = el('form', { className: 'row reply' }, text, el('button', { className: 'primary', textContent: 'Enviar' }),
      el('button', { type: 'button', textContent: 'Já vi', title: 'Tira das pendências', onclick: () => act(api.Seen(g.sid)) }))
    let sending = false
    form.onsubmit = async e => {
      e.preventDefault()
      const message = text.value.trim()
      if (!message || sending) return
      sending = true
      // Emptied first: the next answer may already be in the card that replaces this one.
      text.value = ''
      if (!await act(api.Reply(g.sid, g.project, message))) text.value = message
      sending = false
    }
    text.onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); form.requestSubmit() } }
    card.append(form)
  }
  if (g.held) card.append(el('div', { className: 'queue' }, el('span', { textContent: `Fila com ${g.queued} parada: ${g.held}` }),
    el('button', { type: 'button', textContent: 'Continuar', title: 'Envia a próxima da fila', onclick: () => act((async () => { await api.Seen(g.sid); await api.SendQueued(g.sid) })()) })))
  card.append(fault)
  return card
}

let notice = null
function showNotice(n) {
  notice = n
  $('notice').hidden = !n
  if (!n) return
  const [title, body] = $('notice').firstElementChild.children
  title.textContent = n.title; body.textContent = n.body
}
$('notice').firstElementChild.onclick = () => visit(notice.project, notice.sid).catch(fail)
$('notice').lastElementChild.onclick = () => showNotice(null)
window.runtime.EventsOn('notice', n => {
  if (n.sid !== sid) showNotice(n)
  refreshProjects().catch(() => {})
})

function newSession() {
  const id = crypto.randomUUID()
  $('sessions').prepend(new Option('Nova conversa', id))
  $('sessions').value = id
  openSession(id)
  $('text').focus()
}

// projectPath turns a link into a path inside the project, relative to the document it is in.
function projectPath(href, from) {
  if (href.startsWith(projectDir + '/')) { href = href.slice(projectDir.length); from = '' }
  try { return decodeURIComponent(new URL(href, 'http://x/' + from).pathname.slice(1)) } catch { return '' }
}

// richText prepares HTML already made safe by Goldmark: images come from the project or the attachments folder, and paths of known documents become links.
function richText(html, from) {
  const t = el('template', { innerHTML: html })
  for (const img of t.content.querySelectorAll('img')) {
    const path = projectPath(img.getAttribute('src'), from), attachment = path.split('/claude-agents/attachments/')[1]
    img.src = (attachment ? '/attachment/' : '/project/') + (attachment || path).split('/').map(encodeURIComponent).join('/')
    if (!img.closest('a')) { img.tabIndex = 0; img.role = 'button'; img.title = 'Ampliar' }
  }
  for (const c of t.content.querySelectorAll('code')) {
    if (!c.closest('a, pre') && docs.some(d => d.path === c.textContent)) {
      const a = el('a', { href: '/' + c.textContent.split('/').map(encodeURIComponent).join('/') })
      c.replaceWith(a); a.append(c)
    }
  }
  codeCopies(t.content)
  return t.content
}

function codeCopies(html) {
  for (const pre of html.querySelectorAll('pre')) {
    const box = el('div', { className: 'code' })
    pre.replaceWith(box)
    box.append(pre, copyButton('Copiar código', () => pre.textContent.replace(/\n$/, '')))
  }
}

$('log').onclick = $('doc').onclick = e => {
  const a = e.target.closest('a')
  if (!a) return
  e.preventDefault() // following a link would replace the app itself
  const href = a.getAttribute('href')
  if (/^(https?|mailto):/.test(href)) return window.runtime.BrowserOpenURL(a.href)
  const path = projectPath(href, doc)
  if (path !== doc && docs.some(d => d.path === path)) openDoc(path)
}

async function openDoc(path) {
  if (path === CHANGES) return openChanges()
  try {
    const html = await api.ReadDoc(path)
    const top = path === doc ? $('doc').scrollTop : 0
    doc = path; $('bottom').hidden = true
    $('doc').replaceChildren(richText(html, path))
    if (/(^|\/)backlog\.md$/i.test(path)) addAskButtons()
    render(); renderDocs()
    $('doc').scrollTop = top
  } catch (e) { fail(e) }
}

async function refreshDocs() {
  const dir = projectDir, list = dir ? await api.Docs() : []
  if (dir !== projectDir) return
  const updated = path => list.find(d => d.path === path)?.updated
  const changed = doc && updated(doc) && updated(doc) !== docs.find(d => d.path === doc)?.updated
  docs = list
  renderDocs()
  if (changed) openDoc(doc) // an agent edited what is on screen
}

// --- Uncommitted changes, shown in the same place as a document
const CHANGES = ':changes'
let changes = [], changesKey = ''

async function refreshChanges() {
  const dir = projectDir, list = dir ? await api.Changes() : []
  if (dir !== projectDir) return
  const key = dir + JSON.stringify(list)
  if (key === changesKey) return
  changesKey = key; changes = list
  const sum = k => list.reduce((n, c) => n + c[k], 0)
  $('changes').hidden = !list.length && doc !== CHANGES
  $('changes').lastElementChild.replaceChildren(`${list.length} ${list.length === 1 ? 'arquivo' : 'arquivos'} `, ...counts(sum('added'), sum('removed')))
  if (doc === CHANGES) renderChanges()
}

const counts = (added, removed) => [added && el('span', { className: 'add', textContent: `+${added} ` }), removed && el('span', { className: 'del', textContent: `−${removed}` })].filter(Boolean)

function openChanges() {
  doc = CHANGES; $('bottom').hidden = true
  $('doc').replaceChildren()
  renderChanges(); render(); renderDocs()
  $('doc').scrollTop = 0
}

function renderChanges() {
  const top = $('doc').scrollTop
  const old = new Map([...$('doc').querySelectorAll('.file')].map(d => [d.dataset.path, d]))
  const groups = Map.groupBy(changes, c => c.path.includes('/') ? c.path.split('/')[0] : 'raiz')
  const nodes = [...groups].flatMap(([dir, files]) => [el('h2', { textContent: `${dir} (${files.length})` }), ...files.map(c => {
    const key = JSON.stringify(c), before = old.get(c.path)
    if (before?.dataset.key === key) return before // untouched: keeps its diff and scroll
    const pre = el('pre')
    const load = () => api.DiffLines(c.path).then(lines => pre.replaceChildren(...diffLines(lines)), fail)
    const d = el('details', { className: 'file', open: !!before?.open },
      el('summary', {}, el('span', { textContent: dir === 'raiz' ? c.path : c.path.slice(dir.length + 1) }),
        ...(c.status === 'new' ? [el('span', { className: 'add', textContent: 'novo' })] : c.status === 'deleted' ? [el('span', { className: 'del', textContent: 'removido' })] : []),
        ...counts(c.added, c.removed)), pre)
    d.dataset.path = c.path; d.dataset.key = key
    d.ontoggle = () => { if (d.open && !pre.childNodes.length) load() }
    return d
  })])
  $('doc').replaceChildren(...(nodes.length ? nodes : [el('p', { textContent: 'Tudo commitado.' })]))
  $('doc').scrollTop = top
}

function diffLines(lines) {
  if (!lines.length) return [el('span', { textContent: 'Sem texto para comparar (arquivo binário, vazio ou já commitado).' })]
  return lines.map(l => el('span', { className: l.kind }, ...l.parts.map(p => p.class ? el('i', { className: p.class, textContent: p.text }) : p.text)))
}
$('changes').onclick = openChanges
setInterval(() => refreshChanges().catch(() => {}), 5000)

function renderDocs() {
  doc === CHANGES ? $('changes').setAttribute('aria-current', 'true') : $('changes').removeAttribute('aria-current')
  $('docs').hidden = !docs.length
  const nav = $('doclist'), key = docs.map(d => d.path).join('\n')
  if (nav.dataset.key !== key) { // rebuild only when the files or their order change
    const opened = new Set([...nav.querySelectorAll('details[open]')].map(d => d.dataset.dir))
    const focused = nav.contains(document.activeElement) ? document.activeElement.dataset.path : ''
    const groups = new Map([['', []]])
    for (const { path } of docs) {
      const dir = path.includes('/') ? path.split('/')[0] : ''
      const b = el('button', { type: 'button', title: path, onclick: () => openDoc(path) },
        el('span', { textContent: path.slice(dir ? dir.length + 1 : 0).replace(/\.md$/i, '') }), el('time'))
      b.dataset.path = path
      groups.has(dir) ? groups.get(dir).push(b) : groups.set(dir, [b])
    }
    nav.replaceChildren(...groups.get(''), ...[...groups].filter(([dir]) => dir).sort(([a], [b]) => a.localeCompare(b)).map(([dir, files]) => {
      const d = el('details', { open: opened.has(dir) }, el('summary', { textContent: `${dir} (${files.length})` }), ...files)
      d.dataset.dir = dir
      return d
    }))
    nav.dataset.key = key
    if (focused) nav.querySelector(`[data-path="${CSS.escape(focused)}"]`)?.focus()
  }
  for (const b of nav.querySelectorAll('button')) {
    b.lastChild.textContent = ago(docs.find(d => d.path === b.dataset.path).updated)
    b.dataset.path === doc ? b.setAttribute('aria-current', 'true') : b.removeAttribute('aria-current')
  }
}
setInterval(() => refreshDocs().catch(() => {}), 5000)

$('projects').onbeforetoggle = e => {
  if (e.newState !== 'open') return
  const r = $('project').getBoundingClientRect()
  $('projects').style.left = r.left + 'px'; $('projects').style.top = r.bottom + 4 + 'px'
  refreshProjects().catch(fail)
}
$('pick').onclick = () => {
  $('projects').hidePopover()
  api.PickProject().then(dir => { if (dir !== projectDir) return loadProject(dir) }).catch(fail)
}
$('sessions').onchange = e => openSession(e.target.value)
$('new').onclick = newSession
$('bignew').onclick = newSession
$('bigclose').onclick = () => { bigDismissed.add(sid); render() }
$('back').onclick = () => open('')
$('bottom').onclick = scrollToEnd
// Only moving up counts as leaving the end: the log also gets shorter by itself when a notice appears below it.
let lastTop = 0
$('log').onscroll = () => {
  const top = $('log').scrollTop
  if (doc || isAtEnd()) $('bottom').hidden = true
  else if (top < lastTop) $('bottom').hidden = false
  lastTop = top
}
// The log shrinks when the window or the message box changes size: stay at the end if we were there.
new ResizeObserver(() => { if ($('bottom').hidden) scrollToEnd() }).observe($('log'))
document.onkeydown = e => {
  if ($('settingsbox').open || $('viewer').open || $('palette').open || $('inbox').open || $('projects').matches(':popover-open')) return
  if (e.key === 'Escape' && !$('find').hidden) return closeFind()
  // No Close item in the Window menu: ⌘W does what the red button does.
  if (mac && e.metaKey && e.key === 'w') { e.preventDefault(); return window.runtime.Hide() }
  if (mod(e) && e.key === 'f' && sid) { e.preventDefault(); return openFind() }
  if (mod(e) && e.key === 'k' && projectDir) { e.preventDefault(); return openPalette() }
  if (mod(e) && e.key === 'i' && projectDir) { e.preventDefault(); return openInbox() }
  if (mod(e) && e.key === ',') { e.preventDefault(); return openSettings().catch(fail) }
  if (e.key === 'Escape' && (agent || doc)) open('')
  if (!mod(e) || !sid) return
  if (e.key === 'n') { e.preventDefault(); newSession() }
  const t = threads()[e.key - 1] // ⌘1 is the PM, ⌘2 the first agent
  if (t) { e.preventDefault(); open(t.id) }
}
$('text').oninput = render

// --- ⌘K: go to a project, conversation, agent or document by typing part of its name
let places = [], found = [], picked = 0
const plain = s => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const base = dir => dir.split('/').pop()

function openPalette() {
  const here = projectDir
  const set = (list, others) => {
    places = [
      ...threads().filter(a => a.id !== agent || doc).map(a => ({ kind: 'Agente', name: a.id ? `${a.type}: ${a.description}` : a.type, go: () => open(a.id) })),
      ...list.filter(p => p.dir !== here).map(p => ({ kind: 'Projeto', name: base(p.dir), note: PROJECT[p.status], go: () => visit(p.dir, p.sid) })),
      ...[...$('sessions').options].filter(o => o.value !== sid).map(o => ({ kind: 'Conversa', name: o.text, go: () => visit(here, o.value) })),
      { kind: 'Tela', name: 'Pendências', go: openInbox },
      ...($('changes').hidden ? [] : [{ kind: 'Documento', name: 'Mudanças não commitadas', go: openChanges }]),
      ...docs.map(d => ({ kind: 'Documento', name: d.path, go: () => openDoc(d.path) })),
      ...Object.entries(others).flatMap(([dir, sessions]) => sessions.map(s => ({ kind: 'Conversa', name: s.title, note: base(dir), go: () => visit(dir, s.id) }))),
    ]
    filterPalette()
  }
  $('palettetext').value = ''; picked = 0
  $('palette').showModal()
  set([], {})
  // The other projects take a moment to read: what is at hand shows first.
  Promise.all([api.Projects(sid), api.OtherSessions()]).then(([list, others]) => { if ($('palette').open && here === projectDir) set(list, others) }).catch(fail)
}

function filterPalette() {
  const words = plain($('palettetext').value).split(/\s+/).filter(Boolean)
  found = places.filter(p => { const text = plain([p.kind, p.name, p.note].join(' ')); return words.every(w => text.includes(w)) }).slice(0, 60)
  picked = Math.max(0, Math.min(picked, found.length - 1))
  $('palettelist').replaceChildren(...found.map((p, i) => el('div', { id: 'place' + i, role: 'option', onclick: () => goPlace(i) },
    el('b', { textContent: p.name, title: p.name }), el('small', { textContent: [p.note, p.kind].filter(Boolean).join(' · ') }))),
    ...(found.length ? [] : [el('p', { textContent: 'Nada encontrado' })]))
  markPlace()
}
function markPlace() {
  [...$('palettelist').children].forEach((x, i) => { if (found.length) x.ariaSelected = String(i === picked) })
  $('palettetext').setAttribute('aria-activedescendant', found.length ? 'place' + picked : '')
  $('palettelist').children[picked]?.scrollIntoView({ block: 'nearest' })
}
function goPlace(i) {
  const p = found[i]
  if (!p) return
  $('palette').close()
  Promise.resolve(p.go()).catch(fail)
}
$('jump').onclick = () => projectDir && openPalette()
$('palettetext').oninput = () => { picked = 0; filterPalette() }
$('palettetext').onkeydown = e => {
  const step = { ArrowDown: 1, ArrowUp: -1 }[e.key]
  if (step && found.length) { e.preventDefault(); picked = (picked + step + found.length) % found.length; markPlace() }
  if (e.key === 'Enter' && !e.isComposing) { e.preventDefault(); goPlace(picked) }
}
$('palette').onclick = e => { if (e.target === $('palette')) $('palette').close() }

// --- ⌘F: the web view has no find of its own
let hits = [], hit = -1
function openFind() {
  $('find').hidden = false
  $('findtext').select()
  if ($('findtext').value) search()
}
function closeFind() {
  if ($('find').hidden) return
  $('find').hidden = true
  clearMarks()
}
function clearMarks() {
  for (const m of document.querySelectorAll('mark.hit')) {
    const parent = m.parentNode
    m.replaceWith(m.textContent)
    parent.normalize()
  }
  hits = []; hit = -1
  $('findcount').textContent = ''
}
function search() {
  clearMarks()
  const q = $('findtext').value.trim().toLowerCase()
  if (!q) return
  const walk = document.createTreeWalker(doc ? $('doc') : $('log'), NodeFilter.SHOW_TEXT), nodes = []
  while (walk.nextNode()) nodes.push(walk.currentNode)
  for (let node of nodes) {
    const text = node.data.toLowerCase()
    for (let i = text.indexOf(q), from = 0; i >= 0; i = text.indexOf(q, from)) {
      const match = node.splitText(i - from)
      node = match.splitText(q.length)
      const m = el('mark', { className: 'hit' })
      match.replaceWith(m); m.append(match); hits.push(m)
      from = i + q.length
    }
  }
  goTo(hits.length - 1) // the latest first, as the conversation is read from the end
}
function goTo(i) {
  hits[hit]?.classList.remove('now')
  hit = hits.length ? (i + hits.length) % hits.length : -1
  const m = hits[hit]
  if (m) {
    m.classList.add('now')
    for (let d = m.closest('details'); d; d = d.parentElement.closest('details')) d.open = true
    m.scrollIntoView({ block: 'center' })
  }
  $('findcount').textContent = hits.length ? `${hit + 1} de ${hits.length}` : 'nada'
}
$('findtext').oninput = search
$('findtext').onkeydown = e => {
  if (e.key === 'Enter') { e.preventDefault(); goTo(hit + (e.shiftKey ? -1 : 1)) }
  if (e.key === 'Escape') { e.stopPropagation(); closeFind() }
}
$('findprev').onclick = () => goTo(hit - 1)
$('findnext').onclick = () => goTo(hit + 1)
$('findclose').onclick = closeFind
$('findopen').onclick = () => sid && openFind()

// Agents do not see the user's conversation, only what the PM writes to them: files travel as paths they can open.
const ATTACHED = '[Anexos: abra com a ferramenta Read e repasse o caminho ao agente que precisar ver]'
const MAX_MB = 20

function fileItem(path, ...extra) {
  const file = path.split('/').pop(), name = file.replace(/^\d{8}-\d{6}-\d+-/, '')
  const image = /\.(png|jpe?g|gif|webp|svg)$/i.test(file)
  return el('li', { title: name }, ...(image ? [el('img', { src: '/attachment/' + encodeURIComponent(file), alt: name })] : []), el('span', { textContent: name }), ...extra)
}

function messageBody(text) {
  const [message, files] = text.split(ATTACHED)
  const body = el('div', { className: 'body', textContent: message.trim() })
  if (files) body.append(el('ul', { className: 'files' }, ...files.trim().split('\n').map(p => fileItem(p))))
  return body
}

function renderAttached() {
  $('attached').hidden = !attached.length
  $('attached').replaceChildren(...attached.map(path => {
    const remove = el('button', { type: 'button', textContent: '×', ariaLabel: 'Remover anexo', onclick: () => { attached = attached.filter(p => p !== path); renderAttached(); render(); $('text').focus() } })
    return fileItem(path, remove)
  }))
}

const toBase64 = file => new Promise((ok, no) => {
  const r = new FileReader()
  r.onload = () => ok(r.result.slice(r.result.indexOf(',') + 1))
  r.onerror = () => no(`Não consegui ler "${file.name}". Pastas não podem ser anexadas.`)
  r.readAsDataURL(file)
})

async function attach(files) {
  sendError = ''
  for (const f of [...files]) {
    uploading++; render()
    try {
      if (f.size > MAX_MB << 20) throw `"${f.name}" passa de ${MAX_MB} MB.`
      attached.push(await api.SaveAttachment(f.name, f.size ? await toBase64(f) : ''))
    } catch (e) { sendError = String(e) }
    uploading--
  }
  renderAttached(); render()
  $('text').focus()
}

$('attach').onclick = () => $('files').click()
$('files').onchange = async e => { await attach(e.target.files); e.target.value = '' }
document.onpaste = async e => {
  if ($('inbox').open) return // files go only with the message box
  // Text copied from some apps also carries a picture of itself: text wins.
  if (e.clipboardData.getData('text/plain')) return
  e.preventDefault()
  if (e.clipboardData.files.length) return attach(e.clipboardData.files)
  // The web view does not always see prints or files copied in Finder or a file manager: ask the system.
  uploading++; render()
  try {
    const path = await api.PasteClipboard()
    if (path) { attached.push(path); renderAttached(); $('text').focus() }
  } catch (err) { sendError = String(err) }
  uploading--; render()
}
document.ondragover = e => { e.preventDefault(); document.body.classList.toggle('dropping', e.dataTransfer.types.includes('Files')) }
document.ondragleave = e => { if (!e.relatedTarget) document.body.classList.remove('dropping') }
document.ondrop = e => { e.preventDefault(); document.body.classList.remove('dropping'); if (!$('inbox').open) attach(e.dataTransfer.files) }
$('text').onkeydown = e => {
  if (e.key === 'Enter' && mod(e) && canQueue() && !e.isComposing) { e.preventDefault(); return submit(enqueueText) }
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); $('composer').requestSubmit() }
}
$('composer').onsubmit = e => { e.preventDefault(); submit(sendText) }
$('enqueue').onclick = () => submit(enqueueText)
async function submit(send) {
  if ($('send').disabled) return
  const text = [$('text').value.trim(), attached.length ? [ATTACHED, ...attached].join('\n') : ''].filter(Boolean).join('\n\n')
  const dir = projectDir
  if (!await send(text)) return
  if (dir !== projectDir) return unsent.delete(dir) // changed while it was being sent
  $('text').value = ''
  attached = []; renderAttached()
  $('send').disabled = true
}

async function enqueueText(text) {
  sendError = ''
  try { await api.Enqueue(sid, text); refresh(); return true } catch (e) { fail(e) }
}

async function sendText(text) {
  sendError = ''
  const echo = { role: 'user', text, at: Date.now() }, to = sid, list = echoes
  list.push(echo) // before sending: the PM may read it before the call returns
  try {
    await api.Send(to, text)
    if (to !== sid) return true
    if (agent || doc) open('')
    else if (echoes.includes(echo) && !echo.node?.isConnected) append([echo])
    refresh()
    return true
  } catch (err) {
    if (list.includes(echo)) list.splice(list.indexOf(echo), 1)
    echo.node?.remove()
    fail(err)
  }
}

function resetText(ms) {
  const left = Math.ceil((ms - Date.now()) / 60000)
  if (!ms) return ''
  if (left <= 0) return 'resetando…'
  const d = new Date(ms), time = d.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  if (left < 1440) return `reseta ${time} · ${left < 60 ? left + ' min' : `${Math.floor(left / 60)}h${String(left % 60).padStart(2, '0')}`}`
  return `reseta ${d.toLocaleDateString('pt-BR', { weekday: 'short', day: '2-digit', month: '2-digit' })} ${time}`
}

// --- Welcome: install Claude Code, sign in, pick a project
let busySetup = ''
async function start() {
  const s = await api.Setup()
  if (s.claude && s.loggedIn && s.project) { $('welcome').hidden = true; return loadProject(s.project) }
  $('welcome').hidden = false
  const step = (id, done, ready, text, label, action) => {
    const li = $(id), b = li.querySelector('button')
    li.className = done ? 'done' : ready ? '' : 'later'
    li.querySelector('small').textContent = text
    b.hidden = done || !ready
    b.textContent = busySetup === id ? label[1] : label[0]
    b.disabled = !!busySetup
    b.className = ready && !done ? 'primary' : ''
    b.onclick = () => run(id, action)
  }
  step('stepclaude', !!s.claude, true, s.claude ? `Versão ${s.claude} encontrada` : 'O instalador oficial da Anthropic, na sua pasta de usuário. Leva cerca de um minuto.',
    ['Instalar', 'Instalando…'], () => api.InstallClaude())
  step('steplogin', s.loggedIn, !!s.claude, s.loggedIn ? 'Conectado' : 'Abre o Terminal para entrar com a conta do Claude (Pro, Max ou Console). Volte aqui depois.',
    ['Entrar', 'Aguardando o login…'], async () => { await api.Login(); await waitFor(x => x.loggedIn) })
  step('stepproject', !!s.project, s.loggedIn, s.project || 'A pasta onde você trabalha com o Claude Code.',
    ['Escolher pasta', 'Escolhendo…'], () => api.PickProject())
}
const waitFor = async ok => { for (let i = 0; i < 200; i++) { if (ok(await api.Setup())) return; await new Promise(r => setTimeout(r, 3000)) } }
async function run(id, action) {
  busySetup = id; $('welcomeerror').hidden = true
  await start()
  try { await action() } catch (e) { $('welcomeerror').textContent = String(e); $('welcomeerror').hidden = false }
  busySetup = ''
  await start()
}

// --- New version of the app
let updating = false
async function refreshUpdate() {
  const v = await api.NewVersion()
  $('update').hidden = !v
  $('update').firstElementChild.textContent = updating ? `Baixando a versão ${v}…` : `Versão ${v} disponível`
  $('updateyes').disabled = updating
}
$('updateyes').onclick = async () => {
  updating = true; sendError = ''
  refreshUpdate()
  // The app closes and opens again: what was not sent yet must survive.
  const keep = () => localStorage.setItem('draft', JSON.stringify({ text: $('text').value, attached }))
  const timer = setInterval(keep, 200)
  keep()
  try { await api.Update() } catch (e) {
    clearInterval(timer); localStorage.removeItem('draft'); updating = false
    fail(e); refreshUpdate()
  }
}
const draft = JSON.parse(localStorage.getItem('draft') || 'null')
localStorage.removeItem('draft')
if (draft) { $('text').value = draft.text; attached = draft.attached; renderAttached() }

async function refreshUsage() {
  refreshUpdate().catch(() => {})
  const u = await api.Usage()
  $('muted').hidden = await api.CanNotify()
  if (!u.session) return
  $('limits').title = 'Atualizado às ' + new Date(u.updated).toLocaleTimeString('pt-BR')
  $('limits').replaceChildren(...[['Sessão', u.session], ['Semana', u.week]].filter(([, l]) => l).map(([name, l]) =>
    el('div', { className: l.percent >= 80 ? 'high' : '' },
      el('p', {}, el('span', {}, name + ' ', el('b', { textContent: l.percent + '%' })), el('span', { textContent: resetText(l.resetsAt) })),
      el('div', { className: 'bar-track' }, el('i', { style: `width: ${Math.min(l.percent, 100)}%` })))))
}
setInterval(() => refreshUsage().catch(() => {}), 5000)

// Notifications are only sent while the window is not in use.
onfocus = () => { api.SetFocused(true); showAway().catch(() => {}) }
onblur = () => { api.SetFocused(false); localStorage.setItem('seenAt', Date.now()) }
setInterval(markSeen, 5000)
$('inviteyes').onclick = $('propose').onclick = proposeTeam
$('inviteno').onclick = () => { localStorage.setItem(inviteKey(), '1'); render() }
$('settings').onclick = () => openSettings().catch(fail)

// Look: kept in the page, it matters only to this window. Applied at load, before anything is drawn.
function applyLooks() {
  document.documentElement.style.colorScheme = localStorage.getItem('theme') || ''
  document.documentElement.style.setProperty('--text-zoom', localStorage.getItem('textsize') || '1')
}
applyLooks()
for (const id of ['theme', 'textsize']) {
  $(id).value = localStorage.getItem(id) || ''
  $(id).onchange = e => { e.target.value ? localStorage.setItem(id, e.target.value) : localStorage.removeItem(id); applyLooks() }
}
$('limitedauto').onclick = async () => {
  try { await api.SaveSettings({ ...await api.Settings(), autoResume: true }); autoResume = true; render() } catch (e) { fail(e) }
}
api.Version().then(v => { $('version').textContent = 'Maestro ' + v })
api.Settings().then(s => { autoResume = s.autoResume })
api.SetFocused(document.hasFocus())
window.runtime.EventsOn('open', (id, dir) => visit(dir, id).catch(fail)) // a notification was clicked
start().catch(fail)
setInterval(refresh, 1000)

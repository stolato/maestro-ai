import { acceptCompletion, autocompletion, closeBrackets, closeBracketsKeymap, closeCompletion, completeAnyWord, completionStatus, moveCompletionSelection, startCompletion } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, foldGutter, foldKeymap, indentOnInput, indentUnit, LanguageDescription, syntaxHighlighting } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import { Chunk, diff, MergeView } from '@codemirror/merge'
import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState, type Extension, RangeSetBuilder, StateEffect, StateField, Text, Transaction } from '@codemirror/state'
import { Decoration, drawSelection, dropCursor, EditorView, gutter, GutterMarker, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, rectangularSelection, ViewPlugin, type ViewUpdate, WidgetType } from '@codemirror/view'
import { tagHighlighter, tags as t } from '@lezer/highlight'

// The same groups as tokenClass, in highlight.go; style.css gives each one a color.
const colors = tagHighlighter([
  { tag: t.comment, class: 't-com' },
  { tag: [t.keyword, t.meta], class: 't-key' },
  { tag: [t.string, t.special(t.string), t.regexp, t.attributeValue], class: 't-str' },
  { tag: [t.number, t.bool, t.null, t.atom], class: 't-num' },
  { tag: [t.typeName, t.className, t.namespace], class: 't-type' },
  { tag: [t.function(t.variableName), t.function(t.propertyName), t.standard(t.variableName)], class: 't-fn' },
  { tag: [t.tagName, t.attributeName, t.definition(t.propertyName), t.definition(t.variableName)], class: 't-attr' },
])

// The libraries speak English. The page chose the language before it loaded this file.
const inPortuguese = document.documentElement.lang === 'pt-BR'
const phrases = EditorState.phrases.of(!inPortuguese ? {} : {
  Find: 'Buscar', Replace: 'Trocar por', next: 'próximo', previous: 'anterior', all: 'todos', 'match case': 'maiúsculas', regexp: 'regex', 'by word': 'palavra inteira',
  replace: 'trocar', 'replace all': 'trocar todos', close: 'fechar', 'current match': 'resultado atual', 'replaced $ matches': '$ trocas feitas', 'replaced match on line $': 'troca feita na linha $',
  'on line': 'na linha', 'Go to line': 'Ir para a linha', go: 'ir', 'Fold line': 'Recolher', 'Unfold line': 'Abrir', 'folded code': 'código recolhido', unfold: 'abrir', Completions: 'Sugestões',
  '$ unchanged lines': '$ linhas iguais', 'Revert this chunk': 'Usar a versão do disco neste trecho',
})

function languageOf(path: string) {
  const name = path.split('/').pop()!.toLowerCase()
  const like = /^\.env|\.env$/.test(name) ? 'x.sh' : name.endsWith('.svelte') ? 'x.html' : name
  return LanguageDescription.matchFilename(languages, like)
}

// indentOf finds what the file already uses for one level.
function indentOf(text: string, path: string) {
  const first = text.match(/^(\t| {2,8})(?=[^\s*])/m)?.[1]
  return first ?? (/\.go$|(^|\/)makefile$/i.test(path) ? '\t' : '  ')
}

// --- What changed since the last commit, beside the numbers of the lines
type Marks = { base: Text | null, chunks: readonly Chunk[] }
const setBase = StateEffect.define<Text | null>()
const marks = StateField.define<Marks>({
  create: () => ({ base: null, chunks: [] }),
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setBase)) return { base: e.value, chunks: e.value ? Chunk.build(e.value, tr.newDoc, { scanLimit: 500 }) : [] }
    return value.base && tr.docChanged ? { base: value.base, chunks: Chunk.updateB(value.chunks, value.base, tr.newDoc, tr.changes, { scanLimit: 500 }) } : value
  },
})
class Mark extends GutterMarker { constructor(readonly elementClass: string) { super() } }
const added = new Mark('cm-added'), changed = new Mark('cm-changed'), removed = new Mark('cm-removed')
const markGutter = gutter({
  class: 'cm-marks',
  lineMarker(view, line) {
    const { chunks } = view.state.field(marks)
    let low = 0, high = chunks.length // the first chunk that ends after the start of the line
    while (low < high) { const mid = (low + high) >> 1; chunks[mid].toB > line.from ? high = mid : low = mid + 1 }
    const c = chunks[low], gone = chunks.slice(Math.max(0, low - 1), low + 1).some(c => c.fromB === c.toB && Math.min(c.fromB, view.state.doc.length) === line.from)
    if (c && c.fromB <= line.from && c.fromB < c.toB) return c.fromA === c.toA ? added : changed
    return gone ? removed : null
  },
  lineMarkerChange: u => u.startState.field(marks) !== u.state.field(marks),
})

// --- Who wrote each line. The lines are the ones of the last commit, found through what changed since, so it follows the typing
type Author = { hash: string, name: string, when: string, title: string, heat: number } // heat: 0 the oldest, 1 the latest
type Blame = { commits: Author[], lines: number[] }
const setBlame = StateEffect.define<Blame | null>()
const blame = StateField.define<Blame | null>({
  create: () => null,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setBlame)) value = e.value; else if (e.is(setBase)) value = null
    return value
  },
})
// authorAt tells who wrote the line that starts there: null when it is not in a commit yet, undefined when nothing is known.
function authorAt(state: EditorState, from: number) {
  const data = state.field(blame), { base, chunks } = state.field(marks)
  if (!data || !base) return undefined
  let low = 0, high = chunks.length // the first chunk that starts after the line
  while (low < high) { const mid = (low + high) >> 1; chunks[mid].fromB > from ? high = mid : low = mid + 1 }
  const before = chunks[low - 1]
  if (before && from < before.toB) return null
  const at = before ? from + before.toA - before.toB : from
  return data.commits[data.lines[base.lineAt(Math.min(at, base.length)).number - 1]] // git does not count the empty line at the end
}
type Spot = { left: number, top: number, bottom: number }
// What the page does with an author: open the commit, show its card at a place (now: by the keyboard), or let the card go.
export type Blames = { open: (hash: string) => void, peek: (author: Author, line: number, spot: Spot, now: boolean) => void, away: () => void }

// The lines of one commit light up together: the one under the mouse, or else the one of the cursor.
const setLit = StateEffect.define<Author | null>()
const hovered = StateField.define<Author | null>({
  create: () => null,
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setLit)) value = e.value; else if (e.is(setBlame) || e.is(setBase)) value = null
    return value
  },
})
function litIn(state: EditorState) {
  if ((state.field(blame)?.commits.length ?? 0) < 2) return null // all the lines would be
  return state.field(hovered) ?? authorAt(state, state.doc.lineAt(state.selection.main.head).from) ?? null
}
const light = (view: EditorView, author: Author | null) => { if (view.state.field(hovered) !== author) view.dispatch({ effects: setLit.of(author) }) }
const litLine = Decoration.line({ class: 'cm-lit' })
function litLines(view: EditorView) {
  const lit = litIn(view.state), found = new RangeSetBuilder<Decoration>()
  if (lit) for (const { from, to } of view.visibleRanges) for (let at = from; at <= to;) {
    const line = view.state.doc.lineAt(at)
    if (authorAt(view.state, line.from) === lit) found.add(line.from, line.from, litLine)
    at = line.to + 1
  }
  return found.finish()
}
const together = ViewPlugin.define(view => ({
  lines: litLines(view), lit: litIn(view.state),
  update(u: ViewUpdate) {
    const lit = litIn(u.state)
    if (lit !== this.lit || u.docChanged || u.viewportChanged || u.startState.field(marks) !== u.state.field(marks)) { this.lit = lit; this.lines = litLines(u.view) }
  },
}), { decorations: p => p.lines })

class Byline extends WidgetType {
  constructor(readonly author: Author | null, readonly blames: Blames) { super() }
  eq(other: Byline) { return other.author === this.author }
  toDOM(view: EditorView) {
    const b = document.createElement('button'), a = this.author
    b.className = 'cm-byline'; b.type = 'button'; b.tabIndex = -1; b.ariaHidden = 'true' // the menu of the file has the same
    b.textContent = a ? `${a.name.split(' ')[0]}, ${a.when} · ${a.title}` : inPortuguese ? 'ainda não commitada' : 'not committed yet'
    b.disabled = !a
    b.onmousedown = e => e.preventDefault() // the cursor stays
    b.onclick = () => a && this.blames.open(a.hash)
    b.onmouseenter = () => a && this.blames.peek(a, view.state.doc.lineAt(view.posAtDOM(b)).number, b.getBoundingClientRect(), false)
    b.onmouseleave = () => this.blames.away()
    return b
  }
  ignoreEvent() { return true }
}
// face is a circle with the initials, in a color that is always the same for a name.
export function face(name: string) {
  const words = name.match(/[\p{L}\p{N}]+/gu) ?? ['?'], box = document.createElement('span')
  let sum = 0
  for (const c of name) sum = (sum * 31 + c.codePointAt(0)!) >>> 0
  box.className = 'face'; box.ariaHidden = 'true'
  box.textContent = (words[1] ? [...words[0]][0] + [...words[1]][0] : [...words[0]].slice(0, 2).join('')).toUpperCase()
  box.style.setProperty('--hue', String(Math.round(sum * 137.508 % 360)))
  return box
}
class AuthorMark extends GutterMarker {
  constructor(readonly author: Author | null, readonly first: boolean, readonly top: boolean, readonly lit: boolean) { super() }
  eq(other: AuthorMark) { return other.author === this.author && other.first === this.first && other.top === this.top && other.lit === this.lit }
  toDOM() {
    const box = document.createElement('div'), a = this.author
    box.className = 'cm-author' + (this.first && !this.top ? ' first' : '') + (this.lit ? ' cm-lit' : '')
    box.style.setProperty('--heat', a ? 15 + Math.round(a.heat * 85) + '%' : '0%')
    if (this.first) box.append(...(a ? [face(a.name)] : []), Object.assign(document.createElement('span'), { className: 'title', textContent: a ? a.title : inPortuguese ? 'não commitada' : 'not committed' }), Object.assign(document.createElement('time'), { textContent: a?.when ?? '' }))
    return box
  }
}
const byline = (blames: Blames) => EditorView.decorations.compute([marks, blame, 'selection', 'doc'], state => {
  const line = state.doc.lineAt(state.selection.main.head), author = authorAt(state, line.from)
  return author === undefined ? Decoration.none : Decoration.set(Decoration.widget({ widget: new Byline(author, blames), side: 1 }).range(line.to))
})
const authors = (blames: Blames) => [together, gutter({
  class: 'cm-blame',
  lineMarker(view, line) {
    const author = authorAt(view.state, line.from), top = line.from === 0
    return author === undefined ? null : new AuthorMark(author, top || authorAt(view.state, view.state.doc.lineAt(line.from - 1).from) !== author, top, !!author && author === litIn(view.state))
  },
  lineMarkerChange: u => u.startState.field(marks) !== u.state.field(marks) || u.startState.field(blame) !== u.state.field(blame) || litIn(u.startState) !== litIn(u.state),
  domEventHandlers: {
    click(view, line) { const a = authorAt(view.state, line.from); if (a) blames.open(a.hash); return !!a },
    mousemove(view, line, e) {
      const a = authorAt(view.state, line.from) ?? null
      if (a === view.state.field(hovered)) return false
      light(view, a)
      const top = view.documentTop + line.top * view.scaleY
      a ? blames.peek(a, view.state.doc.lineAt(line.from).number, { left: (e as MouseEvent).clientX, top, bottom: top + line.height * view.scaleY }, false) : blames.away()
      return false
    },
    mouseleave(view) { light(view, null); blames.away(); return false },
  },
})]

// Tab takes the suggestion. Enter does not: it is for a new line.
const completion: Extension = [
  autocompletion({ defaultKeymap: false, icons: false }),
  keymap.of([
    { key: 'Ctrl-Space', run: startCompletion }, { key: 'Tab', run: acceptCompletion }, { key: 'Escape', run: view => { const open = completionStatus(view.state) === 'active'; closeCompletion(view); return open } },
    { key: 'ArrowDown', run: moveCompletionSelection(true) }, { key: 'ArrowUp', run: moveCompletionSelection(false) },
  ]),
]
const words = EditorState.languageData.of(() => [{ autocomplete: (c: Parameters<typeof completeAnyWord>[0]) => c.explicit || c.matchBefore(/[\p{L}\w$]{3,}/u) ? completeAnyWord(c) : null }])

// difference gives the smallest changes from one text to another, so the cursor and the scroll stay.
function difference(from: Text, to: Text) {
  const next = to.toString()
  return diff(from.toString(), next, { scanLimit: 500, timeout: 500 }).map(c => ({ from: c.fromA, to: c.toA, insert: next.slice(c.fromB, c.toB) }))
}

// openCompare shows the file on the disk at the left and what the user typed at the right, which can be changed.
export function openCompare(parent: HTMLElement, path: string, disk: string, mine: string) {
  const common = [lineNumbers(), syntaxHighlighting(colors), phrases, EditorState.tabSize.of(4), EditorView.lineWrapping]
  const view = new MergeView({
    parent, revertControls: 'a-to-b', collapseUnchanged: { margin: 3, minSize: 6 },
    a: { doc: disk, extensions: [common, EditorState.readOnly.of(true), EditorView.contentAttributes.of({ 'aria-label': inPortuguese ? 'No disco' : 'On disk' })] },
    b: { doc: mine, extensions: [common, history(), drawSelection(), keymap.of([...defaultKeymap, ...historyKeymap]), indentUnit.of(indentOf(mine, path)), EditorView.contentAttributes.of({ 'aria-label': inPortuguese ? 'O seu' : 'Yours' })] },
  })
  return { text: () => view.b.state.doc.toString(), close: () => view.destroy() }
}

export function openEditor(parent: HTMLElement, path: string, text: string, onChange: () => void, blames: Blames) {
  const beside = new Compartment(), inline = new Compartment(), language = new Compartment(), locked = new Compartment(), wrapped = new Compartment(), known = languageOf(path)
  // peek shows the card of the line of the cursor, for the keyboard.
  const peek = (view: EditorView) => {
    const head = view.state.selection.main.head, line = view.state.doc.lineAt(head), author = authorAt(view.state, line.from)
    if (!author) return false
    view.dispatch({ effects: EditorView.scrollIntoView(head) })
    view.requestMeasure({ read: () => view.coordsAtPos(head) ?? view.dom.getBoundingClientRect(), write: spot => blames.peek(author, line.number, spot, true) })
    return true
  }
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: text,
      extensions: [
        marks, blame, hovered, beside.of([]), inline.of([]), lineNumbers(), markGutter, foldGutter({ openText: '⌄', closedText: '›' }), completion, known && known.name !== 'Markdown' ? words : [], highlightActiveLineGutter(), highlightActiveLine(), history(), drawSelection(), dropCursor(), rectangularSelection(),
        EditorState.allowMultipleSelections.of(true), indentOnInput(), bracketMatching(), closeBrackets(), search({ top: true }), highlightSelectionMatches(),
        keymap.of([{ key: 'Mod-Alt-b', run: peek }, ...closeBracketsKeymap, ...defaultKeymap.filter(k => k.key !== 'Mod-i'), /* opens what is waiting for the user */ ...searchKeymap, ...historyKeymap, ...foldKeymap, indentWithTab]), // Esc and then Tab leaves the text
        indentUnit.of(indentOf(text, path)), EditorState.tabSize.of(4), syntaxHighlighting(colors), phrases,
        EditorView.contentAttributes.of({ 'aria-label': path }), EditorView.updateListener.of(u => { if (u.docChanged) onChange() }),
        language.of([]), locked.of([]), wrapped.of([]),
      ],
    }),
  })
  let start = view.state.doc // what is saved
  let closed = false, scroll: ReturnType<typeof view.scrollSnapshot> | null = null
  known?.load().then(support => { if (!closed) view.dispatch({ effects: language.reconfigure(support) }) }).catch(console.error)
  return {
    text: () => view.state.doc.toString(), // always with \n
    changed: () => !view.state.doc.eq(start),
    saved() { start = view.state.doc },
    // reset tells what is saved now, and puts it in place unless keep.
    reset(text: string, undoable: boolean, keep = false) {
      start = view.state.toText(text)
      if (!keep) this.put(text, undoable)
      onChange()
    },
    put(text: string, undoable: boolean) {
      view.dispatch({ changes: difference(view.state.doc, view.state.toText(text)), annotations: Transaction.addToHistory.of(undoable) })
    },
    // committed marks what changed since that text. Null takes the marks out.
    committed: (text: string | null) => view.dispatch({ effects: setBase.of(text === null ? null : view.state.toText(text)) }),
    blame: (data: Blame | null) => view.dispatch({ effects: setBlame.of(data) }),
    showBlame: (line: boolean, column: boolean) => view.dispatch({ effects: [inline.reconfigure(line && !column ? byline(blames) : []), beside.reconfigure(column ? authors(blames) : [])] }),
    author: () => authorAt(view.state, view.state.doc.lineAt(view.state.selection.main.head).from)?.hash ?? '',
    peek: () => peek(view), face,
    wrap: (on: boolean) => view.dispatch({ effects: wrapped.reconfigure(on ? EditorView.lineWrapping : []) }),
    line: () => view.state.doc.lineAt(view.state.selection.main.head).number,
    selected: () => view.state.sliceDoc(view.state.selection.main.from, view.state.selection.main.to),
    // lines gives the first and last selected line, or null without a selection.
    lines() {
      const { from, to, empty } = view.state.selection.main
      return empty ? null : [view.state.doc.lineAt(from).number, view.state.doc.lineAt(to).number]
    },
    goTo(line: number) {
      const at = view.state.doc.line(Math.min(Math.max(line, 1), view.state.doc.lines)).from
      view.dispatch({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { y: 'center' }) })
      view.focus()
    },
    // The browser forgets the scroll of what leaves the page: leave comes before, and focus brings it back.
    leave() { scroll = view.scrollSnapshot() },
    focus() { view.requestMeasure(); view.focus(); if (scroll) view.dispatch({ effects: scroll }); scroll = null },
    find: () => openSearchPanel(view),
    lock: (on: boolean) => view.dispatch({ effects: locked.reconfigure(EditorState.readOnly.of(on)) }),
    close() { closed = true; view.destroy() },
  }
}

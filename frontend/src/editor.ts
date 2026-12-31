import { acceptCompletion, autocompletion, closeBrackets, closeBracketsKeymap, closeCompletion, completeAnyWord, completionStatus, moveCompletionSelection, startCompletion } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, foldGutter, foldKeymap, indentOnInput, indentUnit, LanguageDescription, syntaxHighlighting } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import { Chunk, diff, MergeView } from '@codemirror/merge'
import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState, type Extension, StateEffect, StateField, Text, Transaction } from '@codemirror/state'
import { drawSelection, dropCursor, EditorView, gutter, GutterMarker, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, rectangularSelection } from '@codemirror/view'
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

const portuguese = EditorState.phrases.of({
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
  const common = [lineNumbers(), syntaxHighlighting(colors), portuguese, EditorState.tabSize.of(4), EditorView.lineWrapping]
  const view = new MergeView({
    parent, revertControls: 'a-to-b', collapseUnchanged: { margin: 3, minSize: 6 },
    a: { doc: disk, extensions: [common, EditorState.readOnly.of(true), EditorView.contentAttributes.of({ 'aria-label': 'No disco' })] },
    b: { doc: mine, extensions: [common, history(), drawSelection(), keymap.of([...defaultKeymap, ...historyKeymap]), indentUnit.of(indentOf(mine, path)), EditorView.contentAttributes.of({ 'aria-label': 'O seu' })] },
  })
  return { text: () => view.b.state.doc.toString(), close: () => view.destroy() }
}

export function openEditor(parent: HTMLElement, path: string, text: string, onChange: () => void) {
  const language = new Compartment(), locked = new Compartment(), wrapped = new Compartment(), known = languageOf(path)
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: text,
      extensions: [
        marks, lineNumbers(), markGutter, foldGutter({ openText: '⌄', closedText: '›' }), completion, known && known.name !== 'Markdown' ? words : [], highlightActiveLineGutter(), highlightActiveLine(), history(), drawSelection(), dropCursor(), rectangularSelection(),
        EditorState.allowMultipleSelections.of(true), indentOnInput(), bracketMatching(), closeBrackets(), search({ top: true }), highlightSelectionMatches(),
        keymap.of([...closeBracketsKeymap, ...defaultKeymap.filter(k => k.key !== 'Mod-i'), /* opens what is waiting for the user */ ...searchKeymap, ...historyKeymap, ...foldKeymap, indentWithTab]), // Esc and then Tab leaves the text
        indentUnit.of(indentOf(text, path)), EditorState.tabSize.of(4), syntaxHighlighting(colors), portuguese,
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

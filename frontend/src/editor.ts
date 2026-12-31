import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, indentOnInput, indentUnit, LanguageDescription, syntaxHighlighting } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState, Transaction } from '@codemirror/state'
import { drawSelection, dropCursor, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, rectangularSelection } from '@codemirror/view'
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
  'on line': 'na linha', 'Go to line': 'Ir para a linha', go: 'ir',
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

export function openEditor(parent: HTMLElement, path: string, text: string, onChange: () => void) {
  const language = new Compartment(), locked = new Compartment()
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: text,
      extensions: [
        lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), history(), drawSelection(), dropCursor(), rectangularSelection(),
        EditorState.allowMultipleSelections.of(true), indentOnInput(), bracketMatching(), closeBrackets(), search({ top: true }), highlightSelectionMatches(),
        keymap.of([...closeBracketsKeymap, ...defaultKeymap.filter(k => k.key !== 'Mod-i'), /* opens what is waiting for the user */ ...searchKeymap, ...historyKeymap, indentWithTab]), // Esc and then Tab leaves the text
        indentUnit.of(indentOf(text, path)), EditorState.tabSize.of(4), syntaxHighlighting(colors), portuguese,
        EditorView.contentAttributes.of({ 'aria-label': path }), EditorView.updateListener.of(u => { if (u.docChanged) onChange() }),
        language.of([]), locked.of([]),
      ],
    }),
  })
  let start = view.state.doc // what is saved
  let closed = false
  languageOf(path)?.load().then(support => { if (!closed) view.dispatch({ effects: language.reconfigure(support) }) }).catch(console.error)
  return {
    text: () => view.state.doc.toString(), // always with \n
    changed: () => !view.state.doc.eq(start),
    saved() { start = view.state.doc },
    // reset puts the saved text in place, changing only what differs, so the cursor and the scroll stay.
    reset(text: string, undoable: boolean) {
      start = view.state.toText(text)
      const now = view.state.doc.toString(), next = start.toString()
      let from = 0, end = 0
      const most = Math.min(now.length, next.length)
      while (from < most && now[from] === next[from]) from++
      while (end < most - from && now[now.length - 1 - end] === next[next.length - 1 - end]) end++
      view.dispatch({ changes: { from, to: now.length - end, insert: next.slice(from, next.length - end) }, annotations: Transaction.addToHistory.of(undoable) })
      onChange()
    },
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
    // focus also brings back what was on screen, after some time out of the page.
    focus() { view.requestMeasure(); view.focus(); view.dispatch({ scrollIntoView: true }) },
    find: () => openSearchPanel(view),
    lock: (on: boolean) => view.dispatch({ effects: locked.reconfigure(EditorState.readOnly.of(on)) }),
    close() { closed = true; view.destroy() },
  }
}

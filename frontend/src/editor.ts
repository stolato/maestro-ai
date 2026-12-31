import { closeBrackets, closeBracketsKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, indentOnInput, indentUnit, LanguageDescription, syntaxHighlighting } from '@codemirror/language'
import { languages } from '@codemirror/language-data'
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState } from '@codemirror/state'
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
        keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, indentWithTab]), // Esc and then Tab leaves the text
        indentUnit.of(indentOf(text, path)), EditorState.tabSize.of(4), syntaxHighlighting(colors), portuguese,
        EditorView.contentAttributes.of({ 'aria-label': path }), EditorView.updateListener.of(u => { if (u.docChanged) onChange() }),
        language.of([]), locked.of([]),
      ],
    }),
  })
  const start = view.state.doc
  let closed = false
  languageOf(path)?.load().then(support => { if (!closed) view.dispatch({ effects: language.reconfigure(support) }) }).catch(console.error)
  view.focus()
  return {
    text: () => view.state.doc.toString(), // always with \n
    changed: () => !view.state.doc.eq(start),
    lock: (on: boolean) => view.dispatch({ effects: locked.reconfigure(EditorState.readOnly.of(on)) }),
    close() { closed = true; view.destroy() },
  }
}

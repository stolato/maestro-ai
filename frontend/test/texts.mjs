// The texts of the page that need a translation: the keys of tr`...` in main.js, and what index.html says.
import { readFileSync } from 'node:fs'

const read = name => readFileSync(new URL('../dist/' + name, import.meta.url), 'utf8')

// template reads the one that starts at i, after its first `, and gives where it ends. What is inside ${} may have others.
function template(code, i, keys, tagged) {
  let text = '', values = 0
  for (; code[i] !== '`'; i++) {
    if (code[i] === '\\') { text += code[i] + code[++i]; continue }
    if (code[i] !== '$' || code[i + 1] !== '{') { text += code[i]; continue }
    text += `{${values++}}`
    i = scan(code, i + 2, keys, '}')
  }
  if (tagged) keys.add(new Function('return `' + text.replaceAll('$', '\\$') + '`')())
  return i
}
function scan(code, i, keys, end) {
  for (let depth = 0; i < code.length; i++) {
    const c = code[i]
    if (c === end && !depth) return i
    if (c === '{') depth++
    else if (c === '}') depth--
    else if (c === '`') i = template(code, i + 1, keys, /\btr$/.test(code.slice(i - 3, i)))
    else if (c === "'" || c === '"') { for (i++; code[i] !== c; i++) if (code[i] === '\\') i++ }
    else if (code.startsWith('//', i) && /[\s;]/.test(code[i - 1] ?? ' ')) i = code.indexOf('\n', i)
    else if (c === '/' && /[(=,:[!&|?] *$/.test(code.slice(i - 3, i))) { // a regular expression
      for (let set = false; set || code[++i] !== '/';) { if (set) i++; if (code[i] === '\\') i++; else if (code[i] === '[') set = true; else if (code[i] === ']') set = false }
    }
  }
  return i
}
export function texts() {
  const keys = new Set(), page = read('index.html').replace(/^[^]*<body>/, '').replace(/<!--[^]*?-->/g, '')
  scan(read('main.js'), 0, keys)
  const plain = s => s.replaceAll('&amp;', '&').trim()
  for (const [, text] of page.matchAll(/>([^<]+)</g)) keys.add(plain(text))
  for (const [, text] of page.matchAll(/ (?:title|aria-label|placeholder)="([^"]*)"/g)) keys.add(plain(text))
  return [...keys].filter(k => /\p{L}/u.test(k.replace(/\{\d+\}/g, '')))
}
// The same in both languages.
const SAME = ['Aa', 'Branch', 'Branches', 'Commit', 'Commits', 'Design', 'Marketing', 'Editor', 'English', 'Git', 'Normal', 'Português', 'Skills', '/ Prompts', '⌘K', '← PM', 'discarded', 'gofmt', '.claude/agents', 'go test ./...', 'npm install']
// untranslated lists what is wrong in en.js: a text without translation, or one that lost or made up a value.
export function untranslated() {
  const english = new Function(read('en.js') + '; return ENGLISH')(), values = s => [...new Set(s.match(/\{\d+\}/g))].sort().join()
  return [...texts().filter(k => !(k in english) && !SAME.includes(k)), ...Object.keys(english).filter(k => values(k) !== values(english[k]) && !k.startsWith('{0}, só nesta tarefa'))]
}

// Packs src/editor.ts and its libraries into dist/editor.js, which goes to git: building the app needs no npm.
import { build } from 'esbuild'
import { readFileSync, writeFileSync } from 'node:fs'

process.chdir(import.meta.dirname)
const { metafile, outputFiles } = await build({ entryPoints: ['src/editor.ts'], bundle: true, minify: true, format: 'esm', target: 'safari16', legalComments: 'none', metafile: true, write: false })
const packages = new Set(Object.keys(metafile.inputs).map(p => p.match(/^node_modules\/((?:@[^/]+\/)?[^/]+)/)?.[1]).filter(Boolean))
const licenses = new Map()
for (const p of [...packages].sort()) {
  const text = readFileSync(`node_modules/${p}/LICENSE`, 'utf8').trim() // fails if there is none: look before shipping it
  licenses.set(text, [...licenses.get(text) || [], p])
}
const notice = [...licenses].map(([text, names]) => `${names.join(', ')}\n\n${text}`).join('\n\n---\n\n')
writeFileSync('dist/editor.js', `/* Made by build.mjs from src/editor.ts. Do not edit.\n\n${notice.replaceAll('*/', '* /')}\n*/\n${outputFiles[0].text}`)

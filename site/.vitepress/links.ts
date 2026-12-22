import path from 'node:path'
import type MarkdownIt from 'markdown-it'
import { rewrites } from './pages'

/**
 * Links in the source files point at other source files ("other-page.md#part",
 * "../README.md"), which is what GitHub needs. VitePress resolves such a link
 * against the short URL of the page that holds it, which is wrong for a page
 * whose URL is not where its file is, so every relative link to a source file is
 * resolved here, against the file itself, and becomes the short URL of the page.
 *
 * Text that a site page takes from the README keeps the README's own links,
 * which are relative to the repository root: when a link does not resolve
 * against the including file, it is resolved against the root.
 *
 * Links to repository files that are not pages go to GitHub. A link that
 * resolves to nothing is left as it is, and the build reports it as dead.
 */
export function resolveSourceLinks(
  md: MarkdownIt,
  options: { repositoryRoot: string; repositoryFiles: Record<string, string> },
) {
  const { repositoryRoot, repositoryFiles } = options

  function resolve(target: string, includingFile: string): string | undefined {
    const [file, hash] = target.split('#') as [string, string | undefined]
    const candidates = [
      path.resolve(path.dirname(includingFile), file),
      path.resolve(repositoryRoot, file),
    ].map((absolute) => path.relative(repositoryRoot, absolute).split(path.sep).join('/'))
    for (const candidate of candidates) {
      if (repositoryFiles[candidate]) return repositoryFiles[candidate] + (hash ? `#${hash}` : '')
      const page = rewrites[candidate]
      if (page) {
        const url = page === 'index.md' ? '/' : `/${page.replace(/\.md$/, '')}`
        return url + (hash ? `#${hash}` : '')
      }
    }
    return undefined
  }

  md.core.ruler.push('resolve-source-links', (state) => {
    const includingFile: string = state.env.realPath ?? state.env.path
    for (const block of state.tokens) {
      for (const token of block.children ?? []) {
        if (token.type !== 'link_open') continue
        const target = token.attrGet('href')
        if (!target || /^([a-z][a-z0-9+.-]*:|#|\/)/i.test(target)) continue
        if (!/\.md(#|$)/.test(target)) continue
        const resolved = resolve(target, includingFile)
        if (resolved) token.attrSet('href', resolved)
      }
    }
  })
}

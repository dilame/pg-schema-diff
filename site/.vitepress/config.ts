import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitepress'
import { resolveSourceLinks } from './links'
import { groups, rewrites } from './pages'

const repository = 'https://github.com/dilame/postgres-migration-planner'
const repositoryRoot = fileURLToPath(new URL('../../', import.meta.url))
const readmeFile = `${repositoryRoot}README.md`

/** The text between `<!-- #region name -->` and `<!-- #endregion name -->` in the README. */
function readmeRegion(name: string): string {
  const readme = readFileSync(readmeFile, 'utf8')
  const start = `<!-- #region ${name} -->`
  const from = readme.indexOf(start)
  const to = readme.indexOf(`<!-- #endregion ${name} -->`)
  if (from < 0 || to < from) throw new Error(`README.md has no region "${name}"`)
  return readme.slice(from + start.length, to).trim()
}

// Files of the repository that are not pages of the site, and the links to them
// (the README mentions two of them) point at GitHub instead.
const repositoryFiles: Record<string, string> = {
  'CONTRIBUTING.md': `${repository}/blob/main/CONTRIBUTING.md`,
  'LICENSE.md': `${repository}/blob/main/LICENSE.md`,
}

// The footer is the README's own license, origin and trademark paragraphs.
const footerParagraphs = readmeRegion('license-and-origin')
  .split(/\n\s*\n/)
  .map((paragraph) =>
    paragraph
      .replace(/\s+/g, ' ')
      .replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, text: string, target: string) => {
        return `<a href="${repositoryFiles[target] ?? target}">${text}</a>`
      }),
  )

// Two stacked bars and an arrow: a plan from one schema to another.
const faviconDataUri = `data:image/svg+xml,${encodeURIComponent(
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="7" fill="#0f766e"/><path d="M8 11h10M8 21h16M20 7l5 4-5 4" fill="none" stroke="#fff" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
)}`

export default defineConfig({
  title: 'Postgres Migration Planner',
  description:
    'Declare a PostgreSQL schema as SQL files and get an ordered migration plan that uses online operations and names its risks.',
  lang: 'en-US',
  base: '/postgres-migration-planner/',
  cleanUrls: true,
  lastUpdated: false,

  // The texts stay where they are: the repository root is the source directory.
  srcDir: '..',
  srcExclude: [
    '**/node_modules/**',
    'CLAUDE.md',
    'CODE_OF_CONDUCT.md',
    'CONTRIBUTING.md',
    'LICENSE.md',
    '.github/**',
    'build/**',
    'cmd/**',
    'internal/**',
    'pkg/**',
    'scripts/**',
  ],
  rewrites,

  // A broken link between pages fails the build (the default); nothing is exempt.
  ignoreDeadLinks: false,

  // The pages are files outside this directory, so the imports that VitePress
  // generates for them ("vue") are resolved from here.
  vite: {
    resolve: {
      alias: ['vue', 'vue/server-renderer'].map((specifier) => ({
        find: new RegExp(`^${specifier}$`),
        replacement: fileURLToPath(import.meta.resolve(specifier)),
      })),
    },
  },

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: faviconDataUri }],
    ['meta', { name: 'theme-color', content: '#0f766e' }],
  ],

  markdown: {
    theme: { light: 'github-light', dark: 'github-dark-high-contrast' },
    config(md) {
      resolveSourceLinks(md, { repositoryRoot, repositoryFiles })
    },
    codeTransformers: [
      {
        // A hazard line of a plan ("  - INDEX_BUILD: ...") stands out.
        name: 'hazard-lines',
        line(node) {
          const text = JSON.stringify(node)
          if (/"value":"\s*- [A-Z][A-Z_]+: /.test(text)) this.addClassToHast(node, 'hazard-line')
        },
      },
    ],
  },

  themeConfig: {
    siteTitle: 'Postgres Migration Planner',
    nav: [
      { text: 'Get started', link: '/get-started', activeMatch: '^/(get-started|overview)' },
      { text: 'Using it', link: '/using/command-line', activeMatch: '^/using/' },
      { text: 'How it works', link: '/how-it-works/online-techniques', activeMatch: '^/how-it-works/' },
      { text: 'Hazards', link: '/hazards' },
      { text: 'Privileges', link: '/privileges' },
      { text: 'Limits', link: '/limits', activeMatch: '^/limits' },
    ],
    sidebar: groups.map((group) => ({
      text: group.title,
      collapsed: false,
      items: group.pages.map((page) => ({ text: page.title, link: `/${page.url}` })),
    })),
    socialLinks: [{ icon: 'github', link: repository }],
    search: { provider: 'local' },
    outline: { level: [2, 3] },
    docFooter: { prev: 'Previous', next: 'Next' },
    // Read by the footer of the theme (.vitepress/theme/SiteFooter.vue).
    footerParagraphs,
  } as Record<string, unknown>,
})

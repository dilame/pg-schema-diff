// The one list of pages: which source file becomes which short URL, under which
// menu group, with which short title. The source files are not renamed and carry
// no front matter, so they read the same on GitHub.

export interface Page {
  /** Source file, relative to the repository root. */
  source: string
  /** Short URL path without a leading slash; an empty string is the landing page. */
  url: string
  /** Short title in the menu. */
  title: string
}

export interface Group {
  title: string
  pages: Page[]
}

const docs = (file: string) => `docs/${file}.md`

export const groups: Group[] = [
  {
    title: 'Get started',
    pages: [
      { source: 'site/get-started.md', url: 'get-started', title: 'Install and first run' },
      { source: 'README.md', url: 'overview', title: 'Overview' },
    ],
  },
  {
    title: 'Using it',
    pages: [
      {
        source: docs('command-line-reference-commands-flags-and-output-formats'),
        url: 'using/command-line',
        title: 'Command line',
      },
      {
        source: docs('using-the-go-library-to-generate-review-and-apply-plans'),
        url: 'using/go-library',
        title: 'Go library',
      },
      {
        source: docs('detecting-drift-between-a-database-and-its-declared-schema'),
        url: 'using/drift',
        title: 'CI and drift',
      },
      {
        source: docs('temporary-databases-what-the-tool-creates-on-your-server-and-how-to-clean-up'),
        url: 'using/temporary-databases',
        title: 'Temporary databases',
      },
    ],
  },
  {
    title: 'How it works',
    pages: [
      {
        source: docs('online-migration-techniques-and-statement-timeouts'),
        url: 'how-it-works/online-techniques',
        title: 'Online techniques',
      },
      {
        source: docs('how-a-plan-is-validated-against-a-temporary-database-and-what-validation-proves'),
        url: 'how-it-works/validation',
        title: 'Validation',
      },
      {
        source: docs('functions-procedures-types-and-the-objects-that-depend-on-them'),
        url: 'how-it-works/dependents',
        title: 'Functions, types and dependents',
      },
      {
        source: docs('views-materialized-views-and-relations-that-change-kind'),
        url: 'how-it-works/views',
        title: 'Views',
      },
      {
        source: docs('generated-columns-how-a-changed-expression-is-planned-and-when-it-is-refused'),
        url: 'how-it-works/generated-columns',
        title: 'Generated columns',
      },
      {
        source: docs('check-constraints-that-call-functions-ordering-and-the-correctness-hazard'),
        url: 'how-it-works/check-constraints',
        title: 'Check constraints',
      },
      {
        source: docs('row-level-security-policies-how-they-are-ordered-and-changed'),
        url: 'how-it-works/policies',
        title: 'Row-level security policies',
      },
      {
        source: docs('expressions-that-parse-back-into-the-object-they-were-read-from'),
        url: 'how-it-works/plans-that-converge',
        title: 'Plans that converge',
      },
    ],
  },
  {
    title: 'Hazards',
    pages: [
      {
        source: docs('migration-hazards-what-each-type-means-and-when-a-plan-carries-it'),
        url: 'hazards',
        title: 'Hazard types',
      },
    ],
  },
  {
    title: 'Privileges',
    pages: [
      {
        source: docs('privileges-default-privileges-and-ownership-what-is-planned-and-what-a-new-object-starts-with'),
        url: 'privileges',
        title: 'Privileges and ownership',
      },
    ],
  },
  {
    title: 'Limits',
    pages: [
      { source: 'site/limits.md', url: 'limits', title: 'Limits at a glance' },
      {
        source: docs('migrations-the-tool-refuses-and-the-limits-of-ordering-and-re-creation'),
        url: 'limits/refused',
        title: 'What is refused',
      },
      {
        source: docs('what-a-plan-does-not-see-and-which-objects-the-schema-model-does-not-hold'),
        url: 'limits/not-seen',
        title: 'What is not seen',
      },
    ],
  },
]

export const landing: Page = { source: 'site/index.md', url: '', title: 'Home' }

const all = [landing, ...groups.flatMap((group) => group.pages)]

/** Source file → page file name inside the built site, for VitePress `rewrites`. */
export const rewrites: Record<string, string> = Object.fromEntries(
  all.map((page) => [page.source, page.url === '' ? 'index.md' : `${page.url}.md`]),
)

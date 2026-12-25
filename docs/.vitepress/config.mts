import { defineConfig } from 'vitepress'

export default defineConfig( {
  title: "errand",
  description: "Stop babysitting your jobs: declare your machines once, and what each code needs. errand takes care of the rest.",
  lang: 'en-US',

  // GitHub Pages under github.com/errand-run/errand
  base: '/errand/',

  // Decision records are for whoever works on errand, not for the site.
  srcExclude: [ 'adr/**' ],

  cleanUrls: true,
  lastUpdated: true,

  head: [
    [ 'meta', { name: 'theme-color', content: '#c2410c' } ],
  ],

  themeConfig: {
    nav: [
      { text: 'Guide',     link: '/guide/what-is-errand' },
      { text: 'Quickstart', link: '/guide/start' },
      { text: 'Tutorials', link: '/tutorials/' },
      { text: 'Reference', link: '/reference/cli' },
      { text: 'PyPI',      link: 'https://pypi.org/project/errand-run/' },
    ],

    // One sidebar for the whole site, every group folded but the first: the guide, the tutorials and
    // the reference are one book, and the menu is its table of contents.
    sidebar: [
      {
        text: 'Start', collapsed: false,
        items: [
          { text: 'What errand is', link: '/guide/what-is-errand' },
          { text: 'Installing',     link: '/guide/installing' },
          { text: 'Quickstart',     link: '/guide/start' },
          { text: 'Tutorials', link: '/tutorials/', collapsed: true, items: [
            { text: '1 · Needs and machines',           link: '/tutorials/environments' },
            { text: '2 · Numbers over two machines',    link: '/tutorials/two-machines' },
            { text: '3 · A cluster and a virtual machine', link: '/tutorials/cluster-and-vm' },
            { text: '4 · A parallel computation',       link: '/tutorials/parallel' },
          ] },
        ]
      },
      {
        text: 'Say what it needs', collapsed: true,
        items: [
          { text: 'What a project needs',   link: '/guide/environments' },
          { text: 'Your machines',          link: '/guide/machines' },
          { text: 'Over ssh',               link: '/guide/ssh' },
          { text: 'Slurm clusters',         link: '/guide/slurm' },
          { text: 'How errand gets there',  link: '/guide/means' },
          { text: 'Choosing by tags',       link: '/guide/tags' },
          { text: 'Smart sync',             link: '/guide/sync' },
        ]
      },
      {
        text: 'No babysitting', collapsed: true,
        items: [
          { text: 'Running a command',        link: '/guide/running' },
          { text: 'Let it run: --batch, attach', link: '/guide/detached' },
          { text: 'What is running',          link: '/guide/status' },
          { text: 'Several runs: grids',      link: '/guide/matrices' },
          { text: 'Several processes (MPI)',  link: '/guide/mpi' },
          { text: 'Agents and keeping warm',  link: '/guide/agents' },
        ]
      },
      {
        text: 'No bookkeeping', collapsed: true,
        items: [
          { text: 'Results and records',      link: '/guide/output' },
          { text: 'Every run: errand web',    link: '/guide/web' },
          { text: 'Steps, curves and views',  link: '/guide/steps' },
        ]
      },
      {
        text: 'No cleaning up', collapsed: true,
        items: [
          { text: 'Caches',                   link: '/guide/caching' },
          { text: 'Where errand writes',      link: '/guide/storage' },
          { text: 'Automatic installations',  link: '/guide/upkeep' },
        ]
      },
      { text: 'Using errand from a coding agent', link: '/guide/coding-agents' },
      {
        text: 'More', collapsed: true,
        items: [
          { text: 'Running a suite', link: '/guide/runners/', collapsed: true, items: [
            { text: 'Adopting a suite',        link: '/guide/runners/adopting' },
            { text: 'Pytest',                  link: '/guide/runners/pytest' },
            { text: 'Catch2',                  link: '/guide/runners/catch2' },
            { text: 'Cargo',                   link: '/guide/runners/cargo' },
            { text: 'Scripts and executables', link: '/guide/runners/scripts' },
            { text: 'Writing a runner',        link: '/guide/runners/writing' },
          ] },
          { text: 'Writing entries',          link: '/guide/declaring-work' },
          { text: 'Sharing a machine',        link: '/guide/machine' },
          { text: 'Servers kept while used',  link: '/guide/serve' },
          { text: 'In any language',          link: '/guide/protocol' },
        ]
      },
      {
        text: 'Reference', collapsed: true,
        items: [
          { text: 'Command line',    link: '/reference/cli' },
          { text: 'Python API',      link: '/reference/python-api' },
          { text: 'Tag expressions', link: '/reference/expressions' },
          { text: 'Configuration',   link: '/guide/configuration' },
        ]
      },
    ],

    socialLinks: [
      { icon: 'github', link: 'https://github.com/errand-run/errand' }
    ],

    search: { provider: 'local' },

    outline: { level: [ 2, 3 ] },

    editLink: {
      pattern: 'https://github.com/errand-run/errand/edit/main/docs/:path',
      text: 'Edit this page on GitHub'
    },

    footer: {
      message: 'MIT licensed. Status: everything documented here works; the API may still move.',
      copyright: 'errand — H. Leclerc'
    }
  }
} )

import { defineConfig } from 'vitepress'

export default defineConfig( {
  title: "errand",
  description: "Run it there as if it were here: errand runs your work through layers of places, ssh, containers, Slurm, virtual machines, with files synced both ways, runs you watch and talk with, and caches on every machine.",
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
            { text: '1 · Four environments',              link: '/tutorials/environments' },
            { text: '2 · Numbers over two machines',      link: '/tutorials/two-machines' },
            { text: '3 · A cluster and a virtual machine',     link: '/tutorials/cluster-and-vm' },
            { text: '4 · A parallel computation',         link: '/tutorials/parallel' },
          ] },
        ]
      },
      {
        text: 'Run it there', collapsed: true,
        items: [
          { text: 'Running a command',        link: '/guide/running' },
          { text: 'Environments',             link: '/guide/environments' },
          { text: 'Layers', link: '/guide/layers/', collapsed: true, items: [
            { text: 'Ssh',                       link: '/guide/layers/ssh' },
            { text: 'Slurm',                     link: '/guide/layers/slurm' },
            { text: 'Apptainer, Docker, Podman', link: '/guide/layers/containers' },
            { text: 'Micromamba, Conda',         link: '/guide/layers/micromamba' },
            { text: 'Venv, Uv',                  link: '/guide/layers/venv' },
            { text: 'Nix, Guix',                 link: '/guide/layers/nix-guix' },
            { text: 'Module',                    link: '/guide/layers/module' },
            { text: 'Mpi',                       link: '/guide/layers/mpi' },
            { text: 'Preload',                   link: '/guide/layers/preload' },
            { text: 'Vars',                      link: '/guide/layers/vars' },
            { text: 'Windows VM',                link: '/guide/layers/windows' },
            { text: 'WindowsBox',                link: '/guide/layers/windows-box' },
            { text: 'Missing',                   link: '/guide/layers/missing' },
          ] },
          { text: 'Choosing by tags',         link: '/guide/tags' },
          { text: 'Smart sync',               link: '/guide/sync' },
          { text: 'Automatic installations',  link: '/guide/upkeep' },
          { text: 'Let it run: --batch, attach', link: '/guide/detached' },
          { text: 'What is running',          link: '/guide/status' },
          { text: 'Agents and keeping warm',  link: '/guide/agents' },
          { text: 'Several runs: grids',      link: '/guide/matrices' },
          { text: 'Several processes (MPI)',  link: '/guide/mpi' },
        ]
      },
      {
        text: 'Watch it live', collapsed: true,
        items: [
          { text: 'Every run: errand web',    link: '/guide/web' },
          { text: 'Steps, curves and views',  link: '/guide/steps' },
          { text: 'Results and records',      link: '/guide/output' },
        ]
      },
      {
        text: 'A cache on every machine', collapsed: true,
        items: [
          { text: 'Caches',                   link: '/guide/caching' },
          { text: 'Where errand writes',      link: '/guide/storage' },
        ]
      },
      {
        text: 'Talk with the run', collapsed: true,
        items: [
          { text: 'Sharing a machine',        link: '/guide/machine' },
          { text: 'Servers kept while used',  link: '/guide/serve' },
          { text: 'In any language',          link: '/guide/protocol' },
        ]
      },
      {
        text: 'Test suites and entries', collapsed: true,
        items: [
          { text: 'Running a suite', link: '/guide/runners/', collapsed: true, items: [
            { text: 'Adopting a suite',        link: '/guide/runners/adopting' },
            { text: 'Pytest',                  link: '/guide/runners/pytest' },
            { text: 'Catch2',                  link: '/guide/runners/catch2' },
            { text: 'Cargo',                   link: '/guide/runners/cargo' },
            { text: 'Scripts and executables', link: '/guide/runners/scripts' },
            { text: 'Writing a runner',        link: '/guide/runners/writing' },
          ] },
          { text: 'Writing entries', link: '/guide/declaring-work' },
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

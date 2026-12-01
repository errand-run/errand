---
search: false
sidebar: false
aside: false
---

# Output files

This page moved: [Results and records](/guide/output).

<script setup>
import { onMounted } from 'vue'
import { withBase } from 'vitepress'
// the old anchors, to where each one went
const moved = {
  "result-yaml": "/guide/output#what-a-run-directory-holds",
  "output-txt": "/guide/output#what-a-run-directory-holds",
  "summary-yaml": "/guide/output#summaries",
  "latest": "/guide/output#the-runs-tree",
  "what-else-is-on-disk": "/guide/output#what-else-is-on-disk",
  "writing-your-own-files": "/guide/output#what-a-run-directory-holds"
}
onMounted( () => {
  const to = moved[ decodeURIComponent( location.hash.slice( 1 ) ) ] || "/guide/output"
  location.replace( withBase( to ) )
} )
</script>

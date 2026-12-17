---
layout: false
---

<script setup>
import { useRouter, withBase } from 'vitepress'
import { onMounted } from 'vue'
const router = useRouter()
onMounted(() => router.go(withBase('/en/guides/services-port')))
</script>

<div style="padding: 2rem; font-family: var(--vp-font-family-base);">
  <p>This page has moved to the Service Center. Redirecting…</p>
  <p>If you are not redirected automatically, open <a :href="withBase('/en/guides/services-port')">Port Services (TCP / UDP)</a>.</p>
</div>

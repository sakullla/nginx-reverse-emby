---
layout: false
---

<script setup>
import { useRouter, withBase } from 'vitepress'
import { onMounted } from 'vue'
const router = useRouter()
onMounted(() => router.go(withBase('/guides/services-web')))
</script>

<div style="padding: 2rem; font-family: var(--vp-font-family-base);">
  <p>页面已移动至服务中心。正在跳转…</p>
  <p>如果没有自动跳转，请点击 <a :href="withBase('/guides/services-web')">网站服务（HTTP / HTTPS）</a>。</p>
</div>

<script setup>
import { useData, withBase } from 'vitepress'

const { lang, frontmatter: copy } = useData()
const to = (path) => withBase((lang.value === 'en-US' ? '/en/' : '/') + path)

const symbols = {
  media: 'M3 5h18v14H3z M10 9l5 3-5 3z',
  web: 'M2 12h20 M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20 M12 2c-6 6-6 14 0 20c6-6 6-14 0-20',
  port: 'M3 7h17l-4-4 M21 17H4l4 4 M16 11l4-4 M8 13l-4 4'
}
</script>

<template>
  <main class="start-here">
    <div class="intro">
      <div>
        <span class="eyebrow">{{ copy.eyebrow }}</span>
        <h1>{{ copy.titleLine }} <br><span>{{ copy.accentLine }}</span></h1>
        <p>{{ copy.description }}</p>
        <nav class="actions" :aria-label="copy.start">
          <a class="primary" :href="to('getting-started/quickstart')">{{ copy.start }} <span aria-hidden="true">→</span></a>
          <a :href="to('getting-started/deploy')">{{ copy.install }}</a>
        </nav>
      </div>
      <figure>
        <a :href="withBase('/screenshots/panel-services-list.png')" target="_blank" rel="noopener">
          <img :src="withBase('/screenshots/panel-services-list.png')" :alt="copy.preview" fetchpriority="high">
        </a>
        <figcaption>{{ copy.preview }} · {{ copy.zoom }}</figcaption>
      </figure>
    </div>
    <section>
      <h2>{{ copy.heading }}</h2>
      <div class="paths">
        <a v-for="item in copy.paths" :key="item.icon" :href="to(item.link)">
          <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="symbols[item.icon]" /></svg>
          <h3>{{ item.title }}</h3>
          <p>{{ item.text }}</p>
          <span>{{ item.action }} <span aria-hidden="true">→</span></span>
        </a>
      </div>
    </section>
    <nav class="shortcuts" :aria-label="copy.more">
      <h2>{{ copy.more }}</h2>
      <a v-for="link in copy.links" :key="link.path" :href="to(link.path)">{{ link.text }} <span aria-hidden="true">↗</span></a>
    </nav>
  </main>
</template>

<style scoped>
.start-here {
  --halo: color-mix(in srgb, var(--vp-c-brand-2) 13%, transparent);
  width: min(1184px, 100% - 96px);
  margin-inline: auto;
  padding: clamp(46px, 5vw, 76px) 0;
  overflow-wrap: anywhere;
}
.intro {
  display: grid;
  grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
  gap: clamp(32px, 4vw, 72px);
  align-items: center;
  margin-bottom: clamp(36px, 4vw, 62px);
}
.eyebrow {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  font-weight: 650;
  color: var(--vp-c-brand-1);
}
.eyebrow::before { content: ''; width: 26px; height: 2px; background: currentColor; }
h1 {
  margin: 20px 0;
  font-size: clamp(38px, 4.15vw, 62px);
  letter-spacing: -.045em;
  line-height: 1.14;
  font-weight: 750;
  text-wrap: balance;
}
h1 span, .paths svg, .paths span, .shortcuts a:hover { color: var(--vp-c-brand-1); }
p, figcaption { color: var(--vp-c-text-2); }
p { line-height: 1.75; }
.intro p { font-size: 17px; max-width: 44ch; }
.actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 26px; }
.actions a {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 10px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 12px;
  padding: 11px 20px;
  font-size: 15px;
  font-weight: 600;
}
.actions a:hover { border-color: var(--vp-c-brand-1); }
.actions .primary { color: white; background: var(--vp-c-brand-3); border-color: transparent; box-shadow: 0 5px 16px var(--halo); }
.actions .primary:hover { background: #1847bc; }
figure { margin: 0; min-width: 0; }
figure a {
  display: block;
  cursor: zoom-in;
  padding: clamp(6px, .8vw, 12px);
  border: 1px solid var(--halo);
  border-radius: 22px;
  background: linear-gradient(130deg, var(--halo), var(--vp-c-bg-soft));
  box-shadow: 0 20px 50px -18px var(--halo);
}
img { width: 100%; max-height: 440px; object-fit: cover; object-position: top; border-radius: 12px; }
figcaption { text-align: center; margin-top: 12px; font-size: 13px; }
h2 { font-size: clamp(22px, 2vw, 28px); line-height: 1.3; font-weight: 650; letter-spacing: -.025em; }
.paths { display: grid; grid-template-columns: repeat(3, minmax(0,1fr)); gap: 18px; margin-top: 22px; }
.paths a {
  display: flex;
  flex-direction: column;
  padding: clamp(20px, 2.3vw, 30px);
  border: 1px solid var(--vp-c-divider);
  border-radius: 18px;
  background: linear-gradient(155deg, var(--vp-c-bg-soft), var(--vp-c-bg));
}
.paths a:hover { border-color: var(--vp-c-brand-1); box-shadow: 0 12px 36px -14px var(--halo); }
h3 { margin: 18px 0 8px; line-height: 1.4; font-size: 20px; font-weight: 650; }
.paths p { flex: 1; margin-bottom: 18px; font-size: 15px; }
.paths span, .shortcuts a { font-size: 15px; font-weight: 600; }
.shortcuts { margin-top: 48px; padding-top: 20px; display: flex; align-items: center; flex-wrap: wrap; gap: 4px 32px; border-top: 1px solid var(--vp-c-divider); }
.shortcuts h2 { font-size: 18px; margin-right: auto; }
.shortcuts a { display: inline-flex; gap: 6px; align-items: center; min-height: 44px; }
.shortcuts span { color: var(--vp-c-text-2); }
@media (max-width: 959px) {
  .start-here { width: min(690px, 100% - 48px); }
  .intro, .paths { grid-template-columns: 1fr; }
  .intro p { max-width: none; }
  .paths a { display: grid; grid-template-columns: 28px 1fr; column-gap: 16px; }
  .paths h3 { margin-top: 0; }
  .paths p, .paths a > span { grid-column: 2; }
  .paths p { margin-bottom: 10px; }
  .shortcuts h2 { width: 100%; margin-bottom: 8px; }
}
@media (max-width: 480px) {
  .start-here { padding: 32px 0 44px; }
  h1 { font-size: clamp(29px, 8.8vw, 42px); }
  .intro { gap: 24px; margin-bottom: 32px; }
  .intro p { font-size: 16px; }
  figcaption { font-size: 12px; }
  .actions { gap: 8px; margin-top: 18px; }
  .actions a { padding-inline: 14px; font-size: 14px; }
  .paths { gap: 12px; }
  .paths a { padding: 18px; column-gap: 10px; }
  h3 { font-size: 18px; }
  .shortcuts { margin-top: 28px; gap: 0 20px; }
}
@media (max-width: 364px) {
  .actions a { width: 100%; }
}
</style>

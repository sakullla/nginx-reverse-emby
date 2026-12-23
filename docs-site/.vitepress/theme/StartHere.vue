<script setup>
import { useData, withBase } from 'vitepress'

const { lang, frontmatter: copy } = useData()
const to = (path) => withBase((lang.value === 'en-US' ? '/en/' : '/') + path)

const symbols = {
  media: 'M3 5h18v14H3z M10 9l5 3-5 3z',
  web: 'M2 12h20 M12 2a10 10 0 1 0 0 20a10 10 0 1 0 0-20 M12 2c-6 6-6 14 0 20c6-6 6-14 0-20',
  port: 'M3 7h17l-4-4 M21 17H4l4 4 M16 11l4-4 M8 13l-4 4',
  bolt: 'M13 2L3 14h7l-1 8 10-12h-7z',
  lock: 'M5 11h14v10H5z M8 11V7a4 4 0 0 1 8 0v4',
  layers: 'M12 2L2 7l10 5 10-5-10-5z M2 17l10 5 10-5 M2 12l10 5 10-5',
  network: 'M12 5a2 2 0 1 0 0-4 2 2 0 0 0 0 4z M5 21a2 2 0 1 0 0-4 2 2 0 0 0 0 4z M19 21a2 2 0 1 0 0-4 2 2 0 0 0 0 4z M12 5v6 M12 11l-6 6 M12 11l6 6',
  cpu: 'M7 7h10v10H7z M9 2v3 M15 2v3 M9 19v3 M15 19v3 M2 9h3 M2 15h3 M19 9h3 M19 15h3'
}
</script>

<template>
  <main class="start-here">
    <section class="intro">
      <div class="intro-copy">
        <span class="eyebrow">{{ copy.eyebrow }}</span>
        <h1>
          {{ copy.titleLine }}
          <br />
          <span class="accent">{{ copy.accentLine }}</span>
        </h1>
        <p class="lead">{{ copy.description }}</p>

        <ul v-if="copy.pills?.length" class="pills" aria-label="Highlights">
          <li v-for="pill in copy.pills" :key="pill">{{ pill }}</li>
        </ul>

        <nav class="actions" :aria-label="copy.start">
          <a class="primary" :href="to('getting-started/quickstart')">
            {{ copy.start }} <span aria-hidden="true">→</span>
          </a>
          <a class="secondary" :href="to('getting-started/deploy')">
            {{ copy.install }}
          </a>
          <a class="ghost" :href="to('getting-started/core-concepts')">
            {{ copy.concepts }}
          </a>
        </nav>
      </div>

      <figure class="preview-frame">
        <a :href="withBase('/screenshots/panel-services-list.png')" target="_blank" rel="noopener">
          <img
            :src="withBase('/screenshots/panel-services-list.png')"
            :alt="copy.preview"
            fetchpriority="high"
          />
        </a>
        <figcaption>{{ copy.preview }} · {{ copy.zoom }}</figcaption>
      </figure>
    </section>

    <section v-if="copy.steps?.length" class="section-block">
      <div class="section-head">
        <h2>{{ copy.stepsHeading }}</h2>
        <p v-if="copy.stepsLead">{{ copy.stepsLead }}</p>
      </div>
      <ol class="steps-grid">
        <li v-for="(step, idx) in copy.steps" :key="step.title" class="step-card">
          <span class="step-num">0{{ idx + 1 }}</span>
          <h3>{{ step.title }}</h3>
          <p>{{ step.text }}</p>
          <code v-if="step.hint" class="step-hint">{{ step.hint }}</code>
        </li>
      </ol>
    </section>

    <section class="section-block">
      <div class="section-head">
        <h2>{{ copy.heading }}</h2>
        <p v-if="copy.pathsLead">{{ copy.pathsLead }}</p>
      </div>
      <div class="paths">
        <a v-for="item in copy.paths" :key="item.icon" :href="to(item.link)" class="path-card">
          <div class="icon-badge">
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path :d="symbols[item.icon] || symbols.web" />
            </svg>
          </div>
          <h3>{{ item.title }}</h3>
          <p>{{ item.text }}</p>
          <span class="card-cta">{{ item.action }} <span aria-hidden="true">→</span></span>
        </a>
      </div>
    </section>

    <section v-if="copy.features?.length" class="section-block">
      <div class="section-head">
        <h2>{{ copy.featuresHeading }}</h2>
        <p v-if="copy.featuresLead">{{ copy.featuresLead }}</p>
      </div>
      <div class="features-grid">
        <article v-for="feat in copy.features" :key="feat.title" class="feature-card">
          <div class="icon-badge small">
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path :d="symbols[feat.icon] || symbols.bolt" />
            </svg>
          </div>
          <h3>{{ feat.title }}</h3>
          <p>{{ feat.text }}</p>
        </article>
      </div>
    </section>

    <nav class="shortcuts" :aria-label="copy.more">
      <h2>{{ copy.more }}</h2>
      <div class="shortcut-links">
        <a v-for="link in copy.links" :key="link.path" :href="to(link.path)">
          {{ link.text }} <span aria-hidden="true">↗</span>
        </a>
      </div>
    </nav>
  </main>
</template>

<style scoped>
.start-here {
  --halo: color-mix(in srgb, var(--vp-c-brand-2) 15%, transparent);
  --halo-strong: color-mix(in srgb, var(--vp-c-brand-2) 26%, transparent);
  width: min(1200px, 100% - 72px);
  margin-inline: auto;
  padding: clamp(40px, 5vw, 72px) 0 64px;
  overflow-wrap: anywhere;
}

.intro {
  display: grid;
  grid-template-columns: minmax(0, 5.2fr) minmax(0, 6.8fr);
  gap: clamp(28px, 4vw, 64px);
  align-items: center;
  margin-bottom: clamp(44px, 5vw, 76px);
}

.eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px 12px;
  border-radius: 999px;
  font-size: 13px;
  font-weight: 650;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  border: 1px solid color-mix(in srgb, var(--vp-c-brand-2) 24%, transparent);
}

h1 {
  margin: 18px 0 16px;
  font-size: clamp(36px, 4vw, 58px);
  letter-spacing: -0.04em;
  line-height: 1.13;
  font-weight: 800;
  text-wrap: balance;
}

.accent {
  background: linear-gradient(120deg, var(--vp-c-brand-1) 0%, var(--vp-c-accent) 100%);
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.lead {
  font-size: 17px;
  line-height: 1.75;
  color: var(--vp-c-text-2);
  max-width: 48ch;
  margin: 0;
}

.pills {
  list-style: none;
  padding: 0;
  margin: 20px 0 0;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.pills li {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--vp-c-text-2);
  background: var(--vp-c-bg-soft);
  border: 1px solid var(--vp-c-divider);
  border-radius: 8px;
  padding: 4px 10px;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 24px;
}

.actions a {
  display: inline-flex;
  justify-content: center;
  align-items: center;
  gap: 8px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 12px;
  padding: 11px 20px;
  font-size: 15px;
  font-weight: 600;
  transition: transform 0.16s ease, border-color 0.16s ease, background-color 0.16s ease, box-shadow 0.16s ease;
}

.actions a:hover {
  transform: translateY(-1px);
  border-color: var(--vp-c-brand-1);
}

.actions .primary {
  color: #ffffff;
  background: var(--vp-c-brand-2);
  border-color: transparent;
  box-shadow: 0 8px 22px -6px var(--halo-strong);
}

.actions .primary:hover {
  background: var(--vp-c-brand-3);
}

.actions .ghost {
  border-color: transparent;
  background: transparent;
  color: var(--vp-c-text-2);
  padding-inline: 12px;
}

.actions .ghost:hover {
  color: var(--vp-c-brand-1);
  border-color: transparent;
}

.preview-frame {
  margin: 0;
  min-width: 0;
}

.preview-frame a {
  display: block;
  cursor: zoom-in;
  padding: clamp(8px, 1vw, 12px);
  border: 1px solid var(--halo-strong);
  border-radius: 20px;
  background: linear-gradient(135deg, var(--halo), var(--vp-c-bg-soft));
  box-shadow: 0 24px 56px -22px var(--halo-strong);
  transition: transform 0.2s ease;
}

.preview-frame a:hover {
  transform: translateY(-2px);
}

.preview-frame img {
  width: 100%;
  max-height: 440px;
  object-fit: cover;
  object-position: top;
  border-radius: 12px;
  display: block;
}

figcaption {
  text-align: center;
  margin-top: 12px;
  font-size: 13px;
  color: var(--vp-c-text-2);
}

.section-block {
  margin-top: clamp(44px, 5vw, 68px);
}

.section-head {
  margin-bottom: 22px;
}

.section-head h2 {
  font-size: clamp(22px, 2.2vw, 30px);
  line-height: 1.3;
  font-weight: 700;
  letter-spacing: -0.025em;
  margin: 0;
}

.section-head p {
  margin: 8px 0 0;
  font-size: 15.5px;
  color: var(--vp-c-text-2);
}

.steps-grid {
  list-style: none;
  padding: 0;
  margin: 0;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.step-card {
  position: relative;
  padding: 22px;
  border-radius: 16px;
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg-soft);
}

.step-num {
  display: inline-block;
  font-size: 12px;
  font-weight: 750;
  letter-spacing: 0.06em;
  color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-soft);
  padding: 3px 9px;
  border-radius: 999px;
}

.step-card h3 {
  margin: 12px 0 6px;
  font-size: 18px;
  font-weight: 650;
  line-height: 1.35;
}

.step-card p {
  margin: 0;
  font-size: 14.5px;
  line-height: 1.7;
  color: var(--vp-c-text-2);
}

.step-hint {
  display: inline-block;
  margin-top: 12px;
  font-size: 12.5px;
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--vp-c-bg);
  border: 1px solid var(--vp-c-divider);
  color: var(--vp-c-brand-1);
}

.paths {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
}

.path-card {
  display: flex;
  flex-direction: column;
  padding: clamp(20px, 2.2vw, 28px);
  border: 1px solid var(--vp-c-divider);
  border-radius: 18px;
  background: linear-gradient(155deg, var(--vp-c-bg-soft), var(--vp-c-bg));
  transition: transform 0.16s ease, border-color 0.16s ease, box-shadow 0.16s ease;
}

.path-card:hover {
  transform: translateY(-2px);
  border-color: var(--vp-c-brand-1);
  box-shadow: 0 14px 36px -16px var(--halo-strong);
}

.icon-badge {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--vp-c-brand-soft);
  color: var(--vp-c-brand-1);
}

.icon-badge.small {
  width: 38px;
  height: 38px;
  border-radius: 10px;
}

.path-card h3 {
  margin: 16px 0 8px;
  line-height: 1.35;
  font-size: 19px;
  font-weight: 650;
}

.path-card p {
  flex: 1;
  margin: 0 0 16px;
  font-size: 14.5px;
  line-height: 1.7;
  color: var(--vp-c-text-2);
}

.card-cta {
  font-size: 14.5px;
  font-weight: 650;
  color: var(--vp-c-brand-1);
}

.features-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.feature-card {
  padding: 20px 22px;
  border-radius: 16px;
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg);
}

.feature-card h3 {
  margin: 14px 0 6px;
  font-size: 17px;
  font-weight: 650;
  line-height: 1.35;
}

.feature-card p {
  margin: 0;
  font-size: 14px;
  line-height: 1.7;
  color: var(--vp-c-text-2);
}

.shortcuts {
  margin-top: 52px;
  padding-top: 22px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px 28px;
  border-top: 1px solid var(--vp-c-divider);
}

.shortcuts h2 {
  font-size: 17px;
  font-weight: 650;
  margin: 0;
  margin-right: auto;
}

.shortcut-links {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 24px;
}

.shortcuts a {
  display: inline-flex;
  gap: 5px;
  align-items: center;
  min-height: 40px;
  font-size: 14.5px;
  font-weight: 600;
  color: var(--vp-c-text-1);
}

.shortcuts a:hover {
  color: var(--vp-c-brand-1);
}

.shortcuts span {
  color: var(--vp-c-text-2);
}

@media (max-width: 959px) {
  .start-here {
    width: min(720px, 100% - 48px);
  }
  .intro,
  .paths,
  .steps-grid {
    grid-template-columns: 1fr;
  }
  .features-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .lead {
    max-width: none;
  }
  .shortcuts h2 {
    width: 100%;
  }
}

@media (max-width: 600px) {
  .start-here {
    width: calc(100% - 32px);
    padding: 28px 0 44px;
  }
  .features-grid {
    grid-template-columns: 1fr;
  }
  h1 {
    font-size: clamp(29px, 8.5vw, 42px);
  }
  .actions a {
    padding-inline: 14px;
    font-size: 14px;
  }
}
</style>

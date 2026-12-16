<template>
  <div class="notifications-page" data-testid="notifications-page">
    <SettingsAlerts :embedded="false" />
  </div>
</template>

<script setup>
import SettingsAlerts from '../components/settings/SettingsAlerts.vue'
import '../components/settings/design-language.css'
</script>

<style scoped>
.notifications-page {
  max-width: min(var(--page-max-width), 1200px);
  margin: 0 auto;
  width: 100%;
  box-sizing: border-box;
}

@media (max-width: 767px) {
  .notifications-page {
    max-width: 100%;
  }
}
</style>

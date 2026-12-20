<template>
  <!-- Postage stamp. The bundled fontello icon subset has no stamp/mailbox glyph. -->
  <span class="icon stamp-icon" :class="size" aria-hidden="true">
    <svg viewBox="0 0 24 24" width="1.15em" height="1.15em" fill="none" stroke="currentColor" stroke-width="1.6"
      stroke-linecap="round" stroke-linejoin="round">
      <rect x="3.5" y="2.5" width="17" height="19" rx="0.6" stroke-dasharray="1.5 1.6" />
      <rect x="7" y="6" width="10" height="8.5" rx="0.4" />
      <path d="M8.6 12.8l2.4-2.7 1.6 1.7 1.3-1.3 1.6 2.3" stroke-width="1.2" />
      <path d="M8 18h8" />
    </svg>
  </span>
</template>

<script>
export default {
  props: {
    size: { type: String, default: '' },
  },
};
</script>

<style scoped>
.stamp-icon svg {
  vertical-align: middle;
}
</style>

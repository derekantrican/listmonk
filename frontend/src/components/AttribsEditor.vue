<template>
  <div class="attribs-editor">
    <p v-if="entries.length === 0" class="has-text-grey is-size-7">
      {{ isArray ? '[ ]' : '{ }' }}
    </p>

    <div v-for="e in entries" :key="e.key" class="attrib-row">
      <template v-if="isNested(e.value)">
        <div class="attrib-key has-text-weight-semibold">{{ e.key }}</div>
        <div class="attrib-nested">
          <attribs-editor :value="e.value" @change="(path, v) => $emit('change', [e.key, ...path], v)" />
        </div>
      </template>

      <template v-else>
        <div class="attrib-key">{{ e.key }}</div>
        <div class="attrib-control">
          <b-switch v-if="typeof e.value === 'boolean'" :value="e.value"
            @input="(v) => $emit('change', [e.key], v)">
            {{ e.value ? 'true' : 'false' }}
          </b-switch>

          <b-numberinput v-else-if="typeof e.value === 'number'" :value="e.value" step="any"
            controls-position="compact" class="attrib-number" @input="(v) => onNumber(e.key, v)" />

          <b-input v-else-if="typeof e.value === 'string'" :value="e.value"
            @input="(v) => $emit('change', [e.key], v)" />

          <span v-else class="has-text-grey is-family-monospace is-size-7">null</span>
        </div>
      </template>
    </div>
  </div>
</template>

<script>
import Vue from 'vue';

// Renders controls for the attributes that are present in `value` (an object or array), recursing into nested
// objects/arrays. It never mutates `value`: every edit is emitted as change(path, newValue), where path is the list of
// keys/indices from this level down to the edited leaf.
export default Vue.extend({
  name: 'AttribsEditor',

  props: {
    value: { type: [Object, Array], required: true },
  },

  computed: {
    isArray() {
      return Array.isArray(this.value);
    },

    entries() {
      if (this.isArray) {
        return this.value.map((v, i) => ({ key: i, value: v }));
      }
      return Object.keys(this.value).map((k) => ({ key: k, value: this.value[k] }));
    },
  },

  methods: {
    isNested(v) {
      return v !== null && typeof v === 'object';
    },

    onNumber(key, v) {
      // Clearing the field gives null/NaN. Ignore it rather than turning the attribute into a null.
      if (typeof v !== 'number' || Number.isNaN(v)) {
        return;
      }
      this.$emit('change', [key], v);
    },
  },
});
</script>

<style scoped>
.attrib-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 1rem;
  padding: 0.35rem 0;
  border-bottom: 1px solid #f0f0f0;
}
.attrib-row:last-child {
  border-bottom: 0;
}
.attrib-key {
  flex: 0 0 12rem;
  word-break: break-all;
  font-family: monospace;
}
.attrib-control {
  flex: 1 1 12rem;
  min-width: 0;
  display: flex;
  align-items: center;
}
/* The global `.field:not(:last-child)` margin and stray input margins would push it off-center in the row */
.attrib-control >>> .b-numberinput.field {
  margin-bottom: 0;
  max-width: 14rem;
}
.attrib-control >>> .b-numberinput .control,
.attrib-control >>> .b-numberinput .input {
  margin: 0;
}
.attrib-nested {
  flex: 1 1 100%;
  padding-left: 1rem;
  border-left: 2px solid #eee;
}
</style>

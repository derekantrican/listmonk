<template>
  <section class="stannp-sender wrap">
    <b-notification v-if="settingsTestMode" type="is-info" :closable="false" class="is-size-7">
      Stannp <strong>test mode</strong> is on in Settings: every letter is rendered as a free sample PDF and nothing is
      printed or posted.
    </b-notification>

    <!-- Recipients -->
    <div class="is-flex is-justify-content-space-between is-align-items-center mb-3">
      <h5 class="title is-6 mb-0">
        Recipients
        <span class="has-text-grey has-text-weight-normal">
          ({{ ready.length }} ready<template v-if="incomplete.length">, {{ incomplete.length }} with incomplete
            addresses</template>)
        </span>
      </h5>
      <b-button size="is-small" icon-left="refresh" :loading="loadingRecipients" @click="getRecipients">
        Refresh
      </b-button>
    </div>
    <p class="is-size-7 has-text-grey mb-3">
      Subscribers on this campaign's lists whose delivery preference is <em>Physical mail</em>
      (set on the subscriber's Delivery tab). Unsubscribed and blocklisted subscribers are excluded.
    </p>

    <b-table :data="recipients" :loading="loadingRecipients" :paginated="recipients.length > 10" per-page="10"
      class="mb-5" narrowed hoverable>
      <b-table-column v-slot="props" field="name" label="Name">
        {{ props.row.name }}<br>
        <span class="is-size-7 has-text-grey">{{ props.row.email }}</span>
      </b-table-column>
      <b-table-column v-slot="props" field="address" label="Address">
        <span class="is-size-7">{{ formatAddress(props.row.address) }}</span>
      </b-table-column>
      <b-table-column v-slot="props" field="missing" label="Status">
        <b-tag v-if="!props.row.missing.length" type="is-success is-light">
          Ready
        </b-tag>
        <b-tag v-else type="is-warning is-light">
          Missing {{ props.row.missing.join(', ') }}
        </b-tag>
      </b-table-column>
      <template #empty>
        <p class="has-text-grey has-text-centered is-size-7">
          No subscribers on this campaign's lists prefer physical mail.
        </p>
      </template>
    </b-table>

    <!-- Letter -->
    <h5 class="title is-6">
      Letter
    </h5>
    <b-field>
      <b-upload v-model="file" accept="application/pdf,.pdf" drag-drop expanded :disabled="isRunning">
        <section class="section has-text-centered py-5">
          <b-icon icon="file-upload-outline" size="is-medium" />
          <p v-if="file">
            <strong>{{ file.name }}</strong>
            <span class="has-text-grey">({{ (file.size / 1024).toFixed(0) }} KB)</span>
          </p>
          <p v-else class="has-text-grey">
            Drop a PDF here or click to choose one
          </p>
        </section>
      </b-upload>
    </b-field>
    <p class="is-size-7 has-text-grey">
      A PDF of up to 25 pages. Stannp prints the recipient's address over the top-left of page one, covering whatever
      is underneath. Use the visual editor's Print button with <em>Space for mailing address</em> set to leave room,
      save as PDF, and check a test render before sending for real.
    </p>

    <div class="columns mt-3">
      <div class="column is-3">
        <b-field label="Printing">
          <b-switch v-model="duplex" :disabled="isRunning">
            {{ duplex ? 'Double-sided' : 'Single-sided' }}
          </b-switch>
        </b-field>
      </div>
      <div class="column is-4">
        <b-field label="Size">
          <b-select v-model="size" expanded :disabled="isRunning">
            <option value="">
              Account default
            </option>
            <option value="US-LETTER">
              US Letter
            </option>
            <option value="US-LETTER-XL-WINDOW">
              US Letter, XL window
            </option>
            <option value="A4">
              A4
            </option>
          </b-select>
        </b-field>
      </div>
      <div class="column is-3">
        <b-field label="Mailing class">
          <b-select v-model="mailingClass" expanded :disabled="isRunning">
            <option value="first_class">
              First Class
            </option>
            <option value="standard">
              Account default (cheaper)
            </option>
          </b-select>
        </b-field>
      </div>
      <div class="column" v-if="!settingsTestMode">
        <b-field label="Test run" message="Render free sample PDFs instead of posting real letters.">
          <b-switch v-model="test" type="is-warning" :disabled="isRunning" />
        </b-field>
      </div>
    </div>

    <p v-if="ready.length > rateLimit" class="is-size-7 has-text-grey mb-3">
      Your Stannp plan allows {{ rateLimit }} requests a minute, so this send will take about
      {{ Math.ceil(ready.length / rateLimit) }} minutes. It runs in the background: you can leave this page, but
      restarting listmonk (including saving Settings) stops it.
    </p>

    <div class="buttons">
      <b-button v-if="$can('campaigns:send')" type="is-primary" :disabled="!file || ready.length === 0 || isRunning"
        :loading="starting" @click="onSend">
        <stamp-icon /> <span>{{ sendLabel }}</span>
      </b-button>
      <b-button v-if="isRunning && $can('campaigns:send')" type="is-danger" outlined @click="onCancel">
        Stop
      </b-button>
    </div>

    <!-- Progress / results of the latest send -->
    <template v-if="job">
      <hr>
      <h5 class="title is-6">
        {{ isRunning ? 'Sending' : 'Last send' }}
        <span class="has-text-grey has-text-weight-normal">
          &middot; {{ job.fileName }} &middot; {{ $utils.niceDate(job.startedAt, true) }}
          <template v-if="job.test">
            &middot; test run
          </template>
          &middot; {{ job.firstClass ? 'First Class' : 'default class' }}
          &middot; {{ job.duplex ? 'double-sided' : 'single-sided' }}
          &middot; {{ job.size || 'default size' }}
        </span>
      </h5>
      <b-progress v-if="isRunning" :value="done" :max="job.results.length" show-value type="is-primary">
        {{ done }} / {{ job.results.length }}
      </b-progress>
      <p class="is-size-7 mb-3">
        {{ summary }} Letters also appear in your Stannp dashboard.
      </p>
      <p v-if="cost" class="mb-3">
        <strong>{{ cost.label }}: ${{ cost.total }}</strong>
        <span class="is-size-7 has-text-grey">
          ({{ cost.priced }} letter(s) priced by Stannp<template v-if="cost.projected">, about {{ cost.average }}
            each for the {{ cost.remaining }} still to go</template>)
        </span>
      </p>

      <b-table :data="job.results" narrowed :paginated="job.results.length > 20" per-page="20">
        <b-table-column v-slot="props" field="name" label="Recipient">
          {{ props.row.name }}<br>
          <span class="is-size-7 has-text-grey">{{ props.row.email }}</span>
        </b-table-column>
        <b-table-column v-slot="props" field="status" label="Status">
          <b-tag :type="statusTag(props.row.status)">
            {{ props.row.status }}
          </b-tag>
          <p v-if="props.row.error" class="is-size-7 has-text-danger">
            {{ props.row.error }}
          </p>
        </b-table-column>
        <b-table-column v-slot="props" field="letter" label="Letter">
          <template v-if="props.row.letter">
            <span v-if="props.row.letter.id && props.row.letter.id !== '0'" class="is-size-7">
              #{{ props.row.letter.id }}
            </span>
            <span v-if="props.row.letter.cost" class="is-size-7 has-text-grey ml-1">{{ props.row.letter.cost }}</span>
            <a v-if="props.row.letter.pdf" :href="props.row.letter.pdf" target="_blank" rel="noopener noreferrer"
              class="is-size-7 ml-2">
              PDF <b-icon icon="arrow-top-right" size="is-small" />
            </a>
          </template>
        </b-table-column>
      </b-table>
    </template>
  </section>
</template>

<script>
import Vue from 'vue';
import { mapState } from 'vuex';
import StampIcon from './StampIcon.vue';

const POLL_MS = 2000;

export default Vue.extend({
  components: { StampIcon },

  props: {
    campaignId: { type: Number, required: true },
  },

  data() {
    return {
      recipients: [],
      loadingRecipients: false,
      file: null,
      duplex: true,
      size: '',
      mailingClass: 'first_class',
      test: true,
      starting: false,
      job: null,
      pollTimer: null,
    };
  },

  methods: {
    getRecipients() {
      this.loadingRecipients = true;
      this.$api.getStannpRecipients(this.campaignId).then((data) => {
        this.recipients = data || [];
      }).finally(() => {
        this.loadingRecipients = false;
      });
    },

    getJob() {
      return this.$api.getStannpJob(this.campaignId).then((data) => {
        this.job = data || null;
        this.schedulePoll();
      });
    },

    schedulePoll() {
      clearTimeout(this.pollTimer);
      if (this.isRunning) {
        this.pollTimer = setTimeout(() => this.getJob(), POLL_MS);
      }
    },

    formatAddress(a) {
      if (!a) {
        return '';
      }
      const cityLine = [a.city, [a.state, a.zipcode].filter(Boolean).join(' ')].filter(Boolean).join(', ');
      return [a.company, a.address1, a.address2, cityLine, a.country].filter(Boolean).join(' · ');
    },

    statusTag(s) {
      return {
        sent: 'is-success', test: 'is-info', pending: '', skipped: 'is-warning', error: 'is-danger', cancelled: 'is-dark',
      }[s] || '';
    },

    onSend() {
      const n = this.ready.length;
      const msg = this.isTest
        ? `Render ${n} test letter(s) through Stannp? Nothing will be printed, posted or charged.`
        : `Post ${n} real letter(s) through Stannp? They'll be printed and mailed, and your Stannp account will be charged.`;

      this.$utils.confirm(msg, () => this.send());
    },

    send() {
      const fd = new FormData();
      fd.append('file', this.file);
      fd.append('test', this.isTest ? 'true' : 'false');
      fd.append('duplex', this.duplex ? 'true' : 'false');
      fd.append('size', this.size);
      fd.append('mailing_class', this.mailingClass);

      this.starting = true;
      this.$api.startStannpJob(this.campaignId, fd).then((data) => {
        this.job = data;
        this.schedulePoll();
      }).finally(() => {
        this.starting = false;
      });
    },

    onCancel() {
      this.$utils.confirm(
        'Stop sending? Letters already created stay in Stannp (cancel them there if needed).',
        () => this.$api.cancelStannpJob(this.campaignId).then(() => this.getJob()),
      );
    },
  },

  computed: {
    ...mapState(['serverConfig']),

    settingsTestMode() {
      return !!(this.serverConfig.stannp && this.serverConfig.stannp.test_mode);
    },

    isTest() {
      return this.settingsTestMode || this.test;
    },

    rateLimit() {
      return (this.serverConfig.stannp && this.serverConfig.stannp.rate_limit) || 10;
    },

    isRunning() {
      return !!this.job && this.job.status === 'running';
    },

    ready() {
      return this.recipients.filter((r) => r.missing.length === 0);
    },

    incomplete() {
      return this.recipients.filter((r) => r.missing.length > 0);
    },

    sendLabel() {
      const n = this.ready.length;
      return this.isTest ? `Test-render ${n} letter(s)` : `Send ${n} letter(s) via Stannp`;
    },

    counts() {
      const out = {
        sent: 0, test: 0, error: 0, skipped: 0, cancelled: 0, pending: 0,
      };
      (this.job ? this.job.results : []).forEach((r) => {
        out[r.status] = (out[r.status] || 0) + 1;
      });
      return out;
    },

    summary() {
      const c = this.counts;
      const parts = [c.test ? `${c.test} test letter(s) rendered` : `${c.sent} sent`];
      [['error', 'failed'], ['skipped', 'skipped'], ['cancelled', 'cancelled']].forEach(([k, label]) => {
        if (c[k]) {
          parts.push(`${c[k]} ${label}`);
        }
      });
      return `${parts.join(', ')}${this.job && this.job.status === 'cancelled' ? ' (stopped)' : ''}.`;
    },

    // Stannp prices every letter it creates, test letters included, so a test run doubles as a
    // quote. Costs are in the Stannp account's currency.
    cost() {
      if (!this.job) {
        return null;
      }
      const priced = this.job.results.filter((r) => r.letter && parseFloat(r.letter.cost) > 0);
      if (!priced.length) {
        return null;
      }
      const sum = priced.reduce((t, r) => t + parseFloat(r.letter.cost), 0);
      const average = sum / priced.length;
      // While a send runs, project the letters still waiting from the average so far.
      const remaining = this.job.results.filter((r) => r.status === 'pending').length;
      let label = this.job.test ? 'Estimated cost to send for real' : 'Cost';
      if (remaining && !this.job.test) {
        label = 'Projected cost';
      }
      return {
        label,
        total: (sum + average * remaining).toFixed(2),
        average: average.toFixed(2),
        priced: priced.length,
        remaining,
        projected: remaining > 0,
      };
    },

    done() {
      return this.job ? this.job.results.length - this.counts.pending : 0;
    },
  },

  mounted() {
    this.getRecipients();
    this.getJob();
  },

  beforeDestroy() {
    clearTimeout(this.pollTimer);
  },
});
</script>

<style scoped>
.stannp-sender .upload {
  width: 100%;
}
</style>

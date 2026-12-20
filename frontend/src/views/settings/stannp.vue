<template>
  <div class="items">
    <p class="has-text-grey mb-5">
      Post campaigns as physical letters through
      <a href="https://www.stannp.com" target="_blank" rel="noopener noreferrer">Stannp</a>.
      Subscribers receive letters when they prefer physical letters and have a mailing address (set on the
      subscriber, or by subscribers themselves on the subscription pages).
    </p>

    <div class="columns">
      <div class="column is-3">
        <b-field label="Enable Stannp">
          <b-switch v-model="data.stannp.enabled" name="stannp_enabled" :native-value="true" />
        </b-field>
      </div>
      <div class="column is-3">
        <b-field label="Region" message="Your Stannp account's API host.">
          <b-select v-model="data.stannp.region" name="stannp_region" :disabled="!data.stannp.enabled" expanded>
            <option value="us">
              US (api-us1)
            </option>
            <option value="eu">
              UK / EU (api-eu1)
            </option>
          </b-select>
        </b-field>
      </div>
      <div class="column">
        <b-field label="Test mode"
          message="Letters are rendered as sample PDFs without being printed, posted or charged. Turn off to send real mail.">
          <b-switch v-model="data.stannp.test_mode" name="stannp_test_mode" :native-value="true"
            :disabled="!data.stannp.enabled" />
        </b-field>
      </div>
    </div>

    <div class="columns">
      <div class="column">
        <b-field label="API key" :message="$t('globals.messages.passwordChange')">
          <b-input v-model="data.stannp.api_key" type="password" name="stannp_api_key"
            :disabled="!data.stannp.enabled" password-reveal autocomplete="off" />
        </b-field>
        <p class="is-size-7 has-text-grey">
          Find it in your Stannp account under Settings &rarr; API.
        </p>
      </div>
      <div class="column is-4">
        <b-field label="Requests per minute"
          message="Your plan's API rate limit. The free plan allows 10, so 100 letters take about 10 minutes.">
          <b-numberinput v-model="data.stannp.rate_limit" name="stannp_rate_limit" :min="1" :max="600"
            controls-position="compact" :disabled="!data.stannp.enabled" />
        </b-field>
      </div>
    </div>
  </div>
</template>

<script>
import Vue from 'vue';

export default Vue.extend({
  props: {
    form: {
      type: Object, default: () => { },
    },
  },

  data() {
    return {
      data: this.form,
    };
  },
});
</script>

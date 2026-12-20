<template>
  <form @submit.prevent="onSubmit">
    <div class="modal-card content" style="width: auto">
      <header class="modal-card-head">
        <b-tag v-if="isEditing" :class="[data.status, 'is-pulled-right']">
          {{ $t(`subscribers.status.${data.status}`) }}
        </b-tag>
        <h4 v-if="isEditing">
          {{ data.name }}
        </h4>
        <h4 v-else>
          {{ $t('subscribers.newSubscriber') }}
        </h4>

        <p v-if="isEditing" class="has-text-grey is-size-7">
          {{ $t('globals.fields.id') }}: <span data-cy="id"><copy-text :text="`${data.id}`" /></span>
          {{ $t('globals.fields.uuid') }}: <copy-text :text="data.uuid" />
        </p>
      </header>

      <section expanded class="modal-card-body">
        <b-field :label="$t('subscribers.email')" label-position="on-border">
          <b-input :maxlength="200" v-model="form.email" name="email" :ref="'focus'"
            :placeholder="$t('subscribers.email')" required />
        </b-field>

        <div class="columns">
          <div class="column is-8">
            <b-field :label="$t('globals.fields.name')" label-position="on-border">
              <b-input :maxlength="200" v-model="form.name" name="name" :placeholder="$t('globals.fields.name')" />
            </b-field>
          </div>
          <div class="column is-4">
            <b-field :label="$t('globals.fields.status')" label-position="on-border"
              :message="$t('subscribers.blocklistedHelp')">
              <b-select v-model="form.status" name="status" :placeholder="$t('globals.fields.status')" required
                expanded>
                <option value="enabled">
                  {{ $t('subscribers.status.enabled') }}
                </option>
                <option value="blocklisted">
                  {{ $t('subscribers.status.blocklisted') }}
                </option>
              </b-select>
            </b-field>
          </div>
        </div>

        <div class="postal mb-5">
          <div class="is-flex is-justify-content-space-between is-align-items-center mb-3">
            <b-field class="mb-0" message="">
              <b-checkbox v-model="prefersMail" :disabled="!parsedAttribs">
                Prefers physical letters
              </b-checkbox>
            </b-field>
            <b-button size="is-small" :loading="checkingAddress" :disabled="!parsedAttribs || !address.address1"
              @click="checkAddress">
              <stamp-icon size="is-small" /> <span>Check address</span>
            </b-button>
          </div>

          <p v-if="!parsedAttribs" class="has-text-danger is-size-7 mb-3">
            {{ $t('subscribers.invalidJSON') }}. Fix the attributes JSON below to edit the address.
          </p>

          <b-notification v-if="prefersMail && missingAddress.length" type="is-warning" :closable="false"
            class="is-size-7 py-2">
            Letters can't be posted until the address has: {{ missingAddress.join(', ') }}.
          </b-notification>

          <b-notification v-if="addressCheck" :type="addressCheck.matched ? 'is-success' : 'is-warning'"
            class="is-size-7 py-2" @close="addressCheck = null">
            <template v-if="addressCheck.matched">
              Found: <strong>{{ addressCheck.matchedAddress }}</strong>
              <a v-if="addressCheck.suggestion" href="#" class="ml-2" @click.prevent="useSuggestion">
                Use this address
              </a>
            </template>
            <template v-else>
              No match found. Double-check the street, city, state and ZIP.
            </template>
            <span class="has-text-grey"> (US Census geocoder: confirms the street address exists, not USPS
              delivery.)</span>
          </b-notification>

          <fieldset :disabled="!parsedAttribs">
            <div class="columns mb-0">
              <div class="column is-8">
                <b-field label="Address line 1" label-position="on-border">
                  <b-input :value="address.address1" @input="(v) => setAddress('address1', v)" name="addr_address1" />
                </b-field>
              </div>
              <div class="column is-4">
                <b-field label="Address line 2" label-position="on-border">
                  <b-input :value="address.address2" @input="(v) => setAddress('address2', v)" name="addr_address2"
                    placeholder="Apt, suite" />
                </b-field>
              </div>
            </div>
            <div class="columns mb-0">
              <div class="column is-4">
                <b-field label="City" label-position="on-border">
                  <b-input :value="address.city" @input="(v) => setAddress('city', v)" name="addr_city" />
                </b-field>
              </div>
              <div class="column is-2">
                <b-field label="State" label-position="on-border">
                  <b-input :value="address.state" @input="(v) => setAddress('state', v)" name="addr_state" />
                </b-field>
              </div>
              <div class="column is-3">
                <b-field label="ZIP / postcode" label-position="on-border">
                  <b-input :value="address.zipcode" @input="(v) => setAddress('zipcode', v)" name="addr_zipcode" />
                </b-field>
              </div>
              <div class="column is-3">
                <b-field label="Country" label-position="on-border">
                  <b-input :value="address.country" @input="(v) => setAddress('country', v.toUpperCase())"
                    name="addr_country" placeholder="US" maxlength="2" :has-counter="false" />
                </b-field>
              </div>
            </div>
            <b-field label="Company (optional)" label-position="on-border">
              <b-input :value="address.company" @input="(v) => setAddress('company', v)" name="addr_company" />
            </b-field>
          </fieldset>
        </div>

        <b-tabs type="is-boxed" :animated="false">
          <b-tab-item :label="$t('globals.terms.lists')" label-position="on-border">
            <list-selector :label="$t('subscribers.lists')" :placeholder="$t('subscribers.listsPlaceholder')"
              :message="$t('subscribers.listsHelp')" v-model="form.lists" :selected="form.lists" :all="lists.results" />
            <div class="columns">
              <div class="column is-7">
                <b-field :message="$t('subscribers.preconfirmHelp')">
                  <b-checkbox v-model="form.preconfirm" :native-value="true" :disabled="!hasOptinList">
                    {{ $t('subscribers.preconfirm') }}
                  </b-checkbox>
                </b-field>
              </div>
              <div v-if="$can('subscribers:manage') && isEditing" class="column is-5 has-text-right">
                <a href="#" @click.prevent="sendOptinConfirmation" :class="{ 'is-disabled': !hasOptinList }">
                  <b-icon icon="email-outline" size="is-small" />
                  {{ $t('subscribers.sendOptinConfirm') }}</a>
              </div>
            </div>
          </b-tab-item><!-- lists -->

          <b-tab-item :label="`${$tc('globals.terms.subscriptions', 2)} (${data.lists ? data.lists.length : 0})`"
            label-position="on-border" :disabled="!data.lists || data.lists.length === 0">
            <template v-if="data.lists">
              <b-table :data="data.lists" hoverable default-sort="createdAt" class="subscriptions">
                <b-table-column v-slot="props" field="name" :label="$tc('globals.terms.list', 1)">
                  <div>
                    <router-link v-if="!props.row.restricted" :to="`/lists/${props.row.id}`">
                      {{ props.row.name }}
                    </router-link>
                    <span v-else class="has-text-grey-light is-italic">{{ props.row.name }}</span>
                    <br />
                    <b-tag :class="props.row.optin" :data-cy="`optin-${props.row.optin}`">
                      <b-icon :icon="props.row.optin === 'double' ? 'account-check-outline' : 'account-off-outline'"
                        size="is-small" />
                      {{ ' ' }}
                      {{ $t(`lists.optins.${props.row.optin}`) }}
                    </b-tag>{{ ' ' }}
                  </div>
                </b-table-column>

                <b-table-column v-slot="props" field="status" cell-class="status" :label="$t('globals.fields.status')">
                  <b-tag :class="`status-${props.row.subscriptionStatus}`">
                    {{ $t(`subscribers.status.${props.row.subscriptionStatus}`) }}
                  </b-tag>
                  <template v-if="props.row.optin === 'double' && props.row.subscriptionMeta.optinIp">
                    <br /><span class="is-size-7">{{ props.row.subscriptionMeta.optinIp }}</span>
                  </template>
                </b-table-column>

                <b-table-column v-slot="props" field="createdAt" :label="$t('globals.fields.createdAt')">
                  {{ $utils.niceDate(props.row.subscriptionCreatedAt, true) }}
                </b-table-column>

                <b-table-column v-slot="props" field="updatedAt" :label="$t('globals.fields.updatedAt')">
                  {{ $utils.niceDate(props.row.subscriptionCreatedAt, true) }}
                </b-table-column>
              </b-table>
            </template>
          </b-tab-item><!-- subscriptions -->

          <b-tab-item :label="`${$t('globals.terms.bounces')} (${bounces.length})`" class="bounces"
            :disabled="bounces.length === 0">
            <a href="#" class="is-size-6 is-pulled-right" disabed="true" @click.prevent="deleteBounces"
              v-if="isBounceVisible">
              <b-icon icon="trash-can-outline" />
              {{ $t('globals.buttons.delete') }}
            </a>

            <b-table :data="bounces" hoverable default-sort="createdAt" class="bounces">
              <b-table-column field="campaign" :label="$tc('globals.terms.campaign', 1)" v-slot="props">
                <div v-if="props.row.campaign">
                  <router-link :to="{ name: 'bounces', query: { campaign_id: props.row.campaign.id } }">
                    {{ props.row.campaign.name }}
                  </router-link>
                </div>
              </b-table-column>

              <b-table-column field="createdAt" :label="$t('globals.fields.createdAt')" v-slot="props">
                {{ $utils.niceDate(props.row.createdAt, true) }}
              </b-table-column>

              <b-table-column field="action" :label="$t('globals.fields.type')" v-slot="props">
                <span class="is-pulled-right">
                  <a href="#" @click.prevent="toggleMeta(props.row.id)">
                    {{ props.row.source }}
                    <b-icon :icon="visibleMeta[props.row.id] ? 'arrow-up' : 'arrow-down'" />
                  </a>
                </span>
                <span class="is-clearfix" />
                <pre v-if="visibleMeta[props.row.id]">{{ props.row.meta }}</pre>
              </b-table-column>
            </b-table>
          </b-tab-item><!-- bounces -->

          <b-tab-item :label="$t('subscribers.activity')" class="activity" :disabled="!isEditing">
            <subscriber-activity v-if="isEditing && data.id" :subscriber-id="data.id" />
          </b-tab-item><!-- activity -->
        </b-tabs>

        <b-field :message="$t('subscribers.attribsHelp') + ' ' + egAttribs" class="mt-6">
          <div>
            <h5>{{ $t('globals.terms.attribs') }}</h5>
            <b-tabs v-model="attribsTab" type="is-toggle" size="is-small" :animated="false" class="attribs-tabs">
              <b-tab-item label="Interactive" value="interactive">
                <attribs-editor v-if="parsedAttribs" :value="parsedAttribs" @change="onAttribChange" />
                <p v-else class="has-text-danger is-size-7">
                  {{ $t('subscribers.invalidJSON') }}. Fix it in the JSON tab to edit it here.
                </p>
              </b-tab-item>
              <b-tab-item label="JSON" value="json">
                <b-input v-model="form.strAttribs" name="attribs" type="textarea" />
              </b-tab-item>
            </b-tabs>
            <a href="https://listmonk.app/docs/concepts" target="_blank" rel="noopener noreferrer" class="is-size-7">
              {{ $t('globals.buttons.learnMore') }} <b-icon icon="link-variant" size="is-small" />
            </a>
          </div>
        </b-field>
      </section>
      <footer class="modal-card-foot has-text-right">
        <b-button @click="$parent.close()">
          {{ $t('globals.buttons.close') }}
        </b-button>
        <b-button v-if="$can('subscribers:manage')" native-type="submit" type="is-primary"
          :loading="loading.subscribers">
          {{ $t('globals.buttons.save') }}
        </b-button>
      </footer>
    </div>
  </form>
</template>

<script>
import Vue from 'vue';
import { mapState } from 'vuex';
import ListSelector from '../components/ListSelector.vue';
import CopyText from '../components/CopyText.vue';
import SubscriberActivity from '../components/SubscriberActivity.vue';
import AttribsEditor from '../components/AttribsEditor.vue';
import StampIcon from '../components/StampIcon.vue';

export default Vue.extend({
  components: {
    ListSelector,
    CopyText,
    SubscriberActivity,
    AttribsEditor,
    StampIcon,
  },

  props: {
    data: {
      type: Object,
      default: () => ({ lists: [] }),
    },
    isEditing: Boolean,
  },

  data() {
    return {
      // Binds form input values. This is populated by subscriber props passed
      // from the parent component in mounted().
      form: {
        lists: [],
        strAttribs: '{}',
        status: 'enabled',
        preconfirm: false,
      },
      isBounceVisible: false,
      bounces: [],
      visibleMeta: {},
      attribsTab: 'interactive',
      checkingAddress: false,
      addressCheck: null,

      egAttribs: '{"job": "developer", "location": "Mars", "has_rocket": true}',
    };
  },

  methods: {
    toggleBounces() {
      this.isBounceVisible = !this.isBounceVisible;
    },

    toggleMeta(id) {
      let v = false;
      if (!this.visibleMeta[id]) {
        v = true;
      }
      Vue.set(this.visibleMeta, id, v);
    },

    deleteBounces(sub) {
      this.$utils.confirm(
        null,
        () => {
          this.$api.deleteSubscriberBounces(this.form.id).then(() => {
            this.getBounces();
            this.$utils.toast(this.$t('globals.messages.deleted', { name: sub.name }));
          });
        },
      );
    },

    getBounces() {
      this.$api.getSubscriberBounces(this.form.id).then((data) => {
        this.bounces = data;
      });
    },

    onSubmit() {
      if (this.isEditing) {
        this.updateSubscriber();
        return;
      }

      this.createSubscriber();
    },

    createSubscriber() {
      let attribs = {};
      if (this.form.strAttribs) {
        attribs = this.validateAttribs(this.form.strAttribs);
        if (!attribs) {
          return;
        }
      }

      const data = {
        email: this.form.email,
        name: this.form.name,
        status: this.form.status,
        attribs,
        preconfirm_subscriptions: this.form.preconfirm,

        // List IDs.
        lists: this.form.lists.map((l) => l.id),
      };

      this.$api.createSubscriber(data).then((d) => {
        this.$emit('finished');
        this.$parent.close();
        this.$utils.toast(this.$t('globals.messages.created', { name: d.name }));
      });
    },

    updateSubscriber() {
      let attribs = {};
      if (this.form.strAttribs) {
        attribs = this.validateAttribs(this.form.strAttribs);
        if (!attribs) {
          return;
        }
      }

      const data = {
        id: this.form.id,
        email: this.form.email,
        name: this.form.name,
        status: this.form.status,
        preconfirm_subscriptions: this.form.preconfirm,
        attribs,

        // List IDs.
        lists: this.form.lists.map((l) => l.id),
      };

      this.$api.updateSubscriber(data).then((d) => {
        this.$emit('finished');
        this.$parent.close();
        this.$utils.toast(this.$t('globals.messages.updated', { name: d.name }));
      });
    },

    sendOptinConfirmation() {
      this.$api.sendSubscriberOptin(this.form.id).then(() => {
        this.$utils.toast(this.$t('subscribers.sentOptinConfirm'));
      });
    },

    // The JSON text stays the source of truth: an interactive edit sets the value at `path` in a fresh parse of it and
    // writes it back as (re-formatted) JSON.
    onAttribChange(path, value) {
      const attribs = JSON.parse(this.form.strAttribs);
      let node = attribs;
      path.slice(0, -1).forEach((k) => { node = node[k]; });
      node[path[path.length - 1]] = value;
      this.form.strAttribs = JSON.stringify(attribs, null, 4);
    },

    // Writes attribs[key] (or removes it when empty) into the JSON text, which stays the source of truth.
    setAttrib(key, value) {
      const attribs = { ...this.parsedAttribs };
      const empty = value === '' || value === null || value === undefined
        || (typeof value === 'object' && Object.keys(value).length === 0);
      if (empty) {
        delete attribs[key];
      } else {
        attribs[key] = value;
      }
      this.form.strAttribs = JSON.stringify(attribs, null, 4);
    },

    setAddress(field, value) {
      const addr = { ...this.address };
      const v = (value || '').trim() === '' ? '' : value;
      if (v === '') {
        delete addr[field];
      } else {
        addr[field] = v;
      }
      this.setAttrib('address', addr);
    },

    checkAddress() {
      this.checkingAddress = true;
      this.addressCheck = null;
      this.$api.checkSubscriberAddress(this.address).then((data) => {
        this.addressCheck = data;
      }).finally(() => {
        this.checkingAddress = false;
      });
    },

    // Applies the checker's standardized address, keeping line 2 and the company as entered.
    useSuggestion() {
      const attribs = { ...this.parsedAttribs };
      attribs.address = { ...this.address, ...this.addressCheck.suggestion };
      this.form.strAttribs = JSON.stringify(attribs, null, 4);
      this.addressCheck = null;
    },

    validateAttribs(str) {
      // Parse and validate attributes JSON.
      let attribs = {};
      try {
        attribs = JSON.parse(str);
      } catch (e) {
        this.$utils.toast(
          `${this.$t('subscribers.invalidJSON')}: ${e.toString()}`,
          'is-danger',

          3000,
        );
        return null;
      }
      if (attribs instanceof Array) {
        this.$utils.toast('Attributes should be a map {} and not an array []', 'is-danger', 3000);
        return null;
      }

      return attribs;
    },
  },

  computed: {
    ...mapState(['lists', 'loading']),

    // null when the JSON tab's text isn't a valid JSON object, so the interactive tab can say so
    parsedAttribs() {
      const str = (this.form.strAttribs || '').trim();
      if (!str) {
        return {};
      }
      try {
        const v = JSON.parse(str);
        if (v === null) {
          return {};
        }
        return typeof v === 'object' && !Array.isArray(v) ? v : null;
      } catch (e) {
        return null;
      }
    },

    prefersMail: {
      get() {
        return !!this.parsedAttribs && this.parsedAttribs.delivery === 'mail';
      },
      set(v) {
        // Email is the default, so it's stored by removing the key.
        this.setAttrib('delivery', v ? 'mail' : '');
      },
    },

    address() {
      const a = this.parsedAttribs && this.parsedAttribs.address;
      return (a && typeof a === 'object' && !Array.isArray(a)) ? a : {};
    },

    // Mirrors the backend's check in cmd/stannp.go.
    missingAddress() {
      const a = this.address;
      const country = (a.country || 'US').toUpperCase();
      const req = { address1: 'address line 1', city: 'city', zipcode: 'ZIP / postcode' };
      if (country === 'US') {
        req.state = 'state';
      }
      return Object.keys(req).filter((k) => !String(a[k] || '').trim()).map((k) => req[k]);
    },

    hasOptinList() {
      return this.form.lists.some((l) => l.optin === 'double');
    },
  },

  mounted() {
    if (this.$props.isEditing) {
      this.form = {
        ...this.$props.data,

        // Deep-copy the lists array on to the form.
        strAttribs: JSON.stringify(this.$props.data.attribs, null, 4),
      };
    }

    if (this.form.id) {
      this.getBounces();
    }

    this.$nextTick(() => {
      this.$refs.focus.focus();
    });
  },
});
</script>

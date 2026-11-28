<script setup lang="ts">
import { ref } from 'vue'
import { ShieldCheck, Plus, Trash2, CheckCircle2, Ban, Tag } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { state } from '../state'
import { del, post } from '../api'
import type { Rule } from '../types'
const show=ref(false),error=ref(''),form=ref<Rule>({kind:'exact',pattern:'',label:'',category:'manual',action:'block',scope:'both',enabled:true})
async function save(){try{await post('/api/v1/rules',form.value);show.value=false;form.value={kind:'exact',pattern:'',label:'',category:'manual',action:'block',scope:'both',enabled:true}}catch(e:any){error.value=e.code}}
async function remove(id?:string){if(id&&confirm('Delete this rule?'))await del(`/api/v1/rules/${id}`)}
const icon=(action:string)=>action==='allow'?CheckCircle2:action==='block'?Ban:Tag
</script>
<template><section><PageHeader eyebrow="Call screening" title="Screening rules" description="The allowlist takes priority. Manually blocked numbers are always rejected."><button class="primary compact" @click="show=true"><Plus :size="17"/>Add rule</button></PageHeader>
<div class="filter-summary"><article class="card"><ShieldCheck/><div><b>Screening is on</b><p>Automatically blocks fraud and insurance sales calls</p></div></article><article class="card"><strong>{{state.snapshot?.rules.filter(r=>r.action==='block').length||0}}</strong><p>Block rules</p></article><article class="card"><strong>{{state.snapshot?.rules.filter(r=>r.action==='allow').length||0}}</strong><p>Allow rules</p></article></div>
<article class="card table-card"><div class="rule-list"><div v-for="r in state.snapshot?.rules" :key="r.id"><span class="rule-icon" :class="r.action"><component :is="icon(r.action)"/></span><div class="grow"><b>{{r.label||r.pattern}}</b><p>{{r.pattern}} · {{r.scope==='both'?'Calls and SMS':r.scope}}</p></div><span class="tag">{{r.category}}</span><button class="icon-btn" @click="remove(r.id)"><Trash2/></button></div><p v-if="!state.snapshot?.rules.length" class="empty">No local rules yet</p></div></article>
<div v-if="show" class="modal-backdrop" @click.self="show=false"><form class="modal" @submit.prevent="save"><p class="eyebrow">New rule</p><h2>Add screening rule</h2><label>Match by<select v-model="form.kind"><option value="exact">Full number</option><option value="prefix">Number prefix</option><option value="keyword">Message keyword</option><option value="regex">Regular expression</option></select></label><label>Pattern<input v-model="form.pattern" required placeholder="+98912…"/></label><label>Label<input v-model="form.label" required placeholder="Example: insurance sales"/></label><div class="form-grid"><label>Action<select v-model="form.action"><option value="block">Block</option><option value="allow">Allow</option><option value="label">Label only</option></select></label><label>Scope<select v-model="form.scope"><option value="both">Calls and SMS</option><option value="call">Calls only</option><option value="sms">Messages only</option></select></label></div><p v-if="error" class="form-error">{{error}}</p><div class="modal-actions"><button type="button" class="secondary" @click="show=false">Cancel</button><button class="primary">Save rule</button></div></form></div>
</section></template>

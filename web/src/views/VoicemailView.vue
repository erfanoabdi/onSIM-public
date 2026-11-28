<script setup lang="ts">
import { computed, ref } from 'vue'
import { Download, PhoneIncoming, Voicemail, Trash2 } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { state } from '../state'
import { del } from '../api'

const messages=computed(()=>state.snapshot?.recordings.filter(recording=>recording.kind==='voicemail')||[])
const deleting=ref('')
function callFor(callId:string){return state.snapshot?.calls.find(call=>call.id===callId)}
const time=(value:string)=>new Intl.DateTimeFormat('en',{dateStyle:'medium',timeStyle:'short'}).format(new Date(value))
async function remove(id:string){
  if(!confirm('Permanently delete this voicemail?'))return
  deleting.value=id
  try{await del(`/api/v1/recordings/${id}`)}
  finally{deleting.value=''}
}
</script>

<template>
  <section>
    <PageHeader eyebrow="Calls" title="Voicemail" description="onSIM saves messages from unanswered calls here."/>
    <article class="card table-card voicemail-list">
      <div v-for="message in messages" :key="message.id" class="table-row">
        <span class="metric-icon violet"><Voicemail/></span>
        <div class="grow">
          <b>{{callFor(message.callId)?.displayName||callFor(message.callId)?.number||'Unknown caller'}}</b>
          <p><PhoneIncoming :size="13"/>{{message.durationSeconds}} s · {{Math.ceil(message.size/1024)}} KB</p>
        </div>
        <time>{{time(message.createdAt)}}</time>
        <audio controls preload="metadata" playsinline :src="`/api/v1/recordings/${message.id}/play`"/>
        <a class="icon-btn" :href="`/api/v1/recordings/${message.id}`" download title="Download voicemail"><Download/></a>
        <button class="icon-btn danger" :disabled="deleting===message.id" title="Permanently delete voicemail" @click="remove(message.id)"><Trash2/></button>
      </div>
      <div v-if="!messages.length" class="voicemail-empty"><Voicemail/><h3>No voicemail yet</h3><p>Messages from unanswered calls appear here when voicemail is enabled.</p></div>
    </article>
  </section>
</template>

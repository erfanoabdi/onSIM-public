<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { Phone, MessageSquare, Signal, HardDrive, ArrowUpRight, ArrowDownLeft, ShieldAlert } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { state } from '../state'
import type { Call } from '../types'
const router=useRouter()
const calls=computed(()=>state.snapshot?.calls.slice(0,5)||[])
const unread=computed(()=>state.snapshot?.conversations.reduce((n,c)=>n+c.unread,0)||0)
const degraded=computed(()=>state.snapshot?.device.degraded.map(v=>({
  USB_AUDIO_UNAVAILABLE:'Call audio unavailable',
  CELLULAR_NETWORK_UNAVAILABLE:'Cellular network not registered',
  CS_VOICE_FALLBACK_UNAVAILABLE:'2G/3G voice fallback unavailable',
  MODEM_OFFLINE:'Cellular modem offline',
  GATEWAY_OFFLINE:'Phone gateway offline',
  ANDROID_AUDIO_UNAVAILABLE:'Android call audio unavailable',
}[v]||v)).join(' · ')||'')
const fmt=(v:string)=>new Intl.DateTimeFormat('en',{month:'short',day:'numeric',hour:'2-digit',minute:'2-digit'}).format(new Date(v))
const callOutcome=(call:Call)=>{
  if(call.connectedAt){
    const end=call.endedAt?new Date(call.endedAt).getTime():Date.now()
    const seconds=Math.max(0,Math.round((end-new Date(call.connectedAt).getTime())/1000))
    return `Connected ${seconds>=60?`${Math.floor(seconds/60)}m ${seconds%60}s`:`${seconds}s`}`
  }
  if(call.endReason==='rejected')return 'Declined'
  if(call.direction==='incoming')return 'Missed call'
  return call.state==='failed'?'Call failed':'No answer'
}
</script>
<template><section>
  <PageHeader eyebrow="Control panel" title="Device overview" description="Live call, SMS, and screening status."><button class="primary compact" @click="router.push('/dial')"><Phone :size="17"/>Make a call</button></PageHeader>
  <div v-if="degraded" class="alert"><ShieldAlert/><div><b>Limited service</b><p>{{degraded}}</p></div></div>
  <div class="metrics">
    <article><span class="metric-icon green"><Signal/></span><div><small>{{state.snapshot?.device.gatewayType==='android'?'Connected phone':'Phone gateway'}}</small><strong>{{state.snapshot?.device.mode==='online'?'Online':'Offline'}}</strong><p>{{state.snapshot?.device.audioCapable?'Call audio available':'Preparing call audio'}}</p></div></article>
    <article><span class="metric-icon blue"><MessageSquare/></span><div><small>Unread messages</small><strong>{{unread}}</strong><p>{{state.snapshot?.messages.length||0}} saved</p></div></article>
    <article><span class="metric-icon amber"><Phone/></span><div><small>Call history</small><strong>{{state.snapshot?.calls.length||0}}</strong><p>{{state.snapshot?.calls.filter(c=>c.direction==='incoming'&&c.state==='ended').length||0}} incoming</p></div></article>
    <article><span class="metric-icon violet"><HardDrive/></span><div><small>Storage used</small><strong>{{Math.round(state.snapshot?.device.diskUsedPct||0)}}%</strong><p>Recordings are retained indefinitely</p></div></article>
  </div>
  <div class="dashboard-grid"><article class="card"><div class="card-head"><div><p class="eyebrow">Recent activity</p><h2>Call history</h2></div><button class="text-btn" @click="router.push('/calls')">View all</button></div><div class="activity-list"><div v-for="call in calls" :key="call.id"><span class="avatar">{{call.number.slice(-2)}}</span><div class="grow"><b>{{call.displayName||call.number}}</b><p>{{callOutcome(call)}}</p></div><component :is="call.direction==='outgoing'?ArrowUpRight:ArrowDownLeft" :class="call.direction"/><time>{{fmt(call.startedAt)}}</time></div><p v-if="!calls.length" class="empty">No calls yet</p></div></article>
  <article class="card quick"><p class="eyebrow">Quick actions</p><h2>Calls and messages</h2><button @click="router.push('/dial')"><span class="metric-icon green"><Phone/></span><div><b>Make a call</b><p>Open the dial pad</p></div><ArrowUpRight/></button><button @click="router.push('/messages')"><span class="metric-icon blue"><MessageSquare/></span><div><b>Send message</b><p>Open conversations</p></div><ArrowUpRight/></button></article></div>
</section></template>

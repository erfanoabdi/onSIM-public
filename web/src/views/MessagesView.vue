<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { MessageSquarePlus, Send, Trash2, ShieldBan, ArrowLeft, Search, CheckCheck } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { refresh, state } from '../state'
import { del, post } from '../api'
import ContactPicker from '../components/ContactPicker.vue'
import GatewayRouteSelect from '../components/GatewayRouteSelect.vue'
import { selectedGatewayRoute } from '../gateways'
const selected=ref(''),compose=ref(false),number=ref(''),body=ref(''),q=ref(''),busy=ref(false),readBusy=ref(false),error=ref('')
const history=ref<HTMLElement|null>(null)
const route=useRoute()
const errorText:Record<string,string>={
  SMS_SEND_TIMEOUT:'The carrier did not confirm the SMS. The modem restarted. Try again shortly.',
  SMS_PROMPT_TIMEOUT:'The modem could not prepare the SMS. Try again shortly.',
  MODEM_OFFLINE:'The phone is reconnecting. Try again shortly.'
}
const conversations=computed(()=>state.snapshot?.conversations.filter(c=>!q.value||c.number.includes(q.value)||c.displayName?.toLocaleLowerCase().includes(q.value.toLocaleLowerCase()))||[])
const selectedName=computed(()=>state.snapshot?.conversations.find(c=>c.number===selected.value)?.displayName)
const messages=computed(()=>state.snapshot?.messages.filter(m=>m.number===selected.value&&!m.deleted)||[])
const unreadCount=computed(()=>state.snapshot?.conversations.reduce((total,item)=>total+item.unread,0)||0)
watch([selected,messages],([conversation],[previousConversation])=>{
  if (!conversation) return
  const list=history.value
  // Measure before Vue updates the list so a refresh keeps the reader's scroll position.
  if (conversation===previousConversation && list && list.scrollHeight-list.clientHeight-list.scrollTop>48) return
  void nextTick(()=>{
    const updatedList=history.value
    if (conversation===selected.value && updatedList) updatedList.scrollTop=updatedList.scrollHeight
  })
})
watch(()=>route.query.number,value=>{if(typeof value==='string'&&value){number.value=value;selected.value='';compose.value=true}},{immediate:true})
function choose(n:string){selected.value=n;compose.value=false;for(const m of messages.value.filter(m=>m.unread))post(`/api/v1/messages/${m.id}/read`)}
async function send(){busy.value=true;error.value='';const target=compose.value?number.value:selected.value;const gateway=selectedGatewayRoute.value;try{await post('/api/v1/messages',{Number:target,Body:body.value,GatewayID:gateway?.gatewayId,SubscriptionID:gateway?.subscriptionId});body.value='';selected.value=target;compose.value=false}catch(e:any){error.value=e.code}finally{busy.value=false}}
async function remove(id:string){if(confirm('Delete this message?'))await del(`/api/v1/messages/${id}`)}
async function block(){await post('/api/v1/rules',{kind:'exact',pattern:selected.value,label:'Manually blocked',category:'manual',action:'block',scope:'sms',enabled:true});}
async function readAll(){if(readBusy.value||!unreadCount.value)return;readBusy.value=true;try{await post('/api/v1/messages/read-all');await refresh()}finally{readBusy.value=false}}
const time=(v:string)=>new Intl.DateTimeFormat('en',{month:'numeric',day:'numeric',hour:'2-digit',minute:'2-digit'}).format(new Date(v))
</script>
<template><section class="messages-page"><PageHeader eyebrow="Messages" title="Messages" description="Sent and received messages are grouped by phone number."><button class="secondary compact read-all" :disabled="readBusy||!unreadCount" @click="readAll"><CheckCheck :size="17"/>{{readBusy?'Working…':`Mark all as read${unreadCount?` (${unreadCount})`:''}`}}</button><button class="primary compact" @click="compose=true;selected=''"><MessageSquarePlus :size="17"/>New text message</button></PageHeader><div class="messenger card">
  <aside class="threads" :class="{mobileHidden:selected||compose}"><label class="search"><Search/><input v-model="q" placeholder="Search conversations"/></label><button v-for="c in conversations" :key="c.id" @click="choose(c.number)" :class="{active:selected===c.number}"><span class="avatar">{{c.number.slice(-2)}}</span><div><b>{{c.displayName||c.number}}</b><p>{{c.lastBody||'Deleted'}}</p></div><span><time>{{time(c.lastAt)}}</time><i v-if="c.unread">{{c.unread}}</i></span></button><p v-if="!conversations.length" class="empty">No conversations yet</p></aside>
  <main class="chat" :class="{mobileHidden:!selected&&!compose}"><header v-if="selected"><button class="mobile-back" @click="selected=''"><ArrowLeft/></button><span class="avatar">{{selected.slice(-2)}}</span><div><b>{{selectedName||selected}}</b><small>{{selectedName?selected:'Conversation'}}</small></div><button class="icon-btn" title="Block number" @click="block"><ShieldBan/></button></header><header v-else-if="compose"><button class="mobile-back" @click="compose=false"><ArrowLeft/></button><div><b>New message</b></div></header>
    <div v-if="selected" ref="history" class="bubbles" role="region" aria-label="Message history" tabindex="0"><div v-for="m in messages" :key="m.id" class="bubble-wrap" :class="m.direction"><div class="bubble"><p>{{m.body}}</p><footer>{{time(m.createdAt)}} · {{m.status}}<button @click="remove(m.id)"><Trash2 :size="13"/></button></footer></div></div><p v-if="!messages.length" class="empty">Start conversation</p></div>
    <div v-else-if="compose" class="compose-target"><label>Recipient<input v-model="number" inputmode="tel" placeholder="+98 912 000 0000"/></label><ContactPicker v-model="number" class="recipient-contacts"/></div>
    <div v-else class="chat-empty"><MessageSquarePlus/><h3>Select a conversation</h3><p>or start a new message</p></div>
    <GatewayRouteSelect v-if="selected||compose"/>
    <form v-if="selected||compose" class="composer" @submit.prevent="send"><textarea v-model="body" maxlength="1000" placeholder="Type a message…" required/><button class="send" aria-label="Send SMS" :disabled="busy||!body||(!selected&&!number)||!selectedGatewayRoute?.connected"><Send/></button><span v-if="error" class="form-error">{{errorText[error]||error}}</span></form>
  </main>
</div></section></template>

<style scoped>
.chat { min-height: 0; }
.compose-target { min-height: 0; overflow-y: auto; }
.recipient-contacts { margin-top: 12px; }
</style>

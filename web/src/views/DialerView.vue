<script setup lang="ts">
import { ref, watch } from 'vue'
import { ContactRound, Delete, Phone } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { api, post } from '../api'
import { playDTMFKey } from '../callAudio'
import GatewayRouteSelect from '../components/GatewayRouteSelect.vue'
import { selectedGatewayRoute } from '../gateways'
const number=ref(''),error=ref(''),busy=ref(false)
const contactsOpen=ref(false),contactQuery=ref(''),contactsLoading=ref(false),contactsFailed=ref(false)
const contacts=ref<{displayName:string;number:string}[]>([])
watch([contactsOpen, contactQuery, () => selectedGatewayRoute.value?.gatewayId,
  () => selectedGatewayRoute.value?.connected], ([open, query, gatewayId, connected], _, onCleanup) => {
  contacts.value=[]
  contactsLoading.value=false
  contactsFailed.value=false
  if (!open || !connected) return
  const controller=new AbortController()
  const params=new URLSearchParams({q:query.trim(),gatewayId:gatewayId||''})
  contactsLoading.value=true
  const timer=setTimeout(async()=>{
    try {
      const result=await api<{contacts:typeof contacts.value}>(`/api/v1/contacts?${params}`,{signal:controller.signal})
      contacts.value=result.contacts||[]
    } catch {
      if (!controller.signal.aborted) contactsFailed.value=true
    } finally {
      if (!controller.signal.aborted) contactsLoading.value=false
    }
  },150)
  onCleanup(()=>{clearTimeout(timer);controller.abort()})
})
function selectContact(value:string){number.value=value;contactsOpen.value=false}
const keys=[['1',''],['2','ABC'],['3','DEF'],['4','GHI'],['5','JKL'],['6','MNO'],['7','PQRS'],['8','TUV'],['9','WXYZ'],['*',''],['0','+'],['#','']]
function press(k:string,sub:string){playDTMFKey(k);if(k==='0'&&sub==='+'&&number.value==='')number.value+='+';else number.value+=k}
async function dial(){error.value='';busy.value=true;try{const route=selectedGatewayRoute.value;await post('/api/v1/calls',{number:number.value,gatewayId:route?.gatewayId,subscriptionId:route?.subscriptionId})}catch(e:any){error.value=e.code}finally{busy.value=false}}
</script>
<template><section><PageHeader eyebrow="Calls" title="Dial pad" description="Enter a number or choose a contact, then pick the SIM for this call."/><article class="dialer card"><GatewayRouteSelect/><div class="number-input"><input v-model="number" inputmode="tel" placeholder="Enter a phone number"/><button type="button" aria-label="Delete digit" @click="number=number.slice(0,-1)"><Delete/></button></div>
  <button type="button" class="secondary compact contact-toggle" :aria-expanded="contactsOpen" @click="contactsOpen=!contactsOpen"><ContactRound :size="17"/>Contacts</button>
  <div v-if="contactsOpen" class="contact-picker">
    <label class="search"><input v-model="contactQuery" maxlength="80" placeholder="Search by name or number" aria-label="Search contacts"/></label>
    <p v-if="!selectedGatewayRoute?.connected" role="status">Phone is offline.</p>
    <p v-else-if="contactsLoading" role="status">Loading contacts…</p>
    <p v-else-if="contactsFailed" role="status">Contacts are unavailable on this phone.</p>
    <p v-else-if="!contacts.length" role="status">No contacts found.</p>
    <ul v-else class="contact-results">
      <li v-for="(contact,index) in contacts" :key="index">
        <button type="button" @click="selectContact(contact.number)"><b>{{contact.displayName||contact.number}}</b><small v-if="contact.displayName" dir="ltr">{{contact.number}}</small></button>
      </li>
    </ul>
  </div>
  <div class="keypad"><button v-for="[k,sub] in keys" :key="k" @click="press(k,sub)"><b>{{k}}</b><small>{{sub}}</small></button></div><p v-if="error" class="form-error">{{error}}</p><button class="call-button" :disabled="!number||busy||!selectedGatewayRoute?.connected" @click="dial"><Phone fill="currentColor"/><span>{{busy?'Calling…':'Call'}}</span></button></article></section></template>

<style scoped>
.contact-toggle { width: 100%; margin-bottom: 12px; }
.contact-picker { margin-bottom: 16px; }
.contact-picker p, .contact-results small { color: var(--muted); font-size: 12px; }
.contact-results { padding: 0; margin: 8px 0 0; max-height: 220px; overflow: auto; list-style: none; }
.contact-results button { width: 100%; padding: 9px; background: none; border: 0; border-bottom: 1px solid var(--line); display: grid; gap: 3px; justify-items: start; text-align: start; }
.contact-results button:hover { background: #f4f6f8; }
</style>

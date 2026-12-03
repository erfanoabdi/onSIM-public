<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { ContactRound } from '@lucide/vue'
import { api } from '../api'
import { selectedGatewayRoute } from '../gateways'

const number=defineModel<string>({required:true})
const toggleButton=ref<HTMLButtonElement>()
const searchInput=ref<HTMLInputElement>()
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
      if (!controller.signal.aborted) contacts.value=result.contacts||[]
    } catch {
      if (!controller.signal.aborted) contactsFailed.value=true
    } finally {
      if (!controller.signal.aborted) contactsLoading.value=false
    }
  },150)
  onCleanup(()=>{clearTimeout(timer);controller.abort()})
})
async function toggleContacts(){
  contactsOpen.value=!contactsOpen.value
  if (contactsOpen.value){
    await nextTick()
    searchInput.value?.focus()
  }
}
function selectContact(value:string){
  number.value=value
  contactsOpen.value=false
  toggleButton.value?.focus()
}
</script>

<template>
  <div>
    <button type="button" ref="toggleButton" class="secondary compact contact-toggle" :aria-expanded="contactsOpen" @click="toggleContacts"><ContactRound :size="17"/>Contacts</button>
    <div v-if="contactsOpen" class="contact-picker">
      <div class="search"><input ref="searchInput" v-model="contactQuery" maxlength="80" placeholder="Search by name or number" aria-label="Search contacts"/></div>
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
  </div>
</template>

<style scoped>
.contact-toggle { width: 100%; margin-bottom: 12px; }
.contact-picker { margin-bottom: 16px; }
.contact-picker p, .contact-results small { color: var(--muted); font-size: 12px; }
.contact-results { padding: 0; margin: 8px 0 0; max-height: 220px; overflow: auto; list-style: none; }
.contact-results button { width: 100%; padding: 9px; background: none; border: 0; border-bottom: 1px solid var(--line); display: grid; gap: 3px; justify-items: start; text-align: start; }
.contact-results button:hover { background: #f4f6f8; }
</style>

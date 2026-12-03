<script setup lang="ts">
import { ref } from 'vue'
import { Delete, Phone } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { post } from '../api'
import { playDTMFKey } from '../callAudio'
import ContactPicker from '../components/ContactPicker.vue'
import GatewayRouteSelect from '../components/GatewayRouteSelect.vue'
import { selectedGatewayRoute } from '../gateways'
const number=ref(''),error=ref(''),busy=ref(false)
const keys=[['1',''],['2','ABC'],['3','DEF'],['4','GHI'],['5','JKL'],['6','MNO'],['7','PQRS'],['8','TUV'],['9','WXYZ'],['*',''],['0','+'],['#','']]
function press(k:string,sub:string){playDTMFKey(k);if(k==='0'&&sub==='+'&&number.value==='')number.value+='+';else number.value+=k}
async function dial(){error.value='';busy.value=true;try{const route=selectedGatewayRoute.value;await post('/api/v1/calls',{number:number.value,gatewayId:route?.gatewayId,subscriptionId:route?.subscriptionId})}catch(e:any){error.value=e.code}finally{busy.value=false}}
</script>
<template><section><PageHeader eyebrow="Calls" title="Dial pad" description="Enter a number or choose a contact, then pick the SIM for this call."/><article class="dialer card"><GatewayRouteSelect/><div class="number-input"><input v-model="number" inputmode="tel" placeholder="Enter a phone number"/><button type="button" aria-label="Delete digit" @click="number=number.slice(0,-1)"><Delete/></button></div>
  <ContactPicker v-model="number"/>
  <div class="keypad"><button v-for="[k,sub] in keys" :key="k" @click="press(k,sub)"><b>{{k}}</b><small>{{sub}}</small></button></div><p v-if="error" class="form-error">{{error}}</p><button class="call-button" :disabled="!number||busy||!selectedGatewayRoute?.connected" @click="dial"><Phone fill="currentColor"/><span>{{busy?'Calling…':'Call'}}</span></button></article></section></template>

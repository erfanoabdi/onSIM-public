<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Bot, Radio, Shield, Save, CheckCircle2, AlertCircle, PhoneCall, KeyRound, Voicemail, Mic2, Square, RotateCcw, Upload, Smartphone, Download, Info, ShieldCheck, ChevronRight } from '@lucide/vue'
import PageHeader from '../components/PageHeader.vue'
import { state } from '../state'
import { api, del, post, put, uploadWav } from '../api'
import type { Settings } from '../types'
import { installPWA, pwa } from '../pwa'
const form=ref<Settings>({smsEnabled:true,callsEnabled:true,showTestTone:false,voicemailEnabled:false,voicemailTimeoutSeconds:30,telegramEnabled:false,telegramChatId:0,telegramToken:'',sipEnabled:false,providerUrl:'',providerApiKey:'',autoBlockCategories:['fraud','insurance'],country:'CN'})
const saved=ref(false),error=ref('')
const credential=ref<{username:string,password:string,server:string,transport:string}>()
const greeting=ref<{custom:boolean;durationSeconds:number}>({custom:false,durationSeconds:0})
const greetingBusy=ref(false),recordingGreeting=ref(false),greetingBlob=ref<Blob>(),greetingURL=ref('')
let greetingStream:MediaStream|undefined,greetingContext:AudioContext|undefined,greetingProcessor:ScriptProcessorNode|undefined
let greetingFrames:Float32Array[]=[],greetingRate=48000,greetingStarted=0,greetingLimit:number|undefined
watch(()=>state.snapshot?.settings,v=>{if(v)form.value={...v,telegramToken:'',providerApiKey:'',autoBlockCategories:[...v.autoBlockCategories]}},{immediate:true})
async function save(){saved.value=false;error.value='';try{await put('/api/v1/settings',form.value);saved.value=true;setTimeout(()=>saved.value=false,2500)}catch(e:any){error.value=e.code}}
function toggleCat(cat:string){const a=form.value.autoBlockCategories;a.includes(cat)?a.splice(a.indexOf(cat),1):a.push(cat)}
const sipCredentialError=(code:string)=>code==='LINPHONE_ACCOUNT_MANAGED_ON_HOST'?'The hosted Linphone account is configured on the onSIM host.':code
async function reveal(){error.value='';try{credential.value=await post('/api/v1/sip/credentials/reveal')}catch(e:any){error.value=e.code==='CREDENTIAL_ALREADY_REVEALED'?'These credentials have already been shown. Reset the password if you lost it.':sipCredentialError(e.code)}}
async function resetCredential(){if(!confirm('Reset the password? Your SIP client will need the new password to register.'))return;error.value='';try{credential.value=await post('/api/v1/sip/credentials/reset')}catch(e:any){error.value=sipCredentialError(e.code)}}
function makeWav(frames:Float32Array[],sourceRate:number){
  const count=frames.reduce((n,f)=>n+f.length,0),source=new Float32Array(count)
  let at=0;for(const frame of frames){source.set(frame,at);at+=frame.length}
  const targetRate=16000,target=new Int16Array(Math.max(1,Math.floor(source.length*targetRate/sourceRate)))
  for(let i=0;i<target.length;i++){const p=i*sourceRate/targetRate,l=Math.floor(p),r=Math.min(source.length-1,l+1),v=source[l]*(1-(p-l))+source[r]*(p-l);target[i]=Math.max(-32768,Math.min(32767,Math.round(v*32767)))}
  const raw=new ArrayBuffer(44+target.byteLength),view=new DataView(raw),ascii=(o:number,s:string)=>{for(let i=0;i<s.length;i++)view.setUint8(o+i,s.charCodeAt(i))}
  ascii(0,'RIFF');view.setUint32(4,36+target.byteLength,true);ascii(8,'WAVE');ascii(12,'fmt ');view.setUint32(16,16,true);view.setUint16(20,1,true);view.setUint16(22,1,true);view.setUint32(24,targetRate,true);view.setUint32(28,targetRate*2,true);view.setUint16(32,2,true);view.setUint16(34,16,true);ascii(36,'data');view.setUint32(40,target.byteLength,true)
  new Int16Array(raw,44).set(target)
  return new Blob([raw],{type:'audio/wav'})
}
async function startGreeting(){
  error.value='';greetingFrames=[];greetingBlob.value=undefined
  try{
    greetingStream=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true}})
    greetingContext=new AudioContext();greetingRate=greetingContext.sampleRate
    const source=greetingContext.createMediaStreamSource(greetingStream)
    greetingProcessor=greetingContext.createScriptProcessor(4096,1,1)
    const mute=greetingContext.createGain();mute.gain.value=0
    greetingProcessor.onaudioprocess=e=>greetingFrames.push(new Float32Array(e.inputBuffer.getChannelData(0)))
    source.connect(greetingProcessor);greetingProcessor.connect(mute);mute.connect(greetingContext.destination)
    greetingStarted=Date.now();recordingGreeting.value=true
    greetingLimit=window.setTimeout(stopGreeting,30000)
  }catch(e:any){error.value=e.name==='NotAllowedError'?'Microphone access was denied':(e.message||'Could not record')}
}
function stopGreeting(){
  if(!recordingGreeting.value)return
  recordingGreeting.value=false;if(greetingLimit)clearTimeout(greetingLimit)
  greetingProcessor?.disconnect();greetingProcessor=undefined;greetingStream?.getTracks().forEach(t=>t.stop());greetingStream=undefined
  void greetingContext?.close();greetingContext=undefined
  if(Date.now()-greetingStarted<300){error.value='The greeting is too short. Record it again.';return}
  greetingBlob.value=makeWav(greetingFrames,greetingRate)
  if(greetingURL.value)URL.revokeObjectURL(greetingURL.value)
  greetingURL.value=URL.createObjectURL(greetingBlob.value)
}
async function saveGreeting(){
  if(!greetingBlob.value)return
  greetingBusy.value=true;error.value=''
  try{greeting.value=await uploadWav('/api/v1/settings/voicemail-greeting',greetingBlob.value);greetingBlob.value=undefined;if(greetingURL.value)URL.revokeObjectURL(greetingURL.value);greetingURL.value=''}
  catch(e:any){error.value=e.code||e.message}finally{greetingBusy.value=false}
}
async function resetGreeting(){
  if(!confirm('Restore the default greeting?'))return
  greetingBusy.value=true
  try{await del('/api/v1/settings/voicemail-greeting');greeting.value={custom:false,durationSeconds:0}}
  catch(e:any){error.value=e.code||e.message}finally{greetingBusy.value=false}
}
onMounted(async()=>{try{greeting.value=await api('/api/v1/settings/voicemail-greeting')}catch{}})
onBeforeUnmount(()=>{if(recordingGreeting.value)stopGreeting();if(greetingURL.value)URL.revokeObjectURL(greetingURL.value)})
</script>
<template><section class="settings-page"><PageHeader eyebrow="System" title="Settings" description="Device features, notifications, and app preferences."><button class="primary compact settings-save" @click="save"><Save :size="17"/>Save changes</button></PageHeader><div v-if="saved" class="toast"><CheckCircle2/>Settings saved</div><div v-if="error" class="alert"><AlertCircle/><div><b>Could not save</b><p>{{error}}</p></div></div>
<div class="settings-grid"><article class="card settings-card mobile-app-card wide"><div class="setting-title"><span class="metric-icon green"><Smartphone/></span><div><h2>Mobile app</h2><p>Add onSIM to your Home Screen for quick access.</p></div><span v-if="pwa.installed" class="tag active">Installed</span></div><div class="pwa-install-row"><button v-if="pwa.installable&&!pwa.installed" type="button" class="primary" :disabled="pwa.installing" @click="installPWA"><Download :size="17"/>{{pwa.installing?'Opening installer…':'Install onSIM'}}</button><p v-else-if="pwa.installed">onSIM is running as a standalone app.</p><p v-else-if="pwa.ios">In Safari, tap Share, then Add to Home Screen.</p><p v-else>Open your browser menu and choose Install app or Add to Home Screen.</p><small v-if="pwa.message">{{pwa.message}}</small></div><nav class="mobile-settings-links"><RouterLink to="/voicemail"><Voicemail/><span><b>Voicemail</b><small>Messages and greeting</small></span><ChevronRight/></RouterLink><RouterLink to="/info"><Info/><span><b>Device info</b><small>Phone, SIM, and network</small></span><ChevronRight/></RouterLink><RouterLink to="/filters"><ShieldCheck/><span><b>Call screening</b><small>Blocked numbers and screening rules</small></span><ChevronRight/></RouterLink></nav></article><article class="card settings-card"><div class="setting-title"><span class="metric-icon green"><Radio/></span><div><h2>Calls and SMS</h2><p>Control calls and SMS</p></div></div><label class="switch-row"><div><b>Enable calls</b><p>Turning this off blocks outgoing calls and declines incoming calls.</p></div><input v-model="form.callsEnabled" type="checkbox"><span/></label><label class="switch-row"><div><b>Enable SMS</b><p>Turning this off saves incoming messages silently and disables sending.</p></div><input v-model="form.smsEnabled" type="checkbox"><span/></label><label class="switch-row"><div><b>Show test tone</b><p>Show the test tone button in the call panel for troubleshooting.</p></div><input v-model="form.showTestTone" type="checkbox"><span/></label></article>
<article class="card settings-card voicemail-settings"><div class="setting-title"><span class="metric-icon violet"><Voicemail/></span><div><h2>Voicemail</h2><p>Answer missed calls and save voicemail messages.</p></div></div><label class="switch-row"><div><b>Enable voicemail</b><p>Answer when the ring timeout expires.</p></div><input v-model="form.voicemailEnabled" type="checkbox"><span/></label><label>Ring timeout (seconds)<input v-model.number="form.voicemailTimeoutSeconds" type="number" min="10" max="120" step="5" :disabled="!form.voicemailEnabled"/></label>
<div class="greeting-recorder"><b>Voicemail greeting</b><p>{{greeting.custom?`Using a custom greeting · ${greeting.durationSeconds.toFixed(1)} s`:`Using the default greeting · ${greeting.durationSeconds.toFixed(1)} s`}}</p><audio v-if="greetingBlob" controls :src="greetingURL"/><audio v-else controls preload="metadata" src="/api/v1/settings/voicemail-greeting/play"/>
<div class="greeting-actions"><button v-if="!recordingGreeting" type="button" class="secondary" @click="startGreeting"><Mic2 :size="16"/>{{greetingBlob?'Record again':'Record greeting'}}</button><button v-else type="button" class="danger-button" @click="stopGreeting"><Square :size="16"/>Stop recording</button><button v-if="greetingBlob" type="button" class="primary compact" :disabled="greetingBusy" @click="saveGreeting"><Upload :size="16"/>Save greeting</button><button v-if="greeting.custom" type="button" class="secondary" :disabled="greetingBusy" @click="resetGreeting"><RotateCcw :size="16"/>Restore default</button></div><small v-if="recordingGreeting">Recording, up to 30 seconds…</small></div>
<p class="setting-help">After the greeting, callers hear a beep and can leave a message.</p></article>
<article class="card settings-card"><div class="setting-title"><span class="metric-icon amber"><Mic2/></span><div><h2>Safari microphone access</h2><p>The page remembers that it has requested microphone access.</p></div></div><p class="setting-help">In Safari, open Settings for This Website, then set Microphone to Allow. onSIM asks on your first visit and when you click the audio permissions button.</p></article>
<article class="card settings-card"><div class="setting-title"><span class="metric-icon blue"><Bot/></span><div><h2>Telegram Bot</h2><p>Remote notifications and approvals</p></div></div><label class="switch-row"><div><b>Enable Telegram</b><p>Uses long polling without a public webhook</p></div><input v-model="form.telegramEnabled" type="checkbox"><span/></label><label>Bot Token<input v-model="form.telegramToken" type="password" placeholder="Leave blank to keep the current value"/></label><label>Allowed Chat ID<input v-model.number="form.telegramChatId" type="number" placeholder="123456789"/></label></article>
<article class="card settings-card wide"><div class="setting-title"><span class="metric-icon amber"><PhoneCall/></span><div><h2>SIP forwarding</h2><p>Asterisk extension 1001 · {{state.snapshot?.device.sipStatus||'disabled'}}</p></div></div><label class="switch-row"><div><b>Enable SIP forwarding</b><p>The browser and SIP client ring together. The first one to answer gets the audio.</p></div><input v-model="form.sipEnabled" type="checkbox"><span/></label><div class="form-grid"><button type="button" class="secondary" @click="reveal"><KeyRound :size="17"/>Show credentials</button><button type="button" class="secondary" @click="resetCredential">Reset extension password</button></div><div v-if="credential" class="credential-box"><b>Local SIP configuration (the password is hidden when you leave this page)</b><p>Server: {{credential.server}} · Username: {{credential.username}} · Transport: {{credential.transport}}</p><code>{{credential.password}}</code></div><p v-if="state.snapshot?.device.sipPendingMessages">Pending messages: {{state.snapshot.device.sipPendingMessages}}</p></article>
<article class="card settings-card wide"><div class="setting-title"><span class="metric-icon violet"><Shield/></span><div><h2>Caller ID Provider</h2><p>Use an HTTPS URL. Automatic blocking pauses if the provider is unavailable.</p></div></div><div class="form-grid"><label>Provider URL<input v-model="form.providerUrl" type="url" placeholder="https://provider.example/lookup"/></label><label>API Key<input v-model="form.providerApiKey" type="password" placeholder="Leave blank to keep the current value"/></label></div><div class="category-picks"><b>Auto-block high-risk categories</b><button type="button" :class="{active:form.autoBlockCategories.includes('fraud')}" @click="toggleCat('fraud')">Fraud</button><button type="button" :class="{active:form.autoBlockCategories.includes('insurance')}" @click="toggleCat('insurance')">Insurance sales</button></div></article></div></section></template>

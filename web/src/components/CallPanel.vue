<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Mic, MicOff, PhoneOff, Grid3X3, X, Circle, Square, PhoneCall, AudioLines, Volume2, Pause, Play, Voicemail } from '@lucide/vue'
import type { Call } from '../types'
import { post } from '../api'
import { connectCallMedia, type CallMediaSession, type CallMediaStatus } from '../media'
import { playDTMFKey } from '../callAudio'
import { findSpeakerOutput } from '../callPlayback'
import { state } from '../state'
const props=defineProps<{call:Call}>()
const keypad=ref(false),busy=ref(false),mediaError=ref(''),mediaSession=ref<CallMediaSession>(),mediaConnecting=ref(false),tonePlaying=ref(false),toneNotice=ref(''),dtmfHistory=ref(''),now=ref(Date.now())
const media=ref<CallMediaStatus>({phase:'negotiating',micLevel:0,packetsSent:0,bytesSent:0})
const outputId=ref(''),outputBusy=ref(false),outputError=ref('')
const speakerOutput=computed(()=>findSpeakerOutput(media.value.audioOutputs))
const speakerOn=computed(()=>outputId.value===speakerOutput.value?.deviceId)
let previousOutputId=''
let clock:number|undefined,retryTimer:number|undefined,retryAttempt=0,destroyed=false
const keys=['1','2','3','4','5','6','7','8','9','*','0','#']
async function act(name:string,body:any={}){busy.value=true;try{await post(`/api/v1/calls/${props.call.id}/${name}`,body)}finally{busy.value=false}}
function scheduleMediaRetry(){
  if(destroyed||props.call.state!=='active'||props.call.held||props.call.mediaOwner==='sip'||props.call.mediaOwner==='voicemail'||retryTimer)return
  retryAttempt++
  retryTimer=window.setTimeout(()=>{retryTimer=undefined;void startMedia()},Math.min(3000,500+retryAttempt*350))
}
async function startMedia(){
  if(destroyed||props.call.state!=='active'||props.call.held||mediaSession.value||mediaConnecting.value||props.call.mediaOwner==='sip'||props.call.mediaOwner==='voicemail')return
  mediaConnecting.value=true
  mediaError.value=''
  outputId.value=''
  previousOutputId=''
  outputError.value=''
  media.value={...media.value,phase:'negotiating',error:undefined,audioOutputs:undefined}
  try{
    const session=await connectCallMedia(props.call.id,false,value=>{
      if(destroyed)return
      media.value=value
      if(value.phase==='bridged'){retryAttempt=0;mediaError.value=''}
      if(value.phase==='failed'&&mediaSession.value){
        const failed=mediaSession.value
        mediaSession.value=undefined
        failed.disconnect()
        scheduleMediaRetry()
      }
    })
    if(destroyed){session.disconnect();return}
    mediaSession.value=session
    if(media.value.phase==='failed'){
      mediaSession.value=undefined
      session.disconnect()
      scheduleMediaRetry()
    }
  }catch(e:any){
    mediaError.value=e.code||e.message
    media.value={...media.value,phase:'failed',error:mediaError.value}
    scheduleMediaRetry()
  }finally{mediaConnecting.value=false}
}
async function selectAudioOutput(deviceId:string){
  const session=mediaSession.value
  if(!session||outputBusy.value||deviceId===outputId.value)return
  outputBusy.value=true
  outputError.value=''
  try{
    await session.selectAudioOutput(deviceId)
    if(mediaSession.value===session){
      if(deviceId===speakerOutput.value?.deviceId)previousOutputId=outputId.value
      outputId.value=deviceId
    }
  }catch{
    if(mediaSession.value===session)outputError.value='Could not switch audio output.'
  }finally{outputBusy.value=false}
}
async function changeAudioOutput(event:Event){
  const select=event.target as HTMLSelectElement
  await selectAudioOutput(select.value)
  select.value=outputId.value
}
function toggleSpeaker(){
  const speaker=speakerOutput.value
  if(speaker)void selectAudioOutput(speakerOn.value?previousOutputId:speaker.deviceId)
}
async function testTone(){if(!mediaSession.value||tonePlaying.value)return;tonePlaying.value=true;toneNotice.value='Sending a 2-second test tone…';try{await mediaSession.value.playTestTone();toneNotice.value='Test tone sent. Ask the other person if they heard it.'}catch(e:any){toneNotice.value=`Test tone failed: ${e.code||e.message}`}finally{tonePlaying.value=false}}
async function sendDTMF(key:string){
  playDTMFKey(key,150)
  dtmfHistory.value=(dtmfHistory.value+key).slice(-48)
  try{await post(`/api/v1/calls/${props.call.id}/dtmf`,{key})}
  catch(e:any){mediaError.value=e.code||e.message}
}
async function record(){await act(props.call.recording?'recording/stop':'recording/start')}
const duration=computed(()=>{const start=new Date(props.call.connectedAt||props.call.startedAt).getTime(),seconds=Math.max(0,Math.floor((now.value-start)/1000));return `${String(Math.floor(seconds/60)).padStart(2,'0')}:${String(seconds%60).padStart(2,'0')}`})
async function holdOrResume(){const wasHeld=props.call.held;await act(wasHeld?'resume':'hold');if(wasHeld)setTimeout(startMedia,100)}
async function toVoicemail(){if(confirm('Send this held call to voicemail?'))await act('voicemail')}
const stateLabel=computed(()=>props.call.held?'Call on hold · Caller waiting':props.call.state==='active'?'Connected':props.call.state==='alerting'?'Connecting…':'Dialing…')
onMounted(()=>{startMedia();clock=window.setInterval(()=>now.value=Date.now(),1000)})
watch(()=>[props.call.state,props.call.held],startMedia)
onBeforeUnmount(()=>{destroyed=true;if(retryTimer)clearTimeout(retryTimer);mediaSession.value?.disconnect();if(clock)clearInterval(clock)})
</script>
<template>
  <aside class="call-panel">
    <div class="call-glow"/>
    <div class="active-call-icon"><PhoneCall/></div>
    <p class="eyebrow">{{call.state==='active'?'In call':'Calls'}}</p>
    <h2>{{call.displayName||call.number}}</h2>
    <p>{{stateLabel}}<b v-if="call.state==='active'" class="call-duration">{{duration}}</b></p>
    <div v-if="call.held" class="media-health held"><Pause :size="18"/><div><b>Call on hold</b><small>Audio and recording are paused while the caller waits.</small></div></div>
    <div v-else-if="call.mediaOwner!=='sip'&&call.mediaOwner!=='voicemail'" class="media-health" :class="media.phase">
      <AudioLines :size="18"/>
      <div><b>{{media.phase==='bridged'?'Call audio connected':media.phase==='failed'||media.phase==='timeout'?'Call audio connection failed':media.phase==='recovering'?'Restoring call audio':media.phase==='waiting_for_permission'?'Waiting for microphone permission':'Connecting call audio'}}</b>
      <small>Microphone uplink: {{media.packetsSent}} packets · {{media.bytesSent}} bytes</small></div>
      <span class="mic-meter"><i :style="{width:`${media.micLevel}%`}"/></span>
    </div>
    <p v-if="call.mediaOwner==='sip'" class="media-error">The SIP client is handling call audio</p>
    <p v-if="call.mediaOwner==='voicemail'" class="voicemail-active">Voicemail is playing the greeting and recording the message.</p>
    <div v-if="mediaSession&&media.audioOutputs?.length&&!call.held" class="call-output">
      <label for="call-audio-output">Audio output</label>
      <select id="call-audio-output" :value="outputId" :disabled="outputBusy" @change="changeAudioOutput">
        <option value="">Default</option>
        <option v-for="device in media.audioOutputs" :key="device.deviceId" :value="device.deviceId">{{device.label}}</option>
      </select>
      <button v-if="speakerOutput" type="button" class="speaker-button" :aria-pressed="speakerOn" :disabled="outputBusy" @click="toggleSpeaker"><Volume2 :size="16"/>Speaker</button>
    </div>
    <p v-if="outputError" class="media-error" role="status">{{outputError}}</p>
    <button v-if="call.mediaOwner!=='sip'&&call.mediaOwner!=='voicemail'&&state.snapshot?.settings.showTestTone" class="tone-test" :disabled="media.phase!=='bridged'||tonePlaying" @click="testTone"><Volume2 :size="17"/>{{tonePlaying?'Sending test tone…':'Send test tone'}}</button>
    <p v-if="toneNotice" class="tone-notice">{{toneNotice}}</p>
    <div v-if="keypad&&call.mediaOwner!=='voicemail'" class="call-keypad">
      <div class="dtmf-history"><small>Digits entered</small><b>{{dtmfHistory||'No digits entered'}}</b><button v-if="dtmfHistory" type="button" @click="dtmfHistory=''">Clear</button></div>
      <div class="mini-keypad"><button v-for="k in keys" :key="k" @click="sendDTMF(k)">{{k}}</button></div>
    </div>
    <p v-if="mediaError||media.error" class="media-error">Audio: {{mediaError||media.error}}</p>
    <div class="call-actions">
      <button v-if="call.mediaOwner==='web'" class="call-control" :class="{held:call.held}" :disabled="busy" @click="holdOrResume"><span><Play v-if="call.held"/><Pause v-else/></span><small>{{call.held?'Resume':'Hold'}}</small></button>
      <button v-if="call.held&&state.snapshot?.settings.voicemailEnabled" class="call-control" :disabled="busy" @click="toVoicemail"><span><Voicemail/></span><small>Send to voicemail</small></button>
      <button v-if="call.mediaOwner!=='voicemail'" class="call-control" :disabled="call.mediaOwner==='sip'" @click="act('mute',{muted:!call.muted})"><span><MicOff v-if="call.muted"/><Mic v-else/></span><small>{{call.muted?'Unmute':'Mute'}}</small></button>
      <button v-if="call.mediaOwner!=='voicemail'" class="call-control" @click="keypad=!keypad"><span><X v-if="keypad"/><Grid3X3 v-else/></span><small>Keypad</small></button>
      <button v-if="call.mediaOwner!=='voicemail'" class="call-control" :class="{recording:call.recording}" @click="record"><span><Square v-if="call.recording"/><Circle v-else/></span><small>{{call.recording?'Stop recording':'Record'}}</small></button>
      <button class="call-control hangup" :disabled="busy" @click="act('hangup')"><span><PhoneOff/></span><small>Hang up</small></button>
    </div>
  </aside>
</template>

<style scoped>
.call-output { display: flex; align-items: center; gap: 8px; margin-top: 12px; font-size: 12px; }
.call-output select { flex: 1; min-width: 0; padding: 6px; border: 1px solid #53616d; border-radius: 6px; background: #293744; color: white; }
.speaker-button { display: inline-flex; align-items: center; gap: 4px; padding: 6px 8px; border: 1px solid #53616d; border-radius: 6px; background: #293744; color: white; }
.speaker-button[aria-pressed="true"] { background: var(--green); color: #09241e; }
</style>

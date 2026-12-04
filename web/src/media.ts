import { api, post } from './api'
import { audioContext } from './callAudio'
import { createCallPlayback } from './callPlayback'

export interface CallMediaStatus {
  phase:'waiting_for_permission'|'negotiating'|'bridged'|'recovering'|'timeout'|'failed'
  micLevel:number
  packetsSent:number
  bytesSent:number
  error?:string
  audioOutputs?:MediaDeviceInfo[]
  timings?:Record<string,string>
}

export interface CallMediaSession {
  disconnect:()=>void
  playTestTone:()=>Promise<void>
  selectAudioOutput:(deviceId:string)=>Promise<void>
}

interface BackendMediaStatus {
  state:'waiting_for_permission'|'negotiating'|'bridged'|'recovering'|'timeout'|'unavailable'
  error?:string
  sessionStartedAt?:string
  audioOpenedAt?:string
  offerReceivedAt?:string
  peerConnectedAt?:string
  firstRtpAt?:string
  firstPcmAt?:string
  lastDisconnectAt?:string
}

export async function connectCallMedia(callId:string, temp=false, onStatus?:(status:CallMediaStatus)=>void):Promise<CallMediaSession> {
  const status:CallMediaStatus={phase:'waiting_for_permission',micLevel:0,packetsSent:0,bytesSent:0}
  const update=(next:Partial<CallMediaStatus>)=>{Object.assign(status,next);onStatus?.({...status})}
  update({phase:'waiting_for_permission'})
  const base=temp?'/api/v1/temp/call':'/api/v1/calls'
  const stream=await navigator.mediaDevices.getUserMedia({audio:{echoCancellation:true,noiseSuppression:true,autoGainControl:true},video:false})
  let pc:RTCPeerConnection
  try{
    const rtcConfig=await api<RTCConfiguration>(`${base}/${callId}/media/ice`)
    pc=new RTCPeerConnection(rtcConfig)
  }catch(error){
    stream.getTracks().forEach(track=>track.stop())
    throw error
  }
  const track=stream.getAudioTracks()[0]
  if(!track)throw new Error('MICROPHONE_TRACK_MISSING')
  track.onended=()=>update({phase:'failed',error:'MICROPHONE_DISCONNECTED'})
  track.onmute=()=>update({phase:'recovering',error:'MICROPHONE_MUTED_BY_BROWSER'})
  track.onunmute=()=>update({phase:status.phase==='bridged'?'bridged':'negotiating',error:undefined})
  // Call activation arrives asynchronously. Use the context unlocked by the
  // page gesture and let WebRTC negotiate even if playback is still suspended.
  const context=audioContext()
  const playback=createCallPlayback(context)
  const microphone=context.createMediaStreamSource(stream)
  const outgoing=context.createMediaStreamDestination()
  microphone.connect(outgoing)
  const outgoingTrack=outgoing.stream.getAudioTracks()[0]
  if(!outgoingTrack)throw new Error('OUTGOING_AUDIO_TRACK_MISSING')
  pc.addTrack(outgoingTrack,outgoing.stream)
  let remoteAudio:MediaStreamAudioSourceNode|undefined
  pc.ontrack=e=>{
    remoteAudio?.disconnect()
    remoteAudio=context.createMediaStreamSource(new MediaStream([e.track]))
    remoteAudio.connect(playback.input)
  }
  let disconnectTimer:number|undefined
  pc.onconnectionstatechange=()=>{
    if(pc.connectionState==='connected'){
      if(disconnectTimer)clearTimeout(disconnectTimer)
      disconnectTimer=undefined
      if(status.phase!=='bridged')update({phase:'negotiating',error:undefined})
    }else if(pc.connectionState==='disconnected'){
      update({phase:'recovering',error:'WEBRTC_DISCONNECTED'})
      if(disconnectTimer)clearTimeout(disconnectTimer)
      disconnectTimer=window.setTimeout(()=>{
        if(pc.connectionState==='disconnected')update({phase:'failed',error:'WEBRTC_RECOVERY_TIMEOUT'})
      },5000)
    }else if(pc.connectionState==='failed'){
      update({phase:'failed',error:'WEBRTC_FAILED'})
    }else if(pc.connectionState!=='closed'){
      update({phase:'negotiating'})
    }
  }
  const analyser=context.createAnalyser()
  analyser.fftSize=256
  microphone.connect(analyser)
  const levels=new Uint8Array(analyser.frequencyBinCount)
  const meter=window.setInterval(async()=>{
    analyser.getByteTimeDomainData(levels)
    let sum=0
    for(const sample of levels){const normalized=(sample-128)/128;sum+=normalized*normalized}
    const micLevel=Math.min(100,Math.round(Math.sqrt(sum/levels.length)*240))
    let packetsSent=0,bytesSent=0
    const reports=await pc.getStats()
    reports.forEach(report=>{if(report.type==='outbound-rtp'&&report.kind==='audio'){packetsSent=report.packetsSent||0;bytesSent=report.bytesSent||0}})
    update({micLevel,packetsSent,bytesSent})
  },500)
  update({phase:'negotiating'})
  let stopped=false
  let backendPoll:number|undefined
  const cleanup=()=>{if(stopped)return;stopped=true;clearInterval(meter);if(backendPoll)clearInterval(backendPoll);if(disconnectTimer)clearTimeout(disconnectTimer);pc.ontrack=null;remoteAudio?.disconnect();playback.disconnect();microphone.disconnect();stream.getTracks().forEach(t=>t.stop());outgoing.stream.getTracks().forEach(t=>t.stop());pc.close()}
  if(!temp&&typeof HTMLMediaElement.prototype.setSinkId==='function'){
    void navigator.mediaDevices.enumerateDevices().then(devices=>{
      if(!stopped)update({audioOutputs:devices.filter(device=>device.kind==='audiooutput'&&device.label&&device.deviceId&&device.deviceId!=='default')})
    }).catch(()=>{})
  }
  const playTestTone=async()=>{
    if(stopped||pc.connectionState!=='connected')throw new Error('MEDIA_NOT_CONNECTED')
    await context.resume()
    const oscillator=context.createOscillator()
    const gain=context.createGain()
    oscillator.type='sine'
    oscillator.frequency.value=1000
    gain.gain.setValueAtTime(0,context.currentTime)
    gain.gain.linearRampToValueAtTime(.16,context.currentTime+.03)
    gain.gain.setValueAtTime(.16,context.currentTime+1.7)
    gain.gain.linearRampToValueAtTime(0,context.currentTime+1.95)
    oscillator.connect(gain).connect(outgoing)
    oscillator.start()
    oscillator.stop(context.currentTime+2)
    await new Promise(resolve=>setTimeout(resolve,2050))
    oscillator.disconnect()
    gain.disconnect()
  }
  try{
    const offer=await pc.createOffer()
    await pc.setLocalDescription(offer)
    await new Promise<void>((resolve,reject)=>{
      const finish=()=>{
        clearTimeout(timer)
        pc.removeEventListener('icegatheringstatechange', onGatheringChange)
        if(pc.localDescription?.sdp.includes('\na=candidate:'))resolve()
        else reject(new Error('ICE_TIMEOUT'))
      }
      const onGatheringChange=()=>{if(pc.iceGatheringState==='complete')finish()}
      // Firefox can keep gathering after a TURN server stops responding.
      // Send the usable candidates already in the offer when the wait expires.
      const timer=setTimeout(finish,6000)
      pc.addEventListener('icegatheringstatechange',onGatheringChange)
      onGatheringChange()
    })
    const answer=await post<{sdp:string;type:RTCSdpType;media?:BackendMediaStatus}>(`${base}/${callId}/media`,{sdp:pc.localDescription!.sdp,type:'offer'})
    await pc.setRemoteDescription(answer)
    const syncBackend=async()=>{
      if(stopped)return
      try{
        const backend=await api<BackendMediaStatus>(`${base}/${callId}/media/status`)
        const timings:Record<string,string>={}
        for(const [key,value] of Object.entries(backend)){
          if(key.endsWith('At')&&typeof value==='string')timings[key]=value
        }
        // The backend only reports bridged after it has received browser
        // audio and written it to the live call. This is more reliable than
        // Safari/WebView's sometimes stale RTCPeerConnection state.
        if(backend.state==='bridged')update({phase:'bridged',error:undefined,timings})
        else if(backend.state==='timeout')update({phase:'timeout',error:backend.error||'WEB_MEDIA_TIMEOUT',timings})
        else if(backend.state==='unavailable')update({phase:'failed',error:backend.error||'MEDIA_UNAVAILABLE',timings})
        else if(backend.state==='recovering')update({phase:'recovering',error:backend.error,timings})
        else if(status.phase!=='bridged')update({phase:backend.state,error:backend.error,timings})
      }catch{/* The call state stream remains authoritative during short HTTP interruptions. */}
    }
    await syncBackend()
    backendPoll=window.setInterval(()=>void syncBackend(),250)
    return {disconnect:cleanup,playTestTone,selectAudioOutput:playback.select}
  }catch(error){
    cleanup()
    throw error
  }
}

export function findSpeakerOutput(devices:MediaDeviceInfo[]=[]){
  return devices.find(device=>/^(?:(?:iPhone |built[ -]in )?(?:loudspeaker|speakers?)|speakers? \((?:iPhone|built[ -]in)\))$/i.test(device.label.trim()))
}

export function createCallPlayback(context:AudioContext){
  const input=context.createGain()
  input.connect(context.destination)
  let routed: {audio:HTMLAudioElement;destination:MediaStreamAudioDestinationNode}|undefined
  let closed=false

  function release(){
    if(!routed)return
    const {audio,destination}=routed
    routed=undefined
    audio.pause()
    audio.srcObject=null
    input.disconnect(destination)
    destination.stream.getTracks().forEach(track=>track.stop())
    void audio.setSinkId('').catch(()=>{})
  }

  async function select(deviceId:string){
    if(closed)return
    if(routed){
      await routed.audio.setSinkId(deviceId)
      return
    }
    if(!deviceId)return
    const audio=new Audio()
    await audio.setSinkId(deviceId)
    if(closed){
      void audio.setSinkId('').catch(()=>{})
      return
    }
    // Safari can ignore sink selection on an element playing a lone remote
    // WebRTC track. Render the existing Web Audio mix through a local track.
    const destination=context.createMediaStreamDestination()
    routed={audio,destination}
    audio.srcObject=destination.stream
    input.connect(destination)
    try{
      await audio.play()
    }catch(error){
      release()
      throw error
    }
    if(!closed)input.disconnect(context.destination)
  }

  return {input,select,disconnect(){closed=true;release();input.disconnect()}}
}

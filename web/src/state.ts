import { reactive } from 'vue'
import { api, getState } from './api'
import type { Snapshot } from './types'

export const state = reactive<{snapshot:Snapshot|null; loading:boolean; error:string; socket?:WebSocket}>({
  snapshot:null, loading:false, error:''
})

const contactNames = new Map<string,string>()
let lookingUpContacts = false
let retryContactsAfter = 0

function contactRows(snapshot:Snapshot) {
  return [...(snapshot.activeCall ? [snapshot.activeCall] : []), ...snapshot.conversations, ...snapshot.calls]
}

function applyContactNames(snapshot:Snapshot) {
  for (const row of contactRows(snapshot)) {
    const name = contactNames.get(row.number)
    if (name) row.displayName = name
  }
}

async function lookupContactNames() {
  if (lookingUpContacts || Date.now() < retryContactsAfter) return
  lookingUpContacts = true
  try {
    while (state.snapshot?.device.gatewayType === 'android' && state.snapshot.device.mode === 'online') {
      const numbers = [...new Set(contactRows(state.snapshot).map(row => row.number)
        .filter(number => /^[+0-9][0-9+*# ().-]{0,31}$/.test(number) && !contactNames.has(number)))].slice(0, 25)
      if (!numbers.length) break
      const params = new URLSearchParams(numbers.map(number => ['number', number]))
      const names = await api<Record<string,string>>(`/api/v1/contact-names?${params}`)
      for (const number of numbers) contactNames.set(number, names[number] || '')
      if (state.snapshot) applyContactNames(state.snapshot)
    }
  } catch {
    retryContactsAfter = Date.now() + 30000
  } finally {
    lookingUpContacts = false
  }
}

export async function refresh() {
  state.loading=true
  try {
    const snapshot = await getState()
    applyContactNames(snapshot)
    state.snapshot = snapshot
    state.error = ''
    void lookupContactNames()
  }
  catch(e:any) { state.error=e.code || e.message }
  finally { state.loading=false }
}

export function connectEvents() {
  state.socket?.close()
  const protocol=location.protocol==='https:'?'wss':'ws'
  const ws=new WebSocket(`${protocol}://${location.host}/api/v1/events`)
  state.socket=ws
  ws.onopen=()=>refresh()
  ws.onmessage=()=>refresh()
  ws.onclose=()=>setTimeout(connectEvents,2000)
}

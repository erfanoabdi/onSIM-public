<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { LockKeyhole, Radio } from '@lucide/vue'
import { post } from '../api'
const router=useRouter(),password=ref(''),confirm=ref(''),initialized=ref(true),error=ref(''),busy=ref(false)
onMounted(async()=>{const s=await fetch('/api/v1/auth/status').then(r=>r.json());initialized.value=s.initialized;if(s.authenticated)router.replace('/')})
async function submit(){error.value='';if(!initialized.value&&password.value!==confirm.value){error.value='Passwords do not match';return};busy.value=true;try{await post(initialized.value?'/api/v1/auth/login':'/api/v1/auth/setup',{password:password.value});router.replace('/')}catch(e:any){error.value=e.code==='PASSWORD_TOO_SHORT'?'Use at least 10 characters':'Incorrect password or too many attempts'}finally{busy.value=false}}
</script>
<template><main class="auth-page"><section class="auth-card"><div class="auth-logo"><Radio/><span>onSIM</span></div><div class="auth-icon"><LockKeyhole/></div><p class="eyebrow">{{initialized?'Secure access':'First-time setup'}}</p><h1>{{initialized?'Welcome back':'Create an admin password'}}</h1><p>{{initialized?'Enter your password to open onSIM.':'This password protects your messages, call history, and device settings.'}}</p><form @submit.prevent="submit"><label>Password<input v-model="password" type="password" minlength="10" required autofocus placeholder="••••••••••"/></label><label v-if="!initialized">Confirm password<input v-model="confirm" type="password" minlength="10" required placeholder="Re-enter password"/></label><p v-if="error" class="form-error">{{error}}</p><button class="primary" :disabled="busy">{{busy?'Checking…':initialized?'Sign in':'Finish setup'}}</button></form><small>Connect over your local network or VPN</small></section></main></template>

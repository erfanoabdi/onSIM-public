# Configuration reference

[简体中文](CONFIGURATION.zh-CN.md)

Production configuration lives in `~/.config/onsim/onsim.env` with mode `0600`.
Do not create a real `.env` inside the repository.

| Variable | Default | Description |
| --- | --- | --- |
| `ONSIM_HTTP_LISTEN` | empty | Health, CA download, and HTTPS redirect listener |
| `ONSIM_TLS_LISTEN` | empty | Direct HTTPS listener |
| `ONSIM_LISTEN` | `127.0.0.1:8080` | Legacy/single HTTP listener |
| `ONSIM_DATA_DIR` | `./data` | Database, recordings, keys, and runtime state |
| `ONSIM_MASTER_KEY` | `<data>/master.key` | Credential-encryption master key |
| `ONSIM_GATEWAY_MODE` | legacy mode | `android`, `sim7600`, or `mock` |
| `ONSIM_MODEM_MODE` | `auto` | Legacy provider selection; `mock` is development-only |
| `ONSIM_ANDROID_SERIAL` | empty | Single-phone ADB serial |
| `ONSIM_ANDROID_WEBSOCKET` | false | Set to `true` to accept the Companion on `/api/v1/android/connect` via the HTTPS reverse proxy |
| `ONSIM_ANDROID_TLS_LISTEN` | empty | Listen address for one outbound Android connection over TLS. Uses `ONSIM_TLS_CERT` and `ONSIM_TLS_KEY` |
| `ONSIM_ANDROID_GATEWAYS` | empty | JSON array for multiple Android gateways |
| `ONSIM_ANDROID_SUBSCRIPTION_ID` | `auto` | Legacy single-phone subscription selection |
| `ONSIM_ANDROID_ADB_SERVER_SOCKET` | `tcp:127.0.0.1:5038` | Container-private ADB daemon |
| `ONSIM_ANDROID_CONTROL_ADDR` | `127.0.0.1:47100` | First Companion control forward |
| `ONSIM_ANDROID_AUDIO_ADDR` | `127.0.0.1:47101` | First Companion audio forward |
| `ONSIM_AT_PORT` | `/dev/onsim-at` | SIM7600 AT command port |
| `ONSIM_CONTROL_PORT` | `/dev/onsim-control` | SIM7600 recovery/control port |
| `ONSIM_AUDIO_PORT` | `/dev/onsim-audio` | SIM7600 PCM port |
| `ONSIM_PUBLIC_URL` | `https://onsim.local` | Base URL placed in Telegram call buttons |
| `ONSIM_TURN_URL` | empty | TURN URI for browser call audio, e.g. `turn:relay.example.com:3478?transport=tcp` |
| `ONSIM_TURN_SECRET_FILE` | empty | Private file containing the TURN server's shared secret for short-lived credentials. Required with `ONSIM_TURN_URL` |
| `ONSIM_SESSION_HOURS` | `12` | Administrator session lifetime |
| `ONSIM_SIP_LISTEN` | `127.0.0.1:5062` | onSIM local PJSIP listener |
| `ONSIM_SIP_ASTERISK` | `127.0.0.1:5060` | Asterisk endpoint |
| `ONSIM_SIP_TARGET` | `1001` | Extension rung for cellular calls |
| `ONSIM_ASTERISK_CONFIG` | under data dir | Generated Asterisk credential include |
| `ONSIM_LINPHONE_ACCOUNT_FILE` | empty | Private account JSON for incoming calls and SMS forwarded to hosted Linphone |

Example multi-phone configuration:

```dotenv
ONSIM_GATEWAY_MODE=android
ONSIM_ANDROID_GATEWAYS=[{"id":"office-phone","serial":"REPLACE_WITH_FIRST_ADB_SERIAL"},{"id":"backup-phone","serial":"REPLACE_WITH_SECOND_ADB_SERIAL","subscriptionId":2}]
```

Feature switches, Telegram token/chat ID, SIP credentials, caller-identification
provider, and filter rules are managed in the authenticated Settings page.
Secret values returned to the browser are blanked; leaving a secret input blank
preserves the stored value.

## Hosted Linphone forwarding

Use two `sip.linphone.org` accounts. Sign in to the recipient account on the
iPhone and enable Linphone notifications. The gateway account is used by onSIM
and Asterisk. Save its credentials outside Git, in a file readable only by the
deployment user:

```json
{"username":"gateway-account","password":"replace-me","recipient":"iphone-account"}
```

Set `ONSIM_LINPHONE_ACCOUNT_FILE` to that file, using its path inside the
container for a container deployment. Restart onSIM to generate the PJSIP
configuration, then restart Asterisk. Keep the Asterisk extension at `1001`
and enable **SIP forwarding** in onSIM Settings. Asterisk authenticates
outbound calls without registering the gateway account as a SIP contact.
When upgrading a running gateway with the old registration, run
`asterisk -rx 'pjsip send unregister linphone-registration'` before restarting
Asterisk to remove that contact immediately.

Incoming calls ring in Linphone and in the web panel. Incoming SMS appear as
plain-text Linphone chat messages from the gateway account, with the cellular
sender identified in the message. The SIP delivery status records acceptance
by Linphone's server. Use the web panel for outbound cellular calls and SMS.

The Asterisk host needs outbound TLS to `sip.linphone.org:5061` and SRTP support.
On a NAT network, set `stunaddr=stun.linphone.org:3478` in
`<data>/asterisk/rtp-local.conf` and restart Asterisk. For a TURN relay, use
`turnaddr`, `turnusername`, and `turnpassword` in the same private file.
Test audio in both directions and notifications with the iPhone locked on
mobile data.

## Public URLs and proxies

`ONSIM_PUBLIC_URL` must be the complete external HTTPS origin, including a
non-default port. Reverse proxies must preserve WebSocket upgrades and should
not cache API responses. Microphone access requires a browser-trusted secure
context.

Do not expose the private ADB daemon, Companion forwards, Asterisk control
socket, SQLite files, or recording directory.

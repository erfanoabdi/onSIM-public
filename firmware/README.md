# Install onSIM with Daria and Linphone

The Daria holds the SIM and connects over USB to an always-on host. Use the
onSIM web panel for outgoing calls and SMS. Incoming calls also ring in
Linphone on the iPhone. Incoming SMS arrive there in one chat from the gateway
account, with the cellular sender's number in each message.

```text
Daria SIM ⇄ system Companion ⇄ private USB/ADB ⇄ onSIM ⇄ web panel
                                                 ├── Asterisk → Linphone calls
                                                 └── SIP MESSAGE → Linphone chat
```

## 1. Install the Companion in the Daria ROM

Build for the Daria Android 15 product with Android SDK 35, JDK 17, and
Gradle 8.2 or later.

```sh
git clone https://github.com/erfanoabdi/onSIM-public.git
cd onSIM-public
(cd android-gateway && gradle -Ponsim.systemEdition=true :app:assembleRelease)
cp android-gateway/app/build/outputs/apk/release/app-release-unsigned.apk firmware/OnSIMGW.apk
```

Include `firmware/` in the Daria product's Soong build and add the package to
the product makefile.

```makefile
PRODUCT_PACKAGES += DariaOnSIMGW
```

Build and install the matching ROM using your Daria product workflow. Soong
platform-signs and preinstalls `io.onsim.gateway` with its permission files.
The Companion runs without root, Magisk, or Shizuku. Open it once, select it as
the default SMS app, then enable USB debugging and authorize your host. Leave
the stock phone app as the default dialer.

On the bench we used a platform-signed APK under the BSP's allowlisted test
package, `android.test.settings`. Use `io.onsim.gateway` for the ROM build and
the provisioning command below.

## 2. Prepare the Linphone accounts

Create a hosted `sip.linphone.org` account for the gateway and another for the
iPhone. Sign in to the recipient account in Linphone on iOS and allow
notifications. The host uses the gateway account for outgoing SIP signaling.

## 3. Start onSIM and Asterisk

On the Mac we ran onSIM natively and Asterisk in OrbStack with host networking.
Run these commands from the repository root with OrbStack running. Use the
Android SDK's `adb` and install the native build tools if needed.

```sh
brew install go node opus pkgconf
adb devices -l
npm --prefix web ci
npm --prefix web run build
rsync -a --delete --exclude=README.txt web/dist/ webui/dist/
CGO_ENABLED=1 go build -tags nolibopusfile -o ./onsim ./cmd/onsim
docker build -f Containerfile -t onsim-daria:local .
```

For an always-on Linux host, use the [Podman installation guide](../docs/INSTALL.md).
Place the account file under the mounted data directory and set
`ONSIM_LINPHONE_ACCOUNT_FILE=/var/lib/onsim/asterisk/linphone-account.json` in
the private environment file.

On the Mac, create a private data directory and enter the gateway username,
gateway password, and iPhone username in the JSON shown below. Use usernames
without the `sip:` prefix or domain.

```sh
onsim_data="$HOME/.local/share/onsim-daria"
umask 077
mkdir -p "$onsim_data/asterisk"
${EDITOR:-vi} "$onsim_data/asterisk/linphone-account.json"
chmod 600 "$onsim_data/asterisk/linphone-account.json"
```

```json
{"username":"gateway-account","password":"gateway-password","recipient":"iphone-account"}
```

For SIP audio across NAT, put the following settings in
`$onsim_data/asterisk/rtp-local.conf` with mode `0600`. Fill in the TURN fields
with usable client credentials for your relay. Renew time-limited credentials
before they expire.

```ini
stunaddr=stun.linphone.org:3478
turnaddr=relay.example.com:3478
turnusername=turn-client-username
turnpassword=turn-client-password
```

Start the Mac host with the USB serial from `adb devices -l`. The first run
creates the control token and Asterisk's PJSIP configuration in the data
directory.

```sh
ONSIM_GATEWAY_MODE=android \
ONSIM_ANDROID_SERIAL=REPLACE_WITH_USB_SERIAL \
ONSIM_ANDROID_ADB_SERVER_SOCKET=tcp:127.0.0.1:5037 \
ONSIM_LISTEN=127.0.0.1:18080 \
ONSIM_DATA_DIR="$onsim_data" \
ONSIM_LINPHONE_ACCOUNT_FILE="$onsim_data/asterisk/linphone-account.json" \
./onsim
```

In another terminal, provision the token over USB, start Asterisk, and check
that its Linphone registration reports `Registered`.

```sh
onsim_data="$HOME/.local/share/onsim-daria"
daria_serial=REPLACE_WITH_USB_SERIAL
adb -s "$daria_serial" shell am start-foreground-service \
  -n io.onsim.gateway/.GatewayService \
  --es token "$(cat "$onsim_data/android.token")"

docker run -d --name onsim-daria-asterisk --restart unless-stopped \
  --network host -v "$onsim_data:/var/lib/onsim" onsim-daria:local asterisk

docker exec onsim-daria-asterisk asterisk -rx 'pjsip show registrations'
```

Open [onSIM on the Mac](http://127.0.0.1:18080), create the administrator
password, grant microphone access, and turn on **SIP forwarding** in Settings.
For remote web access,
use a browser-trusted HTTPS URL. Browser WebRTC TURN uses
`ONSIM_TURN_URL` and `ONSIM_TURN_SECRET_FILE`; Asterisk uses
`rtp-local.conf`. Keep ADB and its forwards on loopback and keep the entire
data directory out of Git. [Configuration reference](../docs/CONFIGURATION.md)

## 4. Verify the installation

1. Dial from the browser and confirm that both sides can hear each other. Send
   an SMS from **Messages** and verify it on the recipient phone.
2. Lock the iPhone on mobile data, then use another phone to call the Daria
   SIM and send it an SMS. Answer in Linphone, check two-way audio, and check
   the incoming SMS in Linphone chat.
3. Reboot the Daria while the host stays up. Check whether onSIM reconnects
   before the first Android unlock, then repeat a call and an SMS. The
   Companion starts at boot and keeps its token in device-protected storage.

The earlier Android Voice SIP Agent uses its own direct SIP call setup.
[Daria installation for Voice SIP Agent](https://github.com/erfanoabdi/android-voice-sip-agent/tree/daria-system/firmware)

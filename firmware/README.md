# Daria system Companion

Build from the `android-gateway` directory with Gradle 8.5 and JDK 17:

```sh
gradle -Ponsim.systemEdition=true :app:assembleRelease :app:testDebugUnitTest
```

Place the unsigned output here as `OnSIMGW.apk`, include this directory in the
ROM build and add `DariaOnSIMGW` to `PRODUCT_PACKAGES`. Soong signs the
Companion with the product platform certificate and installs its allowlists.
The Daria build uses the platform Telephony Tx route. The default build still
supports the OnePlus mixer service.

Open Companion once and select it as the default SMS app for SMS/MMS
handling. The system Companion stays alongside the existing phone app.
Provision the host-generated control token using an authorized USB connection:

```sh
adb shell am start-foreground-service -n io.onsim.gateway/.GatewayService --es token "<host token>"
```

Configure `ONSIM_GATEWAY_MODE=android` and the phone's ADB serial on the
onSIM host. Keep the ADB server and its forwards local to that host. Serve the
web panel over HTTPS and open it in Safari on the iPhone. For calls outside the
local network, configure TURN as described in [Configuration](../docs/CONFIGURATION.md).
The web panel handles incoming and outgoing calls while it is open, as well
as SMS. Ringing a locked, idle iPhone requires a push-capable client and a SIP
route. Use the existing [SIP configuration](../docs/CONFIGURATION.md) where supported by the
chosen PBX/client.

Confirm a browser dial and answer, intelligible audio in both directions,
an SMS in each direction, and host reconnection after a normal Android
reboot before first unlock. The Companion stores its control token in
device-protected storage.

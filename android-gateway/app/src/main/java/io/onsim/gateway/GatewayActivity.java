package io.onsim.gateway;

import android.Manifest;
import android.app.Activity;
import android.app.role.RoleManager;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Bundle;
import android.provider.Settings;
import android.telecom.TelecomManager;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;

import java.util.ArrayList;
import java.util.List;

public class GatewayActivity extends Activity {
    private TextView status;
    private EditText number;
    private final Runnable updateConnection = new Runnable() {
        @Override public void run() {
            refreshConnection();
            status.postDelayed(this, 1000);
        }
    };

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(32, 48, 32, 32);
        root.setGravity(Gravity.CENTER_HORIZONTAL);
        status = new TextView(this);
        status.setTextSize(18);
        number = new EditText(this);
        number.setHint("Phone number");
        number.setInputType(android.text.InputType.TYPE_CLASS_PHONE);
        Button dial = button("Dial", v -> placeCall());
        Button answer = button("Answer", v -> {
            if (GatewayInCallService.currentCall() != null) {
                GatewayInCallService.currentCall().answer(android.telecom.VideoProfile.STATE_AUDIO_ONLY);
            }
        });
        Button hangup = button("Hang up", v -> {
            if (GatewayInCallService.currentCall() != null) GatewayInCallService.currentCall().disconnect();
        });
        Button setup = button("Check default apps and permissions", v -> provisionRoles());
        root.addView(status, match());
        root.addView(number, match());
        root.addView(dial, match());
        root.addView(answer, match());
        root.addView(hangup, match());
        root.addView(setup, match());
        addServerPairing(root);
        ScrollView screen = new ScrollView(this);
        screen.addView(root);
        setContentView(screen);

        Intent intent = getIntent();
        if (intent != null && intent.getData() != null && "tel".equals(intent.getData().getScheme())) {
            number.setText(intent.getData().getSchemeSpecificPart());
        }
        startForegroundService(new Intent(this, GatewayService.class));
        provisionRoles();
    }

    @Override protected void onResume() {
        super.onResume();
        updateConnection.run();
    }

    @Override protected void onPause() {
        status.removeCallbacks(updateConnection);
        super.onPause();
    }

    private void refreshConnection() {
        TelecomManager tm = getSystemService(TelecomManager.class);
        String dialer = tm == null ? "" : tm.getDefaultDialerPackage();
        RoleManager rm = getSystemService(RoleManager.class);
        boolean sms = rm != null && rm.isRoleHeld(RoleManager.ROLE_SMS);
        GatewayService gateway = GatewayService.instance();
        boolean tlsConfigured = !gatewayPreferences().getString(
                NetworkGateway.ADDRESS_KEY, NetworkGateway.DEFAULT_ADDRESS).isEmpty();
        String connection = tlsConfigured
                ? (gateway != null && gateway.networkConnected() ? "TLS connected" : "TLS connecting")
                : (gateway != null ? "USB/ADB ready" : "Starting");
        status.setText("onSIM Gateway\nDefault dialer: " + getPackageName().equals(dialer) +
                "\nDefault SMS app: " + sms + "\nConnection: " + connection);
    }

    private void addServerPairing(LinearLayout root) {
        SharedPreferences prefs = gatewayPreferences();
        EditText address = new EditText(this);
        address.setSingleLine();
        address.setHint("HTTPS server URL or host:port");
        address.setText(prefs.getString(NetworkGateway.ADDRESS_KEY, NetworkGateway.DEFAULT_ADDRESS));
        EditText fingerprint = new EditText(this);
        fingerprint.setSingleLine();
        fingerprint.setHint("Certificate fingerprint (optional)");
        fingerprint.setText(prefs.getString(NetworkGateway.PIN_KEY, ""));
        EditText pairingToken = new EditText(this);
        pairingToken.setSingleLine();
        pairingToken.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        pairingToken.setInputType(android.text.InputType.TYPE_CLASS_TEXT |
                android.text.InputType.TYPE_TEXT_VARIATION_PASSWORD);
        pairingToken.setHint("Pairing token");
        root.addView(address, match());
        root.addView(fingerprint, match());
        root.addView(pairingToken, match());
        root.addView(button("Connect over TLS", view -> {
            String host = address.getText().toString();
            String pin = fingerprint.getText().toString();
            String token = pairingToken.getText().toString();
            if (token.isEmpty() && host.trim().equals(
                    prefs.getString(NetworkGateway.ADDRESS_KEY, NetworkGateway.DEFAULT_ADDRESS))) {
                token = NetworkGateway.savedToken(prefs);
            }
            try {
                new NetworkGateway(host, pin, token);
            } catch (IllegalArgumentException error) {
                Toast.makeText(this, "Check the server address, certificate fingerprint, and pairing token.",
                        Toast.LENGTH_LONG).show();
                return;
            }
            startForegroundService(new Intent(this, GatewayService.class)
                    .putExtra(NetworkGateway.ADDRESS_KEY, host)
                    .putExtra(NetworkGateway.PIN_KEY, pin)
                    .putExtra(NetworkGateway.NETWORK_TOKEN_KEY, token));
            pairingToken.setText("");
            status.setText("Connecting to onSIM over TLS");
        }), match());
    }

    private SharedPreferences gatewayPreferences() {
        return GatewayService.gatewayPreferences(this);
    }

    private void provisionRoles() {
        List<String> permissions = new ArrayList<>();
        String[] wanted = {
                Manifest.permission.CALL_PHONE, Manifest.permission.ANSWER_PHONE_CALLS,
                Manifest.permission.READ_PHONE_STATE, Manifest.permission.READ_PHONE_NUMBERS,
                Manifest.permission.READ_CONTACTS,
                Manifest.permission.READ_CALL_LOG, Manifest.permission.WRITE_CALL_LOG,
                Manifest.permission.SEND_SMS, Manifest.permission.RECEIVE_SMS,
                Manifest.permission.READ_SMS, Manifest.permission.RECORD_AUDIO
        };
        for (String p : wanted) if (checkSelfPermission(p) != PackageManager.PERMISSION_GRANTED) permissions.add(p);
        if (!permissions.isEmpty()) requestPermissions(permissions.toArray(new String[0]), 20);

        RoleManager roles = getSystemService(RoleManager.class);
        if (!BuildConfig.SYSTEM_EDITION && roles != null && roles.isRoleAvailable(RoleManager.ROLE_DIALER)
                && !roles.isRoleHeld(RoleManager.ROLE_DIALER)) {
            startActivityForResult(roles.createRequestRoleIntent(RoleManager.ROLE_DIALER), 21);
            return;
        }
        if (roles != null && roles.isRoleAvailable(RoleManager.ROLE_SMS) && !roles.isRoleHeld(RoleManager.ROLE_SMS)) {
            startActivityForResult(roles.createRequestRoleIntent(RoleManager.ROLE_SMS), 22);
        }
        try {
            Intent battery = new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                    Uri.parse("package:" + getPackageName()));
            startActivity(battery);
        } catch (Exception ignored) {}
    }

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request == 21) provisionRoles();
    }

    private void placeCall() {
        String value = number.getText().toString().trim();
        if (value.isEmpty()) return;
        TelecomManager tm = getSystemService(TelecomManager.class);
        if (tm != null && checkSelfPermission(Manifest.permission.CALL_PHONE) == PackageManager.PERMISSION_GRANTED) {
            tm.placeCall(Uri.fromParts("tel", value, null), new Bundle());
        }
    }

    private Button button(String text, View.OnClickListener listener) {
        Button b = new Button(this);
        b.setText(text);
        b.setOnClickListener(listener);
        return b;
    }
    private LinearLayout.LayoutParams match() {
        return new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT);
    }
}

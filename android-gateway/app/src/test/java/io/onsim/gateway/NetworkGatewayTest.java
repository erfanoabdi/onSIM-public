package io.onsim.gateway;

import android.content.SharedPreferences;

import org.junit.Test;

import java.lang.reflect.Proxy;
import java.net.URI;
import java.util.Map;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertThrows;

public class NetworkGatewayTest {
    private static final String TOKEN = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

    @Test public void validatesPairingSettings() {
        NetworkGateway gateway = new NetworkGateway(" gateway.example.test:9444 ", "AB:".repeat(31) + "AB", TOKEN);
        assertEquals("gateway.example.test", gateway.host);
        assertEquals(9444, gateway.port);
        assertEquals("ab".repeat(32), gateway.pin);
        assertThrows(IllegalArgumentException.class, () -> new NetworkGateway("gateway.example.test", "", TOKEN));
        assertThrows(IllegalArgumentException.class, () -> new NetworkGateway("gateway.example.test:9444/path", "", TOKEN));
        assertThrows(IllegalArgumentException.class, () -> new NetworkGateway("gateway.example.test:9444", "bad", TOKEN));
        assertThrows(IllegalArgumentException.class, () -> new NetworkGateway("gateway.example.test:9444", "", "short"));
    }

    @Test public void acceptsAWSSDomainOnHTTPSPort() {
        NetworkGateway gateway = new NetworkGateway("https://gateway.example.test", "", TOKEN);
        assertEquals("gateway.example.test", gateway.host);
        assertEquals(443, gateway.port);
        assertThrows(IllegalArgumentException.class,
                () -> new NetworkGateway("http://gateway.example.test", "", TOKEN));
    }

    @Test public void usesBundledPairingWithEmptyPreferences() {
        NetworkGateway gateway = NetworkGateway.read(preferences(Map.of()));
        if (BuildConfig.DEFAULT_PAIRING_TOKEN.isEmpty()) {
            assertNull(gateway);
        } else {
            URI address = URI.create(BuildConfig.DEFAULT_PAIRING_ADDRESS);
            assertEquals(address.getHost(), gateway.host);
            assertEquals(address.getPort() < 0 ? 443 : address.getPort(), gateway.port);
        }
    }

    @Test public void savedPairingOverridesBundledPairing() {
        NetworkGateway gateway = NetworkGateway.read(preferences(Map.of(
                NetworkGateway.ADDRESS_KEY, "https://gateway.example.test",
                NetworkGateway.NETWORK_TOKEN_KEY, TOKEN)));
        assertEquals("gateway.example.test", gateway.host);
        assertEquals(TOKEN, gateway.token);
    }

    private static SharedPreferences preferences(Map<String, String> values) {
        return (SharedPreferences) Proxy.newProxyInstance(SharedPreferences.class.getClassLoader(),
                new Class<?>[]{SharedPreferences.class}, (proxy, method, args) -> {
                    switch (method.getName()) {
                        case "contains": return values.containsKey(args[0]);
                        case "getString": return values.getOrDefault(args[0], (String) args[1]);
                        default: throw new UnsupportedOperationException(method.getName());
                    }
                });
    }

    @Test public void signsTheHostChallenge() throws Exception {
        assertEquals("3bc71316064c7ae3bf75214c8038b3e6ed40d87d53018da84d42e244857efdfa",
                GatewayService.hmac(TOKEN, "network:control:00000000000000000000000000000000:"));
    }
}

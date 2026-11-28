package io.onsim.gateway;

import android.content.SharedPreferences;

import org.json.JSONObject;

import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import java.util.Locale;

import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

final class NetworkGateway {
    static final String ADDRESS_KEY = "network_address";
    static final String PIN_KEY = "network_pin";
    static final String NETWORK_TOKEN_KEY = "network_token";

    final String host;
    final int port;
    final String pin;
    final String token;

    NetworkGateway(String address, String pin, String token) {
        URI uri = URI.create("tls://" + address.trim());
        if (uri.getHost() == null || uri.getPort() < 1 || uri.getPort() > 65535 ||
                uri.getUserInfo() != null || !uri.getRawPath().isEmpty() ||
                uri.getRawQuery() != null || uri.getRawFragment() != null) {
            throw new IllegalArgumentException("Enter the server as host:port.");
        }
        this.pin = pin.trim().replace(":", "").toLowerCase(Locale.ROOT);
        if (!this.pin.isEmpty() && !this.pin.matches("[0-9a-f]{64}")) {
            throw new IllegalArgumentException("Enter a SHA-256 certificate fingerprint.");
        }
        this.token = token.trim();
        if (!this.token.matches("[0-9a-fA-F]{64}")) {
            throw new IllegalArgumentException("Enter the 64-character pairing token.");
        }
        host = uri.getHost();
        port = uri.getPort();
    }

    static NetworkGateway read(SharedPreferences prefs) {
        String address = prefs.getString(ADDRESS_KEY, "");
        if (address.isEmpty()) return null;
        return new NetworkGateway(address, prefs.getString(PIN_KEY, ""),
                prefs.getString(NETWORK_TOKEN_KEY, ""));
    }

    SSLSocket connect(String type, String id) throws Exception {
        Socket tcp = new Socket();
        try {
            tcp.connect(new InetSocketAddress(host, port), 6000);
            tcp.setTcpNoDelay(true);
            SSLSocketFactory factory = pin.isEmpty()
                    ? (SSLSocketFactory) SSLSocketFactory.getDefault()
                    : pinnedFactory();
            SSLSocket socket = (SSLSocket) factory.createSocket(tcp, host, port, true);
            socket.setSoTimeout(8000);
            if (pin.isEmpty()) {
                SSLParameters parameters = socket.getSSLParameters();
                parameters.setEndpointIdentificationAlgorithm("HTTPS");
                socket.setSSLParameters(parameters);
            }
            socket.startHandshake();
            String challenge = GatewayService.readLineUnbuffered(socket.getInputStream(), 40);
            if (!challenge.matches("[0-9a-f]{32}")) throw new IOException("Invalid TLS gateway challenge");
            JSONObject auth = new JSONObject().put("version", 1).put("type", type).put("nonce", id)
                    .put("mac", GatewayService.hmac(token, "network:" + type + ":" + challenge + ":" + id));
            socket.getOutputStream().write((auth + "\n").getBytes(StandardCharsets.UTF_8));
            if (!"OK".equals(GatewayService.readLineUnbuffered(socket.getInputStream(), 8))) {
                throw new IOException("TLS gateway pairing rejected");
            }
            socket.setSoTimeout(35000);
            return socket;
        } catch (Exception error) {
            try { tcp.close(); } catch (IOException ignored) {}
            throw error;
        }
    }

    private SSLSocketFactory pinnedFactory() throws Exception {
        X509TrustManager trust = new X509TrustManager() {
            @Override public void checkClientTrusted(X509Certificate[] chain, String authType)
                    throws CertificateException {
                throw new CertificateException("Client certificate unsupported");
            }

            @Override public void checkServerTrusted(X509Certificate[] chain, String authType)
                    throws CertificateException {
                if (chain == null || chain.length == 0) throw new CertificateException("No server certificate");
                chain[0].checkValidity();
                try {
                    byte[] digest = MessageDigest.getInstance("SHA-256").digest(chain[0].getEncoded());
                    if (!MessageDigest.isEqual(GatewayService.hex(digest).getBytes(StandardCharsets.US_ASCII),
                            pin.getBytes(StandardCharsets.US_ASCII))) {
                        throw new CertificateException("Server certificate fingerprint mismatch");
                    }
                } catch (CertificateException error) {
                    throw error;
                } catch (Exception error) {
                    throw new CertificateException(error);
                }
            }

            @Override public X509Certificate[] getAcceptedIssuers() { return new X509Certificate[0]; }
        };
        SSLContext context = SSLContext.getInstance("TLS");
        context.init(null, new TrustManager[]{trust}, null);
        return context.getSocketFactory();
    }
}

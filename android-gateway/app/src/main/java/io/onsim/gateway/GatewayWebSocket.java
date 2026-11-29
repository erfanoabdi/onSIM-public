package io.onsim.gateway;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.SocketTimeoutException;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.Response;
import okhttp3.WebSocket;
import okhttp3.WebSocketListener;
import okio.ByteString;

final class GatewayWebSocket extends WebSocketListener {
    private static final OkHttpClient CLIENT = new OkHttpClient.Builder()
            .pingInterval(15, TimeUnit.SECONDS)
            .followRedirects(false)
            .build();
    private static final byte[] END = new byte[0];

    private final CountDownLatch opened = new CountDownLatch(1);
    private final ArrayBlockingQueue<byte[]> incoming = new ArrayBlockingQueue<>(128);
    private volatile boolean ready;
    private volatile boolean closed;

    static NetworkGateway.Connection connect(String url) throws Exception {
        GatewayWebSocket listener = new GatewayWebSocket();
        WebSocket socket = CLIENT.newWebSocket(new Request.Builder().url(url).build(), listener);
        try {
            if (!listener.opened.await(8, TimeUnit.SECONDS) || !listener.ready || listener.closed) {
                throw new IOException("Could not open gateway WebSocket");
            }
            return new NetworkGateway.Connection(listener.input(), listener.output(socket), () -> {
                listener.finish();
                socket.cancel();
            });
        } catch (Exception error) {
            socket.cancel();
            throw error;
        }
    }

    @Override public void onOpen(WebSocket socket, Response response) {
        ready = true;
        opened.countDown();
    }

    @Override public void onMessage(WebSocket socket, ByteString message) {
        if (message.size() == 0) return;
        if (message.size() > (1 << 20) || !incoming.offer(message.toByteArray())) {
            finish();
            socket.cancel();
        }
    }

    @Override public void onMessage(WebSocket socket, String message) {
        finish();
        socket.cancel();
    }

    @Override public void onClosing(WebSocket socket, int code, String reason) {
        finish();
        socket.close(code, null);
    }

    @Override public void onFailure(WebSocket socket, Throwable error, Response response) { finish(); }

    private void finish() {
        closed = true;
        incoming.clear();
        incoming.offer(END);
        opened.countDown();
    }

    private InputStream input() {
        return new InputStream() {
            private byte[] frame = END;
            private int offset;

            @Override public int read() throws IOException {
                byte[] value = new byte[1];
                return read(value, 0, 1) < 0 ? -1 : value[0] & 0xff;
            }

            @Override public int read(byte[] bytes, int start, int length) throws IOException {
                if (length == 0) return 0;
                if (closed) return -1;
                if (offset == frame.length) {
                    try {
                        frame = incoming.poll(35, TimeUnit.SECONDS);
                    } catch (InterruptedException error) {
                        Thread.currentThread().interrupt();
                        throw new IOException(error);
                    }
                    if (frame == null) throw new SocketTimeoutException("Gateway WebSocket timed out");
                    if (frame == END) return -1;
                    offset = 0;
                }
                int count = Math.min(length, frame.length - offset);
                System.arraycopy(frame, offset, bytes, start, count);
                offset += count;
                return count;
            }
        };
    }

    private OutputStream output(WebSocket socket) {
        return new OutputStream() {
            @Override public void write(int value) throws IOException { write(new byte[]{(byte) value}); }

            @Override public void write(byte[] bytes, int offset, int length) throws IOException {
                if (closed || socket.queueSize() > 65536 || !socket.send(ByteString.of(bytes, offset, length))) {
                    throw new IOException("Gateway WebSocket send failed");
                }
            }
        };
    }
}

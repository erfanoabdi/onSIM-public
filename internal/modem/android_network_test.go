package modem

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"

	"nhooyr.io/websocket"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAndroidNetworkControlAudioAndReconnect(t *testing.T) {
	t.Run("TLS", func(t *testing.T) { testAndroidNetwork(t, false) })
	t.Run("WebSocket", func(t *testing.T) { testAndroidNetwork(t, true) })
}

func testAndroidNetwork(t *testing.T, useWebSocket bool) {
	certificateServer := httptest.NewTLSServer(nil)
	serverCertificate := certificateServer.TLS.Certificates[0]
	roots := x509.NewCertPool()
	roots.AddCert(certificateServer.Certificate())
	certificateServer.Close()

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{serverCertificate}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	tokenFile := filepath.Join(t.TempDir(), "android.token")
	if err := GenerateAndroidToken(tokenFile); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := AndroidConfig{TokenPath: tokenFile, NetworkListener: listener, ADB: "/missing-adb"}
	var controller Controller
	var server *httptest.Server
	if useWebSocket {
		cfg.NetworkListener = nil
		cfg.NetworkWebSocket = true
		multi := NewMultiAndroid([]AndroidGateway{{ID: "phone", Config: cfg}}, logger).(*multiController)
		controller = multi.controllers["phone"]
		server = httptest.NewTLSServer(AndroidWebSocketHandler(ctx, multi))
		defer server.Close()
	} else {
		controller = NewAndroid(cfg, logger)
	}
	controller.Start(ctx)

	dial := func() (net.Conn, *bufio.Reader) {
		t.Helper()
		var conn net.Conn
		if useWebSocket {
			ws, _, err := websocket.Dial(ctx, server.URL, &websocket.DialOptions{HTTPClient: server.Client()})
			if err != nil {
				t.Fatal(err)
			}
			conn = websocket.NetConn(ctx, ws, websocket.MessageBinary)
		} else {
			var err error
			conn, err = tls.Dial("tcp", listener.Addr().String(), &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12})
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { conn.Close() })
		conn.SetDeadline(time.Now().Add(4 * time.Second))
		return conn, bufio.NewReader(conn)
	}
	sendAuth := func(conn net.Conn, reader *bufio.Reader, kind, id, token string) string {
		t.Helper()
		challenge, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		digest := hmacHex(token, "network:"+kind+":"+strings.TrimSpace(challenge)+":"+id)
		if err := json.NewEncoder(conn).Encode(wireMessage{Version: 1, Type: kind, Nonce: id, MAC: digest}); err != nil {
			t.Fatal(err)
		}
		return digest
	}
	invalid, invalidReader := dial()
	badMAC := sendAuth(invalid, invalidReader, "control", "", "wrong token")
	if _, err := invalidReader.ReadByte(); err == nil {
		t.Fatalf("wrong token was not rejected: %v", err)
	}
	if controller.Healthy() {
		t.Fatal("invalid pairing marked gateway online")
	}

	rawToken, err := os.ReadFile(tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(rawToken))
	control, controlReader := dial()
	validMAC := sendAuth(control, controlReader, "control", "", token)
	if validMAC == badMAC {
		t.Fatal("challenge MAC did not change")
	}
	if ack, err := controlReader.ReadString('\n'); err != nil || ack != "OK\n" {
		t.Fatalf("control handshake: %q %v", ack, err)
	}
	waitForAndroidEvent(t, ctx, controller, "device.online")
	if err := json.NewEncoder(control).Encode(wireMessage{Type: "status", Data: json.RawMessage(
		`{"simReady":true,"audioDownlinkOk":true,"audioUplinkOk":true}`,
	)}); err != nil {
		t.Fatal(err)
	}

	replay, replayReader := dial()
	if _, err := replayReader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(replay).Encode(wireMessage{Version: 1, Type: "control", MAC: validMAC}); err != nil {
		t.Fatal(err)
	}
	if _, err := replayReader.ReadByte(); err == nil {
		t.Fatalf("replayed authentication was not rejected: %v", err)
	}

	requests := json.NewDecoder(controlReader)
	respond := func(id string, data json.RawMessage) {
		t.Helper()
		if err := json.NewEncoder(control).Encode(wireMessage{Type: "response", ID: id, Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	dialResult := make(chan error, 1)
	go func() { dialResult <- controller.Dial(ctx, "+12025550123") }()
	var command wireMessage
	if err := requests.Decode(&command); err != nil || command.Action != "dial" {
		t.Fatalf("dial command: %+v %v", command, err)
	}
	respond(command.ID, json.RawMessage(`{}`))
	if err := <-dialResult; err != nil {
		t.Fatal(err)
	}

	contactNames := make(chan map[string]string, 1)
	go func() {
		names, _ := controller.(*androidController).LookupContactNames(ctx, Route{}, []string{"+12025550123"})
		contactNames <- names
	}()
	if err := requests.Decode(&command); err != nil || command.Action != "contacts.lookup" {
		t.Fatalf("contact lookup command: %+v %v", command, err)
	}
	respond(command.ID, json.RawMessage(`{"+12025550123":"Example Contact"}`))
	if names := <-contactNames; names["+12025550123"] != "Example Contact" {
		t.Fatalf("contact names: %v", names)
	}
	contacts := make(chan []Contact, 1)
	go func() {
		results, _ := controller.(*androidController).SearchContacts(ctx, Route{}, "Example")
		contacts <- results
	}()
	if err := requests.Decode(&command); err != nil || command.Action != "contacts.search" {
		t.Fatalf("contact search command: %+v %v", command, err)
	}
	respond(command.ID, json.RawMessage(`{"contacts":[{"displayName":"Example Contact","number":"+12025550123"}]}`))
	if results := <-contacts; len(results) != 1 || results[0] != (Contact{"Example Contact", "+12025550123"}) {
		t.Fatalf("contact search results: %v", results)
	}
	if !controller.AudioCapable() {
		t.Fatal("Companion audio status not applied")
	}

	audioReady := make(chan io.ReadWriteCloser, 1)
	audioError := make(chan error, 1)
	go func() {
		stream, err := controller.OpenAudio(ctx)
		if err != nil {
			audioError <- err
			return
		}
		audioReady <- stream
	}()
	if err := requests.Decode(&command); err != nil || command.Action != "audio.connect" {
		t.Fatalf("audio command: %+v %v", command, err)
	}
	var audioRequest struct{ ID string }
	if err := json.Unmarshal(command.Data, &audioRequest); err != nil || len(audioRequest.ID) != 32 {
		t.Fatalf("audio correlation ID: %v", err)
	}
	respond(command.ID, json.RawMessage(`{}`))

	audioPeer, audioReader := dial()
	sendAuth(audioPeer, audioReader, "audio", audioRequest.ID, token)
	if ack, err := audioReader.ReadString('\n'); err != nil || ack != "OK\n" {
		t.Fatalf("audio handshake: %q %v", ack, err)
	}
	var stream io.ReadWriteCloser
	select {
	case stream = <-audioReady:
	case err := <-audioError:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	expect := func(reader io.Reader, value string) {
		t.Helper()
		bytes := make([]byte, len(value))
		if _, err := io.ReadFull(reader, bytes); err != nil || string(bytes) != value {
			t.Fatalf("read PCM: %q %v", bytes, err)
		}
	}
	if _, err := io.WriteString(audioPeer, "from-android"); err != nil {
		t.Fatal(err)
	}
	expect(stream, "from-android")
	if _, err := io.WriteString(stream, "from-host"); err != nil {
		t.Fatal(err)
	}
	expect(audioReader, "from-host")
	defer stream.Close()

	control.Close()
	waitForAndroidEvent(t, ctx, controller, "device.offline")
	if _, err := audioReader.ReadByte(); err == nil {
		t.Fatalf("PCM connection did not close with control: %v", err)
	}
	newControl, newReader := dial()
	sendAuth(newControl, newReader, "control", "", token)
	if ack, err := newReader.ReadString('\n'); err != nil || ack != "OK\n" {
		t.Fatalf("reconnect: %q %v", ack, err)
	}
	waitForAndroidEvent(t, ctx, controller, "device.online")
}

func waitForAndroidEvent(t *testing.T, ctx context.Context, controller Controller, want string) {
	t.Helper()
	select {
	case event := <-controller.Events():
		if event.Type != want {
			t.Fatalf("event = %q, want %q", event.Type, want)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

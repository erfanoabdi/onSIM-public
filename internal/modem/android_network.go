package modem

import (
	"bufio"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"nhooyr.io/websocket"
)

type androidNetwork struct {
	listener net.Listener
	control  chan net.Conn
	mu       sync.Mutex
	audio    map[string]chan net.Conn
	session  context.Context
	slots    chan struct{}
}

func newAndroidNetwork(listener net.Listener) *androidNetwork {
	return &androidNetwork{listener: listener, control: make(chan net.Conn), audio: make(map[string]chan net.Conn), slots: make(chan struct{}, 16)}
}

// Preserve bytes that arrived with the authentication line, including PCM.
type bufferedAndroidConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedAndroidConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

type androidPCMConn struct {
	net.Conn
	stop func() bool
}

func (c *androidPCMConn) Close() error {
	c.stop()
	return c.Conn.Close()
}

func (a *androidController) runNetwork(ctx context.Context) {
	n := a.network
	token, err := os.ReadFile(a.cfg.TokenPath)
	if err != nil || len(strings.TrimSpace(string(token))) < 32 {
		a.setOffline(errors.New("ANDROID_TOKEN_INVALID"))
		return
	}
	n.mu.Lock()
	a.token = strings.TrimSpace(string(token))
	n.mu.Unlock()
	if n.listener != nil {
		defer n.listener.Close()
		stopListener := context.AfterFunc(ctx, func() { _ = n.listener.Close() })
		defer stopListener()
		go a.acceptNetwork(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case conn := <-n.control:
			if err := acknowledgeAndroid(conn); err != nil {
				_ = conn.Close()
				continue
			}
			// A read timeout on the Companion and a status request here keep
			// the control leg alive across NAT and detect silent disconnects.
			controlCtx, cancel := context.WithCancel(ctx)
			n.mu.Lock()
			n.session = controlCtx
			n.mu.Unlock()
			a.setConnected(conn, bufio.NewWriter(conn))
			stopConn := context.AfterFunc(controlCtx, func() { _ = conn.Close() })
			go a.keepNetworkAlive(controlCtx, conn)
			err := a.readLoop(controlCtx)
			cancel()
			stopConn()
			a.setOffline(err)
			a.closeControl()
		}
	}
}

func (a *androidController) keepNetworkAlive(ctx context.Context, conn net.Conn) {
	ticker := time.NewTicker(12 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe, cancel := context.WithTimeout(ctx, 8*time.Second)
			response, err := a.request(probe, "status", nil)
			cancel()
			if err != nil {
				_ = conn.Close()
				return
			}
			if ctx.Err() == nil {
				a.updateStatus(response.Data)
			}
		}
	}
}

func (a *androidController) acceptNetwork(ctx context.Context) {
	// Bound unauthenticated connections while they perform TLS and auth.
	slots := a.network.slots
	for {
		conn, err := a.network.listener.Accept()
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				if !a.authenticateNetwork(ctx, conn) {
					_ = conn.Close()
				}
			}()
		default:
			_ = conn.Close()
		}
	}
}

func (a *androidController) authenticateNetwork(ctx context.Context, conn net.Conn) bool {
	_ = conn.SetDeadline(time.Now().Add(7 * time.Second))
	challenge, err := secureNonce()
	if err != nil {
		return false
	}
	if _, err := io.WriteString(conn, challenge+"\n"); err != nil {
		return false
	}
	reader := bufio.NewReaderSize(conn, 1024)
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return false
	}
	var auth wireMessage
	if json.Unmarshal(line, &auth) != nil || auth.Version != androidProtocolVersion {
		return false
	}
	var destination chan net.Conn
	switch auth.Type {
	case "control":
		if auth.Nonce != "" {
			return false
		}
		destination = a.network.control
	case "audio":
		a.network.mu.Lock()
		destination = a.network.audio[auth.Nonce]
		a.network.mu.Unlock()
	default:
		return false
	}
	a.network.mu.Lock()
	token := a.token
	a.network.mu.Unlock()
	if token == "" {
		return false
	}
	expected := hmacHex(token, "network:"+auth.Type+":"+challenge+":"+auth.Nonce)
	if destination == nil || !hmac.Equal([]byte(auth.MAC), []byte(expected)) {
		return false
	}
	handoff, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	select {
	case destination <- &bufferedAndroidConn{Conn: conn, reader: reader}:
		return true
	case <-handoff.Done():
		return false
	}
}

func acknowledgeAndroid(conn net.Conn) error {
	if _, err := io.WriteString(conn, "OK\n"); err != nil {
		return err
	}
	return conn.SetDeadline(time.Time{})
}

func (a *androidController) openNetworkAudio(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	id, err := secureNonce()
	if err != nil {
		return nil, err
	}
	n := a.network
	incoming := make(chan net.Conn)
	n.mu.Lock()
	session := n.session
	if session == nil || session.Err() != nil {
		n.mu.Unlock()
		return nil, errors.New("ANDROID_GATEWAY_OFFLINE")
	}
	n.audio[id] = incoming
	n.mu.Unlock()
	defer func() {
		n.mu.Lock()
		delete(n.audio, id)
		n.mu.Unlock()
	}()
	if _, err := a.request(ctx, "audio.connect", map[string]string{"id": id}); err != nil {
		return nil, err
	}
	select {
	case conn := <-incoming:
		if err := acknowledgeAndroid(conn); err != nil {
			_ = conn.Close()
			return nil, err
		}
		return &androidPCMConn{Conn: conn, stop: context.AfterFunc(session, func() { _ = conn.Close() })}, nil
	case <-session.Done():
		return nil, errors.New("ANDROID_GATEWAY_DISCONNECTED")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// AndroidWebSocketHandler serves the binary gateway transport through the web proxy.
func AndroidWebSocketHandler(ctx context.Context, controller Controller) http.Handler {
	multi, ok := controller.(*multiController)
	if !ok {
		return http.NotFoundHandler()
	}
	for _, gateway := range multi.controllers {
		if gateway.cfg.NetworkWebSocket {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case gateway.network.slots <- struct{}{}:
					defer func() { <-gateway.network.slots }()
				default:
					http.Error(w, "Gateway busy", http.StatusServiceUnavailable)
					return
				}
				ws, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				conn := websocket.NetConn(ctx, ws, websocket.MessageBinary)
				ws.SetReadLimit(1 << 20)
				if !gateway.authenticateNetwork(ctx, conn) {
					_ = ws.CloseNow()
				}
			})
		}
	}
	return http.NotFoundHandler()
}

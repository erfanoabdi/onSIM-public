package media

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pion/stun/v3"
	"github.com/pion/webrtc/v4"
)

type turnRelay struct {
	url    string
	secret []byte
}

// ConfigureTURN is called at startup, before the server accepts requests.
func (m *Manager) ConfigureTURN(url, secretFile string) error {
	if url == "" && secretFile == "" {
		return nil
	}
	uri, err := stun.ParseURI(url)
	if err != nil || (uri.Scheme != stun.SchemeTypeTURN && uri.Scheme != stun.SchemeTypeTURNS) || secretFile == "" {
		return errors.New("set ONSIM_TURN_URL to a TURN URI and provide ONSIM_TURN_SECRET_FILE")
	}
	raw, err := os.ReadFile(secretFile)
	if err != nil {
		return errors.New("cannot read TURN secret file")
	}
	secret := strings.TrimSpace(string(raw))
	if secret == "" {
		return errors.New("TURN secret file is empty")
	}
	m.turn = &turnRelay{url: url, secret: []byte(secret)}
	return nil
}

func (m *Manager) ICEConfiguration(peer string) webrtc.Configuration {
	if m.turn == nil {
		return webrtc.Configuration{ICEServers: []webrtc.ICEServer{}}
	}
	return webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{m.turn.credentials(peer, time.Now().Add(2*time.Hour))},
	}
}

func (t *turnRelay) credentials(peer string, expires time.Time) webrtc.ICEServer {
	username := strconv.FormatInt(expires.Unix(), 10) + ":onsim-" + peer
	mac := hmac.New(sha1.New, t.secret)
	_, _ = mac.Write([]byte(username))
	return webrtc.ICEServer{
		URLs: []string{t.url}, Username: username,
		Credential: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	}
}

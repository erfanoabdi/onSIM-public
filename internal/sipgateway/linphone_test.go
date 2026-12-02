package sipgateway

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"onsim/internal/app"
	"onsim/internal/domain"
	"onsim/internal/modem"
)

type linphoneTestContacts struct{ modem.Controller }

func (linphoneTestContacts) LookupContactNames(context.Context, modem.Route, []string) (map[string]string, error) {
	return map[string]string{"+12025550123": "Erfan"}, nil
}

type captureSMSRequest struct{ request *sip.Request }

var errSMSRequestCaptured = errors.New("SIP request captured")

func (c *captureSMSRequest) Request(_ context.Context, req *sip.Request) (sip.ClientTransaction, error) {
	c.request = req
	return nil, errSMSRequestCaptured
}

func TestLinphoneSMSIncludesContactName(t *testing.T) {
	ua, err := sipgo.NewUA()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ua.Close() })
	client, err := sipgo.NewClient(ua)
	if err != nil {
		t.Fatal(err)
	}
	capture := &captureSMSRequest{}
	client.TxRequester = capture
	gateway := &Gateway{
		app: app.New(nil, linphoneTestContacts{}, nil, nil), client: client,
		linphone: &linphoneAccount{Username: "gateway", Recipient: "iphone"},
	}
	err = gateway.sendMessage(context.Background(), &domain.Message{Number: "+12025550123", Body: "test"})
	if !errors.Is(err, errSMSRequestCaptured) {
		t.Fatalf("expected SIP request, got %v", err)
	}
	if got := string(capture.request.Body()); got != "SMS from Erfan\n\ntest" {
		t.Errorf("unexpected Linphone SMS body %q", got)
	}
}

func TestLinphoneAccountGeneratesInboundOnlyAsteriskConfig(t *testing.T) {
	dir := t.TempDir()
	accountFile := filepath.Join(dir, "account.json")
	generated := filepath.Join(dir, "pjsip-generated.conf")
	for _, content := range []string{
		`{"username":"gateway","password":"line\n[extra]","recipient":"iphone"}`,
		`{"username":"gateway","password":"password","recipient":"gateway"}`,
	} {
		if err := os.WriteFile(accountFile, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readLinphoneAccount(accountFile); err == nil {
			t.Fatal("accepted invalid Linphone credentials")
		}
	}
	if err := os.WriteFile(accountFile, []byte(`{"username":"gateway","password":"example-password","recipient":"iphone"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	account, err := readLinphoneAccount(accountFile)
	if err != nil {
		t.Fatal(err)
	}
	gateway := &Gateway{linphone: account, cfg: Config{Listen: "127.0.0.1:5062", GeneratedConfig: generated}}
	if err := gateway.ensureCredentials(); err != nil {
		t.Fatal(err)
	}
	config, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"bind=127.0.0.1:5060", "verify_server=yes",
		"outbound_auth=linphone-auth", "from_user=gateway",
		"contact=sip:iphone@sip.linphone.org:5061",
		"context=linphone-closed",
		"media_encryption=sdes",
	} {
		if !strings.Contains(string(config), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(string(config), "[1001-auth]") {
		t.Error("local SIP dialing endpoint still enabled")
	}
	if strings.Contains(string(config), "type=registration") {
		t.Error("the outbound-only Linphone gateway must not register as a chat recipient")
	}
}

package sipgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"

	"onsim/internal/domain"
)

const linphoneDomain = "sip.linphone.org"

var (
	linphoneUser     = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)
	linphonePassword = regexp.MustCompile(`^[A-Za-z0-9!$%&()*+,.=?@_~:/-]+$`)
)

type linphoneAccount struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	Recipient string `json:"recipient"`
}

func readLinphoneAccount(path string) (*linphoneAccount, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Linphone account: %w", err)
	}
	var account linphoneAccount
	if err = json.Unmarshal(data, &account); err != nil ||
		!linphoneUser.MatchString(account.Username) || !linphoneUser.MatchString(account.Recipient) ||
		!linphonePassword.MatchString(account.Password) || strings.EqualFold(account.Username, account.Recipient) {
		return nil, errors.New("Linphone account requires distinct hosted usernames and an Asterisk-safe password")
	}
	return &account, nil
}

func (a *linphoneAccount) asteriskConfig() string {
	return fmt.Sprintf(`
[transport-linphone]
type=transport
protocol=tls
bind=0.0.0.0:5061
method=tlsv1_2
ca_list_file=/etc/ssl/certs/ca-certificates.crt
verify_server=yes

[linphone-auth]
type=auth
auth_type=userpass
username=%[1]s
password=%[2]s

[linphone-registration]
type=registration
transport=transport-linphone
outbound_auth=linphone-auth
server_uri=sip:sip.linphone.org:5061
client_uri=sip:%[1]s@sip.linphone.org
contact_user=%[1]s
retry_interval=60

[1001]
type=aor
contact=sip:%[3]s@sip.linphone.org:5061

[1001]
type=endpoint
transport=transport-linphone
context=linphone-closed
message_context=linphone-closed
outbound_auth=linphone-auth
from_user=%[1]s
from_domain=sip.linphone.org
aors=1001
disallow=all
allow=ulaw,alaw
media_encryption=sdes
direct_media=no
rtp_symmetric=yes
ice_support=yes
dtmf_mode=rfc4733
`, a.Username, a.Password, a.Recipient)
}

func (a *linphoneAccount) sendSMS(ctx context.Context, client *sipgo.Client, msg *domain.Message) error {
	to := sip.Uri{Scheme: "sip", User: a.Recipient, Host: linphoneDomain}
	from := sip.Uri{Scheme: "sip", User: a.Username, Host: linphoneDomain}
	target := to
	target.Port = 5061
	req := sip.NewRequest(sip.MESSAGE, target)
	req.SetTransport("TLS")
	req.AppendHeader(&sip.ToHeader{Address: to})
	req.AppendHeader(&sip.FromHeader{Address: from, Params: tagParams()})
	req.AppendHeader(sip.NewHeader("Content-Type", "text/plain; charset=utf-8"))
	req.SetBody([]byte("SMS from " + msg.Number + "\n\n" + msg.Body))
	response, err := client.Do(ctx, req)
	if err == nil && (response.StatusCode == sip.StatusUnauthorized || response.StatusCode == sip.StatusProxyAuthRequired) {
		response, err = client.DoDigestAuth(ctx, req, response, sipgo.DigestAuth{Username: a.Username, Password: a.Password})
	}
	if err != nil {
		return err
	}
	if !response.IsSuccess() {
		return fmt.Errorf("SIP_%d", response.StatusCode)
	}
	return nil
}

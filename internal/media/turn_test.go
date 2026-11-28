package media

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTURNCredentialsOnlyDiscloseTemporaryPassword(t *testing.T) {
	relay := turnRelay{url: "turn:relay.example:3478?transport=tcp", secret: []byte("test-secret-only")}
	server := relay.credentials("browser", time.Unix(1730000000, 0))
	if server.Username != "1730000000:onsim-browser" || server.Credential != "gde2VeUg2GciL5Ysht0tiBMnP6Q=" {
		t.Fatalf("unexpected TURN credentials: %#v", server)
	}
	encoded, err := json.Marshal(server)
	if err != nil || strings.Contains(string(encoded), "test-secret-only") {
		t.Fatal("ICE configuration exposed the shared secret")
	}
}

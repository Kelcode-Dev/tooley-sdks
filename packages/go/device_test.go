package tooley

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDeviceClaimUnion(t *testing.T) {
	for _, input := range []string{
		`{"status":"approved"}`,
		`{"status":"pending"}`,
		`{"status":"pending","interval_s":5,"device_token":"secret"}`,
		`{"status":"unexpected"}`,
	} {
		var claim DeviceAuthorisationClaim
		if json.Unmarshal([]byte(input), &claim) == nil {
			t.Fatal("invalid claim accepted")
		}
	}
	var claim DeviceAuthorisationClaim
	if err := json.Unmarshal([]byte(`{"status":"pending","interval_s":5}`), &claim); err != nil || claim.State == nil || claim.Approved != nil {
		t.Fatal("valid pending state rejected")
	}
	token := "tfc-" + strings.Repeat("a", 43)
	if err := json.Unmarshal([]byte(`{"status":"approved","credential_id":"dc-test","device_token":"`+token+`","wallet_id":"w-test","scopes":["wallet:balance"],"label":"","created_at_ms":1,"expires_at_ms":2}`), &claim); err != nil || claim.Approved == nil || claim.State != nil {
		t.Fatal("valid approved state rejected")
	}
}

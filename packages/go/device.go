package tooley

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
)

func (DeviceAuthorisationStarted) String() string {
	return "Device authorisation (secrets redacted)"
}

func (v DeviceAuthorisationStarted) GoString() string {
	return v.String()
}

func (DeviceAuthorisationClaimApproved) String() string {
	return "Device credential (secret redacted)"
}

func (v DeviceAuthorisationClaimApproved) GoString() string {
	return v.String()
}

func (DeviceAuthorisationClaim) String() string {
	return "Device claim (secret redacted)"
}

func (v DeviceAuthorisationClaim) GoString() string {
	return v.String()
}

// UnmarshalJSON enforces the published discriminated claim union. Invalid
// or incomplete replies are ambiguous outcomes and must not be retried.
func (v *DeviceAuthorisationClaim) UnmarshalJSON(data []byte) error {
	*v = DeviceAuthorisationClaim{}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return failure("invalid device claim")
	}
	var status string
	if json.Unmarshal(fields["status"], &status) != nil {
		return failure("invalid device claim")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	switch status {
	case "approved":
		for _, key := range []string{"credential_id", "device_token", "wallet_id", "scopes", "label", "created_at_ms", "expires_at_ms"} {
			if raw, ok := fields[key]; !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				return failure("invalid device claim")
			}
		}
		var approved DeviceAuthorisationClaimApproved
		if d.Decode(&approved) != nil || !deviceBearer(approved.DeviceToken) ||
			approved.CredentialID == "" || approved.WalletID == "" || len(approved.Scopes) == 0 ||
			approved.CreatedAtMS <= 0 || approved.ExpiresAtMS <= approved.CreatedAtMS {
			return failure("invalid device claim")
		}
		v.Approved = &approved
	case "pending", "consumed", "expired", "denied", "invalidated", "unknown":
		var state DeviceAuthorisationClaimState
		if d.Decode(&state) != nil || (status == "pending" && (state.IntervalS == nil || *state.IntervalS <= 0)) {
			return failure("invalid device claim")
		}
		v.State = &state
	default:
		return failure("invalid device claim")
	}
	return nil
}

var deviceBearerPattern = regexp.MustCompile("^tfc-[A-Za-z0-9_-]{43}$")

func deviceBearer(s string) bool {
	return deviceBearerPattern.MatchString(s)
}

// StartDeviceAuthorisation is anonymous even on a credentialled client.
// The returned private secret must be held in memory only.
func (c *Client) StartDeviceAuthorisation(ctx context.Context, payload DeviceAuthorisationStartRequest) (DeviceAuthorisationStarted, error) {
	v, err := request[DeviceAuthorisationStarted](ctx, c, "POST", "/v1/device/authorisations", false, payload)
	if err != nil {
		return DeviceAuthorisationStarted{}, err
	}
	if !deviceBearer(v.DeviceSecret) || v.GrantID == "" || v.UserCode == "" ||
		v.VerificationURL == "" || v.ExpiresAtMS <= 0 || v.IntervalS <= 0 {
		return DeviceAuthorisationStarted{}, failure("invalid device authorisation")
	}
	return v, nil
}

// ClaimDeviceAuthorisation makes exactly one poll using the private grant
// secret, never the configured API token. Only a pending or explicit 429
// response may be followed by another poll. A transport failure, malformed
// response or terminal state must not trigger automatic re-issuance.
func (c *Client) ClaimDeviceAuthorisation(ctx context.Context, secret string) (DeviceAuthorisationClaim, error) {
	if !deviceBearer(secret) {
		return DeviceAuthorisationClaim{}, failure("invalid device secret")
	}
	poll := *c
	poll.token = secret
	v, err := request[DeviceAuthorisationClaim](ctx, &poll, "POST", "/v1/device/authorisations/claim", true, struct{}{})
	if err != nil {
		return DeviceAuthorisationClaim{}, err
	}
	return v, nil
}

func (c *Client) GetDeviceCredentialStatus(ctx context.Context) (DeviceCredentialStatus, error) {
	if !deviceBearer(c.token) {
		return DeviceCredentialStatus{}, failure("device credential required")
	}
	return request[DeviceCredentialStatus](ctx, c, "GET", "/v1/device", true, nil)
}

// RevokeDeviceCredential never sends a primary token to the device endpoint.
func (c *Client) RevokeDeviceCredential(ctx context.Context) (DeviceCredentialRevoke, error) {
	if !deviceBearer(c.token) {
		return DeviceCredentialRevoke{}, failure("device credential required")
	}
	return request[DeviceCredentialRevoke](ctx, c, "POST", "/v1/device/revoke", true, nil)
}

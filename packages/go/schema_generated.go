// Code generated from contracts/openapi.json; DO NOT EDIT.
package tooley

const APIContractVersion = "1.4.0"

type CheckoutCreated struct {
	PurchaseID  string `json:"purchase_id"`
	CheckoutURL string `json:"checkout_url"`
	Credits     int64  `json:"credits"`
}

type CheckoutRequest struct {
	Email             string `json:"email"`
	EmailConfirmation string `json:"email_confirmation"`
	Ack               string `json:"ack"`
}

type CreditPack struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	Credits     int64   `json:"credits"`
	PriceMinor  int64   `json:"price_minor"`
	Currency    string  `json:"currency"`
	DisplayNote *string `json:"display_note,omitempty"`
}

type CreditPackList struct {
	Gateway  string       `json:"gateway"`
	Packages []CreditPack `json:"packages"`
}

type DeviceAuthorisationClaim struct {
	State    *DeviceAuthorisationClaimState    `json:"-"`
	Approved *DeviceAuthorisationClaimApproved `json:"-"`
}

type DeviceAuthorisationClaimApproved struct {
	Status       string   `json:"status"`
	CredentialID string   `json:"credential_id"`
	DeviceToken  string   `json:"device_token"`
	WalletID     string   `json:"wallet_id"`
	Scopes       []string `json:"scopes"`
	Label        string   `json:"label"`
	ExpiresAtMS  int64    `json:"expires_at_ms"`
	CreatedAtMS  int64    `json:"created_at_ms"`
}

type DeviceAuthorisationClaimState struct {
	Status    string `json:"status"`
	IntervalS *int64 `json:"interval_s,omitempty"`
}

type DeviceAuthorisationStartRequest struct {
	Label *string `json:"label,omitempty"`
}

type DeviceAuthorisationStarted struct {
	GrantID         string `json:"grant_id"`
	DeviceSecret    string `json:"device_secret"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresAtMS     int64  `json:"expires_at_ms"`
	IntervalS       int64  `json:"interval_s"`
}

type DeviceCredentialRevoke struct {
	Revoked      bool   `json:"revoked"`
	CredentialID string `json:"credential_id"`
}

type DeviceCredentialStatus struct {
	CredentialID  string   `json:"credential_id"`
	WalletID      string   `json:"wallet_id"`
	Scopes        []string `json:"scopes"`
	Label         string   `json:"label"`
	CreatedAtMS   int64    `json:"created_at_ms"`
	ExpiresAtMS   int64    `json:"expires_at_ms"`
	State         string   `json:"state"`
	RevokedReason string   `json:"revoked_reason"`
	LastUsedMS    *int64   `json:"last_used_ms,omitempty"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Job struct {
	ID           string       `json:"id"`
	Tool         string       `json:"tool"`
	State        string       `json:"state"`
	CreatedMS    int64        `json:"created_ms"`
	PriceCredits *int64       `json:"price_credits,omitempty"`
	Tariff       *JobTariff   `json:"tariff,omitempty"`
	StartedMS    *int64       `json:"started_ms,omitempty"`
	DurationMS   *int64       `json:"duration_ms,omitempty"`
	Processor    JobProcessor `json:"processor"`
	Error        *JobError    `json:"error"`
	Result       *JobResult   `json:"result,omitempty"`
}

type JobError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type JobProcessor struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type JobResult struct {
	Outputs  []JobResultOutputsItem `json:"outputs,omitempty"`
	Metadata map[string]any         `json:"metadata,omitempty"`
}

type JobResultOutputsItem struct {
	Index       int64   `json:"index"`
	Name        *string `json:"name,omitempty"`
	ContentType *string `json:"content_type,omitempty"`
	Bytes       *int64  `json:"bytes,omitempty"`
	FID         *string `json:"fid,omitempty"`
}

type JobSubmission struct {
	JobID           string `json:"job_id"`
	State           string `json:"state"`
	PriceCredits    int64  `json:"price_credits"`
	PollURL         string `json:"poll_url"`
	Deduplicated    bool   `json:"deduplicated"`
	CreditsReserved *int64 `json:"credits_reserved,omitempty"`
}

type JobTariff struct {
	ToolID  string `json:"tool_id"`
	Credits int64  `json:"credits"`
	Source  string `json:"source"`
}

type OutputIndex struct {
	JobID   string                   `json:"job_id"`
	Outputs []OutputIndexOutputsItem `json:"outputs"`
}

type OutputIndexOutputsItem struct {
	Index       int64   `json:"index"`
	Name        *string `json:"name,omitempty"`
	ContentType *string `json:"content_type,omitempty"`
	Bytes       *int64  `json:"bytes,omitempty"`
	URL         string  `json:"url"`
}

type Purchase struct {
	PurchaseID    string  `json:"purchase_id"`
	State         string  `json:"state"`
	Credits       int64   `json:"credits"`
	RetrievalLink *string `json:"retrieval_link,omitempty"`
	EmailState    *string `json:"email_state,omitempty"`
	Note          *string `json:"note,omitempty"`
}

type RedeemRequest struct {
	RetrievalID string `json:"retrieval_id"`
	Secret      string `json:"secret"`
}

type RedeemResponse struct {
	APIToken     string `json:"api_token"`
	WalletID     string `json:"wallet_id"`
	CredentialID string `json:"credential_id"`
}

type Tool struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Credits     int64         `json:"credits"`
	Category    *string       `json:"category,omitempty"`
	Tags        []string      `json:"tags,omitempty"`
	Input       ToolInput     `json:"input"`
	Output      ToolOutput    `json:"output"`
	Retention   ToolRetention `json:"retention"`
}

type ToolInput struct {
	Files  ToolInputFiles `json:"files"`
	Params map[string]any `json:"params"`
	Text   *ToolTextCap   `json:"text,omitempty"`
}

type ToolInputFiles struct {
	Min          int64    `json:"min"`
	Max          int64    `json:"max"`
	MaxBytes     int64    `json:"max_bytes"`
	ContentTypes []string `json:"content_types"`
}

type ToolJobMultipartBody struct {
	Files          []string `json:"files"`
	Params         *string  `json:"params,omitempty"`
	IdempotencyKey *string  `json:"idempotency_key,omitempty"`
}

type ToolList struct {
	Tools []Tool `json:"tools"`
}

type ToolOutput struct {
	Files ToolOutputFiles `json:"files"`
}

type ToolOutputFiles struct {
	Max int64 `json:"max"`
}

type ToolParams map[string]any

type ToolRetention struct {
	ResultMinutes  int64  `json:"result_minutes"`
	UploadDeleteAt string `json:"upload_delete_at"`
}

type ToolTextCap struct {
	MaxBytes int64 `json:"max_bytes"`
}

type WalletBalance struct {
	WalletID           string                         `json:"wallet_id"`
	AvailableCredits   int64                          `json:"available_credits"`
	ReservedCredits    int64                          `json:"reserved_credits"`
	NextExpiration     *WalletBalanceNextExpiration   `json:"next_expiration,omitempty"`
	Expirations        []WalletBalanceExpirationsItem `json:"expirations,omitempty"`
	ExpiringNowCredits *int64                         `json:"expiring_now_credits,omitempty"`
}

type WalletBalanceExpirationsItem struct {
	ExpiresAtMS *int64 `json:"expires_at_ms,omitempty"`
	Credits     int64  `json:"credits"`
}

type WalletBalanceNextExpiration struct {
	ExpiresAtMS int64 `json:"expires_at_ms"`
	Credits     int64 `json:"credits"`
}

type WalletTransactions struct {
	WalletID     string                               `json:"wallet_id"`
	Transactions []WalletTransactionsTransactionsItem `json:"transactions"`
}

type WalletTransactionsTransactionsItem struct {
	TsMS           int64   `json:"ts_ms"`
	Kind           string  `json:"kind"`
	DeltaAvailable int64   `json:"delta_available"`
	DeltaReserved  int64   `json:"delta_reserved"`
	JobID          *string `json:"job_id,omitempty"`
	Note           *string `json:"note,omitempty"`
}

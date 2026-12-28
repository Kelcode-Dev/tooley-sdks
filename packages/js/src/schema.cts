// Generated from contracts/openapi.json. Do not edit.
// API 1.4.0
export type ToolParams = Record<string, unknown>;
export type ToolInput = { "files": { "min": number; "max": number; "max_bytes": number; "content_types": Array<string>; }; "params": Record<string, unknown>; "text"?: ToolTextCap; };
export type ToolTextCap = { "max_bytes": number; };
export type ToolJobMultipartBody = { "files": Array<string>; "params"?: string; "idempotency_key"?: string; };
export type Tool = { "id": string; "title": string; "description": string; "credits": 2 | 5 | 8; "category"?: string; "tags"?: Array<string>; "input": ToolInput; "output": { "files": { "max": number; }; }; "retention": { "result_minutes": number; "upload_delete_at": "immediate" | "on_result"; }; };
export type ToolList = { "tools": Array<Tool>; };
export type JobSubmission = { "job_id": string; "state": "validated" | "queued" | "running" | "result" | "failed" | "cancelled"; "price_credits": number; "poll_url": string; "deduplicated": boolean; "credits_reserved"?: number; };
export type Job = { "id": string; "tool": string; "state": "validated" | "queued" | "running" | "result" | "failed" | "cancelled"; "created_ms": number; "price_credits"?: number; "tariff"?: { "tool_id": string; "credits": number; "source": string; }; "started_ms"?: number; "duration_ms"?: number; "processor": { "name": string; "version": string; }; "error": { "code": string; "message": string; "retryable": boolean; } | null; "result"?: { "outputs"?: Array<{ "index": number; "name"?: string | null; "content_type"?: string | null; "bytes"?: number; "fid"?: string | null; }>; "metadata"?: Record<string, unknown>; }; };
export type OutputIndex = { "job_id": string; "outputs": Array<{ "index": number; "name"?: string | null; "content_type"?: string | null; "bytes"?: number; "url": string; }>; };
export type WalletBalance = { "wallet_id": string; "available_credits": number; "reserved_credits": number; "next_expiration"?: { "expires_at_ms": number; "credits": number; } | null; "expirations"?: Array<{ "expires_at_ms"?: number | null; "credits": number; }>; "expiring_now_credits"?: number; };
export type WalletTransactions = { "wallet_id": string; "transactions": Array<{ "ts_ms": number; "kind": string; "delta_available": number; "delta_reserved": number; "job_id"?: string | null; "note"?: string | null; }>; };
export type CreditPack = { "id": string; "display_name": string; "credits": number; "price_minor": number; "currency": string; "display_note"?: string; };
export type CreditPackList = { "gateway": string; "packages": Array<CreditPack>; };
export type CheckoutRequest = { "email": string; "email_confirmation": string; "ack": string; };
export type CheckoutCreated = { "purchase_id": string; "checkout_url": string; "credits": number; };
export type Purchase = { "purchase_id": string; "state": "created" | "paid" | "fulfilled" | "failed" | "refunded"; "credits": number; "retrieval_link"?: string; "email_state"?: "sent" | "failed" | "unknown"; "note"?: string; };
export type RedeemRequest = { "retrieval_id": string; "secret": string; };
export type RedeemResponse = { "api_token": string; "wallet_id": string; "credential_id": string; };
export type DeviceAuthorisationStartRequest = { "label"?: string; };
export type DeviceAuthorisationStarted = { "grant_id": string; "device_secret": string; "user_code": string; "verification_url": string; "expires_at_ms": number; "interval_s": number; };
export type DeviceAuthorisationClaim = DeviceAuthorisationClaimState | DeviceAuthorisationClaimApproved;
export type DeviceAuthorisationClaimState = { "status": "pending" | "consumed" | "denied" | "expired" | "invalidated" | "unknown"; "interval_s"?: number; };
export type DeviceAuthorisationClaimApproved = { "status": "approved"; "credential_id": string; "device_token": string; "wallet_id": string; "scopes": Array<string>; "label": string; "expires_at_ms": number; "created_at_ms": number; };
export type DeviceCredentialStatus = { "credential_id": string; "wallet_id": string; "scopes": Array<string>; "label": string; "created_at_ms": number; "expires_at_ms": number; "state": "active" | "revoked" | "expired"; "revoked_reason": string; "last_used_ms"?: number; };
export type DeviceCredentialRevoke = { "revoked": boolean; "credential_id": string; };
export type ApiErrorBody = { "code": string; "message": string; };

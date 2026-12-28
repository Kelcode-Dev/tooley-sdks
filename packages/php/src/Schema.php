<?php
declare(strict_types=1);
namespace Kelcode\Tooley;

/**
 * Generated from contracts/openapi.json. Do not edit.
 * @phpstan-type ToolParams array<string, mixed>
 * @phpstan-type ToolInput array{files: array{min: int, max: int, max_bytes: int, content_types: list<string>}, params: array<string, mixed>, text?: ToolTextCap}
 * @phpstan-type ToolTextCap array{max_bytes: int}
 * @phpstan-type ToolJobMultipartBody array{files: list<string>, params?: string, idempotency_key?: string}
 * @phpstan-type Tool array{id: string, title: string, description: string, credits: 2|5|8, category?: string, tags?: list<string>, input: ToolInput, output: array{files: array{max: int}}, retention: array{result_minutes: int, upload_delete_at: 'immediate'|'on_result'}}
 * @phpstan-type ToolList array{tools: list<Tool>}
 * @phpstan-type JobSubmission array{job_id: string, state: 'validated'|'queued'|'running'|'result'|'failed'|'cancelled', price_credits: int, poll_url: string, deduplicated: bool, credits_reserved?: int}
 * @phpstan-type Job array{id: string, tool: string, state: 'validated'|'queued'|'running'|'result'|'failed'|'cancelled', created_ms: int, price_credits?: int, tariff?: array{tool_id: string, credits: int, source: string}, started_ms?: int, duration_ms?: int, processor: array{name: string, version: string}, error: array{code: string, message: string, retryable: bool}|null, result?: array{outputs?: list<array{index: int, name?: string|null, content_type?: string|null, bytes?: int, fid?: string|null}>, metadata?: array<string, mixed>}}
 * @phpstan-type OutputIndex array{job_id: string, outputs: list<array{index: int, name?: string|null, content_type?: string|null, bytes?: int, url: string}>}
 * @phpstan-type WalletBalance array{wallet_id: string, available_credits: int, reserved_credits: int, next_expiration?: array{expires_at_ms: int, credits: int}|null, expirations?: list<array{expires_at_ms?: int|null, credits: int}>, expiring_now_credits?: int}
 * @phpstan-type WalletTransactions array{wallet_id: string, transactions: list<array{ts_ms: int, kind: string, delta_available: int, delta_reserved: int, job_id?: string|null, note?: string|null}>}
 * @phpstan-type CreditPack array{id: string, display_name: string, credits: int, price_minor: int, currency: string, display_note?: string}
 * @phpstan-type CreditPackList array{gateway: string, packages: list<CreditPack>}
 * @phpstan-type CheckoutRequest array{email: string, email_confirmation: string, ack: string}
 * @phpstan-type CheckoutCreated array{purchase_id: string, checkout_url: string, credits: int}
 * @phpstan-type Purchase array{purchase_id: string, state: 'created'|'paid'|'fulfilled'|'failed'|'refunded', credits: int, retrieval_link?: string, email_state?: 'sent'|'failed'|'unknown', note?: string}
 * @phpstan-type RedeemRequest array{retrieval_id: string, secret: string}
 * @phpstan-type RedeemResponse array{api_token: string, wallet_id: string, credential_id: string}
 * @phpstan-type DeviceAuthorisationStartRequest array{label?: string}
 * @phpstan-type DeviceAuthorisationStarted array{grant_id: string, device_secret: string, user_code: string, verification_url: string, expires_at_ms: int, interval_s: int}
 * @phpstan-type DeviceAuthorisationClaim DeviceAuthorisationClaimState|DeviceAuthorisationClaimApproved
 * @phpstan-type DeviceAuthorisationClaimState array{status: 'pending'|'consumed'|'denied'|'expired'|'invalidated'|'unknown', interval_s?: int}
 * @phpstan-type DeviceAuthorisationClaimApproved array{status: 'approved', credential_id: string, device_token: string, wallet_id: string, scopes: list<string>, label: string, expires_at_ms: int, created_at_ms: int}
 * @phpstan-type DeviceCredentialStatus array{credential_id: string, wallet_id: string, scopes: list<string>, label: string, created_at_ms: int, expires_at_ms: int, state: 'active'|'revoked'|'expired', revoked_reason: string, last_used_ms?: int}
 * @phpstan-type DeviceCredentialRevoke array{revoked: bool, credential_id: string}
 * @phpstan-type Error array{code: string, message: string}
 */
final class Schema
{
  public const API_CONTRACT_VERSION = '1.4.0';
}

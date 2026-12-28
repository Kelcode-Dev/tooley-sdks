# Generated from contracts/openapi.json. Do not edit.
from typing import Any, Literal, NotRequired, TypedDict

API_CONTRACT_VERSION = '1.4.0'

ToolParams = dict[str, Any]


class ToolInput_Files(TypedDict):
    min: int
    max: int
    max_bytes: int
    content_types: list[str]


class ToolTextCap(TypedDict):
    max_bytes: int


class ToolInput(TypedDict):
    files: ToolInput_Files
    params: dict[str, Any]
    text: NotRequired[ToolTextCap]


class ToolJobMultipartBody(TypedDict):
    files: list[str]
    params: NotRequired[str]
    idempotency_key: NotRequired[str]


class Tool_Output_Files(TypedDict):
    max: int


class Tool_Output(TypedDict):
    files: Tool_Output_Files


class Tool_Retention(TypedDict):
    result_minutes: int
    upload_delete_at: Literal['immediate', 'on_result']


class Tool(TypedDict):
    id: str
    title: str
    description: str
    credits: Literal[2, 5, 8]
    category: NotRequired[str]
    tags: NotRequired[list[str]]
    input: ToolInput
    output: Tool_Output
    retention: Tool_Retention


class ToolList(TypedDict):
    tools: list[Tool]


class JobSubmission(TypedDict):
    job_id: str
    state: Literal['validated', 'queued', 'running', 'result', 'failed', 'cancelled']
    price_credits: int
    poll_url: str
    deduplicated: bool
    credits_reserved: NotRequired[int]


class Job_Tariff(TypedDict):
    tool_id: str
    credits: int
    source: str


class Job_Processor(TypedDict):
    name: str
    version: str


class Job_Error(TypedDict):
    code: str
    message: str
    retryable: bool


class Job_Result_OutputsItem(TypedDict):
    index: int
    name: NotRequired[str | None]
    content_type: NotRequired[str | None]
    bytes: NotRequired[int]
    fid: NotRequired[str | None]


class Job_Result(TypedDict):
    outputs: NotRequired[list[Job_Result_OutputsItem]]
    metadata: NotRequired[dict[str, Any]]


class Job(TypedDict):
    id: str
    tool: str
    state: Literal['validated', 'queued', 'running', 'result', 'failed', 'cancelled']
    created_ms: int
    price_credits: NotRequired[int]
    tariff: NotRequired[Job_Tariff]
    started_ms: NotRequired[int]
    duration_ms: NotRequired[int]
    processor: Job_Processor
    error: Job_Error | None
    result: NotRequired[Job_Result]


class OutputIndex_OutputsItem(TypedDict):
    index: int
    name: NotRequired[str | None]
    content_type: NotRequired[str | None]
    bytes: NotRequired[int]
    url: str


class OutputIndex(TypedDict):
    job_id: str
    outputs: list[OutputIndex_OutputsItem]


class WalletBalance_NextExpiration(TypedDict):
    expires_at_ms: int
    credits: int


class WalletBalance_ExpirationsItem(TypedDict):
    expires_at_ms: NotRequired[int | None]
    credits: int


class WalletBalance(TypedDict):
    wallet_id: str
    available_credits: int
    reserved_credits: int
    next_expiration: NotRequired[WalletBalance_NextExpiration | None]
    expirations: NotRequired[list[WalletBalance_ExpirationsItem]]
    expiring_now_credits: NotRequired[int]


class WalletTransactions_TransactionsItem(TypedDict):
    ts_ms: int
    kind: str
    delta_available: int
    delta_reserved: int
    job_id: NotRequired[str | None]
    note: NotRequired[str | None]


class WalletTransactions(TypedDict):
    wallet_id: str
    transactions: list[WalletTransactions_TransactionsItem]


class CreditPack(TypedDict):
    id: str
    display_name: str
    credits: int
    price_minor: int
    currency: str
    display_note: NotRequired[str]


class CreditPackList(TypedDict):
    gateway: str
    packages: list[CreditPack]


class CheckoutRequest(TypedDict):
    email: str
    email_confirmation: str
    ack: str


class CheckoutCreated(TypedDict):
    purchase_id: str
    checkout_url: str
    credits: int


class Purchase(TypedDict):
    purchase_id: str
    state: Literal['created', 'paid', 'fulfilled', 'failed', 'refunded']
    credits: int
    retrieval_link: NotRequired[str]
    email_state: NotRequired[Literal['sent', 'failed', 'unknown']]
    note: NotRequired[str]


class RedeemRequest(TypedDict):
    retrieval_id: str
    secret: str


class RedeemResponse(TypedDict):
    api_token: str
    wallet_id: str
    credential_id: str


class DeviceAuthorisationStartRequest(TypedDict):
    label: NotRequired[str]


class DeviceAuthorisationStarted(TypedDict):
    grant_id: str
    device_secret: str
    user_code: str
    verification_url: str
    expires_at_ms: int
    interval_s: int


class DeviceAuthorisationClaimState(TypedDict):
    status: Literal['pending', 'consumed', 'denied', 'expired', 'invalidated', 'unknown']
    interval_s: NotRequired[int]


class DeviceAuthorisationClaimApproved(TypedDict):
    status: Literal['approved']
    credential_id: str
    device_token: str
    wallet_id: str
    scopes: list[str]
    label: str
    expires_at_ms: int
    created_at_ms: int


DeviceAuthorisationClaim = DeviceAuthorisationClaimState | DeviceAuthorisationClaimApproved


class DeviceCredentialStatus(TypedDict):
    credential_id: str
    wallet_id: str
    scopes: list[str]
    label: str
    created_at_ms: int
    expires_at_ms: int
    state: Literal['active', 'revoked', 'expired']
    revoked_reason: str
    last_used_ms: NotRequired[int]


class DeviceCredentialRevoke(TypedDict):
    revoked: bool
    credential_id: str


class Error(TypedDict):
    code: str
    message: str

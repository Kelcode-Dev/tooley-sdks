"""HTTP transport and lifecycle helpers for the commercial API."""
from __future__ import annotations

import asyncio
from contextlib import asynccontextmanager, contextmanager
from dataclasses import dataclass, field
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime
import json
import math
import re
import time
from typing import Any, AsyncIterator, BinaryIO, Iterator, Sequence, cast
from urllib.parse import quote, urlsplit
from uuid import uuid4

import httpx

from . import _schema as schema

DEFAULT_API_ORIGIN = "https://api.tooley.work"
_ACTIVE = frozenset(("validated", "queued", "running"))
_TERMINAL = frozenset(("result", "failed", "cancelled"))
_CODE = re.compile(r"[A-Z][A-Z0-9_]{0,79}\Z")


class TooleyError(Exception):
    job_id: str | None = None
    idempotency_key: str | None = None


class TooleyApiError(TooleyError):
    def __init__(self, status: int, code: str, message: str,
                 retry_after: float | None = None):
        super().__init__(message)
        self.status = status
        self.code = code
        self.retry_after = retry_after


class TooleyTransportError(TooleyError):
    pass


class TooleyTimeoutError(TooleyError):
    pass


class TooleyProtocolError(TooleyError):
    pass


@dataclass(frozen=True)
class Upload:
    filename: str
    data: bytes | BinaryIO = field(repr=False)
    content_type: str | None = None


def _positive(value: float, name: str) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)) or not math.isfinite(value) or value <= 0:
        raise ValueError(f"{name} must be a positive finite number")
    return float(value)


def _segment(value: str) -> str:
    if not isinstance(value, str) or not value or value in (".", ".."):
        raise ValueError("Invalid path identifier")
    return quote(value, safe="")


def _origin(value: str) -> str:
    if not isinstance(value, str) or any(ord(c) <= 32 or ord(c) == 127 for c in value) or "\\" in value or "?" in value or "#" in value:
        raise ValueError("base_url must be an HTTPS origin")
    try:
        url = urlsplit(value)
        if (url.scheme != "https" or not url.hostname or url.username is not None
                or url.password is not None or url.path not in ("", "/")):
            raise ValueError
        parsed = httpx.URL(value)
        if not parsed.host:
            raise ValueError
        return str(parsed.copy_with(path="")).rstrip("/")
    except (ValueError, httpx.InvalidURL):
        raise ValueError("base_url must be an HTTPS origin") from None


def _retry_after(value: str | None) -> float | None:
    if not value:
        return None
    try:
        if re.fullmatch(r"[0-9]{1,12}", value):
            return float(value)
        date = parsedate_to_datetime(value)
        if date.tzinfo is None:
            date = date.replace(tzinfo=timezone.utc)
        return max(0.0, (date - datetime.now(timezone.utc)).total_seconds())
    except (ValueError, TypeError, OverflowError):
        return None


def _transport_error(exc: Exception) -> TooleyError:
    if isinstance(exc, httpx.TimeoutException):
        return TooleyTimeoutError("Tooley API request timed out")
    return TooleyTransportError("Could not complete Tooley API request")


def _decode(response: httpx.Response, secrets: tuple[str, ...]) -> dict[str, Any]:
    if not response.is_success:
        code = response.headers.get("X-Error-Code")
        try:
            body = response.json()
        except (ValueError, UnicodeError):
            body = None
        if not isinstance(body, dict):
            body = {}
        if code is None:
            code = body.get("code")
        if not isinstance(code, str) or not _CODE.fullmatch(code) or any(s in code for s in secrets):
            code = "HTTP_ERROR"
        message = body.get("message")
        if (not isinstance(message, str) or body.get("code") != code
                or code == "HTTP_ERROR" or len(message) > 2048
                or any(s in message for s in secrets)):
            message = f"Tooley API returned HTTP {response.status_code}"
        raise TooleyApiError(response.status_code, code, message,
                             _retry_after(response.headers.get("Retry-After")))
    try:
        body = response.json()
    except (ValueError, UnicodeError):
        raise TooleyProtocolError("Could not read Tooley JSON response") from None
    if not isinstance(body, dict):
        raise TooleyProtocolError("Expected a Tooley JSON object")
    return body


@dataclass(frozen=True)
class Download:
    _response: httpx.Response = field(repr=False)

    @property
    def content_type(self) -> str | None:
        return self._response.headers.get("Content-Type")

    @property
    def content_disposition(self) -> str | None:
        return self._response.headers.get("Content-Disposition")

    @property
    def content_length(self) -> int | None:
        value = self._response.headers.get("Content-Length", "")
        return int(value) if re.fullmatch(r"[0-9]{1,18}", value) else None

    def iter_bytes(self, chunk_size: int = 65536) -> Iterator[bytes]:
        try:
            yield from self._response.iter_bytes(chunk_size)
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None

    async def aiter_bytes(self, chunk_size: int = 65536) -> AsyncIterator[bytes]:
        try:
            async for chunk in self._response.aiter_bytes(chunk_size):
                yield chunk
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None


class _Base:
    def __init__(self, api_token: str | None, base_url: str, timeout: float):
        self._base_url = _origin(base_url)
        if api_token is not None and (not isinstance(api_token, str) or not re.fullmatch(r"[!-~]+", api_token)):
            raise ValueError("Invalid API token")
        self._api_token = api_token
        self._timeout = _positive(timeout, "timeout")

    @property
    def base_url(self) -> str:
        return self._base_url

    def _headers(self, auth: bool, headers: dict[str, str] | None = None) -> dict[str, str]:
        result = {"Accept": "application/json", "Cache-Control": "no-store", **(headers or {})}
        if auth:
            if not self._api_token:
                raise TooleyError("An API token is required")
            result["Authorization"] = f"Bearer {self._api_token}"
        return result

    def _secrets(self, extra: tuple[str, ...] = ()) -> tuple[str, ...]:
        return tuple(s for s in (self._api_token, *extra) if s)

    @staticmethod
    def _submission(params: schema.ToolParams | None, files: Sequence[Upload] | None,
                    idempotency_key: str | None) -> tuple[str, dict[str, Any]]:
        key = str(uuid4()) if idempotency_key is None else idempotency_key
        if not isinstance(key, str) or not re.fullmatch(r"[!-~]{1,200}", key):
            raise ValueError("Invalid idempotency key")
        params = {} if params is None else params
        if not isinstance(params, dict):
            raise TypeError("params must be a dict")
        # Validate serialization before issuing a chargeable request.
        payload = json.dumps(params, allow_nan=False, ensure_ascii=True, separators=(",", ":"))
        options: dict[str, Any] = {"headers": {"Idempotency-Key": key}}
        if files:
            options["files"] = [("files", (f.filename, f.data, f.content_type or "application/octet-stream")) for f in files]
            options["data"] = {"params": payload}
        else:
            options["content"] = payload.encode("ascii")
            options["headers"]["Content-Type"] = "application/json"
        return key, options

    @staticmethod
    def _submission_response(body: dict[str, Any]) -> schema.JobSubmission:
        if not isinstance(body.get("job_id"), str) or not body["job_id"]:
            raise TooleyProtocolError("Missing job identifier in submission response")
        return cast(schema.JobSubmission, body)

    @staticmethod
    def _transactions_path(limit: int | None) -> str:
        if limit is not None and (type(limit) is not int or not 1 <= limit <= 200):
            raise ValueError("limit must be between 1 and 200")
        return "/v1/wallet/transactions" + (f"?limit={limit}" if limit is not None else "")

    @staticmethod
    def _output_path(job_id: str, index: int) -> str:
        if type(index) is not int or index < 0:
            raise ValueError("Output index must be a non-negative integer")
        return f"/v1/jobs/{_segment(job_id)}/outputs/{index}"

    @staticmethod
    def _terminal(job: schema.Job, job_id: str) -> bool:
        state = job.get("state")
        if job.get("id") != job_id or not isinstance(state, str) or state not in _ACTIVE | _TERMINAL:
            raise TooleyProtocolError("Unexpected job identifier or state")
        return state in _TERMINAL


class TooleyClient(_Base):
    """Synchronous client. Use a context manager or call close()."""

    def __init__(self, *, api_token: str | None = None, base_url: str = DEFAULT_API_ORIGIN,
                 timeout: float = 60, transport: httpx.BaseTransport | None = None):
        super().__init__(api_token, base_url, timeout)
        self._http = httpx.Client(timeout=self._timeout, follow_redirects=False,
                                  trust_env=False, transport=transport)

    def __enter__(self) -> TooleyClient:
        return self

    def __exit__(self, *args: object) -> None:
        self.close()

    def close(self) -> None:
        self._http.close()

    def _json(self, path: str, method: str = "GET", auth: bool = False,
              *, timeout: float | None = None, secrets: tuple[str, ...] = (), **kwargs: Any) -> dict[str, Any]:
        headers = self._headers(auth, kwargs.pop("headers", None))
        try:
            response = self._http.request(method, self.base_url + path, headers=headers,
                                          timeout=timeout if timeout is not None else self._timeout, **kwargs)
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None
        return _decode(response, self._secrets(secrets))

    def submit_job(self, slug: str, *, params: schema.ToolParams | None = None,
                   files: Sequence[Upload] | None = None, idempotency_key: str | None = None) -> schema.JobSubmission:
        key, options = self._submission(params, files, idempotency_key)
        try:
            return self._submission_response(self._json(f"/v1/tools/{_segment(slug)}/jobs", "POST", True, **options))
        except TooleyError as exc:
            exc.idempotency_key = key
            raise

    def wait_for_job(self, job_id: str, *, interval: float = 1, timeout: float = 300) -> schema.Job:
        interval = _positive(interval, "interval")
        deadline = time.monotonic() + _positive(timeout, "timeout")
        try:
            while True:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise TooleyTimeoutError("Polling timed out; the job may still be running")
                delay = interval
                try:
                    job = cast(schema.Job, self._json(f"/v1/jobs/{_segment(job_id)}", auth=True,
                                                       timeout=min(remaining, self._timeout)))
                    if time.monotonic() >= deadline:
                        raise TooleyTimeoutError("Polling timed out; the job may still be running")
                    if self._terminal(job, job_id):
                        return job
                except TooleyApiError as exc:
                    if exc.status != 429:
                        raise
                    delay = max(interval, exc.retry_after or 0)
                if delay >= deadline - time.monotonic():
                    raise TooleyTimeoutError("Polling deadline reached before the next permitted attempt")
                time.sleep(delay)
        except TooleyError as exc:
            exc.job_id = job_id
            raise

    def run(self, slug: str, *, params: schema.ToolParams | None = None,
            files: Sequence[Upload] | None = None, idempotency_key: str | None = None,
            interval: float = 1, timeout: float = 300) -> schema.Job:
        _positive(interval, "interval")
        _positive(timeout, "timeout")
        submission = self.submit_job(slug, params=params, files=files, idempotency_key=idempotency_key)
        return self.wait_for_job(submission["job_id"], interval=interval, timeout=timeout)

    @contextmanager
    def download_output(self, job_id: str, index: int) -> Iterator[Download]:
        path = self._output_path(job_id, index)
        try:
            with self._http.stream("GET", self.base_url + path, headers=self._headers(True, {"Accept": "*/*"})) as response:
                if not response.is_success:
                    response.read()
                    _decode(response, self._secrets())
                yield Download(response)
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None

    def list_tools(self) -> schema.ToolList:
        return cast(schema.ToolList, self._json("/v1/tools"))

    def get_tool(self, slug: str) -> schema.Tool:
        return cast(schema.Tool, self._json(f"/v1/tools/{_segment(slug)}"))

    def get_job(self, job_id: str) -> schema.Job:
        return cast(schema.Job, self._json(f"/v1/jobs/{_segment(job_id)}", auth=True))

    def cancel_job(self, job_id: str) -> schema.Job:
        return cast(schema.Job, self._json(f"/v1/jobs/{_segment(job_id)}/cancel", "POST", True))

    def list_outputs(self, job_id: str) -> schema.OutputIndex:
        return cast(schema.OutputIndex, self._json(f"/v1/jobs/{_segment(job_id)}/outputs", auth=True))

    def get_balance(self) -> schema.WalletBalance:
        return cast(schema.WalletBalance, self._json("/v1/wallet/balance", auth=True))

    def list_transactions(self, limit: int | None = None) -> schema.WalletTransactions:
        return cast(schema.WalletTransactions, self._json(self._transactions_path(limit), auth=True))

    def list_credit_packs(self) -> schema.CreditPackList:
        return cast(schema.CreditPackList, self._json("/v1/credit-packs"))

    def start_checkout(self, pack_id: str, request: schema.CheckoutRequest) -> schema.CheckoutCreated:
        return cast(schema.CheckoutCreated, self._json(f"/v1/credit-packs/{_segment(pack_id)}/checkout", "POST", json=request, secrets=(request["email"], request["email_confirmation"])))

    def get_purchase(self, purchase_id: str) -> schema.Purchase:
        return cast(schema.Purchase, self._json(f"/v1/purchases/{_segment(purchase_id)}"))

    def redeem_retrieval(self, request: schema.RedeemRequest) -> schema.RedeemResponse:
        return cast(schema.RedeemResponse, self._json("/v1/retrieval/redeem", "POST", json=request, secrets=(request["secret"],)))


class AsyncTooleyClient(_Base):
    """Async client. Use async with or await aclose()."""

    def __init__(self, *, api_token: str | None = None, base_url: str = DEFAULT_API_ORIGIN,
                 timeout: float = 60, transport: httpx.AsyncBaseTransport | None = None):
        super().__init__(api_token, base_url, timeout)
        self._http = httpx.AsyncClient(timeout=self._timeout, follow_redirects=False,
                                       trust_env=False, transport=transport)

    async def __aenter__(self) -> AsyncTooleyClient:
        return self

    async def __aexit__(self, *args: object) -> None:
        await self.aclose()

    async def aclose(self) -> None:
        await self._http.aclose()

    async def _json(self, path: str, method: str = "GET", auth: bool = False,
                    *, timeout: float | None = None, secrets: tuple[str, ...] = (), **kwargs: Any) -> dict[str, Any]:
        headers = self._headers(auth, kwargs.pop("headers", None))
        try:
            response = await self._http.request(method, self.base_url + path, headers=headers,
                                                timeout=timeout if timeout is not None else self._timeout, **kwargs)
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None
        return _decode(response, self._secrets(secrets))

    async def submit_job(self, slug: str, *, params: schema.ToolParams | None = None,
                         files: Sequence[Upload] | None = None, idempotency_key: str | None = None) -> schema.JobSubmission:
        key, options = self._submission(params, files, idempotency_key)
        try:
            return self._submission_response(await self._json(f"/v1/tools/{_segment(slug)}/jobs", "POST", True, **options))
        except (TooleyError, asyncio.CancelledError) as exc:
            exc.idempotency_key = key
            raise

    async def wait_for_job(self, job_id: str, *, interval: float = 1, timeout: float = 300) -> schema.Job:
        interval = _positive(interval, "interval")
        timeout = _positive(timeout, "timeout")
        deadline = time.monotonic() + timeout
        try:
            async with asyncio.timeout(timeout):
                while True:
                    remaining = deadline - time.monotonic()
                    if remaining <= 0:
                        raise TooleyTimeoutError("Polling timed out; the job may still be running")
                    delay = interval
                    try:
                        job = cast(schema.Job, await self._json(f"/v1/jobs/{_segment(job_id)}", auth=True,
                                                                 timeout=min(remaining, self._timeout)))
                        if time.monotonic() >= deadline:
                            raise TooleyTimeoutError("Polling timed out; the job may still be running")
                        if self._terminal(job, job_id):
                            return job
                    except TooleyApiError as exc:
                        if exc.status != 429:
                            raise
                        delay = max(interval, exc.retry_after or 0)
                    if delay >= deadline - time.monotonic():
                        raise TooleyTimeoutError("Polling deadline reached before the next permitted attempt")
                    await asyncio.sleep(delay)
        except TimeoutError:
            error = TooleyTimeoutError("Polling timed out; the job may still be running")
            error.job_id = job_id
            raise error from None
        except (TooleyError, asyncio.CancelledError) as exc:
            exc.job_id = job_id
            raise

    async def run(self, slug: str, *, params: schema.ToolParams | None = None,
                  files: Sequence[Upload] | None = None, idempotency_key: str | None = None,
                  interval: float = 1, timeout: float = 300) -> schema.Job:
        _positive(interval, "interval")
        _positive(timeout, "timeout")
        submission = await self.submit_job(slug, params=params, files=files, idempotency_key=idempotency_key)
        return await self.wait_for_job(submission["job_id"], interval=interval, timeout=timeout)

    @asynccontextmanager
    async def download_output(self, job_id: str, index: int) -> AsyncIterator[Download]:
        path = self._output_path(job_id, index)
        try:
            async with self._http.stream("GET", self.base_url + path, headers=self._headers(True, {"Accept": "*/*"})) as response:
                if not response.is_success:
                    await response.aread()
                    _decode(response, self._secrets())
                yield Download(response)
        except httpx.HTTPError as exc:
            raise _transport_error(exc) from None

    async def list_tools(self) -> schema.ToolList:
        return cast(schema.ToolList, await self._json("/v1/tools"))

    async def get_tool(self, slug: str) -> schema.Tool:
        return cast(schema.Tool, await self._json(f"/v1/tools/{_segment(slug)}"))

    async def get_job(self, job_id: str) -> schema.Job:
        return cast(schema.Job, await self._json(f"/v1/jobs/{_segment(job_id)}", auth=True))

    async def cancel_job(self, job_id: str) -> schema.Job:
        return cast(schema.Job, await self._json(f"/v1/jobs/{_segment(job_id)}/cancel", "POST", True))

    async def list_outputs(self, job_id: str) -> schema.OutputIndex:
        return cast(schema.OutputIndex, await self._json(f"/v1/jobs/{_segment(job_id)}/outputs", auth=True))

    async def get_balance(self) -> schema.WalletBalance:
        return cast(schema.WalletBalance, await self._json("/v1/wallet/balance", auth=True))

    async def list_transactions(self, limit: int | None = None) -> schema.WalletTransactions:
        return cast(schema.WalletTransactions, await self._json(self._transactions_path(limit), auth=True))

    async def list_credit_packs(self) -> schema.CreditPackList:
        return cast(schema.CreditPackList, await self._json("/v1/credit-packs"))

    async def start_checkout(self, pack_id: str, request: schema.CheckoutRequest) -> schema.CheckoutCreated:
        return cast(schema.CheckoutCreated, await self._json(f"/v1/credit-packs/{_segment(pack_id)}/checkout", "POST", json=request, secrets=(request["email"], request["email_confirmation"])))

    async def get_purchase(self, purchase_id: str) -> schema.Purchase:
        return cast(schema.Purchase, await self._json(f"/v1/purchases/{_segment(purchase_id)}"))

    async def redeem_retrieval(self, request: schema.RedeemRequest) -> schema.RedeemResponse:
        return cast(schema.RedeemResponse, await self._json("/v1/retrieval/redeem", "POST", json=request, secrets=(request["secret"],)))

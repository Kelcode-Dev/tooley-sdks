# Tooley Python SDK

Official Python SDK for Tooley's commercial API, Python 3.11 and later. The client uses HTTPX for synchronous and asynchronous HTTPS requests; typed response dictionaries are generated from the shared OpenAPI contract, not a hardcoded tool catalogue.

Install from PyPI:

```sh
pip install kelcode-tooley
```

```python
from tooley import TooleyClient

with TooleyClient() as client:
    tools = client.list_tools()["tools"]
```

Pass `api_token` explicitly from secret management for wallet and job operations. `base_url` defaults to `https://api.tooley.work` and must be a trusted HTTPS origin. TLS verification is enabled, redirects and environment proxies are disabled by default. A custom HTTPX transport is trusted and intended for testing. Use `with` or `close()` for synchronous clients and `async with` or `aclose()` for `AsyncTooleyClient`.

## Operations

Both clients expose the same snake_case methods (`await` the asynchronous methods): `list_tools`, `get_tool`, `submit_job`, `get_job`, `cancel_job`, `wait_for_job`, `run`, `list_outputs`, `download_output`, `get_balance`, `list_transactions`, `list_credit_packs`, `start_checkout`, `get_purchase`, `redeem_retrieval`.

Submit parameter-only tools with a flat `params` dictionary. For file tools pass `files=[Upload(filename, data, content_type)]`, where data is bytes or a binary file opened by the caller. HTTPX sends repeated `files` parts and a single JSON `params` field. Keep file handles open during submission; async uploads of file handles use synchronous file reads, so use bytes or manage large file I/O off the event loop where needed.

`run` submits once and waits; `wait_for_job` returns terminal jobs including failed and cancelled outcomes. Inspect `job["state"]` and `job["error"]`. Polling retries only 429, honours Retry-After, and never cancels the remote job on local timeout or task cancellation. HTTPX request timeouts are per network phase/inactivity (seconds); the synchronous polling deadline caps subsequent requests and sleeps but cannot pre-empt a blocking request. Async polling additionally uses an overall asyncio timeout. No automatic chargeable submission or redemption retry occurs. For ambiguous submission errors, persist and reuse the same caller-provided idempotency key (1–200 printable non-space ASCII characters); SDK errors include the submission key and polling errors include the known job ID. A new key can reserve credits again.

Downloads are context managers, not eagerly loaded into memory. Use `with client.download_output(job_id, index) as output:` and iterate `output.iter_bytes()`. For async clients use `async with` and `async for` over `output.aiter_bytes()`. The caller owns any output path and must not trust suggested filenames. The response is closed on context exit. HTTP 410 indicates expired output.

`TooleyApiError` exposes status, code and optional retry_after (seconds). Transport, timeout and malformed JSON errors use fixed safe messages. SDK errors do not print credentials or raw proxy responses; do not log request objects, response data or credential redemption results. Responses have static types, not full runtime schema validation. The server remains authoritative for tool parameters, money and retention. Checkout acknowledgement must be supplied exactly as shown on the website; never invent it or automatically retry credential redemption.

## Development

From `packages/python`, install the package in a virtual environment, run `python scripts/generate_types.py --check`, then `python -m unittest discover -s tests -v`. Build a wheel and source distribution and test an installed wheel before publication. [Production integration](integration/README.md) and publishing are separate release gates.

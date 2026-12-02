"""Opt-in live production checks. Never print secrets, job IDs or raw responses."""
import argparse
import asyncio
import os
import sys
from uuid import uuid4

from tooley import AsyncTooleyClient, TooleyApiError, TooleyClient, Upload

SLUG = "colour-converter"
COLOUR = {"value": "#336699", "from_format": "hex"}


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def balance(client):
    b = client.get_balance()
    require(b["reserved_credits"] == 0, "Outstanding reservation; dedicated wallet required")
    return b


def same_balance(client, before):
    after = client.get_balance()
    assert (before["available_credits"], before["reserved_credits"]) == (after["available_credits"], after["reserved_credits"])


def ledger(client, job_id, price, closure):
    rows = [x for x in client.list_transactions(200)["transactions"] if x.get("job_id") == job_id]
    assert len(rows) == 2
    assert {x["kind"]: (x["delta_available"], x["delta_reserved"]) for x in rows} == {
        "reserve": (-price, price), closure: (0, -price) if closure == "settle" else (price, -price)}


def error(fn, status, code=None):
    try:
        fn()
    except TooleyApiError as exc:
        assert exc.status == status
        if code:
            assert exc.code == code
        return exc.status, exc.code, str(exc)
    raise AssertionError("Expected API refusal")


def submit(client, slug=SLUG, params=COLOUR, files=None):
    key = str(uuid4())
    if os.environ.get("TOOLEY_PRIVATE_TEST_LOGS") == "1":
        print("Submission key:", key)
    s = client.submit_job(slug, params=params, files=files, idempotency_key=key)
    assert s["deduplicated"] is False
    if os.environ.get("TOOLEY_PRIVATE_TEST_LOGS") == "1":
        print("Job ID:", s["job_id"])
    return s, key


def finish(client, s, state):
    j = client.wait_for_job(s["job_id"])
    assert j["state"] == state and j["id"] == s["job_id"]
    ledger(client, j["id"], s["price_credits"], "settle" if state == "result" else "release")
    return j


def smoke(c):
    assert c.list_tools()["tools"]
    assert c.get_tool(SLUG)["id"] == SLUG
    c.list_credit_packs(); c.get_balance(); c.list_transactions(1)
    print("PASS: catalogue, authentication and wallet")


def positive(c):
    before = balance(c)
    colour_price, zip_price = c.get_tool(SLUG)["credits"], c.get_tool("zip-create")["credits"]
    require(before["available_credits"] >= colour_price + zip_price, "Insufficient test budget")
    s, key = submit(c)
    replay = c.submit_job(SLUG, params=COLOUR, idempotency_key=key)
    assert replay["job_id"] == s["job_id"] and replay["deduplicated"] is True
    job = finish(c, s, "result")
    assert job["result"]["metadata"]["hex"] == "#336699"
    print("PASS: flat JSON, idempotency and exact settlement")
    key = str(uuid4())
    if os.environ.get("TOOLEY_PRIVATE_TEST_LOGS") == "1": print("ZIP submission key:", key)
    job = c.run("zip-create", files=[Upload("hello.txt", b"Hello from the Tooley Python SDK!\n", "text/plain")], idempotency_key=key)
    assert job["state"] == "result"
    ledger(c, job["id"], zip_price, "settle")
    outputs = c.list_outputs(job["id"])["outputs"]
    assert len(outputs) == 1
    with c.download_output(job["id"], outputs[0]["index"]) as out:
        data = b"".join(out.iter_bytes())
        assert data[:4] == b"PK\x03\x04"
        if out.content_length is not None: assert len(data) == out.content_length
    assert before["available_credits"] - balance(c)["available_credits"] == colour_price + zip_price
    print("PASS: multipart upload, run, ZIP download and settlement")


def negative(c):
    before = balance(c)
    price = c.get_tool(SLUG)["credits"]
    require(before["available_credits"] >= price * 2, "Insufficient test budget")
    with TooleyClient(api_token="tfk-invalid-test-token", base_url=c.base_url) as invalid:
        error(invalid.get_balance, 401, "J_CREDENTIAL_INVALID")
    error(lambda: c.get_tool("nonexistent-sdk-test-tool"), 404, "J_TOOL_NOT_COMMERCIAL")
    for params, code in (({}, "V_MISSING_PARAM"), ({**COLOUR, "unexpected": True}, "V_UNKNOWN_PARAM"), ({"value": 12345}, "V_INVALID_PARAM")):
        error(lambda: c.submit_job(SLUG, params=params), 422, code)
    same_balance(c, before)
    s, key = submit(c)
    error(lambda: c.submit_job(SLUG, params={**COLOUR, "value": "#FF0000"}, idempotency_key=key), 409, "J_IDEMPOTENCY_CONFLICT")
    finish(c, s, "result")
    middle = balance(c)
    assert before["available_credits"] - middle["available_credits"] == price
    bad = {"value": "not-a-colour", "from_format": "hex"}
    s, key = submit(c, params=bad)
    j = finish(c, s, "failed")
    assert j["error"]["code"] == "E_BAD_COLOUR" and j["error"]["retryable"] is False
    replay = c.submit_job(SLUG, params=bad, idempotency_key=key)
    assert replay["state"] == "failed" and replay["deduplicated"] is True and replay["job_id"] == s["job_id"]
    same_balance(c, middle)
    print("PASS: credentials, validation, idempotency conflict and failed-job release")


def edge(c, secondary, empty):
    owner_before, secondary_before, empty_before = balance(c), balance(secondary), balance(empty)
    price = c.get_tool(SLUG)["credits"]
    require(owner_before["available_credits"] >= price, "Insufficient test budget")
    empty_ledger, secondary_ledger = empty.list_transactions(200), secondary.list_transactions(200)
    error(lambda: empty.submit_job(SLUG, params=COLOUR), 402, "J_WALLET_INSUFFICIENT")
    same_balance(empty, empty_before)
    assert empty.list_transactions(200) == empty_ledger
    s, _ = submit(c)
    j = finish(c, s, "result")
    index = c.list_outputs(j["id"])["outputs"][0]["index"]
    with c.download_output(j["id"], index) as out:
        assert b"".join(out.iter_bytes())
    def download(job_id):
        with secondary.download_output(job_id, index): pass
    missing = uuid4().hex
    for operation in (secondary.get_job, secondary.list_outputs, download, secondary.cancel_job):
        assert error(lambda: operation(j["id"]), 404) == error(lambda: operation(missing), 404)
    same_balance(secondary, secondary_before)
    assert secondary.list_transactions(200) == secondary_ledger
    assert owner_before["available_credits"] - balance(c)["available_credits"] == price
    print("PASS: insufficient credits, funded-wallet isolation and exact accounting")


def cancel(c):
    before = balance(c)
    require(before["available_credits"] >= c.get_tool(SLUG)["credits"], "Insufficient test budget")
    s, key = submit(c)
    try:
        j = c.cancel_job(s["job_id"])
    except TooleyApiError as exc:
        assert (exc.status, exc.code) == (409, "J_NOT_CANCELABLE")
        j = c.wait_for_job(s["job_id"])
        assert j["state"] in ("result", "failed") and j["id"] == s["job_id"]
        settled = j["state"] == "result"
        ledger(c, j["id"], s["price_credits"], "settle" if settled else "release")
        assert before["available_credits"] - balance(c)["available_credits"] == (s["price_credits"] if settled else 0)
        print("PASS: HTTP 409 cancellation conflict and ledger closure (queued cancellation not exercised)")
    else:
        assert j["state"] == "cancelled" and j["id"] == s["job_id"]
        finish(c, s, "cancelled")
        replay = c.submit_job(SLUG, params=COLOUR, idempotency_key=key)
        assert replay["state"] == "cancelled" and replay["deduplicated"] is True and replay["job_id"] == s["job_id"]
        same_balance(c, before)
        print("PASS: queued cancellation and reservation release")


async def async_smoke(origin, token):
    async with AsyncTooleyClient(base_url=origin, api_token=token) as c:
        assert (await c.list_tools())["tools"]
        assert (await c.get_tool(SLUG))["id"] == SLUG
        assert (await c.get_balance())["reserved_credits"] == 0
        await c.list_transactions(1)
    print("PASS: asynchronous catalogue and wallet")


def main():
    require(__debug__, "Do not run integration checks with Python optimisation enabled")
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=["all", "smoke", "positive", "negative", "edge", "cancel", "async-smoke"])
    mode = parser.parse_args().mode
    origin = os.environ["TOOLEY_API_URL"]
    tokens = [os.environ[name] for name in ("TOOLEY_API_TOKEN", "TOOLEY_SECONDARY_API_TOKEN", "TOOLEY_EMPTY_API_TOKEN")]
    require(all(tokens), "All three test tokens are required")
    with TooleyClient(base_url=origin, api_token=tokens[0]) as c, TooleyClient(base_url=origin, api_token=tokens[1]) as secondary, TooleyClient(base_url=origin, api_token=tokens[2]) as empty:
        require(c.base_url != "https://api.tooley.work" or os.environ.get("TOOLEY_ALLOW_PRODUCTION") == "1", "Explicit production opt-in required")
        a, b, e = balance(c), balance(secondary), balance(empty)
        require(len({a["wallet_id"], b["wallet_id"], e["wallet_id"]}) == 3, "Three distinct wallets required")
        require(a["available_credits"] > 0 and b["available_credits"] > 0 and e["available_credits"] == 0, "Two funded wallets and one empty wallet required")
        operations = {"smoke": lambda: smoke(c), "positive": lambda: positive(c), "negative": lambda: negative(c), "edge": lambda: edge(c, secondary, empty), "cancel": lambda: cancel(c), "async-smoke": lambda: asyncio.run(async_smoke(origin, tokens[0]))}
        for name in operations if mode == "all" else (mode,):
            operations[name]()


if __name__ == "__main__":
    try:
        main()
    except TooleyApiError as exc:
        print(f"FAIL: API HTTP {exc.status} {exc.code}", file=sys.stderr)
        sys.exit(1)
    except Exception as exc:
        # No tracebacks, response bodies, token values or assertion data in public logs.
        import traceback
        location = next((f.lineno for f in reversed(traceback.extract_tb(exc.__traceback__)) if f.filename.endswith("test_integration.py")), None)
        print(f"FAIL: integration check at line {location}", file=sys.stderr)
        sys.exit(1)

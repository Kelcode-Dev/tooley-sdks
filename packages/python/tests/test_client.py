import asyncio
import io
import json
import unittest

import httpx
from tooley import (AsyncTooleyClient, TooleyClient, TooleyApiError, TooleyError,
                    TooleyProtocolError, TooleyTimeoutError, TooleyTransportError, Upload)

TOKEN = "tfk-test-only"


def response(data, status=200, headers=None):
    return httpx.Response(status, json=data, headers=headers)


class SyncTests(unittest.TestCase):
    def client(self, handler, **kwargs):
        client = TooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler), **kwargs)
        self.addCleanup(client.close)
        return client

    def test_public_and_authenticated_routes(self):
        calls = []
        c = self.client(lambda req: calls.append(req) or response({}))
        c.list_tools(); c.get_tool("a/b"); c.get_balance(); c.list_transactions(200)
        c.get_job("j"); c.cancel_job("j"); c.list_outputs("j"); c.list_credit_packs()
        c.start_checkout("p", {"email":"a@example.com", "email_confirmation":"a@example.com", "ack":"given"})
        c.get_purchase("p"); c.redeem_retrieval({"retrieval_id":"r", "secret":"test"})
        self.assertEqual([(x.method, x.url.raw_path.decode(), x.headers.get("Authorization")) for x in calls], [
            ("GET", "/v1/tools", None), ("GET", "/v1/tools/a%2Fb", None),
            ("GET", "/v1/wallet/balance", f"Bearer {TOKEN}"),
            ("GET", "/v1/wallet/transactions?limit=200", f"Bearer {TOKEN}"),
            ("GET", "/v1/jobs/j", f"Bearer {TOKEN}"),
            ("POST", "/v1/jobs/j/cancel", f"Bearer {TOKEN}"),
            ("GET", "/v1/jobs/j/outputs", f"Bearer {TOKEN}"),
            ("GET", "/v1/credit-packs", None), ("POST", "/v1/credit-packs/p/checkout", None),
            ("GET", "/v1/purchases/p", None), ("POST", "/v1/retrieval/redeem", None)])
        self.assertEqual(json.loads(calls[-1].content), {"retrieval_id":"r", "secret":"test"})

    def test_flat_and_multipart(self):
        calls = []
        c = self.client(lambda req: calls.append(req) or response({"job_id":"j"}, 202))
        c.submit_job("colour", params={"value":"#123456"}, idempotency_key="k")
        self.assertEqual(json.loads(calls[0].content), {"value":"#123456"})
        self.assertEqual(calls[0].headers["Idempotency-Key"], "k")
        c.submit_job("zip", files=[Upload("a.txt", b"a"), Upload("b.txt", io.BytesIO(b"b"))])
        self.assertEqual(calls[1].content.count(b'name="files"'), 2)
        self.assertEqual(calls[1].content.count(b'name="params"'), 1)

    def test_no_credential_no_network(self):
        with TooleyClient(transport=httpx.MockTransport(lambda r: self.fail("network"))) as c:
            with self.assertRaises(TooleyError): c.get_balance()

    def test_invalid_inputs(self):
        for origin in ("http://example.com", "https://u:p@example.com", "https://example.com/a", "https://example.com?", "https://example.com#", "https://example.com\\x"):
            with self.subTest(origin=origin), self.assertRaises(ValueError): TooleyClient(base_url=origin)
        c = self.client(lambda r: self.fail("network"))
        for slug in (".", "..", ""):
            with self.assertRaises(ValueError): c.get_tool(slug)
        with self.assertRaises(ValueError): c.list_transactions(201)
        with self.assertRaises(ValueError): c.submit_job("x", idempotency_key="bad key")
        with self.assertRaises(ValueError): c.run("x", timeout=0)

    def test_ambiguous_submit_not_retried(self):
        calls = []
        def handler(req):
            calls.append(req)
            raise httpx.ConnectError(TOKEN)
        c = self.client(handler)
        with self.assertRaises(TooleyTransportError) as cm: c.submit_job("x", idempotency_key="k")
        self.assertEqual(cm.exception.idempotency_key, "k")
        self.assertNotIn(TOKEN, str(cm.exception))
        self.assertEqual(len(calls), 1)

    def test_http_errors_and_redirect(self):
        for status in (402, 409, 410):
            c = self.client(lambda r: response({"code":"J_TEST", "message":"safe"}, status))
            with self.assertRaises(TooleyApiError) as cm: c.get_balance()
            self.assertEqual((cm.exception.status, cm.exception.code), (status, "J_TEST"))
        calls = []
        c = self.client(lambda r: calls.append(r) or httpx.Response(307, headers={"Location":"https://other.test"}))
        with self.assertRaises(TooleyApiError): c.get_balance()
        self.assertEqual(len(calls), 1)
        c = self.client(lambda r: httpx.Response(502, text=f"<html>{TOKEN}</html>"))
        with self.assertRaises(TooleyApiError) as cm: c.get_balance()
        self.assertNotIn(TOKEN, str(cm.exception))
        c = self.client(lambda r: response({"code":"J_TEST", "message":TOKEN}, 400))
        with self.assertRaises(TooleyApiError) as cm: c.get_balance()
        self.assertNotIn(TOKEN, str(cm.exception))

    def test_run_and_terminal_states(self):
        for state in ("result", "failed", "cancelled"):
            calls = []
            def handler(req):
                calls.append(req)
                return response({"job_id":"j"}, 202) if req.method == "POST" else response({"id":"j", "state":state})
            c = self.client(handler)
            self.assertEqual(c.run("x")["state"], state)
            self.assertEqual([r.method for r in calls], ["POST", "GET"])

    def test_polling_rate_limit_and_deadline(self):
        replies = iter([response({"code":"R_RATE_LIMIT","message":"wait"}, 429, {"Retry-After":"0"}), response({"id":"j","state":"result"})])
        c = self.client(lambda r: next(replies))
        self.assertEqual(c.wait_for_job("j", interval=.001)["state"], "result")
        c = self.client(lambda r: response({"code":"R_RATE_LIMIT","message":"wait"}, 429, {"Retry-After":"30"}))
        with self.assertRaises(TooleyTimeoutError) as cm: c.wait_for_job("j", timeout=.1)
        self.assertEqual(cm.exception.job_id, "j")

    def test_unknown_job_state_and_invalid_json(self):
        c = self.client(lambda r: response({"id":"j","state":"deleted"}))
        with self.assertRaises(TooleyProtocolError) as cm: c.wait_for_job("j")
        self.assertEqual(cm.exception.job_id, "j")
        c = self.client(lambda r: httpx.Response(200, text="no"))
        with self.assertRaises(TooleyProtocolError): c.list_tools()
        with self.assertRaises(TooleyProtocolError) as cm: c.submit_job("x", idempotency_key="key")
        self.assertEqual(cm.exception.idempotency_key, "key")

    def test_error_code_and_retrieval_secret_are_not_exposed(self):
        c = self.client(lambda r: response({"code":"S_TEST", "message":"secret-one"}, 503))
        with self.assertRaises(TooleyApiError) as cm:
            c.redeem_retrieval({"retrieval_id":"r", "secret":"secret-one"})
        self.assertNotIn("secret-one", str(cm.exception))
        c = self.client(lambda r: response({"code":TOKEN, "message":"not safe"}, 502))
        with self.assertRaises(TooleyApiError) as cm: c.get_balance()
        self.assertEqual(cm.exception.code, "HTTP_ERROR")

    def test_submission_replay_and_conflict_no_retry(self):
        calls = []
        def handler(req):
            calls.append(req)
            if len(calls) == 1: return response({"job_id":"j", "deduplicated":True}, 200)
            return response({"code":"J_IDEMPOTENCY_CONFLICT", "message":"conflict"}, 409)
        c = self.client(handler)
        self.assertTrue(c.submit_job("x", idempotency_key="key")["deduplicated"])
        with self.assertRaises(TooleyApiError) as cm: c.submit_job("x", idempotency_key="key")
        self.assertEqual(cm.exception.idempotency_key, "key")
        self.assertEqual(len(calls), 2)

    def test_transport_timeout_and_missing_job_identifier(self):
        def handler(req):
            raise httpx.ReadTimeout(TOKEN)
        c = self.client(handler)
        with self.assertRaises(TooleyTimeoutError) as cm: c.wait_for_job("j")
        self.assertEqual(cm.exception.job_id, "j")
        self.assertNotIn(TOKEN, str(cm.exception))
        c = self.client(lambda r: response({}, 202))
        with self.assertRaises(TooleyProtocolError) as cm: c.submit_job("x", idempotency_key="k")
        self.assertEqual(cm.exception.idempotency_key, "k")

    def test_download_stream(self):
        c = self.client(lambda r: httpx.Response(200, content=b"abcdef", headers={"Content-Type":"application/octet-stream"}))
        with c.download_output("j", 0) as out:
            self.assertEqual(list(out.iter_bytes(2)), [b"ab", b"cd", b"ef"])
            self.assertEqual(out.content_length, 6)
        c = self.client(lambda r: response({"code":"R_EXPIRED","message":"expired"}, 410))
        with self.assertRaises(TooleyApiError) as cm:
            with c.download_output("j", 0): self.fail("unexpected download")
        self.assertEqual(cm.exception.status, 410)


class AsyncTests(unittest.IsolatedAsyncioTestCase):
    async def test_async_submission_poll_download(self):
        calls = []
        async def handler(req):
            calls.append(req)
            if req.method == "POST": return response({"job_id":"j"}, 202)
            if req.url.path.endswith("/outputs/0"): return httpx.Response(200, content=b"zip")
            return response({"id":"j", "state":"result"})
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler)) as c:
            job = await c.run("zip", files=[Upload("a.txt", b"a")], idempotency_key="k")
            self.assertEqual(job["state"], "result")
            async with c.download_output("j", 0) as out:
                self.assertEqual(b"".join([part async for part in out.aiter_bytes()]), b"zip")
            self.assertEqual([r.method for r in calls], ["POST", "GET", "GET"])

    async def test_async_rate_limit_deadline(self):
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(lambda r: response({"code":"R_RATE_LIMIT","message":"wait"},429,{"Retry-After":"100"}))) as c:
            with self.assertRaises(TooleyTimeoutError) as cm: await c.wait_for_job("j", timeout=.01)
            self.assertEqual(cm.exception.job_id, "j")

    async def test_async_task_cancellation_no_remote_cancel(self):
        seen = asyncio.Event()
        calls = []
        async def handler(req):
            calls.append(req)
            seen.set()
            return response({"id":"j","state":"running"})
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler)) as c:
            task = asyncio.create_task(c.wait_for_job("j"))
            await seen.wait()
            task.cancel()
            with self.assertRaises(asyncio.CancelledError): await task
            self.assertEqual([r.method for r in calls], ["GET"])

    async def test_async_all_routes(self):
        calls = []
        async def handler(req):
            calls.append(req)
            return response({})
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler)) as c:
            await c.list_tools(); await c.get_tool("x"); await c.get_job("j")
            await c.cancel_job("j"); await c.list_outputs("j"); await c.get_balance()
            await c.list_transactions(10); await c.list_credit_packs()
            await c.start_checkout("p", {"email":"a@example.com","email_confirmation":"a@example.com","ack":"given"})
            await c.get_purchase("p"); await c.redeem_retrieval({"retrieval_id":"r","secret":"secret"})
        self.assertEqual([r.url.raw_path.decode() for r in calls], ["/v1/tools", "/v1/tools/x", "/v1/jobs/j", "/v1/jobs/j/cancel", "/v1/jobs/j/outputs", "/v1/wallet/balance", "/v1/wallet/transactions?limit=10", "/v1/credit-packs", "/v1/credit-packs/p/checkout", "/v1/purchases/p", "/v1/retrieval/redeem"])
        self.assertEqual([bool(r.headers.get("Authorization")) for r in calls], [False, False, True, True, True, True, True, False, False, False, False])

    async def test_async_ambiguous_submit(self):
        calls = []
        async def handler(req):
            calls.append(req)
            raise httpx.ConnectError(TOKEN)
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler)) as c:
            with self.assertRaises(TooleyTransportError) as cm: await c.submit_job("x", idempotency_key="k")
            self.assertEqual(cm.exception.idempotency_key, "k")
        self.assertEqual(len(calls), 1)

    async def test_async_timeout_during_request(self):
        async def handler(req):
            await asyncio.sleep(2)
            return response({"id":"j","state":"result"})
        async with AsyncTooleyClient(api_token=TOKEN, transport=httpx.MockTransport(handler)) as c:
            with self.assertRaises(TooleyTimeoutError) as cm: await c.wait_for_job("j", timeout=.01)
            self.assertEqual(cm.exception.job_id, "j")

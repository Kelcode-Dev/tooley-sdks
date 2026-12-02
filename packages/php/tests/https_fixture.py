"""Loopback-only HTTPS fixture for real PHP cURL wire and TLS tests."""
import http.server
import json
import ssl
import sys
from email.parser import BytesParser
from email.policy import default
from pathlib import Path


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *args):
        pass

    def reply(self, status, data, headers=None):
        if isinstance(data, dict):
            data = json.dumps(data).encode()
        self.send_response(status)
        self.send_header('Content-Length', str(len(data)))
        self.send_header('Connection', 'close')
        for name, value in (headers or {}).items():
            self.send_header(name, value)
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == '/v1/tools' and not self.headers.get('Authorization'):
            self.reply(200, {'tools': []})
        elif self.path == '/v1/wallet/balance' and self.headers.get('Authorization') == 'Bearer tfk-fixture':
            self.reply(200, {'available_credits': 100, 'reserved_credits': 0})
        elif self.path == '/v1/jobs/j/outputs/0' and self.headers.get('Authorization') == 'Bearer tfk-fixture':
            self.reply(200, b'\x00\xffABC', {'Content-Type': 'application/octet-stream', 'Content-Disposition': 'attachment; filename="fixture.bin"'})
        elif self.path == '/v1/tools/redirect':
            self.reply(302, b'', {'Location': '/v1/tools'})
        else:
            self.reply(404, {'code': 'J_FIXTURE_UNEXPECTED'})

    def do_POST(self):
        try:
            assert self.headers.get('Authorization') == 'Bearer tfk-fixture'
            body = self.rfile.read(int(self.headers.get('Content-Length', '0')))
            if self.path == '/v1/jobs/j/cancel':
                assert body == b''
                self.reply(200, {'id': 'j', 'state': 'cancelled'})
                return
            assert self.path == '/v1/tools/fixture/jobs'
            assert self.headers['Idempotency-Key'] == 'fixture-key'
            content_type = self.headers['Content-Type']
            if content_type == 'application/json':
                assert json.loads(body) == {'value': 'test'}
            else:
                assert content_type.startswith('multipart/form-data; boundary=')
                message = BytesParser(policy=default).parsebytes(
                    b'Content-Type: ' + content_type.encode('ascii') + b'\r\nMIME-Version: 1.0\r\n\r\n' + body)
                parts = list(message.iter_parts())
                assert [p.get_param('name', header='content-disposition') for p in parts] == ['params', 'files', 'files']
                assert json.loads(parts[0].get_payload(decode=True)) == {}
                assert [p.get_filename() for p in parts[1:]] == ['a.txt', 'b.bin']
                assert [p.get_payload(decode=True) for p in parts[1:]] == [b'A', b'\x00\xffB']
                assert parts[1].get_content_type() == 'text/plain'
                assert parts[2].get_content_type() == 'application/octet-stream'
            self.reply(202, {'job_id': 'j', 'state': 'queued'})
        except Exception:
            self.reply(422, {'code': 'J_FIXTURE_BAD_REQUEST'})


server = http.server.ThreadingHTTPServer(('127.0.0.1', 0), Handler)
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain(sys.argv[1], sys.argv[2])
server.socket = context.wrap_socket(server.socket, server_side=True)
Path(sys.argv[3]).write_text(str(server.server_port), encoding='ascii')
server.serve_forever()

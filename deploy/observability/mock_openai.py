#!/usr/bin/env python3
import json
import sys
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

STREAM_HOLD_SECONDS = 3


class Handler(BaseHTTPRequestHandler):
    healthy = True

    def log_message(self, fmt, *args):  # noqa: D401
        return

    def do_GET(self):  # noqa: N802
        if self.path.rstrip("/") == "/api/ps":
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(
                json.dumps(
                    {"models": [{"name": "llama", "model": "llama", "size": 0}]}
                ).encode()
            )
            return
        if self.path.startswith("/v1/models/"):
            if not self.healthy:
                self.send_response(503)
                self.end_headers()
                return
            self.send_response(200)
            self.end_headers()
            self.wfile.write(b'{"id":"stub","object":"model"}')
            return
        self.send_response(404)
        self.end_headers()

    def do_POST(self):  # noqa: N802
        if self.path != "/v1/chat/completions":
            self.send_response(404)
            self.end_headers()
            return
        if not self.healthy:
            self.send_response(503)
            self.end_headers()
            self.wfile.write(b'{"error":"down"}')
            return

        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length)
        payload = json.loads(raw) if raw else {}
        stream = bool(payload.get("stream"))

        if stream:
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream")
            self.end_headers()
            time.sleep(STREAM_HOLD_SECONDS)
            self.wfile.write(b"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
            self.wfile.write(b"data: [DONE]\n\n")
            return

        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(
            json.dumps(
                {
                    "choices": [
                        {"message": {"role": "assistant", "content": "hello"}}
                    ]
                }
            ).encode()
        )


def main() -> None:
    port = int(sys.argv[1])
    ThreadingHTTPServer(("0.0.0.0", port), Handler).serve_forever()


if __name__ == "__main__":
    main()
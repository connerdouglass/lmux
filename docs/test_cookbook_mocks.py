#!/usr/bin/env python3
"""Minimal OpenAI-shaped mock upstreams for cookbook integration tests."""

from __future__ import annotations

import argparse
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse


class State:
    def __init__(self, name: str, mode: str) -> None:
        self.name = name
        self.mode = mode
        self.requests = 0
        self.last_body: dict | None = None
        self.loaded_models: set[str] = set()
        self.stream = mode == "stream"


STATES: dict[int, State] = {}


def reply_json(handler: BaseHTTPRequestHandler, status: int, payload: dict) -> None:
    body = json.dumps(payload).encode()
    handler.send_response(status)
    handler.send_header("Content-Type", "application/json")
    handler.send_header("Content-Length", str(len(body)))
    handler.end_headers()
    handler.wfile.write(body)


class Handler(BaseHTTPRequestHandler):
    server_version = "CookbookMock/1.0"

    def log_message(self, fmt: str, *args) -> None:
        return

    @property
    def state(self) -> State:
        port = self.server.server_address[1]
        return STATES[port]

    def do_GET(self) -> None:
        path = urlparse(self.path).path
        if self.state.mode == "ping-down" and (
            path.startswith("/v1/models/") or path.startswith("/models/")
        ):
            reply_json(self, 503, {"error": "unhealthy"})
            return
        if path == "/mock/stats":
            reply_json(
                self,
                200,
                {
                    "name": self.state.name,
                    "requests": self.state.requests,
                    "last_body": self.state.last_body,
                },
            )
            return
        if path == "/api/ps":
            models = [
                {"name": m, "model": m} for m in sorted(self.state.loaded_models)
            ]
            reply_json(self, 200, {"models": models})
            return
        if path.startswith("/v1/models/") or path.startswith("/models/"):
            reply_json(self, 200, {"id": "mock-model", "object": "model"})
            return
        reply_json(self, 404, {"error": "not found"})

    def do_POST(self) -> None:
        length = int(self.headers.get("Content-Length", 0))
        raw = self.rfile.read(length) if length else b"{}"
        try:
            body = json.loads(raw)
        except json.JSONDecodeError:
            body = {}
        self.state.requests += 1
        self.state.last_body = body

        mode = self.state.mode
        if body.get("stream"):
            self._stream_reply()
            return
        if mode == "fail":
            reply_json(self, 503, {"error": {"message": "unavailable"}})
            return
        if mode == "classifier-dev":
            reply_json(
                self,
                200,
                {
                    "choices": [
                        {
                            "message": {
                                "role": "assistant",
                                "content": "software development",
                            }
                        }
                    ]
                },
            )
            return
        if mode == "classifier-fail":
            reply_json(self, 503, {"error": {"message": "classifier down"}})
            return

        model_name = self.state.name
        if mode == "stream":
            self._stream_reply()
            return

        reply_json(
            self,
            200,
            {
                "id": "chatcmpl-mock",
                "object": "chat.completion",
                "choices": [
                    {
                        "index": 0,
                        "message": {
                            "role": "assistant",
                            "content": f"ok-from-{model_name}",
                        },
                        "finish_reason": "stop",
                    }
                ],
            },
        )

    def _stream_reply(self) -> None:
        name = self.state.name
        chunk = (
            "data: "
            + json.dumps(
                {
                    "choices": [
                        {
                            "delta": {"content": f"stream-from-{name}"},
                            "index": 0,
                        }
                    ]
                }
            )
            + "\n\n"
        )
        end = "data: [DONE]\n\n"
        body = (chunk + end).encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--name", required=True)
    parser.add_argument(
        "--mode",
        default="ok",
        choices=["ok", "fail", "ping-down", "classifier-dev", "classifier-fail", "stream"],
    )
    parser.add_argument(
        "--loaded-model",
        action="append",
        default=[],
        help="Model name reported in GET /api/ps",
    )
    args = parser.parse_args()
    STATES[args.port] = State(args.name, args.mode)
    for m in args.loaded_model:
        STATES[args.port].loaded_models.add(m)

    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    print(args.port, flush=True)
    thread.join()


if __name__ == "__main__":
    main()
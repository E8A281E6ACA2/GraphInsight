"""Deterministic OpenAI HTTP double. Only started inside the disposable test stack.

This tests transport/contracts, never model quality. No request bodies or auth are logged.
"""
import hashlib
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def do_GET(self):
        if self.path != "/v1/models":
            self.send_error(404)
            return
        raw = json.dumps({"object": "list", "data": [{"id": "test-model", "object": "model", "created": 0, "owned_by": "test"}]}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_POST(self):
        payload = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        if self.path == "/v1/embeddings":
            values = payload.get("input", [])
            if isinstance(values, str):
                values = [values]
            data = [{"object": "embedding", "index": i,
                     "embedding": [(v + 1) / 256 for v in hashlib.sha256(s.encode()).digest()[:4]]}
                    for i, s in enumerate(values)]
            body = {"object": "list", "data": data, "model": "test-embedding", "usage": {"prompt_tokens": 1, "total_tokens": 1}}
        elif self.path == "/v1/chat/completions":
            content = json.dumps({"answer": "此文档用于验证上传、建图、问答和 smoke 流程。",
                                  "used_chunk_ids": [], "entities": [], "relations": []}, ensure_ascii=False)
            body = {"id": "test-completion", "object": "chat.completion", "created": 0,
                    "model": "test-model", "choices": [{"index": 0, "message": {"role": "assistant", "content": content}, "finish_reason": "stop"}],
                    "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}}
        else:
            self.send_error(404)
            return
        raw = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), Handler).serve_forever()

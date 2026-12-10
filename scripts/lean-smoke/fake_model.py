#!/usr/bin/env python3
"""Scripted OpenAI-compatible model for the lean smoke test.

It serves /v1/models and /v1/chat/completions on 127.0.0.1 and answers with a
fixed script, so a release binary can be exercised end to end (prompt building,
tool dispatch, shell, file tools) on a machine with no model and no network:

  request 1 -> call write_file   (creates smoke.txt)
  request 2 -> call exec_command (echoes a marker through the platform shell)
  request 3 -> final answer

Every request body is appended to the log file given as the second argument,
one JSON object per line, so the test can check what the harness sent.
"""
import json
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PORT = int(sys.argv[1])
LOG = sys.argv[2]
MARKER = "lean-smoke-marker-7391"
STEPS = [
    ("tool", "write_file", {"path": "smoke.txt", "content": "written by lean smoke"}),
    ("tool", "exec_command", {"cmd": "echo " + MARKER}),
    ("final", "done", None),
]
count = 0


def chunk(delta, finish=None, usage=None):
    body = {"id": "smoke", "object": "chat.completion.chunk", "created": 0, "model": "smoke-model",
            "choices": [{"index": 0, "delta": delta, "finish_reason": finish}]}
    if usage is not None:
        body["choices"] = []
        body["usage"] = usage
    return "data: " + json.dumps(body) + "\n\n"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        data = json.dumps({"object": "list", "data": [{"id": "smoke-model", "object": "model", "max_model_len": 65536}]}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        global count
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        try:
            request = json.loads(raw)
        except ValueError:
            request = {}
        with open(LOG, "a", encoding="utf-8") as handle:
            handle.write(json.dumps(request) + "\n")
        kind, name, args = STEPS[min(count, len(STEPS) - 1)]
        count += 1
        prompt_tokens = len(raw) // 4
        out = [chunk({"role": "assistant", "content": ""})]
        if kind == "tool":
            out.append(chunk({"tool_calls": [{"index": 0, "id": "call_%d" % count, "type": "function",
                                              "function": {"name": name, "arguments": json.dumps(args)}}]}))
            out.append(chunk({}, finish="tool_calls"))
        else:
            out.append(chunk({"content": name}))
            out.append(chunk({}, finish="stop"))
        out.append(chunk(None, usage={"prompt_tokens": prompt_tokens, "completion_tokens": 8,
                                      "total_tokens": prompt_tokens + 8}))
        out.append("data: [DONE]\n\n")
        data = "".join(out).encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", PORT), Handler).serve_forever()

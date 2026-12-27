#!/usr/bin/env python3
"""Local, synthetic 95598-shaped response server for the tpsim build only."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json

class Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        if length > 2 * 1024 * 1024:
            self.send_error(413)
            return
        self.rfile.read(length)
        path = self.path.removeprefix("/api")
        if path == "/osg-open-uc0001/member/c9/f02":
            response = {"code": "1", "data": {"bizrt": {"powerUserList": [{
                "consNo": "SIM-95598-001", "consNo_dst": "SIM-95598-001",
                "proNo": "11", "orgNo": "SIM-ORG-001", "consType": "1",
                "elecTypeCode": "01", "consSortCode": "01", "newConsName_dst": "模拟家庭电表"
            }]}}}
        elif path == "/osg-open-bc0001/member/c05/f01":
            response = {"code": "1", "data": {"list": [{"consType": "1", "accountBalance": "26.40", "historyOwe": "0.00"}]}}
        else:
            self.send_error(404)
            return
        body = json.dumps(response, ensure_ascii=False).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json;charset=UTF-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, fmt, *args):
        print("sim-stategrid-power", self.address_string(), fmt % args)

if __name__ == "__main__":
    print("Synthetic simulator listening on 0.0.0.0:19598 (sim-stategrid-power)")
    ThreadingHTTPServer(("0.0.0.0", 19598), Handler).serve_forever()

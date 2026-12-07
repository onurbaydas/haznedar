#!/usr/bin/env python3
"""Test receivers for e2e-monitor.sh, run inside a lab VM.

An HTTP server on 127.0.0.1:9999 appends every request (path, headers, body) to
/root/hooks.log, and a minimal SMTP server on 127.0.0.1:2525 (no TLS, no auth, like a local
relay) appends every message to /root/mail.log. Standard library only.
"""
import asyncio
import http.server
import threading

HOOKS, MAIL = "/root/hooks.log", "/root/mail.log"


class Hook(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(n).decode("utf-8", "replace")
        with open(HOOKS, "a") as f:
            f.write(f"POST {self.path}\n{self.headers}{body}\n----\n")
        self.send_response(200)
        self.end_headers()

    def log_message(self, *a):
        pass


async def smtp(reader, writer):
    def say(line):
        writer.write((line + "\r\n").encode())

    say("220 sink ESMTP")
    await writer.drain()
    data = False
    msg = []
    while line := await reader.readline():
        text = line.decode("utf-8", "replace").rstrip("\r\n")
        if data:
            if text == ".":
                data = False
                with open(MAIL, "a") as f:
                    f.write("\n".join(msg) + "\n----\n")
                msg = []
                say("250 queued")
            else:
                msg.append(text[1:] if text.startswith("..") else text)
        else:
            cmd = text[:4].upper()
            if cmd == "EHLO":
                say("250-sink")
                say("250 8BITMIME")
            elif cmd == "DATA":
                data = True
                say("354 go ahead")
            elif cmd == "QUIT":
                say("221 bye")
                await writer.drain()
                break
            else:
                say("250 ok")
        await writer.drain()
    writer.close()


async def main():
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 9999), Hook)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    s = await asyncio.start_server(smtp, "127.0.0.1", 2525)
    async with s:
        await s.serve_forever()


asyncio.run(main())

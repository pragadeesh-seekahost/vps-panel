import os
import sys

from fastapi import FastAPI, Request, WebSocket

app = FastAPI()


@app.get("/")
def index(request: Request):
    proto = request.headers.get("x-forwarded-proto", "")
    return {"app": "ci-fastapi", "greeting": os.environ.get("GREETING", ""), "python": sys.version.split()[0], "proto": proto}


@app.websocket("/ws")
async def ws(socket: WebSocket):
    await socket.accept()
    await socket.send_text("ws-fastapi " + socket.headers.get("x-forwarded-proto", ""))
    await socket.close()

#!/usr/bin/env python3
"""Measure the time from an appended event to its frame on the dashboard.

Usage: measure-frame.py ACS_BINARY BOARD_DIR TASK_ID [RUNS]

BOARD_DIR must be a copy of a board whose acs.yaml has "fixture: true", so a
development build may write to it. The script starts the dashboard of the
binary on a free port, connects to /api/stream, and for each run writes one
note with `acs note`. It times the span from the return of that command to
the arrival of the first frame with the text of that note, and prints the median and the maximum.
"""
import socket
import statistics
import subprocess
import sys
import time
import urllib.request


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def main():
    binary, board, task = sys.argv[1:4]
    runs = int(sys.argv[4]) if len(sys.argv) > 4 else 10
    port = free_port()
    server = subprocess.Popen([binary, "-C", board, "dashboard", "-port", str(port)],
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        base = f"http://127.0.0.1:{port}"
        for _ in range(600):
            try:
                urllib.request.urlopen(base + "/api/project", timeout=1).read()
                break
            except Exception:
                time.sleep(0.1)
        stream = urllib.request.urlopen(base + "/api/stream", timeout=30)
        spans = []
        for i in range(runs):
            subprocess.run([binary, "-C", board, "note", task, f"measure {i}"], check=True,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            start = time.perf_counter()
            while True:
                line = stream.readline()
                if line.startswith(b"data:") and f"measure {i}".encode() in line:
                    spans.append((time.perf_counter() - start) * 1000)
                    break
            time.sleep(1.5)
        print(f"{binary}: median {statistics.median(spans):.0f} ms, max {max(spans):.0f} ms, runs {runs}")
    finally:
        server.terminate()


main()

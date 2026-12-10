#!/usr/bin/env python3
"""Mesure le démarrage, le repos et les lectures HTTP de santé sous Linux."""
import concurrent.futures
import http.client
import json
import os
import pathlib
import socket
import subprocess
import sys
import tempfile
import time


def process_sample(pid):
    proc = pathlib.Path("/proc") / str(pid)
    stat = (proc / "stat").read_text().rsplit(")", 1)[1].split()
    rss = next(line for line in (proc / "status").read_text().splitlines()
               if line.startswith("VmRSS:"))
    return (int(stat[11]) + int(stat[12])) / os.sysconf("SC_CLK_TCK"), int(rss.split()[1])


def main(binary):
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = reservation.getsockname()[1]

    def ready():
        started = time.monotonic()
        connection = http.client.HTTPConnection("127.0.0.1", port, timeout=1)
        try:
            connection.request("GET", "/ready")
            result = connection.getresponse()
            result.read()
            if result.status != 200:
                raise RuntimeError(f"statut inattendu {result.status}")
            return (time.monotonic() - started) * 1000
        finally:
            connection.close()

    with tempfile.TemporaryDirectory() as work:
        env = dict(os.environ, APP_ENV="development", APP_HOST="127.0.0.1",
                   APP_PORT=str(port), DATABASE_PATH=work + "/supportops.db")
        started = time.monotonic()
        process = subprocess.Popen([binary], env=env, stdout=subprocess.DEVNULL,
                                   stderr=subprocess.DEVNULL)
        try:
            while True:
                try:
                    ready()
                    break
                except (OSError, RuntimeError):
                    if process.poll() is not None or time.monotonic() - started > 5:
                        raise
                    time.sleep(0.005)
            startup = (time.monotonic() - started) * 1000
            initial_cpu, initial_rss = process_sample(process.pid)
            time.sleep(5)
            idle_cpu, idle_rss = process_sample(process.pid)
            with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
                load_started = time.monotonic()
                latencies = sorted(pool.map(lambda _: ready(), range(1000)))
                duration = time.monotonic() - load_started
            load_cpu, load_rss = process_sample(process.pid)
            print(json.dumps({
                "startup_ms": round(startup, 3),
                "binary_bytes": pathlib.Path(binary).stat().st_size,
                "startup_rss_kib": initial_rss, "idle_rss_kib": idle_rss,
                "post_load_rss_kib": load_rss,
                "idle_cpu_percent": round((idle_cpu - initial_cpu) / 5 * 100, 2),
                "load_cpu_percent": round((load_cpu - idle_cpu) / duration * 100, 2),
                "requests_per_second": round(1000 / duration, 1),
                "p50_ms": round(latencies[499], 3),
                "p95_ms": round(latencies[949], 3),
                "p99_ms": round(latencies[989], 3),
            }, indent=2))
        finally:
            process.terminate()
            process.wait(timeout=20)


if __name__ == "__main__":
    main(sys.argv[1])

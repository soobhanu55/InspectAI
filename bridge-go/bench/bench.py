"""Python bridge against Go bridge on real Mosquitto and Redis containers: speed, memory, and frames lost in an outage.

    docker build -t inspectai:local . && docker build -t inspectai-bridge:local bridge-go
    python bridge-go/bench/bench.py speed redis-restart bridge-restart
"""
import json
import statistics
import subprocess
import sys
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
NET, REDIS, MQTT, BRIDGE, LOAD = "bb-net", "bb-redis", "bb-mqtt", "bb-bridge", "bb-load"
ENV = ["-e", f"REDIS_URL=redis://{REDIS}:6379/0", "-e", f"MQTT_URL=mqtt://{MQTT}:1883"]
BRIDGES = {"python": ["inspectai:local", "python", "-m", "streaming.mqtt_bridge"], "go": ["inspectai-bridge:local"]}


def docker(*args: str, check: bool = True) -> str:
    p = subprocess.run(["docker", *args], capture_output=True, text=True, encoding="utf-8")
    if check and p.returncode:
        raise RuntimeError(p.stderr)
    return p.stdout + p.stderr


def clean() -> None:
    docker("rm", "-f", "-v", LOAD, BRIDGE, REDIS, MQTT, check=False)
    docker("network", "rm", NET, check=False)


def run(bridge: str, scenario: str) -> dict:
    clean()
    docker("network", "create", NET)
    # Redis keeps its data across the restart, so a missing frame was lost by the bridge and not by Redis.
    docker("run", "-d", "--name", REDIS, "--network", NET, "redis:7-alpine", "redis-server", "--appendonly", "yes", "--appendfsync", "always" if scenario != "speed" else "no")
    docker("run", "-d", "--name", MQTT, "--network", NET, "-v", f"{HERE.parents[1] / 'deploy' / 'mosquitto.conf'}:/mosquitto/config/mosquitto.conf:ro", "eclipse-mosquitto:2")
    docker("run", "-d", "--name", BRIDGE, "--network", NET, "--restart", "always", *ENV, *BRIDGES[bridge])   # restarted after a crash, as in Kubernetes
    deadline = time.time() + 40
    while "mqtt_connected" not in docker("logs", BRIDGE):
        if time.time() > deadline:
            raise RuntimeError(docker("logs", BRIDGE))
        time.sleep(0.3)
    count, rate = (4000, 0) if scenario == "speed" else (600, 100)
    docker("run", "-d", "--name", LOAD, "--network", NET, *ENV, "-e", "PYTHONPATH=/code", "-v", f"{HERE}:/bench:ro", "inspectai:local",
           "python", "/bench/load.py", scenario, str(count), str(rate))
    while "READY" not in docker("logs", LOAD):
        time.sleep(0.1)
    if scenario != "speed":
        time.sleep(2)
        victim = REDIS if scenario == "redis-restart" else BRIDGE
        docker("stop", "-t", "2", victim)
        time.sleep(1)
        docker("start", victim)
    docker("wait", LOAD)
    line = next(l for l in docker("logs", LOAD).splitlines() if l.startswith("RESULT"))
    memory = docker("stats", "--no-stream", "--format", "{{.MemUsage}}", BRIDGE).split("/")[0].strip()
    return {**json.loads(line[7:]), "sent": count, "memory": memory}


def main() -> None:
    try:
        for scenario in sys.argv[1:] or ["speed", "redis-restart", "bridge-restart"]:
            for bridge in BRIDGES:
                rs = [run(bridge, scenario) for _ in range(3)]
                if scenario == "speed":
                    print(f"{scenario:15} {bridge:7} frames/s {[round(x['unique'] / x['seconds']) for x in rs]} "
                          f"median {statistics.median(x['unique'] / x['seconds'] for x in rs):.0f}  memory {rs[-1]['memory']}", flush=True)
                else:
                    print(f"{scenario:15} {bridge:7} lost of {rs[0]['sent']}: {[x['sent'] - x['unique'] for x in rs]}  "
                          f"duplicates {[x['entries'] - x['unique'] for x in rs]}", flush=True)
    finally:
        clean()


if __name__ == "__main__":
    main()

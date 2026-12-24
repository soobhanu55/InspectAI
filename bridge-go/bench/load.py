"""Runs inside a container next to the brokers (started by bench.py): publishes frames, then reports what reached Redis."""
import json
import os
import sys
import time

import redis

from streaming.broker import Frame
from streaming.mqtt import MqttFramePublisher, connect, new_client

mode, count, rate = sys.argv[1], int(sys.argv[2]), float(sys.argv[3])
STREAM = "inspectai:frames"
image = os.urandom(40_000)  # about the size of a 640x640 JPEG
r = redis.Redis.from_url(os.environ["REDIS_URL"], socket_timeout=2)


def stored() -> int:
    try:
        return r.xlen(STREAM)
    except redis.RedisError:  # Redis is down on purpose in the outage runs
        return -1


client = new_client("load")
client.max_inflight_messages_set(200)
connect(client, os.environ["MQTT_URL"])
client.loop_start()
pub = MqttFramePublisher(client)
print("READY", flush=True)
start = time.perf_counter()
for i in range(count):
    pub.publish(Frame(f"f{i}", "M1", "steel-strip", image, time.time(), {"index": i}))
    if rate:
        time.sleep(max(0, start + (i + 1) / rate - time.perf_counter()))
    elif i % 100 == 99:  # stay below Mosquitto's queue limit of 1000 messages per client
        while i + 1 - stored() > 400:
            time.sleep(0.001)
pub.flush(30)
last, changed = stored(), time.perf_counter()
while stored() < count and time.perf_counter() - changed < 12:
    if (now := stored()) != last:
        last, changed = now, time.perf_counter()
    time.sleep(0.002 if mode == "speed" else 0.2)
seconds = time.perf_counter() - start
ids = [fields[b"frame_id"] for _, fields in r.xrange(STREAM)]
print("RESULT", json.dumps({"seconds": seconds, "entries": len(ids), "unique": len(set(ids))}), flush=True)

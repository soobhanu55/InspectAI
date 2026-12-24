"""Entry point of the MQTT -> Redis Stream bridge (see streaming/mqtt.py)."""
from __future__ import annotations

import os
import signal
import socket

import redis
import structlog

from streaming.broker import RedisStreamBroker
from streaming.mqtt import MqttBridge, connect, new_client

logger = structlog.get_logger()


READY_PORT = 9109


def open_ready_port_on_subscribe(client, port: int = READY_PORT) -> None:
    """The Kubernetes readiness probe connects to this port. It opens after the broker has confirmed the subscription:
    a frame sent before that moment has no receiver and is lost."""
    listener: list[socket.socket] = []

    def on_subscribe(*_):
        if not listener:
            listener.append(socket.create_server(("", port)))

    client.on_subscribe = on_subscribe


def main() -> None:  # pragma: no cover - wiring, exercised by the docker-compose stack and the CI integration test
    bridge = MqttBridge(RedisStreamBroker(redis.Redis.from_url(os.environ["REDIS_URL"])))
    client = new_client(os.environ.get("MQTT_CLIENT_ID", "mqtt-bridge"))
    bridge.attach(client)
    open_ready_port_on_subscribe(client)
    client.reconnect_delay_set(min_delay=1, max_delay=30)  # paho reconnects with backoff after a broker restart
    connect(client, os.environ.get("MQTT_URL", "mqtt://localhost:1883"), retry=True)
    signal.signal(signal.SIGTERM, lambda *_: client.disconnect())
    client.loop_forever(retry_first_connection=True)


if __name__ == "__main__":  # pragma: no cover
    main()

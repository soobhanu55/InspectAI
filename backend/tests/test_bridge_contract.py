"""The Go bridge (bridge-go/) and the Python bridge must put identical frames on the Redis stream. Python owns the wire
format: this file defines the cases, bridge-go/testdata/contract.json stores them, and both test suites read that file.

    PYTHONPATH=. python tests/test_bridge_contract.py     # from backend/, rewrite the file after changing the format
"""
import base64
import json
import struct
from pathlib import Path

import pytest

from streaming.broker import Frame, RedisStreamBroker
from streaming.mqtt import BadMessage, decode_frame, encode_frame

CONTRACT = Path(__file__).resolve().parents[2] / "bridge-go" / "testdata" / "contract.json"


class RecordingRedis:
    def xgroup_create(self, *a, **k): ...

    def xadd(self, stream, fields, **k):
        self.fields = fields
        return b"1-0"


def raw(header: bytes, image: bytes = b"img") -> bytes:
    return struct.pack(">I", len(header)) + header + image


VALID = {
    "plain": encode_frame(Frame("M1-1", "M1", "steel-strip", b"\xff\xd8\x00\x01", 1_800_000_000.123456, {"index": 1})),
    "unicode, nested meta, empty image": encode_frame(Frame("ü-1", "Presse 3", "Blech", b"", 0.1, {"a": {"b": [1, None, 2.5]}, "s": "Größe"})),
    "large timestamp": encode_frame(Frame("x", "M", "p", b"i", 1e16, {})),
    "no meta": raw(b'{"frame_id":"f","machine":"M","part_type":"p","captured_at":1}'),
}
INVALID = {
    "empty": b"", "short prefix": b"\x00\x00", "zero header": struct.pack(">I", 0) + b"xx",
    "header longer than message": struct.pack(">I", 999) + b"{}", "missing fields": raw(b"{}"), "not json": raw(b"not"),
    "not an object": raw(b"[1]"),
    "timestamp is text": raw(b'{"frame_id":"f","machine":"M","part_type":"p","captured_at":"soon"}'),
    "meta is a number": raw(b'{"frame_id":"f","machine":"M","part_type":"p","captured_at":1,"meta":5}'),
}


def build() -> dict:
    valid = []
    for name, payload in VALID.items():
        client = RecordingRedis()
        RedisStreamBroker(client).publish(decode_frame(payload))
        fields = {k: base64.b64encode(v).decode() if isinstance(v, bytes) else v for k, v in client.fields.items()}
        valid.append({"name": name, "payload": base64.b64encode(payload).decode(), "fields": fields})
    return {"valid": valid, "invalid": [{"name": n, "payload": base64.b64encode(p).decode()} for n, p in INVALID.items()]}


def test_the_stored_contract_matches_the_python_code():
    assert json.loads(CONTRACT.read_text(encoding="utf-8")) == build()


@pytest.mark.parametrize("payload", INVALID.values(), ids=INVALID.keys())
def test_invalid_cases_are_rejected_by_python(payload):
    with pytest.raises(BadMessage):
        decode_frame(payload)


if __name__ == "__main__":
    CONTRACT.write_text(json.dumps(build(), indent=1, ensure_ascii=False) + "\n", encoding="utf-8", newline="\n")

"""Fails if the Helm chart's defaults and deploy/k8s/base describe different objects, so the two cannot drift apart.

    python deploy/helm/check_parity.py     # needs helm, kubectl and PyYAML
"""
import subprocess
import sys
from pathlib import Path

import yaml

HERE = Path(__file__).resolve().parent


def objects(*cmd: str) -> dict:
    out = subprocess.run(cmd, check=True, capture_output=True, text=True, encoding="utf-8").stdout
    return {(d["kind"], d["metadata"]["name"]): normalise(d) for d in yaml.safe_load_all(out) if d}


def normalise(d: dict) -> dict:
    """Drop what is supposed to differ: chart labels, the namespace and the config checksum."""
    d["metadata"].pop("namespace", None)
    labels = d["metadata"].pop("labels", None) or {}
    d["metadata"]["app"] = labels.get("app")
    pod = d.get("spec", {}).get("template", {}).get("metadata", {})
    pod.get("annotations", {}).pop("checksum/config", None)
    if not pod.get("annotations", True):
        del pod["annotations"]
    return d


def main() -> int:
    chart = objects("helm", "template", "inspectai", str(HERE / "inspectai"), "--skip-tests")
    base = objects("kubectl", "kustomize", str(HERE.parent / "k8s" / "base"))
    base.pop(("Namespace", "inspectai"))   # helm --create-namespace does this
    different = sorted(k for k in chart.keys() | base.keys() if chart.get(k) != base.get(k))
    for key in different:
        print("differs:", *key, "\n  chart:", chart.get(key), "\n  base: ", base.get(key))
    print(f"{len(base)} objects compared, {len(different)} differ")
    return bool(different)


if __name__ == "__main__":
    sys.exit(main())

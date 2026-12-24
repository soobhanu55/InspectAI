# Azure run, 24 December 2026

`deploy/azure/up.sh` on an Azure for Students subscription, region Denmark East, one Standard_B2s_v2 node. The cluster was deleted after the run.

```text
azurerm_resource_group.this: Creation complete after 27s
azurerm_kubernetes_cluster.this: Creation complete after 3m59s
Apply complete! Resources: 2 added, 0 changed, 0 destroyed.

POD LOGS: pipeline-test (camera)
published 40 frames

POD LOGS: pipeline-test (check)
frames in TimescaleDB: 40 of 40 

NAME                           STATUS   ROLES    AGE     VERSION   REGION        INSTANCE-TYPE
aks-main-15083720-vmss000000   Ready    <none>   5m14s   v1.36.6   denmarkeast   Standard_B2s_v2

NAME                            READY   STATUS      RESTARTS   AGE
backend-6f8568b7b9-bzz7v        1/1     Running     0          4m6s
mosquitto-648fd799d7-kd6ll      1/1     Running     0          4m6s
mqtt-bridge-5d46f5789-v7bhp     0/1     Running     0          4m6s
pipeline-test                   0/1     Completed   0          2m24s
redis-78d56f69cc-vrpp5          1/1     Running     0          4m6s
stream-worker-c8ffb6f9c-m2z28   1/1     Running     0          4m6s
timescaledb-0                   1/1     Running     0          4m6s

NAME      REFERENCE            TARGETS       MINPODS   MAXPODS   REPLICAS   AGE
backend   Deployment/backend   cpu: 1%/70%   1         3         1          4m6s

GET /health: {"status":"ok","service":"inspectai"}
From a pod without access rights:
redis blocked
backend reachable
```

**What the run uncovered:** `mqtt-bridge` shows `0/1`. It was ready during the test and still connected, but the Go bridge kept no reference to its readiness listener, so the garbage collector closed the port after about two minutes. Fixed after this run, with a regression test (`TestReadyPortSurvivesGarbageCollection`). The fixed version has not been run on Azure.

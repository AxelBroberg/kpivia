# Kpivia Helm chart

Installs Kpivia (web, worker and a migrate hook) on Kubernetes. Full guide: [docs/operations/kubernetes.md](../../../docs/operations/kubernetes.md). All options are documented inline in [`values.yaml`](values.yaml).

Required: two existing Secrets, `secrets.database.existingSecret` (key `database-url`) and `secrets.encryptionKeys.existingSecret` (key `encryption-keys`).

```sh
helm install kpivia ./deploy/helm/kpivia \
  --set secrets.database.existingSecret=kpivia-db \
  --set secrets.encryptionKeys.existingSecret=kpivia-keys
```

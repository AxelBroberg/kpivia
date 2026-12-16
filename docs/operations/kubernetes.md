# Deploying on Kubernetes

The Helm chart in [`deploy/helm/kpivia`](../../deploy/helm/kpivia) runs Kpivia on Kubernetes 1.29 or newer. It does not bundle PostgreSQL: use a managed service or an operator (CloudNativePG, Crunchy, Zalando) so backups, failover and upgrades are handled by software built for it. Kpivia needs PostgreSQL 18.

The chart is secure by default: pods run as uid 65532 with a read-only root filesystem, no capabilities and a `RuntimeDefault` seccomp profile (Pod Security "restricted"), no service account token is mounted, and a default-deny NetworkPolicy set is rendered with explicit allows.

## What it deploys

| Object                                           | Purpose                                                                                                                         |
| ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------- |
| `Deployment` `<release>-web`                     | HTTP API and UI (`KPIVIA_ROLES=web`), 2 replicas, rolling updates without downtime, spread over nodes                           |
| `Deployment` `<release>-worker`                  | Background jobs (`KPIVIA_ROLES=worker`), so long queries and exports cannot starve requests (`worker.enabled`)                  |
| `Job` `<release>-migrate`                        | `kpivia migrate up` as a Helm `pre-install`/`pre-upgrade` hook; a failed migration stops the upgrade before any pod is replaced |
| `HorizontalPodAutoscaler`, `PodDisruptionBudget` | For web (and optionally worker)                                                                                                 |
| `Service`, optional `Ingress`                    | The Service exposes port 80 inside the cluster                                                                                  |
| `NetworkPolicy`                                  | Default deny; ingress to web on 8080, egress to DNS, PostgreSQL and (configurable) data sources                                 |

## Install

```sh
kubectl create namespace kpivia
# Pod Security: the chart satisfies "restricted".
kubectl label namespace kpivia pod-security.kubernetes.io/enforce=restricted

# 1. Encryption keyring (back it up separately from the database: encryption.md).
docker run --rm ghcr.io/axelbroberg/kpivia:latest keys generate > encryption-keys
kubectl -n kpivia create secret generic kpivia-keys --from-file=encryption-keys

# 2. Database DSN. Use sslmode=verify-full for any database outside the cluster.
kubectl -n kpivia create secret generic kpivia-db \
  --from-literal=database-url='postgres://kpivia:PASSWORD@db.example.com:5432/kpivia?sslmode=verify-full'

# 3. Install.
helm install kpivia deploy/helm/kpivia -n kpivia \
  --set image.tag=X.Y.Z \
  --set secrets.database.existingSecret=kpivia-db \
  --set secrets.encryptionKeys.existingSecret=kpivia-keys \
  --set config.publicUrl=https://bi.example.com \
  --set ingress.enabled=true --set 'ingress.hosts[0].host=bi.example.com' \
  --set 'ingress.tls[0].secretName=kpivia-tls' --set 'ingress.tls[0].hosts[0]=bi.example.com'
```

The chart never creates Secrets (the migrate hook runs before chart objects exist, and secret material does not belong in values files). Provide them with `kubectl`, Sealed Secrets, or the External Secrets Operator pointing at your vault. Extra variables from Secrets, such as `KPIVIA_SMTP_PASSWORD`, go through `secrets.extraEnvFromSecrets`. Every other `KPIVIA_*` setting (see [install.md](install.md)) is set through `config.extraEnv`.

Open the site and finish the first-run setup. Pin a release tag or an image digest in production, and [verify the image signature](install.md#verifying-a-release).

## Network policy

Egress is denied except what you allow. Set, in your values:

```yaml
networkPolicy:
  ingressFrom: # only your ingress controller
    - namespaceSelector:
        { matchLabels: { kubernetes.io/metadata.name: ingress-nginx } }
  egress:
    database:
      to: [{ ipBlock: { cidr: 10.20.0.0/24 } }]
    other: # data sources, SMTP, OIDC provider, webhooks
      - ipBlock: { cidr: 203.0.113.0/24 }
```

Kpivia also has an application-level egress filter for data sources (`KPIVIA_DATASOURCE_EGRESS_ALLOW` / `_DENY`); use both. NetworkPolicies need a CNI that enforces them (Calico, Cilium, ...).

## Scaling

Web replicas are stateless; the HPA scales them on CPU (2 to 10 by default). The worker runs River jobs and can be scaled by raising `worker.replicaCount` or enabling its autoscaler; `KPIVIA_JOBS_MAX_WORKERS` sets the concurrency per pod. Each pod uses up to `KPIVIA_DATABASE_MAX_CONNS` (default 10) connections: keep `maxReplicas * max_conns` below PostgreSQL's `max_connections`, or put PgBouncer in front.

## Storage

Uploads and file-based data sources live in `KPIVIA_DATA_DIR` (`/var/lib/kpivia`). By default it is an `emptyDir`; set `data.persistence.enabled=true` to use a PersistentVolumeClaim (use ReadWriteMany storage when running several replicas). Everything else is in PostgreSQL.

## Backup and restore

Back up two things, separately:

1. **PostgreSQL**: use your operator's continuous archiving (point-in-time recovery), or `pg_dump -Fc` on a schedule. Test restores.
2. **The encryption keyring Secret**: without it, stored data source credentials and other encrypted values are unrecoverable. Keep it in your secret manager and offline.

Restore: create the database from the backup, create the same Secrets, `helm install` (the migrate hook brings the schema to the release's version), then verify the audit chain with `kubectl exec deploy/kpivia-web -- /usr/local/bin/kpivia audit verify`.

## Upgrades

```sh
helm upgrade kpivia deploy/helm/kpivia -n kpivia --reuse-values --set image.tag=X.Y.Z
```

The migrate hook runs first. Migrations are forward-only and the server refuses to start with a schema newer or older than it expects, so take a database backup before upgrading and roll back an upgrade by restoring it. Rolling updates keep at least the current replica count available (`maxUnavailable: 0`). Read the release notes before each upgrade.

## Hardening checklist

- Namespace labelled `pod-security.kubernetes.io/enforce=restricted`.
- NetworkPolicies enforced by the CNI, `ingressFrom` and egress `to` narrowed.
- TLS at the ingress, `config.publicUrl` is `https://`, `config.trustedProxies` set to the ingress CIDRs.
- Image pinned by tag or digest and signature verified.
- Database over TLS with `verify-full`, least-privileged roles (`secrets.database.migrateExistingSecret` for a separate migration role).
- Secrets managed outside Helm values; etcd encryption at rest enabled in the cluster.
- Resource requests and limits reviewed for your workload.

See also [observability.md](observability.md) for metrics (`config.metricsPort`) and the hardening guide in `docs/compliance/` once published.

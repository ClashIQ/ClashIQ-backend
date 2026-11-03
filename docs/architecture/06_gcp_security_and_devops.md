# ExamArena — GCP Deployment, Security Architecture & DevOps

## 1. GCP Production Topology

ExamArena runs entirely on Google Cloud Platform using serverless managed components without the overhead of GKE or raw VMs.

```mermaid
flowchart TD
    subgraph Internet["Clients (Internet)"]
        MobileApp["Mobile App (Expo React Native)"]
        WebAdmin["Admin Web Dashboard"]
    end

    subgraph GCP["Google Cloud Platform (asia-south1 / Mumbai)"]
        subgraph Edge["Ingress & Edge"]
            CloudArmor["Cloud Armor\n(WAF & Rate Limiting)"]
            GLB["Global External Application Load Balancer"]
        end

        subgraph Serverless["Serverless Compute (Cloud Run)"]
            APIService["examarena-api\n(Cloud Run — REST API)\nAutoscale: 1..20"]
            WSService["examarena-ws\n(Cloud Run — WebSockets)\nAutoscale: 2..15\nTimeout: 3600s"]
            AdminService["examarena-admin\n(Cloud Run — Admin CMS)\nAutoscale: 0..5"]
        end

        subgraph VPC["Custom VPC Network"]
            VPCConnector["Serverless VPC Access Connector\n(e2-micro / 2-10 instances)"]
            
            subgraph DataSubnet["Private Data Subnet"]
                CloudSQL[("Cloud SQL for PostgreSQL 16\n(db-custom-4-16384)\nPrivate IP + Automated Backups + PITR")]
                Memorystore[("Memorystore for Redis 7\n(Standard Tier HA / 5GB)\nPrivate IP + In-Memory Replication")]
            end
        end

        subgraph StorageSec["Storage & Security"]
            GCS["Cloud Storage\n(Question Media & Assets)"]
            SecretMgr["GCP Secret Manager\n(JWT Keys, DB Credentials, Redis Auth)"]
            CloudWatch["Cloud Monitoring & Cloud Logging"]
        end
    end

    MobileApp -->|HTTPS / WSS| CloudArmor
    WebAdmin -->|HTTPS| CloudArmor
    CloudArmor --> GLB
    GLB -->|/api/*| APIService
    GLB -->|/ws| WSService
    GLB -->|/admin/*| AdminService

    APIService --> VPCConnector
    WSService --> VPCConnector
    AdminService --> VPCConnector

    VPCConnector --> CloudSQL
    VPCConnector --> Memorystore

    APIService -.-> SecretMgr
    WSService -.-> SecretMgr
    APIService -.-> GCS
    WSService -.-> CloudWatch
```

---

## 2. WebSocket Handling on Cloud Run

Cloud Run natively supports WebSockets with specific production configurations:
1. **Connection Timeout**: Set `--timeout=3600s` (60 minutes). The mobile client implements an active heartbeat every 15s and an auto-reconnect loop with exponential backoff if the 60-min connection closes.
2. **No Session Affinity Dependency**:
   - Because Cloud Run autoscales and balances connections across instances, Player A and Player B in the same battle may terminate on different Cloud Run container instances.
   - **Solution**: Cross-instance coordination is routed via **Redis Pub/Sub**. When Instance A evaluates Player A's answer, it publishes the update to Redis channel `battle:events:{battle_id}`, which Instance B receives and streams to Player B.
3. **Graceful Instance Shutdown**: Cloud Run sends `SIGTERM` 10 seconds before shutting down an instance during scale-down. The Go server traps `SIGTERM`, notifies active sockets with a `server_reconnecting` event, and flushes in-memory battle buffers to PostgreSQL.

---

## 3. Database Connection Pooling

- **Tooling**: `jackc/pgx/v5` connection pool inside Go.
- **Settings per Cloud Run container**:
  ```go
  config.MaxConns = 25
  config.MinConns = 5
  config.MaxConnLifetime = 30 * time.Minute
  config.MaxConnIdleTime = 5 * time.Minute
  ```
- With Cloud Run running up to 10 instances, peak connection count to Cloud SQL is ~250, well within Cloud SQL `db-custom-4-16384` max connections (1,000+).

---

## 4. Security Architecture

1. **Password Hashing**:
   - Uses **Argon2id** (`time=3, memory=64MB, threads=4, keyLen=32`). Resistant to GPU/ASIC cracking.
2. **JWT Dual-Token Security**:
   - Signed using **RS256 (Asymmetric RSA-2048)**. Private key stored exclusively in GCP Secret Manager; public key loaded by API instances.
   - Access tokens: 15-minute TTL.
   - Refresh tokens: 7-day TTL, stored as SHA-256 hash in PostgreSQL (`refresh_tokens`), rotated on every use with reuse detection (revokes token family if an old token is replayed).
3. **Anti-Tampering & Server Authority**:
   - Question answers are never delivered to the mobile client prior to submission.
   - Timestamps and deadlines are verified against server monotonic clocks.
   - Rating updates are calculated strictly inside database transactions on battle conclusion.
4. **Rate Limiting**:
   - Implemented via Redis Token Bucket in Go middleware:
     - Auth endpoints (`/auth/login`, `/auth/register`): 5 requests/minute per IP.
     - General APIs: 120 requests/minute per authenticated user.
     - Matchmaking join: 1 request per 3 seconds per user.

---

## 5. CI/CD Pipeline (Cloud Build)

```mermaid
flowchart LR
    Push["Git Push to 'main'"] --> LintTest["Cloud Build Step 1:\nGo Test & Migration Verification"]
    LintTest --> BuildImage["Cloud Build Step 2:\nDocker Build & Push to Artifact Registry"]
    BuildImage --> DeployRun["Cloud Build Step 3:\ngcloud run deploy --image ..."]
    DeployRun --> SmokeTest["Automated Healthcheck Probe"]
```


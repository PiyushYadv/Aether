Aether — Self-Service Deployment Platform
1. Role and objective
Act as a senior backend engineer, cloud architect, DevOps engineer and UI/UX designer.
Build a production-oriented, portfolio-ready Internal Developer Platform called Aether that allows developers to connect GitHub repositories and automatically build, test, containerize, deploy, monitor and manage their applications.
The platform should abstract the complexity of Kubernetes, CI/CD pipelines, cloud infrastructure and application deployments.
The project must demonstrate strong backend engineering, infrastructure automation, distributed systems fundamentals, reliability, observability and security.
I am a final-year computer science student targeting SDE, Backend Engineering and DevOps roles. This project must be technically impressive but also understandable and defendable during technical interviews.
Do not create a superficial dashboard with mocked deployment functionality. Implement real integrations and demonstrate working end-to-end deployment.
2. Technology stack
Frontend

* Next.js with TypeScript
* Tailwind CSS
* shadcn/ui
* TanStack Query
* Recharts
* Server-Sent Events (SSE) for live updates

Backend

* Go (Golang)
* Chi router
* PostgreSQL
* pgx and sqlc
* Redis
* Asynq for background job processing
* Kubernetes client-go
* Structured logging using slog
* OpenAPI documentation

DevOps and infrastructure

* Docker
* Docker Compose
* Kubernetes
* Kind for local Kubernetes development
* GitHub Actions for continuous integration
* GitHub Container Registry (GHCR)
* Argo CD for GitOps-based continuous delivery
* Helm for reusable application deployment templates
* Terraform for infrastructure provisioning
* AWS EKS, VPC and IAM for optional cloud deployment

Observability

* Prometheus
* Grafana
* Grafana Loki
* Alertmanager

Security

* GitHub authentication and repository authorization
* GitHub webhook signature verification
* Trivy for container vulnerability scanning
* Gitleaks for secret detection
* Kubernetes RBAC
* Secure secrets management
* Application-level authorization and audit logging

Use stable and compatible dependency versions. Pin versions wherever practical.
3. Architectural requirements
Use a modular monolith for the primary Go backend, with a separate asynchronous worker process built from the same codebase.
Do not introduce unnecessary microservices.
Organize the system into clear logical modules:

* Authentication
* GitHub integration
* Project management
* Deployment orchestration
* Pipeline management
* Environment configuration
* Kubernetes integration
* GitOps integration
* Monitoring
* Log streaming
* Notification management
* Audit logging

Use PostgreSQL as the persistent source of truth for application and deployment metadata.
Use Redis for background jobs, temporary state and event distribution.
Use Git as the source of truth for Kubernetes deployment configuration.
All normal application deployment changes should flow through GitOps. Do not allow competing controllers to modify the same application deployment configuration.
Use dependency injection, explicit interfaces for external integrations, clean error handling and appropriate separation between handlers, business logic and persistence.
4. Functional requirements
A. Authentication and workspaces
Implement:

* Sign-in with GitHub
* User profiles
* Personal workspaces
* Project ownership
* Protected API routes
* Owner, developer and viewer roles where applicable

Ensure that users cannot access projects belonging to unauthorized workspaces.
B. GitHub repository integration
Allow developers to:

* Connect a GitHub account
* Browse authorized repositories
* Select repositories and branches
* Import an existing application
* Configure automatic deployment
* Manually trigger a deployment

Prefer a GitHub App for repository access and webhooks, with minimal required permissions.
Verify all incoming webhook signatures.
Deduplicate webhook deliveries and deployment requests to prevent duplicate processing.
Never store GitHub tokens in plaintext or expose them to the frontend.
C. Application configuration
Support Dockerized applications written in:

* Go
* Java and Spring Boot
* Python and FastAPI
* Node.js
* Other languages through a user-provided Dockerfile

Initially require a Dockerfile or allow the developer to select a generated Dockerfile template.
Allow configuration of:

* Application name
* Repository
* Deployment branch
* Dockerfile path
* Build context
* Application port
* Environment variables
* Secret references
* CPU and memory requests and limits
* Minimum and maximum replica counts
* Health check endpoint

Support development, staging and production environments.
Do not attempt to support every programming language or application framework automatically in the first release.
D. Continuous integration
Implement an actual GitHub Actions workflow that:

1. Checks out the source code.
2. Runs configured application tests.
3. Performs secret scanning using Gitleaks.
4. Builds a Docker image.
5. Scans the image using Trivy.
6. Applies configurable vulnerability severity policies.
7. Publishes the successful image to GHCR.
8. Tags the image using the commit SHA.
9. Reports pipeline results back to DeployForge.
10. Triggers the GitOps update after successful validation.

Provide a repository onboarding mechanism that explains and installs the required GitHub Actions workflow with appropriate user authorization.
Use a secure mechanism to authenticate pipeline callbacks.
Never allow a failed test or failed security policy to silently proceed to production deployment.
Treat repository code and build output as untrusted. Do not execute arbitrary application build commands inside the DeployForge API server.
E. Deployment orchestration
Implement an asynchronous deployment lifecycle.
Deployment stages should include:

* Queued
* Building
* Testing
* Security scanning
* Publishing image
* Updating GitOps configuration
* Synchronizing
* Deploying
* Healthy
* Failed
* Cancelled
* Rolled back

Model and validate deployment state transitions.
Make jobs idempotent and implement appropriate retry policies with exponential backoff.
Handle duplicate events, temporary external API failures, worker crashes and interrupted deployments.
Persist timestamps, commit information, container image references, error messages and deployment history.
The API should return a deployment identifier immediately rather than blocking until the deployment finishes.
F. GitOps and Argo CD
Create a separate GitOps repository structure containing application deployment configuration.
Use reusable Helm templates to define:

* Kubernetes Deployments
* Services
* Ingress
* ConfigMaps
* Secret references
* Resource requests and limits
* Health probes
* Horizontal Pod Autoscalers

After a successful CI build, update the desired container image version in the GitOps repository.
Configure Argo CD to detect and apply those changes.
Track synchronization status and application health separately.
Use immutable image references where practical.
Do not commit plaintext secret values into the GitOps repository.
G. Kubernetes integration
Implement Kubernetes integration using client-go for authorized inspection of application state.
Support:

* Namespace-based application isolation
* Deployment status
* Pod status
* Container restart counts
* Kubernetes events
* Service discovery
* Pod logs
* Readiness and liveness probes
* Horizontal pod autoscaling
* Rolling updates

Use least-privilege Kubernetes service accounts and RBAC.
Deploy applications with appropriate resource limits and security contexts.
Avoid granting the DeployForge backend unrestricted cluster-admin access.
H. Deployment history and rollback
Maintain a complete version history for deployments.
Allow developers to inspect:

* Git commit SHA
* Commit message
* Container image version
* Deployment duration
* Pipeline status
* Deployment environment
* Deployment initiator

Implement manual rollback to a previous healthy release by updating the GitOps desired state.
Implement a configurable health-based rollback mechanism for failed deployments.
Prevent repeated rollback loops and competing deployment operations.
Distinguish between basic rolling updates and advanced canary or blue-green releases. Implement rolling updates first. Add Argo Rollouts as a later enhancement if necessary.
I. Real-time logs and deployment status
Use Server-Sent Events to stream:

* Deployment status changes
* Pipeline progress
* Available build logs
* Application logs
* Kubernetes events

Implement:

* Authenticated SSE connections
* Client reconnection
* Event identifiers where applicable
* Historical log retrieval
* Heartbeat messages
* Proper connection cleanup

Do not simulate live logs using fake timers or hardcoded output.
Clearly distinguish GitHub Actions logs from Kubernetes application logs.
If an integration only exposes logs through polling or after a workflow completes, document that limitation instead of pretending it supports instant streaming.
J. Monitoring and observability
Integrate Prometheus and Grafana.
Display real metrics when available:

* CPU usage
* Memory usage
* Pod availability
* Container restart count
* Application uptime
* Request rate
* Error rate
* Response latency
* Deployment frequency
* Deployment success rate
* Deployment duration

Document which metrics require application instrumentation.
Use Loki for centralized application logs.
Configure Alertmanager for conditions such as unhealthy applications, high resource utilization and elevated error rates.
Calculate metrics from actual measurements. Never fabricate benchmark numbers or deployment statistics.
K. Secrets and security
Implement secure handling of environment variables and secret values.
Use Kubernetes Secrets for local development with documented limitations.
For AWS deployments, provide an optional integration with AWS Secrets Manager and External Secrets Operator.
Implement:

* Input validation
* Rate limiting
* Request authorization
* Webhook signature verification
* Minimal repository permissions
* Audit logging
* Sensitive-data redaction from logs
* Secret encryption where persisted
* Container scanning
* Dependency scanning
* Network isolation where practical

Do not expose local application builds or the container runtime to untrusted users.
Document the trust boundaries of the platform.
L. Infrastructure provisioning
Use Terraform to define optional AWS infrastructure:

* VPC
* Public and private subnets
* EKS cluster
* Managed node groups
* IAM roles
* Security groups
* Container registry integration where needed

Provide reusable Terraform modules, variables and outputs.
Keep AWS-specific deployment optional.
The entire core application must be demonstrable locally using Kind without requiring a paid AWS account.
Never automatically provision paid cloud infrastructure without explicit user approval.
Include infrastructure teardown instructions and explain potential AWS costs.
5. Frontend design requirements
Build a polished, professional developer-focused SaaS dashboard.
Use a dark-first interface with a graphite background, restrained accent colors, clear typography and subtle transitions.
The design should be original rather than a direct copy of another deployment platform.
Create the following pages:

1. Landing page
2. Authentication page
3. Workspace overview
4. Repository import page
5. Project overview
6. Deployment history
7. Individual deployment details
8. Live logs
9. Application metrics
10. Environment configuration
11. Infrastructure overview
12. Security and vulnerability reports
13. Workspace settings

Project overview should display:

* Current deployed version
* Health status
* Deployment URL
* Active environment
* Latest commit
* Running replicas
* Recent deployments
* Key resource metrics

Deployment details should show a clearly structured pipeline with stage-specific status, duration, logs and errors.
Implement responsive layouts, loading states, empty states, error boundaries and actionable error messages.
Every visible control should perform its advertised functionality.
Do not use hardcoded operational data. If infrastructure is unavailable, display an appropriate disconnected or unavailable state.
6. Repository structure
Use a monorepo organized approximately as follows:

```
deployforge/
├── apps/
│   └── web/
├── backend/
│   ├── cmd/
│   │   ├── api/
│   │   └── worker/
│   ├── internal/
│   │   ├── auth/
│   │   ├── github/
│   │   ├── projects/
│   │   ├── deployments/
│   │   ├── pipeline/
│   │   ├── gitops/
│   │   ├── kubernetes/
│   │   ├── monitoring/
│   │   ├── events/
│   │   └── database/
│   ├── migrations/
│   └── tests/
├── infrastructure/
│   ├── terraform/
│   ├── kubernetes/
│   ├── helm/
│   └── argocd/
├── examples/
│   ├── go-api/
│   └── python-api/
├── scripts/
├── docs/
├── .github/workflows/
├── docker-compose.yml
├── Makefile
├── .env.example
└── README.md
```

Host application desired-state configurations in a separate GitOps repository or a clearly isolated local demonstration equivalent.
Adjust the directory structure if justified, and document architectural decisions.
7. Testing requirements
Implement:

* Go unit tests
* Deployment state machine tests
* Webhook signature verification tests
* Webhook deduplication tests
* Authorization tests
* Background job retry tests
* PostgreSQL integration tests
* Kubernetes integration tests where practical
* Frontend component tests
* End-to-end deployment tests
* Rollback tests

Provide two sample containerized applications.
Demonstrate the following scenarios:

1. Successful application deployment.
2. New GitHub commit triggering redeployment.
3. Failed application tests preventing deployment.
4. Vulnerability policy blocking an unsafe image.
5. Duplicate webhook not creating duplicate deployments.
6. Worker restart without losing deployment history.
7. Broken application failing readiness checks.
8. Successful rollback to the previous version.
9. Pod failure followed by Kubernetes recovery.
10. Autoscaling under controlled load.

Use reproducible load testing with k6 or a similar tool.
Report measured performance and reliability results.
8. Implementation phases
Phase 1 — Foundation

* Repository setup
* Go backend
* Next.js frontend
* PostgreSQL and Redis
* Authentication
* Project management
* Docker Compose

Phase 2 — CI pipeline

* GitHub integration
* Repository onboarding
* Webhooks
* Background job processing
* GitHub Actions workflow
* Docker builds
* GHCR publishing

Phase 3 — Continuous delivery

* Local Kind cluster
* Kubernetes manifests
* Helm charts
* Argo CD
* GitOps configuration updates
* Real application deployment

Phase 4 — Deployment management

* Deployment state machine
* Deployment history
* SSE updates
* Actual log retrieval
* Health checks
* Rollback

Phase 5 — Observability and reliability

* Prometheus
* Grafana
* Loki
* Alertmanager
* Autoscaling
* Load testing

Phase 6 — Security and cloud

* Trivy
* Gitleaks
* RBAC
* Audit logging
* Secrets management
* Terraform AWS infrastructure

Basic authentication, authorization and secure credential handling must be implemented from the beginning, not deferred until Phase 6.
Phase 7 — Final polish

* Frontend refinement
* Integration testing
* Performance benchmarking
* Architecture documentation
* Deployment instructions
* Interview preparation guide

9. Definition of done
The core MVP is complete only when a real GitHub repository can be onboarded, built, tested, containerized and deployed to a local Kubernetes cluster through a GitOps workflow.
A new commit must trigger an actual redeployment.
The dashboard must reflect genuine deployment state.
Failed builds must be visible and must not deploy.
A previous deployment must be recoverable through rollback.
AWS deployment is a separate optional milestone, not a requirement for validating the local MVP.
10. Documentation and interview readiness
Create the following documentation:

* README.md
* docs/ARCHITECTURE.md
* docs/SYSTEM_DESIGN.md
* docs/DEPLOYMENT_FLOW.md
* docs/DATABASE_DESIGN.md
* docs/API_REFERENCE.md
* docs/CI_CD.md
* docs/KUBERNETES.md
* docs/GITOPS.md
* docs/AWS_INFRASTRUCTURE.md
* docs/SECURITY.md
* docs/TRADE_OFFS.md
* docs/TROUBLESHOOTING.md
* docs/BENCHMARKS.md
* docs/INTERVIEW_GUIDE.md
* docs/IMPLEMENTATION_PROGRESS.md

Include Mermaid diagrams for:

* Overall architecture
* CI/CD pipeline
* Deployment sequence
* Deployment state machine
* Database relationships
* GitOps reconciliation
* Authentication flow
* Infrastructure topology
* Failure recovery

The interview guide must explain each technology from fundamentals, why it was chosen, how it is used internally, alternatives, trade-offs and likely interview questions.
Explain how DeployForge could hypothetically scale to thousands of applications while clearly distinguishing implemented functionality from future architectural extensions.
11. Development instructions
Before writing code:

1. Produce a detailed implementation plan.
2. Explain the architectural decisions.
3. Identify required external credentials and manual setup.
4. Define the database schema and API contracts.
5. Establish the deployment state machine.
6. Identify security risks and infrastructure dependencies.

Then implement the project incrementally.
At the end of every phase:

* Run relevant tests.
* Verify that the implemented features actually work.
* Fix discovered errors.
* Update implementation progress.
* Document architectural decisions.
* Explain the new components in beginner-friendly language.
* List relevant interview questions.

Maintain runnable code throughout development.
Do not generate the entire codebase blindly in one pass.
Do not overengineer the project with unnecessary microservices or technologies.
Do not leave core functionality as TODOs or empty placeholder implementations.
Do not claim any feature works unless it was implemented and verified.
Ask for missing credentials or permissions only when required. Never invent credentials or provision paid resources without approval.
Begin by designing the complete architecture and implementation plan, then proceed with Phase 1.

Replace DeployForge name with Aether whenever required
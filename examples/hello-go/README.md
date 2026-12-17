# hello-go

The demo application for Aether: a small Go HTTP service.

| Path | Answer |
|---|---|
| `GET /` | `{"message": "Hello from Aether, v2!", "version": "<commit sha>", "host": "<pod name>"}` |
| `GET /healthz` | `{"status": "ok"}`: Kubernetes uses this to decide if a pod is ready |

```bash
go test ./...                                   # what the workflow's test job runs
docker build --build-arg VERSION=dev -t hello-go .
docker run --rm -p 8080:8080 hello-go
```

## Use it with Aether

1. Create a new GitHub repository and copy this folder's contents into it (the files at the
   repository root: `main.go`, `main_test.go`, `go.mod`, `Dockerfile`, `.dockerignore`).
2. In Aether, create a project for that repository (port `8080`, test command `go test ./...`).
3. Open the project's **Build workflow** panel, and commit the file it shows as
   `.github/workflows/aether.yml`.
4. Push. Within about 20 seconds the build appears in Aether as **Building**, then **Built**
   (image pushed to `ghcr.io/<you>/<repo>:<commit sha>`) or **Failed** with the reason.

To see the safety rule in action, break a test (change the expected message in `main_test.go`)
and push: the test job fails, the build job never runs, and Aether shows
"Tests failed, so no image was built."

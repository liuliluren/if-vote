.PHONY: all build clean proto test test-cover \
	docker-build docker-up docker-down \
	kind-create-cluster kind-delete-cluster kind-load-images \
	k8s-create-ns k8s-deploy k8s-delete k8s-status k8s-logs \
	kind-bootstrap kind-deploy kind-destroy \
	run-local help


# ============================================================
# Variables
# ============================================================
NAMESPACE ?= voting-system
KIND_CLUSTER_NAME ?= voting-cluster
HTTPSERVER_IMAGE ?= if-voting/httpserver:latest
GRPCSERVER_IMAGE ?= if-voting/grpcserver:latest
K8S_DEPLOY_DIR ?= deploy/k8s

# ============================================================
# Default target
# ============================================================
all: proto build

# ============================================================
# Help
# ============================================================
help:
	@echo "============================================================"
	@echo "  Voting System - Makefile"
	@echo "============================================================"
	@echo ""
	@echo "--- Development ---"
	@echo "  proto          - Generate protobuf code"
	@echo "  build          - Build all binaries to release/"
	@echo "  clean          - Clean build artifacts"
	@echo "  test           - Run tests"
	@echo "  test-cover     - Run tests with coverage"
	@echo ""
	@echo "--- Docker ---"
	@echo "  docker-build   - Build Docker images"
	@echo "  docker-up      - Start with docker-compose"
	@echo "  docker-down    - Stop docker-compose"
	@echo ""
	@echo "--- Kind Cluster (Local K8s) ---"
	@echo "  kind-create-cluster  - Create a local Kind cluster (3 nodes)"
	@echo "  kind-delete-cluster  - Delete the Kind cluster"
	@echo "  kind-load-images     - Build & load Docker images into Kind"
	@echo ""
	@echo "--- Kubernetes Deploy ---"
	@echo "  k8s-create-ns  - Create the '$(NAMESPACE)' namespace"
	@echo "  k8s-deploy     - Deploy all services to K8s"
	@echo "  k8s-delete     - Delete all services from K8s"
	@echo "  k8s-status     - Show pod/service status"
	@echo "  k8s-logs       - Tail logs from all pods"
	@echo ""
	@echo "--- Kind Cluster One-Click ---"
	@echo "  kind-bootstrap - Bootstrap: create cluster + ns + build + load + deploy (first time)"
	@echo "  kind-deploy    - Redeploy: rebuild images + reload + re-apply K8s resources (code changes)"
	@echo "  kind-destroy   - Full teardown: delete all K8s resources + cluster"

	@echo ""
	@echo "--- Local Run (no K8s) ---"
	@echo "  run-local      - Run services locally (requires Redis)"
	@echo ""

# ============================================================
# Protobuf
# ============================================================
proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		pkg/proto/vote.proto

# ============================================================
# Build
# ============================================================
build: proto
	GOOS=linux GOARCH=amd64 go build -o release/httpserver ./cmd/httpserver
	GOOS=linux GOARCH=amd64 go build -o release/grpcserver ./cmd/grpcserver


clean:
	rm -rf release/
	rm -f coverage.out coverage.html
	go clean

# ============================================================
# Test
# ============================================================

# Start a standalone Redis container for testing (independent of K8s cluster)
test-redis-start:
	@echo ">>> Starting Redis container for testing..."
	@docker rm -f voting-test-redis 2>/dev/null || true
	@docker run -d --name voting-test-redis -p 16379:6379 redis:7-alpine > /dev/null
	@sleep 2
	@echo ">>> Redis test container ready on localhost:16379."

# Stop and remove the test Redis container
test-redis-stop:
	@echo ">>> Stopping Redis test container..."
	@docker rm -f voting-test-redis 2>/dev/null || true
	@echo ">>> Redis test container removed."

# Run tests (starts a dedicated Redis container, runs tests, then cleans up)
# Note: Exclude cmd/ packages (main packages) and pkg/proto (generated code) from testing
test: test-redis-start
	@echo ">>> Running tests..."
	REDIS_ADDR=localhost:16379 REDIS_DB=1 go test -v -race -count=1 \
		./internal/... ./pkg/redisutil/... ./pkg/metrics/... 2>&1; \
		EXIT_CODE=$$?; \
		$(MAKE) test-redis-stop; \
		exit $$EXIT_CODE

# Run tests with coverage (starts a dedicated Redis container, runs tests, then cleans up)
# Note: Exclude cmd/ packages (main packages) and pkg/proto (generated code) from testing
test-cover: test-redis-start
	@echo ">>> Running tests with coverage..."
	REDIS_ADDR=localhost:16379 REDIS_DB=1 go test -v -race -count=1 -coverprofile=coverage.out \
		./internal/... ./pkg/redisutil/... ./pkg/metrics/... 2>&1; \
		EXIT_CODE=$$?; \
		go tool cover -func=coverage.out 2>&1; \
		$(MAKE) test-redis-stop; \
		exit $$EXIT_CODE

# ============================================================
# Docker
# ============================================================
docker-build: build
	@echo ">>> Building Docker images from release/ binaries..."
	docker build -t $(HTTPSERVER_IMAGE) -f build/httpserver/Dockerfile .
	docker build -t $(GRPCSERVER_IMAGE) -f build/grpcserver/Dockerfile .
	@echo ">>> Docker images built successfully."



docker-up:
	docker-compose up -d --build

docker-down:
	docker-compose down

# ============================================================
# Kind Cluster Management
# ============================================================
kind-create-cluster:
	@echo ">>> Creating Kind cluster '$(KIND_CLUSTER_NAME)'..."
	kind create cluster --config $(K8S_DEPLOY_DIR)/kind-cluster.yaml
	@echo ">>> Cluster created. Checking nodes..."
	@kubectl get nodes

kind-delete-cluster:
	@echo ">>> Deleting Kind cluster '$(KIND_CLUSTER_NAME)'..."
	kind delete cluster --name $(KIND_CLUSTER_NAME)
	@echo ">>> Cluster deleted."

kind-load-images: docker-build
	@echo ">>> Removing old images from Kind nodes (if any)..."
	@-for node in $$(kind get nodes --name $(KIND_CLUSTER_NAME) 2>/dev/null); do \
		docker exec $$node crictl rmi docker.io/$(HTTPSERVER_IMAGE) 2>/dev/null || true; \
		docker exec $$node crictl rmi docker.io/$(GRPCSERVER_IMAGE) 2>/dev/null || true; \
	done
	@echo ">>> Loading Docker images into Kind cluster..."
	@kind load docker-image $(HTTPSERVER_IMAGE) --name $(KIND_CLUSTER_NAME)
	@kind load docker-image $(GRPCSERVER_IMAGE) --name $(KIND_CLUSTER_NAME)
	@echo ">>> Images loaded successfully."


# ============================================================
# Kubernetes Deploy
# ============================================================
k8s-create-ns:
	@echo ">>> Creating namespace '$(NAMESPACE)'..."
	@kubectl create namespace $(NAMESPACE) --dry-run=client -o yaml | kubectl apply -f -
	@echo ">>> Namespace '$(NAMESPACE)' is ready."

k8s-deploy: k8s-create-ns
	@echo ">>> Deploying Redis..."
	@kubectl apply -f $(K8S_DEPLOY_DIR)/redis-deployment.yaml
	@echo ">>> Waiting for Redis to be ready..."
	@kubectl wait --for=condition=ready pod -l app=redis -n $(NAMESPACE) --timeout=120s || true
	@echo ""
	@echo ">>> Deploying gRPC Server..."
	@kubectl apply -f $(K8S_DEPLOY_DIR)/grpcserver-deployment.yaml
	@echo ">>> Waiting for gRPC Server pods to be ready..."
	@kubectl wait --for=condition=ready pod -l app=grpcserver -n $(NAMESPACE) --timeout=120s || true
	@echo ""
	@echo ">>> Deploying HTTP Server..."
	@kubectl apply -f $(K8S_DEPLOY_DIR)/httpserver-deployment.yaml
	@echo ">>> Waiting for HTTP Server pods to be ready..."
	@kubectl wait --for=condition=ready pod -l app=httpserver -n $(NAMESPACE) --timeout=120s || true
	@echo ""
	@echo ">>> All services deployed. Checking status..."
	@kubectl get all -n $(NAMESPACE)
	@echo ""
	@echo "============================================================"
	@echo "  Deployment complete!"
	@echo "  Access the Web UI at: http://localhost:8200"
	@echo "============================================================"

k8s-delete:
	@echo ">>> Deleting all resources from namespace '$(NAMESPACE)'..."
	@kubectl delete -f $(K8S_DEPLOY_DIR)/httpserver-deployment.yaml --ignore-not-found
	@kubectl delete -f $(K8S_DEPLOY_DIR)/grpcserver-deployment.yaml --ignore-not-found
	@kubectl delete -f $(K8S_DEPLOY_DIR)/redis-deployment.yaml --ignore-not-found
	@echo ">>> Resources deleted."

k8s-status:
	@echo ">>> Pods:"
	@kubectl get pods -n $(NAMESPACE) -o wide
	@echo ""
	@echo ">>> Services:"
	@kubectl get svc -n $(NAMESPACE)
	@echo ""
	@echo ">>> Deployments:"
	@kubectl get deployments -n $(NAMESPACE)

k8s-logs:
	@echo ">>> Tailing logs from all pods in namespace '$(NAMESPACE)'..."
	@kubectl logs -n $(NAMESPACE) -l app=httpserver --tail=50 --follow &
	@kubectl logs -n $(NAMESPACE) -l app=grpcserver --tail=50 --follow &
	@kubectl logs -n $(NAMESPACE) -l app=redis --tail=50 --follow
	@wait

# ============================================================
# Kind Cluster One-Click Operations
# ============================================================

## kind-bootstrap: 首次初始化（创建集群 + 命名空间 + 构建镜像 + 加载 + 部署）
kind-bootstrap: kind-create-cluster k8s-create-ns kind-load-images k8s-deploy
	@echo "============================================================"
	@echo "  Kind cluster bootstrap complete!"
	@echo "  Web UI: http://localhost:8200"
	@echo "============================================================"

## kind-deploy: 代码变更后重新部署（重新构建镜像 + 重新加载 + 重新 apply）
## 不会重建集群和命名空间，仅更新业务代码
kind-deploy: kind-load-images k8s-deploy
	@echo "============================================================"
	@echo "  Redeploy complete! (cluster and namespace preserved)"
	@echo "  Web UI: http://localhost:8200"
	@echo "============================================================"

## kind-destroy: 完全销毁（删除 K8s 资源 + 删除集群）
kind-destroy: k8s-delete kind-delete-cluster
	@echo "============================================================"
	@echo "  Full teardown complete."
	@echo "============================================================"


# ============================================================
# Local Run (requires Redis on localhost:6379)
# ============================================================
run-local:
	@echo ">>> Starting gRPC server..."
	REDIS_ADDR=localhost:6379 go run ./cmd/grpcserver &
	@sleep 2
	@echo ">>> Starting HTTP server..."
	REDIS_ADDR=localhost:6379 GRPC_SERVER_ADDR=localhost:50051 go run ./cmd/httpserver

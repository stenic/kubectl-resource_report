#!/usr/bin/env bash
set -euo pipefail

cluster="resource-report-test-$$"
kubeconfig="$(mktemp)"
cleanup() {
  kind delete cluster --name "$cluster" || true
  rm -f "$kubeconfig"
}
trap cleanup EXIT
export KUBECONFIG="$kubeconfig"
kind create cluster --name "$cluster" --wait 120s
kubectl apply -f https://github.com/kubernetes-sigs/metrics-server/releases/download/v0.8.0/components.yaml
kubectl -n kube-system patch deployment metrics-server --type=json -p='[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
kubectl -n kube-system rollout status deployment/metrics-server --timeout=180s
kubectl create namespace report-test
kubectl -n report-test apply -f - <<'MANIFEST'
apiVersion: v1
kind: Pod
metadata:
  name: report-fixture
spec:
  containers:
    - name: fixture
      image: registry.k8s.io/pause:3.10
      resources:
        requests:
          cpu: 250m
          memory: 1Gi
        limits:
          cpu: 500m
          memory: 2Gi
MANIFEST
kubectl -n report-test wait --for=condition=Ready pod/report-fixture --timeout=180s
for attempt in $(seq 1 36); do
  if kubectl -n report-test top pod report-fixture >/dev/null 2>&1; then break; fi
  if [ "$attempt" = 36 ]; then echo 'metrics did not become available' >&2; exit 1; fi
  sleep 5
done
binary="$(mktemp -d)"
trap 'rm -rf "$binary"; cleanup' EXIT
go build -o "$binary/kubectl-resource_report" .
output="$($binary/kubectl-resource_report -n report-test)"
printf '%s\n' "$output"
for expected in report-fixture 250m 500m 1.0GiB 2.0GiB; do
  if [[ "$output" != *"$expected"* ]]; then echo "missing expected output: $expected" >&2; exit 1; fi
done
output="$($binary/kubectl-resource_report -A)"
[[ "$output" == *report-test* && "$output" == *report-fixture* ]]

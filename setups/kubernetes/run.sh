#!/bin/sh
# Kubernetes in Docker (kind), one node, two replicas, rolling update.
#   kubernetes-rolling        no shutdown delay
#   kubernetes-rolling-delay  the same with a 5 s preStop sleep
# Needs kind and kubectl on the PATH.
. "$(dirname "$0")/../lib.sh"
cd "$(dirname "$0")"
build

cluster=${PREFIX}kind
export KUBECONFIG=$PWD/.kubeconfig # keep ~/.kube/config out of it
trap 'kind delete cluster --name "$cluster"' EXIT
sed "s/PORT/$PORT/" kind.yaml | kind create cluster --name "$cluster" --config -
kind load docker-image "$IMAGE" --name "$cluster"

sed "s/IMAGE/$IMAGE/" demo.yaml | kubectl apply -f -
kubectl rollout status deployment/demo
roll="kubectl rollout restart deployment/demo && kubectl rollout status deployment/demo"

SOFTWARE="$(kind version | cut -d' ' -f1-2), Kubernetes $(kubectl get nodes -o jsonpath='{.items[0].status.nodeInfo.kubeletVersion}')"
measure kubernetes-rolling sh -c "$roll"

kubectl patch deployment demo --patch-file delay.yaml
kubectl rollout status deployment/demo
measure kubernetes-rolling-delay sh -c "$roll"

#!/usr/bin/env bash

set -e
NAMESPACE=${NAMESPACE:-"habana-ai-operator"}
TIMEOUT=${TIMEOUT:-"600s"}
DS_LIST=(habana-ai-driver habana-ai-device-plugin habana-ai-runtime)
get_ds() {
	kubectl get ds -n ${NAMESPACE} -o jsonpath='{.items[*].metadata.name}'
}

get_jobs() {
	kubectl get jobs -n ${NAMESPACE} -o jsonpath='{.items[*].metadata.name}'
}

kubectl wait clusterpolicy/habana-ai --for=condition=Ready -n ${NAMESPACE} --timeout ${TIMEOUT}

make test-operator

for job in $(get_jobs); do
	kubectl wait --for=condition=complete job/$job -n ${NAMESPACE} --timeout ${TIMEOUT}
done

hugepage=$(kubectl describe node | grep hugepages-2Mi | head -n 1 | awk '{print $NF}')

if [ "${hugepage}" != "15554Mi" ]
then
    echo "Hugepage is not what expected"
	exit 1
fi
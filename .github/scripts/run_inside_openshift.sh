#!/usr/bin/bash -e

MAKE_JOB_NAME=${MAKE_JOB_NAME:-make-command}
MAKE_JOB_NAMESPACE=${MAKE_JOB_NAMESPACE:-default}
MAKE_JOB_TIMEOUT=${TIMEOUT:-7200s}
OSTREE_VERSION=$(awk -F'=' '$1=="OSTREE_VERSION" {print $2}' /usr/lib/os-release | tr -d '"' | tr -d "'")
MAKE_COMMAND_IMAGE=$(kubectl get imagestream -n openshift driver-toolkit -o json | jq -r ".spec.tags[] | select(.name==\"${OSTREE_VERSION}\") | .from.name")
IMAGE=${IMAGE:-$MAKE_COMMAND_IMAGE}
COMMAND="$1"
ENV=""
for ENV_VAR in ARTIFACTORY_SERVER ARTIFACTORY_DOCKER_REPO ARTIFACTORY_TEST_IMAGE IMG_NAME VERSION NAMESPACE TIMEOUT YQ_URL OPERATOR_SDK_URL HTTP_PROXY HTTPS_PROXY NO_PROXY http_proxy https_proxy no_proxy; do
  if [ -n "${!ENV_VAR}" ]; then
    ENV="$ENV
            - name: ${ENV_VAR}
              value: ${!ENV_VAR}"
  fi
done
if [ -z ENV ]; then
  ENV="{}"
fi

cat << EOF > ${MAKE_JOB_NAME}.yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: ${MAKE_JOB_NAME}
  namespace: ${MAKE_JOB_NAMESPACE}
spec:
  template:
    spec:
      restartPolicy: Never
      containers:
        - name: ${MAKE_JOB_NAME}
          image: ${IMAGE}
          volumeMounts:
            - name: repo
              mountPath: /habana-ai-operator
            - name: kubectl
              mountPath: /usr/bin/kubectl
            - name: kubeconfig
              mountPath: /root/.kube/config
            - name: etc-hosts
              mountPath: /etc/hosts
          workingDir: /habana-ai-operator
          command: ['bash', '-c']
          args:
            - |
              git config --global --add safe.directory /habana-ai-operator
              sed -i 's/sudo //' .github/scripts/setup.sh
              bash .github/scripts/setup.sh
              ${COMMAND}
          env: ${ENV}
          securityContext:
            privileged: true
      volumes:
        - name: repo
          hostPath:
            path: ${PWD}
            type: Directory
        - name: kubectl
          hostPath:
            path: /usr/bin/kubectl
            type: File
        - name: kubeconfig
          hostPath:
            path: ${HOME}/.kube/config
            type: File
        - name: etc-hosts
          hostPath:
            path: /etc/hosts
            type: File
EOF

kubectl apply -f ${MAKE_JOB_NAME}.yaml

# Wait for pod to be created and get its name
echo "Waiting for pod to be created..."
for i in {1..30}; do
  POD_NAME=$(kubectl get pods -n ${MAKE_JOB_NAMESPACE} -l job-name=${MAKE_JOB_NAME} -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
  if [ -n "${POD_NAME}" ]; then
    echo "Pod ${POD_NAME} created"
    break
  fi
  sleep 2
done

if [ -z "${POD_NAME}" ]; then
  echo "ERROR: Pod was not created within 60 seconds"
  kubectl describe job/${MAKE_JOB_NAME} -n ${MAKE_JOB_NAMESPACE}
  exit 1
fi

# Wait for pod to start running and stream logs
echo "Waiting for pod to start running..."
kubectl wait --for=condition=Ready pod/${POD_NAME} -n ${MAKE_JOB_NAMESPACE} --timeout=300s || true

# Stream logs in the background
echo "Streaming logs from pod ${POD_NAME}..."
kubectl logs -f ${POD_NAME} -n ${MAKE_JOB_NAMESPACE} &
LOGS_PID=$!

# Wait for job to complete
kubectl wait --for=condition=complete job/${MAKE_JOB_NAME} --namespace ${MAKE_JOB_NAMESPACE} --timeout=${MAKE_JOB_TIMEOUT}
JOB_STATUS=$?

# Stop log streaming
kill ${LOGS_PID} 2>/dev/null || true
wait ${LOGS_PID} 2>/dev/null || true

# Check if job succeeded or failed
if [ ${JOB_STATUS} -ne 0 ]; then
  echo "ERROR: Job failed or timed out"
  kubectl describe job/${MAKE_JOB_NAME} -n ${MAKE_JOB_NAMESPACE}
  kubectl logs ${POD_NAME} -n ${MAKE_JOB_NAMESPACE} --tail=100
  exit 1
fi

echo "Job completed successfully"

#!/usr/bin/env bash

# Define namespaces and output directory
NAMESPACES="${NAMESPACE:-habana-ai-operator}"
OUTPUT_DIR="output"

# Function to generate Helm template and save to a file
helm_chart() {
    echo "Generating Helm chart template..."
    helm template habana-ai-operator ./helm &> "${OUTPUT_DIR}/chart.yaml"
}

# Function to check and remove empty files
remove_if_empty() {
    local file=$1
    if [ ! -s "$file" ]; then
        echo "Removing empty file: $file"
        rm "$file"
    fi
}

# Function to fetch logs for all containers and init containers in all pods of a namespace
kubernetes_logs() {
    local namespace=$1
    echo "Fetching logs for namespace: ${namespace}"

    # Get all pod names
    local pods
    pods=$(kubectl get pods -n "${namespace}" -o jsonpath='{.items[*].metadata.name}')

    # Iterate over each pod
    for pod in ${pods}; do
        # Get all regular container names for the current pod
        local containers
        containers=$(kubectl get pod "${pod}" -n "${namespace}" -o jsonpath='{.spec.containers[*].name}')
        for container in ${containers}; do
            local log_file="${OUTPUT_DIR}/${namespace}_${pod}_${container}.log"
            echo "Fetching logs for pod: ${pod}, container: ${container} in namespace: ${namespace}"
            kubectl logs -n "${namespace}" "${pod}" "${container}" &> "$log_file"

            # Remove the log file if it is empty
            remove_if_empty "$log_file"
        done

        # Get all init container names for the current pod
        local init_containers
        init_containers=$(kubectl get pod "${pod}" -n "${namespace}" -o jsonpath='{.spec.initContainers[*].name}')
        for init_container in ${init_containers}; do
            local init_log_file="${OUTPUT_DIR}/${namespace}_${pod}_${init_container}.log"
            echo "Fetching logs for pod: ${pod}, init container: ${init_container} in namespace: ${namespace}"
            kubectl logs -n "${namespace}" "${pod}" -c "${init_container}" &> "$init_log_file"

            # Remove the init container log file if it is empty
            remove_if_empty "$init_log_file"
        done
    done

    # Save events for the namespace
    local events_file="${OUTPUT_DIR}/${namespace}_events.log"
    echo "Fetching events for namespace: ${namespace}"
    kubectl get events -n "${namespace}" --sort-by='.lastTimestamp' &> "$events_file"

    # Remove the events file if it is empty
    remove_if_empty "$events_file"
}

# Main function
main() {
    # Clean up output directory if it exists, then recreate it
    [ -d "${OUTPUT_DIR}" ] && rm -rf "${OUTPUT_DIR}"
    mkdir -p "${OUTPUT_DIR}"

    # Generate Helm chart template
    helm_chart

    # Fetch logs for each namespace
    for namespace in ${NAMESPACES}; do
        kubernetes_logs "${namespace}"
    done
}

# Execute the main function
main
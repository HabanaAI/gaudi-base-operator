#!bin/bash
BRANCH=$1
if [ "${BRANCH}" != "master" ]; then
    git ls-remote --exit-code --heads origin $BRANCH
    EXIT_CODE=$?
    if [ $EXIT_CODE -eq 0 ]; then
        echo "Branch $BRANCH already exists"
    else
        major_minor=$(echo $BRANCH | cut -d'.' -f1-2)
        patch=$(echo $BRANCH | cut -d'.' -f3)
        if [ "${patch}" == "0" ]; then
            echo "Creating new branch $BRANCH from master"
            git checkout master
        else
            echo "Creating new branch $BRANCH from previous patch version"
            previous_patch=$((${patch} - 1))
            prevoius_branch="${major_minor}.${previous_patch}"
            git checkout ${prevoius_branch}
        fi
        echo "Creating new branch $BRANCH"
        git checkout -b $BRANCH
        git push --set-upstream origin $BRANCH
    fi
fi

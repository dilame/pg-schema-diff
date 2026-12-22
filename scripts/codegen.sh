#!/bin/sh

docker build -t pgmp-code-gen-runner -f ./build/Dockerfile.codegen .
docker run --rm -v $(pwd):/pgmp -w /pgmp  pgmp-code-gen-runner

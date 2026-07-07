#!/usr/bin/env bash

set -e 

pushd utils/reset_passwords
go build -o ../../build/reset_passwords
popd

pushd utils/depositer
go build -o ../../build/depositer_exe
popd

pushd utils/subscriber_sync
go build -o ../../build/subscriber_sync_exe
popd

pushd utils/seed
go build -o ../../build/seed_exe
popd

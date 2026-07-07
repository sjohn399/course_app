#!/bin/bash

set -e 

pushd /opt/tu_course_app
./build/subscriber_sync
popd

#!/bin/bash
set -e
pushd ~/personal/tu-pwa-poc

HOST=$1
START=$2
USERNAME=ubuntu
KEY_PATH=creds/Theory_Underground_Prod.pem

echo "=============================================="
echo "Building....."
GOOS=linux GOARCH=amd64 go build -o build/server_linux

pushd subscriber_sync
GOOS=linux GOARCH=amd64 go build -o ../sync_subscribers
popd

echo "Syncing..."
echo $KEY_PATH
rsync -avz -e "ssh -i $KEY_PATH" . $USERNAME@$HOST:/opt/tu_course_app/ --no-perms --omit-dir-times --exclude-from=./rsync_exclude_list.txt

echo "Starting..."

if [[ $START == "start" ]]; then
	ssh -i $KEY_PATH $USERNAME@$HOST "cd /opt/tu_course_app && export ENV=prod pm2 start ./build/server_linux --name=TU_COURSE_APP"
else
	ssh -i $KEY_PATH $USERNAME@$HOST "pm2 restart TU_COURSE_APP"
fi

echo "=============================================="
echo "SUCCESS!!!"
echo "=============================================="
popd



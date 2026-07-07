#!/bin/bash
set -e
pushd ~/personal/tu-pwa-poc

HOST=$1
USERNAME=ubuntu
KEY_PATH=creds/Theory_Underground_Prod.pem

echo "==========================="
echo "Installing node and npm..."
echo "==========================="

ssh -i $KEY_PATH $USERNAME@$HOST "sudo apt update && \
sudo curl -fsSL https://deb.nodesource.com/setup_23.x -o nodesource_setup.sh && \
sudo -E bash nodesource_setup.sh && \
sudo apt-get install -y nodejs"

echo "==========================="
echo "Installing nginx, pm2, sqlite3, and go"
echo "==========================="

ssh -i $KEY_PATH $USERNAME@$HOST "sudo apt update && \
	sudo apt-get install nodejs && \
	sudo apt-get install nginx && sudo npm install pm2 -g
	sudo apt install golang-go &&
	sudo apt install sqlite3"

echo "==========================="
echo "Creating folders and setting permissions..."
echo "==========================="

ssh -i $KEY_PATH $USERNAME@$HOST \
"sudo mkdir -p /opt/tu_course_app &&\
 sudo mkdir -p /opt/logs &&\
 sudo chmod 777 /opt/tu_course_app &&\
 sudo chmod 777 /opt/logs &&\
 sudo chmod 777 /etc/nginx/conf.d"


echo "==========================="
echo "Uploading nginx configuration and starting web server..."
echo "==========================="

scp -i $KEY_PATH tu.conf $USERNAME@$HOST:/etc/nginx/conf.d/tu.conf
ssh -i $KEY_PATH $USERNAME@$HOST "sudo nginx -s reload"

echo "==========================="
echo "Enabling cron"
echo "==========================="

ssh -i $KEY_PATH $USERNAME@$HOST "sudo nginx -s reload && "

echo "==========================="
echo "Deploying..."
echo "==========================="

./deploy.sh $HOST "start"

popd

echo "==========================="
echo "SUCCESS!!!!!"
echo "==========================="


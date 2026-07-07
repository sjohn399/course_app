mkdir build &> /dev/null
set -e

SEED_MODE=$1

echo $SEED_MODE

case $SEED_MODE in
	p)
	echo production
	 rm tu.db && rm tu.db-shm && rm tu.db-wal
	
	 echo "Copying production database..."
	 fly sftp get /data/tu.db tu.db
	 pushd utils/reset_passwords
	 go build -o ../../reset_passwords_exe
	 popd
	 chmod +x reset_passwords_exe
	 ./reset_passwords_exe
	 rm reset_passwords_exe

	 echo "Complete!"
	 exit 0
	;;
	pc)
	 rm tu.db && rm tu.db-shm && rm tu.db-wal
	
	 echo "Copying production database..."
	 fly sftp get /data/tu.db tu.db

	 echo "Complete!"
	 exit 0
	;;
  s)
		echo "Seeding..."
		rm tu.db && rm tu.db-shm && rm tu.db-wal

		sqlite3 tu.db < sqlite/init.sql

		pushd utils/seed
		go build -o ../../seed_exe
		popd
		chmod +x seed_exe
		./seed_exe
		rm seed_exe
	;;
	d)
		echo "Starting server with hot reload..."
		mkdir -p build
		export PATH=$PATH:$(go env GOPATH)/bin
		air
		exit 0
	;;
	*)
	;;
esac

GOOS=linux GOARCH=amd64 go build -o build/server_linux
GOOS=darwin GOARCH=arm64 go build -o build/server_mac

echo "Starting server...."
export ENV=dev && ./build/server_mac

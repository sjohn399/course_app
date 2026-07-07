#!/bin/bash
set -e

# Ensure /data directory exists
mkdir -p /data

# Initialize database if it doesn't exist
if [ ! -f "/data/tu.db" ]; then
    echo "Database not found. Initializing..."

    # Create database from init script
    sqlite3 /data/tu.db < /app/sqlite/init.sql

    # Run seed if seed executable exists
    if [ -f "/app/seed_exe" ]; then
        echo "Seeding database..."
        cd /app
        ./seed_exe
    fi

    echo "Database initialized successfully at /data/tu.db"
else
    echo "Database already exists at /data/tu.db"
fi

# Start the application from /app directory
cd /app

/usr/local/bin/supercronic -debug /app/crontab &
exec /usr/local/bin/run-app

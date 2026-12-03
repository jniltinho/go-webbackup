#!/bin/sh
set -e
# a command runs the CLI in the same environment: docker exec/run … go-webbackup user list
if [ "$#" -gt 0 ]; then
  exec "$@"
fi
mkdir -p /data/redis
exec supervisord -c /etc/go-webbackup/supervisord.conf

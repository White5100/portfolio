#!/bin/sh
set -eu

: "${PUBLIC_SERVER_NAME:=localhost}"
: "${PUBLIC_HTTPS_PORT:=}"
mkdir -p /etc/nginx/tls

if [ ! -f /etc/nginx/tls/tls.crt ] || [ ! -f /etc/nginx/tls/tls.key ]; then
  echo "nginx: generating self-signed certificate for ${PUBLIC_SERVER_NAME}"
  openssl req -x509 -nodes -newkey rsa:2048 -days 2 \
    -keyout /etc/nginx/tls/tls.key \
    -out /etc/nginx/tls/tls.crt \
    -subj "/CN=${PUBLIC_SERVER_NAME}" \
    -addext "subjectAltName=DNS:${PUBLIC_SERVER_NAME},DNS:localhost,IP:127.0.0.1" >/dev/null 2>&1
fi

envsubst '${PUBLIC_SERVER_NAME} ${PUBLIC_HTTPS_PORT}' \
  < /etc/nginx/templates/default.conf.template \
  > /etc/nginx/conf.d/default.conf

exec nginx -g 'daemon off;'

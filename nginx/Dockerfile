# --- client build -----------------------------------------------------------
FROM oven/bun:1.4.5-debian AS client-build
WORKDIR /src
COPY package.json bun.lock ./
COPY client/package.json ./client/package.json
RUN bun install --frozen-lockfile
COPY client ./client
RUN cd client && bun run build

# --- nginx with HTTP/3 and Brotli ------------------------------------------
FROM alpine:3.24.4 AS nginx-build
ARG NGINX_VERSION=1.31.10
ARG NGINX_SHA256=a9b690957fca84abdae8a9b52d66b1bb459282d7f01fe4b94b498ed8e977bdb3
ARG OPENSSL_VERSION=4.1.0
ARG OPENSSL_SHA256=50c17baf54cb008f6ce42d50deb4b28050a1aad711636cabd4b241c7e90cc2fd
ARG NGX_BROTLI_COMMIT=53e0fb55f250f48fe80c0ddbf6c0f7103cdbaae1
RUN apk add --no-cache build-base linux-headers pcre2-dev zlib-dev openssl-dev git wget cmake perl
WORKDIR /src
RUN wget -q "https://nginx.org/download/nginx-${NGINX_VERSION}.tar.gz" \
    && echo "${NGINX_SHA256}  nginx-${NGINX_VERSION}.tar.gz" | sha256sum -c - \
    && wget -q "https://github.com/openssl/openssl/releases/download/openssl-${OPENSSL_VERSION}/openssl-${OPENSSL_VERSION}.tar.gz" \
    && echo "${OPENSSL_SHA256}  openssl-${OPENSSL_VERSION}.tar.gz" | sha256sum -c - \
    && mkdir -p /src/nginx /src/openssl \
    && tar -xzf "nginx-${NGINX_VERSION}.tar.gz" --strip-components=1 -C /src/nginx \
    && tar -xzf "openssl-${OPENSSL_VERSION}.tar.gz" --strip-components=1 -C /src/openssl \
    && mkdir -p /src/ngx_brotli \
    && cd /src/ngx_brotli \
    && git init -q \
    && git remote add origin https://github.com/google/ngx_brotli.git \
    && git fetch -q --depth=1 origin "${NGX_BROTLI_COMMIT}" \
    && git checkout -q FETCH_HEAD \
    && git submodule update --init --recursive --depth=1

RUN cd /src/ngx_brotli/deps/brotli \
    && mkdir -p out \
    && cd out \
    && cmake -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF .. \
    && make -j"$(nproc)"

WORKDIR /src/nginx
RUN ./configure \
      --prefix=/etc/nginx \
      --sbin-path=/usr/sbin/nginx \
      --modules-path=/usr/lib/nginx/modules \
      --conf-path=/etc/nginx/nginx.conf \
      --pid-path=/var/run/nginx.pid \
      --lock-path=/var/run/nginx.lock \
      --error-log-path=/var/log/nginx/error.log \
      --http-log-path=/var/log/nginx/access.log \
      --http-client-body-temp-path=/var/cache/nginx/client_temp \
      --http-proxy-temp-path=/var/cache/nginx/proxy_temp \
      --http-fastcgi-temp-path=/var/cache/nginx/fastcgi_temp \
      --http-uwsgi-temp-path=/var/cache/nginx/uwsgi_temp \
      --http-scgi-temp-path=/var/cache/nginx/scgi_temp \
      --with-compat \
      --with-threads \
      --with-http_ssl_module \
      --with-http_v2_module \
      --with-http_v3_module \
      --with-http_realip_module \
      --with-http_gzip_static_module \
      --with-http_stub_status_module \
      --with-openssl=/src/openssl \
      --with-openssl-opt="no-shared no-tests" \
      --add-dynamic-module=/src/ngx_brotli \
    && make -j"$(nproc)" \
    && make modules

# --- runtime ----------------------------------------------------------------
FROM alpine:3.24.4
RUN apk add --no-cache pcre2 zlib openssl ca-certificates tzdata gettext wget \
    && addgroup -g 101 -S nginx \
    && adduser -S -D -H -u 101 -G nginx nginx \
    && mkdir -p /var/cache/nginx /var/log/nginx /usr/share/nginx/html \
       /etc/nginx/templates /etc/nginx/snippets /etc/nginx/modules-enabled \
       /etc/nginx/conf.d /etc/nginx/tls

COPY --from=nginx-build /src/nginx/objs/nginx /usr/sbin/nginx
COPY --from=nginx-build /src/nginx/conf/mime.types /etc/nginx/mime.types
COPY --from=nginx-build /src/nginx/objs/ngx_http_brotli_filter_module.so /usr/lib/nginx/modules/
COPY --from=nginx-build /src/nginx/objs/ngx_http_brotli_static_module.so /usr/lib/nginx/modules/
COPY nginx/nginx.conf /etc/nginx/nginx.conf
COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY nginx/snippets/ /etc/nginx/snippets/
COPY nginx/modules-enabled/ /etc/nginx/modules-enabled/
COPY nginx/entrypoint.sh /usr/local/bin/nginx-entrypoint
COPY --from=client-build /src/dist /usr/share/nginx/html
RUN chmod 0555 /usr/local/bin/nginx-entrypoint

ENV PUBLIC_SERVER_NAME=localhost
EXPOSE 80 443 443/udp
ENTRYPOINT ["/usr/local/bin/nginx-entrypoint"]

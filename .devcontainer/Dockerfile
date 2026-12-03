# Use CLI-only official images, with the same Debian release for native binaries.
FROM node:25-trixie-slim AS node
FROM golang:1.27-trixie AS golang
FROM composer:2.11.3 AS composer
FROM php:8.5-cli-trixie

ARG USER_UID=1000
ARG USER_GID=1000

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
      ca-certificates curl git gh gnupg openssh-client openssl unzip zip \
      python3 python3-venv procps libstdc++6 libatomic1 libcurl4-openssl-dev libonig-dev \
      libxml2-dev libzip-dev \
    && for extension in curl mbstring dom xml xmlwriter zip; do \
      if ! php -r "exit(extension_loaded('$extension') ? 0 : 1);"; then \
        docker-php-ext-install -j"$(nproc)" "$extension" || exit 1; \
      fi; \
    done \
    && rm -rf /var/lib/apt/lists/*

COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=node /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/npm
RUN ln -s ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm \
    && ln -s ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx

COPY --from=golang /usr/local/go /usr/local/go
COPY --from=composer /usr/bin/composer /usr/local/bin/composer

RUN groupadd --gid "$USER_GID" vscode \
    && useradd --uid "$USER_UID" --gid "$USER_GID" -m -s /bin/bash vscode

ENV PATH="/usr/local/go/bin:/home/vscode/go/bin:${PATH}" \
    GOTOOLCHAIN=local

USER vscode
WORKDIR /workspaces/tooley-sdks

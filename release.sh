#!/bin/bash

# release.sh - Script de création des releases pour masaq-mcp-server
# Ce script cross-compile le binaire du serveur pour différentes plateformes.

set -e

VERSION="1.0.0"
RELEASE_DIR="release"

echo "--- Création de la release v${VERSION} ---"

# Nettoyage du répertoire de release
rm -rf ${RELEASE_DIR}
mkdir -p ${RELEASE_DIR}

# --- Cross-compilation ---
echo "[1/3] Cross-compilation pour Linux (amd64)..."
GOOS=linux GOARCH=amd64 go build -o "${RELEASE_DIR}/masaq-mcp-server-linux-amd64" ./cmd/masaq-mcp-server

echo "[2/3] Cross-compilation pour FreeBSD (amd64)..."
GOOS=freebsd GOARCH=amd64 go build -o "${RELEASE_DIR}/masaq-mcp-server-freebsd-amd64" ./cmd/masaq-mcp-server

echo "[3/3] Cross-compilation pour OpenBSD (amd64)..."
GOOS=openbsd GOARCH=amd64 go build -o "${RELEASE_DIR}/masaq-mcp-server-openbsd-amd64" ./cmd/masaq-mcp-server

echo ""
echo "--- Binaires de release créés dans le répertoire '${RELEASE_DIR}' ---"
ls -l ${RELEASE_DIR}
echo ""
echo "N'oubliez pas de créer un tag git :"
echo "  git tag -a v${VERSION} -m \"Release ${VERSION}\""
echo "  git push origin v${VERSION}"
echo ""
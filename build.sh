#!/bin/bash

# build.sh - Build script for the masaq-mcp-server project
# This script compiles the Go server and prepares the Python environment for the client.

set -e # Stop the script if a command fails

echo "--- Starting build for masaq-mcp-server ---"

# --- Step 1: Checking dependencies ---
echo "[1/4] Checking dependencies (Go, Python 3)..."

if ! command -v go &> /dev/null
then
    echo "ERROR: Go is not installed. Please install it to continue."
    exit 1
fi

if ! command -v python3 &> /dev/null
then
    echo "ERROR: Python 3 is not installed. Please install it to continue."
    exit 1
fi

echo "Dependencies found."

# --- Step 2: Compiling the Go server ---
echo "[2/4] Compiling the Go server..."
go build -o masaq-mcp-server ./cmd/github-mcp-server
echo "Go server compiled successfully -> ./masaq-mcp-server"

# --- Step 3: Preparing the Python environment ---
VENV_DIR="venv"
echo "[3/4] Preparing Python virtual environment in './${VENV_DIR}'..."

if [ ! -d "$VENV_DIR" ]; then
    python3 -m venv $VENV_DIR
    echo "Virtual environment created."
else
    echo "Virtual environment already exists."
fi

source $VENV_DIR/bin/activate

echo "[4/4] Installing Python dependencies from requirements.txt..."
if [ -f "requirements.txt" ]; then
    pip install -r requirements.txt
else
    echo "WARNING: requirements.txt not found. Skipping Python dependency installation."
fi

deactivate

echo ""
echo "--- Build finished successfully! ---"
echo ""
echo "To launch the client, run the following commands:"
echo "  1. Activate the virtual environment: source ${VENV_DIR}/bin/activate"
echo "  2. Launch the client: python3 client.py"
echo "  3. (Optional) When you are done: deactivate"
echo ""
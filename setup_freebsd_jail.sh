#!/bin/sh

# Script to set up a minimal FreeBSD jail for masaq-mcp-server
# WARNING: This script must be run as root.

set -e

# --- Configuration variables ---
JAIL_NAME="mcp_server_jail"
JAIL_PATH="/usr/local/jails/${JAIL_NAME}"
JAIL_IP="192.168.1.200" # Choose a free IP on your local network
FREEBSD_VERSION=$(freebsd-version | cut -d'-' -f1,2)
PROJECT_ROOT=$(realpath "$(dirname "$0")/../..")

# --- Checks ---
if [ "$(id -u)" -ne 0 ]; then
   echo "This script must be run as root."
   exit 1
fi

if [ ! -f "${PROJECT_ROOT}/masaq-mcp-server" ]; then
    echo "The masaq-mcp-server binary was not found at the project root."
    echo "Please run ./build.sh first."
    exit 1
fi

echo "--- Setting up jail for masaq-mcp-server ---"

# --- Step 1: Creating the jail directory ---
echo "[1/5] Creating jail directory: ${JAIL_PATH}"
mkdir -p "${JAIL_PATH}"

# --- Step 2: Installing the base system ---
echo "[2/5] Downloading and extracting FreeBSD ${FREEBSD_VERSION} base system..."
fetch "ftp://ftp.freebsd.org/pub/FreeBSD/releases/amd64/${FREEBSD_VERSION}/base.txz"
tar -xvf base.txz -C "${JAIL_PATH}"
rm base.txz

# --- Step 3: Jail network configuration ---
echo "[3/5] Configuring DNS resolver for the jail..."
cp /etc/resolv.conf "${JAIL_PATH}/etc/"

# --- Step 4: Copying application files ---
echo "[4/5] Copying binary and necessary files into the jail..."
mkdir -p "${JAIL_PATH}/opt/masaq-mcp-server"
cp "${PROJECT_ROOT}/masaq-mcp-server" "${JAIL_PATH}/opt/masaq-mcp-server/"
cp -R "${PROJECT_ROOT}/locale" "${JAIL_PATH}/opt/masaq-mcp-server/"

# --- Step 5: Jail configuration ---
echo "[5/5] Adding configuration to /etc/jail.conf..."
cat <<EOT >> /etc/jail.conf

${JAIL_NAME} {
    path = "${JAIL_PATH}";
    mount.devfs;
    host.hostname = "${JAIL_NAME}";
    ip4.addr = "${JAIL_IP}";
    exec.start = "/opt/masaq-mcp-server/masaq-mcp-server stdio";
    exec.stop = "/bin/sh /etc/rc.shutdown";
    # Security: restrict what the jail can do
    allow.raw_sockets = 0;
    allow.sysvipc = 0;
    enforce_statfs = 2;

    # To use the Docker tool, mount the host's Docker socket into the jail.
    # This has significant security implications.
    # Uncomment the following line if you understand the risks:
    # mount += "/var/run/docker.sock ${JAIL_PATH}/var/run/docker.sock nullfs rw 0 0";
}
EOT

echo ""
echo "--- Jail setup complete! ---"
echo ""
echo "To start the jail, run:"
echo "  service jail start ${JAIL_NAME}"
echo ""
echo "To connect to the jail (for debugging):"
echo "  jexec ${JAIL_NAME} /bin/csh"
echo ""
echo "To stop the jail:"
echo "  service jail stop ${JAIL_NAME}"
echo ""
echo "Remember that these commands must be run with root privileges."
echo "The Python client will need to be configured to connect to the jail's IP: ${JAIL_IP}"
echo ""
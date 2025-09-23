#!/bin/sh

# Script pour configurer une jail FreeBSD minimale pour masaq-mcp-server
# AVERTISSEMENT : Ce script doit être exécuté en tant que root.

set -e

# --- Variables de configuration ---
JAIL_NAME="mcp_server_jail"
JAIL_PATH="/usr/local/jails/${JAIL_NAME}"
JAIL_IP="192.168.1.200" # Choisissez une IP libre sur votre réseau local
FREEBSD_VERSION=$(freebsd-version | cut -d'-' -f1,2)
PROJECT_ROOT=$(realpath "$(dirname "$0")/../..")

# --- Vérifications ---
if [ "$(id -u)" -ne 0 ]; then
   echo "Ce script doit être exécuté en tant que root."
   exit 1
fi

if [ ! -f "${PROJECT_ROOT}/masaq-mcp-server" ]; then
    echo "Le binaire masaq-mcp-server n'a pas été trouvé à la racine du projet."
    echo "Veuillez d'abord lancer ./build.sh"
    exit 1
fi

echo "--- Configuration de la jail pour masaq-mcp-server ---"

# --- Étape 1: Création du répertoire de la jail ---
echo "[1/5] Création du répertoire de la jail : ${JAIL_PATH}"
mkdir -p "${JAIL_PATH}"

# --- Étape 2: Installation du système de base ---
echo "[2/5] Téléchargement et extraction du système de base FreeBSD ${FREEBSD_VERSION}..."
fetch "ftp://ftp.freebsd.org/pub/FreeBSD/releases/amd64/${FREEBSD_VERSION}/base.txz"
tar -xvf base.txz -C "${JAIL_PATH}"
rm base.txz

# --- Étape 3: Configuration réseau de la jail ---
echo "[3/5] Configuration du resolver DNS pour la jail..."
cp /etc/resolv.conf "${JAIL_PATH}/etc/"

# --- Étape 4: Copie des fichiers de l'application ---
echo "[4/5] Copie du binaire et des fichiers nécessaires dans la jail..."
mkdir -p "${JAIL_PATH}/opt/masaq-mcp-server"
cp "${PROJECT_ROOT}/masaq-mcp-server" "${JAIL_PATH}/opt/masaq-mcp-server/"
cp -R "${PROJECT_ROOT}/locale" "${JAIL_PATH}/opt/masaq-mcp-server/"

# --- Étape 5: Configuration de la jail ---
echo "[5/5] Ajout de la configuration dans /etc/jail.conf..."
cat <<EOT >> /etc/jail.conf

${JAIL_NAME} {
    path = "${JAIL_PATH}";
    mount.devfs;
    host.hostname = "${JAIL_NAME}";
    ip4.addr = "${JAIL_IP}";
    exec.start = "/opt/masaq-mcp-server/masaq-mcp-server stdio";
    exec.stop = "/bin/sh /etc/rc.shutdown";
    # Sécurité : restreindre ce que la jail peut faire
    allow.raw_sockets = 0;
    allow.sysvipc = 0;
    enforce_statfs = 2;

    # Pour utiliser l'outil Docker, montez le socket Docker de l'hôte dans la jail.
    # Ceci a des implications de sécurité importantes.
    # Décommentez la ligne suivante si vous comprenez les risques :
    # mount += "/var/run/docker.sock ${JAIL_PATH}/var/run/docker.sock nullfs rw 0 0";
}
EOT

echo ""
echo "--- Configuration de la jail terminée ! ---"
echo ""
echo "Pour démarrer la jail, exécutez :"
echo "  sudo service jail start ${JAIL_NAME}"
echo ""
echo "Pour vous connecter à la jail (pour le débogage) :"
echo "  sudo jexec ${JAIL_NAME} /bin/csh"
echo ""
echo "Pour arrêter la jail :"
echo "  sudo service jail stop ${JAIL_NAME}"
echo ""
echo "N'oubliez pas de configurer votre client Python pour qu'il se connecte au serveur"
echo "qui s'exécute maintenant à l'intérieur de la jail (potentiellement via une redirection de port ou en configurant le client pour qu'il lance la jail)."
echo ""
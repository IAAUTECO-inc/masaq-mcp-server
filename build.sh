#!/bin/bash

# build.sh - Script de build pour le projet masaq-mcp-server
# Ce script compile le serveur Go et prépare l'environnement Python pour le client.

set -e # Arrête le script si une commande échoue

echo "--- Démarrage du build pour masaq-mcp-server ---"

# --- Étape 1: Vérification des dépendances ---
echo "[1/4] Vérification des dépendances (Go, Python 3)..."

if ! command -v go &> /dev/null
then
    echo "ERREUR: Go n'est pas installé. Veuillez l'installer pour continuer."
    exit 1
fi

if ! command -v python3 &> /dev/null
then
    echo "ERREUR: Python 3 n'est pas installé. Veuillez l'installer pour continuer."
    exit 1
fi

echo "Dépendances trouvées."

# --- Étape 2: Compilation du serveur Go ---
echo "[2/4] Compilation du serveur Go..."
go build -o masaq-mcp-server ./cmd/masaq-mcp-server
echo "Serveur Go compilé avec succès -> ./masaq-mcp-server"

# --- Étape 3: Préparation de l'environnement Python ---
VENV_DIR="venv"
echo "[3/4] Préparation de l'environnement virtuel Python dans './${VENV_DIR}'..."

if [ ! -d "$VENV_DIR" ]; then
    python3 -m venv $VENV_DIR
    echo "Environnement virtuel créé."
else
    echo "Environnement virtuel déjà existant."
fi

source $VENV_DIR/bin/activate

echo "[4/4] Installation des dépendances Python depuis requirements.txt..."
pip install -r requirements.txt

deactivate

echo ""
echo "--- Build terminé avec succès ! ---"
echo ""
echo "Pour lancer le client, exécutez les commandes suivantes :"
echo "  1. Activez l'environnement virtuel : source ${VENV_DIR}/bin/activate"
echo "  2. Lancez le client : python3 client.py"
echo "  3. (Optionnel) Lorsque vous avez terminé : deactivate"
echo ""
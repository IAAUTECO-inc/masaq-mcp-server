#include <tunables/global>

#
# Profil AppArmor pour masaq-mcp-server
#
# Ce profil est une base de départ et doit être audité et durci
# pour un environnement de production.
#

# --- Configuration ---
# Modifiez cette variable pour qu'elle pointe vers le chemin absolu
# du répertoire racine de votre projet.
@{PROJECT_PATH}=/home/user/masaq-mcp-server

profile masaq-mcp-server @{PROJECT_PATH}/masaq-mcp-server {
  # Inclure les abstractions de base pour un fonctionnement normal
  #include <abstractions/base>
  #include <abstractions/golang>
  #include <abstractions/nameservice>

  # Accès en lecture et exécution au binaire lui-même
  @{PROJECT_PATH}/masaq-mcp-server mr,

  # Accès en lecture aux fichiers de traduction
  @{PROJECT_PATH}/locale/*.json r,

  # Accès en lecture/écriture au fichier de log d'audit
  @{PROJECT_PATH}/audit.log rw,

  # Autoriser l'exécution des commandes externes nécessaires aux outils.
  # 'ix' permet d'hériter du profil de la commande si il existe.
  # Pour une sécurité maximale, des profils dédiés devraient être créés pour ces binaires.
  /bin/ps ix,
  /bin/systemctl ix,
  /usr/sbin/aide ix,
  /bin/cat ix,

  # Autoriser la lecture des logs dans les répertoires communs.
  # Le client peut spécifier un chemin via une variable d'environnement,
  # le profil AppArmor doit également autoriser cet accès.
  /var/log/** r,

  # Accès réseau pour l'outil PostgreSQL (connexion TCP sortante sur le port 5432)
  # Pour une meilleure sécurité, restreindre à l'IP du serveur de base de données.
  # Exemple : network tcp to 192.168.1.100:5432,
  network tcp,

  # Autoriser la communication avec le socket Docker
  /var/run/docker.sock rw,
}
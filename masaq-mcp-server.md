#include <tunables/global>

#
# AppArmor profile for masaq-mcp-server
#
# This profile is a starting point and should be audited and hardened
# for a production environment.
#

# --- Configuration ---
# Modify this variable to point to the absolute path
# of your project's root directory.
#
# @{MODEL_STORAGE_PATH} should point to the directory where you store
# your GGUF models for the local SLM.
@{MODEL_STORAGE_PATH}=/path/to/your/models
@{PROJECT_PATH}=/home/user/masaq-mcp-server

profile masaq-mcp-server @{PROJECT_PATH}/masaq-mcp-server {
  # Include basic abstractions for normal operation
  #include <abstractions/base>
  #include <abstractions/golang>
  #include <abstractions/nameservice>

  # Read and execute access to the binary itself
  @{PROJECT_PATH}/masaq-mcp-server mr,

  # Read access to translation files
  owner @{PROJECT_PATH}/fr.json r,
  owner @{PROJECT_PATH}/en.json r,

  # Read/write access to the audit log file
  @{PROJECT_PATH}/audit.log rw,

  # Read access to SLM model files
  owner @{MODEL_STORAGE_PATH}/** r,

  # Allow execution of external commands required by the tools.
  # 'ix' allows inheriting the command's profile if it exists.
  # For maximum security, dedicated profiles should be created for these binaries.
  /bin/ps ix,
  /bin/systemctl ix,
  /usr/sbin/aide ix,
  /bin/cat ix,

  # Allow reading logs in common directories.
  # The client can specify a path via an environment variable,
  # the AppArmor profile must also allow this access.
  /var/log/** r,

  # Network access for the PostgreSQL tool (outbound TCP connection on port 5432)
  # For better security, restrict to the database server's IP.
  # Example: network tcp to 192.168.1.100:5432,
  network tcp,

  # Allow communication with the Docker socket
  /var/run/docker.sock rw,
}
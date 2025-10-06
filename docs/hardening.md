# Masaq MCP Server Hardening Guide

This guide is intended for **system administrators** who want to deploy the Masaq MCP server in a production environment and secure it using native OS mechanisms.

> ⚠️ **Security Warning**: The following commands modify your system's security configuration. Only execute them if you fully understand their implications. A misconfiguration can affect your machine's stability and security. All commands in this section must be executed with `root` privileges.

## Table of Contents

- Linux (avec AppArmor)
- FreeBSD (avec Jails)
- OpenBSD (avec pledge/unveil)

---

## Linux (with AppArmor)

An AppArmor profile is provided to restrict the server's capabilities.

1.  **Copy the profile** to the AppArmor profiles directory. The filename must match the absolute path of the binary, with `/` replaced by `.`.

    ```bash
    # Example: if your project is in /home/user/masaq-mcp-server
    # The following command must be executed with root privileges.
    cp masaq-mcp-server.apparmor /etc/apparmor.d/$(echo "$(pwd)/masaq-mcp-server" | sed 's,/,.,g' | cut -c 2-)
    ```

2.  **Adapt the profile** by modifying the `@{PROJECT_PATH}` variable to match your project's absolute path.

    ```bash
    # This command requires root privileges.
    nano /etc/apparmor.d/$(echo "$(pwd)/masaq-mcp-server" | sed 's,/,.,g' | cut -c 2-)
    ```

3.  **Load the profile** in "complain" mode (audit only, non-blocking) to test it.

    ```bash
    # This command requires root privileges.
    aa-complain /etc/apparmor.d/$(echo "$(pwd)/masaq-mcp-server" | sed 's,/,.,g' | cut -c 2-)
    ```

4.  Use the application. Rule violations will be logged (often in `dmesg` or `/var/log/audit/audit.log`) but not blocked.

5.  Once the profile is validated, switch to "enforce" mode (blocking).

    ```bash
    # This command requires root privileges.
    aa-enforce /etc/apparmor.d/$(echo "$(pwd)/masaq-mcp-server" | sed 's,/,.,g' | cut -c 2-)
    ```

## FreeBSD (with Jails)

For maximum isolation, it is recommended to run the server inside a `jail`. Configuring a jail is an administrative task.

1.  **Enable the jail service** on the host system.

    ```bash
    # This command requires root privileges.
    sysrc jail_enable="YES"
    ```

2.  **Run the jail setup script.** This script performs several system operations (creating directories, installation, network configuration).

    ```bash
    # This script must be executed with root privileges.
    sh ./setup_freebsd_jail.sh
    ```

## OpenBSD (with pledge/unveil)

The server automatically uses the `pledge(2)` and `unveil(2)` system calls to restrict its own privileges to the bare minimum when run on OpenBSD. **No manual configuration is required.** Hardening is built-in and enabled by default.
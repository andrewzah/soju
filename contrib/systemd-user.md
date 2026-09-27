# Running soju as a systemd user service

The [`soju.service`](soju.service) unit shipped in this directory assumes a
system-wide install: it runs as a dedicated `soju` system user (via
`DynamicUser=yes`), managed with root/sudo through `systemctl`. That's not
always what you want — for instance, on a shared box where you don't want (or
don't have) root access to manage your own bouncer, or when you'd simply
rather keep soju entirely within your own user account.

For that case, soju can instead run as a **systemd user service**, using
[`soju-user.service`](soju-user.service).

## Setup

1. Enable lingering for your user, so the service keeps running after you log
   out (without this, systemd stops all your user units once your last
   session ends):

       loginctl enable-linger

2. Create the user systemd unit directory:

       mkdir -p ~/.config/systemd/user

3. Place [`soju-user.service`](soju-user.service) inside it, adjusting the
   `WorkingDirectory`/`ExecStart` paths to match where you've built or
   installed soju and where your config file lives.

4. Reload the user systemd daemon to pick up the new unit:

       systemctl --user daemon-reload

5. Manage the service the same way you would a system unit, just with
   `--user` and no `sudo`:

       systemctl --user enable soju-user.service   # start on boot
       systemctl --user start soju-user.service
       systemctl --user reload soju-user.service
       systemctl --user stop soju-user.service
       systemctl --user status soju-user.service

## Certbot deploy hook for a user service

If you're using [Certbot](certbot.md) to manage TLS certificates, the
`systemctl reload soju` hook shown in [certbot.md](certbot.md) won't work
here — that command only knows about system services, and certbot's renewal
hooks run as root, which has no direct access to another user's systemd
session.

To reload a soju user service on certificate renewal, use a `--deploy-hook`
script that reaches the user's systemd instance explicitly via
`sudo -u <user> XDG_RUNTIME_DIR=...`. Unlike the `renewal-hooks/post/`
scripts used in the basic Certbot example (which fire for every certificate
renewal on the system), a `--deploy-hook` passed at certificate request time
receives `$RENEWED_LINEAGE`, so the script can check it's actually reloading
for the right domain before doing anything.

Example script (adjust the variables at the top to match your setup):

```sh
#!/usr/bin/env bash

#---------------------------------------------------------------------------------#
# PLEASE ADJUST ALL VARIABLES TO FIT YOUR NEEDS!!!                                #
#                                                                                 #
# This script is intended to be used with systemd user units.                     #
#                                                                                 #
# 1. Create a scripts folder inside `/etc/letsencrypt`:                           #
#       mkdir -p /etc/letsencrypt/scripts                                         #
#                                                                                 #
# 2. Place this script inside it, e.g. as `/etc/letsencrypt/scripts/soju`,        #
#    and make it executable:                                                      #
#       chmod +x /etc/letsencrypt/scripts/soju                                    #
#                                                                                 #
# 3. Request a certificate that calls the script as a deploy hook:                #
#       certbot -d soju.example.com --deploy-hook /etc/letsencrypt/scripts/soju   #
#                                                                                 #
# From then on, every renewal will reload soju automatically with the new         #
# certificate and private key.                                                    #
#---------------------------------------------------------------------------------#

# Domain the certificate was issued for
sojuDomain="soju.example.com"

# User (and group) running the soju user service
sojuUser="soju"
sojuGroup="soju"

# Directory soju reads its TLS certificate/key from
sojuTLS="/home/${sojuUser}/soju-data/tls"

# Name of the soju systemd user unit
sojuUnit="soju-user.service"

case "$(basename "$RENEWED_LINEAGE")" in
    "$sojuDomain")
        cp -f -- "${RENEWED_LINEAGE}/fullchain.pem" "${RENEWED_LINEAGE}/privkey.pem" "$sojuTLS" &&
        chown -- "${sojuUser}:${sojuGroup}" "${sojuTLS}/fullchain.pem" "${sojuTLS}/privkey.pem" &&
        sudo -u "$sojuUser" XDG_RUNTIME_DIR="/run/user/$(id -u "$sojuUser")" systemctl --user reload "$sojuUnit" &&
        printf "soju certificate renewed and reloaded successfully\n"
        ;;
esac
```

The certificate/key are copied (rather than read directly from
`/etc/letsencrypt/live/<domain>/`) so the soju user only needs read access to
its own copy, not to the shared, root-owned Let's Encrypt directory tree.
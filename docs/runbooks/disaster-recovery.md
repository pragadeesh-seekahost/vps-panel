# Restoring onto a new server

Use this when a server is lost (or replaced) and its websites must come back
from backups kept at an offsite destination (S3-compatible storage or an
SFTP server). You need the destination's details and its **repository
password** (shown when the destination was added; Backups → Destinations →
Show password on the old server, or the file you downloaded then).

1. Install the panel on the new server and claim it (see `test-on-vps.md`).
2. **Websites → Install web stack**, with the same PHP versions as before.
3. **Backups → Destinations → Add destination**: enter the same storage
   details, tick *This destination already holds backups from the panel*
   and enter the repository password. The panel opens the existing
   repository instead of creating a new one.
4. **Backups → Snapshots** now lists the old server's backups. Websites
   that do not exist yet are marked *Website deleted*.
5. For each website: **Websites → Add website** with exactly the same
   domain (the domain decides which backups belong to it), then open the
   website's **Backups** tab, choose the destination and restore the newest
   snapshot with **Everything**. Files and databases come back; database
   users are recreated by the panel when you add them again under
   **Databases** (the WordPress database user is listed in `wp-config.php`).
6. Point the domains' DNS at the new server and issue certificates again
   (**Overview → HTTPS**).
7. Create a backup plan on the new server.

The *Panel settings* snapshot holds the old server's panel configuration
(`/etc/skpanel`, a copy of the panel database, Nginx site configs and
certificates). It is for reference: open it with restic if you need a file
from it, for example

```
export RESTIC_PASSWORD='<repository password>'
/usr/local/lib/skpanel/restic-0.18.1 --repo <repository> snapshots --tag system
/usr/local/lib/skpanel/restic-0.18.1 --repo <repository> restore <id> --target /root/old-panel
```

where `<repository>` is the folder for a local destination,
`s3:https://<endpoint>/<bucket>[/<folder>]` for S3 (with
`AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` set) or
`sftp://<user>@<host>:<port>/<folder>` for SFTP.

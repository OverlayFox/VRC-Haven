# Linode escort deployment

The playbooks in [`scripts/ansible`](../scripts/ansible) deploy escorts to Linode for a flagship you already run. You get one escort per region you list, each on a Linode 2GB (`g6-standard-1`, 2GB RAM, shared CPU) with Ubuntu 24.04.
Every escort pulls the stream from the flagship you give it. The escort binary is built on your machine and runs as the `vrc-haven` systemd service. ufw only opens SSH and HLS.

Each instance is tagged `vrc-haven`, `vrc-haven-<haven_name>` and `vrc-haven-escort`.

## Setup

The machine running Ansible needs Python 3, Go and `make`. From the repository root:

```bash
make ansible-setup
```

This installs Ansible into `scripts/ansible/.venv` and creates `scripts/ansible/haven.yml`.

Fill in `scripts/ansible/haven.yml`. The Linode personal access token needs **Linodes: Read/Write** and **Events: Read Only**, everything else can stay at No Access. The file is ignored by git, to also encrypt it run `scripts/ansible/.venv/bin/ansible-vault encrypt scripts/ansible/haven.yml`. You're then asked for the password on each deploy.

Root on every instance gets your local SSH public key, `~/.ssh/id_ed25519.pub` by default. Set `ssh_public_key_file` to use another key.

## Deploy

```bash
make ansible-deploy
```

Extra Ansible arguments go in `ARGS`, for example `make ansible-deploy ARGS="-e escort_regions=au-mel"`.

Variables that end up in the escort's settings have the same name as in [`.env.example`](../.env.example), in lower case.

| Variable                 | Setting on the escort    | Meaning                                                            |
| ------------------------ | ------------------------ | ------------------------------------------------------------------ |
| `linode_token`           |                          | Linode API token                                                   |
| `escort_regions`         |                          | Linode region IDs, one escort each (`linode-cli regions list`)     |
| `haven_flagship_address` | `HAVEN_FLAGSHIP_ADDRESS` | Public IP or hostname of the flagship                              |
| `haven_flagship_port`    | `HAVEN_FLAGSHIP_PORT`    | The flagship's SRT port, defaults to 8890                          |
| `srt_passphrase`         | `SRT_PASSPHRASE`         | The flagship's `SRT_PASSPHRASE`                                    |
| `srt_stream_id`          | `SRT_STREAM_ID`          | The flagship's `SRT_STREAM_ID`, defaults to `ingest`               |
| `dashboard_username`     | `DASHBOARD_USERNAME`     | The dashboard is off while it's empty                              |
| `dashboard_password`     | `DASHBOARD_PASSWORD`     | Password for the dashboard                                         |
| `hls_port`               | `HLS_PORT`               | Port viewers watch on, defaults to 8080                            |
| `dashboard_port`         | `DASHBOARD_PORT`         | Defaults to 8090                                                   |
| `haven_extra_env`        | anything                 | Any other setting from `.env.example`, as a map                    |

Labels are `<haven_name>-escort-<region>`, so you can have at most one escort per region. To run escorts for more than one flagship on the same account, give each its own file with its own `haven_name` and pass `CONFIG=<file>`, for example `make ansible-deploy CONFIG=haven-event.yml`.
ufw opens SSH and the HLS port, plus the dashboard port when the dashboard is on. The other defaults are in [`scripts/ansible/group_vars/all.yml`](../scripts/ansible/group_vars/all.yml).

Re-running is safe. It ships a new binary and config and restarts only the escorts whose files changed. A region you add gets a new escort. A region you remove keeps its escort running.

## Destroy

Deletes every instance tagged `vrc-haven-<haven_name>`. It asks before deleting anything.

```bash
make ansible-destroy
```

## Coming from `credentials/<linode username>.yml`

Run `make ansible-setup`, then copy your values into `haven.yml` and add `escort_regions`, `haven_flagship_address` and `srt_stream_id`. `linode_user` is no longer used.

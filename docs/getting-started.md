# Getting Started

## What you need

- A Linux or Windows machine with [Docker](https://docs.docker.com/get-docker/) installed, and access to its router or firewall settings
- A free MaxMind account, set up in [step 1](#1-get-a-free-maxmind-license-key)
- A streaming software like [OBS](https://obsproject.com/)

## 1. Get a free MaxMind license key

This step is only required once for the **Flagship** <br>
Escorts don't need this.

The Database is used to figure out where viewers are in the world to redirect them to the closest escort or flagship.

1. [Sign up for a free GeoLite account](https://www.maxmind.com/en/geolite2/signup) and log in.
2. Open the [license key page](https://www.maxmind.com/en/accounts/current/license-key) and click **Generate new license key**.
3. Write down your **Account ID** and the **License key**. The key is only shown once, so keep it somewhere safe, and treat it like a password.

The flagship downloads the database and keeps it up to date by itself.

## 2. Download VRC-Haven and add your settings

```bash
git clone https://github.com/OverlayFox/VRC-Haven.git
cd VRC-Haven
```

Open [`docker-compose.yml`](../docker-compose.yml) and fill in the values marked `change me` under `flagship`:

```yaml
SRT_PASSPHRASE: choose-a-long-passphrase # Needs to be between 10-79 characters
GEO_ACCOUNT_ID: "123456" # Your MaxMind Account ID from Step 1
GEO_LICENSE_KEY: your-license-key # Your MaxMind License Key from Step 1
```

## 3. Open the ports

Forward these on your router, or allow them in your server's firewall:

| Port | Type | Used by              |
| ---- | ---- | -------------------- |
| 8890 | UDP  | OBS and your escorts |
| 8080 | TCP  | Viewers              |

## 4. Start the flagship

```bash
docker compose up -d
```

The first start builds VRC-Haven and downloads the database, so it takes a few minutes. Check on it with `docker compose logs -f`, and stop it with `docker compose down`. It restarts by itself after a reboot.

## 5. Stream from OBS

In OBS, open **Settings → Stream**, set **Service** to **Custom**, leave **Stream Key** empty, and put this in **Server**:

```
srt://<flagship ip>:8890?streamid=publish:ingest&passphrase=<passphrase>
```

In OBS under **Settings → Output**, use H.264 video with a keyframe interval of 1 second and AAC audio.<br>
VRC-Haven disconnects OBS and logs the reason as an error if:

- the stream has a track that is not H.264 or AAC
- the keyframe interval is longer than 1 second for 5 seconds
- video or audio is missing for 5 seconds

OBS only shows that it was disconnected, so look for the reason in the flagship's log or on its [dashboard](#dashboard). After a wrong codec or keyframe interval, the next connection attempt is also rejected once with SRT code 1415 (unsupported media), unless it comes more than 5 seconds later. The attempt after that is let through and checked again. If you add an SRT `latency` to the URL, keep it well below 5 seconds, because it delays the start of your stream. <br>
You can freely choose your bitrate and resolution. <br>
Just remember your viewers need to download and decode the data and if their internet/PC isn't good enough, their stream might stall and stutter.

## 6. Share the link

```
http://<flagship ip>:8080/vrchaven.m3u8
```

Paste it into a live-stream capable video player in your VRChat world. Viewers need **Allow Untrusted URLs** turned on in their VRChat settings.

## 7. Add escorts (optional)

On each helper server, clone VRC-Haven as in step 2, but fill in the values under `escort` instead. Use the same stream ID and passphrase as the flagship:

```yaml
SRT_PASSPHRASE: insert-the-same-passphrase-as-the-one-in-the-flagship
HAVEN_FLAGSHIP_ADDRESS: <flagship public ip>
```

Open port 8080 TCP, then start it:

```bash
docker compose up -d escort
```

**That's it!** <br>
Viewers near the escort are sent to it automatically, using the same link.

The flagship rejects an escort if it can't find the location of its IP address or its `HAVEN_PUBLIC_ADDRESS`. The escort then only logs `connection rejected` and keeps trying, the reason is in the flagship's log.

## Dashboard

Both roles have a dashboard showing the publisher, escorts, redirects and viewers. Turn it on by filling in the username and password in `docker-compose.yml`, then run `docker compose up -d` again:

```yaml
DASHBOARD_USERNAME: admin
DASHBOARD_PASSWORD: choose-a-password
```

Open `http://127.0.0.1:8090` on that machine, or get the same data as JSON at `/api/status`.

## Updating

```bash
git pull --autostash
docker compose up -d --build        # or: docker compose up -d --build escort
```

`--autostash` keeps the values you filled into `docker-compose.yml`.

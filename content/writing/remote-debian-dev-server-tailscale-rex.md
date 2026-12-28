---
title: "A remote Debian dev server, accessible from my Mac and my iPhone"
description: "How I set up a Debian VPS for web development, with Tailscale for the private network and Rex for persistent terminals."
date: 2026-12-28T10:00:00+01:00
tags: ["debian", "tailscale", "rex", "hugo", "docker", "devops"]
draft: false
showDate: true
---

I wanted a remote development machine, always on, that I could use just as easily from my Mac as from my iPhone. Here is the architecture I settled on, what each tool does, and above all how to preview a site running on the server from any device.

## The architecture in short

* **A Debian 13 VPS** (2 CPUs, 4 GB of RAM, 60 GB of disk), enough for Docker, PHP, Hugo and Symfony.
* **Tailscale**, the private network that connects my devices to the server.
* **Rex**, the terminal that keeps my sessions alive on the server.
* **Docker**, to isolate projects.

## What Tailscale does: the network

Tailscale creates an encrypted private network (a *tailnet*) between my devices. The server gets a name on it, for example `vps.xxxx.ts.net`, and can only be reached by devices connected to the same account.

What this gives me:

* **The SSH port no longer needs to be open to the Internet.** The server is no longer exposed to the bots that constantly try to log in.
* **Easy access to development sites**, over HTTPS, with no network configuration.

Installation on the server:

```bash
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up --hostname=vps
```

In the Tailscale admin console, you also need to enable **MagicDNS** and **HTTPS Certificates**, both required for publishing over HTTPS.

## What Rex does: the terminal

Rex is a terminal with a server that runs on the remote machine. Sessions live on that server, not on the device. So I can:

* start a long-running command on the Mac;
* close my laptop;
* pick up exactly the same session on the iPhone.

Rex connects to the server over SSH (`ssh://user@vps`) or via Tailscale. It doesn't replace Tailscale: **Rex handles terminal sessions, Tailscale handles the network**.

| Tool | Role | Without it |
|:---|:---|:---|
| Tailscale | Private network, HTTPS access to sites | You have to open SSH to the Internet and use tunnels |
| Rex | Persistent, multi-device terminal sessions | You have to use `tmux` or lose your sessions when you disconnect |


## Previewing the site from another device

This is the question that intrigued me the most: the site runs on the server, but my browser is on my Mac or my iPhone. How do I see it?

There are two methods.

### Method 1: Tailscale Serve (recommended)

The development server only listens locally, and Tailscale publishes it over HTTPS on the private network.

For Hugo:

```bash
hugo server --bind 127.0.0.1 --port 1313 \
  --baseURL https://vps.xxxx.ts.net/ --appendPort=false
```

In a second terminal:

```bash
sudo tailscale serve --bg --https=443 http://127.0.0.1:1313
tailscale serve status
```

The site is then available at `https://vps.xxxx.ts.net`, from any device connected to the tailnet. To stop publishing it:

```bash
sudo tailscale serve reset
```

On the iPhone, Safari goes through the system VPN, so the Tailscale app must be installed and active there. The Rex terminal has its own built-in Tailscale, but Safari can't use it.

### Method 2: the SSH tunnel

This is the classic method, handy from a computer:

```bash
ssh -L 8080:localhost:1313 user@vps
```

The site is then available at `http://localhost:8080` in the Mac's browser. Rex also offers similar port forwarding:

```bash
rex forward new -L 8080:localhost:1313
```

### Pitfalls to avoid

* **`baseURL` (Hugo) and `trusted_host_patterns` (Drupal)** must match the `.ts.net` name you use, otherwise links and host headers will be wrong.
* **Docker bypasses the firewall** when it publishes a port. Always bind ports to `127.0.0.1`:

  ```yaml
  ports:
    - "127.0.0.1:8080:80"
  ```

  Only Tailscale Serve or an SSH tunnel can then reach it.
* **Never publish a development server on the public IP.** These servers have no protection at all.

## A few useful server settings

A 2 GB swap file prevents freezes when memory is full:

```bash
sudo fallocate -l 2G /swapfile
sudo chmod 600 /swapfile
sudo mkswap /swapfile
sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
echo 'vm.swappiness=10' | sudo tee /etc/sysctl.d/99-swappiness.conf
sudo sysctl --system
```

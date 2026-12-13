

<p align="center">
  <img width="1972" height="624" alt="image" src="https://github.com/user-attachments/assets/81fa0d48-7c5b-4c79-a1bd-b51b56a55a92" />
</p><p align="center">
  A self-hosted, Layer 3 VPN built from scratch in Go.
</p><p align="center">
  <strong>Go · TUN · UDP · ChaCha20-Poly1305 · IPv4 / IPv6 · Wails</strong>
</p>notVPN is an experimental VPN implementation that explores how a VPN works internally, from capturing raw IP packets on a virtual network interface to encrypting, transporting and routing them through a remote Linux server.

The project includes a Go VPN server and a native macOS desktop client built with Wails v3 and React. It implements its own tunneling protocol rather than wrapping WireGuard or OpenVPN.

## Features

- **Layer 3 tunneling** — capture and inject raw IP packets using TUN interfaces.
- **UDP transport** — send encapsulated packets between the desktop client and server.
- **Authenticated encryption** — ChaCha20-Poly1305 with per-session keys, authenticated headers and directional nonces.
- **Dual-stack networking** — assign and route private IPv4 and IPv6 addresses.
- **Multi-client support** — maintain session-specific keys and UDP endpoints.
- **Linux gateway** — forward and masquerade VPN traffic using system routing and firewall rules.
- **Session management** — allocate private addresses, disconnect clients and reclaim inactive sessions.
- **Desktop dashboard** — connect or disconnect, view latency, duration, private IPs, upload/download totals and an approximate server location on a world map.

## Transport protocol

notVPN uses a compact binary packet format over UDP:

<img width="1672" height="524" alt="image" src="https://github.com/user-attachments/assets/3def1dbe-d29f-4542-bfdf-d4b13133b070" />


| Field | Size | Description |
| --- | ---: | --- |
| Version | 1 byte | Protocol version (currently 1) |
| Session ID | 16 bytes | Identifies the allocated client session |
| Counter | 4 bytes | Big-endian packet counter used in nonce construction |
| Type of Service | 4 bytes | Identifier specifying the packet's purpose, such as data, keepalive, or disconnect |
| Ciphertext | Variable | ChaCha20-encrypted IPv4 or IPv6 packet |
| Authentication tag | 16 bytes | Poly1305 integrity and authenticity tag |

The 21-byte header is included as additional authenticated data (AAD). ChaCha20-Poly1305 appends a 16-byte authentication tag, resulting in **37 bytes of protocol overhead per packet**, excluding the outer UDP and IP headers.

## Address allocation

| Network | Gateway | Client addresses |
| --- | --- | --- |
| IPv4 | `10.4.0.1/24` | `10.4.0.2` – `10.4.0.254` |
| IPv6 | `fd12:3456:789a::1/64` | Derived from the assigned IPv4 host number |

For example, a client allocated `10.4.0.2` also receives `fd12:3456:789a::2`.
The IPv4 pool currently permits up to **253 simultaneous allocated sessions**. The server periodically sweeps sessions that exceed the configured 10-minute inactivity timeout; the sweep runs once per minute. In the current implementation, session activity is refreshed on server response handling; authenticated keepalives are a planned improvement.

## Getting started

### Prerequisites

| Component | Requirements |
| --- | --- |
| VPN server | Linux, Go 1.26.1 or newer, TUN support, `iproute2`, `iptables` / `ip6tables`, administrator privileges |
| Desktop client | macOS, compatible Go 1.26.1+ toolchain, Node.js 22.12+ (or 24+), npm, Wails v3 CLI, Xcode Command Line Tools, administrator privileges |

Clone the repository:

```bash
git clone https://github.com/Not-Dhananjay-Mishra/notVPN.git
cd notVPN
```

### 1. Start the Linux server

On a Linux gateway that you control:

```bash
sudo apt update
sudo apt install -y iproute2 iptables

cd server
go mod download
go build -o notvpn-server .
sudo ./notvpn-server
```

The server listens on the following ports:

| Port | Protocol | Purpose |
| --- | --- | --- |
| `9434` | UDP | Encrypted VPN packets and latency probes |
| `8080` | TCP | Session allocation, disconnection and health endpoint |

Allow access from trusted test clients only. The server configures IP forwarding and NAT automatically; its current configuration assumes an outbound network interface named `eth0`. Check your gateway's interface using `ip route show default` and adjust `server/cmd/cmd.go` if necessary. IPv6 internet access also requires a working upstream IPv6 configuration.

### 2. Build the macOS desktop client

Install the [Wails v3 CLI](https://v3.wails.io/getting-started/installation/) and check its prerequisites:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
export PATH="$(go env GOPATH)/bin:$PATH"
wails3 doctor
```

From the repository root on your Mac:

```bash
cd myapp
wails3 build
sudo ./bin/notVPN
```

The desktop client requires elevated privileges because it creates a virtual network interface and modifies the system routing table. Run only code you have reviewed on a machine you control.

Enter your Linux gateway's public IPv4 address in the **VPN server** field and click **Connect**. Once connected, the dashboard displays the assigned private addresses, session duration, latency and data transfer totals.

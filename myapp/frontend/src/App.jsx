import { useEffect, useRef, useState } from "react";
import { VPNService } from "../bindings/changeme";
import { geoNaturalEarth1, geoPath, geoGraticule10 } from "d3-geo";
import { feature } from "topojson-client";
import world from "world-atlas/countries-110m.json";
import "flag-icons/css/flag-icons.min.css";
import {
  Shield, Power, Server, Gauge, EthernetPort, Timer,
  ArrowDownToLine, ArrowUpToLine, Copy, Check, Info,
} from "lucide-react";
import "./App.css";

const DEFAULT_SERVER = "127.0.0.1"; // Local fallback until our public IPv4 is detected.
const PING_INTERVAL = 5000;
const TRANSFER_INTERVAL = 1000;
const LOCATION_TTL = 15 * 60 * 1000;
const MAP_WIDTH = 600;
const MAP_HEIGHT = 300;
const mapProjection = geoNaturalEarth1().fitExtent(
  [[8, 6], [MAP_WIDTH - 8, MAP_HEIGHT - 6]], { type: "Sphere" }
);
const mapPath = geoPath(mapProjection);
const countries = feature(world, world.objects.countries).features;
const countryPaths = countries.map((country, index) => ({
  id: country.id || index,
  path: mapPath(country),
}));
const gridPath = mapPath(geoGraticule10());

function countryFlag(code) {
  const country = code?.toLowerCase();

  if (!/^[a-z]{2}$/.test(country || "")) {
    return "🌐";
  }

  return <span className={`fi fi-${country}`} />;
}

function ServerMap({ location }) {
  const [zoomed, setZoomed] = useState(true);
  const point = location && Number.isFinite(location.longitude) &&
    Number.isFinite(location.latitude)
      ? mapProjection([location.longitude, location.latitude])
      : null;
  useEffect(() => { setZoomed(true); }, [location?.ip]);
  const viewBox = point && zoomed
    ? `${Math.max(0, Math.min(MAP_WIDTH - 220, point[0] - 110))} ${Math.max(0, Math.min(MAP_HEIGHT - 110, point[1] - 55))} 220 110`
    : `0 0 ${MAP_WIDTH} ${MAP_HEIGHT}`;

  return (
    <div className="nv-map">
      <svg className="nv-map-svg" viewBox={viewBox} role="img"
        aria-label={location ? `Approximate server location: ${location.city || location.country}` : "World map"}>
        <path d={gridPath} className="nv-map-grid" />
        {countryPaths.map((country, index) => (
          <path key={`${country.id}-${index}`} d={country.path} className="nv-map-country" />
        ))}
        {point && (
          <g transform={`translate(${point[0]} ${point[1]})`}>
            <circle className="nv-map-halo" r="8" />
            <circle className="nv-map-pin" r="3.5" />
          </g>
        )}
      </svg>
      {point && <button className="nv-map-zoom" onClick={() => setZoomed(!zoomed)}
        aria-label={zoomed ? "Show world map" : "Zoom to server region"}>
        {zoomed ? "−" : "+"}
      </button>}
      <span className="nv-map-credit">Natural Earth · approximate</span>
    </div>
  );
}

function isIPv4(value) {
  const parts = value.trim().split(".");
  return parts.length === 4 && parts.every(
    (part) => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) <= 255
  );
}

function formatDuration(seconds) {
  return [
    Math.floor(seconds / 3600),
    Math.floor((seconds % 3600) / 60),
    seconds % 60,
  ].map((n) => String(n).padStart(2, "0")).join(":");
}

function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 0) return "—";
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${unit === 0 ? value.toFixed(0) : value.toFixed(2)} ${units[unit]}`;
}

async function readPrivateIPv6() {
  try {
    return (await VPNService.GetPrivateIPv6()) || "";
  } catch {
    return "";
  }
}

const ICONS = {
  shield: Shield,
  power: Power,
  server: Server,
  activity: Gauge,
  network: EthernetPort,
  download: ArrowDownToLine,
  upload: ArrowUpToLine,
  clock: Timer,
  copy: Copy,
  check: Check,
  info: Info,
};

function Icon({ name, size = 20, ...props }) {
  const Component = ICONS[name];
  return Component ? (
    <Component
      size={size}
      strokeWidth={1.8}
      aria-hidden="true"
      {...props}
    />
  ) : null;
}

export default function App() {
  const [logoUnavailable, setLogoUnavailable] = useState(false);
  const [serverIP, setServerIP] = useState(DEFAULT_SERVER);
  const [selfIP, setSelfIP] = useState(DEFAULT_SERVER);
  const [activeServer, setActiveServer] = useState("");
  const [connected, setConnected] = useState(null);
  const [operation, setOperation] = useState("");
  const [privateIP, setPrivateIP] = useState("");
  const [privateIPv6, setPrivateIPv6] = useState("");
  const [transfer, setTransfer] = useState(null);
  const [transferError, setTransferError] = useState(false);
  const [ping, setPing] = useState(null);
  const [pingChecking, setPingChecking] = useState(false);
  const [startedAt, setStartedAt] = useState(null);
  const [seconds, setSeconds] = useState(0);
  const [message, setMessage] = useState(null);
  const [copied, setCopied] = useState("");
  const [location, setLocation] = useState(null);
  const [locationState, setLocationState] = useState("idle");
  const [locationError, setLocationError] = useState("");
  const [locationRetry, setLocationRetry] = useState(0);
  const locationCache = useRef(new Map());
  const pending = useRef(false);
  const copyTimeout = useRef(null);

  const busy = operation !== "";
  const target = connected ? activeServer : serverIP.trim();
  const isSelf = !connected && (target === selfIP || target === DEFAULT_SERVER);
  const validIP = isIPv4(serverIP);
  const status = operation || (
    connected === null ? (message ? "Status unknown" : "Checking status") : connected ? "Connected" : "Disconnected"
  );

  // Read actual backend state, not the text returned by Start/Stop.
  async function syncStatus() {
    const running = await VPNService.IsRunning();
    setConnected(running);
    if (running) {
      try {
        const [ip, server, ipv6] = await Promise.all([
          VPNService.GetPrivateIP(),
          VPNService.GetActiveServerIP(),
          readPrivateIPv6(),
        ]);
        setPrivateIP(ip || "");
        setPrivateIPv6(ipv6);
        setActiveServer(server || "");
        if (server) setServerIP(server);
      } catch {
        setPrivateIP("");
        setPrivateIPv6("");
      }
    } else {
      setPrivateIP("");
      setPrivateIPv6("");
      setTransfer(null);
      setTransferError(false);
      setCopied("");
      setActiveServer("");
      setStartedAt(null);
      setSeconds(0);
    }
    return running;
  }

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const running = await VPNService.IsRunning();
        if (cancelled) return;
        setConnected(running);
        if (running) {
          const [ip, server, ipv6] = await Promise.all([
            VPNService.GetPrivateIP(),
            VPNService.GetActiveServerIP(),
            readPrivateIPv6(),
          ]);
          if (!cancelled) {
            setPrivateIP(ip || "");
            setPrivateIPv6(ipv6);
            setActiveServer(server || "");
            if (server) setServerIP(server);
          }
        }
      } catch (error) {
        if (!cancelled) setMessage({ text: String(error), type: "error" });
      }
    })();
    return () => { cancelled = true; clearTimeout(copyTimeout.current); };
  }, []);

  // Discover our public IPv4 only while disconnected. Do not overwrite a server
  // address that the user has entered while the lookup is in progress.
  useEffect(() => {
    if (connected !== false || selfIP !== DEFAULT_SERVER) return;

    let cancelled = false;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 5000);

    (async () => {
      try {
        const response = await fetch("https://api.ipify.org?format=json", {
          signal: controller.signal,
          cache: "no-store",
        });
        if (!response.ok) return;
        const { ip } = await response.json();

        if (!cancelled && !controller.signal.aborted &&
            typeof ip === "string" && isIPv4(ip)) {
          setSelfIP(ip);
          setServerIP((current) => current === DEFAULT_SERVER ? ip : current);
        }
      } catch {
        // Keep the local fallback if public IP detection is unavailable.
      } finally {
        clearTimeout(timer);
      }
    })();

    return () => {
      cancelled = true;
      controller.abort();
      clearTimeout(timer);
    };
  }, [connected, selfIP]);

  // Poll the selected server, including before VPN connection.
  // Sequential requests + cancellation guard prevent stale latency results.
  useEffect(() => {
    let cancelled = false;
    let timer;
    setPing(null);
    setPingChecking(false);

    if (isSelf) {
      setPing(0);
      return;
    }

    if (!isIPv4(target) || busy || connected === null) return;

    async function measure() {
      setPingChecking(true);
      try {
        const ms = await VPNService.PingInMS(target);
        if (!cancelled) setPing(ms >= 0 ? ms : -1);
      } catch {
        if (!cancelled) setPing(-1);
      } finally {
        if (!cancelled) {
          setPingChecking(false);
          timer = setTimeout(measure, PING_INTERVAL);
        }
      }
    }

    setPingChecking(true);
    timer = setTimeout(measure, 350);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [target, busy, connected, isSelf]);

  // Wails returns the Go tuple as [OutBytes, InBytes].
  // Wait for each request to finish before scheduling the next one.
  useEffect(() => {
    if (!connected) {
      setTransfer(null);
      setTransferError(false);
      return;
    }
    if (busy) return;

    let cancelled = false;
    let timer;

    async function pollTransfer() {
      try {
        const result = await VPNService.GetDataTransfer();
        if (!Array.isArray(result) || result.length !== 2 ||
            !result.every((n) => Number.isFinite(n) && n >= 0)) {
          throw new Error("Invalid transfer counters");
        }

        if (!cancelled) {
          const [outBytes, inBytes] = result;
          setTransfer({ outBytes, inBytes });
          setTransferError(false);
        }
      } catch {
        if (!cancelled) {
          setTransfer(null);
          setTransferError(true);
        }
      } finally {
        if (!cancelled) timer = setTimeout(pollTransfer, TRANSFER_INTERVAL);
      }
    }

    pollTransfer();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [connected, busy, activeServer]);

  // Geolocate the selected public server IP only when it changes.
  // This never blocks the VPN connection or the latency polling.
  useEffect(() => {
    let cancelled = false;
    let timer;
    setLocation(null);
    setLocationError("");
    if (!isIPv4(target) || target === DEFAULT_SERVER) {
      setLocationState("idle");
      return;
    }
    const cached = locationCache.current.get(target);
    if (cached && Date.now() - cached.at < LOCATION_TTL) {
      setLocation(cached.value);
      setLocationState("ready");
      return;
    }
    setLocationState("loading");
    timer = setTimeout(async () => {
      try {
        const result = await VPNService.GetServerLocation(target);
        if (cancelled) return;
        if (!result || !Number.isFinite(result.latitude) ||
          !Number.isFinite(result.longitude)) {
          throw new Error("No coordinates returned");
        }
        locationCache.current.set(target, { value: result, at: Date.now() });
        setLocation(result);
        setLocationState("ready");
      } catch (error) {
        if (!cancelled) {
          setLocationError(String(error));
          setLocationState("error");
        }
      }
    }, 650);
    return () => { cancelled = true; clearTimeout(timer); };
  }, [target, locationRetry]);

  useEffect(() => {
    if (!connected || startedAt === null) return;
    const tick = () => setSeconds(Math.floor((Date.now() - startedAt) / 1000));
    tick();
    const timer = setInterval(tick, 1000);
    return () => clearInterval(timer);
  }, [connected, startedAt]);

  async function toggleVPN() {
    if (pending.current) return;
    pending.current = true;
    setMessage(null);

    try {
      if (connected === null) {
        setOperation("Checking status");
        await syncStatus();
        return;
      }

      if (connected) {
        setOperation("Disconnecting");
        const result = await VPNService.Stop();
        const running = await syncStatus();
        setMessage({
          text: result || (running ? "VPN is still running." : "VPN disconnected."),
          type: running ? "error" : "success",
        });
      } else {
        if (!validIP) {
          setMessage({ text: "Enter a valid IPv4 server address.", type: "error" });
          return;
        }
        const selectedServer = serverIP.trim();
        setOperation("Connecting");
        const result = await VPNService.Start(selectedServer);
        const running = await syncStatus();
        if (running) {
          setActiveServer(selectedServer);
          setStartedAt(Date.now());
        }
        setMessage({
          text: result || (running ? "VPN connected." : "Connection failed."),
          type: running ? "success" : "error",
        });
      }
    } catch (error) {
      setMessage({ text: String(error), type: "error" });
      try { await syncStatus(); } catch { setConnected(null); }
    } finally {
      pending.current = false;
      setOperation("");
    }
  }

  async function copyPrivateIP(address, family) {
    try {
      await navigator.clipboard.writeText(address);
      setCopied(family);
      clearTimeout(copyTimeout.current);
      copyTimeout.current = setTimeout(() => setCopied(""), 1500);
    } catch {
      setMessage({ text: "Couldn't copy automatically. You can select the IP address to copy it.", type: "error" });
    }
  }

  const pingText = isSelf ? "0 ms" : ping === null
    ? (pingChecking ? "Checking…" : "—")
    : ping < 0 ? "Unreachable" : `${ping} ms`;
  const pingClass = isSelf ? "good" : ping === null ? "neutral"
    : ping < 0 ? "bad" : ping < 80 ? "good" : ping < 150 ? "fair" : "bad";
  const transferCaption = transferError ? "Counters unavailable"
    : connected ? (transfer ? "LIVE · ~1s" : "Reading counters…") : "NO ACTIVE SESSION";
  const uploadText = connected ? formatBytes(transfer?.outBytes) : "0 B";
  const downloadText = connected ? formatBytes(transfer?.inBytes) : "0 B";
  const currentLocation = location?.ip === target ? location : null;
  const actionText = busy ? `${operation}…`
    : connected === null ? "Check status" : connected ? "Disconnect" : "Connect";

  return (
    <main className="nv-app">
      <div className="nv-shell">
        <header className="nv-header">
          <div className="nv-brand">
            <div className={`nv-logo ${logoUnavailable ? "" : "nv-logo-custom"}`}>
              {logoUnavailable ? <Icon name="shield" size={23} /> : (
                <img
                  src={`${import.meta.env.BASE_URL}appicon.png`}
                  alt=""
                  className="nv-logo-image"
                  onError={() => setLogoUnavailable(true)}
                />
              )}
            </div>
            <div>
              <h1>not<span>VPN</span></h1>
              <p>DESKTOP CLIENT</p>
            </div>
          </div>
        </header>

        <div className="nv-dashboard">
          <section className={`nv-hero ${connected ? "is-online" : ""}`}>
            <div className="nv-power-area">
              <div className="nv-orbit" />
              <div className="nv-orbit nv-orbit-outer" />
              <button
                className={`nv-power ${busy ? "is-busy" : ""}`}
                onClick={toggleVPN}
                disabled={busy || (connected === false && !validIP)}
                aria-label={actionText}
              >
                {busy ? <span className="nv-spinner" /> : <Icon name="power" size={39} />}
              </button>
            </div>
            <h2>{busy ? `${operation}…` : status}</h2>
            <p>{connected ? "Your local VPN tunnel is running."
              : connected === null ? "Checking your VPN service."
              : "Connect to your selected server."}</p>
            <div className="nv-duration">
              <Icon name="clock" size={15} />
              <span>{connected && startedAt === null ? "--:--:--" : formatDuration(seconds)}</span>
            </div>
          </section>

          <section className="nv-section nv-connection" aria-label="Connection details">
            <div className="nv-section-heading">
              <h3>Connection details</h3>
            </div>
            <div className="nv-metrics">
              <article className="nv-metric">
                <div className="nv-metric-label"><Icon name="activity" size={17} /> Latency</div>
                <div className={`nv-metric-value nv-ping-${pingClass}`}>{pingText}</div>
                <div className="nv-metric-caption">
                  {isSelf ? "Local device" : pingChecking && ping !== null ? "Server round-trip" : "Server round-trip"}
                </div>
              </article>
              <article className="nv-metric">
                <div className="nv-metric-label"><Icon name="network" size={17} /> Private IPv4</div>
                <div className="nv-ip-row">
                  <div className="nv-metric-value nv-ip">{privateIP || "—"}</div>
                  {privateIP && <button className="nv-copy" onClick={() => copyPrivateIP(privateIP, "ipv4")}
                    title={copied === "ipv4" ? "Copied" : "Copy private IPv4"} aria-label={copied === "ipv4" ? "Copied" : "Copy private IPv4"}>
                    <Icon name={copied === "ipv4" ? "check" : "copy"} size={15} />
                  </button>}
                </div>
                <div className="nv-metric-caption">{privateIP ? "Assigned by server" : "Not assigned"}</div>
              </article>
              <article className="nv-metric nv-ipv6-card">
                <div className="nv-metric-label"><Icon name="network" size={15} /> Private IPv6</div>
                <div className="nv-ip-row nv-ipv6-row">
                  <div className="nv-ip nv-ipv6" title={privateIPv6 || undefined}>
                    {privateIPv6 || "—"}
                  </div>
                  {privateIPv6 && <button className="nv-copy" onClick={() => copyPrivateIP(privateIPv6, "ipv6")}
                    title={copied === "ipv6" ? "Copied" : "Copy private IPv6"} aria-label={copied === "ipv6" ? "Copied" : "Copy private IPv6"}>
                    <Icon name={copied === "ipv6" ? "check" : "copy"} size={15} />
                  </button>}
                </div>
              </article>
            </div>
          </section>

          <section className="nv-section nv-transfer" aria-label="Session data transfer">
            <div className="nv-section-heading">
              <h3>Data transfer</h3>
            </div>
            <div className="nv-metrics">
              <article className="nv-metric nv-transfer-card nv-download">
                <div className="nv-metric-label"><Icon name="download" size={16} /> Download</div>
                <div className="nv-metric-value">{downloadText}</div>
                <div className="nv-metric-caption">Received this session</div>
              </article>
              <article className="nv-metric nv-transfer-card nv-upload">
                <div className="nv-metric-label"><Icon name="upload" size={16} /> Upload</div>
                <div className="nv-metric-value">{uploadText}</div>
                <div className="nv-metric-caption">Sent this session</div>
              </article>
            </div>
          </section>

          <section className="nv-location" aria-label={isSelf ? "Your location" : "Server location"}>
            <div className="nv-section-heading">
              <h3>{isSelf ? "Your location" : "Server location"}</h3>
            </div>
            <div className="nv-location-card">
              <ServerMap location={currentLocation} />
              <div className="nv-location-info">
                <span className="nv-flag" aria-hidden="true">
                  {countryFlag(currentLocation?.country_code)}
                </span>
                <div className="nv-location-name">
                  <strong>{currentLocation
                    ? [currentLocation.city, currentLocation.country].filter(Boolean).join(", ")
                    : locationState === "loading" && isIPv4(target)
                      ? "Locating server…"
                      : locationState === "error" && isIPv4(target)
                        ? "Location unavailable"
                        : isSelf ? "Local device" : "Enter a server IP"}</strong>
                  <span>{target || "No server selected"}</span>
                </div>
                {currentLocation && <span className="nv-location-tag"></span>}
                {locationState === "error" && isIPv4(target) &&
                  <button className="nv-retry" title={locationError}
                    onClick={() => setLocationRetry((value) => value + 1)}>Retry</button>}
              </div>
            </div>
          </section>

          <section className="nv-server" aria-label="Server settings">
            <label htmlFor="nv-server-ip">VPN server</label>
            <div className={`nv-input-wrap ${!validIP && serverIP && !connected ? "is-invalid" : ""}`}>
              <Icon name="server" size={19} />
              <input
                id="nv-server-ip" type="text" value={connected ? activeServer || "" : serverIP}
                onChange={(event) => setServerIP(event.target.value)}
                onKeyDown={(event) => { if (event.key === "Enter" && !connected && validIP) toggleVPN(); }}
                disabled={Boolean(connected) || busy || connected === null}
                placeholder={connected ? "Active server unavailable" : "Enter server IPv4 address"}
                spellCheck={false} autoComplete="off" aria-invalid={!validIP && !connected}
              />
              <span className="nv-port">:9434</span>
            </div>
            {!validIP && !connected && serverIP && <p className="nv-validation">Use an IPv4 address, without a port.</p>}
            <button className={`nv-action ${connected ? "nv-disconnect" : ""}`}
              onClick={toggleVPN} disabled={busy || (connected === false && !validIP)}>
              {busy ? <span className="nv-spinner nv-spinner-small" /> : <Icon name="power" size={18} />}
              {actionText}
            </button>
            {message && (
              <div className={`nv-message nv-message-${message.type}`} role="status">
                <Icon name={message.type === "success" ? "check" : "info"} size={17} />
                <span>{message.text}</span>
              </div>
            )}
          </section>
        </div>

        <footer className="nv-footer">
          <span>notVPN v0.1.0</span>
        </footer>
      </div>
    </main>
  );
}

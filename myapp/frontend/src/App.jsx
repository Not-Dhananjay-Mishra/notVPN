import { useEffect, useRef, useState } from "react";
import { VPNService } from "../bindings/changeme";
import { geoNaturalEarth1, geoPath, geoGraticule10 } from "d3-geo";
import { feature } from "topojson-client";
import world from "world-atlas/countries-110m.json";
import "./App.css";

const DEFAULT_SERVER = "159.223.53.140";
const PING_INTERVAL = 5000;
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
  if (!/^[A-Z]{2}$/.test(code || "")) return "🌐";
  return String.fromCodePoint(...[...code].map(
    (char) => 127397 + char.charCodeAt(0)
  ));
}

function ServerMap({ location }) {
  const [zoomed, setZoomed] = useState(false);
  const point = location && Number.isFinite(location.longitude) &&
    Number.isFinite(location.latitude)
      ? mapProjection([location.longitude, location.latitude])
      : null;
  useEffect(() => { setZoomed(false); }, [location?.ip]);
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

function Icon({ name, size = 20, ...props }) {
  const paths = {
    shield: <path d="M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11z" />,
    power: <><path d="M18.36 6.64a9 9 0 1 1-12.72 0" /><path d="M12 2v10" /></>,
    server: <><rect x="3" y="3" width="18" height="8" rx="2" /><rect x="3" y="13" width="18" height="8" rx="2" /><path d="M7 7h.01M7 17h.01M11 7h6M11 17h6" /></>,
    activity: <path d="M3 12h4l3-8 4 16 3-8h4" />,
    network: <><rect x="8" y="2" width="8" height="5" rx="1" /><rect x="2" y="17" width="7" height="5" rx="1" /><rect x="15" y="17" width="7" height="5" rx="1" /><path d="M12 7v5M5.5 17v-5h13v5" /></>,
    clock: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
    copy: <><rect x="8" y="8" width="12" height="12" rx="2" /><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" /></>,
    check: <path d="m5 12 4 4L19 6" />,
    info: <><circle cx="12" cy="12" r="9" /><path d="M12 11v5M12 8h.01" /></>,
  };
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none"
      stroke="currentColor" strokeWidth="1.7" strokeLinecap="round"
      strokeLinejoin="round" aria-hidden="true" {...props}>
      {paths[name]}
    </svg>
  );
}

export default function App() {
  const [serverIP, setServerIP] = useState(DEFAULT_SERVER);
  const [activeServer, setActiveServer] = useState("");
  const [connected, setConnected] = useState(null);
  const [operation, setOperation] = useState("");
  const [privateIP, setPrivateIP] = useState("");
  const [ping, setPing] = useState(null);
  const [pingChecking, setPingChecking] = useState(false);
  const [startedAt, setStartedAt] = useState(null);
  const [seconds, setSeconds] = useState(0);
  const [message, setMessage] = useState(null);
  const [copied, setCopied] = useState(false);
  const [location, setLocation] = useState(null);
  const [locationState, setLocationState] = useState("idle");
  const [locationError, setLocationError] = useState("");
  const [locationRetry, setLocationRetry] = useState(0);
  const locationCache = useRef(new Map());
  const pending = useRef(false);
  const copyTimeout = useRef(null);

  const busy = operation !== "";
  const target = connected ? activeServer : serverIP.trim();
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
        const [ip, server] = await Promise.all([
          VPNService.GetPrivateIP(),
          VPNService.GetActiveServerIP(),
        ]);
        setPrivateIP(ip || "");
        setActiveServer(server || "");
        if (server) setServerIP(server);
      } catch {
        setPrivateIP("");
      }
    } else {
      setPrivateIP("");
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
          const [ip, server] = await Promise.all([
            VPNService.GetPrivateIP(),
            VPNService.GetActiveServerIP(),
          ]);
          if (!cancelled) {
            setPrivateIP(ip || "");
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

  // Poll the selected server, including before VPN connection.
  // Sequential requests + cancellation guard prevent stale latency results.
  useEffect(() => {
    let cancelled = false;
    let timer;
    setPing(null);
    setPingChecking(false);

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
  }, [target, busy, connected]);

  // Geolocate the selected public server IP only when it changes.
  // This never blocks the VPN connection or the latency polling.
  useEffect(() => {
    let cancelled = false;
    let timer;
    setLocation(null);
    setLocationError("");
    if (!isIPv4(target)) {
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

  async function copyPrivateIP() {
    try {
      await navigator.clipboard.writeText(privateIP);
      setCopied(true);
      clearTimeout(copyTimeout.current);
      copyTimeout.current = setTimeout(() => setCopied(false), 1500);
    } catch {
      setMessage({ text: "Couldn't copy automatically. You can select the IP address to copy it.", type: "error" });
    }
  }

  const pingText = ping === null
    ? (pingChecking ? "Checking…" : "—")
    : ping < 0 ? "Unreachable" : `${ping} ms`;
  const pingClass = ping === null ? "neutral"
    : ping < 0 ? "bad" : ping < 80 ? "good" : ping < 150 ? "fair" : "bad";
  const currentLocation = location?.ip === target ? location : null;
  const actionText = busy ? `${operation}…`
    : connected === null ? "Check status" : connected ? "Disconnect" : "Connect";

  return (
    <main className="nv-app">
      <div className="nv-shell">
        <header className="nv-header">
          <div className="nv-brand">
            <div className="nv-logo"><Icon name="shield" size={23} /></div>
            <div>
              <h1>not<span>VPN</span></h1>
              <p>DESKTOP CLIENT</p>
            </div>
          </div>
          <div className={`nv-badge ${connected ? "is-online" : ""} ${busy ? "is-busy" : ""}`} role="status">
            <span className="nv-dot" />
            {busy ? `${operation}…` : status}
          </div>
        </header>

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

        <section className="nv-section" aria-label="Connection details">
          <div className="nv-section-heading">
            <h3>Connection details</h3>
            <span>UDP / TUN</span>
          </div>
          <div className="nv-metrics">
            <article className="nv-metric">
              <div className="nv-metric-label"><Icon name="activity" size={17} /> Latency</div>
              <div className={`nv-metric-value nv-ping-${pingClass}`}>{pingText}</div>
              <div className="nv-metric-caption">
                {pingChecking && ping !== null ? "Refreshing…" : "Server round-trip"}
              </div>
            </article>
            <article className="nv-metric">
              <div className="nv-metric-label"><Icon name="network" size={17} /> Private IP</div>
              <div className="nv-ip-row">
                <div className="nv-metric-value nv-ip">{privateIP || "—"}</div>
                {privateIP && <button className="nv-copy" onClick={copyPrivateIP}
                  title={copied ? "Copied" : "Copy private IP"} aria-label={copied ? "Copied" : "Copy private IP"}>
                  <Icon name={copied ? "check" : "copy"} size={15} />
                </button>}
              </div>
              <div className="nv-metric-caption">{privateIP ? "Assigned by server" : "Not assigned"}</div>
            </article>
          </div>
        </section>

        <section className="nv-location" aria-label="Server location">
          <div className="nv-section-heading">
            <h3>Server location</h3>
            <span>IP GEOLOCATION</span>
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
                      : "Enter a server IP"}</strong>
                <span>{target || "No server selected"}</span>
              </div>
              {currentLocation && <span className="nv-location-tag">APPROX.</span>}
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

        <footer className="nv-footer">
          <span><span className="nv-footer-dot" /> Latency updates ~5s</span>
          <span>notVPN v0.1.0</span>
        </footer>
      </div>
    </main>
  );
}

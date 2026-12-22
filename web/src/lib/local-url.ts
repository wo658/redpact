// localUrl is where a link to a web server on this machine leads. Browsers
// send a host's cookies to every port on it, so a server on Redpact's own
// host is opened by the loopback's other name: it must not get Redpact's
// token.
export function localUrl(url: string) {
  const own = window.location.hostname;
  const other = { "127.0.0.1": "localhost", localhost: "127.0.0.1" }[own];
  const prefix = "http://" + own + ":";
  return other && url.startsWith(prefix) ? "http://" + other + ":" + url.slice(prefix.length) : url;
}

/**
 * Cloudflare Pages advanced-mode worker.
 *
 * The Next.js app is a static export, so this worker owns every request. It
 * serves the exported assets and proxies `/svc/*` to the Go API on the same
 * origin.
 *
 * The journal is not gated here: the API requires a signed-in user session,
 * so the same login that unlocks the profile unlocks My Bets.
 *
 * Deployed as `out/_worker.js` (copied from `public/` by `next build`).
 */
const API_PREFIX = "/svc";

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (
      url.pathname === API_PREFIX ||
      url.pathname.startsWith(`${API_PREFIX}/`)
    ) {
      return proxyToApi(request, env, url);
    }

    const response = await env.ASSETS.fetch(request);
    if (response.status !== 404) return response;

    const notFound = await env.ASSETS.fetch(
      new URL("/404.html", url).toString(),
    );
    if (!notFound.ok) return response;

    return new Response(notFound.body, {
      status: 404,
      headers: notFound.headers,
    });
  },
};

/* ----------------------------------------------------------------- proxy */

/**
 * Forward a request to the Go API and stream the response back. Reads are open;
 * the only writes allowed from the browser are recording, correcting and
 * deleting a paper pick, recording or deleting a paper slip, signing in, and
 * the admin reconciliation retry.
 */
async function proxyToApi(request, env, url) {
  const origin = (env.API_ORIGIN ?? "").trim().replace(/\/+$/, "");
  if (!origin) {
    return json(
      { error: "API_ORIGIN is not configured for this deployment" },
      503,
    );
  }
  const method = request.method;
  const isRead = method === "GET" || method === "HEAD";
  // The static site only writes paper picks: recording, correcting and deleting
  // one. Correcting is a PATCH, so it has to be allowed here too or the edit
  // form fails with 405 before it ever reaches the API. Every other API write
  // stays closed to the browser.
  const isPaperPickWrite =
    (method === "POST" || method === "PATCH" || method === "DELETE") &&
    url.pathname.startsWith(`${API_PREFIX}/api/v1/paper-picks`);
  // Signing in, out and changing a password are the only other browser writes.
  // Each is validated against the database by the API, not by this proxy.
  // Editing your own settings (the paper pick stake) is a PATCH on /auth/me.
  // A paper slip is recorded as one accumulator. Its POST and DELETE need the
  // same write permission as a single paper pick, on their own exact paths.
  const isPaperSlipWrite =
    (method === "POST" &&
      url.pathname === `${API_PREFIX}/api/v1/paper-slips`) ||
    (method === "DELETE" &&
      /^\/svc\/api\/v1\/paper-slips\/\d+$/.test(url.pathname));
  const isAuthWrite =
    ((method === "POST" || method === "DELETE") &&
      ["/login", "/logout", "/password", "/avatar"].some((suffix) =>
        url.pathname === `${API_PREFIX}/api/v1/auth${suffix}`,
      )) ||
    (method === "PATCH" &&
      url.pathname === `${API_PREFIX}/api/v1/auth/me`);
  const isAdminWrite =
    method === "POST" &&
    /^\/svc\/api\/v1\/admin\/corner-reconciliation\/\d+\/retry$/.test(url.pathname);
  if (!isRead && !isPaperPickWrite && !isPaperSlipWrite && !isAuthWrite && !isAdminWrite) {
    return json({ error: "method not allowed" }, 405);
  }

  const target = new URL(
    `${url.pathname.slice(API_PREFIX.length)}${url.search}`,
    origin,
  );

  const headers = new Headers(request.headers);
  // The user's own bearer token is forwarded so the API can identify them; only
  // the infrastructure headers are stripped.
  for (const name of [
    "host",
    "cf-connecting-ip",
    "cf-connecting-ipv6",
    "cf-ipcountry",
    "cf-ray",
    "cf-visitor",
    "x-forwarded-proto",
    "x-real-ip",
  ]) {
    headers.delete(name);
  }
  headers.set("x-forwarded-host", url.host);

  // Writes are read as bytes, not text: an avatar upload is a binary multipart
  // body that text() would corrupt. Paper-pick JSON reads identically.
  const body = isRead ? undefined : await request.arrayBuffer();

  let upstream;
  try {
    upstream = await fetch(target, {
      method: request.method,
      headers,
      body,
      redirect: "manual",
    });
  } catch (error) {
    return json(
      {
        error: "upstream unreachable",
        detail: error instanceof Error ? error.message : String(error),
      },
      502,
    );
  }

  const responseHeaders = new Headers(upstream.headers);
  // The runtime already decoded the body, so the upstream encoding headers
  // no longer describe it. The API sets no-store on JSON; media keeps its own
  // cache headers so crests are not re-fetched on every render.
  responseHeaders.delete("content-encoding");
  responseHeaders.delete("content-length");
  if (!responseHeaders.has("cache-control")) {
    responseHeaders.set("cache-control", "no-store");
  }

  return new Response(upstream.body, {
    status: upstream.status,
    statusText: upstream.statusText,
    headers: responseHeaders,
  });
}

function json(body, status) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "cache-control": "no-store",
    },
  });
}


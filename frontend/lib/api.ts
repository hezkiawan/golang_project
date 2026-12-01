import { CompactEncrypt, compactDecrypt, importJWK, base64url } from "jose";

// NEXT_PUBLIC_ENC_ENABLED=false turns encryption off for debugging (development only).
const ENC_ENABLED = process.env.NEXT_PUBLIC_ENC_ENABLED !== "false";

// One shared promise, so ten requests at once fetch the key only once.
let serverKeyPromise: ReturnType<typeof loadServerKey> | null = null;

// How far the server clock is ahead of this computer, in milliseconds.
let clockOffsetMs = 0;

async function loadServerKey() {
    const res = await fetch("/api/auth/jwks");
    if (!res.ok) throw new Error("could not load the encryption key");

    // The Date header is the server's clock. A user whose clock is wrong
    // would otherwise fail the 2-minute iat check on every request.
    const serverDate = res.headers.get("Date");
    if (serverDate) clockOffsetMs = Date.parse(serverDate) - Date.now();

    const jwks = await res.json();
    const jwk = jwks.keys[0];
    const key = await importJWK(jwk, "RSA-OAEP-256");
    return { key, kid: jwk.kid as string };
}

function getServerKey() {
    if (!serverKeyPromise) {
        // On failure, forget the promise so the next request tries again.
        serverKeyPromise = loadServerKey().catch((err) => {
            serverKeyPromise = null;
            throw err;
        });
    }
    return serverKeyPromise;
}

// apiFetch works like fetch, but encrypts the request and decrypts the response.
// It returns a normal Response, so callers keep using res.ok and res.json().
export async function apiFetch(path: string, init: RequestInit = {}): Promise<Response> {
    if (!ENC_ENABLED) return fetch(path, init);

    const { key, kid } = await getServerKey();

    // 1. A fresh response key for this request only.
    const rk = crypto.getRandomValues(new Uint8Array(32));

    // 2. The envelope: same fields as the Go struct payloadcrypto.Envelope.
    const envelope: Record<string, unknown> = {
        iat: Math.floor((Date.now() + clockOffsetMs) / 1000),
        jti: crypto.randomUUID(),
        rk: base64url.encode(rk),
    };
    if (typeof init.body === "string") envelope.body = JSON.parse(init.body);

    // 3. Encrypt it to the server's public key.
    const jwe = await new CompactEncrypt(new TextEncoder().encode(JSON.stringify(envelope)))
        .setProtectedHeader({ alg: "RSA-OAEP-256", enc: "A256GCM", kid })
        .encrypt(key);

    // 4. GET can't have a body, so its envelope goes in a header.
    const method = (init.method ?? "GET").toUpperCase();
    const headers = new Headers(init.headers);
    let body: string | undefined;
    if (method === "GET" || method === "HEAD") {
        headers.set("X-Enc-Envelope", jwe);
    } else {
        headers.set("Content-Type", "application/jose");
        body = jwe;
    }

    const res = await fetch(path, { ...init, method, headers, body });

    // 5. 204 and 304 never have a body, so there is nothing to decrypt.
    if (res.status === 204 || res.status === 304) {
        return new Response(null, { status: res.status, statusText: res.statusText, headers: res.headers });
    }

    // 6. A plain response: the middleware's own 400 "bad request", or an error from the proxy.
    if (!res.headers.get("Content-Type")?.startsWith("application/jose")) return res;

    // 7. Decrypt with our response key. Only "dir" + A256GCM are allowed.
    const { plaintext } = await compactDecrypt(await res.text(), rk, {
        keyManagementAlgorithms: ["dir"],
        contentEncryptionAlgorithms: ["A256GCM"],
    });

    const plainHeaders = new Headers(res.headers);
    plainHeaders.set("Content-Type", "application/json");
    return new Response(new TextDecoder().decode(plaintext), {
        status: res.status,
        statusText: res.statusText,
        headers: plainHeaders,
    });
}
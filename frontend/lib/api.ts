import { CipherSuite, KDF_HKDF_SHA384, AEAD_AES_256_GCM } from "hpke";
import { KEM_MLKEM1024_P384 } from "@panva/hpke-noble";
import { compactDecrypt, base64url } from "jose";

// NEXT_PUBLIC_ENC_ENABLED=false turns encryption off for debugging (development only).
const ENC_ENABLED = process.env.NEXT_PUBLIC_ENC_ENABLED !== "false";

// Protocol constants — must match internal/payloadcrypto/keys.go on the Go backend.
const HPKE_VERSION = "hpke1";
const HPKE_ALGORITHM = "HPKE-MLKEM1024-P384-HKDF-SHA384-A256GCM";
const HPKE_INFO = new TextEncoder().encode("homefix-api-v1");

// RFC 9180 HPKE cipher suite:
//   - KEM:  MLKEM1024-P384 (NIST FIPS 203 Level 5 ML-KEM-1024 + P-384 classical curve)
//   - KDF:  HKDF-SHA384
//   - AEAD: AES-256-GCM
const hpkeSuite = new CipherSuite(
    KEM_MLKEM1024_P384,
    KDF_HKDF_SHA384,
    AEAD_AES_256_GCM
);

// One shared promise in RAM so parallel requests fetch /api/auth/jwks only once.
let serverKeyPromise: ReturnType<typeof loadServerKey> | null = null;

// How far the server clock is ahead of this computer, in milliseconds.
let clockOffsetMs = 0;

async function loadServerKey() {
    // Step 1: Download the server's public key bundle (same /api/auth/jwks endpoint).
    const res = await fetch("/api/auth/jwks");
    if (!res.ok) throw new Error("could not load the encryption key");

    // Step 2: Sync clock offset from the server's Date header so the 2-minute iat check succeeds.
    const serverDate = res.headers.get("Date");
    if (serverDate) clockOffsetMs = Date.parse(serverDate) - Date.now();

    // Step 3: Validate the advertised algorithm and deserialize the 1,665-byte MLKEM1024-P384 public key.
    const jwks = await res.json();
    const entry = jwks.keys?.[0];
    if (!entry || entry.alg !== HPKE_ALGORITHM || typeof entry.pub !== "string") {
        throw new Error("unsupported server encryption key");
    }

    const rawPubBytes = base64url.decode(entry.pub);
    const key = await hpkeSuite.DeserializePublicKey(rawPubBytes);
    return { key, kid: entry.kid as string };
}

function getServerKey() {
    if (!serverKeyPromise) {
        // On failure, clear the cached promise so the next request retries cleanly.
        serverKeyPromise = loadServerKey().catch((err) => {
            serverKeyPromise = null;
            throw err;
        });
    }
    return serverKeyPromise;
}

// apiFetch works like fetch, but encrypts requests with Post-Quantum Hybrid HPKE (MLKEM1024-P384)
// and decrypts responses with the ephemeral 32-byte AES-256-GCM response key (rk).
export async function apiFetch(path: string, init: RequestInit = {}): Promise<Response> {
    if (!ENC_ENABLED) return fetch(path, init);

    const { key, kid } = await getServerKey();

    // Step 1: Generate a fresh 32-byte response key (rk) in RAM for this single request only.
    const rk = crypto.getRandomValues(new Uint8Array(32));

    // Step 2: Build the exact same Envelope struct as Go's payloadcrypto.Envelope.
    const envelope: Record<string, unknown> = {
        iat: Math.floor((Date.now() + clockOffsetMs) / 1000),
        jti: crypto.randomUUID(),
        rk: base64url.encode(rk),
    };
    if (typeof init.body === "string") envelope.body = JSON.parse(init.body);

    // Step 3: Encrypt with Hybrid Post-Quantum HPKE (ML-KEM-1024 + P-384 + HKDF-SHA384 + AES-256-GCM).
    //   - encapsulatedSecret: 1,665 bytes (1,568B ML-KEM-1024 + 97B P-384)
    //   - ciphertext: AES-256-GCM encrypted Envelope JSON + 16-byte authentication tag
    const plaintext = new TextEncoder().encode(JSON.stringify(envelope));
    const { encapsulatedSecret, ciphertext } = await hpkeSuite.Seal(key, plaintext, {
        info: HPKE_INFO,
    });

    // Step 4: Pack into compact 4-part format: hpke1.<kid>.<b64url(enc)>.<b64url(ct)>
    const compact = [
        HPKE_VERSION,
        kid,
        base64url.encode(encapsulatedSecret),
        base64url.encode(ciphertext),
    ].join(".");

    // Step 5: GET/HEAD cannot carry a body, so put the envelope in X-Enc-Envelope;
    // POST/PUT/PATCH/DELETE send it as the body with Content-Type: application/hpke.
    const method = (init.method ?? "GET").toUpperCase();
    const headers = new Headers(init.headers);
    let body: string | undefined;
    if (method === "GET" || method === "HEAD") {
        headers.set("X-Enc-Envelope", compact);
    } else {
        headers.set("Content-Type", "application/hpke");
        body = compact;
    }

    const res = await fetch(path, { ...init, method, headers, body });

    // Step 6: 204 and 304 have no response body to decrypt.
    if (res.status === 204 || res.status === 304) {
        return new Response(null, { status: res.status, statusText: res.statusText, headers: res.headers });
    }

    // Step 7: Plain response (e.g. middleware 400 "bad request" or proxy error) — return as-is.
    if (!res.headers.get("Content-Type")?.startsWith("application/jose")) return res;

    // Step 8: Decrypt the server's AES-256-GCM JWE response with our ephemeral rk (unchanged!).
    const { plaintext: responsePlaintext } = await compactDecrypt(await res.text(), rk, {
        keyManagementAlgorithms: ["dir"],
        contentEncryptionAlgorithms: ["A256GCM"],
    });

    const plainHeaders = new Headers(res.headers);
    plainHeaders.set("Content-Type", "application/json");
    return new Response(new TextDecoder().decode(responsePlaintext), {
        status: res.status,
        statusText: res.statusText,
        headers: plainHeaders,
    });
}
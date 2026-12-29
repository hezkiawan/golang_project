/**
 * Frontend JavaScript PQC Payload Encryption Benchmark (Node.js / V8 + WebCrypto)
 *
 * Mirrors HomeFix's exact frontend/lib/api.ts implementation across all 5 algorithms:
 *   1. RSA-2048 (jose CompactEncrypt / compactDecrypt via WebCrypto RSA-OAEP-256 + A256GCM)
 *   2. Pure ML-KEM-768 (hpke + @panva/hpke-noble)
 *   3. Hybrid MLKEM768-X25519 (hpke + @panva/hpke-noble)
 *   4. Pure ML-KEM-1024 (hpke + @panva/hpke-noble)
 *   5. Hybrid MLKEM1024-P384 (hpke + @panva/hpke-noble)
 *
 * Uses the identical 201-byte HomeFix JSON Envelope as the Go backend benchmark.
 *
 * Run from repo root:
 *   node benchmarks/pqc/bench-frontend.mjs
 */

import { fileURLToPath, pathToFileURL } from "node:url";
import path from "node:path";
import { performance } from "node:perf_hooks";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

// Load the exact installed packages from HomeFix's frontend/node_modules
const frontendModules = path.resolve(__dirname, "../../frontend/node_modules");

const hpke = await import(pathToFileURL(path.join(frontendModules, "hpke/index.js")).href);
const noble = await import(pathToFileURL(path.join(frontendModules, "@panva/hpke-noble/index.js")).href);
const jose = await import(pathToFileURL(path.join(frontendModules, "jose/dist/webapi/index.js")).href);

const { CipherSuite, KDF_HKDF_SHA256, KDF_HKDF_SHA384, AEAD_AES_256_GCM } = hpke;
const {
  KEM_ML_KEM_768,
  KEM_MLKEM768_X25519,
  KEM_ML_KEM_1024,
  KEM_MLKEM1024_P384,
} = noble;
const { CompactEncrypt, compactDecrypt, generateKeyPair, base64url } = jose;

const encoder = new TextEncoder();
const decoder = new TextDecoder();

const HPKE_INFO = encoder.encode("homefix-api-v1");
const SAMPLE_KID = "7xK9mN2pQ4rS6tU8vW0yZ1aB3cD5eF7gH9iJ1kL3mN5";
const SAMPLE_ENVELOPE = {
  iat: 1766900000,
  jti: "550e8400-e29b-41d4-a716-446655440000",
  rk: base64url.encode(new Uint8Array(32).fill(0x42)),
  body: {
    identifier: "alice@homefix.io",
    password: "purple-giraffe-correct-horse-92!",
  },
};

function median(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 0 ? (sorted[mid - 1] + sorted[mid]) / 2 : sorted[mid];
}

function percentile(values, p) {
  const sorted = [...values].sort((a, b) => a - b);
  const idx = Math.min(sorted.length - 1, Math.floor((p / 100) * sorted.length));
  return sorted[idx];
}

// Runs warmup + 3 independent passes of `iterations` ops, returning per-op median & p95 in ms.
async function measureOp(fn, warmup = 10, passes = 3, iterations = 100) {
  for (let i = 0; i < warmup; i++) {
    await fn();
  }

  const passMedians = [];
  const allSamples = [];
  for (let p = 0; p < passes; p++) {
    const samples = [];
    for (let i = 0; i < iterations; i++) {
      const t0 = performance.now();
      await fn();
      const dt = performance.now() - t0;
      samples.push(dt);
      allSamples.push(dt);
    }
    passMedians.push(median(samples));
  }

  return {
    medianMs: median(passMedians),
    p95Ms: percentile(allSamples, 95),
  };
}

// --- Scheme 1: Classical RSA-2048 (jose RSA-OAEP-256 + A256GCM) ---
async function makeRSA2048Scheme() {
  const { publicKey, privateKey } = await generateKeyPair("RSA-OAEP-256", {
    modulusLength: 2048,
  });

  const seal = async () => {
    const plain = encoder.encode(JSON.stringify(SAMPLE_ENVELOPE));
    return await new CompactEncrypt(plain)
      .setProtectedHeader({ alg: "RSA-OAEP-256", enc: "A256GCM", kid: SAMPLE_KID })
      .encrypt(publicKey);
  };

  const open = async (compact) => {
    const { plaintext } = await compactDecrypt(compact, privateKey, {
      keyManagementAlgorithms: ["RSA-OAEP-256"],
      contentEncryptionAlgorithms: ["A256GCM"],
    });
    return JSON.parse(decoder.decode(plaintext));
  };

  return { name: "RSA-2048 (WebCrypto)", seal, open };
}

// --- Schemes 2–5: Post-Quantum & Hybrid HPKE (hpke + @panva/hpke-noble) ---
async function makeHPKEScheme(name, kem, kdf) {
  const suite = new CipherSuite(kem, kdf, AEAD_AES_256_GCM);
  const { publicKey, privateKey } = await suite.GenerateKeyPair();

  const seal = async () => {
    const plain = encoder.encode(JSON.stringify(SAMPLE_ENVELOPE));
    const { encapsulatedSecret, ciphertext } = await suite.Seal(publicKey, plain, {
      info: HPKE_INFO,
    });
    return [
      "hpke1",
      SAMPLE_KID,
      base64url.encode(encapsulatedSecret),
      base64url.encode(ciphertext),
    ].join(".");
  };

  const open = async (compact) => {
    const parts = compact.split(".");
    const enc = base64url.decode(parts[2]);
    const ct = base64url.decode(parts[3]);
    const plain = await suite.Open(privateKey, enc, ct, { info: HPKE_INFO });
    return JSON.parse(decoder.decode(plain));
  };

  return { name, seal, open };
}

async function main() {
  const rawJSON = JSON.stringify(SAMPLE_ENVELOPE);
  console.log(`Runtime: Node ${process.version} (V8 + WebCrypto, ${process.arch})`);
  console.log(`Plaintext Envelope JSON size: ${encoder.encode(rawJSON).length} bytes`);
  console.log(`Methodology: 10 warmup ops + 3 passes x 100 iterations per operation\n`);

  const schemes = [
    await makeRSA2048Scheme(),
    await makeHPKEScheme("Pure ML-KEM-768", KEM_ML_KEM_768, KDF_HKDF_SHA256),
    await makeHPKEScheme("Hybrid MLKEM768-X25519", KEM_MLKEM768_X25519, KDF_HKDF_SHA256),
    await makeHPKEScheme("Pure ML-KEM-1024", KEM_ML_KEM_1024, KDF_HKDF_SHA384),
    await makeHPKEScheme("Hybrid MLKEM1024-P384", KEM_MLKEM1024_P384, KDF_HKDF_SHA384),
  ];

  const rows = [];

  for (const sc of schemes) {
    // 1. Verify correctness before timing
    const sampleCompact = await sc.seal();
    const decoded = await sc.open(sampleCompact);
    if (decoded.jti !== SAMPLE_ENVELOPE.jti || decoded.body.identifier !== SAMPLE_ENVELOPE.body.identifier) {
      throw new Error(`Round-trip verification failed for ${sc.name}`);
    }

    // 2. Measure client Seal (browser request encrypt) and Open (decrypt)
    const sealStats = await measureOp(() => sc.seal(), 10, 3, 100);
    const openStats = await measureOp(() => sc.open(sampleCompact), 10, 3, 100);

    rows.push({
      Algorithm: sc.name,
      "Wire (B)": sampleCompact.length,
      "Seal med (ms)": Number(sealStats.medianMs.toFixed(3)),
      "Seal p95 (ms)": Number(sealStats.p95Ms.toFixed(3)),
      "Seal ops/s": Math.round(1000 / sealStats.medianMs),
      "Open med (ms)": Number(openStats.medianMs.toFixed(3)),
      "Open p95 (ms)": Number(openStats.p95Ms.toFixed(3)),
    });
  }

  console.table(rows);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});

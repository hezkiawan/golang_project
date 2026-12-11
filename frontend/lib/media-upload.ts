import { apiFetch } from "@/lib/api";
import type { Me } from "@/lib/features/auth/authSlice";
import type { ServiceMedia } from "@/lib/features/services/serviceSlice";

export const MAX_SERVICE_MEDIA = 5;
export const MAX_SERVICE_IMAGE_BYTES = 5 * 1024 * 1024;
export const MAX_SERVICE_VIDEO_BYTES = 25 * 1024 * 1024;
export const ALLOWED_SERVICE_MEDIA_TYPES = [
  "image/jpeg",
  "image/png",
  "image/webp",
  "video/mp4",
  "video/webm",
];
export const SERVICE_MEDIA_ACCEPT = ALLOWED_SERVICE_MEDIA_TYPES.join(",");

export function validateServiceMediaFile(file: File): string | null {
  if (!ALLOWED_SERVICE_MEDIA_TYPES.includes(file.type)) {
    return `"${file.name}": unsupported type. Use JPEG, PNG, WebP, MP4, or WebM.`;
  }
  if (file.type.startsWith("image/") && file.size > MAX_SERVICE_IMAGE_BYTES) {
    return `"${file.name}": images must be 5 MB or smaller.`;
  }
  if (file.type.startsWith("video/") && file.size > MAX_SERVICE_VIDEO_BYTES) {
    return `"${file.name}": videos must be 25 MB or smaller.`;
  }
  return null;
}

// Uploads a file directly to private GCS using a 3-step Signed PUT URL flow:
// 1. Ask Go backend (via encrypted apiFetch) for a short-lived V4 Signed PUT URL.
// 2. PUT the raw binary file straight to GCS over HTTPS (plain fetch, NOT apiFetch!).
// 3. Tell Go backend (via encrypted apiFetch) to save the object_key in Postgres.

export async function uploadServiceMedia(serviceId: number, file: File): Promise<ServiceMedia> {
  const urlRes = await apiFetch(`/api/services/${serviceId}/media/upload-url`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content_type: file.type, size_bytes: file.size }),
  });
  if (!urlRes.ok) {
    const data = await urlRes.json().catch(() => ({}));
    throw new Error(data.error || "Could not prepare media upload.");
  }
  const { object_key, upload_url }: { object_key: string; upload_url: string } = await urlRes.json();

  // Direct browser -> GCS upload; Content-Type MUST match what Go signed into the V4 URL.
  const putRes = await fetch(upload_url, {
    method: "PUT",
    headers: { "Content-Type": file.type },
    body: file,
  });
  if (!putRes.ok) {
    throw new Error("Could not upload file to storage (check bucket CORS/permissions).");
  }

  const attachRes = await apiFetch(`/api/services/${serviceId}/media`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      object_key,
      content_type: file.type,
      size_bytes: file.size,
    }),
  });
  if (!attachRes.ok) {
    const data = await attachRes.json().catch(() => ({}));
    throw new Error(data.error || "File uploaded, but could not save media metadata.");
  }

  return (await attachRes.json()) as ServiceMedia;
}

export async function uploadUserAvatar(file: File): Promise<Me> {
  const urlRes = await apiFetch("/api/auth/avatar/upload-url", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content_type: file.type, size_bytes: file.size }),
  });
  if (!urlRes.ok) {
    const data = await urlRes.json().catch(() => ({}));
    throw new Error(data.error || "Could not prepare avatar upload.");
  }
  const { object_key, upload_url }: { object_key: string; upload_url: string } = await urlRes.json();

  // Direct browser -> GCS upload over HTTPS (not JWE).
  const putRes = await fetch(upload_url, {
    method: "PUT",
    headers: { "Content-Type": file.type },
    body: file,
  });
  if (!putRes.ok) {
    throw new Error("Could not upload profile picture to storage.");
  }

  const saveRes = await apiFetch("/api/auth/avatar", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ object_key }),
  });
  if (!saveRes.ok) {
    const data = await saveRes.json().catch(() => ({}));
    throw new Error(data.error || "Could not save profile picture.");
  }

  return (await saveRes.json()) as Me;
}

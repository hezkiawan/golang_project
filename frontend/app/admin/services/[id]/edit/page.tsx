"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { ArrowLeft, Trash2, Upload } from "lucide-react";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { SignedMedia } from "@/components/signed-media";
import { apiFetch } from "@/lib/api";
import {
  MAX_SERVICE_MEDIA,
  SERVICE_MEDIA_ACCEPT,
  uploadServiceMedia,
  validateServiceMediaFile,
} from "@/lib/media-upload";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import {
  deleteService,
  fetchServices,
  updateService,
  updateServiceMediaUrl,
} from "@/lib/features/services/serviceSlice";

export default function EditServicePage() {
  const params = useParams<{ id: string }>();
  const router = useRouter();
  const dispatch = useAppDispatch();

  const serviceId = Number.parseInt(params.id, 10);
  const services = useAppSelector((state) => state.services.items);
  const loadStatus = useAppSelector((state) => state.services.loadStatus);
  const service = services.find((s) => s.id === serviceId);

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [price, setPrice] = useState("");
  const [duration, setDuration] = useState("");
  const [initializedForId, setInitializedForId] = useState<number | null>(null);

  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [deletingService, setDeletingService] = useState(false);
  const [deletingMediaId, setDeletingMediaId] = useState<number | null>(null);

  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);

  useEffect(() => {
    if (loadStatus === "idle") {
      dispatch(fetchServices());
    }
  }, [dispatch, loadStatus]);

  useEffect(() => {
    if (service && initializedForId !== service.id) {
      setName(service.name);
      setDescription(service.description);
      setPrice(String(service.price));
      setDuration(String(service.duration_minutes));
      setInitializedForId(service.id);
    }
  }, [service, initializedForId]);

  function showResult(text: string, error: boolean) {
    setIsError(error);
    setMessage(text);
  }

  async function handleSave(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!service || saving) return;

    const parsedPrice = Number.parseInt(price, 10);
    const parsedDuration = Number.parseInt(duration, 10);
    if (Number.isNaN(parsedPrice) || parsedPrice < 0) {
      showResult("Price must be 0 or higher.", true);
      return;
    }
    if (Number.isNaN(parsedDuration) || parsedDuration <= 0) {
      showResult("Duration must be greater than 0 minutes.", true);
      return;
    }

    setSaving(true);
    setMessage("");
    try {
      const updated = await dispatch(
        updateService({
          id: service.id,
          name: name.trim(),
          description: description.trim(),
          price: parsedPrice,
          duration_minutes: parsedDuration,
        }),
      ).unwrap();
      await dispatch(fetchServices()).unwrap();
      showResult(`Service "${updated.name}" updated.`, false);
    } catch (err) {
      showResult(typeof err === "string" ? err : "Could not update service.", true);
    } finally {
      setSaving(false);
    }
  }

  async function handleUploadMore(e: React.ChangeEvent<HTMLInputElement>) {
    if (!service) return;
    const files = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (files.length === 0) return;

    const remaining = MAX_SERVICE_MEDIA - (service.media?.length ?? 0);
    if (files.length > remaining) {
      showResult(`You can add at most ${remaining} more media item(s) (max ${MAX_SERVICE_MEDIA}).`, true);
      return;
    }
    for (const file of files) {
      const err = validateServiceMediaFile(file);
      if (err) {
        showResult(err, true);
        return;
      }
    }

    setUploading(true);
    setMessage("");
    try {
      for (const file of files) {
        await uploadServiceMedia(service.id, file);
      }
      await dispatch(fetchServices()).unwrap();
      showResult(`Uploaded ${files.length} media item(s).`, false);
    } catch (err) {
      showResult(err instanceof Error ? err.message : "Media upload failed.", true);
    } finally {
      setUploading(false);
    }
  }

  async function handleDeleteMedia(mediaId: number) {
    if (!service) return;
    if (!window.confirm("Remove this image/video from the service?")) return;
    setDeletingMediaId(mediaId);
    setMessage("");
    try {
      const res = await apiFetch(`/api/services/${service.id}/media/${mediaId}`, { method: "DELETE" });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || "Could not remove media.");
      }
      await dispatch(fetchServices()).unwrap();
      showResult("Media removed.", false);
    } catch (err) {
      showResult(err instanceof Error ? err.message : "Could not remove media.", true);
    } finally {
      setDeletingMediaId(null);
    }
  }

  async function handleDeleteService() {
    if (!service || deletingService) return;
    if (!window.confirm(`Delete "${service.name}"? Users can no longer book it. Old bookings keep its name.`)) {
      return;
    }
    setDeletingService(true);
    try {
      await dispatch(deleteService(service.id)).unwrap();
      await dispatch(fetchServices()).unwrap();
      router.push("/admin/services");
    } catch (err) {
      showResult(typeof err === "string" ? err : "Could not delete service.", true);
      setDeletingService(false);
    }
  }

  if (loadStatus === "idle" || (loadStatus === "loading" && !service)) {
    return (
      <div className="mx-auto max-w-2xl space-y-4">
        <Skeleton className="h-6 w-32" />
        <Skeleton className="h-72 w-full rounded-xl" />
        <Skeleton className="h-48 w-full rounded-xl" />
      </div>
    );
  }

  if (Number.isNaN(serviceId) || !service) {
    return (
      <div className="mx-auto max-w-2xl space-y-4">
        <Link
          href="/admin/services"
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Back to Services
        </Link>
        <Card>
          <CardHeader>
            <CardTitle>Service not found</CardTitle>
            <CardDescription>This service may have been deleted.</CardDescription>
          </CardHeader>
          <CardFooter>
            <Link href="/admin/services" className={buttonVariants({ variant: "outline" })}>
              Return to Services
            </Link>
          </CardFooter>
        </Card>
      </div>
    );
  }

  const media = service.media ?? [];

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="space-y-2">
          <Link
            href="/admin/services"
            className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            <ArrowLeft className="size-4" />
            Back to Services
          </Link>
          <div>
            <h1 className="text-2xl font-semibold">Edit service</h1>
            <p className="text-sm text-muted-foreground">
              Update service details or manage its private GCS images &amp; videos.
            </p>
          </div>
        </div>

        <Button variant="destructive" size="sm" disabled={deletingService} onClick={handleDeleteService}>
          <Trash2 className="size-3.5" />
          {deletingService ? "Deleting..." : "Delete service"}
        </Button>
      </div>

      {message && (
        <p
          className={
            isError
              ? "rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
              : "rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
          }
        >
          {message}
        </p>
      )}

      {/* Card 1: Service details */}
      <Card>
        <CardHeader>
          <CardTitle>Service details</CardTitle>
          <CardDescription>Changes appear immediately on the customer catalog.</CardDescription>
        </CardHeader>
        <form onSubmit={handleSave}>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="edit-name">Service name</Label>
              <Input
                id="edit-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                required
              />
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="edit-price">Price (IDR)</Label>
                <Input
                  id="edit-price"
                  type="number"
                  min={0}
                  step={1000}
                  value={price}
                  onChange={(e) => setPrice(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="edit-duration">Duration (minutes)</Label>
                <Input
                  id="edit-duration"
                  type="number"
                  min={15}
                  step={15}
                  value={duration}
                  onChange={(e) => setDuration(e.target.value)}
                  required
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label htmlFor="edit-desc">Description</Label>
              <textarea
                id="edit-desc"
                rows={4}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="What's included, equipment used, warranty..."
                maxLength={1000}
                className="flex w-full rounded-lg border border-input bg-transparent px-3 py-2 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
              />
            </div>
          </CardContent>
          <CardFooter className="mt-6 flex justify-end gap-2">
            <Link href="/admin/services" className={buttonVariants({ variant: "outline" })}>
              Back
            </Link>
            <Button type="submit" disabled={saving || name.trim() === ""}>
              {saving ? "Saving..." : "Save changes"}
            </Button>
          </CardFooter>
        </form>
      </Card>

      {/* Card 2: Service media manager */}
      <Card>
        <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
          <div>
            <CardTitle>Service media ({media.length} / {MAX_SERVICE_MEDIA})</CardTitle>
            <CardDescription>
              JPEG, PNG, WebP (≤ 5 MB) or MP4, WebM (≤ 25 MB). Stored in private GCS with short-lived signed URLs.
            </CardDescription>
          </div>
          {media.length < MAX_SERVICE_MEDIA && (
            <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-input px-3 py-1.5 text-sm font-medium transition-colors hover:bg-muted">
              <Upload className="size-4" />
              {uploading ? "Uploading..." : "Add image / video"}
              <input
                type="file"
                multiple
                disabled={uploading}
                accept={SERVICE_MEDIA_ACCEPT}
                onChange={handleUploadMore}
                className="hidden"
              />
            </label>
          )}
        </CardHeader>

        <CardContent>
          {media.length === 0 ? (
            <p className="rounded-lg border border-dashed py-8 text-center text-sm text-muted-foreground">
              No images or videos attached yet.
            </p>
          ) : (
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              {media.map((m) => (
                <div key={m.id} className="relative overflow-hidden rounded-lg border">
                  <SignedMedia
                    mediaType={m.media_type}
                    initialUrl={m.url}
                    alt={`${service.name} ${m.media_type}`}
                    resolvePath={`/api/services/${service.id}/media/${m.id}/resolve`}
                    className="aspect-video w-full"
                    onResolved={(url, expiresAt) =>
                      dispatch(
                        updateServiceMediaUrl({
                          serviceId: service.id,
                          mediaId: m.id,
                          url,
                          expiresAt,
                        }),
                      )
                    }
                  />
                  <button
                    type="button"
                    disabled={deletingMediaId === m.id}
                    onClick={() => handleDeleteMedia(m.id)}
                    title="Remove media"
                    aria-label="Remove media"
                    className="absolute top-2 left-2 flex size-7 items-center justify-center rounded-full bg-destructive/90 text-white shadow-sm transition-opacity hover:bg-destructive"
                  >
                    <Trash2 className="size-3.5" />
                  </button>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

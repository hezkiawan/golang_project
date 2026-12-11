"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, Film, ImageIcon, Plus, Upload } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  MAX_SERVICE_MEDIA,
  SERVICE_MEDIA_ACCEPT,
  uploadServiceMedia,
  validateServiceMediaFile,
} from "@/lib/media-upload";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import { addService, fetchServices } from "@/lib/features/services/serviceSlice";

export default function AddServicePage() {
  const router = useRouter();
  const dispatch = useAppDispatch();
  const addStatus = useAppSelector((state) => state.services.addStatus);

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [price, setPrice] = useState("100000");
  const [duration, setDuration] = useState("60");
  const [pendingFiles, setPendingFiles] = useState<File[]>([]);
  const [creating, setCreating] = useState(false);

  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);

  function showResult(text: string, error: boolean) {
    setIsError(error);
    setMessage(text);
  }

  function handlePickFiles(e: React.ChangeEvent<HTMLInputElement>) {
    const picked = Array.from(e.target.files ?? []);
    e.target.value = "";
    if (picked.length === 0) return;

    const combined = [...pendingFiles, ...picked];
    if (combined.length > MAX_SERVICE_MEDIA) {
      showResult(`You can attach at most ${MAX_SERVICE_MEDIA} media items per service.`, true);
      return;
    }
    for (const file of picked) {
      const err = validateServiceMediaFile(file);
      if (err) {
        showResult(err, true);
        return;
      }
    }
    setPendingFiles(combined);
    setMessage("");
  }

  async function handleCreate(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (creating) return;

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

    setCreating(true);
    setMessage("");
    try {
      const created = await dispatch(
        addService({
          name: name.trim(),
          description: description.trim(),
          price: parsedPrice,
          duration_minutes: parsedDuration,
        }),
      ).unwrap();

      let uploadErrors = 0;
      for (const file of pendingFiles) {
        try {
          await uploadServiceMedia(created.id, file);
        } catch {
          uploadErrors++;
        }
      }

      await dispatch(fetchServices()).unwrap();

      if (uploadErrors > 0) {
        // Send admin to edit page so they can retry the failed upload(s)
        router.push(`/admin/services/${created.id}/edit`);
        return;
      }

      router.push("/admin/services");
    } catch (err) {
      showResult(typeof err === "string" ? err : "Could not add service.", true);
    } finally {
      setCreating(false);
    }
  }

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <div className="space-y-2">
        <Link
          href="/admin/services"
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Back to Services
        </Link>
        <div>
          <h1 className="text-2xl font-semibold">Add a new service</h1>
          <p className="text-sm text-muted-foreground">
            Fill in the service details and optionally attach images (≤ 5 MB) or videos (≤ 25 MB).
          </p>
        </div>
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

      <Card>
        <CardHeader>
          <CardTitle>Service details</CardTitle>
          <CardDescription>
            Customers will see the name, Rupiah price, estimated duration, description, and media carousel.
          </CardDescription>
        </CardHeader>

        <form onSubmit={handleCreate}>
          <CardContent className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="svc-name">Service name</Label>
              <Input
                id="svc-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. AC Deep Cleaning"
                required
              />
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-2">
                <Label htmlFor="svc-price">Price (IDR)</Label>
                <Input
                  id="svc-price"
                  type="number"
                  min={0}
                  step={1000}
                  value={price}
                  onChange={(e) => setPrice(e.target.value)}
                  required
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="svc-duration">Duration (minutes)</Label>
                <Input
                  id="svc-duration"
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
              <Label htmlFor="svc-desc">Description</Label>
              <textarea
                id="svc-desc"
                rows={4}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="What's included, equipment used, warranty..."
                maxLength={1000}
                className="flex w-full rounded-lg border border-input bg-transparent px-3 py-2 text-sm outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
              />
            </div>

            <div className="space-y-2 border-t pt-4">
              <Label>Media ({pendingFiles.length} / {MAX_SERVICE_MEDIA})</Label>
              <p className="text-xs text-muted-foreground">
                JPEG, PNG, WebP (≤ 5 MB) or MP4, WebM (≤ 25 MB). Uploaded straight to private GCS.
              </p>

              <div className="flex flex-wrap items-center gap-2 pt-1">
                {pendingFiles.length < MAX_SERVICE_MEDIA && (
                  <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-input px-3 py-1.5 text-sm font-medium transition-colors hover:bg-muted">
                    <Upload className="size-4" />
                    Choose images / videos
                    <input
                      type="file"
                      multiple
                      accept={SERVICE_MEDIA_ACCEPT}
                      onChange={handlePickFiles}
                      className="hidden"
                    />
                  </label>
                )}

                {pendingFiles.map((f, idx) => (
                  <Badge key={`${f.name}-${idx}`} variant="secondary" className="gap-1">
                    {f.type.startsWith("video/") ? <Film className="size-3" /> : <ImageIcon className="size-3" />}
                    <span className="max-w-44 truncate">{f.name}</span>
                    <button
                      type="button"
                      onClick={() => setPendingFiles(pendingFiles.filter((_, i) => i !== idx))}
                      className="ml-1 text-muted-foreground hover:text-foreground"
                      aria-label={`Remove ${f.name}`}
                    >
                      ×
                    </button>
                  </Badge>
                ))}
              </div>
            </div>
          </CardContent>

          <CardFooter className="mt-6 flex justify-end gap-2">
            <Link href="/admin/services" className={buttonVariants({ variant: "outline" })}>
              Cancel
            </Link>
            <Button type="submit" disabled={creating || addStatus === "loading" || name.trim() === ""}>
              <Plus className="size-4" />
              {creating ? "Creating & uploading..." : "Create service"}
            </Button>
          </CardFooter>
        </form>
      </Card>
    </div>
  );
}

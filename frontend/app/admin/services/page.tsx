"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Clock, Pencil, Plus, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { CardGridSkeleton } from "@/components/loading-skeletons";
import { SignedMedia } from "@/components/signed-media";
import { formatDuration, formatRupiah } from "@/lib/format";
import { MAX_SERVICE_MEDIA } from "@/lib/media-upload";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import {
  deleteService,
  fetchServices,
  updateServiceMediaUrl,
  type Service,
} from "@/lib/features/services/serviceSlice";

export default function AdminServicesPage() {
  const dispatch = useAppDispatch();
  const services = useAppSelector((state) => state.services.items);
  const loadStatus = useAppSelector((state) => state.services.loadStatus);

  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);
  const [deletingId, setDeletingId] = useState<number | null>(null);

  useEffect(() => {
    dispatch(fetchServices());
  }, [dispatch]);

  const showSkeleton = (loadStatus === "idle" || loadStatus === "loading") && services.length === 0;

  async function handleDelete(s: Service) {
    if (!window.confirm(`Delete "${s.name}"? Users can no longer book it. Old bookings keep its name.`)) return;
    setDeletingId(s.id);
    setMessage("");
    try {
      await dispatch(deleteService(s.id)).unwrap();
      await dispatch(fetchServices()).unwrap();
      setIsError(false);
      setMessage(`Service "${s.name}" deleted.`);
    } catch (err) {
      setIsError(true);
      setMessage(typeof err === "string" ? err : "Could not delete service.");
    } finally {
      setDeletingId(null);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">Services</h1>
          <p className="text-sm text-muted-foreground">
            Manage available services and their private GCS images &amp; videos.
          </p>
        </div>

        <Link href="/admin/services/new" className={buttonVariants({ variant: "default" })}>
          <Plus className="size-4" />
          Add service
        </Link>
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

      {showSkeleton ? (
        <CardGridSkeleton />
      ) : services.length === 0 ? (
        <div className="space-y-3 rounded-xl border bg-card py-12 text-center">
          <p className="text-sm text-muted-foreground">No services yet.</p>
          <Link href="/admin/services/new" className={buttonVariants({ variant: "default", size: "sm" })}>
            <Plus className="size-4" />
            Add your first service
          </Link>
        </div>
      ) : (
        <div className="space-y-4">
          {services.map((s) => {
            const media = s.media ?? [];
            const isDeleting = deletingId === s.id;

            return (
              <Card key={s.id}>
                <CardContent className="space-y-4 pt-6">
                  <div className="flex flex-wrap items-start justify-between gap-4">
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-lg font-semibold">{s.name}</h2>
                        <Badge variant="secondary">{formatRupiah(s.price)}</Badge>
                        <Badge variant="outline" className="gap-1">
                          <Clock className="size-3" />
                          {formatDuration(s.duration_minutes)}
                        </Badge>
                        <Badge variant="outline">
                          {media.length} / {MAX_SERVICE_MEDIA} media
                        </Badge>
                      </div>
                      {s.description && (
                        <p className="text-sm text-muted-foreground">{s.description}</p>
                      )}
                    </div>

                    <div className="flex items-center gap-2">
                      <Link
                        href={`/admin/services/${s.id}/edit`}
                        className={buttonVariants({ variant: "outline", size: "sm" })}
                      >
                        <Pencil className="size-3.5" />
                        Edit
                      </Link>
                      <Button
                        size="sm"
                        variant="destructive"
                        disabled={isDeleting}
                        onClick={() => handleDelete(s)}
                      >
                        <Trash2 className="size-3.5" />
                        {isDeleting ? "Deleting..." : "Delete"}
                      </Button>
                    </div>
                  </div>

                  {media.length > 0 && (
                    <div className="grid grid-cols-2 gap-3 border-t pt-4 sm:grid-cols-3 md:grid-cols-5">
                      {media.map((m) => (
                        <div key={m.id} className="overflow-hidden rounded-lg border">
                          <SignedMedia
                            mediaType={m.media_type}
                            initialUrl={m.url}
                            alt={`${s.name} ${m.media_type}`}
                            resolvePath={`/api/services/${s.id}/media/${m.id}/resolve`}
                            className="aspect-video w-full"
                            onResolved={(url, expiresAt) =>
                              dispatch(
                                updateServiceMediaUrl({
                                  serviceId: s.id,
                                  mediaId: m.id,
                                  url,
                                  expiresAt,
                                }),
                              )
                            }
                          />
                        </div>
                      ))}
                    </div>
                  )}
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}

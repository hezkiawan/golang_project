"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { ArrowLeft, ChevronLeft, ChevronRight, Clock, Film, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { DatePicker } from "@/components/date-picker";
import { SignedMedia } from "@/components/signed-media";
import { apiFetch } from "@/lib/api";
import { formatDate, formatDuration, formatRupiah } from "@/lib/format";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import { fetchServices, updateServiceMediaUrl } from "@/lib/features/services/serviceSlice";
import { createBooking } from "@/lib/features/bookings/bookingSlice";

export default function ServiceDetailPage() {
  const params = useParams<{ id: string }>();
  const dispatch = useAppDispatch();

  const serviceId = Number.parseInt(params.id, 10);
  const services = useAppSelector((state) => state.services.items);
  const loadStatus = useAppSelector((state) => state.services.loadStatus);
  const creatingServiceId = useAppSelector((state) => state.bookings.creatingServiceId);
  const service = services.find((s) => s.id === serviceId);

  const [activeIndex, setActiveIndex] = useState(0);
  const [date, setDate] = useState("");
  const [bookedIds, setBookedIds] = useState<number[]>([]);
  const [checkingAvailability, setCheckingAvailability] = useState(false);
  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);

  const today = new Date().toLocaleDateString("en-CA");

  useEffect(() => {
    if (loadStatus === "idle") {
      dispatch(fetchServices());
    }
  }, [dispatch, loadStatus]);

  useEffect(() => {
    setActiveIndex(0);
  }, [serviceId]);

  useEffect(() => {
    if (date === "") {
      setBookedIds([]);
      return;
    }

    const controller = new AbortController();
    setCheckingAvailability(true);

    async function loadAvailability() {
      try {
        const res = await apiFetch("/api/bookings/availability?date=" + date, { signal: controller.signal });
        if (res.ok) {
          const data = await res.json();
          setBookedIds(data.booked_service_ids ?? []);
        }
        setCheckingAvailability(false);
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;
        setCheckingAvailability(false);
      }
    }
    loadAvailability();

    return () => {
      controller.abort();
    };
  }, [date]);

  async function handleBook() {
    if (!service || date === "") return;
    try {
      const created = await dispatch(createBooking({ serviceId: service.id, date })).unwrap();
      setIsError(false);
      setMessage("Booking #" + created.id + " created (pending). Wait for Admin to respond.");
      setBookedIds([...bookedIds, service.id]);
    } catch (err) {
      setIsError(true);
      setMessage(err as string);
    }
  }

  if (loadStatus === "idle" || (loadStatus === "loading" && !service)) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-6 w-32" />
        <div className="grid gap-6 lg:grid-cols-5">
          <Skeleton className="aspect-video w-full rounded-xl lg:col-span-3" />
          <Skeleton className="h-72 w-full rounded-xl lg:col-span-2" />
        </div>
      </div>
    );
  }

  if (Number.isNaN(serviceId) || !service) {
    return (
      <div className="mx-auto max-w-xl space-y-4">
        <Link
          href="/"
          className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          <ArrowLeft className="size-4" />
          Back to Services
        </Link>
        <Card>
          <CardHeader>
            <CardTitle>Service not found</CardTitle>
            <CardDescription>This service is no longer available.</CardDescription>
          </CardHeader>
          <CardFooter>
            <Link href="/" className={buttonVariants({ variant: "outline" })}>
              Browse services
            </Link>
          </CardFooter>
        </Card>
      </div>
    );
  }

  const media = service.media ?? [];
  const safeIndex = activeIndex < media.length ? activeIndex : 0;
  const current = media[safeIndex];
  const isBooked = bookedIds.includes(service.id);

  return (
    <div className="space-y-6">
      <Link
        href="/"
        className="inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        Back to Services
      </Link>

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

      <div className="grid gap-6 lg:grid-cols-5">
        {/* Left: Large Media Viewer + Thumbnail Strip */}
        <div className="space-y-3 lg:col-span-3">
          {media.length > 0 ? (
            <>
              <div className="relative overflow-hidden rounded-xl border bg-muted">
                <SignedMedia
                  mediaType={current.media_type}
                  initialUrl={current.url}
                  alt={`${service.name} media ${safeIndex + 1}`}
                  resolvePath={`/api/services/${service.id}/media/${current.id}/resolve`}
                  fit="contain"
                  className="aspect-video w-full"
                  onResolved={(url, expiresAt) =>
                    dispatch(
                      updateServiceMediaUrl({
                        serviceId: service.id,
                        mediaId: current.id,
                        url,
                        expiresAt,
                      }),
                    )
                  }
                />

                {media.length > 1 && (
                  <>
                    <button
                      type="button"
                      onClick={() => setActiveIndex((safeIndex - 1 + media.length) % media.length)}
                      aria-label="Previous media"
                      className="absolute top-1/2 left-3 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-background/85 text-foreground shadow-sm backdrop-blur-xs transition-colors hover:bg-background"
                    >
                      <ChevronLeft className="size-5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => setActiveIndex((safeIndex + 1) % media.length)}
                      aria-label="Next media"
                      className="absolute top-1/2 right-3 flex size-9 -translate-y-1/2 items-center justify-center rounded-full bg-background/85 text-foreground shadow-sm backdrop-blur-xs transition-colors hover:bg-background"
                    >
                      <ChevronRight className="size-5" />
                    </button>
                    <span className="absolute bottom-3 left-3 rounded-full bg-background/85 px-2.5 py-0.5 text-xs font-medium backdrop-blur-xs">
                      {safeIndex + 1} / {media.length}
                    </span>
                  </>
                )}
              </div>

              {media.length > 1 && (
                <div className="grid grid-cols-5 gap-2">
                  {media.map((m, idx) => {
                    const isActive = idx === safeIndex;
                    return (
                      <button
                        key={m.id}
                        type="button"
                        onClick={() => setActiveIndex(idx)}
                        className={`relative aspect-video overflow-hidden rounded-lg border bg-muted transition-all ${
                          isActive
                            ? "ring-2 ring-primary ring-offset-2 ring-offset-background"
                            : "opacity-75 hover:opacity-100"
                        }`}
                        aria-label={`View ${m.media_type} ${idx + 1}`}
                      >
                        {m.media_type === "video" ? (
                          <div className="flex h-full w-full flex-col items-center justify-center gap-1 bg-muted text-muted-foreground">
                            <Film className="size-4" />
                            <span className="text-[10px] font-medium">Video</span>
                          </div>
                        ) : (
                          <img
                            src={m.url}
                            alt={`${service.name} thumbnail ${idx + 1}`}
                            className="h-full w-full object-cover"
                          />
                        )}
                      </button>
                    );
                  })}
                </div>
              )}
            </>
          ) : (
            <div className="flex aspect-video flex-col items-center justify-center gap-2 rounded-xl border bg-primary/5 text-primary/50">
              <Wrench className="size-10" />
              <span className="text-xs text-muted-foreground">No photos or videos yet</span>
            </div>
          )}
        </div>

        {/* Right: Service Details + Booking Card */}
        <div className="lg:col-span-2">
          <Card>
            <CardHeader>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary" className="text-sm">
                  {formatRupiah(service.price)}
                </Badge>
                <Badge variant="outline" className="gap-1">
                  <Clock className="size-3.5" />
                  {formatDuration(service.duration_minutes)}
                </Badge>
              </div>
              <CardTitle className="pt-1 text-2xl">{service.name}</CardTitle>
              <CardDescription>
                {service.description || "No description provided for this service."}
              </CardDescription>
            </CardHeader>

            <CardContent className="space-y-4 border-t pt-4">
              <div className="space-y-2">
                <Label htmlFor="detail-date">Choose a booking date</Label>
                <DatePicker id="detail-date" min={today} value={date} onChange={setDate} className="w-full" />
              </div>

              <p className="text-xs text-muted-foreground">
                {date === ""
                  ? "Pick a date to check availability."
                  : checkingAvailability
                    ? "Checking availability..."
                    : isBooked
                      ? `Already booked on ${formatDate(date)}.`
                      : `Available on ${formatDate(date)}.`}
              </p>
            </CardContent>

            <CardFooter>
              <Button
                className="w-full"
                disabled={date === "" || checkingAvailability || isBooked || creatingServiceId !== null}
                onClick={handleBook}
              >
                {date === ""
                  ? "Please choose a date"
                  : checkingAvailability
                    ? "Checking..."
                    : creatingServiceId === service.id
                      ? "Booking..."
                      : isBooked
                        ? "Booked"
                        : "Book this service"}
              </Button>
            </CardFooter>
          </Card>
        </div>
      </div>
    </div>
  );
}

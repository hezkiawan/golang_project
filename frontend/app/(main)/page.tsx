"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ChevronLeft, ChevronRight, Clock, Wrench } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { CardGridSkeleton } from "@/components/loading-skeletons";
import { DatePicker } from "@/components/date-picker";
import { SignedMedia } from "@/components/signed-media";
import { useAppDispatch, useAppSelector } from "@/lib/hooks";
import { fetchServices, updateServiceMediaUrl, type Service } from "@/lib/features/services/serviceSlice";
import { createBooking } from "@/lib/features/bookings/bookingSlice";
import { apiFetch } from "@/lib/api";
import { formatDate, formatDuration, formatRupiah } from "@/lib/format";

function ServiceMediaCarousel({ service }: { service: Service }) {
  const dispatch = useAppDispatch();
  const [index, setIndex] = useState(0);
  const media = service.media ?? [];

  if (media.length === 0) return null;

  const safeIndex = index < media.length ? index : 0;
  const current = media[safeIndex];

  return (
    <div className="relative">
      <SignedMedia
        mediaType={current.media_type}
        initialUrl={current.url}
        alt={`${service.name} preview ${safeIndex + 1}`}
        resolvePath={`/api/services/${service.id}/media/${current.id}/resolve`}
        className="aspect-video w-full rounded-t-xl border-b"
        onResolved={(url, expiresAt) =>
          dispatch(updateServiceMediaUrl({ serviceId: service.id, mediaId: current.id, url, expiresAt }))
        }
      />

      {media.length > 1 && (
        <>
          <button
            type="button"
            onClick={() => setIndex((safeIndex - 1 + media.length) % media.length)}
            aria-label="Previous media"
            className="absolute top-1/2 left-2 flex size-7 -translate-y-1/2 items-center justify-center rounded-full bg-background/80 text-foreground shadow-sm backdrop-blur-xs hover:bg-background"
          >
            <ChevronLeft className="size-4" />
          </button>
          <button
            type="button"
            onClick={() => setIndex((safeIndex + 1) % media.length)}
            aria-label="Next media"
            className="absolute top-1/2 right-2 flex size-7 -translate-y-1/2 items-center justify-center rounded-full bg-background/80 text-foreground shadow-sm backdrop-blur-xs hover:bg-background"
          >
            <ChevronRight className="size-4" />
          </button>
          <span className="absolute bottom-2 left-2 rounded-full bg-background/80 px-2 py-0.5 text-[11px] font-medium backdrop-blur-xs">
            {safeIndex + 1} / {media.length}
          </span>
        </>
      )}
    </div>
  );
}

export default function HomePage() {
  const dispatch = useAppDispatch();
  const services = useAppSelector((state) => state.services.items);
  const loadStatus = useAppSelector((state) => state.services.loadStatus);
  const creatingServiceId = useAppSelector((state) => state.bookings.creatingServiceId);

  const [date, setDate] = useState("");
  const [message, setMessage] = useState("");
  const [isError, setIsError] = useState(false);
  const [bookedIds, setBookedIds] = useState<number[]>([]);
  const [checkingAvailability, setCheckingAvailability] = useState(false);

  const today = new Date().toLocaleDateString("en-CA");

  useEffect(() => {
    dispatch(fetchServices());
  }, [dispatch]);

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

  async function handleBook(serviceId: number) {
    try {
      const created = await dispatch(createBooking({ serviceId, date })).unwrap();
      setIsError(false);
      setMessage("Booking #" + created.id + " created (pending). Wait for Admin to respond.");
      setBookedIds([...bookedIds, serviceId]);
    } catch (err) {
      setIsError(true);
      setMessage(err as string);
    }
  }

  const showSkeleton = (loadStatus === "idle" || loadStatus === "loading") && services.length === 0;

  return (
    <div>
      <div className="mb-6">
        <h1 className="text-2xl font-semibold">Book a service</h1>
        <p className="text-sm text-muted-foreground">Pick a date, then choose a service.</p>
      </div>

      <div className="mb-6 space-y-2">
        <Label htmlFor="date">Date</Label>
        <DatePicker id="date" min={today} value={date} onChange={setDate} className="w-48" />
      </div>

      {message && (
        <p
          className={
            isError
              ? "mb-6 rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive"
              : "mb-6 rounded-md border border-green-200 bg-green-50 p-3 text-sm text-green-800 dark:border-green-900 dark:bg-green-950 dark:text-green-300"
          }
        >
          {message}
        </p>
      )}

      {showSkeleton ? (
        <CardGridSkeleton />
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {services.map((s) => {
            const isBooked = bookedIds.includes(s.id);
            const hasMedia = (s.media?.length ?? 0) > 0;

            return (
              <Card key={s.id} className={`flex flex-col pt-0 ${isBooked ? "opacity-60" : ""}`}>
                {hasMedia ? (
                  <ServiceMediaCarousel service={s} />
                ) : (
                  <div className="flex aspect-video items-center justify-center rounded-t-xl border-b bg-primary/5 text-primary/50">
                    <Wrench className="size-8" />
                  </div>
                )}

                <CardHeader className="pt-4">
                  <div className="flex items-start justify-between gap-2">
                    <CardTitle className="line-clamp-1">
                      <Link href={`/services/${s.id}`} className="hover:underline">
                        {s.name}
                      </Link>
                    </CardTitle>
                    <Badge variant="secondary" className="shrink-0">
                      {formatRupiah(s.price)}
                    </Badge>
                  </div>
                  <CardDescription className="flex items-center gap-2">
                    <span className="inline-flex items-center gap-1">
                      <Clock className="size-3.5" />
                      {formatDuration(s.duration_minutes)}
                    </span>
                    <span>·</span>
                    <span>
                      {date === ""
                        ? "Pick a date to check"
                        : checkingAvailability
                          ? "Checking availability..."
                          : isBooked
                            ? "Booked on this date"
                            : "Available on " + formatDate(date)}
                    </span>
                  </CardDescription>
                </CardHeader>

                {s.description && (
                  <CardContent className="flex-1 pt-0">
                    <p className="line-clamp-3 text-sm text-muted-foreground">{s.description}</p>
                  </CardContent>
                )}

                <CardFooter className="mt-auto flex gap-2">
                  <Link
                    href={`/services/${s.id}`}
                    className={buttonVariants({ variant: "outline" })}
                  >
                    Details
                  </Link>
                  <Button
                    className="flex-1"
                    disabled={date === "" || checkingAvailability || isBooked || creatingServiceId !== null}
                    onClick={() => handleBook(s.id)}
                  >
                    {date === ""
                      ? "Please choose a date"
                      : checkingAvailability
                        ? "Checking..."
                        : creatingServiceId === s.id
                          ? "Booking..."
                          : isBooked
                            ? "Booked"
                            : "Book"}
                  </Button>
                </CardFooter>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}

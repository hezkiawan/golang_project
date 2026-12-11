import { format, parseISO } from "date-fns";

// "2026-11-28" -> "28 Nov 2026"
// parseISO reads a date-only string as local midnight, so the day never shifts
export function formatDate(value: string): string {
    return format(parseISO(value), "d MMM yyyy");
}

// "2026-11-26T09:33:01Z" -> "26 Nov 2026, 16:33" (in the viewer's own time zone)
export function formatDateTime(value: string): string {
    return format(parseISO(value), "d MMM yyyy, HH:mm");
}

// 150000 -> "Rp 150.000"
export function formatRupiah(amount: number): string {
    return new Intl.NumberFormat("id-ID", {
        style: "currency",
        currency: "IDR",
        maximumFractionDigits: 0,
    }).format(amount);
}

// 90 -> "1h 30m", 45 -> "45 min", 120 -> "2h"
export function formatDuration(minutes: number): string {
    if (minutes < 60) return `${minutes} min`;
    const hours = Math.floor(minutes / 60);
    const rem = minutes % 60;
    return rem === 0 ? `${hours}h` : `${hours}h ${rem}m`;
}

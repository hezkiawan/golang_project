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
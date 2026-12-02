"use client";

import { useState } from "react";
import { format } from "date-fns";
import { CalendarIcon } from "lucide-react";
import { cn } from "cn"; // copy the exact cn import line from components/ui/input.tsx
import { Button } from "@/components/ui/button";
import { Calendar } from "@/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

type DatePickerProps = {
    id?: string;
    value: string; // "YYYY-MM-DD", or "" for no date
    onChange: (value: string) => void;
    min?: string; // "YYYY-MM-DD": days before it can't be picked
    placeholder?: string;
    className?: string;
};

// "2026-12-01" -> a Date at LOCAL midnight.
// new Date("2026-12-01") would be UTC midnight, which is the previous day
// for anyone west of Greenwich.
function toDate(value: string): Date | undefined {
    if (value === "") return undefined;
    const [y, m, d] = value.split("-").map(Number);
    return new Date(y, m - 1, d);
}

export function DatePicker({ id, value, onChange, min, placeholder = "Pick a date", className }: DatePickerProps) {
    const [open, setOpen] = useState(false);
    const selected = toDate(value);
    const minDate = min ? toDate(min) : undefined;

    // a day was picked (or cleared): send the string back and close the popover
    function handleSelect(day: Date | undefined) {
        onChange(day ? format(day, "yyyy-MM-dd") : "");
        setOpen(false);
    }

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger
                render={
                    <Button
                        id={id}
                        variant="outline"
                        className={cn("justify-start font-normal", !selected && "text-muted-foreground", className)}
                    />
                }
            >
                <CalendarIcon />
                {selected ? format(selected, "d MMM yyyy") : placeholder}
            </PopoverTrigger>
            <PopoverContent align="start" className="w-auto p-0">
                <Calendar
                    mode="single"
                    selected={selected}
                    onSelect={handleSelect}
                    defaultMonth={selected ?? minDate}
                    disabled={minDate ? { before: minDate } : undefined}
                />
                {value !== "" && (
                    <Button variant="ghost" size="sm" className="m-2 mt-0" onClick={() => handleSelect(undefined)}>
                        Clear
                    </Button>
                )}
            </PopoverContent>
        </Popover>
    );
}
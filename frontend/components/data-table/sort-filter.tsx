"use client";

import { ArrowUpDown } from "lucide-react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
    Popover,
    PopoverContent,
    PopoverTrigger,
} from "@/components/ui/popover";
import {
    RadioGroup,
    RadioGroupItem,
} from "@/components/ui/radio-group";
import { Label } from "@/components/ui/label";

type SortOption = {
    value: string;
    label: string;
};

type SortFilterProps = {
    options: SortOption[];

    sort: string;
    order: "asc" | "desc";

    onSortChange: (value: string) => void;
    onOrderChange: (value: "asc" | "desc") => void;
};

export function SortFilter({
    options,
    sort,
    order,
    onSortChange,
    onOrderChange,
}: SortFilterProps) {
    const current =
        options.find((o) => o.value === sort)?.label ?? "Sort";

    return (
        <Popover>
            <PopoverTrigger
                render={
                    <Button variant="ghost" size="sm" className="gap-1">
                        {current}
                        {order === "asc" ? (
                            <ArrowUp className="size-4" />
                        ) : (
                            <ArrowDown className="size-4" />
                        )}
                    </Button>
                }
            />

            <PopoverContent className="w-64 space-y-4">
                <div>
                    <p className="mb-2 text-sm font-medium">
                        Sort by
                    </p>

                    <RadioGroup
                        value={sort}
                        onValueChange={onSortChange}
                    >
                        {options.map((option) => (
                            <div
                                key={option.value}
                                className="flex items-center space-x-2"
                            >
                                <RadioGroupItem
                                    value={option.value}
                                    id={option.value}
                                />
                                <Label htmlFor={option.value}>
                                    {option.label}
                                </Label>
                            </div>
                        ))}
                    </RadioGroup>
                </div>

                <div className="border-t pt-4">
                    <p className="mb-2 text-sm font-medium">
                        Order
                    </p>

                    <RadioGroup
                        value={order}
                        onValueChange={(v) =>
                            onOrderChange(v as "asc" | "desc")
                        }
                    >
                        <div className="flex items-center space-x-2">
                            <RadioGroupItem
                                value="asc"
                                id="sort-asc"
                            />
                            <Label htmlFor="sort-asc">
                                Ascending
                            </Label>
                        </div>

                        <div className="flex items-center space-x-2">
                            <RadioGroupItem
                                value="desc"
                                id="sort-desc"
                            />
                            <Label htmlFor="sort-desc">
                                Descending
                            </Label>
                        </div>
                    </RadioGroup>
                </div>
            </PopoverContent>
        </Popover>
    );
}
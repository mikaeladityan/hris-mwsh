import { useState } from "react";

/** The value, or the last one before it became null: a panel that slides out keeps its content until it is gone. */
export function useLastValue<T>(value: T | null): T | null {
    const [last, setLast] = useState(value);
    if (value !== null && value !== last) setLast(value);
    return value ?? last;
}

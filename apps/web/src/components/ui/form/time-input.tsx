import type * as React from "react";
import { InputForm } from "./input";

type Props = Omit<React.ComponentProps<typeof InputForm>, "type">;

/**
 * A time of day (`HH:MM`) in a form. It is the one place that holds the browser time input (DS-N03, DS-N04): feature code
 * uses this wrapper, so a later picker replaces it in one file.
 */
export function TimeInputForm(props: Props) {
    return <InputForm {...props} type="time" />;
}

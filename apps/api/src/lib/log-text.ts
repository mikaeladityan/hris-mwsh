// S26, L139: a user value in an activity log line loses its control characters (line breaks, tabs, bell, DEL) first.
export const withoutControlChars = (value: string): string => value.replace(/[\u0000-\u001f\u007f]/gu, "");

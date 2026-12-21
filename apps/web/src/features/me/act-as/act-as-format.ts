const WIB_TIME = new Intl.DateTimeFormat("id-ID", {
    timeZone: "Asia/Jakarta",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
});

/** Clock time of an act-as end, for example "17.00 WIB". */
export function formatActAsTime(date: Date): string {
    return `${WIB_TIME.format(date)} WIB`;
}

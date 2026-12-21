/** In-memory BroadcastChannel: delivers a clone to the other open channels of the same name in a later microtask, like the browser. */
export class FakeBroadcastChannel {
    static channels: FakeBroadcastChannel[] = [];
    static reset(): void {
        FakeBroadcastChannel.channels = [];
    }
    onmessage: ((event: { data: unknown }) => void) | null = null;
    closed = false;
    readonly sent: unknown[] = [];
    constructor(readonly name: string) {
        FakeBroadcastChannel.channels.push(this);
    }
    postMessage(data: unknown): void {
        if (this.closed) throw new DOMException("BroadcastChannel is closed", "InvalidStateError");
        this.sent.push(data);
        const peers = FakeBroadcastChannel.channels.filter((peer) => peer !== this && peer.name === this.name);
        queueMicrotask(() => {
            for (const peer of peers) if (!peer.closed) peer.onmessage?.({ data: structuredClone(data) });
        });
    }
    close(): void {
        this.closed = true;
    }
}

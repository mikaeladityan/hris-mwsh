import { redisClient } from "../../config/redis.js";

const DEFAULT_TTL = 300;

type CacheEnvelope<T> = {
    owner: string;
    data:  T;
};

export const ImportCacheService = {
    _key(prefix: string, id: string): string {
        return `${prefix}:${id}`;
    },
    async save<T>(prefix: string, id: string, data: T, owner: string, ttl = DEFAULT_TTL): Promise<void> {
        const envelope: CacheEnvelope<T> = { owner, data };
        await redisClient.setex(this._key(prefix, id), ttl, JSON.stringify(envelope));
    },
    async get<T>(prefix: string, id: string, requester: string): Promise<T | null> {
        const raw = await redisClient.get(this._key(prefix, id));
        if (!raw) return null;
        const parsed = JSON.parse(raw) as CacheEnvelope<T>;
        if (parsed.owner !== requester) return null;
        return parsed.data;
    },
    async remove(prefix: string, id: string): Promise<void> {
        await redisClient.del(this._key(prefix, id));
    },
    async extendTTL(prefix: string, id: string, ttl: number): Promise<void> {
        await redisClient.expire(this._key(prefix, id), ttl);
    },
};

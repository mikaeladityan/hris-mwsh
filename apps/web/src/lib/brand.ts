// Brand of this deployment. HRIS has no built-in brand (`docs/product-context.md`), so the
// name comes from build-time env and falls back to a neutral value.
// Decision: `docs/architecture/0004-brand-per-deployment.md`.

export const DEFAULT_BRAND_NAME = "HRIS";

export type Brand = Readonly<{
    name: string;
}>;

type BrandEnv = {
    VITE_BRAND_NAME?: string;
};

export function resolveBrand(env: BrandEnv): Brand {
    const name = env.VITE_BRAND_NAME?.trim() || DEFAULT_BRAND_NAME;
    return Object.freeze({ name });
}

export const brand: Brand = resolveBrand(import.meta.env);

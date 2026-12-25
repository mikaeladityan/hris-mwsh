import { NAME_TIDY_LIMIT_HELP, NAME_TIDY_WORDS_HELP, NAME_TIDY_WORDS_NOTE } from "../name-tidy.labels";
import type { NameTidyValue } from "../name-tidy.form";

/** The view of an account without both change keys: the current rules as text, no "Simpan" (AC169). */
export function NameTidyReadOnly({ current }: { current: NameTidyValue | null }) {
    if (!current) return null;
    return (
        <section aria-labelledby="name-tidy-readonly-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
            <h3 id="name-tidy-readonly-heading" className="text-sm font-semibold text-foreground">
                Aturan
            </h3>
            <dl className="grid gap-4">
                <div className="flex flex-col gap-0.5">
                    <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Kata pengecualian</dt>
                    <dd className="text-sm text-foreground">
                        {current.fixed_words.length === 0 ? (
                            "Tidak ada kata pengecualian"
                        ) : (
                            <ul className="flex flex-wrap gap-x-3 gap-y-1">
                                {current.fixed_words.map((word) => (
                                    <li key={word}>{word}</li>
                                ))}
                            </ul>
                        )}
                    </dd>
                    <dd className="text-xs text-muted-foreground">{NAME_TIDY_WORDS_HELP}</dd>
                    <dd className="text-xs text-muted-foreground">{NAME_TIDY_WORDS_NOTE}</dd>
                </div>
                <div className="flex flex-col gap-0.5">
                    <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Batas huruf kapital pendek</dt>
                    <dd className="text-sm text-foreground">{current.short_capitals_max_letters}</dd>
                    <dd className="text-xs text-muted-foreground">{NAME_TIDY_LIMIT_HELP}</dd>
                </div>
            </dl>
        </section>
    );
}

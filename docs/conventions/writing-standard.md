# Writing Standard (ASD-STE100)

Written text in this repository follows the rules of ASD-STE100 Simplified Technical English
(STE). This file summarizes the main rules. The official specification is at
<https://www.asd-ste100.org/>. `AGENTS.md` → "Writing standard" is the short form.

## Scope

Apply this standard to:

- Documentation, specs, plans, reviews, skills, prompt templates, and README files.
- API contract text: `description` fields in the OpenAPI spec (`packages/contract/openapi/`)
  and legacy API docs.
- UI text, error messages, and code comments.
- Commit messages and pull request descriptions.

Do not change:

- Code, identifiers, commands, file paths, and quoted error text.
- Generated files (`apps/web/src/routeTree.gen.ts`, `packages/contract/openapi.bundled.yaml`, `*.gen.go`, `*.gen.ts`, the `store/` folders of `sqlc`).
  Change their source, then generate them again.
- Approved historical records (approved specs, plans, reviews). Apply the standard to new text
  only.

## Language

- **English** for code, identifiers, comments, docs, skills, API descriptions, commits, and
  pull requests (`AGENTS.md`). Use the STE rules and the STE dictionary of approved words.
- **Indonesian** for UI text and for agent replies to the user. Use the same writing
  rules. The STE dictionary is English only; use simple, common words with one meaning.
- **Technical names:** do not translate them. Keep code identifiers, API names, permission keys,
  and terms from `docs/product-context.md` as they are.

## Rules

### Words

1. Use one word for one meaning. Use the same term for the same thing in all locations.
2. Use the technical names from `docs/product-context.md` and the code. Do not use synonyms.
3. Use a verb to show an action. Do not use a noun made from a verb ("do the validation"
   becomes "validate").
4. Do not make a cluster of more than three nouns. Divide the cluster, or add words.
5. Do not use slang, idioms, or vague words ("etc.", "and so on", "simply", "just").

### Sentences

6. Write a procedural sentence with a maximum of 20 words.
7. Write a descriptive sentence with a maximum of 25 words.
8. Write one instruction in one sentence. You can write two actions in one sentence only if
   they occur at the same time.
9. Use the active voice. Use the passive voice only in descriptive text, when the actor is not
   known or not important.
10. Use simple tenses: present, past, and future.
11. Put a condition before the instruction: "If the key is revoked, create a new key."
12. Do not remove words to make the text shorter (articles, "that", conjunctions).

### Procedures

13. Write an instruction in the command form.
14. Write the steps as a numbered list, in the sequence of the work.
15. Put a warning before the step that it applies to. Start the warning with a clear command,
    then give the reason.

### Descriptive text

16. Write one topic in one paragraph. Use a maximum of six sentences in one paragraph.
17. Start a paragraph with the most important information.
18. Use a bulleted list for parallel items.

## Where the rules stop

- Tables, code blocks, and rule catalogs may use short fragments instead of full sentences.
- Code comments explain **why**. Keep them short; the sentence limits still apply.
- UI error messages say what is wrong and how to fix it: "Maksimal 64 karakter." not
  "Input tidak valid."

## Check before you finish

Examine each sentence of new text:

1. Count the words. If a sentence is too long, make it into two sentences.
2. Find each instruction. Make sure that each instruction has its own sentence.
3. Find each passive sentence. If the actor is known, change it to the active voice.
4. Find each technical term. Make sure that the term is the same in all locations.

## Example

Before:

> The API key should be stored by the backend team in their secret manager, since it is
> only displayed once and cannot be retrieved later.

After:

1. Copy the API key immediately. HRIS shows the key one time only.
2. Store the key in the secret manager of your backend server.

UI text, same rules:

1. Simpan perubahan sebelum menutup halaman.
2. Kode karyawan sudah dipakai. Gunakan kode lain.

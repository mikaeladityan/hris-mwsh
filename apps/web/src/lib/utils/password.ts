/**
 * Generates a strong password based on the requirements.
 * Schema requires min 8 characters.
 * This utility generates 12 characters with mixed case, numbers, and symbols.
 *
 * Uses a cryptographically secure RNG (`crypto.getRandomValues`) rather than
 * `Math.random()` — these passwords are real initial credentials handed to users.
 */

/** Uniform-ish index in [0, max) backed by the platform CSPRNG. */
function secureIndex(max: number): number {
    const buf = new Uint32Array(1);
    crypto.getRandomValues(buf);
    return buf[0] % max;
}

export function generateStrongPassword(length = 12) {
    const uppercase = "ABCDEFGHIJKLMNOPQRSTUVWXYZ";
    const lowercase = "abcdefghijklmnopqrstuvwxyz";
    const numbers = "0123456789";
    const symbols = "!@#$%^&*()_+~`|}{[]:;?><,./-=";
    const allChars = uppercase + lowercase + numbers + symbols;

    // Guarantee at least one of each class.
    const chars: string[] = [
        uppercase[secureIndex(uppercase.length)],
        lowercase[secureIndex(lowercase.length)],
        numbers[secureIndex(numbers.length)],
        symbols[secureIndex(symbols.length)],
    ];

    // Fill the rest.
    for (let i = chars.length; i < length; i++) {
        chars.push(allChars[secureIndex(allChars.length)]);
    }

    // Fisher-Yates shuffle so the guaranteed-class chars aren't always leading.
    for (let i = chars.length - 1; i > 0; i--) {
        const j = secureIndex(i + 1);
        [chars[i], chars[j]] = [chars[j], chars[i]];
    }

    return chars.join("");
}

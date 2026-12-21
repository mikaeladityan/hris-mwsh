
import { useState } from "react";

export function useLocalStorage<T>(key: string, initialValue: T, isValid: (value: unknown) => value is T) {
    const resetValue = () => {
        try {
            window.localStorage.setItem(key, JSON.stringify(initialValue));
        } catch (error) {
            console.warn(`Error resetting localStorage key "${key}":`, error);
        }
    };

    // Get from local storage then parse stored json or return initialValue
    const readValue = (): T => {
        if (typeof window === "undefined") {
            return initialValue;
        }

        try {
            const item = window.localStorage.getItem(key);
            if (!item) return initialValue;

            const parsed: unknown = JSON.parse(item);
            if (isValid(parsed)) return parsed;

            resetValue();
            return initialValue;
        } catch (error) {
            console.warn(`Error reading localStorage key "${key}":`, error);
            resetValue();
            return initialValue;
        }
    };

    const [storedValue, setStoredValue] = useState<T>(readValue);

    const setValue = (value: T | ((val: T) => T)) => {
        try {
            const valueToStore = value instanceof Function ? value(storedValue) : value;
            setStoredValue(valueToStore);
            if (typeof window !== "undefined") {
                window.localStorage.setItem(key, JSON.stringify(valueToStore));
            }
        } catch (error) {
            console.warn(`Error setting localStorage key "${key}":`, error);
        }
    };

    return [storedValue, setValue] as const;
}

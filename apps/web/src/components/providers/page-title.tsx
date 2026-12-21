import { createContext, useContext, useState, useEffect, type ReactNode } from "react";
import { appEnv } from "@/lib/app-env";
import { brand } from "@/lib/brand";

interface PageTitleContextValue {
    title: string;
    setTitle: (title: string) => void;
}

const PageTitleContext = createContext<PageTitleContextValue>({
    title: brand.name,
    setTitle: () => {},
});

/** The browser title of a page: `Brand — page title`. A page without a title keeps the brand name. */
export const pageDocumentTitle = (title: string): string =>
    `${appEnv.titlePrefix}${title === brand.name ? brand.name : `${brand.name} — ${title}`}`;

export function PageTitleProvider({ children }: { children: ReactNode }) {
    const [title, setTitle] = useState(brand.name);
    // The browser title follows the page that is mounted, so every page that calls usePageTitle sets it (AC22).
    useEffect(() => {
        document.title = pageDocumentTitle(title);
    }, [title]);
    return (
        <PageTitleContext.Provider value={{ title, setTitle }}>
            {children}
        </PageTitleContext.Provider>
    );
}

/** Call in any page component to set the breadcrumb title in the topbar. */
export function usePageTitle(title: string) {
    const { setTitle } = useContext(PageTitleContext);
    useEffect(() => {
        setTitle(title);
    }, [title, setTitle]);
}

export function useCurrentPageTitle() {
    return useContext(PageTitleContext).title;
}

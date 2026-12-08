import type { ReactNode } from "react";
import styles from "./header.module.css";

export type HeaderLink = {
    label: string;
    href: string;
};

type HeaderProps = {
    brand: ReactNode;
    links?: HeaderLink[];
    actions?: ReactNode;
};

export function Header({ brand, links = [], actions }: HeaderProps) {
    return (
        <header className={styles.header}>
            <div className={styles.inner}>
                <div className={styles.brand}>{brand}</div>

                <nav className={styles.nav}>
                    {links.map((link) => (
                        <a key={link.href} href={link.href}>
                            {link.label}
                        </a>
                    ))}
                </nav>

                <div className={styles.actions}>{actions}</div>
            </div>
        </header>
    );
}
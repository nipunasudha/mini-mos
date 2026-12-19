import Link from 'next/link'
import type { ReactNode } from 'react'
import styles from './shell.module.css'

type Props = {
  side: 'client' | 'admin'
  who: string
  links: { href: string; text: string }[]
  signOut: () => Promise<void>
  children: ReactNode
}

/** The frame around every signed-in page. The side is always written out, not only coloured. */
export function Shell({ side, who, links, signOut, children }: Props) {
  return (
    <div data-role={side}>
      <header className={styles.header}>
        <span className={styles.who}>{who}</span>
        <nav aria-label="Pages">
          {links.map((link) => (
            <Link key={link.href} href={link.href}>
              {link.text}
            </Link>
          ))}
        </nav>
        <form action={signOut}>
          <button type="submit">Sign out</button>
        </form>
      </header>
      <main className={styles.main}>{children}</main>
    </div>
  )
}

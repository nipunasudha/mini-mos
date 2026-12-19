import Link from 'next/link'
import type { ReactNode } from 'react'
import { GlassPanel, type View } from './glass-panel'
import styles from './shell.module.css'

type Props = {
  view: View
  who: string
  links: { href: string; text: string }[]
  signOut: () => Promise<void>
  children: ReactNode
}

/** The frame around every signed-in page. The side is always written out, not only coloured. */
export function Shell({ view, who, links, signOut, children }: Props) {
  return (
    <div data-role={view.side} className={styles.frame}>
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
      <div className={styles.columns}>
        <main className={styles.main}>{children}</main>
        <GlassPanel view={view} />
      </div>
    </div>
  )
}

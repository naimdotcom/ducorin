import type { ReactNode } from 'react'
import { Link } from 'wouter'

type Props = {
  href: string
  label: string
  children: ReactNode
}

export default function IconLink({ href, label, children }: Props) {
  return (
    <Link className="icon-button" href={href} aria-label={label} title={label}>
      {children}
    </Link>
  )
}

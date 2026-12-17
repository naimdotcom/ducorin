import { createContext } from 'react'

export type DrawerContextValue = {
  open: (trigger?: HTMLElement | null) => void
}

export const DrawerContext = createContext<DrawerContextValue | null>(null)

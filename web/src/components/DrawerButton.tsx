import { Menu } from 'lucide-react'
import { useContext } from 'react'
import { DrawerContext } from './drawerContext'

export default function DrawerButton() {
  const drawer = useContext(DrawerContext)
  if (!drawer) return null

  return (
    <button
      type="button"
      className="icon-button"
      onClick={(event) => drawer.open(event.currentTarget)}
      aria-label="Open navigation"
      title="Open navigation"
    >
      <Menu size={20} strokeWidth={1.75} aria-hidden="true" />
    </button>
  )
}

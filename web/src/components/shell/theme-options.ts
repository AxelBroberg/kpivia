import { Monitor, Moon, Sun } from 'lucide-react'

/** Theme choices in menu order, shared by the theme menu and the command palette. */
export const themeOptions = [
  { value: 'light', icon: Sun },
  { value: 'dark', icon: Moon },
  { value: 'system', icon: Monitor },
] as const

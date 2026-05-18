export type Theme = 'light' | 'dark' | 'system'

export function applyTheme(theme: Theme) {
  const root = document.documentElement
  let resolved: 'light' | 'dark'
  if (theme === 'system') {
    resolved = window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  } else {
    resolved = theme
  }
  root.classList.toggle('dark', resolved === 'dark')
}

export function watchSystemTheme(currentTheme: () => Theme) {
  const mq = window.matchMedia('(prefers-color-scheme: dark)')
  const listener = () => {
    if (currentTheme() === 'system') applyTheme('system')
  }
  mq.addEventListener('change', listener)
  return () => mq.removeEventListener('change', listener)
}

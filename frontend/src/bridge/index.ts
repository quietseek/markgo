export const isWebTarget = import.meta.env.VITE_TARGET === 'web'

export async function installBridge(): Promise<void> {
  if (isWebTarget) {
    const { installWebBridge } = await import('./web')
    return installWebBridge()
  }
  const { installWailsBridge } = await import('./wails')
  return installWailsBridge()
}

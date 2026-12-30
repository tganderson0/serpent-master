type DesktopPlatform = 'mac' | 'windows' | 'linux'
type Architecture = 'arm64' | 'x64' | 'x86'

interface ClientHints {
  mobile: boolean
  getHighEntropyValues?: (hints: string[]) => Promise<{ architecture?: string; bitness?: string }>
}

function clientHints() {
  return (navigator as Navigator & { userAgentData?: ClientHints }).userAgentData
}

export function desktopWebsitePlatform(): DesktopPlatform | undefined {
  const { userAgent, maxTouchPoints } = navigator
  const native = (window as Window & { _wails?: { invoke?: unknown } })._wails
  if (typeof native?.invoke === 'function' || /\bwails\.io\b/i.test(userAgent)) return
  if (clientHints()?.mobile || /Android|iPhone|iPad|iPod|Mobile|Tablet|CrOS/i.test(userAgent)) return
  if (maxTouchPoints > 0 && window.matchMedia('(pointer: coarse)').matches &&
    !window.matchMedia('(any-pointer: fine)').matches) return
  if (/Macintosh|Mac OS X/i.test(userAgent)) return maxTouchPoints > 1 ? undefined : 'mac'
  if (/Windows NT/i.test(userAgent)) return 'windows'
  if (/Linux|X11/i.test(userAgent)) return 'linux'
}

export async function desktopArchitecture(): Promise<Architecture | undefined> {
  try {
    const info = await clientHints()?.getHighEntropyValues?.(['architecture', 'bitness'])
    if (info?.architecture === 'arm') return info.bitness === '64' ? 'arm64' : undefined
    if (info?.architecture === 'x86' && info.bitness === '64') return 'x64'
    if (info?.architecture === 'x86' && info.bitness === '32') return 'x86'
  } catch {
    // Some browsers withhold architecture and bitness.
  }
  if (/aarch64|arm64/i.test(navigator.userAgent)) return 'arm64'
  if (/x86_64|amd64|win64|x64|wow64/i.test(navigator.userAgent)) return 'x64'
  if (/\bi[3-6]86\b/i.test(navigator.userAgent)) return 'x86'
}

export const desktopBuilds = [
  { platform: 'mac', architecture: 'universal', name: 'macOS', detail: 'Apple Silicon and Intel', file: 'Serpentmaster-macos-universal.zip' },
  { platform: 'windows', architecture: 'x64', name: 'Windows', detail: 'x64', file: 'Serpentmaster.exe' },
  { platform: 'linux', architecture: 'x64', name: 'Linux', detail: 'x64', file: 'Serpentmaster-linux-amd64.zip' },
] as const

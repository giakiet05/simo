/** The Simo coin. On a brand background use the light version. */
export function Logo({ size = 34, light = false }: { size?: number; light?: boolean }) {
  const arrow = light ? '#FFC94D' : '#F5A800'
  return (
    <svg role="img" aria-label="Simo" width={size} height={size} viewBox="12 15.5 72.8 72.8" strokeLinecap="round" strokeLinejoin="round">
      <circle cx="45" cy="55" r="33" fill={light ? '#FFFFFF' : '#0B6F67'} />
      <path d="M31.32 76.42 58.97 64.8 31.03 45.2 68.97 29.26" fill="none" stroke={light ? '#0B6F67' : '#FFFFFF'} strokeWidth="9.6" />
      <path d="M59.9 18.96A39 39 0 0 1 81.28 40.68L82.78 17.83Z" fill={arrow} stroke={arrow} strokeWidth="4" />
    </svg>
  )
}

/** The Simo coin. On a brand background use the light version. */
export function Logo({ size = 34, light = false }: { size?: number; light?: boolean }) {
  const gold = light ? '#FFC94D' : '#F5A800'
  const face = light ? '#FFFFFF' : '#0B6F67'
  const mark = light ? '#0B6F67' : '#FFFFFF'
  return (
    <svg role="img" aria-label="Simo" width={size} height={size} viewBox="11.5 11.5 77 77" strokeLinecap="round" strokeLinejoin="round">
      <circle cx="50" cy="50" r="38.5" fill={gold} />
      <circle cx="50" cy="50" r="33.5" fill={face} />
      <circle cx="50" cy="50" r="30.2" fill="none" stroke={gold} strokeWidth="1.8" strokeOpacity="0.75" />
      <path d="M36.2 66.1 59.2 56.9 37.1 44.9 58.7 36.4" fill="none" stroke={mark} strokeWidth="7.5" />
      <path d="M66.1 33.4 54.8 31.2 59.4 42.8Z" fill={mark} stroke={mark} strokeWidth="2.4" />
    </svg>
  )
}

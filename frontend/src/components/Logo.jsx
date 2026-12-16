import logoSrc from '../assets/navoro-logo-horizontal.png'

const ASPECT_RATIO = 300 / 80 // native navoro-logo-horizontal.png dimensions

// height sets the rendered image height in px; width follows the source
// asset's own aspect ratio so it never looks stretched.
export default function Logo({ height = 22 }) {
  return <img src={logoSrc} alt="navoro" height={height} width={height * ASPECT_RATIO} style={{ display: 'block' }} />
}

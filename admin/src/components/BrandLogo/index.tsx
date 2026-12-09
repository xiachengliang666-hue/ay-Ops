type BrandLogoProps = {
  /** CSS height in px; width follows aspect ratio. */
  height?: number;
  className?: string;
  /** Empty string when decorative (text label next to logo). */
  alt?: string;
};

export default function BrandLogo({ height = 28, className, alt = '' }: BrandLogoProps) {
  return (
    <svg
      viewBox="0 0 40 40"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      role={alt ? 'img' : undefined}
      aria-label={alt || undefined}
      aria-hidden={alt ? undefined : true}
      className={className}
      style={{
        height,
        width: height,
        maxWidth: '100%',
        display: 'block',
        flexShrink: 0,
        verticalAlign: 'middle',
      }}
    >
      <defs>
        <linearGradient id="ayOpsLogoBg" x1="2" y1="2" x2="38" y2="38" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#1677FF" />
          <stop offset="55%" stopColor="#2F54EB" />
          <stop offset="100%" stopColor="#13C2C2" />
        </linearGradient>
      </defs>
      <rect x="2" y="2" width="36" height="36" rx="10" fill="url(#ayOpsLogoBg)" />
      {/* 现代几何 AY 字标 */}
      <path
        d="M9.5 28L15.2 12.5H17.8L23.5 28H20.4L19.1 24.3H13.9L12.6 28H9.5ZM14.8 21.8H18.2L16.5 16.6L14.8 21.8Z"
        fill="#FFFFFF"
      />
      <path
        d="M23.2 12.5H26.2L28.5 18.6L30.8 12.5H33.7L29.9 21.5V28H27.1V21.5L23.2 12.5Z"
        fill="#FFFFFF"
        fillOpacity="0.95"
      />
      {/* 右上角 AI 星芒 */}
      <path
        d="M32.5 5.5L33.4 7.6L35.5 8.5L33.4 9.4L32.5 11.5L31.6 9.4L29.5 8.5L31.6 7.6L32.5 5.5Z"
        fill="#BAE7FF"
      />
    </svg>
  );
}
